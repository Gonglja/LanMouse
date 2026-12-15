# QUIC Transport Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an optional QUIC transport (same port as TCP, `core/quic` switch, auto QUIC→TCP fallback on clients) to lan-mouse while keeping the existing protocol state machines unchanged.

**Architecture:** New `internal/transport` package wraps QUIC (`github.com/quic-go/quic-go v0.60.0`) and TLS into a `net.Conn`-compatible stream adapter (`StreamConn`) plus `Listener`/`Dial*` helpers. `internal/server` and `internal/client` switch from `net.Listen`/`net.Dialer`/`tls.*` to `transport`, preserving all protocol logic. Config gets `core/quic` (default `true`); app wiring disables QUIC when TLS is off; GUI exposes the switch.

**Tech Stack:** Go 1.27, `github.com/quic-go/quic-go v0.60.0`, `crypto/tls`, existing `internal/secure`, `internal/config`, MyGO GUI.

**Note:** The working tree has unrelated modifications in `internal/gui/i18n.go`, `internal/gui/layout.go`, `internal/gui/view.go`. Only stage/commit the files listed in each task; never `git add -A`.

---

### Task 1: Dependency and `core/quic` config key

**Files:**
- Modify: `go.mod`, `go.sum`
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing test**

Append to `internal/config/config_test.go`:

```go
func TestQUICConfigDefault(t *testing.T) {
	v := New()
	if !v.BoolDefaulted(KeyCoreQuic) {
		t.Fatal("core/quic must default to true")
	}
	v.Set(KeyCoreQuic, "false")
	if v.BoolDefaulted(KeyCoreQuic) {
		t.Fatal("core/quic=false must disable QUIC")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/config/ -run TestQUICConfigDefault -v`
Expected: FAIL — `undefined: KeyCoreQuic`

- [ ] **Step 3: Add the config key and dependency**

In `internal/config/config.go`, add the constant after `KeyCorePort`:

```go
	KeyCoreQuic = "core/quic"
```

In `Default(key string)`, add to the switch:

```go
	case KeyCoreQuic: return "true"
```

Fetch the dependency:

```bash
go get github.com/quic-go/quic-go@v0.60.0
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/config/ -run TestQUICConfigDefault -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum internal/config/config.go internal/config/config_test.go
git commit -m "feat: add core/quic setting and quic-go dependency"
```

---

### Task 2: `internal/transport` package

**Files:**
- Create: `internal/transport/transport.go`
- Create: `internal/transport/transport_test.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/transport/transport_test.go`:

```go
package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/secure"
)

func testServerTLS(t *testing.T) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "server.pem"), 2048)
	if err != nil { t.Fatal(err) }
	cfg := secure.ServerConfig(id, false)
	cfg.ClientAuth = tls.NoClientCert
	return cfg
}

func testClientTLS(t *testing.T) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil { t.Fatal(err) }
	cfg := secure.ClientConfig(id, false)
	cfg.InsecureSkipVerify = true
	return cfg
}

func echoServer(t *testing.T, ln Listener) {
	t.Helper()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil { return }
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
}

func TestStreamConnEcho(t *testing.T) {
	ln, err := ListenQUIC("127.0.0.1:0", testServerTLS(t))
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	echoServer(t, ln)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := DialQUIC(ctx, ln.Addr().String(), testClientTLS(t))
	if err != nil { t.Fatal(err) }
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil { t.Fatal(err) }
	if _, err := conn.Write([]byte("ping")); err != nil { t.Fatal(err) }
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil { t.Fatal(err) }
	if string(buf) != "ping" { t.Fatalf("echo = %q", buf) }

	// An expired read deadline must surface as an error instead of hanging.
	_ = conn.SetReadDeadline(time.Now().Add(-time.Second))
	if _, err := conn.Read(buf); err == nil { t.Fatal("expected deadline error") }
}

func TestTCPListenerWithTLS(t *testing.T) {
	ln, err := ListenTCP("127.0.0.1:0", testServerTLS(t))
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	echoServer(t, ln)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := DialTCP(ctx, ln.Addr().String(), testClientTLS(t))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	if _, err := conn.Write([]byte("pong")); err != nil { t.Fatal(err) }
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil { t.Fatal(err) }
	if string(buf) != "pong" { t.Fatalf("echo = %q", buf) }
}

func TestQUICRejectsPeerAndMarksError(t *testing.T) {
	ln, err := ListenQUIC("127.0.0.1:0", testServerTLS(t))
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	go func() { _, _ = ln.Accept() }()

	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil { t.Fatal(err) }
	cfg := secure.ClientConfig(id, false)
	cfg.InsecureSkipVerify = true
	cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		return errors.New("rejected by test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err = DialQUIC(ctx, ln.Addr().String(), cfg)
	if !errors.Is(err, ErrPeerRejected) {
		t.Fatalf("expected ErrPeerRejected, got %v", err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/transport/ -v`
