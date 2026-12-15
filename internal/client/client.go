// Package client implements the secondary/client side of the wire protocol.
package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/layout"
	"github.com/lan-mouse/lan-mouse/internal/protocol"
	"github.com/lan-mouse/lan-mouse/internal/transport"
)

// Options configures a secondary client.
type Options struct {
	Settings *config.Values
	Input input.Backend
	Log *logging.Logger
	ServerHosts []string
	Port int
	TLSConfig *tls.Config
	QUIC bool
	Name string
	ReconnectMin time.Duration
	ReconnectMax time.Duration
}

// Client is a secondary client on the wire protocol.
type Client struct {
	opts Options
	log *logging.Logger
	mu sync.Mutex
	writeMu sync.Mutex
	conn net.Conn
	closed bool
	version uint16
	active bool
	sequence uint32
	serverLayouts []string
	xScale, yScale float64
	invertX, invertY bool
	clipboardEnabled bool
	clipboardAssembler protocol.ClipboardAssembler
	clipboard [protocol.ClipboardEnd]protocol.Clipboard
	stop chan struct{}
	lastClipboard [protocol.ClipboardEnd][]byte
	quicProbeTimeout time.Duration
	quicUnavailable  map[string]time.Time
}

// New creates a client.
func New(opts Options) *Client {
	if opts.Log == nil { opts.Log = logging.Default() }
	if opts.Input == nil { opts.Input = input.NewNoop() }
	if opts.Settings == nil { opts.Settings = config.New() }
	if opts.Port == 0 { opts.Port = 24800 }
	if opts.Name == "" { opts.Name = config.ComputerName(opts.Settings.GetDefaulted(config.KeyCoreComputerName)) }
	if opts.ReconnectMin <= 0 { opts.ReconnectMin = time.Second }
	if opts.ReconnectMax <= 0 { opts.ReconnectMax = 10 * time.Second }
	return &Client{
		opts: opts, log: opts.Log, xScale: 1, yScale: 1, stop: make(chan struct{}),
		quicProbeTimeout: 2 * time.Second, quicUnavailable: map[string]time.Time{},
	}
}

// Run connects and reconnects until Stop is called.
func (c *Client) Run() error {
	backoff := c.opts.ReconnectMin
	for {
		select { case <-c.stop: return nil; default: }
		err := c.connectOnce()
		if err != nil { c.log.Warn("connection failed", "error", err) }
		select { case <-c.stop: return nil; case <-time.After(backoff): }
		backoff *= 2
		if backoff > c.opts.ReconnectMax { backoff = c.opts.ReconnectMax }
	}
}

// Stop terminates the current connection and reconnect loop.
func (c *Client) Stop() {
	c.mu.Lock(); if !c.closed { close(c.stop); c.closed = true }; if c.conn != nil { c.conn.Close() }; c.mu.Unlock()
}

func (c *Client) connectOnce() error {
	hosts := c.opts.ServerHosts
	if len(hosts) == 0 { hosts = c.opts.Settings.List(config.KeyClientRemoteHost) }
	if len(hosts) == 0 { return errors.New("no remote host configured") }
	var lastErr error
	for _, host := range hosts {
		host = strings.TrimSpace(host)
		if host == "" { continue }
		addr := host
		if _, _, err := net.SplitHostPort(addr); err != nil { addr = net.JoinHostPort(host, fmt.Sprint(c.opts.Port)) }
		conn, transportName, err := c.dialHost(addr, host)
		if err != nil { lastErr = err; continue }
		c.mu.Lock(); c.conn = conn; c.mu.Unlock()
		c.log.Info("connected to server", "address", addr, "transport", transportName)
		err = c.serve(conn)
		c.mu.Lock(); if c.conn == conn { c.conn = nil }; c.mu.Unlock()
		return err
	}
	return lastErr
}

func (c *Client) quicUsable(host string) bool {
	c.mu.Lock(); defer c.mu.Unlock()
	if until, ok := c.quicUnavailable[host]; ok {
		if time.Now().Before(until) { return false }
		delete(c.quicUnavailable, host)
	}
	return true
}

func (c *Client) markQUICUnavailable(host string) {
	c.mu.Lock(); defer c.mu.Unlock()
	if c.quicUnavailable == nil { c.quicUnavailable = map[string]time.Time{} }
	c.quicUnavailable[host] = time.Now().Add(10 * time.Minute)
}

