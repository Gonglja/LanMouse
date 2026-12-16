// Package client implements the secondary/client side of the wire protocol.
package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/input"
	"github.com/Gonglja/LanMouse/internal/layout"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/protocol"
	"github.com/Gonglja/LanMouse/internal/transport"
)

// Options configures a secondary client.
type Options struct {
	Settings            *config.Values
	Input               input.Backend
	Log                 *logging.Logger
	ServerHosts         []string
	Port                int
	TLSConfig           *tls.Config
	QUIC                bool
	Name                string
	ReconnectMin        time.Duration
	ReconnectMax        time.Duration
	FileTransferLimitKB int
	FileTransferDir     string
	// ReceiveMode controls completed inbound transfers: inbox (default),
	// confirm (wait for the user) or force (move to ReceiveDir).
	ReceiveMode string
	ReceiveDir  string
	// DisableFileTransfer keeps this client from advertising or accepting
	// direct file transfers (used by clients without a file-transfer UI).
	DisableFileTransfer bool
	// OnError optionally reports each failed connection attempt.
	OnError func(error)
}

// Client is a secondary client on the wire protocol.
type Client struct {
	opts               Options
	log                *logging.Logger
	mu                 sync.Mutex
	writeMu            sync.Mutex
	conn               net.Conn
	peerAddr           string
	closed             bool
	version            uint16
	active             bool
	sequence           uint32
	serverLayouts      []string
	xScale, yScale     float64
	invertX, invertY   bool
	clipboardEnabled   bool
	clipboardLimit     uint64
	clipboardAssembler protocol.ClipboardAssembler
	clipboard          [protocol.ClipboardEnd]protocol.Clipboard
	stop               chan struct{}
	lastClipboard      [protocol.ClipboardEnd][]byte
	quicProbeTimeout   time.Duration
	quicUnavailable    map[string]time.Time
	// Direct file transfer state, independent of the system clipboard.
	fileTransferEnabled bool
	serverFileLimit     uint64
	localFileLimit      uint64
	sentFileCap         bool
	fileGen             uint64
	fileOutID           uint32
	fileMu              sync.Mutex
	fileSendMu          sync.Mutex
	fileReceiver        *filetransfer.Receiver
	fileTracker         *filetransfer.Tracker
	receivedFiles       []filetransfer.ReceivedFile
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

func (c *Client) peerLabel() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.peerAddr == "" {
		return "server"
	}
	return c.peerAddr
}

func (c *Client) addReceivedFiles(id uint32, peer string, files []string, pending bool) {
	if len(files) == 0 {
		return
	}
	c.fileMu.Lock()
	defer c.fileMu.Unlock()
	out := make([]filetransfer.ReceivedFile, 0, len(c.receivedFiles)+1)
	for _, rf := range c.receivedFiles {
		if rf.ID != id {
			out = append(out, rf)
		}
	}
	out = append(out, filetransfer.ReceivedFile{ID: id, Peer: peer, Files: append([]string(nil), files...), At: time.Now(), Pending: pending})
	c.receivedFiles = out
}

// AcceptReceivedFile marks a pending inbound transfer as accepted.
func (c *Client) AcceptReceivedFile(id uint32) bool {
	c.fileMu.Lock()
	defer c.fileMu.Unlock()
	for i := range c.receivedFiles {
		if c.receivedFiles[i].ID == id {
			c.receivedFiles[i].Pending = false
			return true
		}
	}
	return false
}

// RejectReceivedFile removes a pending inbound transfer and deletes its
// received files.
func (c *Client) RejectReceivedFile(id uint32) error {
	c.fileMu.Lock()
	var files []string
	out := make([]filetransfer.ReceivedFile, 0, len(c.receivedFiles))
	for _, rf := range c.receivedFiles {
		if rf.ID == id {
			files = append([]string(nil), rf.Files...)
			continue
		}
		out = append(out, rf)
	}
	c.receivedFiles = out
	c.fileMu.Unlock()
	if len(files) == 0 {
		return nil
	}
	return filetransfer.RemoveReceived(files)
}

