// Package hotkey implements input-filter rules for hotkeys.
package hotkey

import (
	"fmt"
	"strings"

	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// CondKind identifies a condition node in the boolean condition AST.
type CondKind int

// Condition kinds.
const (
	CondKeystroke CondKind = iota
	CondMouseButton
	CondActive
	CondScreen
	CondConnected
	CondModifiers
	CondConnect
	CondAnd
	CondOr
	CondNot
)

// ActionKind identifies a supported hotkey action.
type ActionKind int

// Action kinds.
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
	ActionSwitchToPrevious
	ActionLockCursor
	ActionToggleCursor
	ActionToggleEnabled
	ActionLaunch
	ActionNotify
	ActionClipboardClear
	ActionRestartServer
)

// Action is one parsed action.
type Action struct {
	Kind      ActionKind
	Key       uint32
	Mask      uint16
	Button    uint8
	Computer  string
	Direction serverconfig.Direction
	LockMode  string
	// Text holds the command for launch or the message for notify.
	Text string
}

// Condition is one parsed trigger condition.
type Condition struct {
	Kind     CondKind
	Key      uint32
	Mask     uint16
	Button   uint8
	Computer string
	Args     []Condition
}

// Rule maps a condition to press and release actions.
type Rule struct {
	Condition Condition
	Press     []Action
	Release   []Action
	Enabled   bool
}

// EventKind identifies an input or connection event tested against rules.
type EventKind int

// Event kinds.
const (
	EventKeyDown EventKind = iota
	EventKeyUp
	EventMouseDown
	EventMouseUp
	EventConnect
)

// Event is one candidate trigger event.
type Event struct {
	Kind     EventKind
	Key      uint32
	Mask     uint16
	Button   uint8
	Computer string
}

// Env supplies state used to evaluate state conditions.
type Env struct {
	Active         bool
	ActiveComputer string
	Modifiers      uint16
	Connected      func(name string) bool
}

// Compile validates and converts a server-config hotkey into an executable rule.
func Compile(h serverconfig.Hotkey) (Rule, error) {
	cond, err := parseCondition(h.Condition)
	if err != nil {
		return Rule{}, err
	}
	hasRelease := len(h.Release) > 0
	r := Rule{Condition: cond, Enabled: h.IsEnabled()}
	for _, raw := range h.Actions {
		a, err := parseAction(raw, true, hasRelease)
		if err != nil {
			return Rule{}, err
		}
		r.Press = append(r.Press, a)
	}
	for _, raw := range h.Release {
		a, err := parseAction(raw, false, hasRelease)
		if err != nil {
			return Rule{}, err
		}
		r.Release = append(r.Release, a)
	}
	if len(r.Press) == 0 {
		return Rule{}, fmt.Errorf("hotkey needs at least one action")
	}
	return r, nil
}

// ParseRules compiles all enabled rules. Invalid rules are skipped and their
// errors returned with a 1-based rule number; disabled rules are validated but
// not included in the result.
func ParseRules(hotkeys []serverconfig.Hotkey) ([]Rule, []error) {
	out := make([]Rule, 0, len(hotkeys))
	var errs []error
	for i, h := range hotkeys {
		r, err := Compile(h)
		if err != nil {
			errs = append(errs, fmt.Errorf("hotkey %d: %w", i+1, err))
			continue
		}
		if !r.Enabled {
			continue
		}
		out = append(out, r)
	}
	return out, errs
}

// CompileLine parses one "condition=actions;release" line and compiles it.
func CompileLine(line string) (serverconfig.Hotkey, Rule, error) {
	h, err := serverconfig.ParseHotkeyRule(line)
	if err != nil {
		return serverconfig.Hotkey{}, Rule{}, err
	}
	r, err := Compile(h)
	if err != nil {
		return serverconfig.Hotkey{}, Rule{}, err
	}
	return h, r, nil
}

// MatchEvent reports whether the rule condition matches the event in env.
func (r Rule) MatchEvent(ev Event, env Env) bool {
	return matchCondition(r.Condition, ev, env)
}

func matchCondition(c Condition, ev Event, env Env) bool {
	switch c.Kind {
	case CondKeystroke:
		return ev.Kind == EventKeyDown && ev.Key == c.Key && (ev.Mask&c.Mask) == c.Mask
	case CondMouseButton:
		return ev.Kind == EventMouseDown && ev.Button == c.Button
	case CondActive:
		return env.Active
	case CondScreen:
		return env.ActiveComputer != "" && strings.EqualFold(env.ActiveComputer, c.Computer)
	case CondConnected:
		if env.Connected == nil {
			return false
		}
		return env.Connected(c.Computer)
	case CondModifiers:
		return env.Modifiers == c.Mask
	case CondConnect:
		return ev.Kind == EventConnect && (c.Computer == "" || strings.EqualFold(ev.Computer, c.Computer))
	case CondAnd:
		for _, a := range c.Args {
			if !matchCondition(a, ev, env) {
				return false
			}
		}
		return true
	case CondOr:
		for _, a := range c.Args {
			if matchCondition(a, ev, env) {
				return true
			}
		}
		return false
	case CondNot:
		return len(c.Args) == 1 && !matchCondition(c.Args[0], ev, env)
	}
	return false
}

