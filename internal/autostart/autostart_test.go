package autostart

import (
	"strings"
	"testing"
)

func TestCommandLineQuotesExecutable(t *testing.T) {
	got := CommandLine(`C:\Program Files\Lan Mouse\lan-mouse-gui.exe`)
	want := `"C:\Program Files\Lan Mouse\lan-mouse-gui.exe" --autostart`
	if got != want {
		t.Fatalf("CommandLine = %q, want %q", got, want)
	}
}

func TestDesktopEntry(t *testing.T) {
	entry := DesktopEntry("/usr/bin/lan-mouse-gui")
	for _, want := range []string{
		"[Desktop Entry]",
		"Type=Application",
		`Exec="/usr/bin/lan-mouse-gui" --autostart`,
		"Terminal=false",
	} {
		if !strings.Contains(entry, want) {
			t.Errorf("DesktopEntry missing %q:\n%s", want, entry)
		}
	}
}

func TestLaunchAgentPlist(t *testing.T) {
	plist := LaunchAgentPlist("/Applications/Lan Mouse.app/Contents/MacOS/lan-mouse-gui")
	for _, want := range []string{
		"<key>Label</key>",
		"<string>com.lanmouse.app</string>",
		"<string>/Applications/Lan Mouse.app/Contents/MacOS/lan-mouse-gui</string>",
		"<string>--autostart</string>",
		"<key>RunAtLoad</key>",
		"<true/>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("LaunchAgentPlist missing %q:\n%s", want, plist)
		}
	}
}

func TestLaunchAgentPlistEscapesXML(t *testing.T) {
	plist := LaunchAgentPlist(`/tmp/a&b<c>.app`)
	if strings.Contains(plist, "a&b<c>") {
		t.Fatalf("plist did not escape executable path:\n%s", plist)
	}
	if !strings.Contains(plist, "a&amp;b&lt;c&gt;.app") {
		t.Fatalf("plist missing escaped path:\n%s", plist)
	}
}