// ReceivedFiles returns the most recent completed inbound file transfers.
func (c *Client) ReceivedFiles() []filetransfer.ReceivedFile {
	c.fileMu.Lock()
	defer c.fileMu.Unlock()
	out := make([]filetransfer.ReceivedFile, len(c.receivedFiles))
	copy(out, c.receivedFiles)
	return out
}

// New creates a client.
func New(opts Options) *Client {
	if opts.Log == nil {
		opts.Log = logging.Default()
	}
	if opts.Input == nil {
		opts.Input = input.NewNoop()
	}
	if opts.Settings == nil {
		opts.Settings = config.New()
	}
	if opts.Port == 0 {
		opts.Port = 24800
	}
	if opts.Name == "" {
		opts.Name = config.ComputerName(opts.Settings.GetDefaulted(config.KeyCoreComputerName))
	}
	if opts.ReconnectMin <= 0 {
		opts.ReconnectMin = time.Second
	}
	if opts.ReconnectMax <= 0 {
		opts.ReconnectMax = 10 * time.Second
	}
	if opts.FileTransferLimitKB <= 0 {
		opts.FileTransferLimitKB = 16384 * 1024
	}
	if opts.FileTransferLimitKB > protocol.MaxFileTransferSize/1024 {
		opts.FileTransferLimitKB = protocol.MaxFileTransferSize / 1024
	}
	opts.ReceiveMode = filetransfer.NormalizeReceiveMode(opts.ReceiveMode)
	c := &Client{
		opts: opts, log: opts.Log, xScale: 1, yScale: 1, stop: make(chan struct{}),
		quicProbeTimeout: 2 * time.Second, quicUnavailable: map[string]time.Time{},
		clipboardLimit: protocol.MaxClipboardSize,
		localFileLimit: uint64(opts.FileTransferLimitKB) * 1024,
	}
	c.clipboardAssembler.Limit = protocol.MaxClipboardSize
	c.fileTracker = filetransfer.NewTracker()
	c.fileReceiver = filetransfer.NewReceiver(opts.FileTransferDir, c.localFileLimit)
	if opts.ReceiveMode == filetransfer.ReceiveModeForce && opts.ReceiveDir != "" {
		c.fileReceiver.SaveDir = opts.ReceiveDir
	}
	c.fileReceiver.OnStart = func(id uint32, total uint64, fileCount int) {
		c.fileTracker.Start(id, filetransfer.DirectionReceive, c.peerLabel(), total, fileCount)
	}
	c.fileReceiver.OnProgress = func(id uint32, done, total uint64, current string, fileIndex int) {
		c.fileTracker.Update(id, filetransfer.DirectionReceive, done, current, fileIndex)
	}
	c.fileReceiver.OnComplete = func(id uint32, files []string) {
		c.addReceivedFiles(id, c.peerLabel(), files, opts.ReceiveMode == filetransfer.ReceiveModeConfirm)
	}
	return c
}

