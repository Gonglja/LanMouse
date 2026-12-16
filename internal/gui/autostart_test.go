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

func TestRoleSwitchPersistsLastModeOnSave(t *testing.T) {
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
	if got := m.Values.GetDefaulted(config.KeyCoreMode); got == "client" {
		t.Fatalf("switching the role tab alone persisted mode = %q", got)
	}
	if a.lastMode() == "client" {
		t.Fatal("switching the role tab alone changed lastMode")
	}
	a.saveSettings()
	m, err = config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.GetDefaulted(config.KeyCoreMode); got != "client" {
		t.Fatalf("persisted mode after save = %q, want client", got)
	}
	if a.lastMode() != "client" {
		t.Fatalf("lastMode after save = %q, want client", a.lastMode())
	}
	b, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	if b.role.Peek() != "client" {
		t.Fatalf("restored role = %q, want client", b.role.Peek())
	}
}

func TestAutoStartToggleSyncsSystemEntry(t *testing.T) {
	calls := stubAutoStart(t)
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	a.autoStart.Set(true)
	a.onAutoStartToggled()
	if got := a.manager.Values.Get(config.KeyCoreAutoStart); got != "true" {
		t.Fatalf("autoStart setting = %q, want true", got)
	}
	if len(*calls) != 1 || !(*calls)[0] {
		t.Fatalf("autostart calls = %v, want [true]", *calls)
	}
	a.autoStart.Set(false)
	a.onAutoStartToggled()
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

func TestAutoStartUntouchedWhenSavingOrStarting(t *testing.T) {
	calls := stubAutoStart(t)
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	a.autoStart.Set(true)
	a.saveSettings()
	if len(*calls) != 0 {
		t.Fatalf("saveSettings touched autostart: %v", *calls)
	}
	// startFromUI and generateIdentity both call applySettingsFromSignals.
	if err := a.applySettingsFromSignals(); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 {
		t.Fatalf("starting service touched autostart: %v", *calls)
	}
	// Restarting the GUI must not touch the system entry either.
	if _, err := New(file); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 {
		t.Fatalf("loading settings touched autostart: %v", *calls)
	}
}
