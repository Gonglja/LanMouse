package hotkey

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// splitExpr splits "name(args)" into its lower-cased name, raw argument text
// and whether parentheses were present. Bare words return hasCall=false.
func splitExpr(s string) (name, rawArgs string, hasCall bool, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", false, fmt.Errorf("empty expression")
	}
	i := strings.IndexByte(s, '(')
	if i < 0 {
		if strings.ContainsAny(s, " )") {
			return "", "", false, fmt.Errorf("invalid expression %q", s)
		}
		return strings.ToLower(s), "", false, nil
	}
	if !strings.HasSuffix(s, ")") {
		return "", "", false, fmt.Errorf("missing closing parenthesis in %q", s)
	}
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && j != len(s)-1 {
				return "", "", false, fmt.Errorf("unexpected text after %q", s)
			}
		}
	}
	if depth != 0 {
		return "", "", false, fmt.Errorf("unbalanced parentheses in %q", s)
	}
	return strings.ToLower(strings.TrimSpace(s[:i])), s[i+1 : len(s)-1], true, nil
}

// splitArgs splits comma-separated arguments at top level.
func splitArgs(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(s[start:]))
	return out
}

func parseCondition(s string) (Condition, error) {
	name, rawArgs, hasCall, err := splitExpr(s)
	if err != nil {
		return Condition{}, err
	}
	if !hasCall {
		if name == "active" {
			return Condition{Kind: CondActive}, nil
		}
		return Condition{}, fmt.Errorf("unknown condition %q", s)
	}
	args := splitArgs(rawArgs)
	require := func(n int) error {
		if len(args) != n {
			return fmt.Errorf("%s expects %d argument(s), got %d", name, n, len(args))
		}
		return nil
	}
	switch name {
	case "keystroke":
		if err := require(1); err != nil {
			return Condition{}, err
		}
		key, mask, err := parseCombo(args[0])
		if err != nil {
			return Condition{}, err
		}
		return Condition{Kind: CondKeystroke, Key: key, Mask: mask}, nil
	case "mousebutton", "mousepress":
		if err := require(1); err != nil {
			return Condition{}, err
		}
		b, err := parseButtonStrict(args[0])
		if err != nil {
			return Condition{}, err
		}
		return Condition{Kind: CondMouseButton, Button: b}, nil
	case "screen":
		if err := require(1); err != nil {
			return Condition{}, err
		}
		if args[0] == "" {
			return Condition{}, fmt.Errorf("screen needs a computer name")
		}
		return Condition{Kind: CondScreen, Computer: args[0]}, nil
	case "connected":
		if err := require(1); err != nil {
			return Condition{}, err
		}
		if args[0] == "" {
			return Condition{}, fmt.Errorf("connected needs a computer name")
		}
		return Condition{Kind: CondConnected, Computer: args[0]}, nil
	case "connect":
		if err := require(1); err != nil {
			return Condition{}, err
		}
		if args[0] == "" {
			return Condition{}, fmt.Errorf("connect needs a computer name")
		}
		return Condition{Kind: CondConnect, Computer: args[0]}, nil
	case "modifiers":
		if err := require(1); err != nil {
			return Condition{}, err
		}
		mask, err := parseModifiers(args[0])
		if err != nil {
			return Condition{}, err
		}
		return Condition{Kind: CondModifiers, Mask: mask}, nil
	case "and", "or":
		if len(args) < 1 || (len(args) == 1 && args[0] == "") {
			return Condition{}, fmt.Errorf("%s needs at least one condition", name)
		}
		kind := CondAnd
		if name == "or" {
			kind = CondOr
		}
		c := Condition{Kind: kind}
		for _, a := range args {
			sub, err := parseCondition(a)
			if err != nil {
				return Condition{}, err
			}
			c.Args = append(c.Args, sub)
		}
		return c, nil
	case "not":
		if err := require(1); err != nil {
			return Condition{}, err
		}
		sub, err := parseCondition(args[0])
		if err != nil {
			return Condition{}, err
		}
		return Condition{Kind: CondNot, Args: []Condition{sub}}, nil
	}
	return Condition{}, fmt.Errorf("unknown condition %q", name)
}