Expected: FAIL — package has no non-test files / undefined symbols.

- [ ] **Step 3: Implement the transport package**

Create `internal/transport/transport.go`:

```go
// Package transport provides TCP and QUIC listeners/dialers that expose
// connections as net.Conn streams carrying the protocol framing.
package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
)

// ALPN is the QUIC application protocol identifier used by Lan Mouse peers.
const ALPN = "lan-mouse/1"

// ErrPeerRejected marks a TLS peer verification failure. Callers must not
// silently fall back to another transport when this error occurs.
var ErrPeerRejected = errors.New("peer TLS certificate rejected")

// Listener accepts connections as net.Conn values.
type Listener interface {
	Accept() (net.Conn, error)
	Addr() net.Addr
	Close() error
}

// StreamConn adapts a QUIC connection and its first bidirectional stream to
// the net.Conn interface expected by the protocol state machines.
type StreamConn struct {
	Conn   *quic.Conn
	Stream *quic.Stream
	once   sync.Once
}

func (c *StreamConn) Read(p []byte) (int, error)  { return c.Stream.Read(p) }
func (c *StreamConn) Write(p []byte) (int, error) { return c.Stream.Write(p) }

func (c *StreamConn) Close() error {
	var err error
	c.once.Do(func() {
		err = c.Stream.Close()
		_ = c.Conn.CloseWithError(0, "")
	})
	return err
}

func (c *StreamConn) LocalAddr() net.Addr  { return c.Conn.LocalAddr() }
func (c *StreamConn) RemoteAddr() net.Addr { return c.Conn.RemoteAddr() }

func (c *StreamConn) SetDeadline(t time.Time) error      { return c.Stream.SetDeadline(t) }
func (c *StreamConn) SetReadDeadline(t time.Time) error  { return c.Stream.SetReadDeadline(t) }
func (c *StreamConn) SetWriteDeadline(t time.Time) error { return c.Stream.SetWriteDeadline(t) }

func quicTLSConfig(base *tls.Config) *tls.Config {
	cfg := base.Clone()
	cfg.MinVersion = tls.VersionTLS13
	cfg.NextProtos = []string{ALPN}
	return cfg
}

// markPeerRejected clones cfg and records whether peer verification failed so
// dial callers can distinguish certificate rejection from an unreachable peer.
func markPeerRejected(cfg *tls.Config, rejected *atomic.Bool) *tls.Config {
	cfg = cfg.Clone()
	orig := cfg.VerifyPeerCertificate
	cfg.VerifyPeerCertificate = func(rawCerts [][]byte, chains [][]*x509.Certificate) error {
		var err error
		if orig != nil {
			err = orig(rawCerts, chains)
		}
		if err != nil {
			rejected.Store(true)
		}
		return err
	}
	return cfg
}

func wrapRejected(err error, rejected *atomic.Bool) error {
	if rejected.Load() {
		return fmt.Errorf("%w: %v", ErrPeerRejected, err)
	}
	return err
}

// ListenTCP starts a TCP listener. When tlsCfg is non-nil each accepted
// connection is wrapped with TLS.
func ListenTCP(addr string, tlsCfg *tls.Config) (Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &tcpListener{ln: ln, tlsCfg: tlsCfg}, nil
}

type tcpListener struct {
	ln     net.Listener
	tlsCfg *tls.Config
}

func (l *tcpListener) Accept() (net.Conn, error) {
	raw, err := l.ln.Accept()
	if err != nil {
		return nil, err
	}
	if l.tlsCfg == nil {
		return raw, nil
	}
	var rejected atomic.Bool
	tc := tls.Server(raw, markPeerRejected(l.tlsCfg, &rejected))
	_ = raw.SetDeadline(time.Now().Add(10 * time.Second))
	if err := tc.Handshake(); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("tls handshake failed: %w", wrapRejected(err, &rejected))
	}
	_ = raw.SetDeadline(time.Time{})
	return tc, nil
}

func (l *tcpListener) Addr() net.Addr { return l.ln.Addr() }
func (l *tcpListener) Close() error   { return l.ln.Close() }

// DialTCP connects to addr over TCP, performing the TLS handshake when tlsCfg
// is non-nil.
func DialTCP(ctx context.Context, addr string, tlsCfg *tls.Config) (net.Conn, error) {
	var d net.Dialer
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if tlsCfg == nil {
		return raw, nil
	}
	var rejected atomic.Bool
	tc := tls.Client(raw, markPeerRejected(tlsCfg, &rejected))
	if err := tc.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("tls handshake failed: %w", wrapRejected(err, &rejected))
	}
	return tc, nil
}

func quicConfig() *quic.Config {
	return &quic.Config{
		HandshakeIdleTimeout: 2 * time.Second,
		MaxIdleTimeout:       30 * time.Second,
		KeepAlivePeriod:      10 * time.Second,
		EnableDatagrams:      false,
	}
}

// ListenQUIC starts a QUIC listener on a UDP address. TLS 1.3 and the
// lan-mouse ALPN are enforced on a clone of tlsCfg.
func ListenQUIC(addr string, tlsCfg *tls.Config) (Listener, error) {
	if tlsCfg == nil {
		return nil, errors.New("quic requires a TLS config")
	}
	ln, err := quic.ListenAddr(addr, quicTLSConfig(tlsCfg), quicConfig())
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &quicListener{ln: ln, ctx: ctx, cancel: cancel}, nil
}

type quicListener struct {
	ln     *quic.Listener
	ctx    context.Context
	cancel context.CancelFunc
}

func (l *quicListener) Accept() (net.Conn, error) {
	qc, err := l.ln.Accept(l.ctx)
	if err != nil {
		return nil, err
	}
	stream, err := qc.AcceptStream(l.ctx)
	if err != nil {
		_ = qc.CloseWithError(0, "stream accept failed")
		return nil, err
	}
	return &StreamConn{Conn: qc, Stream: stream}, nil
}

func (l *quicListener) Addr() net.Addr { return l.ln.Addr() }

func (l *quicListener) Close() error {
	l.cancel()
	return l.ln.Close()
}

// DialQUIC connects to addr over QUIC and opens the first bidirectional stream.
func DialQUIC(ctx context.Context, addr string, tlsCfg *tls.Config) (net.Conn, error) {
	if tlsCfg == nil {
		return nil, errors.New("quic requires a TLS config")
	}
	var rejected atomic.Bool
	qc, err := quic.DialAddr(ctx, addr, markPeerRejected(quicTLSConfig(tlsCfg), &rejected), quicConfig())
	if err != nil {
		return nil, wrapRejected(err, &rejected)
	}
	stream, err := qc.OpenStreamSync(ctx)
	if err != nil {
		_ = qc.CloseWithError(0, "open stream failed")
		return nil, err
	}
	return &StreamConn{Conn: qc, Stream: stream}, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/transport/ -v`
