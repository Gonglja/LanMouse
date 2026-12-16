package gui

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/egoist/mygo"
)

// Log list metrics: each row is one monospace line, and the viewport fits
// the rows it shows, up to logBoxMaxHeight, so a short log leaves no blank
// rows inside the box.
const (
	logRowHeight    = 24
	logBoxPadding   = 16 // top and bottom 8
	logBoxMinHeight = 96
	logBoxMaxHeight = 360
)

// logBoxHeight returns the log viewport height for a number of visible
// rows.
func logBoxHeight(rows int) float32 {
	h := float32(rows*logRowHeight + logBoxPadding)
	if h < logBoxMinHeight {
		return logBoxMinHeight
	}
	if h > logBoxMaxHeight {
		return logBoxMaxHeight
	}
	return h
}

// logFilterLevels are the choices of the logs page level filter, in the
// order the select shows them. Each one names the lowest level shown, and
// "all" shows every buffered entry.
var logFilterLevels = []string{"all", "info", "warn", "error"}

func logFilterName(v string) string {
	if v == "all" {
		return tr("All levels")
	}
	return strings.ToUpper(v)
}

// logLevelRank orders log levels from least to most severe.
func logLevelRank(level string) int {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "DEBUG":
		return 0
	case "WARN", "WARNING":
		return 2
	case "ERROR":
		return 3
	default:
		return 1
	}
}

// logFilterRank is the minimum rank a filter shows; -1 keeps everything.
func logFilterRank(filter string) int {
	switch filter {
	case "all":
		return -1
	case "debug":
		return 0
	case "warn":
		return 2
	case "error":
		return 3
	default:
		return 1
	}
}

// logLevelText returns the short label a row shows for a level.
func logLevelText(level string) string {
	switch logLevelRank(level) {
	case 0:
		return "DEBUG"
	case 2:
		return "WARN"
	case 3:
		return "ERROR"
	default:
		return "INFO"
	}
}

// logEntryTime returns the local wall-clock time of an entry, or a
// placeholder for lines that did not carry one.
func logEntryTime(e logging.Entry) string {
	if e.Time.IsZero() {
		return "--:--:--"
	}
	return e.Time.Local().Format("15:04:05")
}

// logOneLine flattens embedded newlines so each entry stays one row.
func logOneLine(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.Join(strings.Fields(s), " ")
}

// logEntryText renders an entry as one plain text line, for copying and
// exporting.
func logEntryText(e logging.Entry) string {
	var b strings.Builder
	b.WriteString(logEntryTime(e))
	b.WriteByte(' ')
	b.WriteString(fmt.Sprintf("%-5s", logLevelText(e.Level)))
	b.WriteByte(' ')
	b.WriteString(logOneLine(e.Msg))
	for _, at := range e.Attrs {
		b.WriteByte(' ')
		b.WriteString(at.Key)
		b.WriteByte('=')
		val := logOneLine(at.Value)
		if val == "" || strings.ContainsAny(val, " \t\"=") {
			b.WriteString(strconv.Quote(val))
		} else {
			b.WriteString(val)
		}
	}
	return b.String()
}

// visibleLogEntries applies the logs page level filter to a snapshot.
func (a *App) visibleLogEntries(all []logging.Entry) []logging.Entry {
	filter := "all"
	if a.logFilter != nil {
		filter = a.logFilter.Peek()
	}
	min := logFilterRank(filter)
	out := make([]logging.Entry, 0, len(all))
	for _, e := range all {
		if logLevelRank(e.Level) >= min {
			out = append(out, e)
		}
	}
	return out
}

// setLogEntries refreshes the visible entries from the current snapshot
// and filter. It runs on the UI thread.
func (a *App) setLogEntries() {
	if a.logEntries == nil {
		return
	}
	a.logEntries.Set(a.visibleLogEntries(a.allLogEntries))
}

// applyLogSnapshot adopts a new log snapshot, waking the log list only
// when the buffer actually changed.
func (a *App) applyLogSnapshot(entries []logging.Entry) {
	if sameLogSnapshot(a.allLogEntries, entries) {
		return
	}
	a.allLogEntries = entries
	a.setLogEntries()
}

// sameLogSnapshot reports whether two buffer snapshots hold the same
// window of entries. Seqs only grow within a buffer, so equal lengths
// with equal first and last seqs mean no line was added or trimmed.
func sameLogSnapshot(a, b []logging.Entry) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	return a[0].Seq == b[0].Seq && a[len(a)-1].Seq == b[len(a)-1].Seq
}

// visibleLogText renders the entries the filter currently shows.
func (a *App) visibleLogText() string {
	entries := a.visibleLogEntries(a.allLogEntries)
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		lines = append(lines, logEntryText(e))
	}
	return strings.Join(lines, "\n")
}

// wakeLogRefresh schedules an immediate snapshot refresh for new log
// lines. It never blocks, so log writers are not held up by the UI.
func (a *App) wakeLogRefresh() {
	if a.logWake == nil {
		return
	}
	select {
	case a.logWake <- struct{}{}:
	default:
	}
}

// jumpLogToLatest scrolls the log list to its newest entry and resumes
// following new lines. It runs on the UI thread.
func (a *App) jumpLogToLatest() {
	if a.logList == nil || !a.logList.Valid() {
		return
	}
	a.logList.ScrollToEnd()
}

// clearLogs empties the buffer and the logs page together.
func (a *App) clearLogs() {
	a.logBuf.Clear()
	a.allLogEntries = nil
	if a.logEntries != nil {
		a.logEntries.Set(nil)
	}
}

// exportLog asks for a destination and writes the visible log there.
func (a *App) exportLog(text string) {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       tr("Export log"),
		DefaultPath: "lan-mouse-log.txt",
		Filters:     []mygo.FileFilter{{Name: tr("Log files"), Extensions: []string{"txt", "log"}}},
	})
	if err != nil {
		a.runOnUI(func() { a.notice.Set(tr("Could not export log: ") + err.Error()) })
		return
	}
	if path == "" {
		return
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		a.runOnUI(func() { a.notice.Set(tr("Could not export log: ") + err.Error()) })
		return
	}
	a.runOnUI(func() { a.notice.Set(tr("Log exported to ") + path) })
}
