package server

import (
	"image"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/client"
	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/protocol"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func edgeTestServer(t *testing.T, side serverconfig.Direction) (*Server, *input.Noop) {
	t.Helper()
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	_ = cfg.AddComputer("client1")
	if err := cfg.AddLink(serverconfig.Link{
		Computer: "host", Side: side,
		Src: serverconfig.Interval{Start: 0, End: 1},
		Target: "client1", Dst: serverconfig.Interval{Start: 0, End: 1},
	}); err != nil {
		t.Fatal(err)
	}
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "host")
	backend := input.NewNoop()
	s := New(Options{
		Config: cfg, Settings: settings, Input: backend,
		Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0",
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	return s, backend
}

func handshakeClient(t *testing.T, s *Server, name string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	p, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	helloName, _, _, err := protocol.ParseHello(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := protocol.WritePacket(conn, protocol.HelloBack(helloName, 1, 8, name)); err != nil {
		t.Fatal(err)
	}
	p, err = protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if protocol.Code(p) != protocol.MsgQInfo {
		t.Fatalf("expected QINF, got %q", protocol.Code(p))
	}
	if err := protocol.WritePacket(conn, protocol.Info(0, 0, 1920, 1080, 0, 960, 540)); err != nil {
		t.Fatal(err)
	}
	for {
		p, err = protocol.ReadPacket(conn)
		if err != nil {
			t.Fatal(err)
		}
		if protocol.Code(p) == protocol.MsgDSetOptions {
			break
		}
	}
	_ = conn.SetDeadline(time.Time{})
	return conn
}

// Cursor coordinates are clamped to [Min, Max-1] on every platform backend, so
// reaching the last pixel of an edge must trigger the switch.
func TestPrimaryMouseEdgeSwitchesToNeighbor(t *testing.T) {
	s, _ := edgeTestServer(t, serverconfig.Right)
	conn := handshakeClient(t, s, "client1")
	waitForClient(t, s, "client1")

	// Interior motion must stay on the primary screen.
	s.onPrimaryMove(1900, 540)
	if got := s.ActiveName(); got != "host" {
		t.Fatalf("interior move switched active to %q", got)
	}

	// The right-most pixel of the primary screen must cross to the neighbor.
	s.onPrimaryMove(1919, 540)
	if got := s.ActiveName(); got != "client1" {
		t.Fatalf("edge move did not switch, active = %q", got)
	}

	// The neighbor must be entered at its left edge, mapped along the shared
	// vertical edge (y ~= 540), not the horizontal axis.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		p, err := protocol.ReadPacket(conn)
		if err != nil {
			t.Fatalf("no CINN after switch: %v", err)
		}
		if protocol.Code(p) != protocol.MsgCEnter {
			continue
		}
		r := protocol.NewReader(p[4:])
		rawX, _ := r.U16()
		rawY, _ := r.U16()
		x, y := int(int16(rawX)), int(int16(rawY))
		if x != 0 {
			t.Fatalf("entry x = %d, want 0 (neighbor left edge)", x)
		}
		if y < 500 || y > 580 {
			t.Fatalf("entry y = %d, want mapped vertical position near 540", y)
		}
		return
	}
}

func waitForClient(t *testing.T, s *Server, name string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, c := range s.Clients() {
			if c == name {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("client %q did not connect", name)
}

type recordingBackend struct {
	*input.Noop
	mu     sync.Mutex
	shape  image.Rectangle
	moves  []image.Point
	rel    []image.Point
	enters int
	leaves int
}

func newRecordingBackend() *recordingBackend {
	return &recordingBackend{Noop: input.NewNoop()}
}

func (r *recordingBackend) Shape() image.Rectangle {
	if r.shape.Empty() {
		return r.Noop.Shape()
	}
	return r.shape
}

func (r *recordingBackend) MoveCursor(x, y int) error {
	r.mu.Lock()
	r.moves = append(r.moves, image.Pt(x, y))
	r.mu.Unlock()
	return nil
}
func (r *recordingBackend) MoveRelative(dx, dy int) error {
	r.mu.Lock()
	r.rel = append(r.rel, image.Pt(dx, dy))
	r.mu.Unlock()
	return nil
}
func (r *recordingBackend) Enter(uint16) error { r.mu.Lock(); r.enters++; r.mu.Unlock(); return nil }
func (r *recordingBackend) Leave() error       { r.mu.Lock(); r.leaves++; r.mu.Unlock(); return nil }

func (r *recordingBackend) lastCursor() image.Point {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.moves) == 0 {
		return image.Point{}
	}
	return r.moves[len(r.moves)-1]
}

func (r *recordingBackend) relativeCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.rel)
}

func (r *recordingBackend) enterLeave() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.enters, r.leaves
}

func waitUntil(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(msg)
}

