//go:build darwin

package input

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DarwinBackend uses macOS Quartz event services (through the system python3
// PyObjC bridge when available) and pbpaste/pbcopy for clipboard access.
type DarwinBackend struct {
	mu        sync.Mutex
	entered   atomic.Bool
	suppress  atomic.Bool
	events    chan Event
	clipboard chan uint32
	stop      chan struct{}
	stopOnce  sync.Once
	shapeMu   sync.Mutex
	shape     image.Rectangle
	clipMu    sync.Mutex
	lastClip  string
	hasQuartz atomic.Bool
}

func newDarwinBackend() *DarwinBackend {
	b := &DarwinBackend{
		events: make(chan Event, 512), clipboard: make(chan uint32, 8),
		shape: image.Rect(0, 0, 1920, 1080), stop: make(chan struct{}),
	}
	return b
}

const darwinQuartzHelper = `
import sys, Quartz
def flags_to_mask(f):
    m = 0
    if f & Quartz.kCGEventFlagMaskShift: m |= 0x0001
    if f & Quartz.kCGEventFlagMaskControl: m |= 0x0002
    if f & Quartz.kCGEventFlagMaskAlternate: m |= 0x0004
    if f & Quartz.kCGEventFlagMaskCommand: m |= 0x0010
    return m
`

// quartz runs a python3 PyObjC snippet and returns its stdout.
func quartz(script string) (string, error) {
	cmd := exec.Command("python3", "-c", darwinQuartzHelper+script)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func (b *DarwinBackend) Start() error {
	if _, err := quartz("Quartz.CGMainDisplayID()\nprint('ok')"); err == nil {
		b.hasQuartz.Store(true)
	}
	b.shape = b.queryShape()
	go b.watchClipboard()
	if b.hasQuartz.Load() {
		go b.captureLoop()
	}
	return nil
}

func (b *DarwinBackend) Stop() error {
	b.stopOnce.Do(func() { close(b.stop) })
	return nil
}

func (b *DarwinBackend) queryShape() image.Rectangle {
	out, err := quartz("d = Quartz.CGMainDisplayID()\nprint(int(Quartz.CGDisplayPixelsWide(d)), int(Quartz.CGDisplayPixelsHigh(d)))")
	if err == nil {
		var w, h int
		if _, e := fmt.Sscanf(out, "%d %d", &w, &h); e == nil && w > 0 && h > 0 {
			return image.Rect(0, 0, w, h)
		}
	}
	return image.Rect(0, 0, 1920, 1080)
}

func (b *DarwinBackend) Shape() image.Rectangle { return b.queryShape() }

func (b *DarwinBackend) CursorPos() (int, int) {
	out, err := quartz("p = Quartz.CGEventGetLocation(Quartz.CGEventCreate(None))\nprint(int(p.x), int(p.y))")
	if err != nil {
		return 0, 0
	}
	var x, y int
	_, _ = fmt.Sscanf(out, "%d %d", &x, &y)
	return x, y
}

func (b *DarwinBackend) MoveCursor(x, y int) error {
	_, err := quartz(fmt.Sprintf(
		"ev = Quartz.CGEventCreateMouseEvent(None, Quartz.kCGEventMouseMoved, (%d, %d), Quartz.kCGMouseButtonLeft)\nQuartz.CGEventPost(Quartz.kCGHIDEventTap, ev)\n", x, y))
	return err
}

func (b *DarwinBackend) MoveRelative(dx, dy int) error {
	_, err := quartz(fmt.Sprintf(
		"p = Quartz.CGEventGetLocation(Quartz.CGEventCreate(None))\nev = Quartz.CGEventCreateMouseEvent(None, Quartz.kCGEventMouseMoved, (p.x+%d, p.y+%d), Quartz.kCGMouseButtonLeft)\nQuartz.CGEventPost(Quartz.kCGHIDEventTap, ev)\n", dx, dy))
	return err
}

func (b *DarwinBackend) mouseButtonEvent(btn MouseButton, down bool) error {
	if !b.hasQuartz.Load() {
		return ErrUnsupported
	}
	evTypeDown, evTypeUp, cgBtn := "kCGEventLeftMouseDown", "kCGEventLeftMouseUp", "kCGMouseButtonLeft"
	switch btn {
	case 2:
		evTypeDown, evTypeUp, cgBtn = "kCGEventOtherMouseDown", "kCGEventOtherMouseUp", "kCGMouseButtonCenter"
	case 3:
		evTypeDown, evTypeUp, cgBtn = "kCGEventRightMouseDown", "kCGEventRightMouseUp", "kCGMouseButtonRight"
	}
	evType := evTypeDown
	if !down {
		evType = evTypeUp
	}
	_, err := quartz(fmt.Sprintf(
		"p = Quartz.CGEventGetLocation(Quartz.CGEventCreate(None))\nev = Quartz.CGEventCreateMouseEvent(None, Quartz.%s, (p.x, p.y), Quartz.%s)\nQuartz.CGEventPost(Quartz.kCGHIDEventTap, ev)\n", evType, cgBtn))
	return err
}

func (b *DarwinBackend) MouseDown(btn MouseButton) error { return b.mouseButtonEvent(btn, true) }
func (b *DarwinBackend) MouseUp(btn MouseButton) error   { return b.mouseButtonEvent(btn, false) }

func (b *DarwinBackend) Wheel(dx, dy int) error {
	if !b.hasQuartz.Load() {
		return ErrUnsupported
	}
	// Protocol wheel units are 120 per notch; CGEvent uses 1 line per notch.
	_, err := quartz(fmt.Sprintf(
		"ev = Quartz.CGEventCreateScrollWheelEvent(None, Quartz.kCGScrollEventUnitLine, 2, %d, %d)\nQuartz.CGEventPost(Quartz.kCGHIDEventTap, ev)\n", dy/120, dx/120))
	return err
}

func (b *DarwinBackend) SynthesizeKey(ev KeyEvent) error {
	if !b.hasQuartz.Load() {
		return ErrUnsupported
	}
	code, ok := keyIDToMacKeyCode(ev.KeyID)
	if !ok {
		return ErrUnsupported
	}
	down := "True"
	if ev.KeyUp {
		down = "False"
	}
	_, err := quartz(fmt.Sprintf(
		"ev = Quartz.CGEventCreateKeyboardEvent(None, %d, %s)\nQuartz.CGEventSetFlags(ev, %d)\nQuartz.CGEventPost(Quartz.kCGHIDEventTap, ev)\n",
		code, down, macFlagsForMask(ev.Mask)))
	return err
}

func macFlagsForMask(mask uint16) uint64 {
	var f uint64
	if mask&0x0001 != 0 {
		f |= 1 << 17
	} // kCGEventFlagMaskShift
	if mask&0x0002 != 0 {
		f |= 1 << 18
	} // kCGEventFlagMaskControl
	if mask&0x0004 != 0 {
		f |= 1 << 19
	} // kCGEventFlagMaskAlternate
	if mask&0x0010 != 0 {
		f |= 1 << 20
	} // kCGEventFlagMaskCommand
	return f
}

func (b *DarwinBackend) ReleaseAllKeys() error   { return nil }
func (b *DarwinBackend) ActiveModifiers() uint16 { return 0 }
func (b *DarwinBackend) ToggleMask() uint16      { return 0 }
func (b *DarwinBackend) Clipboard(format uint32) ([]byte, error) {
	if format != FormatText {
		return nil, ErrUnsupported
	}
	return exec.Command("pbpaste").Output()
}
func (b *DarwinBackend) SetClipboard(format uint32, data []byte) error {
	if format != FormatText {
		return ErrUnsupported
	}
	cmd := exec.Command("pbcopy")
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}

const darwinReadFilesScript = `set out to ""
try
  set fs to (the clipboard as alias list)
  repeat with f in fs
    set out to out & (POSIX path of f) & linefeed
  end repeat
on error
  try
    set f to (the clipboard as alias)
    set out to (POSIX path of f) & linefeed
  end try
end try
return out`

const darwinWriteFilesScript = `on run argv
  set out to {}
  repeat with p in argv
    set end of out to (POSIX file (p as text)) as alias
  end repeat
  set the clipboard to out
end run`

func parseDarwinFileList(out []byte) []string {
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

func (b *DarwinBackend) ClipboardFiles() ([]string, error) {
	out, err := exec.Command("osascript", "-e", darwinReadFilesScript).Output()
	if err != nil {
		return nil, nil
	}
	return parseDarwinFileList(out), nil
}

func (b *DarwinBackend) SetClipboardFiles(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	args := append([]string{"-e", darwinWriteFilesScript}, paths...)
	return exec.Command("osascript", args...).Run()
}

func (b *DarwinBackend) clipboardSnapshot() (string, uint32) {
	if files, err := b.ClipboardFiles(); err == nil && len(files) > 0 {
		return "files\x00" + strings.Join(files, "\n"), FormatFiles
	}
	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", FormatText
	}
	return "text\x00" + string(out), FormatText
}

func (b *DarwinBackend) ClipboardChanged() <-chan uint32 { return b.clipboard }
func (b *DarwinBackend) InputEvents() <-chan Event       { return b.events }
func (b *DarwinBackend) Enter(uint16) error              { b.entered.Store(true); return nil }
func (b *DarwinBackend) Leave() error                    { b.entered.Store(false); return nil }
func (b *DarwinBackend) SuppressLocal(v bool)            { b.suppress.Store(v) }

func (b *DarwinBackend) watchClipboard() {
	if sig, _ := b.clipboardSnapshot(); sig != "" {
		sum := sha256.Sum256([]byte(sig))
		b.clipMu.Lock()
		b.lastClip = string(sum[:])
		b.clipMu.Unlock()
	}
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-t.C:
			sig, id := b.clipboardSnapshot()
			if sig == "" {
				continue
			}
			sum := sha256.Sum256([]byte(sig))
			s := string(sum[:])
			b.clipMu.Lock()
			changed := s != b.lastClip
			if changed {
				b.lastClip = s
			}
			b.clipMu.Unlock()
			if changed {
				select {
				case b.clipboard <- id:
				default:
				}
			}
		}
	}
}

