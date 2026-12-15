package interop

import (
	"sync"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/client"
	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/server"
	"github.com/lan-mouse/lan-mouse/serverconfig"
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
		Settings:    settings,
		Input:       in,
		Log:         logging.New("error", ""),
		ServerHosts: []string{addr},
		Port:        1,
		Name:        name,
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
