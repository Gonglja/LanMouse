// Package server implements the primary/server side of the wire protocol.
package server

import (
	"crypto/tls"
	"fmt"
	"image"
	"io"
	"net"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/hotkey"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/protocol"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// Options configures a primary server.
type Options struct {
	Config *serverconfig.Config
	Settings *config.Values
	Input input.Backend
	Log *logging.Logger
	ProtocolName string
	Port int
	ListenAddr string
	TLSConfig *tls.Config
	ClipboardEnabled bool
	MaxClipboardKB int
	RelativeMoves bool
	SwitchDelay time.Duration
	Hotkeys []hotkey.Rule
	EnableEnterCommand bool
	EnterCommand string
	EnableExitCommand bool
	ExitCommand string
}

// Client represents one connected secondary computer.
type Client struct {
	Name string
	Conn net.Conn
	Version uint16
	Shape image.Rectangle
	Cursor image.Point
	mu sync.Mutex
	closed bool
	clipboard [protocol.ClipboardEnd]protocol.Clipboard
	clipboardAssembler protocol.ClipboardAssembler
	lastSequence uint32
	primary bool
	// Clipboard data is guarded separately from the write mutex below.
	clipboardMu sync.Mutex
}

// shape returns the client's desktop rectangle.
func (c *Client) shape() image.Rectangle { c.mu.Lock(); defer c.mu.Unlock(); return c.Shape }

// cursor returns the last reported cursor position on the client.
func (c *Client) cursor() image.Point { c.mu.Lock(); defer c.mu.Unlock(); return c.Cursor }

// setGeometry updates the client desktop rectangle and cursor.
func (c *Client) setGeometry(shape image.Rectangle, cursor image.Point) {
	c.mu.Lock(); defer c.mu.Unlock()
	c.Shape = shape
	c.Cursor = cursor
}

// sequence returns the clipboard sequence number last seen from this client.
func (c *Client) sequence() uint32 { c.clipboardMu.Lock(); defer c.clipboardMu.Unlock(); return c.lastSequence }

// setSequence records the clipboard sequence number reported by this client.
func (c *Client) setSequence(seq uint32) { c.clipboardMu.Lock(); c.lastSequence = seq; c.clipboardMu.Unlock() }

// Server is a primary computer on the wire protocol.
type Server struct {
	opts Options
	log *logging.Logger
	listener net.Listener
	clientsMu sync.Mutex
	clients map[string]*Client
	active *Client
	primary *Client
	position image.Point
	remotePos image.Point
	lastPrimary image.Point
	seq uint32
	stop chan struct{}
	stopOnce sync.Once
	closed bool
	rules []hotkey.Rule
	locked bool
	lastSwitch time.Time
	// posMu guards position, remotePos, lastPrimary and seq.
	posMu sync.Mutex
	// releaseRule is the rule whose release actions are pending.
	releaseRule *hotkey.Rule
}

// New creates a server.
func New(opts Options) *Server {
	if opts.Log == nil { opts.Log = logging.Default() }
	if opts.Input == nil { opts.Input = input.NewNoop() }
	if opts.Config == nil { opts.Config = serverconfig.New() }
	if opts.Settings == nil { opts.Settings = config.New() }
	if opts.ProtocolName == "" { opts.ProtocolName = "Barrier" }
	if opts.Port == 0 { opts.Port = 24800 }
	if opts.MaxClipboardKB == 0 { opts.MaxClipboardKB = 3 * 1024 }
	return &Server{opts: opts, log: opts.Log, clients: map[string]*Client{}, stop: make(chan struct{}), rules: opts.Hotkeys}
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
	ln, err := net.Listen("tcp", addr)
	if err != nil { return err }
	s.listener = ln
	s.primary = &Client{Name: s.computerName(), Shape: s.opts.Input.Shape(), Cursor: center(s.opts.Input.Shape()), primary: true}
	s.active = s.primary
	go s.acceptLoop()
	if ch := s.opts.Input.InputEvents(); ch != nil { go s.inputLoop(ch) }
	if ch := s.opts.Input.ClipboardChanged(); ch != nil { go s.clipboardLoop(ch) }
	s.position = center(s.opts.Input.Shape())
	s.lastPrimary = s.position
	_ = s.opts.Input.Enter(0)
	s.log.Info("listening for clients", "address", ln.Addr().String(), "protocol", s.opts.ProtocolName)
	return nil
}

// Addr returns the listening address.
func (s *Server) Addr() net.Addr { if s.listener == nil { return nil }; return s.listener.Addr() }

func (s *Server) computerName() string {
	if n := s.opts.Settings.GetDefaulted(config.KeyCoreComputerName); n != "" { return config.ComputerName(n) }
	return config.ComputerName("")
}
func center(r image.Rectangle) image.Point { return image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }
func (s *Server) computer(name string) *Client { if name == s.computerName() || name == "" { return s.primary }; s.clientsMu.Lock(); defer s.clientsMu.Unlock(); return s.clients[name] }

// Stop closes all client connections and listeners.
func (s *Server) Stop() error {
	var err error
	s.stopOnce.Do(func() {
		s.setLocalSuppressed(false)
		close(s.stop)
		if s.listener != nil { err = s.listener.Close() }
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

func (s *Server) acceptLoop() {
	for {
		conn, err := s.listener.Accept()
		if err != nil { select { case <-s.stop: return; default: s.log.Warn("accept failed", "error", err); continue } }
		go s.handleConnection(conn)
	}
}

func (s *Server) handleConnection(raw net.Conn) {
	conn := raw
	if s.opts.TLSConfig != nil {
		tc := tls.Server(raw, s.opts.TLSConfig)
		if err := tc.Handshake(); err != nil { s.log.Warn("tls handshake failed", "error", err); raw.Close(); return }
		conn = tc
	}
	defer conn.Close()
	// Server sends hello first.
	if err := protocol.WritePacket(conn, protocol.Hello(s.opts.ProtocolName, protocol.MajorVersion, protocol.MinorVersion)); err != nil { return }
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	payload, err := protocol.ReadPacket(conn)
	if err != nil { return }
	name, major, minor, clientName, err := protocol.ParseHelloBack(payload)
	if err != nil || name == "" { s.log.Warn("bad client hello", "error", err); return }
	if major != protocol.MajorVersion || minor > protocol.MinorVersion {
		_ = protocol.WritePacket(conn, protocol.Incompatible(protocol.MajorVersion, protocol.MinorVersion))
		return
	}
	cn := s.opts.Config.Resolve(clientName)
	if cn == "" { _ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgEUnknown)); return }
	s.clientsMu.Lock()
	_, exists := s.clients[cn]
	s.clientsMu.Unlock()
	if exists { _ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgEBusy)); return }

	// Ask for client geometry (QINF). The client replies with DINF.
	if err := protocol.WritePacket(conn, protocol.Simple(protocol.MsgQInfo)); err != nil { return }
	var infoPayload []byte
	for {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		p, err := protocol.ReadPacket(conn)
		if err != nil { return }
		if len(p) < 4 { return }
		code := string(p[:4])
		if code == "DINF" { infoPayload = p; break }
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
	x, e1 := r.U16(); y, e2 := r.U16(); w, e3 := r.U16(); h, e4 := r.U16(); _, e5 := r.U16(); mx, e6 := r.U16(); my, e7 := r.U16()
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || e7 != nil || int16(w) <= 0 || int16(h) <= 0 { return }
	client := &Client{Name: cn, Conn: conn, Version: minor}
	shape := image.Rect(int(int16(x)), int(int16(y)), int(int16(x))+int(int16(w)), int(int16(y))+int(int16(h)))
	cursor := image.Pt(int(int16(mx)), int(int16(my)))
	if !cursor.In(shape) { cursor = center(shape) }
	client.setGeometry(shape, cursor)
	s.clientsMu.Lock()
	if _, exists := s.clients[cn]; exists { s.clientsMu.Unlock(); _ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgEBusy)); return }
	s.clients[cn] = client
	s.clientsMu.Unlock()
	// Acknowledge DINF and send options (CROP then DSOP) in protocol order.
	if err := protocol.WritePacket(conn, protocol.Simple(protocol.MsgCInfoAck)); err != nil { s.removeClient(client); return }
	s.log.Info("client connected", "name", cn, "version", fmt.Sprintf("%d.%d", major, minor))
	s.sendOptions(client)
	_ = conn.SetReadDeadline(time.Time{})
	done := make(chan struct{})
	if minor >= 3 { go s.keepAlive(client, done) }
	client.readLoop(s)
	close(done)
	s.removeClient(client)
}