Expected: PASS for all three tests.

- [ ] **Step 5: Commit**

```bash
git add internal/transport/transport.go internal/transport/transport_test.go
git commit -m "feat: add TCP/QUIC transport abstraction with StreamConn adapter"
```

---

### Task 3: Server QUIC listener on the TCP port

**Files:**
- Modify: `internal/server/server.go`
- Test: `internal/server/server_test.go`

- [ ] **Step 1: Write the failing tests**

Add to `internal/server/server_test.go` (add imports `context`, `path/filepath`, `github.com/lan-mouse/lan-mouse/internal/secure`, `github.com/lan-mouse/lan-mouse/internal/transport`):

```go
func testQUICServer(t *testing.T) *Server {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "server.pem"), 2048)
	if err != nil { t.Fatal(err) }
	cfg := serverconfig.New(); _ = cfg.AddComputer("host"); _ = cfg.AddComputer("client1")
	tlsCfg := secure.ApplyServer(secure.ServerConfig(id, false), secure.PeerPolicy{Check: false})
	s := New(Options{
		Config: cfg, Settings: config.New(), Input: input.NewNoop(),
		Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0",
		TLSConfig: tlsCfg, QUIC: true,
		ClipboardEnabled: true, MaxClipboardKB: 3072,
	})
	if err := s.Start(); err != nil { t.Fatal(err) }
	t.Cleanup(func(){ _ = s.Stop() })
	return s
}

func TestQUICHandshake(t *testing.T) {
	s := testQUICServer(t)
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil { t.Fatal(err) }
	tlsCfg := secure.ApplyClient(secure.ClientConfig(id, false), secure.PeerPolicy{Check: false})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := transport.DialQUIC(ctx, s.Addr().String(), tlsCfg)
	if err != nil { t.Fatalf("quic dial: %v", err) }
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	p, err := protocol.ReadPacket(conn); if err != nil { t.Fatal(err) }
	name, major, minor, err := protocol.ParseHello(p)
	if err != nil || name != "Barrier" || major != 1 || minor != 8 { t.Fatalf("hello: %q %d %d %v", name, major, minor, err) }
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "client1")); err != nil { t.Fatal(err) }
	p, err = protocol.ReadPacket(conn); if err != nil { t.Fatal(err) }
	if protocol.Code(p) != protocol.MsgQInfo { t.Fatalf("expected QINF, got %q", protocol.Code(p)) }
	if err := protocol.WritePacket(conn, protocol.Info(0, 0, 1920, 1080, 0, 960, 540)); err != nil { t.Fatal(err) }
	for {
		p, err = protocol.ReadPacket(conn); if err != nil { t.Fatal(err) }
		if protocol.Code(p) == protocol.MsgCInfoAck { break }
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got := s.Clients()
		if len(got) == 1 && got[0] == "client1" { return }
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("client not registered, clients = %v", s.Clients())
}

func TestTCPListenerStaysAvailableWithQUIC(t *testing.T) {
	s := testQUICServer(t)
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil { t.Fatalf("tcp dial failed with QUIC enabled: %v", err) }
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	// TCP listener requires TLS, so a plain TCP client fails the handshake;
	// what matters is that the listener accepted the connection.
	if _, err := protocol.ReadPacket(conn); err == nil {
		t.Fatal("expected TLS failure on plain TCP connection")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/server/ -run 'TestQUICHandshake|TestTCPListenerStaysAvailableWithQUIC' -v`
