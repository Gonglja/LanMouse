package server

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/input"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/protocol"
	"github.com/Gonglja/LanMouse/internal/secure"
	"github.com/Gonglja/LanMouse/internal/transport"
	"github.com/Gonglja/LanMouse/serverconfig"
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

func TestOptionsAdvertiseFileTransfer(t *testing.T) {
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
	if opts[protocol.OptionFileTransfer] != 1 {
		t.Fatalf("FCLP not advertised: %v", opts)
	}
	if opts[protocol.OptionFileTransferLimit] != 16384*1024 {
		t.Fatalf("FLMT = %d, want %d", opts[protocol.OptionFileTransferLimit], 16384*1024)
	}
}

func TestOptionsAdvertiseFileTransferWhenClipboardDisabled(t *testing.T) {
	cfg := serverconfig.New()
	_ = cfg.AddComputer("client1")
	s := New(Options{Config: cfg, Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0", ClipboardEnabled: false, MaxClipboardKB: 3072})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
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
	if opts[protocol.OptionFileTransfer] != 1 {
		t.Fatalf("FCLP must stay enabled when clipboard sharing is disabled: %v", opts)
	}
	if opts[protocol.OptionClipboardSharing] != 0 {
		t.Fatalf("CLPS should be 0 when clipboard sharing is disabled: %v", opts)
	}
}

func TestServerClipboardGrabDoesNotAbortIncomingFile(t *testing.T) {
	s := New(Options{Config: serverconfig.New(), Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), ClipboardEnabled: true})
	c := &Client{Name: "cli", Version: 6}
	s.clients["cli"] = c
	c.setFileCapable(true)
	c.fileReceiver = filetransfer.NewReceiver(t.TempDir(), 1024)
	c.fileReceiver.OnStart = func(id uint32, total uint64, fileCount int) {
		s.fileTracker.Start(id, filetransfer.DirectionReceive, "cli", total, fileCount)
	}
	start := protocol.FileStartMessage(21, 4, []protocol.FileEntry{{Path: "part.bin", Size: 4}})
	c.readLoopFrame(s, start)
	if p, ok := s.fileTracker.Lookup(21); !ok || p.State != filetransfer.TransferActive {
		t.Fatalf("receive transfer not started: %+v ok=%v", p, ok)
	}
	c.readLoopFrame(s, protocol.ClipboardGrab(0, 7))
	if p, ok := s.fileTracker.Lookup(21); !ok || p.State != filetransfer.TransferActive {
		t.Fatalf("receive transfer changed on CCLP: %+v ok=%v", p, ok)
	}
}

func TestServerPeerCancelFinishesSendDirection(t *testing.T) {
	s := New(Options{Config: serverconfig.New(), Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), ClipboardEnabled: true})
	c := &Client{Name: "cli"}
	s.clients["cli"] = c
	c.setFileCapable(true)
	c.fileReceiver = filetransfer.NewReceiver(t.TempDir(), 1024)
	s.fileTracker.Start(42, filetransfer.DirectionSend, "cli", 10, 1)
	c.setOutFileID(42)
	c.readLoopFrame(s, protocol.FileCancelMessage(42))
	p, ok := s.fileTracker.Lookup(42)
	if !ok || p.State != filetransfer.TransferCanceled {
		t.Fatalf("send transfer = %+v, ok=%v", p, ok)
	}
}

func TestStartPreservesReceivedFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "1-1", "keep.txt")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := serverconfig.New()
	s := New(Options{Config: cfg, Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0", ClipboardEnabled: true, FileTransferDir: dir})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("existing received file removed at server start: %v", err)
	}
}