func (c *Client) dialHost(addr, host string) (net.Conn, string, error) {
	if c.opts.QUIC && c.quicUsable(host) {
		probe := c.quicProbeTimeout
		if probe <= 0 { probe = 2 * time.Second }
		ctx, cancel := context.WithTimeout(context.Background(), probe)
		conn, err := transport.DialQUIC(ctx, addr, c.opts.TLSConfig)
		cancel()
		if err == nil { return conn, "quic", nil }
		if errors.Is(err, transport.ErrPeerRejected) { return nil, "quic", err }
		c.log.Debug("quic dial failed, falling back to tcp", "host", host, "error", err)
		c.markQUICUnavailable(host)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := transport.DialTCP(ctx, addr, c.opts.TLSConfig)
	if err != nil { return nil, "tcp", err }
	return conn, "tcp", nil
}

func (c *Client) serve(conn net.Conn) error {
	defer conn.Close()
	connDone := make(chan struct{})
	defer close(connDone)
	// Receive server hello.
	payload, err := protocol.ReadPacket(conn)
	if err != nil { return err }
	name, major, minor, err := protocol.ParseHello(payload)
	if err != nil { return err }
	if major != protocol.MajorVersion { return fmt.Errorf("incompatible server protocol %d.%d", major, minor) }
	if minor > protocol.MinorVersion { minor = protocol.MinorVersion }
	c.mu.Lock(); c.version = minor; c.clipboardAssembler.Reset(); c.mu.Unlock()
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, protocol.MajorVersion, minor, c.opts.Name)); err != nil { return err }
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
		if err != nil { select { case <-c.stop: return nil; default: return err } }
		if len(payload) < 4 { return protocol.ErrShortPacket }
		code := string(payload[:4])
		if err := c.handle(conn, payload); err != nil { return err }
		if code == "CALV" { gotKeepAlive = true }
		if code == "DSOP" { handshakeDone = true }
		if code == "DSOP" && !clipboardStarted {
			clipboardStarted = true
			if c.Version() >= 6 {
				go c.watchClipboard(conn, connDone)
			}
		}
	}
}

func (c *Client) write(conn net.Conn, p []byte) error {
	c.writeMu.Lock(); defer c.writeMu.Unlock()
	return protocol.WritePacket(conn, p)
}

// writeChunked writes a complete chunked clipboard transfer while holding the
// connection write lock so no other message interleaves with its chunks.
func (c *Client) writeChunked(conn net.Conn, id uint8, seq uint32, data []byte) error {
	c.writeMu.Lock(); defer c.writeMu.Unlock()
	return protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(conn, p) }, id, seq, data)
}

// writeClipboard announces a clipboard grab and writes its data atomically.
func (c *Client) writeClipboard(conn net.Conn, id uint8, seq uint32, data []byte) error {
	c.writeMu.Lock(); defer c.writeMu.Unlock()
	if err := protocol.WritePacket(conn, protocol.ClipboardGrab(id, seq)); err != nil { return err }
	return protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(conn, p) }, id, seq, data)
}

func (c *Client) sequenceValue() uint32 { c.mu.Lock(); defer c.mu.Unlock(); return c.sequence }

func (c *Client) clipboardAllowed() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.clipboardEnabled }

func (c *Client) watchClipboard(conn net.Conn, done <-chan struct{}) {
	if c.Version() < 6 { return }
	ch := c.opts.Input.ClipboardChanged()
	if ch == nil { return }
	for {
		select {
		case <-c.stop: return
		case <-done: return
		case id := <-ch:
			if !c.clipboardAllowed() || id >= protocol.ClipboardEnd { continue }
			cid := uint8(id)
			data, err := c.opts.Input.Clipboard(uint32(id))
			if err != nil || len(data) == 0 { continue }
			clip := &protocol.Clipboard{}; clip.Set(uint32(id), data)
			payload := clip.Marshal()
			c.mu.Lock()
			same := string(payload) == string(c.lastClipboard[id])
			if !same { c.lastClipboard[cid] = payload }
			seq := c.sequence
			c.mu.Unlock()
			if same { continue }
			c.log.Info("sending clipboard", "id", cid, "bytes", len(data))
			if err := c.writeClipboard(conn, cid, seq, payload); err != nil { return }
		}
	}
}