Expected: FAIL — `unknown field QUIC in struct literal of type Options`

- [ ] **Step 3: Implement server integration**

In `internal/server/server.go`:

1. Add import `"github.com/lan-mouse/lan-mouse/internal/transport"`.
2. In `Options`, add after `TLSConfig *tls.Config`:

```go
	QUIC bool
```

3. In `Server` struct, replace `listener net.Listener` with:

```go
	listener     transport.Listener
	quicListener transport.Listener
```

4. Replace the beginning of `Start` through the accept goroutine with:

```go
func (s *Server) Start() error {
	addr := strings.TrimSpace(s.opts.ListenAddr)
	if addr == "" {
		addr = fmt.Sprintf(":%d", s.opts.Port)
	} else if _, _, err := net.SplitHostPort(addr); err != nil {
		// A bare interface/host (e.g. "0.0.0.0" or "192.168.1.5") inherits the configured port.
		addr = net.JoinHostPort(addr, fmt.Sprint(s.opts.Port))
	}
	ln, err := transport.ListenTCP(addr, s.opts.TLSConfig)
	if err != nil { return err }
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
	s.primary = &Client{Name: s.computerName(), Shape: s.opts.Input.Shape(), Cursor: center(s.opts.Input.Shape()), primary: true}
	s.active = s.primary
	go s.acceptLoop(ln)
	if ch := s.opts.Input.InputEvents(); ch != nil { go s.inputLoop(ch) }
	if ch := s.opts.Input.ClipboardChanged(); ch != nil { go s.clipboardLoop(ch) }
	s.position = center(s.opts.Input.Shape())
	s.lastPrimary = s.position
	_ = s.opts.Input.Enter(0)
	s.log.Info("listening for clients", "address", ln.Addr().String(), "protocol", s.opts.ProtocolName)
	return nil
}
```

5. Update `Stop` to close both listeners:

```go
		if s.listener != nil { err = s.listener.Close() }
		if s.quicListener != nil { _ = s.quicListener.Close() }
```

6. Replace `acceptLoop` with a parameterized version:

