// Package server implements the primary/server side of the wire protocol.
package server

import (
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/hotkey"
	"github.com/Gonglja/LanMouse/internal/input"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/protocol"
	"github.com/Gonglja/LanMouse/internal/transport"
	"github.com/Gonglja/LanMouse/serverconfig"
)

// Options configures a primary server.
type Options struct {
	Config            *serverconfig.Config
	Settings          *config.Values
	Input             input.Backend
	Log               *logging.Logger
	ProtocolName      string
	Port              int
	ListenAddr        string
	TLSConfig         *tls.Config
	QUIC              bool
	ClipboardEnabled  bool
	MaxClipboardKB    int
	MaxFileTransferKB int
	FileTransferDir   string
	// ReceiveMode controls completed inbound transfers: inbox (default),
	// confirm (wait for the user) or force (move to ReceiveDir).
	ReceiveMode        string
	ReceiveDir         string
	RelativeMoves      bool
	SwitchDelay        time.Duration
	Hotkeys            []hotkey.Rule
	EnableEnterCommand bool
	EnterCommand       string
	EnableExitCommand  bool
	ExitCommand        string
	// OnClientConnected runs after a client completes the handshake and is
	// registered. OnClientGeometry runs when a client reports a new DINF size.
	OnClientConnected func(name string, shape image.Rectangle)
	OnClientGeometry  func(name string, shape image.Rectangle)
	// OnNotify shows a desktop notification (or logs when nil).
	OnNotify func(title, body string)
	// OnRestart restarts the server/core when a restartServer hotkey fires.
	OnRestart func()
}

// Client represents one connected secondary computer.
type Client struct {
	Name               string
	Conn               net.Conn
	Version            uint16
	Shape              image.Rectangle
	Cursor             image.Point
	mu                 sync.Mutex
	closed             bool
	clipboard          [protocol.ClipboardEnd]protocol.Clipboard
	clipboardAssembler protocol.ClipboardAssembler
	lastSequence       uint32
	primary            bool
	// Clipboard data is guarded separately from the write mutex below.
	clipboardMu sync.Mutex
	// Direct file transfer state, independent of the system clipboard.
	fileCapable  bool
	fileReceiver *filetransfer.Receiver
	fileGen      uint64
	fileOutID    uint32
	fileMu       sync.Mutex
	fileSendMu   sync.Mutex
}

func (c *Client) setFileCapable(v bool) {
	c.clipboardMu.Lock()
	c.fileCapable = v
	c.clipboardMu.Unlock()
}
func (c *Client) supportsFiles() bool {
	c.clipboardMu.Lock()
	defer c.clipboardMu.Unlock()
	return c.fileCapable
}
func (c *Client) nextFileGen() uint64 {
	c.fileMu.Lock()
	defer c.fileMu.Unlock()
	c.fileGen++
	return c.fileGen
}
func (c *Client) fileGenCurrent(gen uint64) bool {
	c.fileMu.Lock()
	defer c.fileMu.Unlock()
	return c.fileGen == gen
}

func (c *Client) setOutFileID(id uint32) {
	c.fileMu.Lock()
	c.fileOutID = id
	c.fileMu.Unlock()
}

func (c *Client) clearOutFileID(id uint32) {
	c.fileMu.Lock()
	if c.fileOutID == id {
		c.fileOutID = 0
	}
	c.fileMu.Unlock()
}

// cancelOutgoingFile stops the active outbound transfer when the peer rejects
// or cancels it. It reports whether a matching transfer was active.
func (c *Client) cancelOutgoingFile(id uint32) bool {
	c.fileMu.Lock()
	defer c.fileMu.Unlock()
	if c.fileOutID != 0 && (id == 0 || c.fileOutID == id) {
		c.fileOutID = 0
		c.fileGen++
		return true
	}
	return false
}

// shape returns the client's desktop rectangle.
func (c *Client) shape() image.Rectangle { c.mu.Lock(); defer c.mu.Unlock(); return c.Shape }

// cursor returns the last reported cursor position on the client.
func (c *Client) cursor() image.Point { c.mu.Lock(); defer c.mu.Unlock(); return c.Cursor }

// setGeometry updates the client desktop rectangle and cursor.
func (c *Client) setGeometry(shape image.Rectangle, cursor image.Point) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Shape = shape
	c.Cursor = cursor
}

// sequence returns the clipboard sequence number last seen from this client.
func (c *Client) sequence() uint32 {
	c.clipboardMu.Lock()
	defer c.clipboardMu.Unlock()
	return c.lastSequence
}

// setSequence records the clipboard sequence number reported by this client.
func (c *Client) setSequence(seq uint32) {
	c.clipboardMu.Lock()
	c.lastSequence = seq
	c.clipboardMu.Unlock()
}

// Server is a primary computer on the wire protocol.
type Server struct {
	opts         Options
	log          *logging.Logger
	listener     transport.Listener
	quicListener transport.Listener
	configMu     sync.RWMutex
	clientsMu    sync.Mutex
	clients      map[string]*Client
	active       *Client
	primary      *Client
	position     image.Point
	remotePos    image.Point
	// remoteFX/remoteFY hold the fractional client cursor position so scaled
	// motion between screens of different sizes does not drift.
	remoteFX    float64
	remoteFY    float64
	lastPrimary image.Point
	seq         uint32
	stop        chan struct{}
	stopOnce    sync.Once
	closed      bool
	rules       []hotkey.Rule
	locked      bool
	lastSwitch  time.Time
	// posMu guards position, remotePos, lastPrimary and seq.
	posMu sync.Mutex
	// hotkeyMu guards hotkeysEnabled, pressedRules and prevComputer.
	hotkeyMu       sync.Mutex
	hotkeysEnabled bool
	pressedRules   map[hotkeyTrigger][]hotkey.Rule
	prevComputer   string
	// clipboardMu guards lastClipboard, the local clipboard contents last
	// applied or broadcast, so self-triggered change events are ignored.
	clipboardMu   sync.Mutex
	lastClipboard [protocol.ClipboardEnd][]byte
	fileTracker   *filetransfer.Tracker
	receivedFiles []filetransfer.ReceivedFile
}

// New creates a server.
func New(opts Options) *Server {
	if opts.Log == nil {
		opts.Log = logging.Default()
	}
	if opts.Input == nil {
		opts.Input = input.NewNoop()
	}
	if opts.Config == nil {
		opts.Config = serverconfig.New()
	}
	if opts.Settings == nil {
		opts.Settings = config.New()
	}
	if opts.ProtocolName == "" {
		opts.ProtocolName = "Barrier"
	}
	if opts.Port == 0 {
		opts.Port = 24800
	}
	if opts.MaxClipboardKB == 0 {
		opts.MaxClipboardKB = 100 * 1024
	}
	if opts.MaxClipboardKB > protocol.MaxClipboardSize/1024 {
		opts.MaxClipboardKB = protocol.MaxClipboardSize / 1024
	}
	if opts.MaxFileTransferKB == 0 {
		opts.MaxFileTransferKB = 16384 * 1024
	}
	if opts.MaxFileTransferKB > protocol.MaxFileTransferSize/1024 {
		opts.MaxFileTransferKB = protocol.MaxFileTransferSize / 1024
	}
	if opts.FileTransferDir == "" {
		opts.FileTransferDir = filepath.Join(os.TempDir(), "lan-mouse-received-files")
	}
	opts.ReceiveMode = filetransfer.NormalizeReceiveMode(opts.ReceiveMode)
	return &Server{opts: opts, log: opts.Log, clients: map[string]*Client{}, stop: make(chan struct{}), rules: opts.Hotkeys, hotkeysEnabled: true, pressedRules: map[hotkeyTrigger][]hotkey.Rule{}, fileTracker: filetransfer.NewTracker()}
}

func (s *Server) clipboardLimitBytes() uint64 { return uint64(s.opts.MaxClipboardKB) * 1024 }
func (s *Server) fileLimitBytes() uint64      { return uint64(s.opts.MaxFileTransferKB) * 1024 }