func (c *Client) sendInfo(conn net.Conn) error {
	r := c.opts.Input.Shape(); x, y := c.opts.Input.CursorPos()
	return protocol.WritePacket(conn, protocol.Info(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), 0, int32(x), int32(y)))
}

func (c *Client) handle(conn net.Conn, p []byte) error {
	if len(p) < 4 { return protocol.ErrShortPacket }
	code := string(p[:4])
	switch code {
	case "CINN":
		r := protocol.NewReader(p[4:])
		x, e1 := r.U16(); y, e2 := r.U16(); seq, e3 := r.U32(); mask, e4 := r.U16()
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil { return protocol.ErrShortPacket }
		c.mu.Lock(); c.sequence = seq; c.active = true; c.mu.Unlock()
		if err := c.opts.Input.Enter(mask); err != nil { return err }
		c.log.Info("entered by server", "x", int(int16(x)), "y", int(int16(y)))
		return c.opts.Input.MoveCursor(int(int16(x)), int(int16(y)))
	case "COUT":
		c.log.Info("left by server")
		c.mu.Lock(); c.active = false; c.mu.Unlock()
		if err := c.opts.Input.Leave(); err != nil { return err }
		// Clipboard changes are pushed as they happen by watchClipboard.
		// Re-sending cached inbound data here would overwrite a newer copy on
		// the server with stale content.
		return nil
	case "DKDL", "DKDN":
		return c.handleKey(conn, p, false)
	case "DKRP":
		return c.handleKey(conn, p, true)
	case "DKUP":
		r := protocol.NewReader(p[4:]); key, e1 := r.U16(); mask, e2 := r.U16()
		var button uint16
		if c.Version() >= 1 { button, _ = r.U16() }
		if e1 != nil || e2 != nil { return protocol.ErrShortPacket }
		return c.opts.Input.SynthesizeKey(input.KeyEvent{KeyID: uint32(key), Mask: mask, Button: button, KeyUp: true})
	case "DMDN":
		if len(p) < 5 { return protocol.ErrShortPacket }; return c.opts.Input.MouseDown(input.MouseButton(p[4]))
	case "DMUP":
		if len(p) < 5 { return protocol.ErrShortPacket }; return c.opts.Input.MouseUp(input.MouseButton(p[4]))
	case "DMMV":
		r := protocol.NewReader(p[4:]); x, e1 := r.U16(); y, e2 := r.U16(); if e1 != nil || e2 != nil { return protocol.ErrShortPacket }; return c.opts.Input.MoveCursor(int(int16(x)), int(int16(y)))
	case "DMRM":
		r := protocol.NewReader(p[4:]); x, e1 := r.U16(); y, e2 := r.U16(); if e1 != nil || e2 != nil { return protocol.ErrShortPacket }; return c.opts.Input.MoveRelative(int(int16(x)), int(int16(y)))
	case "DMWM":
		r := protocol.NewReader(p[4:]); dx, dy := 0, 0
		if c.Version() >= 3 {
			a, e1 := r.U16(); b, e2 := r.U16(); if e1 != nil || e2 != nil { return protocol.ErrShortPacket }; dx, dy = int(int16(a)), int(int16(b))
		} else {
			b, e := r.U16(); if e != nil { return e }; dy = int(int16(b))
		}
		dx = c.scaled(dx, false); dy = c.scaled(dy, true)
		return c.opts.Input.Wheel(dx, dy)
	case "CSEC":
		if len(p) < 5 { return protocol.ErrShortPacket }
		return nil
	case "CROP":
		c.resetOptions(); return nil
	case "DSOP":
		opts, err := protocol.ParseOptions(p); if err != nil { return err }; c.applyOptions(opts); return nil
	case "CCLP":
		r := protocol.NewReader(p[4:]); id, e1 := r.U8(); seq, e2 := r.U32(); if e1 != nil || e2 != nil { return protocol.ErrShortPacket }
		c.mu.Lock(); c.sequence = seq; c.mu.Unlock()
		if id >= protocol.ClipboardEnd || c.Version() < 6 { return nil }
		// CCLP tells this computer that another computer grabbed the clipboard.
		c.clipboardAssembler.Reset()
		return nil
	case "QINF":
		return c.sendInfo(conn)
	case "DCLP":
		if c.Version() < 6 { return nil }
		return c.receiveClipboard(p)
	case "CALV":
		return c.write(conn, protocol.Simple(protocol.MsgCKeepAlive))
	case "CNOP", "CIAK":
		return nil
	case "CBYE":
		return errors.New("server closed connection")
	case "EBAD", "EBSY", "EUNK":
		return fmt.Errorf("server refused connection: %s", code)
	case "LSYN":
		r := protocol.NewReader(p[4:]); s, err := r.String(); if err == nil { c.serverLayouts = strings.Split(s, ",") }; return nil
	case "SECN":
		return nil
	}
	return nil
}

