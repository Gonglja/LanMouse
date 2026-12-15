package app

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/layout"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func TestAutoAddClientPersistsAndLinks(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.yaml")
	m, err := config.Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	m.Values.Set(config.KeyCoreComputerName, "server")
	m.Values.SaveMonitors([]layout.Monitor{{Name: "server", X: 0, Y: 0, W: 2560, H: 1440}})
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	var updated *serverconfig.Config
	err = autoAddClient(m, image.Rect(0, 0, 2560, 1440), "laptop", image.Rect(0, 0, 1920, 1080), logging.New("error", ""), func(cfg *serverconfig.Config) { updated = cfg })
	if err != nil {
		t.Fatal(err)
	}
	mons := m.Values.ReadMonitors()
	if len(mons) != 2 {
		t.Fatalf("monitors = %+v", mons)
	}
	if mons[1].Name != "laptop" || mons[1].X != 2560 || mons[1].Y != 0 || mons[1].W != 1920 || mons[1].H != 1080 {
		t.Fatalf("auto placed monitor = %+v", mons[1])
	}
	if updated == nil {
		t.Fatal("update callback not called")
	}
	name, _, ok := updated.Neighbor("server", serverconfig.Right, 0.5)
	if !ok || name != "laptop" {
		t.Fatalf("neighbor = %q %v", name, ok)
	}
	cfg, err := serverconfig.Load(m.EffectiveServerConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsComputer("laptop") {
		t.Fatal("laptop missing from server.yaml")
	}
	m2, err := config.Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	if got := m2.Values.ReadMonitors(); len(got) != 2 || got[1].Name != "laptop" {
		t.Fatalf("reloaded monitors = %+v", got)
	}
	if m2.Values.Get("computer_laptop/name") != "laptop" {
		t.Fatal("computer entry not persisted")
	}
}

func TestAutoAddClientUpdatesResolutionWithoutMoving(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.yaml")
	m, err := config.Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	m.Values.Set(config.KeyCoreComputerName, "server")
	m.Values.SaveMonitors([]layout.Monitor{
		{Name: "server", X: 0, Y: 0, W: 1920, H: 1080},
		{Name: "laptop", X: 1920, Y: 100, W: 1920, H: 1080},
	})
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if err := autoAddClient(m, image.Rect(0, 0, 1920, 1080), "laptop", image.Rect(0, 0, 1280, 720), logging.New("error", ""), nil); err != nil {
		t.Fatal(err)
	}
	mons := m.Values.ReadMonitors()
	if len(mons) != 2 {
		t.Fatalf("duplicate monitor added: %+v", mons)
	}
	if mons[1].X != 1920 || mons[1].Y != 100 || mons[1].W != 1280 || mons[1].H != 720 {
		t.Fatalf("monitor = %+v", mons[1])
	}
}
