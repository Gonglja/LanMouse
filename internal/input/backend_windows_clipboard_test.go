//go:build windows

package input

import (
	"path/filepath"
	"testing"
)

func TestHDropCodecRoundTrip(t *testing.T) {
	paths := []string{`C:\Users\tester\file one.txt`, `D:\资料\目录\b.bin`}
	buf := encodeHDrop(paths)
	got, err := decodeHDrop(buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(paths) {
		t.Fatalf("got %d paths, want %d: %v", len(got), len(paths), got)
	}
	for i := range paths {
		if got[i] != paths[i] {
			t.Fatalf("path %d = %q, want %q", i, got[i], paths[i])
		}
	}
	if _, err := decodeHDrop([]byte("short")); err == nil {
		t.Fatal("expected error for short payload")
	}
	// Header with a non-zero offset is valid.
	// decodeHDrop only requires offset >= 20 and within buffer.
	_ = filepath.Separator
}
