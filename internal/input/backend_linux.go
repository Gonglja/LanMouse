//go:build linux

package input

import (
	"bufio"
	"fmt"
	"image"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// LinuxBackend combines X11 synthetic input (via xdotool), XInput2 event
// capture (via xinput test-xi2) and clipboard tools.
type LinuxBackend struct {
	clipboard *LinuxClipboard
	mu        sync.Mutex
	entered   atomic.Bool
	suppress  atomic.Bool
	events    chan Event
	stop      chan struct{}
	stopOnce  sync.Once
	shapeMu   sync.Mutex
	shape     image.Rectangle

	stateMu        sync.Mutex
	keymap         map[uint16]uint32
	codeMods       map[uint16]uint16
	modMask        uint16
	pos            image.Point
	synthX, synthY int
	heldMods       uint16
	pressed        map[string]bool
}

func newLinuxBackend() *LinuxBackend {
	return &LinuxBackend{
		clipboard: NewLinuxClipboard(), events: make(chan Event, 512), stop: make(chan struct{}),
		shape: image.Rect(0, 0, 1920, 1080), keymap: map[uint16]uint32{}, codeMods: map[uint16]uint16{},
		pressed: map[string]bool{},
	}
}

func (b *LinuxBackend) Start() error {
	b.mu.Lock()
	b.shape = b.queryShape()
	b.mu.Unlock()
	b.loadKeymap()
	b.clipboard.Watch()
	go b.captureLoop()
	return nil
}

func (b *LinuxBackend) Stop() error {
	b.stopOnce.Do(func() {
		close(b.stop)
		if b.clipboard != nil {
			b.clipboard.Stop()
		}
	})
	return nil
}

func (b *LinuxBackend) Shape() image.Rectangle { return b.queryShape() }

func (b *LinuxBackend) queryShape() image.Rectangle {
	out, err := exec.Command("xdotool", "getdisplaygeometry").Output()
	if err != nil {
		return image.Rect(0, 0, 1920, 1080)
	}
	var w, h int
	if _, err := fmt.Sscanf(string(out), "%d %d", &w, &h); err == nil && w > 0 && h > 0 {
		return image.Rect(0, 0, w, h)
	}
	return image.Rect(0, 0, 1920, 1080)
}

func (b *LinuxBackend) CursorPos() (int, int) {
	out, err := exec.Command("xdotool", "getmouselocation", "--shell").Output()
	if err != nil {
		return 0, 0
	}
	var x, y int
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "X=") {
			fmt.Sscanf(line, "X=%d", &x)
		}
		if strings.HasPrefix(line, "Y=") {
			fmt.Sscanf(line, "Y=%d", &y)
		}
	}
	return x, y
}

func (b *LinuxBackend) MoveCursor(x, y int) error {
	return exec.Command("xdotool", "mousemove", fmt.Sprint(x), fmt.Sprint(y)).Run()
}
func (b *LinuxBackend) MoveRelative(dx, dy int) error {
	return exec.Command("xdotool", "mousemove_relative", "--", fmt.Sprint(dx), fmt.Sprint(dy)).Run()
}
func (b *LinuxBackend) MouseDown(btn MouseButton) error {
	return exec.Command("xdotool", "mousedown", fmt.Sprint(btn)).Run()
}
func (b *LinuxBackend) MouseUp(btn MouseButton) error {
	return exec.Command("xdotool", "mouseup", fmt.Sprint(btn)).Run()
}

func (b *LinuxBackend) Wheel(dx, dy int) error {
	clicks := func(v int) int {
		n := v / 120
		if n == 0 && v != 0 {
			if v > 0 {
				n = 1
			} else {
				n = -1
			}
		}
		return n
	}
	click := func(button int, n int) {
		for i := 0; i < n; i++ {
			_ = exec.Command("xdotool", "click", fmt.Sprint(button)).Run()
		}
	}
	if n := clicks(dy); n > 0 {
		click(4, n)
	} else if n < 0 {
		click(5, -n)
	}
	if n := clicks(dx); n > 0 {
		click(7, n)
	} else if n < 0 {
		click(6, -n)
	}
	return nil
}

