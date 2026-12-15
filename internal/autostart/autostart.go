// Package autostart manages the desktop application's launch-at-login entry.
package autostart

import (
	"os"
	"os/exec"
	"strings"
)

// ArgAutoStart marks a launch triggered by the OS login item.
const ArgAutoStart = "--autostart"

const entryName = "LanMouse"

// Test seams: tests can replace these to avoid touching the real OS entry.
var (
	executable  = os.Executable
	userHomeDir = os.UserHomeDir
	runCommand  = func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		return string(out), err
	}
)

// Enable registers the current executable to launch at login.
var Enable = enablePlatform

// Disable removes the launch-at-login registration.
var Disable = disablePlatform

// Enabled reports whether the launch-at-login registration exists.
var Enabled = enabledPlatform

// Supported reports whether launch at login is implemented on this platform.
func Supported() bool {
	return true
}

// CommandLine returns the quoted command line used by launch-at-login entries.
func CommandLine(exe string) string {
	return `"` + strings.ReplaceAll(exe, `"`, `\"`) + `" ` + ArgAutoStart
}

// DesktopEntry returns the XDG autostart .desktop file content.
func DesktopEntry(exe string) string {
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=Lan Mouse\n" +
		"Comment=Mouse and keyboard sharing\n" +
		"Exec=" + CommandLine(exe) + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

// LaunchAgentPlist returns the macOS launchd agent property list content.
func LaunchAgentPlist(exe string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.lanmouse.app</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + xmlEscape(exe) + `</string>
		<string>` + ArgAutoStart + `</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}