// Run connects and reconnects until Stop is called.
func (c *Client) Run() error {
	backoff := c.opts.ReconnectMin
	failures := 0
	for {
		select {
		case <-c.stop:
			return nil
		default:
		}
		connected, err := c.connectOnce()
		if err != nil {
			if connected {
				failures = 0
			}
			if failures == 0 {
				c.log.Warn("connection failed", "error", err)
			} else {
				c.log.Debug("connection failed; retrying", "error", err, "attempt", failures+1)
			}
			failures++
			if c.opts.OnError != nil {
				c.opts.OnError(err)
			}
		} else {
			failures = 0
		}
		select {
		case <-c.stop:
			return nil
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > c.opts.ReconnectMax {
			backoff = c.opts.ReconnectMax
		}
	}
}

// Stop terminates the current connection and reconnect loop.
func (c *Client) Stop() {
	c.mu.Lock()
	if !c.closed {
		close(c.stop)
		c.closed = true
	}
	if c.conn != nil {
		c.conn.Close()
	}
	c.mu.Unlock()
}

// connectOnce dials the configured server and serves the connection until
// it ends. connected reports whether a connection was established, so the
// caller can tell a first dial failure from a dropped session.
func (c *Client) connectOnce() (connected bool, err error) {
	hosts := c.opts.ServerHosts
	if len(hosts) == 0 {
		hosts = c.opts.Settings.List(config.KeyClientRemoteHost)
	}
	if len(hosts) == 0 {
		return false, errors.New("no remote host configured")
	}
	var lastErr error
	for _, host := range hosts {
		host = strings.TrimSpace(host)
		if host == "" {
			continue
		}
		addr := host
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(host, fmt.Sprint(c.opts.Port))
		}
		conn, transportName, err := c.dialHost(addr, host)
		if err != nil {
			lastErr = err
			continue
		}
		c.mu.Lock()
		c.conn = conn
		c.peerAddr = addr
		c.mu.Unlock()
		c.log.Info("connected to server", "address", addr, "transport", transportName)
		err = c.serve(conn)
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
		return true, err
	}
	return false, lastErr
}

func (c *Client) quicUsable(host string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if until, ok := c.quicUnavailable[host]; ok {
		if time.Now().Before(until) {
			return false
		}
		delete(c.quicUnavailable, host)
	}
	return true
}

func (c *Client) markQUICUnavailable(host string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.quicUnavailable == nil {
		c.quicUnavailable = map[string]time.Time{}
	}
	c.quicUnavailable[host] = time.Now().Add(10 * time.Minute)
}

func (c *Client) dialHost(addr, host string) (net.Conn, string, error) {
	if c.opts.QUIC && c.quicUsable(host) {
		probe := c.quicProbeTimeout
		if probe <= 0 {
			probe = 2 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), probe)
		conn, err := transport.DialQUIC(ctx, addr, c.opts.TLSConfig)
		cancel()
		if err == nil {
			return conn, "quic", nil
		}
		if errors.Is(err, transport.ErrPeerRejected) {
			return nil, "quic", err
		}
		c.log.Debug("quic dial failed, falling back to tcp", "host", host, "error", err)
		c.markQUICUnavailable(host)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := transport.DialTCP(ctx, addr, c.opts.TLSConfig)
	if err != nil {
		return nil, "tcp", err
	}
	return conn, "tcp", nil
}

func (c *Client) serve(conn net.Conn) error {
	defer conn.Close()
	connDone := make(chan struct{})
	defer close(connDone)
	defer func() {
		if c.fileReceiver != nil {
			c.fileReceiver.Close()
		}
		c.fileTracker.FinishActive(filetransfer.DirectionReceive, "", filetransfer.TransferCanceled, "disconnected")
		c.fileTracker.FinishActive(filetransfer.DirectionSend, "", filetransfer.TransferCanceled, "disconnected")
	}()
	// Receive server hello.
	payload, err := protocol.ReadPacket(conn)
	if err != nil {
		return err
	}
	name, major, minor, err := protocol.ParseHello(payload)
	if err != nil {
		return err
	}
	if major != protocol.MajorVersion {
		return fmt.Errorf("incompatible server protocol %d.%d", major, minor)
	}
	if minor > protocol.MinorVersion {
		minor = protocol.MinorVersion
	}
	c.mu.Lock()
	c.version = minor
	c.clipboardAssembler.Reset()
	c.mu.Unlock()
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, protocol.MajorVersion, minor, c.opts.Name)); err != nil {
		return err
	}
	// Servers ask for client info with QINF; reply with DINF when
	// asked. Handshake completes when the server sends CROP + DSOP.
	clipboardStarted := false
	gotKeepAlive := false
	handshakeDone := false
	for {
		switch {
		case !handshakeDone:
			_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		case gotKeepAlive:
			_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		default:
			_ = conn.SetReadDeadline(time.Time{})
		}
		payload, err := protocol.ReadPacket(conn)
		if err != nil {
			select {
			case <-c.stop:
				return nil
			default:
				return err
			}
		}
		if len(payload) < 4 {
			return protocol.ErrShortPacket
		}
		code := string(payload[:4])
		if err := c.handle(conn, payload); err != nil {
			return err
		}
		if code == "CALV" {
			gotKeepAlive = true
		}
		if code == "DSOP" {
			handshakeDone = true
		}
		if code == "DSOP" && !clipboardStarted {
			clipboardStarted = true
			if c.Version() >= 6 {
				go c.watchClipboard(conn, connDone)
			}
		}
	}
}

