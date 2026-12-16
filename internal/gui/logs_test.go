package gui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLogsPageShowsStructuredEntriesAndFiltersByLevel(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	a.log.SetLevel("debug")
	a.log.Info("settings saved", "file", "C:/tmp/settings.yaml")
	a.log.Warn("client connected", "name", "laptop")
	a.log.Debug("secondary move", "x", 10)
	a.log.Error("boom happened")
	a.applySnapshot(a.computeSnapshot())

	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Logs"); err != nil {
		t.Fatalf("open logs page: %v", err)
	}
	texts := joined(tt)
	for _, want := range []string{
		"Running log",
		"Auto-scroll",
		"settings saved",
		"client connected",
		"secondary move",
		"boom happened",
		"file=C:/tmp/settings.yaml",
		"name=laptop",
		"Logs are kept in memory for this session only.",
	} {
		if !strings.Contains(texts, want) {
			t.Fatalf("logs page missing %q: %s", want, texts)
		}
	}

	// The level filter keeps entries at or above the chosen level.
	a.logFilter.Set("warn")
	a.setLogEntries()
	tt.Frame()
	texts = joined(tt)
	if strings.Contains(texts, "settings saved") || strings.Contains(texts, "secondary move") {
		t.Fatalf("warn filter kept lower levels: %s", texts)
	}
	if !strings.Contains(texts, "client connected") || !strings.Contains(texts, "boom happened") {
		t.Fatalf("warn filter dropped warnings or errors: %s", texts)
	}
	line := a.visibleLogText()
	if !strings.Contains(line, "WARN  client connected") || !strings.Contains(line, "ERROR boom happened") {
		t.Fatalf("visible log text = %q", line)
	}

	// Clearing empties the buffer, the list and shows the empty state.
	if err := tt.Click("Clear log"); err != nil {
		t.Fatalf("clear log: %v", err)
	}
	tt.Frame()
	if texts = joined(tt); !strings.Contains(texts, "No log entries to show.") {
		t.Fatalf("cleared logs page missing empty state: %s", texts)
	}
	if entries := a.logBuf.Entries(); len(entries) != 0 {
		t.Fatalf("buffer still holds %d entries after clear", len(entries))
	}

	// New lines after a clear still show up (their seqs keep growing).
	a.logFilter.Set("all")
	a.setLogEntries()
	a.log.Info("after clear")
	a.applySnapshot(a.computeSnapshot())
	tt.Frame()
	if texts = joined(tt); !strings.Contains(texts, "after clear") {
		t.Fatalf("logs page did not show a line logged after clear: %s", texts)
	}
}

func TestLogsPageDebugHiddenAtInfoLevel(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// Default level is info: chatty diagnostics must not reach the page.
	a.log.Debug("secondary cursor hit unlinked edge")
	a.log.Debug("primary edge crossing")
	a.log.Info("settings saved")
	a.applySnapshot(a.computeSnapshot())
	if got := a.visibleLogText(); strings.Contains(got, "secondary cursor") || strings.Contains(got, "primary edge crossing") {
		t.Fatalf("info-level log shows debug noise: %q", got)
	}
	if got := a.visibleLogText(); !strings.Contains(got, "settings saved") {
		t.Fatalf("info-level log missing info entry: %q", got)
	}
}

func TestLogOneLineFlattensFingerprintColumns(t *testing.T) {
	if got := logOneLine("line1\nline2\r\nline3"); got != "line1 line2 line3" {
		t.Fatalf("logOneLine = %q", got)
	}
}
