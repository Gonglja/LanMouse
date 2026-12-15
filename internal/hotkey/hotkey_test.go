package hotkey

import (
	"strings"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func TestParseKeystrokeRule(t *testing.T) {
	rules, errs := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(Control+Alt+f)", Actions: []string{"switchToScreen(laptop)"}}})
	if len(errs) != 0 || len(rules) != 1 {
		t.Fatalf("rules=%d errs=%v", len(rules), errs)
	}
	key, mask, ok := input.ParseKeystroke("Control+Alt+f")
	if !ok || !rules[0].MatchEvent(Event{Kind: EventKeyDown, Key: key, Mask: mask}, Env{}) {
		t.Fatal("condition did not match")
	}
	if len(rules[0].Press) != 1 || rules[0].Press[0].Kind != ActionSwitchToComputer || rules[0].Press[0].Computer != "laptop" {
		t.Fatalf("action = %#v", rules[0].Press)
	}
}

func TestMouseAndLockRules(t *testing.T) {
	rules, errs := ParseRules([]serverconfig.Hotkey{{Condition: "mousebutton(4)", Actions: []string{"switchInDirection(right)"}, Release: []string{"lockCursorToScreen(off)"}}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if !rules[0].MatchEvent(Event{Kind: EventMouseDown, Button: 4}, Env{}) {
		t.Fatal("mouse condition")
	}
	if rules[0].Press[0].Direction != serverconfig.Right {
		t.Fatal("direction")
	}
	if rules[0].Release[0].LockMode != "off" {
		t.Fatal("release action")
	}
}

func TestParseRulesReportsInvalidAndSkips(t *testing.T) {
	rules, errs := ParseRules([]serverconfig.Hotkey{
		{Condition: "keystroke(Control+Alt+F9)", Actions: []string{"toggleCursor()"}},
		{Condition: "keystroke(Bogus+Key)", Actions: []string{"notify(x)"}},
		{Condition: "and(active, screen(laptop))", Actions: []string{"switchToScreen(laptop)"}},
		{Condition: "keystroke(F1)", Actions: []string{"bogusAction()"}},
	})
	if len(rules) != 2 || len(errs) != 2 {
		t.Fatalf("rules=%d errs=%v", len(rules), errs)
	}
	if rules[0].Press[0].Kind != ActionToggleCursor {
		t.Fatal("toggleCursor")
	}
	if rules[1].Condition.Kind != CondAnd || len(rules[1].Condition.Args) != 2 {
		t.Fatal("bool condition")
	}
	if !strings.Contains(errs[0].Error(), "hotkey 2:") || !strings.Contains(errs[1].Error(), "hotkey 4:") {
		t.Fatalf("errors lack rule numbers: %v", errs)
	}
}

func TestKeystrokeWithoutReleaseIsFullStroke(t *testing.T) {
	rules, errs := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(F1)", Actions: []string{"keystroke(Control+f)"}}})
	if len(errs) != 0 || len(rules) != 1 || rules[0].Press[0].Kind != ActionKeystroke {
		t.Fatalf("%v %#v", errs, rules)
	}
}

func TestKeystrokeReleaseIsKeyUp(t *testing.T) {
	rules, _ := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(Control+Alt+f)", Actions: []string{"keystroke(Control+f)"}, Release: []string{"keystroke(Control+f)"}}})
	if len(rules[0].Release) != 1 || rules[0].Release[0].Kind != ActionKeyUp {
		t.Fatalf("release action should be KeyUp, got %#v", rules[0].Release)
	}
	if rules[0].Press[0].Kind != ActionKeyDown {
		t.Fatalf("press action should be KeyDown, got %#v", rules[0].Press)
	}
}

func TestDisabledRuleSkipped(t *testing.T) {
	off := false
	rules, errs := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(F1)", Actions: []string{"notify(hi)"}, Enabled: &off}})
	if len(errs) != 0 || len(rules) != 0 {
		t.Fatalf("disabled rule compiled: %v %v", rules, errs)
	}
}

func TestConditionMatch(t *testing.T) {
	r, err := Compile(serverconfig.Hotkey{Condition: "and(active, screen(laptop))", Actions: []string{"switchToScreen(laptop)"}})
	if err != nil {
		t.Fatal(err)
	}
	env := Env{Active: true, ActiveComputer: "laptop", Connected: func(string) bool { return true }}
	if !r.MatchEvent(Event{Kind: EventConnect, Computer: "x"}, env) {
		t.Fatal("active+screen should match non-key events too")
	}
	env.Active = false
	if r.MatchEvent(Event{}, env) {
		t.Fatal("inactive should not match")
	}
}

func TestConnectAndModifiersConditions(t *testing.T) {
	c, err := parseCondition("and(connected(laptop), modifiers(Control+Alt), not(active))")
	if err != nil {
		t.Fatal(err)
	}
	r := Rule{Condition: c, Press: []Action{{Kind: ActionNotify, Text: "x"}}}
	env := Env{Active: false, Modifiers: 0x0002 | 0x0004, Connected: func(n string) bool { return n == "laptop" }}
	if !r.MatchEvent(Event{Kind: EventKeyDown}, env) {
		t.Fatal("state condition should match")
	}
	env.Modifiers = 0x0002
	if r.MatchEvent(Event{Kind: EventKeyDown}, env) {
		t.Fatal("modifiers must match exactly")
	}
	cr, err := parseCondition("connect(laptop)")
	if err != nil {
		t.Fatal(err)
	}
	rr := Rule{Condition: cr, Press: []Action{{Kind: ActionNotify, Text: "x"}}}
	if !rr.MatchEvent(Event{Kind: EventConnect, Computer: "laptop"}, Env{}) {
		t.Fatal("connect condition")
	}
	if rr.MatchEvent(Event{Kind: EventConnect, Computer: "other"}, Env{}) {
		t.Fatal("connect mismatch")
	}
}

func TestAllNewActionsParse(t *testing.T) {
	h := serverconfig.Hotkey{
		Condition: "keystroke(F9)",
		Actions:   []string{"switchToPreviousScreen()", "toggleEnabled()", "launch(notepad.exe)", "notify(hello world)", "clipboardClear()", "restartServer()"},
		Release:   []string{"toggleCursor()"},
	}
	r, err := Compile(h)
	if err != nil {
		t.Fatal(err)
	}
	want := []ActionKind{ActionSwitchToPrevious, ActionToggleEnabled, ActionLaunch, ActionNotify, ActionClipboardClear, ActionRestartServer}
	for i, k := range want {
		if r.Press[i].Kind != k {
			t.Fatalf("action %d = %v want %v", i, r.Press[i].Kind, k)
		}
	}
	if r.Press[2].Text != "notepad.exe" || r.Press[3].Text != "hello world" {
		t.Fatalf("text args: %#v", r.Press)
	}
	if r.Release[0].Kind != ActionToggleCursor {
		t.Fatalf("release = %#v", r.Release)
	}
}

func TestActionFormattingRoundTrip(t *testing.T) {
	h := serverconfig.Hotkey{
		Condition: "mousepress(middle)",
		Actions:   []string{"switchToNextScreen()", "launch(notepad.exe)"},
		Release:   []string{"lockCursorToScreen(off)"},
	}
	r, err := Compile(h)
	if err != nil {
		t.Fatal(err)
	}
	want := "mousebutton(middle)=switchToNextScreen(),launch(notepad.exe);lockCursorToScreen(off)"
	if got := FormatRule(r); got != want {
		t.Fatalf("format=%q want %q", got, want)
	}
	_, again, err := CompileLine(FormatRule(r))
	if err != nil {
		t.Fatal(err)
	}
	if FormatRule(again) != want {
		t.Fatalf("roundtrip=%q", FormatRule(again))
	}
}

func TestCompileLineRejectsBadSyntax(t *testing.T) {
	if _, _, err := CompileLine("keystroke(Bogus+Key)=notify(x)"); err == nil {
		t.Fatal("expected error")
	}
	if _, _, err := CompileLine("keystroke(F1)="); err == nil {
		t.Fatal("expected missing action error")
	}
}

func TestTriggerKey(t *testing.T) {
	r, err := Compile(serverconfig.Hotkey{Condition: "and(active, keystroke(Control+Alt+F9))", Actions: []string{"notify(x)"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := TriggerKey(r); got != "keystroke(Control+Alt+F9)" {
		t.Fatalf("trigger=%q", got)
	}
}
