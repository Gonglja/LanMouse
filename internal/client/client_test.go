package client

import (
	"crypto/tls"
	"errors"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/protocol"
	"github.com/lan-mouse/lan-mouse/internal/secure"
	"github.com/lan-mouse/lan-mouse/internal/transport"
)

func TestApplyOptions(t *testing.T) {
	c := New(Options{Name: "client"})
	opts := map[uint32]int32{protocol.OptionClipboardSharing: 1, protocol.OptionClipboardSharingSize: 1024}
	c.applyOptions(opts)
	if !c.clipboardEnabled {
		t.Fatal("clipboard should be enabled")
	}
	c.applyOptions(map[uint32]int32{protocol.OptionClipboardSharingSize: 0})
	if c.clipboardEnabled {
		t.Fatal("zero size must disable clipboard")
	}
}

func TestScrollTransforms(t *testing.T) {
	c := New(Options{Name: "client"})
	c.xScale, c.yScale = 1.5, 1.5
	c.invertY = true
	if got := c.scaled(120, true); got != -180 {
		t.Fatalf("scaled = %d", got)
	}
	if got := c.scaled(120, false); got != 180 {
		t.Fatalf("scaled = %d", got)
	}
}

type suppressRecorder struct {
	*input.Noop
	mu       sync.Mutex
	suppress []bool
}

func (r *suppressRecorder) SuppressLocal(v bool) {
	r.mu.Lock()
	r.suppress = append(r.suppress, v)
	r.mu.Unlock()
}

// When the server moves the cursor onto this client, the client's own physical
// keyboard must keep reaching local applications. Suppressing local input
// swallows physical keyboard events on Windows, so only remote (injected)
// input would work while the cursor is on the client.
func TestClientDoesNotSuppressLocalInputWhenActive(t *testing.T) {
	b := &suppressRecorder{Noop: input.NewNoop()}
	c := New(Options{Name: "client", Input: b})
	if err := c.handle(nil, protocol.Enter(100, 100, 1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := c.handle(nil, protocol.Simple(protocol.MsgCLeave)); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.suppress) != 0 {
		t.Fatalf("client called SuppressLocal(%v); local keyboard must keep working", b.suppress)
	}
}

func clientTestTLS(t *testing.T, peerCheck bool, prompt func(string) bool) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := secure.ClientConfig(id, peerCheck)
	return secure.ApplyClient(cfg, secure.PeerPolicy{Check: peerCheck, TrustPrompt: prompt})
}

func serverTestTLS(t *testing.T) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "server.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := secure.ServerConfig(id, false)
	cfg.ClientAuth = tls.NoClientCert
	return cfg
}

func TestDialHostFallsBackToTCP(t *testing.T) {
	ln, err := transport.ListenTCP("127.0.0.1:0", serverTestTLS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 1)
				_, _ = c.Read(buf)
			}(conn)
		}
	}()
	c := New(Options{Name: "client", QUIC: true, TLSConfig: clientTestTLS(t, false, nil)})
	c.quicProbeTimeout = 150 * time.Millisecond
	conn, tr, err := c.dialHost(ln.Addr().String(), "host")
	if err != nil {
		t.Fatalf("dialHost: %v", err)
	}
	_ = conn.Close()
	if tr != "tcp" {
		t.Fatalf("transport = %q, want tcp", tr)
	}
	if c.quicUsable("host") {
		t.Fatal("failed QUIC probe should cache host as QUIC-unavailable")
	}
}

func TestDialHostDoesNotFallBackOnPeerReject(t *testing.T) {
	ln, err := transport.ListenQUIC("127.0.0.1:0", serverTestTLS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() { _, _ = ln.Accept() }()
	c := New(Options{Name: "client", QUIC: true, TLSConfig: clientTestTLS(t, true, func(string) bool { return false })})
	c.quicProbeTimeout = time.Second
	_, tr, err := c.dialHost(ln.Addr().String(), "host")
	if !errors.Is(err, transport.ErrPeerRejected) {
		t.Fatalf("expected ErrPeerRejected, got %v (transport %q)", err, tr)
	}
	if tr != "quic" {
		t.Fatalf("transport = %q, want quic", tr)
	}
	if !c.quicUsable("host") {
		t.Fatal("peer rejection must not mark QUIC unavailable")
	}
}

func TestDialHostUsesTCPWhenQUICDisabled(t *testing.T) {
	ln, err := transport.ListenTCP("127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = conn.Close()
	}()
	c := New(Options{Name: "client", QUIC: false})
	conn, tr, err := c.dialHost(ln.Addr().String(), "host")
	if err != nil {
		t.Fatalf("dialHost: %v", err)
	}
	_ = conn.Close()
	if tr != "tcp" {
		t.Fatalf("transport = %q, want tcp", tr)
	}
}

func TestApplyOptionsFileClipboard(t *testing.T) {
	c := New(Options{Name: "client"})
	c.applyOptions(map[uint32]int32{
		protocol.OptionClipboardSharing:      1,
		protocol.OptionClipboardSharingSize:  100 * 1024,
		protocol.OptionClipboardFileTransfer: 1,
		protocol.OptionClipboardFileLimit:    100 * 1024,
	})
	if !c.fileTransferEnabled {
		t.Fatal("file transfer should be enabled by FCLP")
	}
	if c.serverFileLimit != uint64(100*1024)*1024 {
		t.Fatalf("server file limit = %d", c.serverFileLimit)
	}
	if c.clipboardLimit != protocol.MaxClipboardSize {
		t.Fatalf("clipboard limit = %d", c.clipboardLimit)
	}
	c.applyOptions(map[uint32]int32{protocol.OptionClipboardSharingSize: 0})
	if c.fileTransferEnabled {
		t.Fatal("file transfer must be disabled when FCLP is absent")
	}
	if c.serverFileLimit != 0 {
		t.Fatalf("server file limit should reset, got %d", c.serverFileLimit)
	}
}

func TestOnErrorCalledOnConnectFailure(t *testing.T) {
	errCh := make(chan error, 1)
	c := New(Options{
		Name: "client", ServerHosts: []string{"127.0.0.1"}, Port: 1,
		ReconnectMin: time.Hour, ReconnectMax: time.Hour,
		OnError: func(err error) {
			select {
			case errCh <- err:
			default:
			}
		},
	})
	go c.Run()
	defer c.Stop()
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected non-nil error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OnError was not called")
	}
}