func (c *Client) write(conn net.Conn, p []byte) error {
	if conn == nil {
		return io.ErrClosedPipe
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return protocol.WritePacket(conn, p)
}

// writeChunked writes a complete chunked clipboard transfer while holding the
// connection write lock so no other message interleaves with its chunks.
func (c *Client) writeChunked(conn net.Conn, id uint8, seq uint32, data []byte) error {
	if conn == nil {
		return io.ErrClosedPipe
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(conn, p) }, id, seq, data)
}

// writeClipboard announces a clipboard grab and writes its data atomically.
func (c *Client) writeClipboard(conn net.Conn, id uint8, seq uint32, data []byte) error {
	if conn == nil {
		return io.ErrClosedPipe
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := protocol.WritePacket(conn, protocol.ClipboardGrab(id, seq)); err != nil {
		return err
	}
	return protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(conn, p) }, id, seq, data)
}

func (c *Client) sequenceValue() uint32 { c.mu.Lock(); defer c.mu.Unlock(); return c.sequence }

func (c *Client) clipboardAllowed() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.clipboardEnabled }

// fileTransferAllowed reports whether direct file transfer was negotiated and
// is enabled for this client. It does not depend on clipboard sharing.
func (c *Client) fileTransferAllowed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.opts.DisableFileTransfer && c.fileTransferEnabled
}

func (c *Client) watchClipboard(conn net.Conn, done <-chan struct{}) {
	if c.Version() < 6 {
		return
	}
	ch := c.opts.Input.ClipboardChanged()
	if ch == nil {
		return
	}
	for {
		select {
		case <-c.stop:
			return
		case <-done:
			return
		case id := <-ch:
			if !c.clipboardAllowed() {
				continue
			}
			if id >= protocol.ClipboardEnd {
				continue
			}
			cid := uint8(id)
			data, err := c.opts.Input.Clipboard(uint32(id))
			if err != nil || len(data) == 0 {
				continue
			}
			c.mu.Lock()
			limit := c.clipboardLimit
			c.mu.Unlock()
			if limit == 0 {
				limit = protocol.MaxClipboardSize
			}
			if uint64(len(data)) > limit {
				c.log.Warn("local clipboard exceeds limit; skipped", "id", id, "bytes", len(data), "limit", limit)
				continue
			}
			clip := &protocol.Clipboard{}
			clip.Set(uint32(id), data)
			payload := clip.Marshal()
			c.mu.Lock()
			same := string(payload) == string(c.lastClipboard[id])
			if !same {
				c.lastClipboard[cid] = payload
			}
			seq := c.sequence
			c.mu.Unlock()
			if same {
				continue
			}
			c.log.Debug("sending clipboard", "id", cid, "bytes", len(data))
			if err := c.writeClipboard(conn, cid, seq, payload); err != nil {
				return
			}
		}
	}
}