func (c *Client) handleKey(conn net.Conn, p []byte, repeat bool) error {
	r := protocol.NewReader(p[4:]); key, e1 := r.U16(); mask, e2 := r.U16()
	var count, button uint16
	if repeat {
		count, _ = r.U16(); if c.Version() >= 1 { button, _ = r.U16() }
	} else if c.Version() >= 1 { button, _ = r.U16() }
	if e1 != nil || e2 != nil { return protocol.ErrShortPacket }
	var lang string
	if c.Version() >= 8 { lang, _ = r.String() }
	ev := input.KeyEvent{KeyID: uint32(key), Mask: mask, Button: button, Repeat: count, Lang: lang}
	if repeat { ev.IsRepeat = true }
	return c.opts.Input.SynthesizeKey(ev)
}

func (c *Client) resetOptions() {
	c.mu.Lock()
	c.clipboardEnabled = false; c.xScale, c.yScale = 1, 1; c.invertX, c.invertY = false, false
	c.mu.Unlock()
}

func (c *Client) applyOptions(opts map[uint32]int32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := opts[protocol.OptionClipboardSharing]; ok { c.clipboardEnabled = v != 0 }
	if _, ok := opts[protocol.OptionClipboardSharing]; !ok { c.clipboardEnabled = true }
	if v, ok := opts[protocol.OptionClipboardSharingSize]; ok && v <= 0 { c.clipboardEnabled = false }
	if v, ok := opts[protocol.OptionRelativeMouseMoves]; ok { _ = v }
	c.xScale = c.opts.Settings.FloatDefaulted(config.KeyClientXScrollScale)
	c.yScale = c.opts.Settings.FloatDefaulted(config.KeyClientYScrollScale)
	c.invertX = c.opts.Settings.BoolDefaulted(config.KeyClientInvertXScroll)
	c.invertY = c.opts.Settings.BoolDefaulted(config.KeyClientInvertYScroll)
}

func (c *Client) receiveClipboard(p []byte) error {
	if c.Version() < 6 { return nil }
	complete, err := c.clipboardAssembler.Add(p)
	if err != nil { return err }
	if !complete { return nil }
	id := c.clipboardAssembler.ID
	clip, err := protocol.UnmarshalClipboard(c.clipboardAssembler.Data.Bytes(), 0)
	if err != nil { return err }
	// Remember the installed data as if we had sent it ourselves so the local
	// clipboard poller does not echo the received data back to the server.
	c.mu.Lock()
	c.clipboard[id] = *clip
	for f := uint32(0); f < protocol.TotalFormats; f++ {
		if clip.Has(f) && f < protocol.ClipboardEnd {
			single := &protocol.Clipboard{}; single.Set(f, clip.Get(f))
			c.lastClipboard[f] = single.Marshal()
		}
	}
	c.mu.Unlock()
	c.log.Info("remote clipboard applied", "id", id, "bytes", len(clip.Get(0)))
	for f := uint32(0); f < protocol.TotalFormats; f++ { if clip.Has(f) { _ = c.opts.Input.SetClipboard(f, clip.Get(f)) } }
	c.clipboardAssembler.Reset()
	return nil
}

func (c *Client) scaled(delta int, vertical bool) int {
	c.mu.Lock()
	scale := c.xScale
	invert := c.invertX
	if vertical { scale, invert = c.yScale, c.invertY }
	c.mu.Unlock()
	return layout.SetScrollScale(delta, scale, invert)
}

// Connected reports whether the client has an active socket.
func (c *Client) Connected() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.conn != nil && !c.closed }

// Version returns the negotiated protocol minor version.
func (c *Client) Version() uint16 { c.mu.Lock(); defer c.mu.Unlock(); return c.version }