func TestPeerCancelStopsServerOutgoingFileSend(t *testing.T) {
	c := &Client{Name: "cli"}
	c.setOutFileID(42)
	gen := c.nextFileGen()
	c.cancelOutgoingFile(7)
	if !c.fileGenCurrent(gen) {
		t.Fatal("unrelated cancel stopped server outgoing transfer")
	}
	c.cancelOutgoingFile(42)
	if c.fileGenCurrent(gen) {
		t.Fatal("peer cancel did not stop server outgoing transfer")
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

type recordConn struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (c *recordConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *recordConn) Close() error                     { return nil }
func (c *recordConn) LocalAddr() net.Addr              { return nil }
func (c *recordConn) RemoteAddr() net.Addr             { return nil }
func (c *recordConn) SetDeadline(time.Time) error      { return nil }
func (c *recordConn) SetReadDeadline(time.Time) error  { return nil }
func (c *recordConn) SetWriteDeadline(time.Time) error { return nil }
func (c *recordConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func waitForServerFile(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for server file transfer state")
}

func TestServerFileTransferProgressAndCancel(t *testing.T) {
	s := New(Options{Config: serverconfig.New(), Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), ClipboardEnabled: true, MaxFileTransferKB: 1024, FileTransferDir: t.TempDir()})
	src := t.TempDir()
	big := make([]byte, 3*protocol.FileChunkSize)
	if err := os.WriteFile(filepath.Join(src, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := filetransfer.TakeSnapshot([]string{filepath.Join(src, "big.bin")})
	if err != nil {
		t.Fatal(err)
	}
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	c := &Client{Name: "cli", Conn: serverConn}
	s.clientsMu.Lock()
	s.clients["cli"] = c
	s.clientsMu.Unlock()
	s.startFileSend(c, snap)

	if err := clientConn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	p, err := protocol.ReadPacket(clientConn)
	if err != nil {
		t.Fatal(err)
	}
	start, err := protocol.ParseDFTR(p)
	if err != nil || start.Kind != protocol.FileTransferStart {
		t.Fatalf("start = %+v err=%v", start, err)
	}
	id := start.TransferID
	waitForServerFile(t, func() bool {
		list := s.FileTransfers()
		return len(list) == 1 && list[0].ID == id && list[0].Direction == filetransfer.DirectionSend && list[0].State == filetransfer.TransferActive && list[0].Total == snap.Total
	})
	// Read the first chunk so the sender blocks on the second chunk.
	if _, err := protocol.ReadPacket(clientConn); err != nil {
		t.Fatal(err)
	}
	waitForServerFile(t, func() bool {
		list := s.FileTransfers()
		return len(list) == 1 && list[0].Done == protocol.FileChunkSize
	})
	if !s.CancelFileTransfer(id) {
		t.Fatal("CancelFileTransfer returned false")
	}
	waitForServerFile(t, func() bool {
		list := s.FileTransfers()
		return len(list) == 1 && list[0].State == filetransfer.TransferCanceled
	})
	// Drain until the sender's DFTR Cancel arrives.
	sawCancel := false
	for i := 0; i < 8; i++ {
		p, err := protocol.ReadPacket(clientConn)
		if err != nil {
			break
		}
		msg, err := protocol.ParseDFTR(p)
		if err == nil && msg.Kind == protocol.FileTransferCancel && msg.TransferID == id {
			sawCancel = true
			break
		}
	}
	if !sawCancel {
		t.Fatal("sender did not send DFTR Cancel after cancel")
	}
}

func TestServerCancelReceiveSendsCancel(t *testing.T) {
	s := New(Options{Config: serverconfig.New(), Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""), ClipboardEnabled: true, MaxFileTransferKB: 1024, FileTransferDir: t.TempDir()})
	conn := &recordConn{}
	c := &Client{Name: "cli", Conn: conn}
	s.clientsMu.Lock()
	s.clients["cli"] = c
	s.clientsMu.Unlock()
	base := filepath.Join(s.opts.FileTransferDir, safeConnDir("cli"))
	c.fileReceiver = filetransfer.NewReceiver(base, s.fileLimitBytes())
	c.fileReceiver.OnStart = func(id uint32, total uint64, fileCount int) {
		s.fileTracker.Start(id, filetransfer.DirectionReceive, "cli", total, fileCount)
	}
	c.fileReceiver.OnProgress = func(id uint32, done, total uint64, current string, fileIndex int) {
		s.fileTracker.Update(id, filetransfer.DirectionReceive, done, current, fileIndex)
	}
	start := protocol.FileStartMessage(21, 4, []protocol.FileEntry{{Path: "part.bin", Size: 4}})
	if ev := c.fileReceiver.Handle(start); ev.Err != nil {
		t.Fatalf("start failed: %+v", ev)
	}
	if ev := c.fileReceiver.Handle(protocol.FileChunkMessage(21, 0, 0, []byte("xx"))); ev.Err != nil {
		t.Fatalf("chunk failed: %+v", ev)
	}
	waitForServerFile(t, func() bool {
		p, ok := s.fileTracker.Lookup(21)
		return ok && p.State == filetransfer.TransferActive && p.Done == 2
	})
	if !s.CancelFileTransfer(21) {
		t.Fatal("CancelFileTransfer returned false")
	}
	waitForServerFile(t, func() bool {
		p, ok := s.fileTracker.Lookup(21)
		return ok && p.State == filetransfer.TransferCanceled
	})
	conn.mu.Lock()
	raw := append([]byte(nil), conn.buf.Bytes()...)
	conn.mu.Unlock()
	p, err := protocol.ReadPacket(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read cancel packet: %v", err)
	}
	msg, err := protocol.ParseDFTR(p)
	if err != nil || msg.Kind != protocol.FileTransferCancel || msg.TransferID != 21 {
		t.Fatalf("cancel message = %+v err=%v", msg, err)
	}
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Fatalf("canceled partial dir not cleaned: %v", entries)
	}
	if s.CancelFileTransfer(21) {
		t.Fatal("canceling finished transfer should return false")
	}
}

func TestServerReceiveModeAndPendingFiles(t *testing.T) {
	srv := New(Options{Config: serverconfig.New(), Settings: config.New(), Input: input.NewNoop(),
		ReceiveMode: filetransfer.ReceiveModeConfirm})
	if srv.opts.ReceiveMode != filetransfer.ReceiveModeConfirm {
		t.Fatalf("receive mode = %q", srv.opts.ReceiveMode)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv.addReceivedFiles(3, "laptop", []string{file}, true)
	list := srv.ReceivedFiles()
	if len(list) != 1 || !list[0].Pending {
		t.Fatalf("pending files = %+v", list)
	}
	if !srv.AcceptReceivedFile(3) {
		t.Fatal("AcceptReceivedFile returned false")
	}
	if list = srv.ReceivedFiles(); list[0].Pending {
		t.Fatalf("file still pending after accept: %+v", list)
	}

	rejected := filepath.Join(dir, "drop.txt")
	if err := os.WriteFile(rejected, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv.addReceivedFiles(4, "laptop", []string{rejected}, true)
	if err := srv.RejectReceivedFile(4); err != nil {
		t.Fatal(err)
	}
	if got := srv.ReceivedFiles(); len(got) != 1 || got[0].ID != 3 {
		t.Fatalf("received files after reject = %+v", got)
	}
	if _, err := os.Stat(rejected); !os.IsNotExist(err) {
		t.Fatalf("rejected file still exists: %v", err)
	}
}