// Primary -> secondary must cross at the edge, and the secondary cursor
// returning past its far edge must hand control back to the primary.
func TestSecondaryCursorReturnsToPrimary(t *testing.T) {
	s, primary := edgeTestServer(t, serverconfig.Left)

	clientSettings := config.New()
	clientSettings.Set(config.KeyCoreComputerName, "client1")
	cb := newRecordingBackend()
	cl := client.New(client.Options{
		Settings: clientSettings, Input: cb, Log: logging.New("error", ""),
		ServerHosts: []string{"127.0.0.1"},
		Port:        s.Addr().(*net.TCPAddr).Port,
		Name:        "client1",
	})
	go func() { _ = cl.Run() }()
	t.Cleanup(cl.Stop)
	waitForClient(t, s, "client1")

	// Reach the left-most pixel of the primary screen: enter the neighbor at
	// its right edge, vertically mapped.
	primary.Inject(input.Event{Kind: input.EventMouseMove, X: 0, Y: 540})
	waitUntil(t, func() bool { return s.ActiveName() == "client1" }, "did not switch to client1")
	waitUntil(t, func() bool { return cb.lastCursor().X == 1919 }, "client cursor did not enter at right edge")
	if y := cb.lastCursor().Y; y < 500 || y > 580 {
		t.Fatalf("client entry y = %d, want near 540", y)
	}

	// Move left on the secondary: the server must forward absolute client
	// coordinates (not accelerated relative deltas) so the real cursor stays
	// in sync with the server's model.
	for _, ev := range []image.Point{{-20, 0}, {-60, 0}, {-100, 0}} {
		primary.Inject(input.Event{Kind: input.EventMouseMove, X: ev.X, Y: ev.Y})
	}
	waitUntil(t, func() bool { return cb.lastCursor().X == 1819 }, "client cursor did not track absolute position")
	if n := cb.relativeCount(); n != 0 {
		t.Fatalf("client received %d relative moves, want absolute moves only", n)
	}

	// Reverse direction and cross back over the right edge.
	for _, ev := range []image.Point{{-60, 0}, {-10, 0}, {0, 0}, {5, 0}} {
		primary.Inject(input.Event{Kind: input.EventMouseMove, X: ev.X, Y: ev.Y})
	}
	waitUntil(t, func() bool { return s.ActiveName() == "host" }, "cursor did not return to primary")
	waitUntil(t, func() bool {
		_, leaves := cb.enterLeave()
		return leaves >= 1
	}, "client did not receive COUT")
}

// Returning from a secondary must place the local cursor on the primary edge
// that faces the secondary at the mapped vertical position, not in the centre.
func TestSecondaryReturnsToPrimaryFacingEdge(t *testing.T) {
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	_ = cfg.AddComputer("client1")
	if err := cfg.AddLink(serverconfig.Link{
		Computer: "host", Side: serverconfig.Left,
		Src: serverconfig.Interval{Start: 0, End: 1},
		Target: "client1", Dst: serverconfig.Interval{Start: 0, End: 1},
	}); err != nil {
		t.Fatal(err)
	}
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "host")
	primary := newRecordingBackend()
	s := New(Options{
		Config: cfg, Settings: settings, Input: primary,
		Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0",
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })

	clientSettings := config.New()
	clientSettings.Set(config.KeyCoreComputerName, "client1")
	cb := newRecordingBackend()
	cl := client.New(client.Options{
		Settings: clientSettings, Input: cb, Log: logging.New("error", ""),
		ServerHosts: []string{"127.0.0.1"},
		Port:        s.Addr().(*net.TCPAddr).Port,
		Name:        "client1",
	})
	go func() { _ = cl.Run() }()
	t.Cleanup(cl.Stop)
	waitForClient(t, s, "client1")

	// Enter client1 from the primary's left edge at y = 270.
	primary.Inject(input.Event{Kind: input.EventMouseMove, X: 0, Y: 270})
	waitUntil(t, func() bool { return s.ActiveName() == "client1" }, "did not switch to client1")
	waitUntil(t, func() bool { return cb.lastCursor().X == 1919 }, "client cursor did not enter at right edge")
	if y := cb.lastCursor().Y; y != 270 {
		t.Fatalf("client entry y = %d, want 270", y)
	}

	// Exit past the client's right edge: the primary is to its right, so the
	// cursor must reappear one pixel inside the primary's left edge at y = 270.
	primary.Inject(input.Event{Kind: input.EventMouseMove, X: 101, Y: 0})
	waitUntil(t, func() bool { return s.ActiveName() == "host" }, "cursor did not return to primary")
	waitUntil(t, func() bool { return primary.lastCursor() != (image.Point{}) }, "primary cursor was not repositioned")
	if got := primary.lastCursor(); got != (image.Pt(1, 270)) {
		t.Fatalf("primary return cursor = %v, want (1,270) near the facing left edge", got)
	}
}

