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

	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/input"
	"github.com/Gonglja/LanMouse/internal/protocol"
	"github.com/Gonglja/LanMouse/internal/secure"
	"github.com/Gonglja/LanMouse/internal/transport"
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

func TestApplyOptionsFileTransfer(t *testing.T) {
	c := New(Options{Name: "client"})
	c.applyOptions(map[uint32]int32{
		protocol.OptionClipboardSharing:     1,
		protocol.OptionClipboardSharingSize: 100 * 1024,
		protocol.OptionFileTransfer:         1,
		protocol.OptionFileTransferLimit:    100 * 1024,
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
	// File transfer stays enabled when clipboard sharing is explicitly off.
	c.applyOptions(map[uint32]int32{
		protocol.OptionClipboardSharing:     0,
		protocol.OptionClipboardSharingSize: 0,
		protocol.OptionFileTransfer:         1,
		protocol.OptionFileTransferLimit:    100 * 1024,
	})
	if c.clipboardEnabled {
		t.Fatal("clipboard sharing should be disabled by CLPS=0")
	}
	if !c.fileTransferEnabled {
		t.Fatal("file transfer must be independent of clipboard sharing")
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

func dsopPayload() []byte {
	return protocol.SetOptions([]uint32{
		protocol.OptionClipboardSharing, 1,
		protocol.OptionClipboardSharingSize, 100 * 1024,
		protocol.OptionFileTransfer, 1,
		protocol.OptionFileTransferLimit, 100 * 1024,
	})
}

func TestFileCapabilityAdvertisedAndReconnect(t *testing.T) {
	// Android and other clients without a transfer UI opt out.
	disabled := New(Options{Name: "cli", Input: input.NewNoop(), DisableFileTransfer: true})
	conn := &recordingConn{}
	if err := disabled.handle(conn, dsopPayload()); err != nil {
		t.Fatal(err)
	}
	conn.mu.Lock()
	writes := len(conn.writes)
	conn.mu.Unlock()
	if writes != 0 {
		t.Fatalf("disabled client wrote %d CFTR frames", writes)
	}

	// A desktop client advertises CFTR and sends it again after reconnect.
	cli := New(Options{Name: "cli", Input: input.NewNoop()})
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

	// Clipboard sharing off must not suppress CFTR.
	noClip := New(Options{Name: "cli", Input: input.NewNoop()})
	rec2 := &recordingConn{}
	payload := protocol.SetOptions([]uint32{
		protocol.OptionClipboardSharing, 0,
		protocol.OptionClipboardSharingSize, 0,
		protocol.OptionFileTransfer, 1,
		protocol.OptionFileTransferLimit, 100 * 1024,
	})
	if err := noClip.handle(rec2, payload); err != nil {
		t.Fatal(err)
	}
	rec2.mu.Lock()
	noClipWrites := len(rec2.writes)
	rec2.mu.Unlock()
	if noClipWrites == 0 {
		t.Fatal("CFTR was not sent with clipboard sharing disabled")
	}
}

func TestReceiveFileIgnoredWithoutNegotiation(t *testing.T) {
	cli := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir()})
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

func TestClipboardGrabDoesNotAbortIncomingFile(t *testing.T) {
	cli := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir()})
	cli.clipboardEnabled = true
	cli.fileTransferEnabled = true
	cli.version = 6
	conn := &recordingConn{}
	start := protocol.FileStartMessage(21, 4, []protocol.FileEntry{{Path: "part.bin", Size: 4}})
	if err := cli.handle(conn, start); err != nil {
		t.Fatal(err)
	}
	if p, ok := cli.fileTracker.Lookup(21); !ok || p.State != filetransfer.TransferActive {
		t.Fatalf("receive transfer not started: %+v ok=%v", p, ok)
	}
	if err := cli.handle(conn, protocol.ClipboardGrab(0, 7)); err != nil {
		t.Fatal(err)
	}
	if p, ok := cli.fileTracker.Lookup(21); !ok || p.State != filetransfer.TransferActive {
		t.Fatalf("receive transfer changed on CCLP: %+v ok=%v", p, ok)
	}
	for _, p := range conn.writes {
		msg, err := protocol.ParseDFTR(p)
		if err == nil && msg.Kind == protocol.FileTransferCancel && msg.TransferID == 21 {
			t.Fatal("client sent DFTR Cancel for text clipboard grab")
		}
	}
}

func TestPeerCancelStopsOutgoingFileSend(t *testing.T) {
	cli := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir()})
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
	cli := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir()})
	cli.clipboardEnabled = true
	cli.fileTransferEnabled = true
	start := protocol.FileStartMessage(1, 6, []protocol.FileEntry{{Path: "a.txt", Size: 6}})
	if err := cli.handle(nil, start); err != nil {
		t.Fatal(err)
	}
	list := cli.FileTransfers()
	if len(list) != 1 || list[0].State != filetransfer.TransferActive || list[0].Direction != filetransfer.DirectionReceive || list[0].Total != 6 || list[0].FileCount != 1 {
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
	if len(list) != 1 || list[0].State != filetransfer.TransferDone || list[0].Done != 6 || list[0].Peer != "server" {
		t.Fatalf("finished receive progress = %+v", list)
	}
}

