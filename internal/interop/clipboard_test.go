package interop

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gonglja/LanMouse/internal/client"
	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/input"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/secure"
	"github.com/Gonglja/LanMouse/internal/server"
	"github.com/Gonglja/LanMouse/serverconfig"
)

// clipBackend is a headless backend whose clipboard polls like Windows: every
// SetClipboard changes the clipboard sequence number and queues a change event,
// even when the text is identical. This catches echo loops between peers.
type clipBackend struct {
	*input.Noop
	mu      sync.Mutex
	text    string
	sets    int
	changed chan uint32
}

func newClipBackend() *clipBackend {
	return &clipBackend{Noop: input.NewNoop(), changed: make(chan uint32, 32)}
}

func (b *clipBackend) Clipboard(format uint32) ([]byte, error) {
	if format != input.FormatText {
		return nil, input.ErrUnsupported
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return []byte(b.text), nil
}

func (b *clipBackend) SetClipboard(format uint32, data []byte) error {
	if format != input.FormatText {
		return input.ErrUnsupported
	}
	b.mu.Lock()
	b.text = string(data)
	b.sets++
	b.mu.Unlock()
	select {
	case b.changed <- 0:
	default:
	}
	return nil
}

func (b *clipBackend) ClipboardChanged() <-chan uint32 { return b.changed }

func (b *clipBackend) localCopy(text string) {
	b.mu.Lock()
	b.text = text
	b.mu.Unlock()
	b.changed <- 0
}

func (b *clipBackend) snapshot() (string, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text, b.sets
}

func newClipClient(t *testing.T, addr string, in *clipBackend, name string) *client.Client {
	t.Helper()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, name)
	settings.Set(config.KeyClientRemoteHost, addr)
	cli := client.New(client.Options{
		Settings:        settings,
		Input:           in,
		Log:             logging.New("error", ""),
		ServerHosts:     []string{addr},
		Port:            1,
		Name:            name,
		FileTransferDir: filepath.Join(t.TempDir(), "received-files"),
	})
	go func() { _ = cli.Run() }()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !cli.Connected() {
		time.Sleep(10 * time.Millisecond)
	}
	if !cli.Connected() {
		cli.Stop()
		t.Fatal("client not connected")
	}
	return cli
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestClipboardSyncBothDirectionsWithoutEcho(t *testing.T) {
	srvInput := newClipBackend()
	cliInput := newClipBackend()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("cli")
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		ClipboardEnabled: true, MaxClipboardKB: 3072,
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	cli := newClipClient(t, srv.Addr().String(), cliInput, "cli")
	defer cli.Stop()
	time.Sleep(150 * time.Millisecond)

	// Server -> client.
	srvInput.localCopy("from-server")
	waitFor(t, "server clipboard on client", func() bool {
		s, _ := cliInput.snapshot()
		return s == "from-server"
	})

	// Client -> server.
	cliInput.localCopy("from-client")
	waitFor(t, "client clipboard on server", func() bool {
		s, _ := srvInput.snapshot()
		return s == "from-client"
	})

	// Neither side may keep rebroadcasting its own clipboard change event.
	time.Sleep(400 * time.Millisecond)
	_, serverSets := srvInput.snapshot()
	_, clientSets := cliInput.snapshot()
	time.Sleep(400 * time.Millisecond)
	_, serverSets2 := srvInput.snapshot()
	_, clientSets2 := cliInput.snapshot()
	if serverSets != serverSets2 || clientSets != clientSets2 {
		t.Fatalf("clipboard echo loop: server sets %d->%d, client sets %d->%d", serverSets, serverSets2, clientSets, clientSets2)
	}
}

func TestClipboardBroadcastsBetweenClients(t *testing.T) {
	srvInput := newClipBackend()
	aInput := newClipBackend()
	bInput := newClipBackend()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("a")
	_ = cfg.AddComputer("b")
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		ClipboardEnabled: true, MaxClipboardKB: 3072,
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	a := newClipClient(t, srv.Addr().String(), aInput, "a")
	defer a.Stop()
	b := newClipClient(t, srv.Addr().String(), bInput, "b")
	defer b.Stop()
	time.Sleep(150 * time.Millisecond)

	aInput.localCopy("from-a")
	waitFor(t, "a clipboard on server", func() bool {
		s, _ := srvInput.snapshot()
		return s == "from-a"
	})
	waitFor(t, "a clipboard on b", func() bool {
		s, _ := bInput.snapshot()
		return s == "from-a"
	})
}

func receivedFiles(core interface {
	ReceivedFiles() []filetransfer.ReceivedFile
}) []filetransfer.ReceivedFile {
	return core.ReceivedFiles()
}

func waitReceived(t *testing.T, what string, n int, get func() []filetransfer.ReceivedFile) []filetransfer.ReceivedFile {
	t.Helper()
	var got []filetransfer.ReceivedFile
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got = get()
		if len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s (got %d transfers)", what, len(got))
	return nil
}

func waitSendReady(t *testing.T, send func() error) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var err error
	for time.Now().Before(deadline) {
		if err = send(); err == nil {
			return
		}
		if !strings.Contains(err.Error(), "not connected") && !strings.Contains(err.Error(), "does not support") {
			t.Fatalf("SendFiles failed before capability negotiation: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("file transfer capability was not negotiated: %v", err)
}

func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFileTransferBothDirectionsTCP(t *testing.T) {
	srvInput := newClipBackend()
	cliInput := newClipBackend()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("cli")
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		ClipboardEnabled: true, MaxClipboardKB: 100 * 1024, MaxFileTransferKB: 100 * 1024,
		FileTransferDir: t.TempDir(),
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	cli := newClipClient(t, srv.Addr().String(), cliInput, "cli")
	defer cli.Stop()

	// Server -> client: a folder arrives as a folder with its tree intact.
	src := t.TempDir()
	big := make([]byte, 2*1024*1024+123)
	for i := range big {
		big[i] = byte(i % 251)
	}
	if err := os.WriteFile(filepath.Join(src, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "dir", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "dir", "sub", "note.txt"), []byte("hello file transfer"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitSendReady(t, func() error { return srv.SendFiles("cli", []string{src}) })
	list := waitReceived(t, "server files on client", 1, cli.ReceivedFiles)
	if list[0].Peer != srv.Addr().String() {
		t.Fatalf("received peer = %q, want %q", list[0].Peer, srv.Addr().String())
	}
	if len(list[0].Files) != 1 || filepath.Base(list[0].Files[0]) != filepath.Base(src) {
		t.Fatalf("top-level entries = %v", list[0].Files)
	}
	gotBig, err := os.ReadFile(filepath.Join(list[0].Files[0], "big.bin"))
	if err != nil || string(gotBig) != string(big) {
		t.Fatalf("big.bin content mismatch: got %d bytes want %d (err=%v)", len(gotBig), len(big), err)
	}
	gotNote, err := os.ReadFile(filepath.Join(list[0].Files[0], "dir", "sub", "note.txt"))
	if err != nil || string(gotNote) != "hello file transfer" {
		t.Fatalf("note.txt content = %q err=%v", gotNote, err)
	}

	// Client -> server.
	src2 := t.TempDir()
	writeTestFile(t, src2, "from-client.txt", "client file")
	if err := cli.SendFiles([]string{src2}); err != nil {
		t.Fatalf("client SendFiles: %v", err)
	}
	slist := waitReceived(t, "client files on server", 1, srv.ReceivedFiles)
	if len(slist[0].Files) != 1 || filepath.Base(slist[0].Files[0]) != filepath.Base(src2) {
		t.Fatalf("server received files = %v", slist[0].Files)
	}
	data, err := os.ReadFile(filepath.Join(slist[0].Files[0], "from-client.txt"))
	if err != nil || string(data) != "client file" {
		t.Fatalf("server received file = %q err=%v", data, err)
	}

	// Direct file transfer never touches either system clipboard.
	if text, sets := srvInput.snapshot(); text != "" || sets != 0 {
		t.Fatalf("server clipboard was modified by file transfer: %q, %d sets", text, sets)
	}
	if text, sets := cliInput.snapshot(); text != "" || sets != 0 {
		t.Fatalf("client clipboard was modified by file transfer: %q, %d sets", text, sets)
	}
}

func TestFileTransferSkipsOversize(t *testing.T) {
	srvInput := newClipBackend()
	cliInput := newClipBackend()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("cli")
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		ClipboardEnabled: true, MaxClipboardKB: 100 * 1024, MaxFileTransferKB: 1, // 1 KiB
		FileTransferDir: t.TempDir(),
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	cli := newClipClient(t, srv.Addr().String(), cliInput, "cli")
	defer cli.Stop()
	src := t.TempDir()
	writeTestFile(t, src, "too-big.bin", string(make([]byte, 4096)))
	// Wait for the server's FLMT=1 KiB advertisement, then verify the client
	// rejects the oversize transfer without disconnecting.
	deadline := time.Now().Add(3 * time.Second)
	var err error
	for time.Now().Before(deadline) {
		err = cli.SendFiles([]string{src})
		if err != nil && strings.Contains(err.Error(), "limit") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("oversize client SendFiles error = %v, want transfer limit", err)
	}
	if err := srv.SendFiles("cli", []string{src}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("oversize server SendFiles error = %v, want transfer limit", err)
	}
	time.Sleep(200 * time.Millisecond)
	if list := cli.ReceivedFiles(); len(list) != 0 {
		t.Fatalf("oversize files should be rejected, got %v", list)
	}
	if !cli.Connected() {
		t.Fatal("client disconnected after oversize skip")
	}
}

func TestFileTransferWorksWithClipboardDisabled(t *testing.T) {
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("cli")
	srvInput := newClipBackend()
	cliInput := newClipBackend()
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		ClipboardEnabled: false, MaxClipboardKB: 100 * 1024, MaxFileTransferKB: 100 * 1024,
		FileTransferDir: t.TempDir(),
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	cli := newClipClient(t, srv.Addr().String(), cliInput, "cli")
	defer cli.Stop()

	src := t.TempDir()
	writeTestFile(t, src, "no-clip.txt", "still works")
	waitSendReady(t, func() error { return srv.SendFiles("cli", []string{src}) })
	list := waitReceived(t, "files with clipboard disabled", 1, cli.ReceivedFiles)
	data, err := os.ReadFile(filepath.Join(list[0].Files[0], "no-clip.txt"))
	if err != nil || string(data) != "still works" {
		t.Fatalf("received file = %q err=%v", data, err)
	}

	// Text clipboard stays disabled.
	srvInput.localCopy("from-server")
	time.Sleep(250 * time.Millisecond)
	if text, _ := cliInput.snapshot(); text != "" {
		t.Fatalf("clipboard synced while disabled: %q", text)
	}
}

func TestFileTransferQUIC(t *testing.T) {
	srvInput := newClipBackend()
	cliInput := newClipBackend()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("cli")
	srvID, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "srv.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	srvTLS := secure.ApplyServer(secure.ServerConfig(srvID, false), secure.PeerPolicy{Check: false})
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		TLSConfig: srvTLS, QUIC: true,
		ClipboardEnabled: true, MaxClipboardKB: 100 * 1024, MaxFileTransferKB: 100 * 1024,
		FileTransferDir: t.TempDir(),
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	cliID, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "cli.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cliTLS := secure.ApplyClient(secure.ClientConfig(cliID, false), secure.PeerPolicy{Check: false})
	cliSettings := config.New()
	cliSettings.Set(config.KeyCoreComputerName, "cli")
	cliSettings.Set(config.KeyClientRemoteHost, srv.Addr().String())
	cli := client.New(client.Options{
		Settings: cliSettings, Input: cliInput, Log: logging.New("error", ""),
		ServerHosts: []string{srv.Addr().String()}, Port: 1, Name: "cli",
		TLSConfig: cliTLS, QUIC: true,
		FileTransferDir: filepath.Join(t.TempDir(), "received-files"),
	})
	go func() { _ = cli.Run() }()
	defer cli.Stop()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && cli.Version() < 8 {
		time.Sleep(10 * time.Millisecond)
	}
	if cli.Version() < 8 {
		t.Fatal("QUIC client did not complete handshake")
	}

	src := t.TempDir()
	writeTestFile(t, src, "quic.txt", "over quic")
	waitSendReady(t, func() error { return srv.SendFiles("cli", []string{src}) })
	list := waitReceived(t, "files over QUIC", 1, cli.ReceivedFiles)
	data, err := os.ReadFile(filepath.Join(list[0].Files[0], "quic.txt"))
	if err != nil || string(data) != "over quic" {
		t.Fatalf("QUIC file content = %q err=%v", data, err)
	}
}