```go
func (s *Server) acceptLoop(ln transport.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil { select { case <-s.stop: return; default: s.log.Warn("accept failed", "error", err); continue } }
		go s.handleConnection(conn)
	}
}
```

7. Remove the TLS wrapping from `handleConnection` (transport already did it):

```go
func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()
```

(delete the block that created `tls.Server` and called `Handshake`).

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/server/ -v`
Expected: PASS (existing TCP tests using plain `net.Dial` still work because they run without `TLSConfig`).

- [ ] **Step 5: Commit**

```bash
git add internal/server/server.go internal/server/server_test.go
git commit -m "feat: serve QUIC on the server TCP port"
```

---

### Task 4: Client QUIC-first auto fallback

**Files:**
- Modify: `internal/client/client.go`
- Test: `internal/client/client_test.go`

- [ ] **Step 1: Write the failing tests**

Add to `internal/client/client_test.go` (add imports `context`, `crypto/tls`, `errors`, `path/filepath`, `time`, `github.com/lan-mouse/lan-mouse/internal/secure`, `github.com/lan-mouse/lan-mouse/internal/transport`):

```go
func clientTestTLS(t *testing.T, peerCheck bool, prompt func(string) bool) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil { t.Fatal(err) }
	cfg := secure.ClientConfig(id, peerCheck)
	return secure.ApplyClient(cfg, secure.PeerPolicy{Check: peerCheck, TrustPrompt: prompt})
}

func serverTestTLS(t *testing.T) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "server.pem"), 2048)
	if err != nil { t.Fatal(err) }
	cfg := secure.ServerConfig(id, false)
	cfg.ClientAuth = tls.NoClientCert
	return cfg
}

func TestDialHostFallsBackToTCP(t *testing.T) {
	ln, err := transport.ListenTCP("127.0.0.1:0", serverTestTLS(t))
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil { return }
			defer conn.Close()
		}
	}()
	c := New(Options{Name: "client", QUIC: true, TLSConfig: clientTestTLS(t, false, nil)})
	c.quicProbeTimeout = 150 * time.Millisecond
	conn, tr, err := c.dialHost(ln.Addr().String(), "host")
	if err != nil { t.Fatalf("dialHost: %v", err) }
	_ = conn.Close()
	if tr != "tcp" { t.Fatalf("transport = %q, want tcp", tr) }
	if c.quicUsable("host") { t.Fatal("failed QUIC probe should cache host as QUIC-unavailable") }
}

func TestDialHostDoesNotFallBackOnPeerReject(t *testing.T) {
	ln, err := transport.ListenQUIC("127.0.0.1:0", serverTestTLS(t))
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	go func() { _, _ = ln.Accept() }()
	c := New(Options{Name: "client", QUIC: true, TLSConfig: clientTestTLS(t, true, func(string) bool { return false })})
	c.quicProbeTimeout = time.Second
	_, tr, err := c.dialHost(ln.Addr().String(), "host")
	if !errors.Is(err, transport.ErrPeerRejected) {
		t.Fatalf("expected ErrPeerRejected, got %v (transport %q)", err, tr)
	}
	if tr != "quic" { t.Fatalf("transport = %q, want quic", tr) }
	if !c.quicUsable("host") { t.Fatal("peer rejection must not mark QUIC unavailable") }
}

func TestDialHostUsesTCPWhenQUICDisabled(t *testing.T) {
	ln, err := transport.ListenTCP("127.0.0.1:0", nil)
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil { return }
		_ = conn.Close()
	}()
	c := New(Options{Name: "client", QUIC: false})
	conn, tr, err := c.dialHost(ln.Addr().String(), "host")
	if err != nil { t.Fatalf("dialHost: %v", err) }
	_ = conn.Close()
	if tr != "tcp" { t.Fatalf("transport = %q, want tcp", tr) }
}
```

Note: `TestDialHostFallsBackToTCP`'s accept goroutine has `defer conn.Close()` inside a loop (never returns), which is fine for the test lifetime but change it to `go func(){ _ = conn.Close() }()` style if vet complains; the final code:

```go
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil { return }
			_ = conn.Close()
		}
	}()
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/client/ -run 'TestDialHost' -v`
Expected: FAIL — `unknown field QUIC`, `c.quicProbeTimeout undefined`, `c.dialHost undefined`.

- [ ] **Step 3: Implement client transport selection**

In `internal/client/client.go`:

1. Add imports `"context"`, `"github.com/lan-mouse/lan-mouse/internal/transport"`. Remove `"crypto/tls"` only if no longer used — `Options.TLSConfig *tls.Config` still uses it, so keep.
2. In `Options`, add after `TLSConfig *tls.Config`:

```go
	QUIC bool
