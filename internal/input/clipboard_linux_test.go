//go:build linux

package input

import "testing"

func TestURIListRoundTrip(t *testing.T) {
	paths := []string{"/tmp/a b.txt", "/home/user/资料/文件.bin"}
	list := encodeURIList(paths)
	got := parseURIList([]byte("# comment\r\n" + list))
	if len(got) != len(paths) {
		t.Fatalf("got %v, want %v", got, paths)
	}
	for i := range paths {
		if got[i] != paths[i] {
			t.Fatalf("path %d = %q, want %q", i, got[i], paths[i])
		}
	}
}
