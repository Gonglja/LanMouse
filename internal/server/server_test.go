package server

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/protocol"
	"github.com/lan-mouse/lan-mouse/internal/secure"
	"github.com/lan-mouse/lan-mouse/internal/transport"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	_ = cfg.AddComputer("client1")
	_ = cfg.AddComputer("dup")
	s := New(Options{Config: cfg, Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0", ClipboardEnabled: true, MaxClipboardKB: 3072})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	return s
}

func TestHelloAndInfoHandshake(t *testing.T) {
	s := testServer(t)
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	name, major, minor, err := protocol.ParseHello(p)
	if err != nil || name != "Barrier" || major != 1 || minor != 8 {
		t.Fatalf("hello: %q %d %d %v", name, major, minor, err)
	}
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "client1")); err != nil {
		t.Fatal(err)
	}
	if err := protocol.WritePacket(conn, protocol.Info(0, 0, 1920, 1080, 0, 960, 540)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	_ = conn.SetReadDeadline(deadline)
	var ack bool
	for !ack {
		p, err = protocol.ReadPacket(conn)
		if err != nil {
			t.Fatal(err)
		}
		if protocol.Code(p) == protocol.MsgCInfoAck {
			ack = true
		}
	}
	time.Sleep(50 * time.Millisecond)
	if got := s.Clients(); len(got) != 1 || got[0] != "client1" {
		t.Fatalf("clients = %v", got)
	}
}

func TestUnknownValidClientAccepted(t *testing.T) {
	s := testServer(t)
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := protocol.ReadPacket(conn)
	name, _, _, _ := protocol.ParseHello(p)
	_ = protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "stranger"))
	p, err = protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if protocol.Code(p) != protocol.MsgQInfo {
		t.Fatalf("expected QINF for unknown valid client, got %q", protocol.Code(p))
	}
}

func TestInvalidClientNameRejected(t *testing.T) {
	s := testServer(t)
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := protocol.ReadPacket(conn)
	name, _, _, _ := protocol.ParseHello(p)
	_ = protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "bad name!"))
	p, err = protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if protocol.Code(p) != protocol.MsgEUnknown {
		t.Fatalf("expected EUNK for invalid name, got %q", protocol.Code(p))
	}
}

func TestDuplicateClientRejected(t *testing.T) {
	s := testServer(t)
	c1, _ := net.Dial("tcp", s.Addr().String())
	defer c1.Close()
	p, _ := protocol.ReadPacket(c1)
	name, _, _, _ := protocol.ParseHello(p)
	_ = protocol.WritePacket(c1, protocol.HelloBack(name, 1, 8, "dup"))
	_ = protocol.WritePacket(c1, protocol.Info(0, 0, 100, 100, 0, 50, 50))
	time.Sleep(50 * time.Millisecond)
	c2, _ := net.Dial("tcp", s.Addr().String())
	defer c2.Close()
	p, _ = protocol.ReadPacket(c2)
	_ = protocol.WritePacket(c2, protocol.HelloBack(name, 1, 8, "dup"))
	p, err := protocol.ReadPacket(c2)
	if err != nil {
		t.Fatal(err)
	}
	if protocol.Code(p) != protocol.MsgEBusy {
		t.Fatalf("expected EBUSY, got %q", protocol.Code(p))
	}
}

func TestHandshakeSequence(t *testing.T) {
	s := testServer(t)
	s.opts.Settings.Set(config.KeyServerHeartbeat, "1000")
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	p, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	name, _, _, err := protocol.ParseHello(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "client1")); err != nil {
		t.Fatal(err)
	}
	p, err = protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if protocol.Code(p) != protocol.MsgQInfo {
		t.Fatalf("after hello-back expected QINF, got %q", protocol.Code(p))
	}
	if err := protocol.WritePacket(conn, protocol.Info(0, 0, 1920, 1080, 0, 960, 540)); err != nil {
		t.Fatal(err)
	}
	var got []string
	for len(got) < 3 {
		p, err = protocol.ReadPacket(conn)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, protocol.Code(p))
	}
	if got[0] != protocol.MsgCInfoAck || got[1] != protocol.MsgCResetOptions || got[2] != protocol.MsgDSetOptions {
		t.Fatalf("handshake after DINF = %v", got)
	}
	// A protocol-1.8 client receives periodic CALV keep-alives.
	p, err = protocol.ReadPacket(conn)
	if err != nil {
		t.Fatalf("no keep-alive: %v", err)
	}
	if protocol.Code(p) != protocol.MsgCKeepAlive {
		t.Fatalf("expected CALV, got %q", protocol.Code(p))
	}
}

func TestListenAddrInheritsPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	s := New(Options{Config: cfg, Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), Port: port, ListenAddr: "127.0.0.1"})
	if err := s.Start(); err != nil {
		t.Fatalf("start with bare host: %v", err)
	}
	defer s.Stop()
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
}

func testQUICServer(t *testing.T) *Server {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "server.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	_ = cfg.AddComputer("client1")
	tlsCfg := secure.ApplyServer(secure.ServerConfig(id, false), secure.PeerPolicy{Check: false})
	s := New(Options{
		Config: cfg, Settings: config.New(), Input: input.NewNoop(),
		Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0",
		TLSConfig: tlsCfg, QUIC: true,
		ClipboardEnabled: true, MaxClipboardKB: 3072,
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	return s
}

func TestQUICHandshake(t *testing.T) {
	s := testQUICServer(t)
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	tlsCfg := secure.ApplyClient(secure.ClientConfig(id, false), secure.PeerPolicy{Check: false})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := transport.DialQUIC(ctx, s.Addr().String(), tlsCfg)
	if err != nil {
		t.Fatalf("quic dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	p, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	name, major, minor, err := protocol.ParseHello(p)
	if err != nil || name != "Barrier" || major != 1 || minor != 8 {
		t.Fatalf("hello: %q %d %d %v", name, major, minor, err)
	}
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "client1")); err != nil {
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
		if protocol.Code(p) == protocol.MsgCInfoAck {
			break
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got := s.Clients()
		if len(got) == 1 && got[0] == "client1" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("client not registered, clients = %v", s.Clients())
}

func TestTCPListenerStaysAvailableWithQUIC(t *testing.T) {
	s := testQUICServer(t)
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatalf("tcp dial failed with QUIC enabled: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	// TCP listener requires TLS, so a plain TCP client fails the handshake;
	// what matters is that the listener accepted the connection.
	if _, err := protocol.ReadPacket(conn); err == nil {
		t.Fatal("expected TLS failure on plain TCP connection")
	}
}

func TestOptionsAdvertiseFileClipboard(t *testing.T) {
	s := testServer(t)
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	p, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	name, _, _, _ := protocol.ParseHello(p)
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "client1")); err != nil {
		t.Fatal(err)
	}
	if err := protocol.WritePacket(conn, protocol.Info(0, 0, 1920, 1080, 0, 960, 540)); err != nil {
		t.Fatal(err)
	}
	for {
		p, err = protocol.ReadPacket(conn)
		if err != nil {
			t.Fatal(err)
		}
		if protocol.Code(p) == "DSOP" {
			break
		}
	}
	opts, err := protocol.ParseOptions(p)
	if err != nil {
		t.Fatal(err)
	}
	if opts[protocol.OptionClipboardFileTransfer] != 1 {
		t.Fatalf("FCLP not advertised: %v", opts)
	}
	if opts[protocol.OptionClipboardFileLimit] != 100*1024 {
		t.Fatalf("FLMT = %d, want %d", opts[protocol.OptionClipboardFileLimit], 100*1024)
	}
}

func TestOversizeClipboardDoesNotDisconnectClient(t *testing.T) {
	s := testServer(t) // MaxClipboardKB = 3072 (3 MiB)
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	p, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	name, _, _, _ := protocol.ParseHello(p)
	if err := protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "client1")); err != nil {
		t.Fatal(err)
	}
	if err := protocol.WritePacket(conn, protocol.Info(0, 0, 1920, 1080, 0, 960, 540)); err != nil {
		t.Fatal(err)
	}
	for {
		p, err = protocol.ReadPacket(conn)
		if err != nil {
			t.Fatal(err)
		}
		if protocol.Code(p) == "DSOP" {
			break
		}
	}
	// Declare a clipboard larger than this server's 3 MiB limit.
	_ = protocol.WritePacket(conn, protocol.ClipboardChunkMessage(0, 1, protocol.ChunkDataStart, []byte("4194304")))
	_ = protocol.WritePacket(conn, protocol.ClipboardChunkMessage(0, 1, protocol.ChunkDataEnd, nil))
	// QINF must still be answered with DINF: connection stayed alive.
	_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgQInfo))
	for {
		p, err = protocol.ReadPacket(conn)
		if err != nil {
			t.Fatalf("connection closed after oversize clipboard: %v", err)
		}
		if protocol.Code(p) == protocol.MsgDInfo {
			return
		}
	}
}
