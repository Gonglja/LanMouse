package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func readFileIfExists(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

// TestComputersPageMergesLayoutAndComputers checks that the Computers page
// owns the monitor canvas, the computer list and one shared save button, and
// that the old Screen layout page is gone.
func TestComputersPageMergesLayoutAndComputers(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })

	dir := t.TempDir()
	settingsFile := filepath.Join(dir, "settings.yaml")
	a, err := New(settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 1200)
	defer tt.Close()

	if _, ok := tt.Find("Screen layout"); ok {
		t.Fatal("old Screen layout navigation should be removed")
	}
	if err := tt.Click("Computers"); err != nil {
		t.Fatalf("open computers page: %v", err)
	}
	texts := joined(tt)
	for _, want := range []string{
		"Monitor arrangement",
		"Configured computers",
		"Auto arrange",
		"Refresh resolutions",
		"Add computer",
	} {
		if !strings.Contains(texts, want) {
			t.Fatalf("merged computers page missing %q: %s", want, texts)
		}
	}

	// A newly added computer is a draft row: it appears unplaced and is not
	// written to disk until the shared save button is pressed.
	a.newComputer.Set("laptop")
	if err := tt.Click("Add computer"); err != nil {
		t.Fatalf("click add computer: %v", err)
	}
	tt.Frame()
	texts = joined(tt)
	if !strings.Contains(texts, "laptop") || !strings.Contains(texts, "Not on the layout") {
		t.Fatalf("new computer row missing or not marked unplaced: %s", texts)
	}
	if !strings.Contains(texts, "Place") {
		t.Fatalf("unplaced computer row should offer Place: %s", texts)
	}
	if got := readFileIfExists(t, settingsFile); strings.Contains(got, "laptop") {
		t.Fatalf("draft computer should not be persisted before saving: %s", got)
	}

	// Place it on the canvas from the merged list, then save once to persist
	// settings and regenerate server.yaml.
	if err := tt.Click("Place"); err != nil {
		t.Fatalf("click place: %v", err)
	}
	tt.Frame()
	placed := false
	for _, m := range a.monitors.Get() {
		if strings.EqualFold(m.Name, "laptop") {
			placed = true
		}
	}
	if !placed {
		t.Fatalf("laptop was not placed on the layout: %+v", a.monitors.Get())
	}
	// Changes save themselves: let the auto-save settle and persist.
	a.autoSave()
	a.autoSave()
	tt.Frame()
	if got := readFileIfExists(t, settingsFile); !strings.Contains(got, "laptop") {
		t.Fatalf("saved settings missing added computer: %s", got)
	}
	serverCfg := readFileIfExists(t, a.manager.EffectiveServerConfigPath())
	if !strings.Contains(serverCfg, "laptop") {
		t.Fatalf("server config missing applied layout for laptop: %s", serverCfg)
	}
	if got := a.notice.Peek(); got != "Screen layout written to the server configuration." {
		t.Fatalf("notice after save = %q", got)
	}

	// Removing a computer removes its monitor entry; the next auto-save
	// persists the removal.
	a.removeComputer("laptop")
	tt.Frame()
	if got := readFileIfExists(t, settingsFile); !strings.Contains(got, "laptop") {
		t.Fatalf("removing a computer should stay a draft until saving: %s", got)
	}
	a.autoSave()
	a.autoSave()
	tt.Frame()
	if got := readFileIfExists(t, settingsFile); strings.Contains(got, "laptop") {
		t.Fatalf("saved settings still list removed computer: %s", got)
	}
	serverCfg = readFileIfExists(t, a.manager.EffectiveServerConfigPath())
	if strings.Contains(serverCfg, "laptop") {
		t.Fatalf("server config still references removed computer: %s", serverCfg)
	}
}