func parseAction(s string, press, hasRelease bool) (Action, error) {
	name, rawArgs, hasCall, err := splitExpr(s)
	if err != nil {
		return Action{}, err
	}
	if !hasCall {
		return Action{}, fmt.Errorf("unknown action %q", s)
	}
	args := splitArgs(rawArgs)
	noArgs := func() error {
		if len(args) == 1 && args[0] == "" {
			return nil
		}
		return fmt.Errorf("%s takes no arguments", name)
	}
	require := func(n int) error {
		if len(args) != n {
			return fmt.Errorf("%s expects %d argument(s), got %d", name, n, len(args))
		}
		return nil
	}
	a := Action{}
	switch name {
	case "keystroke":
		if err := require(1); err != nil {
			return Action{}, err
		}
		key, mask, err := parseCombo(args[0])
		if err != nil {
			return Action{}, err
		}
		a.Key, a.Mask = key, mask
		if press {
			if hasRelease {
				a.Kind = ActionKeyDown
			} else {
				a.Kind = ActionKeystroke
			}
		} else {
			a.Kind = ActionKeyUp
		}
	case "keydown", "keyup":
		if err := require(1); err != nil {
			return Action{}, err
		}
		key, mask, err := parseCombo(args[0])
		if err != nil {
			return Action{}, err
		}
		a.Key, a.Mask = key, mask
		if name == "keydown" {
			a.Kind = ActionKeyDown
		} else {
			a.Kind = ActionKeyUp
		}
	case "mousebutton":
		if err := require(1); err != nil {
			return Action{}, err
		}
		b, err := parseButtonStrict(args[0])
		if err != nil {
			return Action{}, err
		}
		a.Button = b
		if press {
			if hasRelease {
				a.Kind = ActionMouseDown
			} else {
				a.Kind = ActionMouseButton
			}
		} else {
			a.Kind = ActionMouseUp
		}
	case "mousedown", "mouseup":
		if err := require(1); err != nil {
			return Action{}, err
		}
		b, err := parseButtonStrict(args[0])
		if err != nil {
			return Action{}, err
		}
		a.Button = b
		if name == "mousedown" {
			a.Kind = ActionMouseDown
		} else {
			a.Kind = ActionMouseUp
		}
	case "switchtoscreen":
		if err := require(1); err != nil {
			return Action{}, err
		}
		if args[0] == "" {
			return Action{}, fmt.Errorf("switchToScreen needs a computer name")
		}
		a.Kind = ActionSwitchToComputer
		a.Computer = args[0]
	case "switchindirection":
		if err := require(1); err != nil {
			return Action{}, err
		}
		dir, ok := serverconfig.ParseDirection(args[0])
		if !ok {
			return Action{}, fmt.Errorf("unknown direction %q", args[0])
		}
		a.Kind = ActionSwitchInDirection
		a.Direction = dir
	case "switchtonextscreen":
		if err := noArgs(); err != nil {
			return Action{}, err
		}
		a.Kind = ActionSwitchToNext
	case "switchtopreviousscreen":
		if err := noArgs(); err != nil {
			return Action{}, err
		}
		a.Kind = ActionSwitchToPrevious
	case "lockcursortoscreen":
		a.Kind = ActionLockCursor
		a.LockMode = "toggle"
		if len(args) == 1 && args[0] == "" {
			// toggle by default
		} else if len(args) == 1 {
			mode := strings.ToLower(args[0])
			if mode != "toggle" && mode != "on" && mode != "off" {
				return Action{}, fmt.Errorf("unknown lock mode %q", args[0])
			}
			a.LockMode = mode
		} else {
			return Action{}, fmt.Errorf("%s expects at most one argument", name)
		}
	case "togglecursor":
		if err := noArgs(); err != nil {
			return Action{}, err
		}
		a.Kind = ActionToggleCursor
	case "toggleenabled":
		if err := noArgs(); err != nil {
			return Action{}, err
		}
		a.Kind = ActionToggleEnabled
	case "launch":
		if err := require(1); err != nil {
			return Action{}, err
		}
		if args[0] == "" {
			return Action{}, fmt.Errorf("launch needs a command")
		}
		a.Kind = ActionLaunch
		a.Text = args[0]
	case "notify":
		if err := require(1); err != nil {
			return Action{}, err
		}
		if args[0] == "" {
			return Action{}, fmt.Errorf("notify needs a message")
		}
		a.Kind = ActionNotify
		a.Text = args[0]
	case "clipboardclear":
		if err := noArgs(); err != nil {
			return Action{}, err
		}
		a.Kind = ActionClipboardClear
	case "restartserver":
		if err := noArgs(); err != nil {
			return Action{}, err
		}
		a.Kind = ActionRestartServer
	default:
		return Action{}, fmt.Errorf("unknown action %q", name)
	}
	return a, nil
}

func parseCombo(s string) (uint32, uint16, error) {
	parts := strings.Split(s, "+")
	if len(parts) == 0 || strings.TrimSpace(s) == "" {
		return 0, 0, fmt.Errorf("empty keystroke")
	}
	keyName := strings.TrimSpace(parts[len(parts)-1])
	if keyName == "" {
		return 0, 0, fmt.Errorf("missing key in %q", s)
	}
	var mask uint16
	for _, p := range parts[:len(parts)-1] {
		p = strings.TrimSpace(p)
		bit := input.ModifierBit(p)
		if bit == 0 {
			return 0, 0, fmt.Errorf("unknown modifier %q", p)
		}
		mask |= bit
	}
	id, ok := input.KeyNameToID(keyName)
	if !ok {
		return 0, 0, fmt.Errorf("unknown key %q", keyName)
	}
	return id, mask, nil
}

func parseModifiers(s string) (uint16, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty modifier list")
	}
	var mask uint16
	for _, p := range strings.Split(s, "+") {
		bit := input.ModifierBit(strings.TrimSpace(p))
		if bit == 0 {
			return 0, fmt.Errorf("unknown modifier %q", strings.TrimSpace(p))
		}
		mask |= bit
	}
	return mask, nil
}

func parseButtonStrict(s string) (uint8, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "left":
		return 1, nil
	case "middle":
		return 2, nil
	case "right":
		return 3, nil
	}
	if n, err := strconv.Atoi(s); err == nil && n > 0 && n < 256 {
		return uint8(n), nil
	}
	return 0, fmt.Errorf("unknown mouse button %q", s)
}

func keyNameFromID(id uint32) string {
	if id >= 0x20 && id < 0x7f {
		return strings.ToLower(string(rune(id)))
	}
	return input.KeyIDName(id)
}
