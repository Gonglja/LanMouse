package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/layout"
)

func TestMonitorsYAMLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yaml")
	v := New()
	v.SetPath(path)
	v.Set(KeyCoreComputerName, "server")
	v.SaveMonitors([]layout.Monitor{
		{Name: "server", X: 0, Y: 0, W: 2560, H: 1440},
		{Name: "laptop", X: 2560, Y: 360, W: 1920, H: 1080},
	})
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "monitors:") || !strings.Contains(string(data), "width: 2560") {
		t.Fatalf("unexpected yaml:\n%s", data)
	}
	v2 := New()
	if err := v2.Load(path); err != nil {
		t.Fatal(err)
	}
	got := v2.ReadMonitors()
	if len(got) != 2 || got[1].Name != "laptop" || got[1].X != 2560 || got[1].Y != 360 || got[1].W != 1920 || got[1].H != 1080 {
		t.Fatalf("round trip got %+v", got)
	}
}

func TestLegacyGridMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yaml")
	yaml := "computers:\n  - server\n  - laptop\nlayout:\n  cells:\n    - server\n    - laptop\n"
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	v := New()
	v.Set(KeyServerGridWidth, "5")
	v.Set(KeyServerGridHeight, "3")
	if err := v.Load(path); err != nil {
		t.Fatal(err)
	}
	got := v.ReadMonitors()
	if len(got) != 2 {
		t.Fatalf("expected 2 monitors, got %+v", got)
	}
	if got[0].Name != "server" || got[0].X != 0 || got[0].Y != 0 {
		t.Fatalf("server monitor = %+v", got[0])
	}
	if got[1].Name != "laptop" || got[1].X != 1920 || got[1].Y != 0 {
		t.Fatalf("laptop monitor = %+v", got[1])
	}
}

func TestFormatInternalServerConfigUsesMonitorOverlap(t *testing.T) {
	v := New()
	v.Set(KeyCoreComputerName, "server")
	v.SaveMonitors([]layout.Monitor{
		{Name: "server", X: 0, Y: 0, W: 2560, H: 1440},
		{Name: "laptop", X: 2560, Y: 360, W: 1920, H: 1080},
	})
	text := v.FormatInternalServerConfig()
	if !strings.Contains(text, "computers:") || !strings.Contains(text, "laptop") {
		t.Fatalf("missing computers:\n%s", text)
	}
	if !strings.Contains(text, "src:") || !strings.Contains(text, "dst:") {
		t.Fatalf("expected interval links:\n%s", text)
	}
}