func safeConnDir(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	sum := sha256.Sum256([]byte(name))
	return fmt.Sprintf("%s-%x", b.String(), sum[:4])
}

// Start begins listening for secondary computers.
func (s *Server) Start() error {
	addr := strings.TrimSpace(s.opts.ListenAddr)
	if addr == "" {
		addr = fmt.Sprintf(":%d", s.opts.Port)
	} else if _, _, err := net.SplitHostPort(addr); err != nil {
		// A bare interface/host (e.g. "0.0.0.0" or "192.168.1.5") inherits the configured port.
		addr = net.JoinHostPort(addr, fmt.Sprint(s.opts.Port))
	}
	ln, err := transport.ListenTCP(addr, s.opts.TLSConfig)
	if err != nil {
		return err
	}
	s.listener = ln
	if s.opts.QUIC && s.opts.TLSConfig != nil {
		host, _, splitErr := net.SplitHostPort(addr)
		_, port, addrErr := net.SplitHostPort(ln.Addr().String())
		if splitErr == nil && addrErr == nil {
			quicAddr := net.JoinHostPort(host, port)
			qln, qerr := transport.ListenQUIC(quicAddr, s.opts.TLSConfig)
			if qerr != nil {
				s.log.Warn("quic listener failed; continuing with TCP only", "address", quicAddr, "error", qerr)
			} else {
				s.quicListener = qln
				go s.acceptLoop(qln)
				s.log.Info("listening for QUIC clients", "address", qln.Addr().String())
			}
		}
	}
	if dir := s.opts.FileTransferDir; dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	s.primary = &Client{Name: s.computerName(), Shape: s.opts.Input.Shape(), Cursor: center(s.opts.Input.Shape()), primary: true}
	s.active = s.primary
	go s.acceptLoop(ln)
	if ch := s.opts.Input.InputEvents(); ch != nil {
		go s.inputLoop(ch)
	}
	if ch := s.opts.Input.ClipboardChanged(); ch != nil {
		go s.clipboardLoop(ch)
	}
	s.position = center(s.opts.Input.Shape())
	s.lastPrimary = s.position
	_ = s.opts.Input.Enter(0)
	s.log.Info("listening for clients", "address", ln.Addr().String(), "protocol", s.opts.ProtocolName)
	return nil
}

// Addr returns the listening address.
func (s *Server) Addr() net.Addr {
	if s.listener == nil {
		return nil
	}
	return s.listener.Addr()
}

// currentConfig returns the active server configuration safely.
func (s *Server) currentConfig() *serverconfig.Config {
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	if s.opts.Config == nil {
		return serverconfig.New()
	}
	return s.opts.Config
}

// UpdateConfig hot-swaps the active links/computers configuration.
func (s *Server) UpdateConfig(cfg *serverconfig.Config) {
	if cfg == nil {
		return
	}
	rules, errs := hotkey.ParseRules(cfg.Hotkeys)
	for _, err := range errs {
		s.log.Warn("invalid hotkey rule", "error", err)
	}
	s.configMu.Lock()
	s.opts.Config = cfg
	s.rules = rules
	s.configMu.Unlock()
}

// currentRules returns a snapshot of the active hotkey rules.
func (s *Server) currentRules() []hotkey.Rule {
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	out := make([]hotkey.Rule, len(s.rules))
	copy(out, s.rules)
	return out
}

func (s *Server) computerName() string {
	if n := s.opts.Settings.GetDefaulted(config.KeyCoreComputerName); n != "" {
		return config.ComputerName(n)
	}
	return config.ComputerName("")
}
func center(r image.Rectangle) image.Point { return image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }

func (s *Server) addReceivedFiles(id uint32, peer string, files []string, pending bool) {
	if len(files) == 0 {
		return
	}
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	out := make([]filetransfer.ReceivedFile, 0, len(s.receivedFiles)+1)
	for _, rf := range s.receivedFiles {
		if rf.ID != id {
			out = append(out, rf)
		}
	}
	out = append(out, filetransfer.ReceivedFile{ID: id, Peer: peer, Files: append([]string(nil), files...), At: time.Now(), Pending: pending})
	s.receivedFiles = out
}

// AcceptReceivedFile marks a pending inbound transfer as accepted.
func (s *Server) AcceptReceivedFile(id uint32) bool {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	for i := range s.receivedFiles {
		if s.receivedFiles[i].ID == id {
			s.receivedFiles[i].Pending = false
			return true
		}
	}
	return false
}

// RejectReceivedFile removes a pending inbound transfer and deletes its
// received files.
func (s *Server) RejectReceivedFile(id uint32) error {
	s.clientsMu.Lock()
	var files []string
	out := make([]filetransfer.ReceivedFile, 0, len(s.receivedFiles))
	for _, rf := range s.receivedFiles {
		if rf.ID == id {
			files = append([]string(nil), rf.Files...)
			continue
		}
		out = append(out, rf)
	}
	s.receivedFiles = out
	s.clientsMu.Unlock()
	if len(files) == 0 {
		return nil
	}
	return filetransfer.RemoveReceived(files)
}

// ReceivedFiles returns the most recent completed inbound file transfers.
func (s *Server) ReceivedFiles() []filetransfer.ReceivedFile {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	out := make([]filetransfer.ReceivedFile, len(s.receivedFiles))
	copy(out, s.receivedFiles)
	return out
}

func (s *Server) computer(name string) *Client {
	if name == s.computerName() || name == "" {
		return s.primary
	}
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	return s.clients[name]
}

// Stop closes all client connections and listeners.
func (s *Server) Stop() error {
	var err error
	s.stopOnce.Do(func() {
		s.setLocalSuppressed(false)
		close(s.stop)
		if s.listener != nil {
			err = s.listener.Close()
		}
		if s.quicListener != nil {
			_ = s.quicListener.Close()
		}
		s.clientsMu.Lock()
		for _, c := range s.clients {
			if c.Conn != nil {
				_ = c.send(protocol.Simple(protocol.MsgCClose))
				_ = c.Conn.Close()
			}
		}
		s.closed = true
		s.clientsMu.Unlock()
	})
	return err
}

func (s *Server) acceptLoop(ln transport.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-s.stop:
				return
			default:
				s.log.Warn("accept failed", "error", err)
				continue
			}
		}
		go s.handleConnection(conn)
	}
}