func (s *Server) heartbeatInterval() time.Duration {
	ms := s.opts.Settings.IntDefaulted(config.KeyServerHeartbeat)
	if ms < 1000 { ms = 5000 }
	return time.Duration(ms) * time.Millisecond
}

func (s *Server) keepAlive(c *Client, done <-chan struct{}) {
	interval := s.heartbeatInterval()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-done: return
		case <-s.stop: return
		case <-t.C:
			if err := c.send(protocol.Simple(protocol.MsgCKeepAlive)); err != nil { return }
		}
	}
}

func (s *Server) removeClient(c *Client) {
	s.clientsMu.Lock()
	delete(s.clients, c.Name)
	wasActive := s.active == c
	if wasActive { s.active = s.primary; s.opts.Input.Enter(0) }
	s.clientsMu.Unlock()
	if wasActive { s.setLocalSuppressed(false) }
	s.log.Info("client disconnected", "name", c.Name)
}

// setLocalSuppressed asks the input backend to swallow local physical input
// while a remote computer drives the cursor and keyboard.
func (s *Server) setLocalSuppressed(v bool) {
	if sup, ok := s.opts.Input.(input.Suppressor); ok {
		sup.SuppressLocal(v)
	}
}

func (c *Client) send(payload []byte) error {
	c.mu.Lock(); defer c.mu.Unlock()
	if c.closed { return io.ErrClosedPipe }
	return protocol.WritePacket(c.Conn, payload)
}