```

3. In `Client` struct, add:

```go
	quicProbeTimeout time.Duration
	quicUnavailable  map[string]time.Time
```

4. In `New`, replace the existing `return &Client{...}` line with:

```go
	return &Client{
		opts: opts, log: opts.Log, xScale: 1, yScale: 1, stop: make(chan struct{}),
		quicProbeTimeout: 2 * time.Second, quicUnavailable: map[string]time.Time{},
	}
```

5. Replace `connectOnce` with:

```go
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
```

Note: `errors.Is` needs the existing `"errors"` import (already present). Add `"context"` and transport import to the import block.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/client/ -v`
Expected: PASS for the three new tests and all existing client tests.

- [ ] **Step 5: Commit**

```bash
git add internal/client/client.go internal/client/client_test.go
git commit -m "feat: client QUIC-first dialing with TCP fallback and rejection guard"
```

---

### Task 5: Wire QUIC and TLS gating into app startup

**Files:**
- Modify: `app/app.go`
- Test: `app/app_test.go`

- [ ] **Step 1: Write the failing test**

Add to `app/app_test.go` (new imports: `"path/filepath"`, `"github.com/lan-mouse/lan-mouse/internal/config"` already present):

```go
func TestQUICDisabledWhenTLSDisabled(t *testing.T) {
	dir := t.TempDir()
	m, err := config.Open(filepath.Join(dir, "settings.yaml"))
	if err != nil { t.Fatal(err) }
	m.Values.Set(config.KeySecurityTLS, "false")
	m.Values.Set(config.KeyCoreQuic, "true")
	if quicEnabled(m, logging.New("error", "")) {
		t.Fatal("QUIC must be disabled when TLS is disabled")
	}
	m.Values.Set(config.KeySecurityTLS, "true")
	if !quicEnabled(m, logging.New("error", "")) {
		t.Fatal("QUIC should be enabled when TLS is enabled and core/quic is true")
	}
	m.Values.Set(config.KeyCoreQuic, "false")
	if quicEnabled(m, logging.New("error", "")) {
		t.Fatal("QUIC should honor core/quic=false")
	}
}
```

Add import `"github.com/lan-mouse/lan-mouse/internal/logging"` to `app/app_test.go`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./app/ -run TestQUICDisabledWhenTLSDisabled -v`
Expected: FAIL — `undefined: quicEnabled`

- [ ] **Step 3: Implement app wiring**

In `app/app.go`:

1. Add helper near `protocolDisplayName`:

```go
// quicEnabled reports whether the QUIC transport should be used for this
// run. QUIC mandates TLS 1.3, so it is disabled whenever TLS is off.
func quicEnabled(m *config.Manager, log *logging.Logger) bool {
	if !m.Values.BoolDefaulted(config.KeyCoreQuic) { return false }
	if !m.Values.BoolDefaulted(config.KeySecurityTLS) {
		if log != nil { log.Warn("quic transport disabled because TLS is disabled; using TCP only") }
		return false
	}
	return true
}
```

2. In `Start`, after the TLS identity block (`if m.Values.BoolDefaulted(config.KeySecurityTLS) { ... }`), add:

```go
	useQUIC := quicEnabled(m, log)
```

3. In the server `server.Options{...}` literal, add:

```go
			QUIC: useQUIC,