const darwinCaptureScript = `
import sys, Quartz

def mask(f):
    m = 0
    if f & Quartz.kCGEventFlagMaskShift: m |= 0x0001
    if f & Quartz.kCGEventFlagMaskControl: m |= 0x0002
    if f & Quartz.kCGEventFlagMaskAlternate: m |= 0x0004
    if f & Quartz.kCGEventFlagMaskCommand: m |= 0x0010
    return m

def cb(proxy, etype, event, refcon):
    if event is None: return event
    try:
        t = Quartz.CGEventGetType(event)
        f = mask(Quartz.CGEventGetFlags(event))
        p = Quartz.CGEventGetLocation(event)
        if t == Quartz.kCGEventKeyDown:
            print("K", Quartz.CGEventGetIntegerValueField(event, Quartz.kCGKeyboardEventKeycode), 0, f)
        elif t == Quartz.kCGEventKeyUp:
            print("K", Quartz.CGEventGetIntegerValueField(event, Quartz.kCGKeyboardEventKeycode), 1, f)
        elif t == Quartz.kCGEventMouseMoved or t == Quartz.kCGEventLeftMouseDragged or t == Quartz.kCGEventRightMouseDragged:
            print("M", int(p.x), int(p.y))
        elif t == Quartz.kCGEventLeftMouseDown: print("B", 1, 0, f)
        elif t == Quartz.kCGEventLeftMouseUp: print("B", 1, 1, f)
        elif t == Quartz.kCGEventRightMouseDown: print("B", 3, 0, f)
        elif t == Quartz.kCGEventRightMouseUp: print("B", 3, 1, f)
        elif t == Quartz.kCGEventOtherMouseDown: print("B", 2, 0, f)
        elif t == Quartz.kCGEventOtherMouseUp: print("B", 2, 1, f)
        elif t == Quartz.kCGEventScrollWheel:
            print("W", Quartz.CGEventGetIntegerValueField(event, Quartz.kCGScrollWheelEventDeltaAxis2), Quartz.CGEventGetIntegerValueField(event, Quartz.kCGScrollWheelEventDeltaAxis1))
        sys.stdout.flush()
    except Exception:
        pass
    return event

tap = Quartz.CGEventTapCreate(Quartz.kCGHIDEventTap, Quartz.kCGHeadInsertEventTap, Quartz.kCGEventTapOptionListenOnly, Quartz.kCGEventMaskForAllEvents, cb, None)
if tap is None:
    sys.exit(1)
src = Quartz.CFMachPortCreate(None)
rl = Quartz.CFMachPortCreateRunLoopSource(None, tap, 0)
Quartz.CFRunLoopAddSource(Quartz.CFRunLoopGetCurrent(), rl, Quartz.kCFRunLoopCommonModes)
Quartz.CGEventTapEnable(tap, True)
Quartz.CFRunLoopRun()
`