// sendChunked sends a complete chunked clipboard transfer while holding the
// connection write lock, so no other message can interleave with the chunks.
func (c *Client) sendChunked(id uint8, seq uint32, data []byte) error {
	c.mu.Lock(); defer c.mu.Unlock()
	if c.closed { return io.ErrClosedPipe }
	return protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(c.Conn, p) }, id, seq, data)
}

func (s *Server) sendOptions(c *Client) {
	opts := []uint32{
		protocol.OptionClipboardSharing, boolValue(s.opts.ClipboardEnabled),
		protocol.OptionClipboardSharingSize, uint32(s.opts.MaxClipboardKB),
		protocol.OptionRelativeMouseMoves, boolValue(s.opts.RelativeMoves),
		protocol.OptionHeartbeat, uint32(s.heartbeatInterval()/time.Millisecond),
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

func boolValue(b bool) uint32 { if b { return 1 }; return 0 }

func (c *Client) readLoop(s *Server) {
	for {
		if c.Version >= 3 {
			_ = c.Conn.SetReadDeadline(time.Now().Add(3 * s.heartbeatInterval()))
		}
		payload, err := protocol.ReadPacket(c.Conn)
		if err != nil { return }
		if len(payload) < 4 { return }
		code := string(payload[:4])
		switch code {
		case "DINF":
			r := protocol.NewReader(payload[4:])
			x, e1 := r.U16(); y, e2 := r.U16(); w, e3 := r.U16(); h, e4 := r.U16(); _, e5 := r.U16(); mx, e6 := r.U16(); my, e7 := r.U16()
			if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || e7 != nil || int16(w) <= 0 || int16(h) <= 0 { return }
			shape := image.Rect(int(int16(x)), int(int16(y)), int(int16(x))+int(int16(w)), int(int16(y))+int(int16(h)))
			cursor := image.Pt(int(int16(mx)), int(int16(my)))
			if !cursor.In(shape) { cursor = center(shape) }
			c.setGeometry(shape, cursor)
			c.send(protocol.Simple(protocol.MsgCInfoAck))
		case "QINF":
			s.sendInfo(c)
		case "CIAK", "CNOP", "CALV":
			// CALV is echoed by the client; receiving it proves liveness.
			continue
		case "CCLP":
			if c.Version < 6 || !s.opts.ClipboardEnabled { continue }
			if len(payload) >= 9 { id := payload[4]; seq := uint32(payload[5])<<24|uint32(payload[6])<<16|uint32(payload[7])<<8|uint32(payload[8]); s.grabClipboard(c, id, seq) }
		case "DCLP":
			if c.Version < 6 || !s.opts.ClipboardEnabled { continue }
			if complete, err := c.clipboardAssembler.Add(payload); err == nil && complete {
				clip, err := protocol.UnmarshalClipboard(c.clipboardAssembler.Data.Bytes(), 0)
				if err == nil {
					id := c.clipboardAssembler.ID
					c.clipboardMu.Lock(); c.clipboard[id] = *clip; c.clipboardMu.Unlock()
					s.broadcastClipboard(c, id, clip)
				}
				c.clipboardAssembler.Reset()
			}
		case "EBAD":
			return
		}
	}
}

func (s *Server) sendInfo(c *Client) {
	r := s.opts.Input.Shape()
	x, y := s.opts.Input.CursorPos()
	c.send(protocol.Info(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), 0, int32(x), int32(y)))
}

func (s *Server) grabClipboard(c *Client, id uint8, seq uint32) {
	if id >= protocol.ClipboardEnd { return }
	c.setSequence(seq)
	s.clientsMu.Lock()
	targets := make([]*Client, 0, len(s.clients))
	for _, other := range s.clients { if other != c && other.Version >= 6 { targets = append(targets, other) } }
	s.clientsMu.Unlock()
	for _, other := range targets { _ = other.send(protocol.ClipboardGrab(id, seq)) }
}

func (s *Server) broadcastClipboard(from *Client, id uint8, clip *protocol.Clipboard) {
	if !s.opts.ClipboardEnabled { return }
	data := clip.Marshal()
	s.clientsMu.Lock()
	targets := make([]*Client, 0, len(s.clients))
	for _, c := range s.clients { if c != from && c.Version >= 6 { targets = append(targets, c) } }
	s.clientsMu.Unlock()
	for _, c := range targets { _ = c.sendChunked(id, c.sequence(), data) }
}

func (s *Server) clipboardLoop(ch <-chan uint32) {
	for {
		select {
		case <-s.stop: return
		case id := <-ch:
			if !s.opts.ClipboardEnabled || id >= protocol.ClipboardEnd { continue }
			data, err := s.opts.Input.Clipboard(id)
			if err != nil || len(data) == 0 { continue }
			clip := &protocol.Clipboard{}; clip.Set(id, data)
			if s.primary != nil {
				s.primary.clipboardMu.Lock(); s.primary.clipboard[id] = *clip; s.primary.clipboardMu.Unlock()
			}
			payload := clip.Marshal()
			s.clientsMu.Lock()
			targets := make([]*Client, 0, len(s.clients))
			for _, c := range s.clients { if c.Version >= 6 { targets = append(targets, c) } }
			s.clientsMu.Unlock()
			for _, c := range targets { _ = c.sendChunked(uint8(id), c.sequence(), payload) }
		}
	}
}

func (s *Server) inputLoop(ch <-chan input.Event) {
	for {
		select {
		case <-s.stop: return
		case ev := <-ch:
			s.handleEvent(ev)
		}
	}
}

func (s *Server) handleEvent(ev input.Event) {
	s.clientsMu.Lock(); active := s.active; s.clientsMu.Unlock()
	if active == nil { return }
	if active.primary {
		if s.matchHotkey(ev) { return }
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
	s.posMu.Lock()
	dx, dy := x-s.lastPrimary.X, y-s.lastPrimary.Y
	s.lastPrimary = image.Pt(x, y)
	if dx == 0 && dy == 0 { s.posMu.Unlock(); return }
	s.remotePos.X += dx
	s.remotePos.Y += dy
	pos := s.remotePos
	s.posMu.Unlock()
	shape := active.shape()
	if shape.Empty() { shape = image.Rect(0, 0, 1920, 1080) }
	if pos.X < shape.Min.X || pos.X >= shape.Max.X || pos.Y < shape.Min.Y || pos.Y >= shape.Max.Y {
		active.send(protocol.Simple(protocol.MsgCLeave))
		s.clientsMu.Lock(); s.active = s.primary; s.clientsMu.Unlock()
		s.setLocalSuppressed(false)
		center := center(s.opts.Input.Shape())
		s.posMu.Lock(); s.position = center; s.lastPrimary = center; s.posMu.Unlock()
		_ = s.opts.Input.MoveCursor(center.X, center.Y)
		return
	}
	active.send(protocol.MouseRelativeMove(int32(dx), int32(dy)))
}

func (s *Server) sendToActive(payload []byte) { s.clientsMu.Lock(); c := s.active; s.clientsMu.Unlock(); if c != nil && !c.primary { c.send(payload) } }

func (s *Server) onPrimaryMove(x, y int) {
	r := s.opts.Input.Shape()
	s.posMu.Lock(); s.position = image.Pt(x, y); s.posMu.Unlock()
	var dir serverconfig.Direction
	switch {
	case x < r.Min.X: dir = serverconfig.Left
	case x >= r.Max.X: dir = serverconfig.Right
	case y < r.Min.Y: dir = serverconfig.Top
	case y >= r.Max.Y: dir = serverconfig.Bottom
	default:
		s.clientsMu.Lock(); if s.active != nil && !s.active.primary { s.active.send(protocol.MouseMove(int32(x), int32(y))) }; s.clientsMu.Unlock(); return
	}
	pos := 0.5
	if dir == serverconfig.Left || dir == serverconfig.Right { if r.Dx() > 0 { pos = float64(x-r.Min.X)/float64(r.Dx()) } } else { if r.Dy() > 0 { pos = float64(y-r.Min.Y)/float64(r.Dy()) } }
	name, mapped, ok := s.opts.Config.Neighbor(s.computerName(), dir, pos)
	if !ok { return }
	dest := s.computer(name); if dest == nil || dest.primary { return }
	var ex, ey int
	if lc := dest.cursor(); true {
		ex, ey = lc.X, lc.Y
	}
	shape := dest.shape()
	if dir == serverconfig.Left || dir == serverconfig.Right {
		ex = int(float64(shape.Min.X) + mapped*float64(shape.Dx()))
	} else {
		ey = int(float64(shape.Min.Y) + mapped*float64(shape.Dy()))
	}
	s.switchToAt(dest, ex, ey)
}

// Locked reports whether the cursor is locked to the active computer.
func (s *Server) Locked() bool { s.clientsMu.Lock(); defer s.clientsMu.Unlock(); return s.locked }

// JumpTo switches to a named computer if it is connected.
func (s *Server) JumpTo(name string) bool {
	s.clientsMu.Lock(); dest := s.clients[name]; active := s.active; s.clientsMu.Unlock()
	if dest == nil || dest == active { return false }
	return s.switchTo(dest)
}

// SwitchDirection moves to the linked neighbor in a direction.
func (s *Server) SwitchDirection(dir serverconfig.Direction) bool {
	s.clientsMu.Lock(); active := s.active; s.clientsMu.Unlock()
	if active == nil { return false }
	name, _, ok := s.opts.Config.Neighbor(active.Name, dir, 0.5); if !ok { return false }
	return s.JumpTo(name)
}

// ToggleLock toggles cursor lock-to-computer mode.
func (s *Server) ToggleLock() bool { s.clientsMu.Lock(); s.locked = !s.locked; v := s.locked; s.clientsMu.Unlock(); return v }

func (s *Server) switchTo(dest *Client) bool { c := dest.cursor(); return s.switchToAt(dest, c.X, c.Y) }

func (s *Server) switchToAt(dest *Client, x, y int) bool {
	s.clientsMu.Lock(); old := s.active; s.active = dest; s.clientsMu.Unlock()
	if old != nil && !old.primary { old.send(protocol.Simple(protocol.MsgCLeave)) }
	s.posMu.Lock()
	s.seq++
	seq := s.seq
	s.remotePos = image.Pt(x, y)
	if dest.primary {
		s.lastPrimary = s.position
	} else {
		// Remote mouse capture reports synthetic coordinates starting at zero.
		s.lastPrimary = image.Point{}
	}
	s.posMu.Unlock()
	s.setLocalSuppressed(!dest.primary)
	dest.send(protocol.Enter(int32(x), int32(y), seq, s.opts.Input.ActiveModifiers()))
	if s.opts.EnableEnterCommand { go runConfigured(s.opts.EnterCommand) }
	if s.opts.EnableExitCommand { go runConfigured(s.opts.ExitCommand) }
	return true
}

func runConfigured(cmd string) {
	if cmd == "" { return }
	var c *exec.Cmd
	if runtime.GOOS == "windows" { c = exec.Command("cmd.exe", "/C", cmd) } else { c = exec.Command("sh", "-c", cmd) }
	_ = c.Run()
}

func (s *Server) matchHotkey(ev input.Event) bool {
	// Release actions fire on the matching key/button release.
	if ev.Kind == input.EventKeyUp || ev.Kind == input.EventMouseUp {
		if r := s.releaseRule; r != nil {
			s.releaseRule = nil
			s.runHotkeyActions(r.Release)
		}
		return false
	}
	for i := range s.rules {
		r := &s.rules[i]
		match := false
		switch ev.Kind {
		case input.EventKeyDown:
			match = r.MatchKey(ev.Key.KeyID, ev.Key.Mask)
		case input.EventMouseDown:
			match = r.MatchMouse(uint8(ev.Button))
		}
		if !match { continue }
		if len(r.Release) > 0 { s.releaseRule = r }
		s.runHotkeyActions(r.Press)
		return true
	}
	return false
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
		case hotkey.ActionLockCursor:
			switch a.LockMode {
			case "on": s.clientsMu.Lock(); s.locked = true; s.clientsMu.Unlock()
			case "off": s.clientsMu.Lock(); s.locked = false; s.clientsMu.Unlock()
			default: s.ToggleLock()
			}
		case hotkey.ActionKeyDown:
			s.sendToActive(protocol.KeyDown(activeVersion(s), a.Key, a.Mask, 0, ""))
		case hotkey.ActionKeyUp:
			s.sendToActive(protocol.KeyUp(activeVersion(s), a.Key, a.Mask, 0))
		case hotkey.ActionKeystroke, hotkey.ActionMouseButton:
			s.sendToActive(protocol.KeyDown(activeVersion(s), a.Key, a.Mask, 0, ""))
			s.sendToActive(protocol.KeyUp(activeVersion(s), a.Key, a.Mask, 0))
		case hotkey.ActionMouseDown:
			s.sendToActive(protocol.MouseDown(a.Button))
		case hotkey.ActionMouseUp:
			s.sendToActive(protocol.MouseUp(a.Button))
		case hotkey.ActionRestartServer:
			s.log.Info("hotkey requested server restart (no-op in-process)")
		}
	}
}

func activeVersion(s *Server) uint16 { s.clientsMu.Lock(); defer s.clientsMu.Unlock(); if s.active == nil { return protocol.MinorVersion }; return s.active.Version }

func (s *Server) nextComputer() {
	names := s.Clients(); if len(names) == 0 { return }
	s.clientsMu.Lock(); current := s.active.Name; primary := s.active.primary; s.clientsMu.Unlock()
	if primary { s.JumpTo(names[0]); return }
	for i, n := range names { if n == current { s.JumpTo(names[(i+1)%len(names)]); return } }
	s.JumpTo(names[0])
}

// Clients returns a snapshot of connected secondary client names.
func (s *Server) Clients() []string {
	s.clientsMu.Lock(); defer s.clientsMu.Unlock()
	out := make([]string, 0, len(s.clients)); for n := range s.clients { out = append(out, n) }; sort.Strings(out); return out
}

// ActiveName returns the currently focused computer.
func (s *Server) ActiveName() string { s.clientsMu.Lock(); defer s.clientsMu.Unlock(); if s.active == nil { return "" }; return s.active.Name }