func (c *Client) startFileSend(conn net.Conn, snap *filetransfer.Snapshot) {
	gen := c.nextFileGen()
	go func() {
		c.fileSendMu.Lock()
		defer c.fileSendMu.Unlock()
		if !c.fileGenCurrent(gen) {
			return
		}
		id := filetransfer.NewTransferID()
		c.fileTracker.Start(id, filetransfer.DirectionSend, c.peerLabel(), snap.Total, len(snap.Files))
		c.setOutFileID(id)
		err := snap.SendWithProgress(id, func(p []byte) error { return c.write(conn, p) }, func() bool { return !c.fileGenCurrent(gen) }, func(done, total uint64, current string, fileIndex int) {
			c.fileTracker.Update(id, filetransfer.DirectionSend, done, current, fileIndex)
		})
		c.clearOutFileID(id)
		if err != nil {
			state := filetransfer.TransferFailed
			if errors.Is(err, filetransfer.ErrCanceled) {
				state = filetransfer.TransferCanceled
				c.log.Info("file send canceled", "transfer", id)
			} else {
				c.log.Warn("file send failed", "transfer", id, "error", err)
			}
			c.fileTracker.Finish(id, filetransfer.DirectionSend, state, err.Error())
			return
		}
		c.fileTracker.Finish(id, filetransfer.DirectionSend, filetransfer.TransferDone, "")
		c.log.Info("files sent", "files", len(snap.Files), "bytes", snap.Total)
	}()
}

func (c *Client) sendInfo(conn net.Conn) error {
	r := c.opts.Input.Shape()
	x, y := c.opts.Input.CursorPos()
	return protocol.WritePacket(conn, protocol.Info(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), 0, int32(x), int32(y)))
}