func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()
	// Server sends hello first.
	if err := protocol.WritePacket(conn, protocol.Hello(s.opts.ProtocolName, protocol.MajorVersion, protocol.MinorVersion)); err != nil {
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	payload, err := protocol.ReadPacket(conn)
	if err != nil {
		return
	}
	name, major, minor, clientName, err := protocol.ParseHelloBack(payload)
	if err != nil || name == "" {
		s.log.Warn("bad client hello", "error", err)
		return
	}
	if major != protocol.MajorVersion || minor > protocol.MinorVersion {
		_ = protocol.WritePacket(conn, protocol.Incompatible(protocol.MajorVersion, protocol.MinorVersion))
		return
	}
	cn := strings.TrimSpace(clientName)
	if !serverconfig.ValidName(cn) {
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgEUnknown))
		return
	}
	if canonical := s.currentConfig().Resolve(cn); canonical != "" {
		cn = canonical
	}
	if strings.EqualFold(cn, s.computerName()) {
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgEBusy))
		return
	}
	s.clientsMu.Lock()
	_, exists := s.clients[cn]
	s.clientsMu.Unlock()
	if exists {
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgEBusy))
		return
	}

	// Ask for client geometry (QINF). The client replies with DINF.
	if err := protocol.WritePacket(conn, protocol.Simple(protocol.MsgQInfo)); err != nil {
		return
	}
	var infoPayload []byte
	for {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		p, err := protocol.ReadPacket(conn)
		if err != nil {
			return
		}
		if len(p) < 4 {
			return
		}
		code := string(p[:4])
		if code == "DINF" {
			infoPayload = p
			break
		}
		switch code {
		case "CALV", "CNOP":
			continue
		case "EBAD":
			return
		default:
			return
		}
	}
	r := protocol.NewReader(infoPayload[4:])
	x, e1 := r.U16()
	y, e2 := r.U16()
	w, e3 := r.U16()
	h, e4 := r.U16()
	_, e5 := r.U16()
	mx, e6 := r.U16()
	my, e7 := r.U16()
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || e7 != nil || int16(w) <= 0 || int16(h) <= 0 {
		return
	}
	client := &Client{Name: cn, Conn: conn, Version: minor}
	shape := image.Rect(int(int16(x)), int(int16(y)), int(int16(x))+int(int16(w)), int(int16(y))+int(int16(h)))
	cursor := image.Pt(int(int16(mx)), int(int16(my)))
	if !cursor.In(shape) {
		cursor = center(shape)
	}
	client.setGeometry(shape, cursor)
	s.clientsMu.Lock()
	if _, exists := s.clients[cn]; exists {
		s.clientsMu.Unlock()
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgEBusy))
		return
	}
	s.clients[cn] = client
	s.clientsMu.Unlock()
	client.clipboardAssembler.Limit = s.clipboardLimitBytes()
	client.fileReceiver = filetransfer.NewReceiver(filepath.Join(s.opts.FileTransferDir, safeConnDir(cn)), s.fileLimitBytes())
	if s.opts.ReceiveMode == filetransfer.ReceiveModeForce && s.opts.ReceiveDir != "" {
		client.fileReceiver.SaveDir = s.opts.ReceiveDir
	}
	client.fileReceiver.OnStart = func(id uint32, total uint64, fileCount int) {
		s.fileTracker.Start(id, filetransfer.DirectionReceive, cn, total, fileCount)
	}
	client.fileReceiver.OnProgress = func(id uint32, done, total uint64, current string, fileIndex int) {
		s.fileTracker.Update(id, filetransfer.DirectionReceive, done, current, fileIndex)
	}
	client.fileReceiver.OnComplete = func(id uint32, files []string) {
		s.addReceivedFiles(id, cn, files, s.opts.ReceiveMode == filetransfer.ReceiveModeConfirm)
	}
	// Acknowledge DINF and send options (CROP then DSOP) in protocol order.
	if err := protocol.WritePacket(conn, protocol.Simple(protocol.MsgCInfoAck)); err != nil {
		s.removeClient(client)
		return
	}
	s.log.Info("client connected", "name", cn, "version", fmt.Sprintf("%d.%d", major, minor))
	s.sendOptions(client)
	if s.opts.OnClientConnected != nil {
		s.opts.OnClientConnected(cn, shape)
	}
	go s.fireConnectHotkeys(cn)
	_ = conn.SetReadDeadline(time.Time{})
	done := make(chan struct{})
	if minor >= 3 {
		go s.keepAlive(client, done)
	}
	client.readLoop(s)
	close(done)
	if client.fileReceiver != nil {
		client.fileReceiver.Close()
	}
	s.fileTracker.FinishActive(filetransfer.DirectionReceive, cn, filetransfer.TransferCanceled, "disconnected")
	s.fileTracker.FinishActive(filetransfer.DirectionSend, cn, filetransfer.TransferCanceled, "disconnected")
	s.removeClient(client)
}

func (s *Server) heartbeatInterval() time.Duration {
	ms := s.opts.Settings.IntDefaulted(config.KeyServerHeartbeat)
	if ms < 1000 {
		ms = 5000
	}
	return time.Duration(ms) * time.Millisecond
}

func (s *Server) keepAlive(c *Client, done <-chan struct{}) {
	interval := s.heartbeatInterval()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-s.stop:
			return
		case <-t.C:
			if err := c.send(protocol.Simple(protocol.MsgCKeepAlive)); err != nil {
				return
			}
		}
	}
}

func (s *Server) removeClient(c *Client) {
	s.clientsMu.Lock()
	delete(s.clients, c.Name)
	wasActive := s.active == c
	if wasActive {
		s.active = s.primary
		s.opts.Input.Enter(0)
	}
	s.clientsMu.Unlock()
	if wasActive {
		s.setLocalSuppressed(false)
	}
	s.log.Info("client disconnected", "name", c.Name)
}

// setLocalSuppressed asks the input backend to swallow local physical input
// while a remote computer drives the cursor and keyboard. On the server the
// cursor is also captured so physical motion becomes relative deltas; a plain
// SuppressLocal would swallow motion without ever reporting it.
func (s *Server) setLocalSuppressed(v bool) {
	if cap, ok := s.opts.Input.(input.CursorCapturer); ok {
		cap.CaptureCursor(v)
		return
	}
	if sup, ok := s.opts.Input.(input.Suppressor); ok {
		sup.SuppressLocal(v)
	}
}

func (c *Client) send(payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.Conn == nil {
		return io.ErrClosedPipe
	}
	return protocol.WritePacket(c.Conn, payload)
}

// sendChunked sends a complete chunked clipboard transfer while holding the
// connection write lock, so no other message can interleave with the chunks.
func (c *Client) sendChunked(id uint8, seq uint32, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.Conn == nil {
		return io.ErrClosedPipe
	}
	return protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(c.Conn, p) }, id, seq, data)
}

// sendClipboard announces a clipboard grab and sends its data atomically with
// respect to other writers on the connection.
func (c *Client) sendClipboard(id uint8, seq uint32, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.Conn == nil {
		return io.ErrClosedPipe
	}
	if err := protocol.WritePacket(c.Conn, protocol.ClipboardGrab(id, seq)); err != nil {
		return err
	}
	return protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(c.Conn, p) }, id, seq, data)
}

func (s *Server) sendOptions(c *Client) {
	opts := []uint32{
		protocol.OptionClipboardSharing, boolValue(s.opts.ClipboardEnabled),
		protocol.OptionClipboardSharingSize, uint32(s.opts.MaxClipboardKB),
		protocol.OptionFileTransfer, 1,
		protocol.OptionFileTransferLimit, uint32(s.opts.MaxFileTransferKB),
		protocol.OptionRelativeMouseMoves, boolValue(s.opts.RelativeMoves),
		protocol.OptionHeartbeat, uint32(s.heartbeatInterval() / time.Millisecond),
		protocol.OptionDefaultLockToComputerState, boolValue(s.opts.Settings.BoolDefaulted(config.KeyServerDefaultLock)),
		protocol.OptionDisableLockToComputer, boolValue(s.opts.Settings.BoolDefaulted(config.KeyServerDisableLock)),
	}
	if s.opts.Settings.BoolDefaulted(config.KeyServerEnableSwitchDelay) {
		opts = append(opts, protocol.OptionComputerSwitchDelay, uint32(s.opts.Settings.IntDefaulted(config.KeyServerSwitchDelay)))
	}
	if s.opts.Settings.BoolDefaulted(config.KeyServerEnableSwitchDoubleTap) {
		opts = append(opts, protocol.OptionComputerSwitchTwoTap, uint32(s.opts.Settings.IntDefaulted(config.KeyServerSwitchDoubleTap)))
	}
	c.send(protocol.Simple(protocol.MsgCResetOptions))
	c.send(protocol.SetOptions(opts))
}

func (c *Client) readLoop(s *Server) {
	for {
		if c.Version >= 3 {
			_ = c.Conn.SetReadDeadline(time.Now().Add(3 * s.heartbeatInterval()))
		}
		payload, err := protocol.ReadPacket(c.Conn)
		if err != nil {
			return
		}
		if !c.readLoopFrame(s, payload) {
			return
		}
	}
}

