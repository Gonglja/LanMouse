package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/fileclip"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/server"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func TestVersionString(t *testing.T) {
	s := VersionString()
	if !strings.Contains(s, "protocol v1.8") || !strings.Contains(s, "Lan Mouse") {
		t.Fatalf("version string: %q", s)
	}
}

func TestModeValidation(t *testing.T) {
	_, err := Start(Options{Mode: "bogus", SettingsFile: t.TempDir() + "/none.yaml"})
	if err == nil {
		t.Fatal("invalid mode accepted")
	}
}

func TestManagerDefaultServerConfig(t *testing.T) {
	m, err := config.Open(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m.Values.Set(config.KeyCoreComputerName, "host")
	if err := m.EnsureLayoutConfig(); err != nil {
		t.Fatal(err)
	}
	if m.EffectiveServerConfigPath() == "" {
		t.Fatal("empty server config path")
	}
}

func TestClientReconnectBounds(t *testing.T) {
	dir := t.TempDir()
	m, err := config.Open(filepath.Join(dir, "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if min, max := clientReconnectBounds(m); min != time.Second || max != 10*time.Second {
		t.Fatalf("default bounds = %v/%v, want 1s/10s", min, max)
	}
	m.Values.Set(config.KeyClientDynamicRetry, "250")
	if min, max := clientReconnectBounds(m); min != 250*time.Millisecond || max != 2500*time.Millisecond {
		t.Fatalf("configured bounds = %v/%v, want 250ms/2.5s", min, max)
	}
	m.Values.Set(config.KeyClientDynamicRetry, "0")
	if min, _ := clientReconnectBounds(m); min != time.Second {
		t.Fatalf("zero interval bounds = %v, want 1s", min)
	}
}

func TestQUICDisabledWhenTLSDisabled(t *testing.T) {
	dir := t.TempDir()
	m, err := config.Open(filepath.Join(dir, "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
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

func TestStatusIncludesFileTransfers(t *testing.T) {
	srv := server.New(server.Options{
		Config: serverconfig.New(), Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", ""),
		ClipboardEnabled: true, ClipboardFilesDir: t.TempDir(),
	})
	core := &Core{Mode: ModeServer, Server: srv}
	st := core.Status()
	if !st.Running || len(st.FileTransfers) != 0 {
		t.Fatalf("status file transfers = %+v", st)
	}
	var _ []fileclip.Progress = st.FileTransfers
}
