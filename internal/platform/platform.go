// Package platform provides suspend, network and keyboard-layout helpers used by the core.
package platform

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// CurrentLanguage returns an ISO 639-1 language code where available.
func CurrentLanguage() string {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", "(Get-Culture).TwoLetterISOLanguageName")
		if out, err := cmd.Output(); err == nil { s := strings.TrimSpace(string(out)); if len(s) == 2 { return s } }
	case "darwin":
		cmd := exec.Command("defaults", "read", "-g", "AppleLocale")
		if out, err := cmd.Output(); err == nil { s := strings.TrimSpace(string(out)); if len(s) >= 2 { return s[:2] } }
	default:
		if s := os.Getenv("LANG"); len(s) >= 2 { return s[:2] }
	}
	return ""
}

// PreventSleep enables/disables OS sleep prevention where supported.
func PreventSleep(enable bool) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("powershell.exe", "-NoProfile", "-Command", "Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Application]::SetSuspendState($false,$false,$false)").Run()
	case "darwin":
		if enable { return exec.Command("caffeinate", "-d", "-w", "1").Run() }
	case "linux":
		if enable { return exec.Command("systemd-inhibit", "--what=sleep", "--why=Lan Mouse", "sleep", "infinity").Start() }
	}
	return nil
}

// Notify sends a best-effort desktop notification.
func Notify(title, body string) {
	switch runtime.GOOS {
	case "linux":
		_ = exec.Command("notify-send", title, body).Run()
	}
}