// readLoopFrame dispatches one inbound packet. Keeping it separate from the
// socket read loop lets tests exercise protocol handling without a live socket.
func (c *Client) readLoopFrame(s *Server, payload []byte) bool {
	if len(payload) < 4 {
		return false
	}
	code := string(payload[:4])
	switch code {
	case "DINF":
		r := protocol.NewReader(payload[4:])
		x, e1 := r.U16()
		y, e2 := r.U16()
		w, e3 := r.U16()
		h, e4 := r.U16()
		_, e5 := r.U16()
		mx, e6 := r.U16()
		my, e7 := r.U16()
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || e7 != nil || int16(w) <= 0 || int16(h) <= 0 {
			return false
		}
		shape := image.Rect(int(int16(x)), int(int16(y)), int(int16(x))+int(int16(w)), int(int16(y))+int(int16(h)))
		cursor := image.Pt(int(int16(mx)), int(int16(my)))
		if !cursor.In(shape) {
			cursor = center(shape)
		}
		c.setGeometry(shape, cursor)
		c.send(protocol.Simple(protocol.MsgCInfoAck))
		if s.opts.OnClientGeometry != nil {
			s.opts.OnClientGeometry(c.Name, shape)
		}
	case "QINF":
		s.sendInfo(c)
	case "CIAK", "CNOP", "CALV":
		// CALV is echoed by the client; receiving it proves liveness.
		return true
	case "CFTR":
		if len(payload) >= 5 && payload[4] == 1 {
			c.setFileCapable(true)
		}
	case "CCLP":
		if c.Version < 6 || !s.opts.ClipboardEnabled {
			return true
		}
		if len(payload) >= 9 {
			id := payload[4]
			seq := uint32(payload[5])<<24 | uint32(payload[6])<<16 | uint32(payload[7])<<8 | uint32(payload[8])
			// CCLP is a text/HTML clipboard announcement. File transfers use
			// DFTR, so it must not abort an in-flight file receive.
			s.grabClipboard(c, id, seq)
		}
	case "DFTR":
		if c.fileReceiver == nil || !c.supportsFiles() {
			return true
		}
		ev := c.fileReceiver.Handle(payload)
		if ev.Err != nil {
			s.log.Warn("file transfer rejected", "client", c.Name, "transfer", ev.TransferID, "error", ev.Err)
			s.fileTracker.Finish(ev.TransferID, filetransfer.DirectionReceive, filetransfer.TransferFailed, ev.Err.Error())
			if ev.Cancel {
				_ = c.send(protocol.FileCancelMessage(ev.TransferID))
			}
			return true
		}
		if ev.PeerCancel {
			if c.cancelOutgoingFile(ev.TransferID) {
				s.fileTracker.Finish(ev.TransferID, filetransfer.DirectionSend, filetransfer.TransferCanceled, "")
			}
			return true
		}
		if ev.Complete {
			s.fileTracker.Finish(ev.TransferID, filetransfer.DirectionReceive, filetransfer.TransferDone, "")
		}
	case "DCLP":
		if c.Version < 6 || !s.opts.ClipboardEnabled {
			return true
		}
		complete, err := c.clipboardAssembler.Add(payload)
		if err != nil {
			c.clipboardAssembler.Reset()
			s.log.Warn("clipboard transfer rejected", "client", c.Name, "error", err)
			return true
		}
		if !complete {
			return true
		}
		id := c.clipboardAssembler.ID
		clip, err := protocol.UnmarshalClipboard(c.clipboardAssembler.Data.Bytes(), 0)
		c.clipboardAssembler.Reset()
		if err != nil {
			s.log.Warn("clipboard decode failed", "client", c.Name, "error", err)
			return true
		}
		c.clipboardMu.Lock()
		c.clipboard[id] = *clip
		c.clipboardMu.Unlock()
		s.applyRemoteClipboard(id, clip)
		s.broadcastClipboard(c, id, clip)
	case "EBAD":
		return false
	}
	return true
}

func boolValue(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func (s *Server) sendInfo(c *Client) {
	r := s.opts.Input.Shape()
	x, y := s.opts.Input.CursorPos()
	c.send(protocol.Info(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), 0, int32(x), int32(y)))
}

func (s *Server) grabClipboard(c *Client, id uint8, seq uint32) {
	if id >= protocol.ClipboardEnd {
		return
	}
	c.setSequence(seq)
	s.clientsMu.Lock()
	targets := make([]*Client, 0, len(s.clients))
	for _, other := range s.clients {
		if other != c && other.Version >= 6 {
			targets = append(targets, other)
		}
	}
	s.clientsMu.Unlock()
	for _, other := range targets {
		_ = other.send(protocol.ClipboardGrab(id, seq))
	}
}

func (s *Server) broadcastClipboard(from *Client, id uint8, clip *protocol.Clipboard) {
	if !s.opts.ClipboardEnabled {
		return
	}
	data := clip.Marshal()
	if uint64(len(data)) > s.clipboardLimitBytes() {
		s.log.Warn("clipboard data exceeds limit; not broadcasting", "bytes", len(data), "limit", s.clipboardLimitBytes())
		return
	}
	s.clientsMu.Lock()
	targets := make([]*Client, 0, len(s.clients))
	for _, c := range s.clients {
		if c != from && c.Version >= 6 {
			targets = append(targets, c)
		}
	}
	s.clientsMu.Unlock()
	for _, c := range targets {
		_ = c.sendClipboard(id, c.sequence(), data)
	}
}

// applyRemoteClipboard installs clipboard data received from a client on the
// primary computer's local clipboard. The data is recorded as the last local
// clipboard so the backend's self-triggered change event is ignored instead of
// echoing the data back to the clients.
func (s *Server) applyRemoteClipboard(id uint8, clip *protocol.Clipboard) {
	total := uint64(0)
	for f := uint32(0); f < protocol.TotalFormats; f++ {
		if clip.Has(f) {
			total += uint64(len(clip.Get(f)))
		}
	}
	if total > s.clipboardLimitBytes() {
		s.log.Warn("remote clipboard exceeds limit; ignored", "bytes", total, "limit", s.clipboardLimitBytes())
		return
	}
	if s.primary != nil {
		s.primary.clipboardMu.Lock()
		s.primary.clipboard[id] = *clip
		s.primary.clipboardMu.Unlock()
	}
	s.clipboardMu.Lock()
	for f := uint32(0); f < protocol.TotalFormats; f++ {
		if clip.Has(f) && f < uint32(len(s.lastClipboard)) {
			s.lastClipboard[f] = append([]byte(nil), clip.Get(f)...)
		}
	}
	s.clipboardMu.Unlock()
	s.log.Debug("remote clipboard applied", "id", id, "bytes", len(clip.Get(0)))
	for f := uint32(0); f < protocol.TotalFormats; f++ {
		if clip.Has(f) {
			_ = s.opts.Input.SetClipboard(f, clip.Get(f))
		}
	}
}

func (s *Server) startFileSend(c *Client, snap *filetransfer.Snapshot) {
	gen := c.nextFileGen()
	go func() {
		c.fileSendMu.Lock()
		defer c.fileSendMu.Unlock()
		if !c.fileGenCurrent(gen) {
			return
		}
		id := filetransfer.NewTransferID()
		s.fileTracker.Start(id, filetransfer.DirectionSend, c.Name, snap.Total, len(snap.Files))
		c.setOutFileID(id)
		err := snap.SendWithProgress(id, c.send, func() bool { return !c.fileGenCurrent(gen) }, func(done, total uint64, current string, fileIndex int) {
			s.fileTracker.Update(id, filetransfer.DirectionSend, done, current, fileIndex)
		})
		c.clearOutFileID(id)
		if err != nil {
			state := filetransfer.TransferFailed
			if errors.Is(err, filetransfer.ErrCanceled) {
				state = filetransfer.TransferCanceled
				s.log.Info("file send canceled", "client", c.Name, "transfer", id)
			} else {
				s.log.Warn("file send failed", "client", c.Name, "transfer", id, "error", err)
			}
			s.fileTracker.Finish(id, filetransfer.DirectionSend, state, err.Error())
			return
		}
		s.fileTracker.Finish(id, filetransfer.DirectionSend, filetransfer.TransferDone, "")
		s.log.Info("files sent", "client", c.Name, "files", len(snap.Files), "bytes", snap.Total)
	}()
}

