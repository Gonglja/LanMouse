//go:build darwin

package input

import "testing"

func TestParseDarwinFileList(t *testing.T) {
	got := parseDarwinFileList([]byte("/tmp/a b.txt\n/Users/x/资料.bin\n\n"))
	if len(got) != 2 || got[0] != "/tmp/a b.txt" || got[1] != "/Users/x/资料.bin" {
		t.Fatalf("unexpected paths: %v", got)
	}
}
