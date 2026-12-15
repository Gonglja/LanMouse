//go:build windows

package autostart

import "strings"

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func enablePlatform() error {
	exe, err := executable()
	if err != nil {
		return err
	}
	_, err = runCommand("reg.exe", "add", runKey, "/v", entryName, "/t", "REG_SZ", "/d", CommandLine(exe), "/f")
	return err
}

func disablePlatform() error {
	out, err := runCommand("reg.exe", "delete", runKey, "/v", entryName, "/f")
	if err != nil && missingValue(out) {
		return nil
	}
	return err
}

func enabledPlatform() (bool, error) {
	out, err := runCommand("reg.exe", "query", runKey, "/v", entryName)
	if err != nil {
		if missingValue(out) {
			return false, nil
		}
		return false, err
	}
	return strings.Contains(out, entryName), nil
}

func missingValue(out string) bool {
	lower := strings.ToLower(out)
	return strings.Contains(lower, "unable to find") ||
		strings.Contains(lower, "not find the specified") ||
		strings.Contains(lower, "cannot find") ||
		strings.Contains(lower, "系统找不到")
}