func (s *Server) clipboardLoop(ch <-chan uint32) {
	for {
		select {
		case <-s.stop:
			return
		case id := <-ch:
			if !s.opts.ClipboardEnabled {
				continue
			}
			if id >= protocol.ClipboardEnd {
				continue
			}
			data, err := s.opts.Input.Clipboard(id)
			if err != nil || len(data) == 0 {
				continue
			}
			if uint64(len(data)) > s.clipboardLimitBytes() {
				s.log.Warn("local clipboard exceeds limit; skipped", "id", id, "bytes", len(data), "limit", s.clipboardLimitBytes())
				continue
			}
			// Ignore notifications caused by installing remote clipboard data
			// locally; otherwise the two ends would echo forever.
			s.clipboardMu.Lock()
			same := string(data) == string(s.lastClipboard[id])
			if !same {
				s.lastClipboard[id] = append([]byte(nil), data...)
			}
			s.clipboardMu.Unlock()
			if same {
				continue
			}
			s.log.Debug("local clipboard changed", "id", id, "bytes", len(data))
			clip := &protocol.Clipboard{}
			clip.Set(id, data)
			if s.primary != nil {
				s.primary.clipboardMu.Lock()
				s.primary.clipboard[id] = *clip
				s.primary.clipboardMu.Unlock()
			}
			payload := clip.Marshal()
			if uint64(len(payload)) > s.clipboardLimitBytes() {
				s.log.Warn("local clipboard payload exceeds limit; skipped", "bytes", len(payload), "limit", s.clipboardLimitBytes())
				continue
			}
			s.clientsMu.Lock()
			targets := make([]*Client, 0, len(s.clients))
			for _, c := range s.clients {
				if c.Version >= 6 {
					targets = append(targets, c)
				}
			}
			s.clientsMu.Unlock()
			for _, c := range targets {
				_ = c.sendClipboard(uint8(id), c.sequence(), payload)
			}
		}
	}
}

func (s *Server) inputLoop(ch <-chan input.Event) {
	for {
		select {
		case <-s.stop:
			return
		case ev := <-ch:
			s.handleEvent(ev)
		}
	}
}

func (s *Server) handleEvent(ev input.Event) {
	if s.matchHotkey(ev) {
		return
	}
	s.clientsMu.Lock()
	active := s.active
	s.clientsMu.Unlock()
	if active == nil {
		return
	}
	if active.primary {
		switch ev.Kind {
		case input.EventMouseMove:
			s.onPrimaryMove(ev.X, ev.Y)
		case input.EventWheel:
			s.sendToActive(protocol.MouseWheel(active.Version, int32(ev.WheelX), int32(ev.WheelY)))
		case input.EventKeyDown:
			s.sendToActive(protocol.KeyDown(active.Version, ev.Key.KeyID, ev.Key.Mask, ev.Key.Button, ev.Key.Lang))
		case input.EventKeyUp:
			s.sendToActive(protocol.KeyUp(active.Version, ev.Key.KeyID, ev.Key.Mask, ev.Key.Button))
		case input.EventKeyRepeat:
			s.sendToActive(protocol.KeyRepeat(active.Version, ev.Key.KeyID, ev.Key.Mask, ev.Key.Repeat, ev.Key.Button, ev.Key.Lang))
		case input.EventMouseDown:
			s.sendToActive(protocol.MouseDown(uint8(ev.Button)))
		case input.EventMouseUp:
			s.sendToActive(protocol.MouseUp(uint8(ev.Button)))
		}
		return
	}
	switch ev.Kind {
	case input.EventMouseMove:
		s.onSecondaryMove(ev.X, ev.Y, active)
	case input.EventKeyDown:
		active.send(protocol.KeyDown(active.Version, ev.Key.KeyID, ev.Key.Mask, ev.Key.Button, ev.Key.Lang))
	case input.EventKeyUp:
		active.send(protocol.KeyUp(active.Version, ev.Key.KeyID, ev.Key.Mask, ev.Key.Button))
	case input.EventKeyRepeat:
		active.send(protocol.KeyRepeat(active.Version, ev.Key.KeyID, ev.Key.Mask, ev.Key.Repeat, ev.Key.Button, ev.Key.Lang))
	case input.EventMouseDown:
		active.send(protocol.MouseDown(uint8(ev.Button)))
	case input.EventMouseUp:
		active.send(protocol.MouseUp(uint8(ev.Button)))
	case input.EventWheel:
		active.send(protocol.MouseWheel(active.Version, int32(ev.WheelX), int32(ev.WheelY)))
	}
}

func (s *Server) onSecondaryMove(x, y int, active *Client) {
	shape := active.shape()
	if shape.Empty() {
		shape = image.Rect(0, 0, 1920, 1080)
	}
	primary := s.opts.Input.Shape()
	scaleX, scaleY := 1.0, 1.0
	if primary.Dx() > 0 && shape.Dx() > 0 {
		scaleX = float64(shape.Dx()) / float64(primary.Dx())
	}
	if primary.Dy() > 0 && shape.Dy() > 0 {
		scaleY = float64(shape.Dy()) / float64(primary.Dy())
	}

	s.posMu.Lock()
	dx, dy := x-s.lastPrimary.X, y-s.lastPrimary.Y
	s.lastPrimary = image.Pt(x, y)
	if dx == 0 && dy == 0 {
		s.posMu.Unlock()
		return
	}
	s.remoteFX += float64(dx) * scaleX
	s.remoteFY += float64(dy) * scaleY
	pos := image.Pt(int(math.Round(s.remoteFX)), int(math.Round(s.remoteFY)))
	s.remotePos = pos
	s.posMu.Unlock()
	if pos.X < shape.Min.X || pos.X >= shape.Max.X || pos.Y < shape.Min.Y || pos.Y >= shape.Max.Y {
		s.handleSecondaryExit(active, shape, pos)
		return
	}
	// Absolute moves keep the real client cursor identical to the server's
	// model: relative SendInput deltas are pointer-accelerated on Windows and
	// drift out of sync, making parts of the client screen unreachable.
	if s.log != nil {
		s.log.Debug("secondary move", "client", active.Name, "x", pos.X, "y", pos.Y, "dx", dx, "dy", dy)
	}
	active.send(protocol.MouseMove(int32(pos.X), int32(pos.Y)))
}

// edgeFraction returns the normalised 0..1 position of coord along an edge
// spanning span pixels starting at min.
func edgeFraction(coord, min, span int) float64 {
	if span <= 1 {
		return 0.5
	}
	f := float64(coord-min) / float64(span-1)
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return f
}

