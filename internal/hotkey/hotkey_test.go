package hotkey

import (
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func TestParseKeystrokeRule(t *testing.T) {
	rules := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(Control+Alt+f)", Actions: []string{"switchToScreen(laptop)"}}})
	if len(rules) != 1 { t.Fatal("rule count") }
	key, mask, ok := input.ParseKeystroke("Control+Alt+f")
	if !ok || !rules[0].MatchKey(key, mask) { t.Fatal("condition did not match") }
	if len(rules[0].Press) != 1 || rules[0].Press[0].Kind != ActionSwitchToComputer || rules[0].Press[0].Computer != "laptop" { t.Fatalf("action = %#v", rules[0].Press) }
}

func TestMouseAndLockRules(t *testing.T) {
	rules := ParseRules([]serverconfig.Hotkey{{Condition: "mousebutton(4)", Actions: []string{"switchInDirection(right)"}, Release: []string{"lockCursorToScreen(off)"}}})
	if !rules[0].MatchMouse(4) { t.Fatal("mouse condition") }
	if rules[0].Press[0].Direction != serverconfig.Right { t.Fatal("direction") }
	if rules[0].Release[0].LockMode != "off" { t.Fatal("release action") }
}

func TestInvalidActionIgnored(t *testing.T) {
	rules := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(F1)", Actions: []string{"notAnAction()"}}})
	if len(rules[0].Press) != 0 { t.Fatal("invalid action accepted") }
}

func TestKeystrokeReleaseIsKeyUp(t *testing.T) {
	rules := ParseRules([]serverconfig.Hotkey{{Condition: "keystroke(Control+Alt+f)", Actions: []string{"keystroke(Control+f)"}, Release: []string{"keystroke(Control+f)"}}})
	if len(rules[0].Release) != 1 || rules[0].Release[0].Kind != ActionKeyUp {
		t.Fatalf("release action should be KeyUp, got %#v", rules[0].Release)
	}
	if rules[0].Press[0].Kind != ActionKeyDown {
		t.Fatalf("press action should be KeyDown, got %#v", rules[0].Press)
	}
}