func (c *Client) handle(conn net.Conn, p []byte) error {
	if len(p) < 4 {
		return protocol.ErrShortPacket
	}
	code := string(p[:4])
	switch code {
	case "CINN":
		r := protocol.NewReader(p[4:])
		x, e1 := r.U16()
		y, e2 := r.U16()
		seq, e3 := r.U32()
		mask, e4 := r.U16()
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
			return protocol.ErrShortPacket
		}
		c.mu.Lock()
		c.sequence = seq
		c.active = true
		c.mu.Unlock()
		if err := c.opts.Input.Enter(mask); err != nil {
			return err
		}
		c.log.Debug("entered by server", "x", int(int16(x)), "y", int(int16(y)))
		return c.opts.Input.MoveCursor(int(int16(x)), int(int16(y)))
	case "COUT":
		c.log.Debug("left by server")
		c.mu.Lock()
		c.active = false
		c.mu.Unlock()
		if err := c.opts.Input.Leave(); err != nil {
			return err
		}
		// Clipboard changes are pushed as they happen by watchClipboard.
		// Re-sending cached inbound data here would overwrite a newer copy on
		// the server with stale content.
		return nil
	case "DKDL", "DKDN":
		return c.handleKey(conn, p, false)
	case "DKRP":
		return c.handleKey(conn, p, true)
	case "DKUP":
		r := protocol.NewReader(p[4:])
		key, e1 := r.U16()
		mask, e2 := r.U16()
		var button uint16
		if c.Version() >= 1 {
			button, _ = r.U16()
		}
		if e1 != nil || e2 != nil {
			return protocol.ErrShortPacket
		}
		return c.opts.Input.SynthesizeKey(input.KeyEvent{KeyID: uint32(key), Mask: mask, Button: button, KeyUp: true})
	case "DMDN":
		if len(p) < 5 {
			return protocol.ErrShortPacket
		}
		return c.opts.Input.MouseDown(input.MouseButton(p[4]))
	case "DMUP":
		if len(p) < 5 {
			return protocol.ErrShortPacket
		}
		return c.opts.Input.MouseUp(input.MouseButton(p[4]))
	case "DMMV":
		r := protocol.NewReader(p[4:])
		x, e1 := r.U16()
		y, e2 := r.U16()
		if e1 != nil || e2 != nil {
			return protocol.ErrShortPacket
		}
		return c.opts.Input.MoveCursor(int(int16(x)), int(int16(y)))
	case "DMRM":
		r := protocol.NewReader(p[4:])
		x, e1 := r.U16()
		y, e2 := r.U16()
		if e1 != nil || e2 != nil {
			return protocol.ErrShortPacket
		}
		return c.opts.Input.MoveRelative(int(int16(x)), int(int16(y)))
	case "DMWM":
		r := protocol.NewReader(p[4:])
		dx, dy := 0, 0
		if c.Version() >= 3 {
			a, e1 := r.U16()
			b, e2 := r.U16()
			if e1 != nil || e2 != nil {
				return protocol.ErrShortPacket
			}
			dx, dy = int(int16(a)), int(int16(b))
		} else {
			b, e := r.U16()
			if e != nil {
				return e
			}
			dy = int(int16(b))
		}
		dx = c.scaled(dx, false)
		dy = c.scaled(dy, true)
		return c.opts.Input.Wheel(dx, dy)
	case "CSEC":
		if len(p) < 5 {
			return protocol.ErrShortPacket
		}
		return nil
	case "CROP":
		c.resetOptions()
		return nil
	case "DSOP":
		opts, err := protocol.ParseOptions(p)
		if err != nil {
			return err
		}
		c.applyOptions(opts)
		c.mu.Lock()
		sendCap := c.fileTransferEnabled && !c.sentFileCap && !c.opts.DisableFileTransfer
		if sendCap {
			c.sentFileCap = true
		}
		c.mu.Unlock()
		if sendCap && conn != nil {
			return c.write(conn, protocol.ClientFileTransferMessage(true))
		}
		return nil
	case "CCLP":
		r := protocol.NewReader(p[4:])
		id, e1 := r.U8()
		seq, e2 := r.U32()
		if e1 != nil || e2 != nil {
			return protocol.ErrShortPacket
		}
		c.mu.Lock()
		c.sequence = seq
		c.mu.Unlock()
		if id >= protocol.ClipboardEnd || c.Version() < 6 {
			return nil
		}
		// CCLP only announces a text/HTML clipboard grab. File transfers use
		// DFTR directly; a text CCLP must not cancel an in-flight file receive.
		c.clipboardAssembler.Reset()
		return nil
	case "QINF":
		return c.sendInfo(conn)
	case "DCLP":
		if c.Version() < 6 {
			return nil
		}
		return c.receiveClipboard(p)
	case "DFTR":
		return c.receiveFile(conn, p)
	case "CALV":
		return c.write(conn, protocol.Simple(protocol.MsgCKeepAlive))
	case "CNOP", "CIAK":
		return nil
	case "CBYE":
		return errors.New("server closed connection")
	case "EBAD", "EBSY", "EUNK":
		return fmt.Errorf("server refused connection: %s", code)
	case "LSYN":
		r := protocol.NewReader(p[4:])
		s, err := r.String()
		if err == nil {
			c.serverLayouts = strings.Split(s, ",")
		}
		return nil
	case "SECN":
		return nil
	}
	return nil
}

func (c *Client) handleKey(conn net.Conn, p []byte, repeat bool) error {
	r := protocol.NewReader(p[4:])
	key, e1 := r.U16()
	mask, e2 := r.U16()
	var count, button uint16
	if repeat {
		count, _ = r.U16()
		if c.Version() >= 1 {
			button, _ = r.U16()
		}
	} else if c.Version() >= 1 {
		button, _ = r.U16()
	}
	if e1 != nil || e2 != nil {
		return protocol.ErrShortPacket
	}
	var lang string
	if c.Version() >= 8 {
		lang, _ = r.String()
	}
	ev := input.KeyEvent{KeyID: uint32(key), Mask: mask, Button: button, Repeat: count, Lang: lang}
	if repeat {
		ev.IsRepeat = true
	}
	return c.opts.Input.SynthesizeKey(ev)
}

