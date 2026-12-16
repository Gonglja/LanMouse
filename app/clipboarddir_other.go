//go:build !windows

package app

import "path/filepath"

func clipboardFilesDir(settingsDir string) (string, bool) {
	return filepath.Join(settingsDir, "clipboard-files"), false
}
