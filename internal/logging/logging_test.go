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
