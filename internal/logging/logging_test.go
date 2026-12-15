package logging

import (
	"strings"
	"testing"
)

func TestBufferKeepsRecentLinesAndClears(t *testing.T) {
	b := NewBuffer(2)
	_, _ = b.Write([]byte("one\ntwo\n"))
	_, _ = b.Write([]byte("three\npartial"))
	if got := b.String(); !strings.Contains(got, "two") || !strings.Contains(got, "three") || strings.Contains(got, "one") { t.Fatalf("ring buffer = %q", got) }
	if !strings.Contains(b.String(), "partial") { t.Fatal("partial line missing") }
	b.Clear()
	if b.String() != "" { t.Fatalf("buffer not cleared: %q", b.String()) }
}
