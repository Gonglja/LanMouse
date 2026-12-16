//go:build windows

package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicFileTransferDir(t *testing.T) {
	dir := publicFileTransferDir()
	if !strings.HasSuffix(dir, filepath.Join("LanMouse", "received-files")) {
		t.Fatalf("public clipboard dir = %q", dir)
	}
	if !filepath.IsAbs(dir) {
		t.Fatalf("public clipboard dir is not absolute: %q", dir)
	}
}

func TestFileTransferDirUsesSettingsWhenSameUser(t *testing.T) {
	settings := t.TempDir()
	dir, shared := fileTransferDir(settings)
	if shared {
		t.Skip("test process runs under a different account than the console session")
	}
	if want := filepath.Join(settings, "received-files"); dir != want {
		t.Fatalf("fileTransferDir = %q, want %q", dir, want)
	}
}