// FormatCondition renders a condition in canonical rule syntax.
func FormatCondition(c Condition) string {
	switch c.Kind {
	case CondKeystroke:
		return "keystroke(" + formatKeystroke(c.Key, c.Mask) + ")"
	case CondMouseButton:
		return "mousebutton(" + formatButton(c.Button) + ")"
	case CondActive:
		return "active"
	case CondScreen:
		return "screen(" + c.Computer + ")"
	case CondConnected:
		return "connected(" + c.Computer + ")"
	case CondModifiers:
		return "modifiers(" + formatModifiers(c.Mask) + ")"
	case CondConnect:
		return "connect(" + c.Computer + ")"
	case CondAnd, CondOr:
		name := "and"
		if c.Kind == CondOr {
			name = "or"
		}
		args := make([]string, len(c.Args))
		for i, a := range c.Args {
			args[i] = FormatCondition(a)
		}
		return name + "(" + strings.Join(args, ", ") + ")"
	case CondNot:
		if len(c.Args) == 1 {
			return "not(" + FormatCondition(c.Args[0]) + ")"
		}
		return "not()"
	}
	return ""
}

// FormatAction renders an action in canonical rule syntax.
func FormatAction(a Action) string {
	switch a.Kind {
	case ActionKeystroke, ActionKeyDown, ActionKeyUp:
		name := "keystroke"
		if a.Kind == ActionKeyDown {
			name = "keydown"
		} else if a.Kind == ActionKeyUp {
			name = "keyup"
		}
		return name + "(" + formatKeystroke(a.Key, a.Mask) + ")"
	case ActionMouseButton, ActionMouseDown, ActionMouseUp:
		name := "mousebutton"
		if a.Kind == ActionMouseDown {
			name = "mousedown"
		} else if a.Kind == ActionMouseUp {
			name = "mouseup"
		}
		return name + "(" + formatButton(a.Button) + ")"
	case ActionSwitchToComputer:
		return "switchToScreen(" + a.Computer + ")"
	case ActionSwitchInDirection:
		return "switchInDirection(" + a.Direction.Name() + ")"
	case ActionSwitchToNext:
		return "switchToNextScreen()"
	case ActionSwitchToPrevious:
		return "switchToPreviousScreen()"
	case ActionLockCursor:
		mode := a.LockMode
		if mode == "" {
			mode = "toggle"
		}
		return "lockCursorToScreen(" + mode + ")"
	case ActionToggleCursor:
		return "toggleCursor()"
	case ActionToggleEnabled:
		return "toggleEnabled()"
	case ActionLaunch:
		return "launch(" + a.Text + ")"
	case ActionNotify:
		return "notify(" + a.Text + ")"
	case ActionClipboardClear:
		return "clipboardClear()"
	case ActionRestartServer:
		return "restartServer()"
	}
	return ""
}

// FormatRule renders a rule as "condition=actions;release".
func FormatRule(r Rule) string {
	out := FormatCondition(r.Condition) + "="
	acts := make([]string, len(r.Press))
	for i, a := range r.Press {
		acts[i] = FormatAction(a)
	}
	out += strings.Join(acts, ",")
	if len(r.Release) > 0 {
		rel := make([]string, len(r.Release))
		for i, a := range r.Release {
			rel[i] = FormatAction(a)
		}
		out += ";" + strings.Join(rel, ",")
	}
	return out
}

// RuleSummary returns a short human-readable summary of the rule.
func RuleSummary(r Rule) string {
	acts := make([]string, len(r.Press))
	for i, a := range r.Press {
		acts[i] = FormatAction(a)
	}
	return FormatCondition(r.Condition) + " → " + strings.Join(acts, ", ")
}

// TriggerKey returns the canonical trigger event expression of the rule for
// conflict detection, or "" when the condition has no input/connect trigger.
func TriggerKey(r Rule) string { return triggerKey(r.Condition) }

func triggerKey(c Condition) string {
	switch c.Kind {
	case CondKeystroke, CondMouseButton, CondConnect:
		return FormatCondition(c)
	case CondAnd, CondOr:
		for _, a := range c.Args {
			if k := triggerKey(a); k != "" {
				return k
			}
		}
	}
	return ""
}

func formatKeystroke(key uint32, mask uint16) string {
	var parts []string
	if mask&0x0002 != 0 {
		parts = append(parts, "Control")
	}
	if mask&0x0004 != 0 {
		parts = append(parts, "Alt")
	}
	if mask&0x0001 != 0 {
		parts = append(parts, "Shift")
	}
	if mask&0x0008 != 0 {
		parts = append(parts, "Meta")
	}
	if mask&0x0010 != 0 {
		parts = append(parts, "Super")
	}
	if mask&0x0020 != 0 {
		parts = append(parts, "AltGr")
	}
	parts = append(parts, keyNameFromID(key))
	return strings.Join(parts, "+")
}

func formatModifiers(mask uint16) string {
	var parts []string
	if mask&0x0002 != 0 {
		parts = append(parts, "Control")
	}
	if mask&0x0004 != 0 {
		parts = append(parts, "Alt")
	}
	if mask&0x0001 != 0 {
		parts = append(parts, "Shift")
	}
	if mask&0x0008 != 0 {
		parts = append(parts, "Meta")
	}
	if mask&0x0010 != 0 {
		parts = append(parts, "Super")
	}
	if mask&0x0020 != 0 {
		parts = append(parts, "AltGr")
	}
	return strings.Join(parts, "+")
}

func formatButton(b uint8) string {
	switch b {
	case 1:
		return "left"
	case 2:
		return "middle"
	case 3:
		return "right"
	}
	return fmt.Sprintf("%d", b)
}
