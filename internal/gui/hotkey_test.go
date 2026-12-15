package gui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	dc "github.com/lan-mouse/lan-mouse/serverconfig"
)

func TestComboFromShortcut(t *testing.T) {
	got := comboFromShortcut(ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyF9})
	if got != "Control+Alt+F9" {
		t.Fatalf("got %q", got)
	}
}

func TestHotkeyConflicts(t *testing.T) {
	cfg, err := dc.Parse(strings.NewReader(`computers: [host, laptop]
hotkeys:
  - condition: keystroke(Control+Alt+F9)
    actions: [toggleCursor()]
  - condition: keystroke(Control+Alt+F9)
    actions: [notify(hi)]
`))
	if err != nil {
		t.Fatal(err)
	}
	conflicts := hotkeyConflicts(cfg.Hotkeys)
	if len(conflicts) != 1 || conflicts[0] != "keystroke(Control+Alt+F9)" {
		t.Fatalf("conflicts = %v", conflicts)
	}
	rows := analyzeHotkeys(cfg)
	if len(rows) != 2 || !rows[0].Conflict || !rows[1].Conflict {
		t.Fatalf("rows = %#v", rows)
	}
}

func TestAnalyzeHotkeysReportsErrorsAndMissingComputers(t *testing.T) {
	cfg, err := dc.Parse(strings.NewReader(`computers: [host]
hotkeys:
  - condition: keystroke(Bogus+Key)
    actions: [notify(hi)]
  - condition: keystroke(F1)
    actions: [switchToScreen(ghost)]
  - condition: keystroke(F2)
    actions: [notify(hi)]
    enabled: false
`))
	if err != nil {
		t.Fatal(err)
	}
	rows := analyzeHotkeys(cfg)
	if len(rows) != 3 {
		t.Fatalf("rows = %d", len(rows))
	}
	if rows[0].Error == "" {
		t.Fatal("invalid rule should carry an error")
	}
	if !strings.Contains(rows[1].Error, "ghost") {
		t.Fatalf("missing computer error = %q", rows[1].Error)
	}
	if rows[2].Enabled || rows[2].Error != "" {
		t.Fatalf("disabled row = %#v", rows[2])
	}
}

func TestActionFromForm(t *testing.T) {
	cases := []struct {
		kind, param, want string
		wantErr           bool
	}{
		{"switchToScreen", "laptop", "switchToScreen(laptop)", false},
		{"switchInDirection", "left", "switchInDirection(left)", false},
		{"switchInDirection", "sideways", "", true},
		{"lockCursorToScreen", "", "lockCursorToScreen(toggle)", false},
		{"lockCursorToScreen", "on", "lockCursorToScreen(on)", false},
		{"lockCursorToScreen", "maybe", "", true},
		{"toggleCursor", "", "toggleCursor()", false},
		{"switchToPreviousScreen", "", "switchToPreviousScreen()", false},
		{"launch", "notepad.exe", "launch(notepad.exe)", false},
		{"launch", "", "", true},
		{"notify", "hello", "notify(hello)", false},
		{"keystroke", "Control+c", "keystroke(Control+c)", false},
		{"clipboardClear", "", "clipboardClear()", false},
		{"restartServer", "", "restartServer()", false},
	}
	for _, tc := range cases {
		got, err := actionFromForm(tc.kind, tc.param)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%s(%q) expected error, got %q", tc.kind, tc.param, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("%s(%q) = %q, %v; want %q", tc.kind, tc.param, got, err, tc.want)
		}
	}
}