func (c *Client) resetOptions() {
	c.mu.Lock()
	c.clipboardEnabled = false
	c.clipboardLimit = protocol.MaxClipboardSize
	c.clipboardAssembler.Limit = protocol.MaxClipboardSize
	c.fileTransferEnabled = false
	c.sentFileCap = false
	c.serverFileLimit = 0
	c.xScale, c.yScale = 1, 1
	c.invertX, c.invertY = false, false
	c.mu.Unlock()
}

func (c *Client) applyOptions(opts map[uint32]int32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := opts[protocol.OptionClipboardSharing]; ok {
		c.clipboardEnabled = v != 0
	}
	if _, ok := opts[protocol.OptionClipboardSharing]; !ok {
		c.clipboardEnabled = true
	}
	if v, ok := opts[protocol.OptionClipboardSharingSize]; ok {
		if v <= 0 {
			c.clipboardEnabled = false
		} else {
			limit := uint64(v) * 1024
			if limit > protocol.MaxClipboardSize {
				limit = protocol.MaxClipboardSize
			}
			c.clipboardLimit = limit
			c.clipboardAssembler.Limit = limit
		}
	} else {
		c.clipboardLimit = protocol.MaxClipboardSize
		c.clipboardAssembler.Limit = protocol.MaxClipboardSize
	}
	if v, ok := opts[protocol.OptionFileTransfer]; ok {
		c.fileTransferEnabled = v != 0
	} else {
		c.fileTransferEnabled = false
	}
	if v, ok := opts[protocol.OptionFileTransferLimit]; ok && v > 0 {
		limit := uint64(v) * 1024
		if limit > protocol.MaxFileTransferSize {
			limit = protocol.MaxFileTransferSize
		}
		c.serverFileLimit = limit
	} else {
		c.serverFileLimit = 0
	}
	if v, ok := opts[protocol.OptionRelativeMouseMoves]; ok {
		_ = v
	}
	c.xScale = c.opts.Settings.FloatDefaulted(config.KeyClientXScrollScale)
	c.yScale = c.opts.Settings.FloatDefaulted(config.KeyClientYScrollScale)
	c.invertX = c.opts.Settings.BoolDefaulted(config.KeyClientInvertXScroll)
	c.invertY = c.opts.Settings.BoolDefaulted(config.KeyClientInvertYScroll)
}

func (c *Client) receiveClipboard(p []byte) error {
	if c.Version() < 6 {
		return nil
	}
	complete, err := c.clipboardAssembler.Add(p)
	if err != nil {
		c.log.Warn("clipboard transfer rejected", "error", err)
		c.clipboardAssembler.Reset()
		return nil
	}
	if !complete {
		return nil
	}
	id := c.clipboardAssembler.ID
	clip, err := protocol.UnmarshalClipboard(c.clipboardAssembler.Data.Bytes(), 0)
	c.clipboardAssembler.Reset()
	if err != nil {
		c.log.Warn("clipboard decode failed", "error", err)
		return nil
	}
	c.mu.Lock()
	if !c.clipboardEnabled {
		c.mu.Unlock()
		return nil
	}
	c.clipboard[id] = *clip
	for f := uint32(0); f < protocol.TotalFormats; f++ {
		if clip.Has(f) && f < protocol.ClipboardEnd {
			single := &protocol.Clipboard{}
			single.Set(f, clip.Get(f))
			c.lastClipboard[f] = single.Marshal()
		}
	}
	c.mu.Unlock()
	c.log.Debug("remote clipboard applied", "id", id, "bytes", len(clip.Get(0)))
	for f := uint32(0); f < protocol.TotalFormats; f++ {
		if clip.Has(f) {
			_ = c.opts.Input.SetClipboard(f, clip.Get(f))
		}
	}
	return nil
}