func (b *LinuxBackend) syncModifiers(mask uint16) {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	mods := []struct {
		bit  uint16
		name string
	}{{0x0001, "Shift_L"}, {0x0002, "Control_L"}, {0x0004, "Alt_L"}, {0x0010, "Super_L"}}
	want := mask & (0x0001 | 0x0002 | 0x0004 | 0x0010)
	for _, m := range mods {
		if want&m.bit != 0 && b.heldMods&m.bit == 0 {
			_ = exec.Command("xdotool", "keydown", m.name).Run()
			b.heldMods |= m.bit
		}
	}
	for _, m := range mods {
		if want&m.bit == 0 && b.heldMods&m.bit != 0 {
			_ = exec.Command("xdotool", "keyup", m.name).Run()
			b.heldMods &^= m.bit
		}
	}
}

func (b *LinuxBackend) SynthesizeKey(ev KeyEvent) error {
	name, ok := keysymForID(ev.KeyID)
	if !ok {
		return ErrUnsupported
	}
	b.syncModifiers(ev.Mask)
	action := "keydown"
	if ev.KeyUp {
		action = "keyup"
	}
	if err := exec.Command("xdotool", action, name).Run(); err != nil {
		return err
	}
	b.stateMu.Lock()
	if ev.KeyUp {
		delete(b.pressed, name)
	} else {
		b.pressed[name] = true
	}
	b.stateMu.Unlock()
	return nil
}

func (b *LinuxBackend) ReleaseAllKeys() error {
	b.stateMu.Lock()
	pressed := make([]string, 0, len(b.pressed))
	for n := range b.pressed {
		pressed = append(pressed, n)
	}
	b.pressed = map[string]bool{}
	mods := b.heldMods
	b.heldMods = 0
	b.stateMu.Unlock()
	for _, n := range pressed {
		_ = exec.Command("xdotool", "keyup", n).Run()
	}
	for bit, n := range map[uint16]string{0x0001: "Shift_L", 0x0002: "Control_L", 0x0004: "Alt_L", 0x0010: "Super_L"} {
		if mods&bit != 0 {
			_ = exec.Command("xdotool", "keyup", n).Run()
		}
	}
	return nil
}

func (b *LinuxBackend) ActiveModifiers() uint16 {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	return b.modMask | b.heldMods
}
func (b *LinuxBackend) ToggleMask() uint16                      { return 0 }
func (b *LinuxBackend) Clipboard(format uint32) ([]byte, error) { return b.clipboard.Clipboard(format) }
func (b *LinuxBackend) SetClipboard(format uint32, data []byte) error {
	return b.clipboard.SetClipboard(format, data)
}
func (b *LinuxBackend) ClipboardChanged() <-chan uint32 { return b.clipboard.ClipboardChanged() }
func (b *LinuxBackend) InputEvents() <-chan Event       { return b.events }
func (b *LinuxBackend) Enter(uint16) error              { b.entered.Store(true); return nil }
func (b *LinuxBackend) Leave() error                    { b.entered.Store(false); return nil }

// SuppressLocal tracks the suppressed state. X11 does not allow a plain client
// to block physical input without an active pointer/keyboard grab, so hardware
// events continue to reach local applications while a remote peer is active.
func (b *LinuxBackend) SuppressLocal(v bool) { b.suppress.Store(v) }

