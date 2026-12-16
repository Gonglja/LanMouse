//go:build !windows

package app

import "path/filepath"

func fileTransferDir(settingsDir string) (string, bool) {
	return filepath.Join(settingsDir, "received-files"), false
}
