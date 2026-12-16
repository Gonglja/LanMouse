package input

import (
	"fmt"
	"strconv"
	"strings"
)

// KeyNameToID maps keystroke names to protocol KeyIDs.
func KeyNameToID(name string) (uint32, bool) {
	if len(name) == 1 {
		r := name[0]
		if r >= 'A' && r <= 'Z' {
			r += 32
		}
		if r >= 0x20 && r < 0x7f {
			return uint32(r), true
		}
	}
	switch strings.ToLower(name) {
	case "space":
		return 0x20, true
	case "backspace":
		return 0xEF08, true
	case "tab":
		return 0xEF09, true
	case "return", "enter":
		return 0xEF0D, true
	case "escape", "esc":
		return 0xEF1B, true
	case "home":
		return 0xEF50, true
	case "left":
		return 0xEF51, true
	case "up":
		return 0xEF52, true
	case "right":
		return 0xEF53, true
	case "down":
		return 0xEF54, true
	case "pageup":
		return 0xEF55, true
	case "pagedown":
		return 0xEF56, true
	case "end":
		return 0xEF57, true
	case "insert":
		return 0xEF63, true
	case "delete":
		return 0xEFFF, true
	case "shift_l", "shift":
		return 0xEFE1, true
	case "shift_r":
		return 0xEFE2, true
	case "control_l", "ctrl":
		return 0xEFE3, true
	case "control_r":
		return 0xEFE4, true
	case "capslock":
		return 0xEFE5, true
	case "meta_l":
		return 0xEFE7, true
	case "meta_r":
		return 0xEFE8, true
	case "alt_l", "alt":
		return 0xEFE9, true
	case "alt_r":
		return 0xEFEA, true
	case "super_l", "super":
		return 0xEFEB, true
	case "super_r":
		return 0xEFEC, true
	case "numlock":
		return 0xEF7F, true
	case "scrolllock":
		return 0xEF14, true
	case "pause":
		return 0xEF13, true
	case "print":
		return 0xEF61, true
	case "menu":
		return 0xEF67, true
	case "comma":
		return 0x2c, true
	case "period":
		return 0x2e, true
	case "slash":
		return 0x2f, true
	case "semicolon":
		return 0x3b, true
	case "apostrophe":
		return 0x27, true
	case "grave":
		return 0x60, true
	case "minus":
		return 0x2d, true
	case "equal":
		return 0x3d, true
	case "bracketl":
		return 0x5b, true
	case "bracketr":
		return 0x5d, true
	case "backslash":
		return 0x5c, true
	}
	if len(name) >= 2 && (name[0] == 'F' || name[0] == 'f') {
		n, err := strconv.Atoi(name[1:])
		if err == nil && n >= 1 && n <= 35 {
			return 0xEFBE + uint32(n-1), true
		}
	}
	return 0, false
}

// ModifierBit returns the protocol modifier mask for a named modifier.
func ModifierBit(name string) uint16 {
	switch strings.ToLower(name) {
	case "shift":
		return 0x0001
	case "control", "ctrl":
		return 0x0002
	case "alt":
		return 0x0004
	case "meta":
		return 0x0008
	case "super":
		return 0x0010
	case "altgr":
		return 0x0020
	}
	return 0
}

// ParseKeystroke parses "Ctrl+Alt+f" into a key and mask.
func ParseKeystroke(s string) (uint32, uint16, bool) {
	parts := strings.Split(s, "+")
	if len(parts) == 0 {
		return 0, 0, false
	}
	key := parts[len(parts)-1]
	var mask uint16
	for _, p := range parts[:len(parts)-1] {
		mask |= ModifierBit(p)
	}
	id, ok := KeyNameToID(key)
	return id, mask, ok
}

// KeyIDName returns a human-readable key name.
func KeyIDName(id uint32) string {
	if id >= 0x20 && id < 0x7f {
		return string(rune(id))
	}
	if id >= 0xEFBE && id <= 0xEFE0 {
		return fmt.Sprintf("F%d", id-0xEFBE+1)
	}
	switch id {
	case 0xEF08:
		return "BackSpace"
	case 0xEF09:
		return "Tab"
	case 0xEF0D:
		return "Return"
	case 0xEF1B:
		return "Escape"
	case 0xEF50:
		return "Home"
	case 0xEF51:
		return "Left"
	case 0xEF52:
		return "Up"
	case 0xEF53:
		return "Right"
	case 0xEF54:
		return "Down"
	case 0xEFE1:
		return "Shift_L"
	case 0xEFE3:
		return "Control_L"
	case 0xEFE9:
		return "Alt_L"
	}
	return fmt.Sprintf("0x%04X", id)
}
