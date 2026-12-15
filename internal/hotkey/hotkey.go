// Package hotkey implements input-filter rules for hotkeys.
package hotkey

import (
	"strconv"
	"strings"

	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// ActionKind identifies a supported hotkey action.
type ActionKind int

const (
	ActionKeystroke ActionKind = iota
	ActionKeyDown
	ActionKeyUp
	ActionMouseButton
	ActionMouseDown
	ActionMouseUp
	ActionSwitchToComputer
	ActionSwitchInDirection
	ActionSwitchToNext
	ActionLockCursor
	ActionRestartServer
)

// Action is one parsed action.
type Action struct {
	Kind ActionKind
	Key uint32
	Mask uint16
	Button uint8
	Computer string
	Direction serverconfig.Direction
	LockMode string
}

// Condition is one parsed trigger condition.
type Condition struct {
	Kind int
	Key uint32
	Mask uint16
	Button uint8
	Computer string
}

// Rule maps a condition to press and release actions.
type Rule struct {
	Condition Condition
	Press []Action
	Release []Action
}

// ParseRules converts server-config hotkeys into executable rules.
func ParseRules(hotkeys []serverconfig.Hotkey) []Rule {
	out := make([]Rule, 0, len(hotkeys))
	for _, h := range hotkeys {
		r := Rule{Condition: parseCondition(h.Condition)}
		for _, a := range h.Actions { if action, ok := parseAction(a, true); ok { r.Press = append(r.Press, action) } }
		for _, a := range h.Release { if action, ok := parseAction(a, false); ok { r.Release = append(r.Release, action) } }
		out = append(out, r)
	}
	return out
}

func splitCall(s string) (string, []string) {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '('); i >= 0 && strings.HasSuffix(s, ")") {
		args := strings.Split(s[i+1:len(s)-1], ",")
		for i := range args { args[i] = strings.TrimSpace(args[i]) }
		return strings.ToLower(strings.TrimSpace(s[:i])), args
	}
	return strings.ToLower(s), nil
}

func parseCondition(s string) Condition {
	name, args := splitCall(s)
	c := Condition{}
	switch name {
	case "keystroke":
		if len(args) > 0 { c.Key, c.Mask, _ = input.ParseKeystroke(args[0]) }; c.Kind = 0
	case "mousebutton":
		if len(args) > 0 { c.Button = parseButton(args[0]) }; c.Kind = 1
	case "connect":
		if len(args) > 0 { c.Computer = args[0] }; c.Kind = 2
	}
	return c
}

func parseAction(s string, press bool) (Action, bool) {
	name, args := splitCall(s)
	a := Action{}
	switch name {
	case "keystroke":
		if len(args) > 0 { a.Key, a.Mask, _ = input.ParseKeystroke(args[0]) }
		if press { a.Kind = ActionKeyDown } else { a.Kind = ActionKeyUp }
	case "keydown":
		if len(args) > 0 { a.Key, a.Mask, _ = input.ParseKeystroke(args[0]) }; a.Kind = ActionKeyDown
	case "keyup":
		if len(args) > 0 { a.Key, a.Mask, _ = input.ParseKeystroke(args[0]) }; a.Kind = ActionKeyUp
	case "mousebutton":
		if len(args) > 0 { a.Button = parseButton(args[0]) }
		if press { a.Kind = ActionMouseDown } else { a.Kind = ActionMouseUp }
	case "mousedown":
		if len(args) > 0 { a.Button = parseButton(args[0]) }; a.Kind = ActionMouseDown
	case "mouseup":
		if len(args) > 0 { a.Button = parseButton(args[0]) }; a.Kind = ActionMouseUp
	case "switchtoscreen":
		a.Kind = ActionSwitchToComputer; if len(args) > 0 { a.Computer = args[0] }
	case "switchindirection":
		a.Kind = ActionSwitchInDirection; if len(args) > 0 { a.Direction, _ = serverconfig.ParseDirection(args[0]) }
	case "switchtonextscreen":
		a.Kind = ActionSwitchToNext
	case "lockcursortoscreen":
		a.Kind = ActionLockCursor; a.LockMode = "toggle"; if len(args) > 0 { a.LockMode = strings.ToLower(args[0]) }
	case "restartserver":
		a.Kind = ActionRestartServer
	default:
		return a, false
	}
	return a, true
}

func parseButton(s string) uint8 {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s { case "left": return 1; case "middle": return 2; case "right": return 3 }
	if n, err := strconv.Atoi(s); err == nil && n > 0 && n < 256 { return uint8(n) }
	return 1
}

// Match reports whether a keyboard event triggers a condition.
func (r Rule) MatchKey(key uint32, mask uint16) bool {
	return r.Condition.Kind == 0 && r.Condition.Key == key && (mask&r.Condition.Mask) == r.Condition.Mask
}

// MatchMouse reports whether a mouse press triggers a condition.
func (r Rule) MatchMouse(button uint8) bool { return r.Condition.Kind == 1 && r.Condition.Button == button }