// loadKeymap builds keycode -> KeyID and keycode -> modifier maps from xmodmap.
func (b *LinuxBackend) loadKeymap() {
	out, err := exec.Command("xmodmap", "-pke").Output()
	if err != nil {
		return
	}
	keymap := map[uint16]uint32{}
	codeMods := map[uint16]uint16{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[0] != "keycode" {
			continue
		}
		code64, err := strconv.ParseUint(fields[1], 10, 16)
		if err != nil {
			continue
		}
		code := uint16(code64)
		eq := 0
		for i, f := range fields {
			if f == "=" {
				eq = i
				break
			}
		}
		if eq == 0 || eq+1 >= len(fields) {
			continue
		}
		for _, name := range fields[eq+1:] {
			if name == "Shift_L" || name == "Shift_R" {
				codeMods[code] |= 0x0001
			}
			if name == "Control_L" || name == "Control_R" {
				codeMods[code] |= 0x0002
			}
			if name == "Alt_L" || name == "Alt_R" || name == "Meta_L" || name == "Meta_R" {
				codeMods[code] |= 0x0004
			}
			if name == "Super_L" || name == "Super_R" {
				codeMods[code] |= 0x0010
			}
			if name == "Caps_Lock" {
				codeMods[code] |= 0x1000
			}
			if name == "Num_Lock" {
				codeMods[code] |= 0x2000
			}
		}
		if ks, ok := keysymNameToValue(fields[eq+1]); ok {
			if id, ok := keysymToKeyID(ks); ok {
				keymap[code] = id
			}
		}
	}
	b.stateMu.Lock()
	b.keymap = keymap
	b.codeMods = codeMods
	b.shape = b.queryShape()
	r := b.shape
	b.pos = image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
	b.stateMu.Unlock()
}

// captureLoop parses "xinput test-xi2 --root" output for raw key, button and
// motion events and translates them into backend events.
func (b *LinuxBackend) captureLoop() {
	cmd := exec.Command("xinput", "test-xi2", "--root")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	go func() { <-b.stop; _ = cmd.Process.Kill() }()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 4096), 1024*1024)
	eventType := ""
	var detail int
	var vals []float64
	flush := func() {
		b.handleRawEvent(eventType, detail, vals)
		detail = 0
		vals = nil
	}
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "EVENT type") {
			if eventType != "" {
				flush()
			}
			eventType = trimmed
			continue
		}
		if strings.HasPrefix(trimmed, "detail:") {
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(trimmed, "detail:")))
			detail = n
			continue
		}
		if strings.Contains(trimmed, "value:") || (strings.Contains(trimmed, ":") && (strings.HasPrefix(trimmed, "0:") || strings.HasPrefix(trimmed, "1:"))) {
			parts := strings.SplitN(trimmed, ":", 2)
			if f, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); err == nil {
				vals = append(vals, f)
			}
		}
	}
	flush()
}

func (b *LinuxBackend) handleRawEvent(eventType string, detail int, vals []float64) {
	switch {
	case strings.Contains(eventType, "RawKeyPress"), strings.Contains(eventType, "RawKeyRelease"):
		if detail <= 0 {
			return
		}
		code := uint16(detail)
		up := strings.Contains(eventType, "Release")
		b.stateMu.Lock()
		mod := b.codeMods[code]
		if !up && mod != 0 {
			b.modMask |= mod
		}
		mods := b.modMask
		if up && mod != 0 {
			b.modMask &^= mod
		}
		keyID, ok := b.keymap[code]
		b.stateMu.Unlock()
		if !ok {
			return
		}
		if !b.entered.Load() {
			return
		}
		ev := Event{Kind: EventKeyDown, Key: KeyEvent{KeyID: keyID, Mask: mods}}
		if up {
			ev.Kind = EventKeyUp
		}
		select {
		case b.events <- ev:
		default:
		}
	case strings.Contains(eventType, "RawButtonPress"), strings.Contains(eventType, "RawButtonRelease"):
		if !b.entered.Load() {
			return
		}
		press := strings.Contains(eventType, "Press")
		switch detail {
		case 4, 5, 6, 7:
			if !press {
				return
			}
			ev := Event{Kind: EventWheel}
			switch detail {
			case 4:
				ev.WheelY = 120
			case 5:
				ev.WheelY = -120
			case 6:
				ev.WheelX = -120
			case 7:
				ev.WheelX = 120
			}
			select {
			case b.events <- ev:
			default:
			}
		case 1, 2, 3:
			kind := EventMouseDown
			if !press {
				kind = EventMouseUp
			}
			select {
			case b.events <- Event{Kind: kind, Button: MouseButton(detail)}:
			default:
			}
		}
	case strings.Contains(eventType, "RawMotion"):
		if !b.entered.Load() {
			return
		}
		var dx, dy int
		if len(vals) >= 2 {
			dx, dy = int(vals[0]+0.5), int(vals[1]+0.5)
		}
		if dx == 0 && dy == 0 {
			return
		}
		b.stateMu.Lock()
		if b.suppress.Load() {
			b.synthX += dx
			b.synthY += dy
			ev := Event{Kind: EventMouseMove, X: b.synthX, Y: b.synthY}
			b.stateMu.Unlock()
			select {
			case b.events <- ev:
			default:
			}
			return
		}
		b.pos.X += dx
		b.pos.Y += dy
		r := b.Shape()
		if b.pos.X < r.Min.X {
			b.pos.X = r.Min.X
		}
		if b.pos.X >= r.Max.X {
			b.pos.X = r.Max.X - 1
		}
		if b.pos.Y < r.Min.Y {
			b.pos.Y = r.Min.Y
		}
		if b.pos.Y >= r.Max.Y {
			b.pos.Y = r.Max.Y - 1
		}
		ev := Event{Kind: EventMouseMove, X: b.pos.X, Y: b.pos.Y}
		b.stateMu.Unlock()
		select {
		case b.events <- ev:
		default:
		}
	}
}