func (b *DarwinBackend) captureLoop() {
	cmd := exec.Command("python3", "-c", darwinCaptureScript)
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
	suppress := b.suppress.Load()
	for sc.Scan() {
		sup := b.suppress.Load()
		_ = suppress
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		if !b.entered.Load() {
			continue
		}
		switch fields[0] {
		case "K":
			if len(fields) < 4 {
				continue
			}
			code, _ := strconv.Atoi(fields[1])
			down := fields[2] == "0"
			mask64, _ := strconv.ParseUint(fields[3], 10, 16)
			id, ok := macKeyCodeToKeyID(uint16(code))
			if !ok {
				continue
			}
			kind := EventKeyUp
			if down {
				kind = EventKeyDown
			}
			select {
			case b.events <- Event{Kind: kind, Key: KeyEvent{KeyID: id, Mask: uint16(mask64)}}:
			default:
			}
		case "M":
			if sup {
				continue
			}
			if len(fields) < 3 {
				continue
			}
			x, _ := strconv.Atoi(fields[1])
			y, _ := strconv.Atoi(fields[2])
			select {
			case b.events <- Event{Kind: EventMouseMove, X: x, Y: y}:
			default:
			}
		case "B":
			if len(fields) < 3 {
				continue
			}
			btn, _ := strconv.Atoi(fields[1])
			kind := EventMouseDown
			if fields[2] == "1" {
				kind = EventMouseUp
			}
			select {
			case b.events <- Event{Kind: kind, Button: MouseButton(btn)}:
			default:
			}
		case "W":
			if len(fields) < 3 {
				continue
			}
			dx, _ := strconv.Atoi(fields[1])
			dy, _ := strconv.Atoi(fields[2])
			select {
			case b.events <- Event{Kind: EventWheel, WheelX: dx * 120, WheelY: dy * 120}:
			default:
			}
		}
	}
}

