package logging

import (
	"os"
	"strings"
	"testing"
)

func TestBufferKeepsRecentLinesAndClears(t *testing.T) {
	b := NewBuffer(2)
	_, _ = b.Write([]byte("one\ntwo\n"))
	_, _ = b.Write([]byte("three\npartial"))
	if got := b.String(); !strings.Contains(got, "two") || !strings.Contains(got, "three") || strings.Contains(got, "one") {
		t.Fatalf("ring buffer = %q", got)
	}
	if !strings.Contains(b.String(), "partial") {
		t.Fatal("partial line missing")
	}
	b.Clear()
	if b.String() != "" {
		t.Fatalf("buffer not cleared: %q", b.String())
	}
}

func TestBufferParsesSlogLinesIntoEntries(t *testing.T) {
	b := NewBuffer(5)
	l := NewWithBuffer("debug", "", b)
	l.Info("settings saved", "file", `C:\Users\alex\AppData\Roaming\LanMouse`)
	l.Warn("client connected", "name", "laptop", "version", "1.8")
	l.Debug("peer tls fingerprint", "fingerprint", "line1\nline2")
	l.Error("boom")

	entries := b.Entries()
	if len(entries) != 4 {
		t.Fatalf("entries = %d, want 4: %+v", len(entries), entries)
	}
	saved := entries[0]
	if saved.Level != "INFO" || saved.Msg != "settings saved" || saved.Time.IsZero() {
		t.Fatalf("saved entry = %+v", saved)
	}
	if len(saved.Attrs) != 1 || saved.Attrs[0].Key != "file" || saved.Attrs[0].Value != `C:\Users\alex\AppData\Roaming\LanMouse` {
		t.Fatalf("saved attrs = %+v", saved.Attrs)
	}
	connected := entries[1]
	if connected.Level != "WARN" || connected.Msg != "client connected" {
		t.Fatalf("connected entry = %+v", connected)
	}
	if len(connected.Attrs) != 2 || connected.Attrs[0] != (Attr{Key: "name", Value: "laptop"}) || connected.Attrs[1] != (Attr{Key: "version", Value: "1.8"}) {
		t.Fatalf("connected attrs = %+v", connected.Attrs)
	}
	peer := entries[2]
	if peer.Level != "DEBUG" || peer.Msg != "peer tls fingerprint" {
		t.Fatalf("peer entry = %+v", peer)
	}
	if len(peer.Attrs) != 1 || peer.Attrs[0].Value != "line1\nline2" {
		t.Fatalf("peer attrs = %+v", peer.Attrs)
	}
	if entries[3].Level != "ERROR" || entries[3].Msg != "boom" {
		t.Fatalf("error entry = %+v", entries[3])
	}
	for i := 1; i < len(entries); i++ {
		if entries[i-1].Seq >= entries[i].Seq {
			t.Fatalf("seq should grow: %d then %d", entries[i-1].Seq, entries[i].Seq)
		}
	}

	// The ring limit trims entries and lines together.
	for i := 0; i < 4; i++ {
		l.Info("extra")
	}
	entries = b.Entries()
	if len(entries) != 5 || entries[len(entries)-1].Msg != "extra" {
		t.Fatalf("trimmed entries = %d, last = %+v", len(entries), entries[len(entries)-1])
	}

	b.Clear()
	if got := b.Entries(); len(got) != 0 {
		t.Fatalf("entries after Clear = %+v", got)
	}
}

func TestBufferKeepsRawLinesAsEntries(t *testing.T) {
	b := NewBuffer(5)
	_, _ = b.Write([]byte("plain line without fields\n"))
	entries := b.Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Msg != "plain line without fields" || entries[0].Level != "INFO" || !entries[0].Time.IsZero() {
		t.Fatalf("raw entry = %+v", entries[0])
	}
}

func TestNewWithBufferStillLogsWhenStderrFails(t *testing.T) {
	prev := os.Stderr
	f, err := os.CreateTemp(t.TempDir(), "closed-stderr")
	if err != nil {
		t.Fatal(err)
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	closed, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	os.Stderr = closed
	t.Cleanup(func() { os.Stderr = prev })

	buf := NewBuffer(10)
	l := NewWithBuffer("info", "", buf)
	l.Info("marker-line")
	if got := buf.String(); !strings.Contains(got, "marker-line") {
		t.Fatalf("buffer missing log when stderr fails: %q", got)
	}
}

func TestBufferNotifiesAfterCompleteLines(t *testing.T) {
	b := NewBuffer(10)
	calls := 0
	var seen []Entry
	b.SetOnWrite(func() {
		calls++
		seen = b.Entries()
	})
	if _, err := b.Write([]byte("partial")); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("partial write notified %d times, want 0", calls)
	}
	if _, err := b.Write([]byte(" line\nsecond line\n")); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("write notified %d times, want 1", calls)
	}
	if len(seen) != 2 || !strings.Contains(seen[0].Msg, "partial line") {
		t.Fatalf("callback saw %+v", seen)
	}
	if _, err := b.Write([]byte("trailing without newline")); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("incomplete line notified again: %d calls", calls)
	}
}
