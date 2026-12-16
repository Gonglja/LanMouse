//go:build windows

package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicClipboardFilesDir(t *testing.T) {
	dir := publicClipboardFilesDir()
	if !strings.HasSuffix(dir, filepath.Join("LanMouse", "clipboard-files")) {
		t.Fatalf("public clipboard dir = %q", dir)
	}
	if !filepath.IsAbs(dir) {
		t.Fatalf("public clipboard dir is not absolute: %q", dir)
	}
}

func TestClipboardFilesDirUsesSettingsWhenSameUser(t *testing.T) {
	settings := t.TempDir()
	dir, shared := clipboardFilesDir(settings)
	if shared {
		t.Skip("test process runs under a different account than the console session")
	}
	if want := filepath.Join(settings, "clipboard-files"); dir != want {
		t.Fatalf("clipboardFilesDir = %q, want %q", dir, want)
	}
}