// Different resolutions/scaling must map the primary motion onto the client's
// full screen so every part of the client desktop is reachable.
func TestSecondaryMouseScalesToClientShape(t *testing.T) {
	s, primary := edgeTestServer(t, serverconfig.Left)

	clientSettings := config.New()
	clientSettings.Set(config.KeyCoreComputerName, "client1")
	cb := newRecordingBackend()
	cb.shape = image.Rect(0, 0, 2560, 1440)
	cl := client.New(client.Options{
		Settings: clientSettings, Input: cb, Log: logging.New("error", ""),
		ServerHosts: []string{"127.0.0.1"},
		Port:        s.Addr().(*net.TCPAddr).Port,
		Name:        "client1",
	})
	go func() { _ = cl.Run() }()
	t.Cleanup(cl.Stop)
	waitForClient(t, s, "client1")

	primary.Inject(input.Event{Kind: input.EventMouseMove, X: 0, Y: 540})
	waitUntil(t, func() bool { return s.ActiveName() == "client1" }, "did not switch to client1")
	waitUntil(t, func() bool { return cb.lastCursor().X == 2559 }, "client cursor did not enter at right edge")

	// 192 primary pixels left == 10% of 1920; on a 2560-wide client that is
	// 256 pixels, reaching x = 2303.
	primary.Inject(input.Event{Kind: input.EventMouseMove, X: -192, Y: 0})
	waitUntil(t, func() bool {
		x := cb.lastCursor().X
		return x >= 2300 && x <= 2306
	}, "client cursor was not scaled to the client screen size")
}

type captureBackend struct {
	*input.Noop
	mu       sync.Mutex
	captures []bool
	suppress []bool
}

func (c *captureBackend) SuppressLocal(v bool) {
	c.mu.Lock()
	c.suppress = append(c.suppress, v)
	c.mu.Unlock()
}

func (c *captureBackend) CaptureCursor(v bool) {
	c.mu.Lock()
	c.captures = append(c.captures, v)
	c.mu.Unlock()
}

// The server must capture the cursor (swallow + emit relative motion), not
// merely suppress input: suppress-only swallows mouse events forever with no
// way to return from a secondary screen.
func TestServerUsesCursorCapture(t *testing.T) {
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "host")
	cb := &captureBackend{Noop: input.NewNoop()}
	s := New(Options{
		Config: serverconfig.New(), Settings: settings, Input: cb,
		Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0",
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	s.setLocalSuppressed(true)
	s.setLocalSuppressed(false)
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if len(cb.captures) != 2 || cb.captures[0] != true || cb.captures[1] != false {
		t.Fatalf("CaptureCursor calls = %v, want [true false]", cb.captures)
	}
	if len(cb.suppress) != 0 {
		t.Fatalf("SuppressLocal should not be used by the server, got %v", cb.suppress)
	}
}

// Leaving a secondary across an edge that has no linked neighbor must keep the
// cursor pinned on that edge instead of wrapping around to the far side of the
// primary screen.
func TestSecondaryExitWithoutNeighborDoesNotWrapToPrimary(t *testing.T) {
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	_ = cfg.AddComputer("client1")
	if err := cfg.AddLink(serverconfig.Link{
		Computer: "host", Side: serverconfig.Left,
		Src: serverconfig.Interval{Start: 0, End: 1},
		Target: "client1", Dst: serverconfig.Interval{Start: 0, End: 1},
	}); err != nil {
		t.Fatal(err)
	}
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "host")
	primary := newRecordingBackend()
	s := New(Options{
		Config: cfg, Settings: settings, Input: primary,
		Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0",
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })

	clientSettings := config.New()
	clientSettings.Set(config.KeyCoreComputerName, "client1")
	cb := newRecordingBackend()
	cl := client.New(client.Options{
		Settings: clientSettings, Input: cb, Log: logging.New("error", ""),
		ServerHosts: []string{"127.0.0.1"},
		Port:        s.Addr().(*net.TCPAddr).Port,
		Name:        "client1",
	})
	go func() { _ = cl.Run() }()
	t.Cleanup(cl.Stop)
	waitForClient(t, s, "client1")

	// Enter client1 from the primary's left edge.
	primary.Inject(input.Event{Kind: input.EventMouseMove, X: 0, Y: 540})
	waitUntil(t, func() bool { return s.ActiveName() == "client1" }, "did not switch to client1")
	waitUntil(t, func() bool { return cb.lastCursor().X == 1919 }, "client cursor did not enter at right edge")

	// Keep pushing left past the client's left edge; nothing is linked there.
	primary.Inject(input.Event{Kind: input.EventMouseMove, X: -2500, Y: 0})
	time.Sleep(100 * time.Millisecond)

	if got := s.ActiveName(); got != "client1" {
		t.Fatalf("active = %q, want client1 (cursor wrapped across unlinked edge)", got)
	}
	if got := primary.lastCursor(); got != (image.Point{}) {
		t.Fatalf("primary cursor moved to %v; want no reposition on unlinked exit", got)
	}
	waitUntil(t, func() bool { return cb.lastCursor().X == 0 }, "client cursor was not pinned at its left edge")
}