func keysymForID(id uint32) (string, bool) {
	if id >= 0x20 && id < 0x7f {
		return keysymNameForChar(byte(id)), true
	}
	if id >= 0xEFBE && id <= 0xEFE0 {
		return fmt.Sprintf("F%d", id-0xEFBE+1), true
	}
	if id >= 0xEFB0 && id <= 0xEFB9 {
		return fmt.Sprintf("KP_%d", id-0xEFB0), true
	}
	if id >= 0xEFAA && id <= 0xEFAF {
		names := []string{"KP_Multiply", "KP_Add", "KP_Separator", "KP_Subtract", "KP_Decimal", "KP_Divide"}
		return names[id-0xEFAA], true
	}
	switch id {
	case 0xEF08:
		return "BackSpace", true
	case 0xEF09:
		return "Tab", true
	case 0xEF0D:
		return "Return", true
	case 0xEF13:
		return "Pause", true
	case 0xEF14:
		return "Scroll_Lock", true
	case 0xEF1B:
		return "Escape", true
	case 0xEF50:
		return "Home", true
	case 0xEF51:
		return "Left", true
	case 0xEF52:
		return "Up", true
	case 0xEF53:
		return "Right", true
	case 0xEF54:
		return "Down", true
	case 0xEF55:
		return "Prior", true
	case 0xEF56:
		return "Next", true
	case 0xEF57:
		return "End", true
	case 0xEF61:
		return "Print", true
	case 0xEF63:
		return "Insert", true
	case 0xEF67:
		return "Menu", true
	case 0xEFFF:
		return "Delete", true
	case 0xEF7E:
		return "ISO_Level3_Shift", true
	case 0xEF7F:
		return "Num_Lock", true
	case 0xEF8D:
		return "KP_Enter", true
	case 0xEFE1:
		return "Shift_L", true
	case 0xEFE2:
		return "Shift_R", true
	case 0xEFE3:
		return "Control_L", true
	case 0xEFE4:
		return "Control_R", true
	case 0xEFE5:
		return "Caps_Lock", true
	case 0xEFE7:
		return "Meta_L", true
	case 0xEFE8:
		return "Meta_R", true
	case 0xEFE9:
		return "Alt_L", true
	case 0xEFEA:
		return "Alt_R", true
	case 0xEFEB:
		return "Super_L", true
	case 0xEFEC:
		return "Super_R", true
	}
	return "", false
}