```

4. In the client `client.Options{...}` literal, add:

```go
			QUIC: useQUIC,
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./app/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add app/app.go app/app_test.go
git commit -m "feat: wire QUIC transport setting into app startup"
```

---

### Task 6: GUI toggle and translations

**Files:**
- Modify: `internal/gui/app.go`
- Modify: `internal/gui/view.go`
- Modify: `internal/gui/i18n.go`

- [ ] **Step 1: Add failing test**

Add to `internal/gui/i18n_test.go` (check existing file style first; append):

```go
func TestQUICTranslationExists(t *testing.T) {
	setUILang("zh-Hans")
	if tr("Enable QUIC transport") == "Enable QUIC transport" {
		t.Fatal("missing zh-Hans translation for QUIC toggle")
	}
	setUILang("en")
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/gui/ -run TestQUICTranslationExists -v`
Expected: FAIL — missing translation.

- [ ] **Step 3: Implement GUI wiring**

In `internal/gui/app.go`:

1. Add field after `tlsEnabled *ui.Signal[bool]`:

```go
	quicEnabled     *ui.Signal[bool]
```

2. After `a.tlsEnabled = ui.NewSignal(true)` add:

```go
	a.quicEnabled = ui.NewSignal(true)
```

3. In `loadSignals`, after `a.tlsEnabled.Set(...)` add:

```go
	a.quicEnabled.Set(v.BoolDefaulted(config.KeyCoreQuic))
```

4. In `applySettingsFromSignals`, after `v.Set(config.KeySecurityTLS, ...)` add:

```go
	v.Set(config.KeyCoreQuic, boolString(a.quicEnabled.Peek()))
```

In `internal/gui/view.go`:

5. In the server `Server & network` card, after the `Server keep-alive` toggle row, add:

```go
			a.toggleRow(tr("Enable QUIC transport"), tr("Serve the wire protocol over QUIC (UDP) on the same port as TCP; requires TLS."), a.quicEnabled)
```

6. In the client `Client & network` card, after the `Prevent sleep while sharing` toggle row, add:

```go
			a.toggleRow(tr("Enable QUIC transport"), tr("Try QUIC (UDP) first and fall back to TCP when the server does not support it; requires TLS."), a.quicEnabled)
```

In `internal/gui/i18n.go`, add to `zhHans` before the closing `}`:

```go
	"Enable QUIC transport": "启用 QUIC 传输",
	"Serve the wire protocol over QUIC (UDP) on the same port as TCP; requires TLS.": "在 TCP 同一端口上通过 QUIC (UDP) 提供 通信协议；需要启用 TLS。",
	"Try QUIC (UDP) first and fall back to TCP when the server does not support it; requires TLS.": "优先尝试 QUIC (UDP)，服务器不支持时回退到 TCP；需要启用 TLS。",
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/gui/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/gui/app.go internal/gui/view.go internal/gui/i18n.go internal/gui/i18n_test.go
git commit -m "feat: add QUIC transport toggle to desktop settings"
```

(If `internal/gui/i18n.go`, `layout.go`, `view.go` had pre-existing uncommitted edits, check `git diff` first and stage only the QUIC-related hunks with `git add -p`.)

---

### Task 7: Documentation and full verification

**Files:**
- Modify: `README.md`
- Modify: `docs/ARCHITECTURE.md`
- Test: full suite

- [ ] **Step 1: Update documentation**

In `README.md`, under "What is implemented", add a bullet:

```markdown
- Optional QUIC (UDP) transport on the same port as TCP, controlled by
  `core/quic` (default `true`), with TLS 1.3 peer fingerprint verification and
  automatic QUIC→TCP fallback on clients.
```

In `docs/ARCHITECTURE.md`, add to the package diagram list after `internal/ipc`:

```
        +--> internal/transport TCP/QUIC listeners and dialers (net.Conn streams)
```

- [ ] **Step 2: Run full verification**

Run:

```bash
go vet ./...
go test ./...
```

Expected: `go vet` reports no issues; `go test ./...` passes every package.

- [ ] **Step 3: Commit**

```bash
git add README.md docs/ARCHITECTURE.md
git commit -m "docs: document optional QUIC transport"
```

---

## Self-review notes

- Spec coverage: config switch (Task 1/5/6), transport abstraction + StreamConn (Task 2), server same-port QUIC with TCP fallback on UDP bind failure (Task 3), client auto fallback + 10-minute cache + rejection no-fallback + transport logs (Task 4), TLS 1.3/ALPN + fingerprint reuse (Task 2 with secure configs), keep-alive/idle/user timeouts (Task 2 `quicConfig`), GUI toggle + i18n (Task 6), docs + full verification (Task 7).
- No TBD/TODO placeholders; all code blocks complete.
- Type consistency: `transport.Listener`, `ListenTCP/ListenQUIC/DialTCP/DialQUIC`, `StreamConn`, `ErrPeerRejected`, `Options.QUIC`, `dialHost`, `quicUsable`, `quicProbeTimeout` are used consistently across tasks.
