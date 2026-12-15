package client

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/protocol"
)

type clipMock struct {
	*input.Noop
	mu      sync.Mutex
	text    string
	changed chan uint32
}

func newClipMock() *clipMock { return &clipMock{Noop: input.NewNoop(), changed: make(chan uint32, 16)} }

func (b *clipMock) Clipboard(format uint32) ([]byte, error) {
	if format != input.FormatText {
		return nil, input.ErrUnsupported
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return []byte(b.text), nil
}

func (b *clipMock) SetClipboard(format uint32, data []byte) error {
	if format != input.FormatText {
		return input.ErrUnsupported
	}
	b.mu.Lock()
	b.text = string(data)
	b.mu.Unlock()
	select {
	case b.changed <- 0:
	default:
	}
	return nil
}

func (b *clipMock) ClipboardChanged() <-chan uint32 { return b.changed }

func (b *clipMock) localCopy(text string) {
	b.mu.Lock()
	b.text = text
	b.mu.Unlock()
	b.changed <- 0
}

func (b *clipMock) get() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text
}

func expectPacket(t *testing.T, conn net.Conn, timeout time.Duration) ([]byte, error) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	return protocol.ReadPacket(conn)
}

// readClipboardTransfer consumes one CCLP followed by a complete DCLP transfer.
func readClipboardTransfer(t *testing.T, conn net.Conn) (*protocol.Clipboard, uint8) {
	t.Helper()
	var assembler protocol.ClipboardAssembler
	for {
		p, err := expectPacket(t, conn, 2*time.Second)
		if err != nil {
			t.Fatalf("read clipboard packet: %v", err)
		}
		if len(p) < 4 {
			t.Fatalf("short packet")
		}
		if string(p[:4]) != "DCLP" {
			continue
		}
		complete, err := assembler.Add(p)
		if err != nil {
			t.Fatalf("assembler: %v", err)
		}
		if complete {
			clip, err := protocol.UnmarshalClipboard(assembler.Data.Bytes(), 0)
			if err != nil {
				t.Fatalf("unmarshal clipboard: %v", err)
			}
			return clip, assembler.ID
		}
	}
}

func TestClipboardLeaveDoesNotResendStaleData(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	mock := newClipMock()
	c := New(Options{
		Settings: config.New(),
		Input:    mock,
		Log:      logging.New("error", ""),
		Name:     "cli",
	})
	go func() { _ = c.serve(clientConn) }()
	defer c.Stop()

	// Server handshake.
	if err := protocol.WritePacket(serverConn, protocol.Hello("Barrier", 1, 8)); err != nil {
		t.Fatal(err)
	}
	if _, err := expectPacket(t, serverConn, 2*time.Second); err != nil {
		t.Fatalf("hello back: %v", err)
	}
	_ = protocol.WritePacket(serverConn, protocol.Simple(protocol.MsgCResetOptions))
	_ = protocol.WritePacket(serverConn, protocol.SetOptions([]uint32{
		protocol.OptionClipboardSharing, 1,
		protocol.OptionClipboardSharingSize, 3072,
	}))

	// Server pushes clipboard data A.
	clip := &protocol.Clipboard{}
	clip.Set(protocol.ClipboardText, []byte("server-A"))
	data := clip.Marshal()
	_ = protocol.WritePacket(serverConn, protocol.ClipboardGrab(0, 1))
	if err := protocol.SendChunkedClipboard(func(p []byte) error { return protocol.WritePacket(serverConn, p) }, 0, 1, data); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && mock.get() != "server-A" {
		time.Sleep(10 * time.Millisecond)
	}
	if mock.get() != "server-A" {
		t.Fatalf("client did not install server clipboard, has %q", mock.get())
	}

	// Client copies B; it must be pushed once to the server.
	mock.localCopy("client-B")
	got, id := readClipboardTransfer(t, serverConn)
	if id != 0 || string(got.Get(protocol.ClipboardText)) != "client-B" {
		t.Fatalf("pushed clipboard id=%d data=%q", id, got.Get(protocol.ClipboardText))
	}

	// Server leaves the client screen. The client must not re-send stale
	// cached clipboard A, which would overwrite client-B on the server.
	_ = protocol.WritePacket(serverConn, protocol.Simple(protocol.MsgCLeave))
	_ = serverConn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if p, err := protocol.ReadPacket(serverConn); err == nil {
		if len(p) >= 4 && (string(p[:4]) == "DCLP" || string(p[:4]) == "CCLP") {
			t.Fatalf("client re-sent clipboard data after COUT: %q", p)
		}
	}
}

func TestOversizeClipboardDoesNotDisconnect(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	mock := newClipMock()
	c := New(Options{Settings: config.New(), Input: mock, Log: logging.New("error", "")})
	go func() { _ = c.serve(clientConn) }()
	defer c.Stop()
	if err := protocol.WritePacket(serverConn, protocol.Hello("Barrier", 1, 8)); err != nil {
		t.Fatal(err)
	}
	if _, err := expectPacket(t, serverConn, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = protocol.WritePacket(serverConn, protocol.Simple(protocol.MsgCResetOptions))
	_ = protocol.WritePacket(serverConn, protocol.SetOptions([]uint32{
		protocol.OptionClipboardSharing, 1,
		protocol.OptionClipboardSharingSize, 1, // 1 KiB limit
	}))
	// Declare a payload above the negotiated limit.
	_ = protocol.WritePacket(serverConn, protocol.ClipboardChunkMessage(0, 1, protocol.ChunkDataStart, []byte("2048")))
	_ = protocol.WritePacket(serverConn, protocol.ClipboardChunkMessage(0, 1, protocol.ChunkData, []byte("ignored")))
	_ = protocol.WritePacket(serverConn, protocol.ClipboardChunkMessage(0, 1, protocol.ChunkDataEnd, nil))
	// Connection must remain usable: CALV is echoed back.
	_ = protocol.WritePacket(serverConn, protocol.Simple(protocol.MsgCKeepAlive))
	p, err := expectPacket(t, serverConn, 2*time.Second)
	if err != nil || protocol.Code(p) != protocol.MsgCKeepAlive {
		t.Fatalf("keepalive echo after oversize clipboard: %q err=%v", protocol.Code(p), err)
	}
	if mock.get() != "" {
		t.Fatalf("oversize clipboard was applied: %q", mock.get())
	}
}