func keysymNameForChar(c byte) string {
	if c >= 'A' && c <= 'Z' {
		c += 32
	}
	if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
		return string(c)
	}
	switch c {
	case ' ':
		return "space"
	case '!':
		return "exclam"
	case '"':
		return "quotedbl"
	case '#':
		return "numbersign"
	case '$':
		return "dollar"
	case '%':
		return "percent"
	case '&':
		return "ampersand"
	case '\'':
		return "apostrophe"
	case '(':
		return "parenleft"
	case ')':
		return "parenright"
	case '*':
		return "asterisk"
	case '+':
		return "plus"
	case ',':
		return "comma"
	case '-':
		return "minus"
	case '.':
		return "period"
	case '/':
		return "slash"
	case ':':
		return "colon"
	case ';':
		return "semicolon"
	case '<':
		return "less"
	case '=':
		return "equal"
	case '>':
		return "greater"
	case '?':
		return "question"
	case '@':
		return "at"
	case '[':
		return "bracketleft"
	case '\\':
		return "backslash"
	case ']':
		return "bracketright"
	case '^':
		return "asciicircum"
	case '_':
		return "underscore"
	case '`':
		return "grave"
	case '{':
		return "braceleft"
	case '|':
		return "bar"
	case '}':
		return "braceright"
	case '~':
		return "asciitilde"
	}
	return ""
}

func keysymNameToValue(name string) (uint32, bool) {
	if len(name) == 1 {
		c := name[0]
		if c >= 'a' && c <= 'z' {
			return uint32(c), true
		}
		if c >= 'A' && c <= 'Z' {
			return uint32(c + 32), true
		}
		return uint32(c), true
	}
	// xmodmap prints names like XF86AudioMute; map the important X11 keysyms.
	table := map[string]uint32{
		"BackSpace": 0xFF08, "Tab": 0xFF09, "Return": 0xFF0D, "Escape": 0xFF1B,
		"Home": 0xFF50, "Left": 0xFF51, "Up": 0xFF52, "Right": 0xFF53, "Down": 0xFF54,
		"Prior": 0xFF55, "Next": 0xFF56, "End": 0xFF57, "Insert": 0xFF63, "Delete": 0xFFFF,
		"Shift_L": 0xFFE1, "Shift_R": 0xFFE2, "Control_L": 0xFFE3, "Control_R": 0xFFE4,
		"Caps_Lock": 0xFFE5, "Meta_L": 0xFFE7, "Meta_R": 0xFFE8, "Alt_L": 0xFFE9,
		"Alt_R": 0xFFEA, "Super_L": 0xFFEB, "Super_R": 0xFFEC, "Num_Lock": 0xFF7F,
		"Scroll_Lock": 0xFF14, "Pause": 0xFF13, "Print": 0xFF61, "Menu": 0xFF67,
		"space": 0x20, "exclam": 0x21, "quotedbl": 0x22, "numbersign": 0x23,
		"dollar": 0x24, "percent": 0x25, "ampersand": 0x26, "apostrophe": 0x27,
		"parenleft": 0x28, "parenright": 0x29, "asterisk": 0x2A, "plus": 0x2B,
		"comma": 0x2C, "minus": 0x2D, "period": 0x2E, "slash": 0x2F,
		"semicolon": 0x3B, "colon": 0x3A, "equal": 0x3D, "less": 0x3C, "greater": 0x3E,
		"question": 0x3F, "at": 0x40, "bracketleft": 0x5B, "backslash": 0x5C,
		"bracketright": 0x5D, "asciicircum": 0x5E, "underscore": 0x5F, "grave": 0x60,
		"braceleft": 0x7B, "bar": 0x7C, "braceright": 0x7D, "asciitilde": 0x7E,
	}
	if v, ok := table[name]; ok {
		return v, true
	}
	if len(name) >= 2 && (name[0] == 'F' || name[0] == 'f') {
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 35 {
			return uint32(0xFFBE + n - 1), true
		}
	}
	if strings.HasPrefix(name, "KP_") && len(name) == 4 && name[3] >= '0' && name[3] <= '9' {
		return uint32(0xFFB0 + int(name[3]-'0')), true
	}
	return 0, false
}

func keysymToKeyID(ks uint32) (uint32, bool) {
	if ks >= 0x20 && ks < 0x7f {
		if ks >= 'A' && ks <= 'Z' {
			return ks + 0x20, true
		}
		return ks, true
	}
	if ks >= 0xFF00 {
		return ks - 0x1000, true
	}
	return 0, false
}
