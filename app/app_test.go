package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/logging"
)

func TestVersionString(t *testing.T) {
	s := VersionString()
	if !strings.Contains(s, "protocol v1.8") || !strings.Contains(s, "Lan Mouse") { t.Fatalf("version string: %q", s) }
}

func TestModeValidation(t *testing.T) {
	_, err := Start(Options{Mode: "bogus", SettingsFile: t.TempDir() + "/none.yaml"})
	if err == nil { t.Fatal("invalid mode accepted") }
}

func TestManagerDefaultServerConfig(t *testing.T) {
	m, err := config.Open(t.TempDir() + "/settings.yaml"); if err != nil { t.Fatal(err) }
	m.Values.Set(config.KeyCoreComputerName, "host")
	if err := m.EnsureLayoutConfig(); err != nil { t.Fatal(err) }
	if m.EffectiveServerConfigPath() == "" { t.Fatal("empty server config path") }
}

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