func (c *Client) receiveFile(conn net.Conn, p []byte) error {
	if !c.fileTransferAllowed() || c.fileReceiver == nil {
		return nil
	}
	ev := c.fileReceiver.Handle(p)
	if ev.Err != nil {
		c.log.Warn("file transfer rejected", "transfer", ev.TransferID, "error", ev.Err)
		c.fileTracker.Finish(ev.TransferID, filetransfer.DirectionReceive, filetransfer.TransferFailed, ev.Err.Error())
		if ev.Cancel && conn != nil {
			_ = c.write(conn, protocol.FileCancelMessage(ev.TransferID))
		}
		return nil
	}
	if ev.PeerCancel {
		if c.cancelOutgoingFile(ev.TransferID) {
			c.fileTracker.Finish(ev.TransferID, filetransfer.DirectionSend, filetransfer.TransferCanceled, "")
		}
		return nil
	}
	if !ev.Complete {
		return nil
	}
	files := c.fileReceiver.Files()
	c.log.Info("files received", "files", len(files))
	c.fileTracker.Finish(ev.TransferID, filetransfer.DirectionReceive, filetransfer.TransferDone, "")
	return nil
}

func (c *Client) scaled(delta int, vertical bool) int {
	c.mu.Lock()
	scale := c.xScale
	invert := c.invertX
	if vertical {
		scale, invert = c.yScale, c.invertY
	}
	c.mu.Unlock()
	return layout.SetScrollScale(delta, scale, invert)
}

const fileTransferRetention = 3 * time.Second

// FileTransfers returns a snapshot of active and recently finished file
// transfers for UI display.
func (c *Client) FileTransfers() []filetransfer.Progress {
	c.fileTracker.Prune(fileTransferRetention)
	return c.fileTracker.Snapshot()
}

// SendFiles starts a direct file transfer to the server. The paths may be
// files or directories; directory trees are flattened under their base name.
func (c *Client) SendFiles(paths []string) error {
	if c.opts.DisableFileTransfer {
		return errors.New("file transfer is disabled")
	}
	c.mu.Lock()
	conn := c.conn
	enabled := c.fileTransferEnabled
	limit := c.localFileLimit
	if c.serverFileLimit > 0 && c.serverFileLimit < limit {
		limit = c.serverFileLimit
	}
	c.mu.Unlock()
	if conn == nil {
		return errors.New("not connected")
	}
	if !enabled {
		return errors.New("file transfer is not supported by the server")
	}
	snap, err := filetransfer.TakeSnapshot(paths)
	if err != nil {
		return err
	}
	if len(snap.Files) == 0 {
		return errors.New("no files selected")
	}
	for _, f := range snap.Files {
		if f.Size > limit {
			return fmt.Errorf("%s exceeds the %s per-file transfer limit", f.Path, formatTransferLimit(limit))
		}
	}
	c.startFileSend(conn, snap)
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

// CancelFileTransfer stops the active send or receive transfer with id.
func (c *Client) CancelFileTransfer(id uint32) bool {
	p, ok := c.fileTracker.Lookup(id)
	if !ok || p.State != filetransfer.TransferActive {
		return false
	}
	switch p.Direction {
	case filetransfer.DirectionSend:
		canceled := c.cancelOutgoingFile(id)
		c.fileTracker.Finish(id, filetransfer.DirectionSend, filetransfer.TransferCanceled, "")
		return canceled
	case filetransfer.DirectionReceive:
		if c.fileReceiver != nil {
			if aborted, ok := c.fileReceiver.Abort(id); ok {
				c.fileTracker.Finish(aborted, filetransfer.DirectionReceive, filetransfer.TransferCanceled, "")
				c.mu.Lock()
				conn := c.conn
				c.mu.Unlock()
				if conn != nil {
					_ = c.write(conn, protocol.FileCancelMessage(aborted))
				}
				return true
			}
		}
		c.fileTracker.Finish(id, filetransfer.DirectionReceive, filetransfer.TransferCanceled, "")
		return true
	}
	return false
}

// Connected reports whether the client has an active socket.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil && !c.closed
}

// Version returns the negotiated protocol minor version.
func (c *Client) Version() uint16 { c.mu.Lock(); defer c.mu.Unlock(); return c.version }
