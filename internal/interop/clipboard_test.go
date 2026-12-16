package interop

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/client"
	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/secure"
	"github.com/lan-mouse/lan-mouse/internal/server"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// clipBackend is a headless backend whose clipboard polls like Windows: every
// SetClipboard changes the clipboard sequence number and queues a change event,
// even when the text is identical. This catches echo loops between peers.
type clipBackend struct {
	*input.Noop
	mu       sync.Mutex
	text     string
	files    []string
	sets     int
	fileSets int
	changed  chan uint32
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

func (b *clipBackend) ClipboardFiles() ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.files) == 0 {
		return nil, nil
	}
	out := make([]string, len(b.files))
	copy(out, b.files)
	return out, nil
}

func (b *clipBackend) SetClipboardFiles(paths []string) error {
	b.mu.Lock()
	b.files = append([]string(nil), paths...)
	b.fileSets++
	b.mu.Unlock()
	select {
	case b.changed <- input.FormatFiles:
	default:
	}
	return nil
}

func (b *clipBackend) localCopy(text string) {
	b.mu.Lock()
	b.text = text
	b.files = nil
	b.mu.Unlock()
	b.changed <- 0
}

func (b *clipBackend) localCopyFiles(paths []string) {
	b.mu.Lock()
	b.files = append([]string(nil), paths...)
	b.mu.Unlock()
	b.changed <- input.FormatFiles
}

func (b *clipBackend) snapshotFiles() ([]string, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.files...), b.fileSets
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
		Settings:          settings,
		Input:             in,
		Log:               logging.New("error", ""),
		ServerHosts:       []string{addr},
		Port:              1,
		Name:              name,
		ClipboardFilesDir: filepath.Join(t.TempDir(), "clipboard-files"),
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

func TestClipboardFileTransferBothDirectionsTCP(t *testing.T) {
	srvInput := newClipBackend()
	cliInput := newClipBackend()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("cli")
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		ClipboardEnabled: true, MaxClipboardKB: 100 * 1024, MaxClipboardFileKB: 100 * 1024,
		ClipboardFilesDir: t.TempDir(),
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	cli := newClipClient(t, srv.Addr().String(), cliInput, "cli")
	defer cli.Stop()
	time.Sleep(200 * time.Millisecond)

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
	if err := os.WriteFile(filepath.Join(src, "dir", "sub", "note.txt"), []byte("hello file clipboard"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Server -> client. Copying a folder must paste back as that folder.
	srvInput.localCopyFiles([]string{src})
	waitFor(t, "server files on client", func() bool {
		files, _ := cliInput.snapshotFiles()
		return len(files) == 1
	})
	cliFiles, _ := cliInput.snapshotFiles()
	if filepath.Base(cliFiles[0]) != filepath.Base(src) {
		t.Fatalf("top-level folder = %q, want %q", filepath.Base(cliFiles[0]), filepath.Base(src))
	}
	bigData, err := os.ReadFile(filepath.Join(cliFiles[0], "big.bin"))
	if err != nil || string(bigData) != string(big) {
		t.Fatalf("big.bin content mismatch: got %d bytes want %d (err=%v)", len(bigData), len(big), err)
	}
	noteData, err := os.ReadFile(filepath.Join(cliFiles[0], "dir", "sub", "note.txt"))
	if err != nil || string(noteData) != "hello file clipboard" {
		t.Fatalf("note.txt content = %q err=%v", noteData, err)
	}

	// Client -> server.
	src2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(src2, "from-client.txt"), []byte("client file"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, beforeServerSets := srvInput.snapshotFiles()
	cliInput.localCopyFiles([]string{src2})
	waitFor(t, "client files on server", func() bool {
		files, sets := srvInput.snapshotFiles()
		return sets > beforeServerSets && len(files) == 1 && filepath.Base(files[0]) == filepath.Base(src2)
	})
	srvFiles, _ := srvInput.snapshotFiles()
	data, err := os.ReadFile(filepath.Join(srvFiles[0], "from-client.txt"))
	if err != nil || string(data) != "client file" {
		t.Fatalf("server installed file = %q err=%v", data, err)
	}

	// No echo loop: file clipboard installs must stay stable.
	_, clientSets := cliInput.snapshotFiles()
	_, serverSets := srvInput.snapshotFiles()
	time.Sleep(500 * time.Millisecond)
	_, clientSets2 := cliInput.snapshotFiles()
	_, serverSets2 := srvInput.snapshotFiles()
	if clientSets != clientSets2 || serverSets != serverSets2 {
		t.Fatalf("file clipboard echo loop: client %d->%d server %d->%d", clientSets, clientSets2, serverSets, serverSets2)
	}
}

func TestClipboardFileTransferSkipsOversize(t *testing.T) {
	srvInput := newClipBackend()
	cliInput := newClipBackend()
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "srv")
	cfg := serverconfig.New()
	_ = cfg.AddComputer("cli")
	srv := server.New(server.Options{
		Config: cfg, Settings: settings, Input: srvInput, Log: logging.New("error", ""),
		ProtocolName: "Barrier", Port: 0, ListenAddr: "127.0.0.1:0",
		ClipboardEnabled: true, MaxClipboardKB: 100 * 1024, MaxClipboardFileKB: 1, // 1 KiB
		ClipboardFilesDir: t.TempDir(),
	})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	cli := newClipClient(t, srv.Addr().String(), cliInput, "cli")
	defer cli.Stop()
	time.Sleep(200 * time.Millisecond)
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "too-big.bin"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	srvInput.localCopyFiles([]string{src})
	time.Sleep(400 * time.Millisecond)
	if files, _ := cliInput.snapshotFiles(); len(files) != 0 {
		t.Fatalf("oversize files should be skipped, got %v", files)
	}
	if !cli.Connected() {
		t.Fatal("client disconnected after oversize skip")
	}
}

func TestClipboardFileTransferQUIC(t *testing.T) {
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
		ClipboardEnabled: true, MaxClipboardKB: 100 * 1024, MaxClipboardFileKB: 100 * 1024,
		ClipboardFilesDir: t.TempDir(),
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
		ClipboardFilesDir: filepath.Join(t.TempDir(), "clipboard-files"),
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
	time.Sleep(200 * time.Millisecond)

	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "quic.txt"), []byte("over quic"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, before := cliInput.snapshotFiles()
	srvInput.localCopyFiles([]string{src})
	waitFor(t, "files over QUIC", func() bool {
		files, sets := cliInput.snapshotFiles()
		return sets > before && len(files) == 1
	})
	files, _ := cliInput.snapshotFiles()
	data, err := os.ReadFile(filepath.Join(files[0], "quic.txt"))
	if err != nil || string(data) != "over quic" {
		t.Fatalf("QUIC file content = %q err=%v", data, err)
	}
}
