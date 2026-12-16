package gui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
		"Jump to latest",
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

func TestLogBoxHeightFitsVisibleRows(t *testing.T) {
	if got := logBoxHeight(0); got != logBoxMinHeight {
		t.Fatalf("empty log height = %v, want %v", got, logBoxMinHeight)
	}
	if got, want := logBoxHeight(6), float32(6*logRowHeight+logBoxPadding); got != want {
		t.Fatalf("six rows height = %v, want %v", got, want)
	}
	if got := logBoxHeight(100); got != logBoxMaxHeight {
		t.Fatalf("long log height = %v, want %v", got, logBoxMaxHeight)
	}
}

func TestLogOneLineFlattensFingerprintColumns(t *testing.T) {
	if got := logOneLine("line1\nline2\r\nline3"); got != "line1 line2 line3" {
		t.Fatalf("logOneLine = %q", got)
	}
}

func TestLogsPageLiveFollowsNewEntries(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Logs"); err != nil {
		t.Fatalf("open logs page: %v", err)
	}
	for i := 0; i < 200; i++ {
		a.log.Info(fmt.Sprintf("entry-%03d", i))
	}
	a.applySnapshot(a.computeSnapshot())
	tt.Frame()
	if !a.logList.AtEnd() {
		first, last := a.logList.Visible()
		t.Fatalf("long log did not open at its end: visible %d..%d", first, last)
	}
	if texts := joined(tt); !strings.Contains(texts, "entry-199") {
		t.Fatalf("newest entry not shown: %s", texts)
	}

	// New lines stream in and the view follows them in real time.
	a.log.Info("tail-one")
	a.applySnapshot(a.computeSnapshot())
	tt.Frame()
	if !a.logList.AtEnd() {
		t.Fatal("new line arrived but the log list left its end")
	}
	if texts := joined(tt); !strings.Contains(texts, "tail-one") {
		t.Fatalf("new line not shown: %s", texts)
	}

	// Scrolling up pauses following so older lines can be read.
	r, ok := tt.Find("Core log")
	if !ok {
		t.Fatal("log list not found")
	}
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, -300)
	tt.Frame()
	if a.logList.AtEnd() {
		t.Fatal("scrolling up did not pause following")
	}
	firstBefore, _ := a.logList.Visible()
	a.log.Info("while-paused")
	a.applySnapshot(a.computeSnapshot())
	tt.Frame()
	firstAfter, _ := a.logList.Visible()
	if firstAfter != firstBefore || a.logList.AtEnd() {
		t.Fatalf("paused log moved when a line arrived: %d -> %d", firstBefore, firstAfter)
	}

	// Jump to latest returns to the end and resumes following.
	if err := tt.Click("Jump to latest"); err != nil {
		t.Fatalf("jump to latest: %v", err)
	}
	tt.Frame()
	if !a.logList.AtEnd() {
		t.Fatal("jump to latest did not scroll to the end")
	}
	a.log.Info("after-jump")
	a.applySnapshot(a.computeSnapshot())
	tt.Frame()
	if !a.logList.AtEnd() {
		t.Fatal("log stopped following after jump to latest")
	}
	if texts := joined(tt); !strings.Contains(texts, "after-jump") {
		t.Fatalf("line after jump not shown: %s", texts)
	}
}

func TestLogsPageWakesOnNewLogLine(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case <-a.logWake:
			continue
		default:
		}
		break
	}
	a.log.Info("live line")
	select {
	case <-a.logWake:
	case <-time.After(time.Second):
		t.Fatal("writing a log line did not wake the UI refresh")
	}
}
