package client

import (
	"bytes"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/fileclip"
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

type recordingConn struct {
	mu     sync.Mutex
	writes [][]byte
}

func (c *recordingConn) Read([]byte) (int, error)         { return 0, errors.New("not implemented") }
func (c *recordingConn) Close() error                     { return nil }
func (c *recordingConn) LocalAddr() net.Addr              { return nil }
func (c *recordingConn) RemoteAddr() net.Addr             { return nil }
func (c *recordingConn) SetDeadline(time.Time) error      { return nil }
func (c *recordingConn) SetReadDeadline(time.Time) error  { return nil }
func (c *recordingConn) SetWriteDeadline(time.Time) error { return nil }
func (c *recordingConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.writes = append(c.writes, append([]byte(nil), p...))
	c.mu.Unlock()
	return len(p), nil
}

// fileBackend is a headless backend that implements the optional file clipboard.
type fileBackend struct{ *input.Noop }

func (b *fileBackend) ClipboardFiles() ([]string, error) { return nil, nil }
func (b *fileBackend) SetClipboardFiles([]string) error  { return nil }

type plainBackend struct{ *input.Noop }

func dsopPayload() []byte {
	return protocol.SetOptions([]uint32{
		protocol.OptionClipboardSharing, 1,
		protocol.OptionClipboardSharingSize, 100 * 1024,
		protocol.OptionClipboardFileTransfer, 1,
		protocol.OptionClipboardFileLimit, 100 * 1024,
	})
}

func TestFileCapabilityRequiresBackendAndReconnect(t *testing.T) {
	// A backend without FileClipboard (e.g. Android) must not advertise CFTR.
	plain := New(Options{Name: "cli", Input: &plainBackend{Noop: input.NewNoop()}})
	conn := &recordingConn{}
	if err := plain.handle(conn, dsopPayload()); err != nil {
		t.Fatal(err)
	}
	conn.mu.Lock()
	writes := len(conn.writes)
	conn.mu.Unlock()
	if writes != 0 {
		t.Fatalf("client without FileClipboard wrote %d CFTR frames", writes)
	}

	// A real FileClipboard backend advertises CFTR again after reconnect.
	cli := New(Options{Name: "cli", Input: &fileBackend{Noop: input.NewNoop()}})
	rec := &recordingConn{}
	if err := cli.handle(rec, dsopPayload()); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	firstWrites := len(rec.writes)
	rec.mu.Unlock()
	if firstWrites == 0 {
		t.Fatal("CFTR was not sent on first connect")
	}
	// Reconnect resets options via CROP, then DSOP arrives again.
	cli.resetOptions()
	if err := cli.handle(rec, dsopPayload()); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	secondWrites := len(rec.writes)
	rec.mu.Unlock()
	if secondWrites <= firstWrites {
		t.Fatal("CFTR was not sent again after reconnect")
	}
}

func TestReceiveFileIgnoredWithoutNegotiation(t *testing.T) {
	cli := New(Options{Name: "cli", Input: &fileBackend{Noop: input.NewNoop()}, ClipboardFilesDir: t.TempDir()})
	cli.clipboardEnabled = true
	// FCLP was not negotiated, so DFTR must be ignored.
	start := protocol.FileStartMessage(1, 3, []protocol.FileEntry{{Path: "a.txt", Size: 3}})
	if err := cli.handle(nil, start); err != nil {
		t.Fatal(err)
	}
	if cli.fileReceiver.Files() != nil {
		t.Fatal("DFTR accepted without negotiated file transfer")
	}
}

func TestPeerCancelStopsOutgoingFileSend(t *testing.T) {
	cli := New(Options{Name: "cli", Input: &fileBackend{Noop: input.NewNoop()}, ClipboardFilesDir: t.TempDir()})
	cli.clipboardEnabled = true
	cli.fileTransferEnabled = true
	cli.setOutFileID(42)
	gen := cli.nextFileGen()
	// Cancel for an unrelated transfer must not stop the active send.
	if err := cli.handle(nil, protocol.FileCancelMessage(7)); err != nil {
		t.Fatal(err)
	}
	if !cli.fileGenCurrent(gen) {
		t.Fatal("unrelated cancel stopped outgoing transfer")
	}
	if err := cli.handle(nil, protocol.FileCancelMessage(42)); err != nil {
		t.Fatal(err)
	}
	if cli.fileGenCurrent(gen) {
		t.Fatal("peer cancel did not stop outgoing transfer")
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

func TestClientFileTransferProgress(t *testing.T) {
	cli := New(Options{Name: "cli", Input: &fileBackend{Noop: input.NewNoop()}, ClipboardFilesDir: t.TempDir()})
	cli.clipboardEnabled = true
	cli.fileTransferEnabled = true
	start := protocol.FileStartMessage(1, 6, []protocol.FileEntry{{Path: "a.txt", Size: 6}})
	if err := cli.handle(nil, start); err != nil {
		t.Fatal(err)
	}
	list := cli.FileTransfers()
	if len(list) != 1 || list[0].State != fileclip.TransferActive || list[0].Direction != fileclip.DirectionReceive || list[0].Total != 6 || list[0].FileCount != 1 {
		t.Fatalf("active receive progress = %+v", list)
	}
	if err := cli.handle(nil, protocol.FileChunkMessage(1, 0, 0, []byte("hello!"))); err != nil {
		t.Fatal(err)
	}
	list = cli.FileTransfers()
	if len(list) != 1 || list[0].Done != 6 || list[0].Current != "a.txt" {
		t.Fatalf("updated receive progress = %+v", list)
	}
	if err := cli.handle(nil, protocol.FileEndMessage(1, 6)); err != nil {
		t.Fatal(err)
	}
	list = cli.FileTransfers()
	if len(list) != 1 || list[0].State != fileclip.TransferDone || list[0].Done != 6 || list[0].Peer != "server" {
		t.Fatalf("finished receive progress = %+v", list)
	}
}

func TestClientCancelReceiveFileTransfer(t *testing.T) {
	cli := New(Options{Name: "cli", Input: &fileBackend{Noop: input.NewNoop()}, ClipboardFilesDir: t.TempDir()})
	cli.clipboardEnabled = true
	cli.fileTransferEnabled = true
	conn := &recordingConn{}
	cli.mu.Lock()
	cli.conn = conn
	cli.mu.Unlock()
	start := protocol.FileStartMessage(9, 8, []protocol.FileEntry{{Path: "part.bin", Size: 8}})
	if err := cli.handle(nil, start); err != nil {
		t.Fatal(err)
	}
	if err := cli.handle(nil, protocol.FileChunkMessage(9, 0, 0, []byte("xxxx"))); err != nil {
		t.Fatal(err)
	}
	if !cli.CancelFileTransfer(9) {
		t.Fatal("CancelFileTransfer returned false")
	}
	list := cli.FileTransfers()
	if len(list) != 1 || list[0].State != fileclip.TransferCanceled {
		t.Fatalf("canceled receive progress = %+v", list)
	}
	if entries, _ := os.ReadDir(cli.fileReceiver.BaseDir); len(entries) != 0 {
		t.Fatalf("partial receive dir not cleaned: %v", entries)
	}
	conn.mu.Lock()
	var raw []byte
	for _, w := range conn.writes {
		raw = append(raw, w...)
	}
	conn.mu.Unlock()
	p, err := protocol.ReadPacket(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("read cancel packet: %v", err)
	}
	msg, err := protocol.ParseDFTR(p)
	if err != nil || msg.Kind != protocol.FileTransferCancel || msg.TransferID != 9 {
		t.Fatalf("cancel message = %+v err=%v", msg, err)
	}
	if cli.CancelFileTransfer(9) {
		t.Fatal("canceling finished transfer should return false")
	}
}

func TestClientCancelSendFileTransfer(t *testing.T) {
	cli := New(Options{Name: "cli", Input: &fileBackend{Noop: input.NewNoop()}, ClipboardFilesDir: t.TempDir()})
	cli.fileTracker.Start(42, fileclip.DirectionSend, "server", 100, 1)
	cli.setOutFileID(42)
	gen := cli.nextFileGen()
	if !cli.CancelFileTransfer(42) {
		t.Fatal("CancelFileTransfer returned false")
	}
	if cli.fileGenCurrent(gen) {
		t.Fatal("outgoing transfer generation not canceled")
	}
	list := cli.FileTransfers()
	if len(list) != 1 || list[0].State != fileclip.TransferCanceled {
		t.Fatalf("canceled send progress = %+v", list)
	}
	if cli.CancelFileTransfer(42) {
		t.Fatal("canceling finished transfer should return false")
	}
}