// primaryReturnPoint picks where the local cursor reappears after leaving a
// secondary across exitDir. The secondary lies on that side of the primary, so
// the primary's facing edge is the opposite side, nudged one pixel inward so
// incidental motion along the edge does not immediately re-enter the secondary.
func primaryReturnPoint(r image.Rectangle, exitDir serverconfig.Direction, frac float64) image.Point {
	if r.Empty() {
		return image.Point{}
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	x := r.Min.X + int(math.Round(frac*float64(r.Dx()-1)))
	y := r.Min.Y + int(math.Round(frac*float64(r.Dy()-1)))
	switch exitDir {
	case serverconfig.Left: // primary is left of the secondary: enter on its right edge
		x = r.Max.X - 2
	case serverconfig.Right: // primary is right of the secondary: enter on its left edge
		x = r.Min.X + 1
	case serverconfig.Top: // primary is above the secondary: enter on its bottom edge
		y = r.Max.Y - 2
	case serverconfig.Bottom: // primary is below the secondary: enter on its top edge
		y = r.Min.Y + 1
	}
	if x < r.Min.X {
		x = r.Min.X
	}
	if x >= r.Max.X {
		x = r.Max.X - 1
	}
	if y < r.Min.Y {
		y = r.Min.Y
	}
	if y >= r.Max.Y {
		y = r.Max.Y - 1
	}
	return image.Pt(x, y)
}

// exitEdge classifies an out-of-bounds remote cursor position into the edge
// that was crossed and the 0..1 fraction along that edge.
func exitEdge(shape image.Rectangle, pos image.Point) (serverconfig.Direction, float64) {
	switch {
	case pos.X < shape.Min.X:
		return serverconfig.Left, edgeFraction(pos.Y, shape.Min.Y, shape.Dy())
	case pos.X >= shape.Max.X:
		return serverconfig.Right, edgeFraction(pos.Y, shape.Min.Y, shape.Dy())
	case pos.Y < shape.Min.Y:
		return serverconfig.Top, edgeFraction(pos.X, shape.Min.X, shape.Dx())
	default:
		return serverconfig.Bottom, edgeFraction(pos.X, shape.Min.X, shape.Dx())
	}
}

func oppositeDirection(d serverconfig.Direction) serverconfig.Direction {
	switch d {
	case serverconfig.Left:
		return serverconfig.Right
	case serverconfig.Right:
		return serverconfig.Left
	case serverconfig.Top:
		return serverconfig.Bottom
	default:
		return serverconfig.Top
	}
}

// reverseLinkFraction resolves a secondary -> primary exit using only the
// primary -> secondary link (configs that don't declare the mirrored link).
// The exit position is mapped from the secondary's destination interval back
// onto the primary's source interval.
func reverseLinkFraction(cfg *serverconfig.Config, primaryName, clientName string, exitDir serverconfig.Direction, frac float64) (float64, bool) {
	p := cfg.Resolve(primaryName)
	c := cfg.Resolve(clientName)
	want := oppositeDirection(exitDir)
	for _, l := range cfg.Links {
		if l.Computer != p || l.Target != c || l.Side != want {
			continue
		}
		if frac < l.Dst.Start || frac > l.Dst.End {
			continue
		}
		t := 0.0
		if l.Dst.End > l.Dst.Start {
			t = (frac - l.Dst.Start) / (l.Dst.End - l.Dst.Start)
		}
		return l.Src.Start + t*(l.Src.End-l.Src.Start), true
	}
	return 0, false
}

// entryPoint returns the pixel where the cursor enters a neighbor screen after
// crossing exitDir at mapped fraction along the shared edge.
func entryPoint(shape image.Rectangle, exitDir serverconfig.Direction, mapped float64) image.Point {
	if shape.Empty() {
		shape = image.Rect(0, 0, 1920, 1080)
	}
	if mapped < 0 {
		mapped = 0
	}
	if mapped > 1 {
		mapped = 1
	}
	var x, y int
	if exitDir == serverconfig.Left || exitDir == serverconfig.Right {
		if exitDir == serverconfig.Right {
			x = shape.Min.X
		} else {
			x = shape.Max.X - 1
		}
		y = shape.Min.Y + int(math.Round(mapped*float64(shape.Dy()-1)))
	} else {
		if exitDir == serverconfig.Bottom {
			y = shape.Min.Y
		} else {
			y = shape.Max.Y - 1
		}
		x = shape.Min.X + int(math.Round(mapped*float64(shape.Dx()-1)))
	}
	return image.Pt(x, y)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// handleSecondaryExit routes the cursor when it leaves a secondary screen.
// Only a linked neighbor in the exit direction is a valid destination; with no
// neighbor the cursor is pinned to the edge pixel so it never wraps around to
// an unrelated side of the topology.
func (s *Server) handleSecondaryExit(active *Client, shape image.Rectangle, pos image.Point) {
	exitDir, frac := exitEdge(shape, pos)
	cfg := s.currentConfig()
	var dest *Client
	mapped := 0.0
	if name, m, ok := cfg.Neighbor(active.Name, exitDir, frac); ok {
		dest = s.computer(name)
		mapped = m
	} else if m, ok := reverseLinkFraction(cfg, s.computerName(), active.Name, exitDir, frac); ok {
		dest = s.primary
		mapped = m
	}
	if dest != nil && dest != active {
		if dest.primary {
			s.returnToPrimary(active, exitDir, mapped)
		} else {
			pt := entryPoint(dest.shape(), exitDir, mapped)
			s.switchToAt(dest, pt.X, pt.Y)
		}
		return
	}
	pt := image.Pt(
		clampInt(pos.X, shape.Min.X, shape.Max.X-1),
		clampInt(pos.Y, shape.Min.Y, shape.Max.Y-1),
	)
	s.posMu.Lock()
	s.remotePos = pt
	s.remoteFX, s.remoteFY = float64(pt.X), float64(pt.Y)
	s.posMu.Unlock()
	s.log.Debug("secondary cursor hit unlinked edge", "client", active.Name, "dir", exitDir.Name(), "x", pt.X, "y", pt.Y)
	active.send(protocol.MouseMove(int32(pt.X), int32(pt.Y)))
}

// returnToPrimary hands control back to the primary when the remote cursor
// leaves the secondary across an edge linked to the primary, placing the local
// cursor on the facing primary edge at the mapped position.
func (s *Server) returnToPrimary(active *Client, exitDir serverconfig.Direction, mapped float64) {
	s.log.Info("secondary cursor returned to primary", "client", active.Name, "dir", exitDir.Name())
	active.send(protocol.Simple(protocol.MsgCLeave))
	s.clientsMu.Lock()
	s.active = s.primary
	s.clientsMu.Unlock()
	s.setLocalSuppressed(false)

	pt := primaryReturnPoint(s.opts.Input.Shape(), exitDir, mapped)
	s.posMu.Lock()
	s.position = pt
	s.lastPrimary = pt
	s.remotePos = pt
	s.remoteFX, s.remoteFY = float64(pt.X), float64(pt.Y)
	s.posMu.Unlock()
	_ = s.opts.Input.MoveCursor(pt.X, pt.Y)
}

func (s *Server) sendToActive(payload []byte) {
	s.clientsMu.Lock()
	c := s.active
	s.clientsMu.Unlock()
	if c != nil && !c.primary {
		c.send(payload)
	}
}

func (s *Server) onPrimaryMove(x, y int) {
	r := s.opts.Input.Shape()
	s.posMu.Lock()
	s.position = image.Pt(x, y)
	s.posMu.Unlock()
	// Cursor coordinates are clamped to [Min, Max-1], so the outermost pixel of
	// an edge is the trigger for crossing to a linked neighbor.
	maxX, maxY := r.Max.X-1, r.Max.Y-1
	var dir serverconfig.Direction
	switch {
	case x <= r.Min.X:
		dir = serverconfig.Left
	case x >= maxX:
		dir = serverconfig.Right
	case y <= r.Min.Y:
		dir = serverconfig.Top
	case y >= maxY:
		dir = serverconfig.Bottom
	default:
		s.clientsMu.Lock()
		if s.active != nil && !s.active.primary {
			s.active.send(protocol.MouseMove(int32(x), int32(y)))
		}
		s.clientsMu.Unlock()
		return
	}
	// Left/right edges are vertical, so the shared-edge position runs along y;
	// top/bottom edges are horizontal and run along x.
	pos := 0.5
	if dir == serverconfig.Left || dir == serverconfig.Right {
		if r.Dy() > 1 {
			pos = float64(y-r.Min.Y) / float64(r.Dy()-1)
		}
	} else {
		if r.Dx() > 1 {
			pos = float64(x-r.Min.X) / float64(r.Dx()-1)
		}
	}
	if pos < 0 {
		pos = 0
	}
	if pos > 1 {
		pos = 1
	}
	name, mapped, ok := s.currentConfig().Neighbor(s.computerName(), dir, pos)
	if !ok {
		return
	}
	dest := s.computer(name)
	if dest == nil || dest.primary {
		return
	}
	s.log.Debug("primary edge crossing", "dir", dir.Name(), "pos", pos, "neighbor", name, "mapped", mapped)
	shape := dest.shape()
	if shape.Empty() {
		shape = image.Rect(0, 0, 1920, 1080)
	}
	var ex, ey int
	if dir == serverconfig.Left || dir == serverconfig.Right {
		switch dir {
		case serverconfig.Right:
			ex = shape.Min.X
		case serverconfig.Left:
			ex = shape.Max.X - 1
		}
		ey = shape.Min.Y + int(mapped*float64(shape.Dy()-1))
	} else {
		switch dir {
		case serverconfig.Bottom:
			ey = shape.Min.Y
		case serverconfig.Top:
			ey = shape.Max.Y - 1
		}
		ex = shape.Min.X + int(mapped*float64(shape.Dx()-1))
	}
	s.switchToAt(dest, ex, ey)
}

// Locked reports whether the cursor is locked to the active computer.
func (s *Server) Locked() bool { s.clientsMu.Lock(); defer s.clientsMu.Unlock(); return s.locked }

// JumpTo switches to a named computer if it is connected (or is this host).
func (s *Server) JumpTo(name string) bool {
	if r := s.currentConfig().Resolve(name); r != "" {
		name = r
	}
	s.clientsMu.Lock()
	dest := s.clients[name]
	if dest == nil && s.primary != nil && strings.EqualFold(name, s.primary.Name) {
		dest = s.primary
	}
	active := s.active
	s.clientsMu.Unlock()
	if dest == nil || dest == active {
		return false
	}
	return s.switchTo(dest)
}

func (s *Server) previousComputer() bool {
	s.hotkeyMu.Lock()
	prev := s.prevComputer
	s.hotkeyMu.Unlock()
	if prev == "" {
		return false
	}
	return s.JumpTo(prev)
}

// SwitchDirection moves to the linked neighbor in a direction.
func (s *Server) SwitchDirection(dir serverconfig.Direction) bool {
	s.clientsMu.Lock()
	active := s.active
	s.clientsMu.Unlock()
	if active == nil {
		return false
	}
	name, _, ok := s.currentConfig().Neighbor(active.Name, dir, 0.5)
	if !ok {
		return false
	}
	return s.JumpTo(name)
}

// ToggleLock toggles cursor lock-to-computer mode.
func (s *Server) ToggleLock() bool {
	s.clientsMu.Lock()
	s.locked = !s.locked
	v := s.locked
	s.clientsMu.Unlock()
	return v
}

func (s *Server) switchTo(dest *Client) bool { c := dest.cursor(); return s.switchToAt(dest, c.X, c.Y) }

func (s *Server) switchToAt(dest *Client, x, y int) bool {
	s.clientsMu.Lock()
	old := s.active
	if old != nil && old != dest && old.Name != "" {
		s.hotkeyMu.Lock()
		s.prevComputer = old.Name
		s.hotkeyMu.Unlock()
	}
	s.active = dest
	s.clientsMu.Unlock()
	if old != nil && !old.primary {
		old.send(protocol.Simple(protocol.MsgCLeave))
	}
	s.posMu.Lock()
	s.seq++
	seq := s.seq
	s.remotePos = image.Pt(x, y)
	s.remoteFX, s.remoteFY = float64(x), float64(y)
	if dest.primary {
		s.lastPrimary = s.position
	} else {
		// Remote mouse capture reports synthetic coordinates starting at zero.
		s.lastPrimary = image.Point{}
	}
	s.posMu.Unlock()
	s.setLocalSuppressed(!dest.primary)
	s.log.Info("switch computer", "to", dest.Name, "primary", dest.primary, "x", x, "y", y)
	if !dest.primary {
		dest.send(protocol.Enter(int32(x), int32(y), seq, s.opts.Input.ActiveModifiers()))
	}
	if s.opts.EnableEnterCommand {
		go runConfigured(s.opts.EnterCommand)
	}
	if s.opts.EnableExitCommand {
		go runConfigured(s.opts.ExitCommand)
	}
	return true
}

func runConfigured(cmd string) {
	if cmd == "" {
		return
	}
	var c *exec.Cmd
	if runtime.GOOS == "windows" {
		c = exec.Command("cmd.exe", "/C", cmd)
	} else {
		c = exec.Command("sh", "-c", cmd)
	}
	_ = c.Run()
}

// hotkeyTrigger identifies the physical key or mouse button that started a
// rule, so release actions only fire for the matching release.
type hotkeyTrigger struct {
	mouse bool
	code  uint32
}

func hotkeyEvent(ev input.Event) (hotkey.Event, bool) {
	switch ev.Kind {
	case input.EventKeyDown:
		return hotkey.Event{Kind: hotkey.EventKeyDown, Key: ev.Key.KeyID, Mask: ev.Key.Mask}, true
	case input.EventKeyUp:
		return hotkey.Event{Kind: hotkey.EventKeyUp, Key: ev.Key.KeyID, Mask: ev.Key.Mask}, true
	case input.EventMouseDown:
		return hotkey.Event{Kind: hotkey.EventMouseDown, Button: uint8(ev.Button)}, true
	case input.EventMouseUp:
		return hotkey.Event{Kind: hotkey.EventMouseUp, Button: uint8(ev.Button)}, true
	}
	return hotkey.Event{}, false
}

func hotkeyTriggerOf(ev hotkey.Event) hotkeyTrigger {
	if ev.Kind == hotkey.EventMouseDown || ev.Kind == hotkey.EventMouseUp {
		return hotkeyTrigger{mouse: true, code: uint32(ev.Button)}
	}
	return hotkeyTrigger{mouse: false, code: ev.Key}
}

func hasToggleEnabled(actions []hotkey.Action) bool {
	for _, a := range actions {
		if a.Kind == hotkey.ActionToggleEnabled {
			return true
		}
	}
	return false
}

func (s *Server) hotkeyEnv() hotkey.Env {
	s.clientsMu.Lock()
	active := s.active
	s.clientsMu.Unlock()
	env := hotkey.Env{Modifiers: s.opts.Input.ActiveModifiers()}
	if active != nil {
		env.Active = active.primary
		env.ActiveComputer = active.Name
	}
	cfg := s.currentConfig()
	own := s.computerName()
	env.Connected = func(name string) bool {
		resolved := name
		if r := cfg.Resolve(name); r != "" {
			resolved = r
		}
		if strings.EqualFold(resolved, own) {
			return true
		}
		s.clientsMu.Lock()
		defer s.clientsMu.Unlock()
		_, ok := s.clients[resolved]
		return ok
	}
	return env
}

func (s *Server) matchHotkey(ev input.Event) bool {
	hev, ok := hotkeyEvent(ev)
	if !ok {
		return false
	}
	rules := s.currentRules()
	if hev.Kind == hotkey.EventKeyUp || hev.Kind == hotkey.EventMouseUp {
		ref := hotkeyTriggerOf(hev)
		s.hotkeyMu.Lock()
		pending := s.pressedRules[ref]
		delete(s.pressedRules, ref)
		s.hotkeyMu.Unlock()
		if len(pending) == 0 {
			return false
		}
		for _, r := range pending {
			s.runHotkeyActions(r.Release)
		}
		return true
	}
	s.hotkeyMu.Lock()
	enabled := s.hotkeysEnabled
	s.hotkeyMu.Unlock()
	env := s.hotkeyEnv()
	for i := range rules {
		r := rules[i]
		if !r.Enabled || !r.MatchEvent(hev, env) {
			continue
		}
		if !enabled && !hasToggleEnabled(r.Press) {
			continue
		}
		if len(r.Release) > 0 {
			ref := hotkeyTriggerOf(hev)
			s.hotkeyMu.Lock()
			s.pressedRules[ref] = append(s.pressedRules[ref], r)
			s.hotkeyMu.Unlock()
		}
		s.runHotkeyActions(r.Press)
		return true
	}
	return false
}

func (s *Server) fireConnectHotkeys(name string) {
	rules := s.currentRules()
	env := s.hotkeyEnv()
	s.hotkeyMu.Lock()
	enabled := s.hotkeysEnabled
	s.hotkeyMu.Unlock()
	ev := hotkey.Event{Kind: hotkey.EventConnect, Computer: name}
	for _, r := range rules {
		if !r.Enabled || !r.MatchEvent(ev, env) {
			continue
		}
		if !enabled && !hasToggleEnabled(r.Press) {
			continue
		}
		s.runHotkeyActions(r.Press)
	}
}

func (s *Server) runHotkeyActions(actions []hotkey.Action) {
	for _, a := range actions {
		switch a.Kind {
		case hotkey.ActionSwitchToComputer:
			s.JumpTo(a.Computer)
		case hotkey.ActionSwitchInDirection:
			s.SwitchDirection(a.Direction)
		case hotkey.ActionSwitchToNext:
			s.nextComputer()
		case hotkey.ActionSwitchToPrevious:
			s.previousComputer()
		case hotkey.ActionLockCursor:
			s.clientsMu.Lock()
			switch a.LockMode {
			case "on":
				s.locked = true
			case "off":
				s.locked = false
			default:
				s.locked = !s.locked
			}
			s.clientsMu.Unlock()
		case hotkey.ActionToggleCursor:
			s.ToggleLock()
		case hotkey.ActionToggleEnabled:
			s.hotkeyMu.Lock()
			s.hotkeysEnabled = !s.hotkeysEnabled
			enabled := s.hotkeysEnabled
			s.hotkeyMu.Unlock()
			msg := "hotkeys disabled"
			if enabled {
				msg = "hotkeys enabled"
			}
			s.log.Info(msg)
			s.notifyUser("Lan Mouse", msg)
		case hotkey.ActionKeyDown:
			s.sendKeyAction(a, true)
		case hotkey.ActionKeyUp:
			s.sendKeyAction(a, false)
		case hotkey.ActionKeystroke:
			s.sendKeyAction(a, true)
			s.sendKeyAction(a, false)
		case hotkey.ActionMouseButton:
			s.sendMouseAction(a.Button, true)
			s.sendMouseAction(a.Button, false)
		case hotkey.ActionMouseDown:
			s.sendMouseAction(a.Button, true)
		case hotkey.ActionMouseUp:
			s.sendMouseAction(a.Button, false)
		case hotkey.ActionLaunch:
			go runConfigured(a.Text)
		case hotkey.ActionNotify:
			s.notifyUser("Lan Mouse", a.Text)
		case hotkey.ActionClipboardClear:
			s.clearLocalClipboard()
		case hotkey.ActionRestartServer:
			if s.opts.OnRestart != nil {
				go s.opts.OnRestart()
			} else {
				s.log.Info("hotkey requested server restart (no restart callback)")
			}
		}
	}
}

func (s *Server) notifyUser(title, body string) {
	if s.opts.OnNotify != nil {
		go s.opts.OnNotify(title, body)
		return
	}
	s.log.Info("hotkey notify", "text", body)
}

func (s *Server) sendKeyAction(a hotkey.Action, down bool) {
	s.clientsMu.Lock()
	active := s.active
	s.clientsMu.Unlock()
	if active == nil {
		return
	}
	if active.primary {
		_ = s.opts.Input.SynthesizeKey(input.KeyEvent{KeyID: a.Key, Mask: a.Mask, KeyUp: !down})
		return
	}
	if down {
		active.send(protocol.KeyDown(active.Version, a.Key, a.Mask, 0, ""))
	} else {
		active.send(protocol.KeyUp(active.Version, a.Key, a.Mask, 0))
	}
}

func (s *Server) sendMouseAction(button uint8, down bool) {
	s.clientsMu.Lock()
	active := s.active
	s.clientsMu.Unlock()
	if active == nil {
		return
	}
	if active.primary {
		if down {
			_ = s.opts.Input.MouseDown(input.MouseButton(button))
		} else {
			_ = s.opts.Input.MouseUp(input.MouseButton(button))
		}
		return
	}
	if down {
		active.send(protocol.MouseDown(button))
	} else {
		active.send(protocol.MouseUp(button))
	}
}

func (s *Server) clearLocalClipboard() {
	if err := s.opts.Input.SetClipboard(input.FormatText, []byte{}); err != nil {
		s.log.Warn("clipboard clear failed", "error", err)
	}
	s.clipboardMu.Lock()
	s.lastClipboard[input.FormatText] = []byte{}
	s.clipboardMu.Unlock()
}

func activeVersion(s *Server) uint16 {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	if s.active == nil {
		return protocol.MinorVersion
	}
	return s.active.Version
}

func (s *Server) nextComputer() {
	names := s.Clients()
	if len(names) == 0 {
		return
	}
	s.clientsMu.Lock()
	current := s.active.Name
	primary := s.active.primary
	s.clientsMu.Unlock()
	if primary {
		s.JumpTo(names[0])
		return
	}
	for i, n := range names {
		if n == current {
			s.JumpTo(names[(i+1)%len(names)])
			return
		}
	}
	s.JumpTo(names[0])
}

// sendTarget resolves a drop target to a connected client. An empty name
// picks the active secondary computer, or the only connected client.
func (s *Server) sendTarget(name string) *Client {
	name = strings.TrimSpace(name)
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	if name != "" && name != s.computerName() {
		return s.clients[name]
	}
	if s.active != nil && !s.active.primary {
		if c, ok := s.clients[s.active.Name]; ok {
			return c
		}
	}
	if len(s.clients) == 1 {
		for _, c := range s.clients {
			return c
		}
	}
	return nil
}

// SendFiles starts a direct drag-and-drop file transfer to a connected
// computer. It is independent of the clipboard setting and never touches the
// system clipboard.
func (s *Server) SendFiles(computer string, paths []string) error {
	name := strings.TrimSpace(computer)
	c := s.sendTarget(name)
	if name == "" && c == nil {
		return errors.New("drop the files onto a connected computer")
	}
	if c == nil {
		return fmt.Errorf("computer %q is not connected", name)
	}
	if !c.supportsFiles() {
		return fmt.Errorf("computer %q does not support file transfer", c.Name)
	}
	snap, err := filetransfer.TakeSnapshot(paths)
	if err != nil {
		return err
	}
	if len(snap.Files) == 0 {
		return errors.New("no files selected")
	}
	limit := s.fileLimitBytes()
	for _, f := range snap.Files {
		if f.Size > limit {
			return fmt.Errorf("%s exceeds the %s per-file transfer limit", f.Path, formatTransferLimit(limit))
		}
	}
	s.startFileSend(c, snap)
	return nil
}

func formatTransferLimit(limit uint64) string {
	const unit = uint64(1024)
	switch {
	case limit >= unit*unit*unit:
		return fmt.Sprintf("%d GiB", limit/(unit*unit*unit))
	case limit >= unit*unit:
		return fmt.Sprintf("%d MiB", limit/(unit*unit))
	case limit >= unit:
		return fmt.Sprintf("%d KiB", limit/unit)
	default:
		return fmt.Sprintf("%d B", limit)
	}
}

// fileTransferRetention is how long finished transfers stay visible in the UI.
const fileTransferRetention = 3 * time.Second

// FileTransfers returns a snapshot of active and recently finished file
// transfers for UI display.
func (s *Server) FileTransfers() []filetransfer.Progress {
	s.fileTracker.Prune(fileTransferRetention)
	return s.fileTracker.Snapshot()
}

// CancelFileTransfer stops the active send or receive transfer with id.
func (s *Server) CancelFileTransfer(id uint32) bool {
	p, ok := s.fileTracker.Lookup(id)
	if !ok || p.State != filetransfer.TransferActive {
		return false
	}
	switch p.Direction {
	case filetransfer.DirectionReceive:
		s.clientsMu.Lock()
		c := s.clients[p.Peer]
		s.clientsMu.Unlock()
		if c != nil && c.fileReceiver != nil {
			if aborted, ok := c.fileReceiver.Abort(id); ok {
				s.fileTracker.Finish(aborted, filetransfer.DirectionReceive, filetransfer.TransferCanceled, "")
				_ = c.send(protocol.FileCancelMessage(aborted))
				return true
			}
		}
		s.fileTracker.Finish(id, filetransfer.DirectionReceive, filetransfer.TransferCanceled, "")
		return true
	case filetransfer.DirectionSend:
		s.clientsMu.Lock()
		targets := make([]*Client, 0, len(s.clients))
		for _, c := range s.clients {
			targets = append(targets, c)
		}
		s.clientsMu.Unlock()
		canceled := false
		for _, c := range targets {
			if c.cancelOutgoingFile(id) {
				canceled = true
			}
		}
		s.fileTracker.Finish(id, filetransfer.DirectionSend, filetransfer.TransferCanceled, "")
		return canceled
	}
	return false
}

// Clients returns a snapshot of connected secondary client names.
func (s *Server) Clients() []string {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	out := make([]string, 0, len(s.clients))
	for n := range s.clients {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ActiveName returns the currently focused computer.
func (s *Server) ActiveName() string {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	if s.active == nil {
		return ""
	}
	return s.active.Name
}
