package gui

import (
	"path/filepath"
	"testing"

	"github.com/Gonglja/LanMouse/internal/config"
)

func TestPresentationSettingsPersistToConfig(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("en")
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	a.uiThemeMode.Set("dark")
	a.uiAccent.Set("rose")
	a.lang.Set("zh-Hans")
	if !a.savePresentationSettings() {
		t.Fatal("savePresentationSettings reported failure")
	}

	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.Get(config.KeyCoreUITheme); got != "dark" {
		t.Fatalf("saved theme = %q, want dark", got)
	}
	if got := m.Values.Get(config.KeyCoreUIAccent); got != "rose" {
		t.Fatalf("saved accent = %q, want rose", got)
	}
	if got := m.Values.Get(config.KeyCoreUILanguage); got != "zh-Hans" {
		t.Fatalf("saved language = %q, want zh-Hans", got)
	}

	reloaded, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.uiThemeMode.Peek(); got != "dark" {
		t.Fatalf("reloaded theme = %q, want dark", got)
	}
	if got := reloaded.uiAccent.Peek(); got != "rose" {
		t.Fatalf("reloaded accent = %q, want rose", got)
	}
	if got := reloaded.lang.Peek(); got != "zh-Hans" {
		t.Fatalf("reloaded language = %q, want zh-Hans", got)
	}
	if got := currentUILang(); got != "zh-Hans" {
		t.Fatalf("startup UI language = %q, want zh-Hans", got)
	}
}

func TestAutoSavePersistsLanguage(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("en")
	file := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(file)
	if err != nil {
		t.Fatal(err)
	}
	a.lang.Set("zh-Hans")
	a.autoSave()
	a.autoSave()
	m, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.Get(config.KeyCoreUILanguage); got != "zh-Hans" {
		t.Fatalf("auto-saved language = %q, want zh-Hans", got)
	}
}
