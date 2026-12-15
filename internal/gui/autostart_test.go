package gui

import (
	"path/filepath"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/autostart"
	"github.com/lan-mouse/lan-mouse/internal/config"
)

func stubAutoStart(t *testing.T) *[]bool {
	t.Helper()
	oldEnable, oldDisable := autostart.Enable, autostart.Disable
	var calls []bool
	autostart.Enable = func() error { calls = append(calls, true); return nil }
	autostart.Disable = func() error { calls = append(calls, false); return nil }
	t.Cleanup(func() { autostart.Enable, autostart.Disable = oldEnable, oldDisable })
	return &calls
}

func TestRoleSwitchPersistsLastMode(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	a.setRole("client")
	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.GetDefaulted(config.KeyCoreMode); got != "client" {
		t.Fatalf("persisted mode = %q, want client", got)
	}
	if a.lastMode() != "client" {
		t.Fatalf("lastMode = %q, want client", a.lastMode())
	}
	b, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	if b.role.Peek() != "client" {
		t.Fatalf("restored role = %q, want client", b.role.Peek())
	}
}

func TestAutoStartSettingSyncsSystemEntry(t *testing.T) {
	calls := stubAutoStart(t)
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	a.autoStart.Set(true)
	a.saveSettings()
	if got := a.manager.Values.Get(config.KeyCoreAutoStart); got != "true" {
		t.Fatalf("autoStart setting = %q, want true", got)
	}
	if len(*calls) != 1 || !(*calls)[0] {
		t.Fatalf("autostart calls = %v, want [true]", *calls)
	}
	a.autoStart.Set(false)
	a.saveSettings()
	if got := a.manager.Values.Get(config.KeyCoreAutoStart); got != "false" {
		t.Fatalf("autoStart setting = %q, want false", got)
	}
	if len(*calls) != 2 || (*calls)[1] {
		t.Fatalf("autostart calls = %v, want [true false]", *calls)
	}
	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if m.Values.Bool(config.KeyCoreAutoStart, true) {
		t.Fatal("autoStart should be persisted as false")
	}
}