func TestClientCancelReceiveFileTransfer(t *testing.T) {
	cli := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir()})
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
	if len(list) != 1 || list[0].State != filetransfer.TransferCanceled {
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
	cli := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir()})
	cli.fileTracker.Start(42, filetransfer.DirectionSend, "server", 100, 1)
	cli.setOutFileID(42)
	gen := cli.nextFileGen()
	if !cli.CancelFileTransfer(42) {
		t.Fatal("CancelFileTransfer returned false")
	}
	if cli.fileGenCurrent(gen) {
		t.Fatal("outgoing transfer generation not canceled")
	}
	list := cli.FileTransfers()
	if len(list) != 1 || list[0].State != filetransfer.TransferCanceled {
		t.Fatalf("canceled send progress = %+v", list)
	}
	if cli.CancelFileTransfer(42) {
		t.Fatal("canceling finished transfer should return false")
	}
}

func TestClientReceiveModeOptionsAndPendingFiles(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "received")
	cli := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir(),
		ReceiveMode: filetransfer.ReceiveModeForce, ReceiveDir: dest})
	if cli.fileReceiver.SaveDir != dest {
		t.Fatalf("force receive SaveDir = %q, want %q", cli.fileReceiver.SaveDir, dest)
	}

	inbox := New(Options{Name: "cli", Input: input.NewNoop(), FileTransferDir: t.TempDir(),
		ReceiveMode: filetransfer.ReceiveModeConfirm})
	dir := t.TempDir()
	file := filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(file, []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	inbox.addReceivedFiles(7, "server", []string{file}, true)
	list := inbox.ReceivedFiles()
	if len(list) != 1 || !list[0].Pending {
		t.Fatalf("pending received files = %+v", list)
	}
	if !inbox.AcceptReceivedFile(7) {
		t.Fatal("AcceptReceivedFile returned false")
	}
	list = inbox.ReceivedFiles()
	if len(list) != 1 || list[0].Pending {
		t.Fatalf("accepted received files = %+v", list)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("accepted file was removed: %v", err)
	}

	rejected := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(rejected, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	inbox.addReceivedFiles(8, "server", []string{rejected}, true)
	if err := inbox.RejectReceivedFile(8); err != nil {
		t.Fatal(err)
	}
	if got := inbox.ReceivedFiles(); len(got) != 1 || got[0].ID != 7 {
		t.Fatalf("received files after reject = %+v", got)
	}
	if _, err := os.Stat(rejected); !os.IsNotExist(err) {
		t.Fatalf("rejected file still exists: %v", err)
	}
}
