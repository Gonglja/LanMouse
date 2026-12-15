package app

import (
	"strings"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/config"
)

func TestVersionString(t *testing.T) {
	s := VersionString()
	if !strings.Contains(s, "protocol v1.8") || !strings.Contains(s, "Lan Mouse") { t.Fatalf("version string: %q", s) }
}

func TestModeValidation(t *testing.T) {
	_, err := Start(Options{Mode: "bogus", SettingsFile: t.TempDir() + "/none.conf"})
	if err == nil { t.Fatal("invalid mode accepted") }
}

func TestManagerDefaultServerConfig(t *testing.T) {
	m, err := config.Open(t.TempDir() + "/lan-mouse.conf"); if err != nil { t.Fatal(err) }
	m.Values.Set(config.KeyCoreComputerName, "host")
	if err := m.EnsureLayoutConfig(); err != nil { t.Fatal(err) }
	if m.EffectiveServerConfigPath() == "" { t.Fatal("empty server config path") }
}