// macKeyCodeToKeyID maps US-layout macOS virtual key codes to protocol KeyIDs.
func macKeyCodeToKeyID(code uint16) (uint32, bool) {
	if v, ok := macKeyCodes[code]; ok {
		return v, true
	}
	return 0, false
}

var macKeyCodes = map[uint16]uint32{
	0: 'a', 1: 's', 2: 'd', 3: 'f', 4: 'h', 5: 'g', 6: 'z', 7: 'x', 8: 'c', 9: 'v',
	11: 'b', 12: 'q', 13: 'w', 14: 'e', 15: 'r', 16: 'y', 17: 't', 18: '1', 19: '2',
	20: '3', 21: '4', 22: '6', 23: '5', 24: '=', 25: '9', 26: '7', 27: '-', 28: '8',
	29: '0', 30: ']', 31: 'o', 32: 'u', 33: '[', 34: 'i', 35: 'p', 36: 0xEF0D, 37: 'l',
	38: 'j', 39: '\'', 40: 'k', 41: ';', 42: '\\', 43: ',', 44: '/', 45: 'n', 46: 'm',
	47: '.', 48: 0xEF09, 49: ' ', 50: '`', 51: 0xEF08, 53: 0xEF1B, 54: 0xEFE7, 55: 0xEFEB,
	56: 0xEFE1, 57: 0xEFE5, 58: 0xEFE9, 59: 0xEFE3, 60: 0xEFE2, 61: 0xEFEA, 62: 0xEFE4,
	96: 0xEFC2, 97: 0xEFC3, 98: 0xEFC4, 99: 0xEFBF, 100: 0xEFC5, 101: 0xEFC6, 103: 0xEFC8,
	105: 0xEFCA, 107: 0xEFCB, 109: 0xEFC7, 111: 0xEFC9, 113: 0xEFCC, 115: 0xEF50, 116: 0xEF55,
	117: 0xEFFF, 119: 0xEF57, 121: 0xEF56, 123: 0xEF51, 124: 0xEF53, 125: 0xEF54, 126: 0xEF52,
}

var macKeyIDToCode = func() map[uint32]uint16 {
	m := map[uint32]uint16{}
	for code, id := range macKeyCodes {
		if _, exists := m[id]; !exists {
			m[id] = code
		}
	}
	return m
}()

func keyIDToMacKeyCode(id uint32) (uint16, bool) {
	if id >= 'A' && id <= 'Z' {
		id += 32
	}
	c, ok := macKeyIDToCode[id]
	return c, ok
}
