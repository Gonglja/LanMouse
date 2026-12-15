package gui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
)

func TestUpdateModeDefaultAndPersist(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := a.updateMode.Peek(); got != updateModeAuto {
		t.Fatalf("default update mode = %q, want auto", got)
	}
	a.updateMode.Set("manual")
	a.saveSettings()
	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.GetDefaulted(config.KeyCoreUpdateMode); got != "manual" {
		t.Fatalf("persisted update mode = %q, want manual", got)
	}
	b, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.updateMode.Peek(); got != "manual" {
		t.Fatalf("restored update mode = %q, want manual", got)
	}
}

func TestNormalizeUpdateMode(t *testing.T) {
	cases := map[string]string{
		"off":    updateModeOff,
		" OFF ":  updateModeOff,
		"manual": updateModeManual,
		"auto":   updateModeAuto,
		"":       updateModeAuto,
		"bogus":  updateModeAuto,
	}
	for in, want := range cases {
		if got := normalizeUpdateMode(in); got != want {
			t.Errorf("normalizeUpdateMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUpdateLastCheckPersistAndFormat(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	a.recordUpdateCheck(now)
	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	got := m.Values.Get(config.KeyCoreUpdateLastCheck)
	if got != now.Format(time.RFC3339) {
		t.Fatalf("persisted last check = %q, want %q", got, now.Format(time.RFC3339))
	}
	b, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	if !b.updateLastCheck.Equal(now) {
		t.Fatalf("restored last check = %v, want %v", b.updateLastCheck, now)
	}
	if parseLastCheck("garbage").IsZero() == false {
		t.Fatal("invalid timestamp should parse to zero time")
	}
}
