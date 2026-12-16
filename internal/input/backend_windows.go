//go:build windows

package input

import (
	"encoding/binary"
	"fmt"
	"image"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	procGetCursorPos               = user32.NewProc("GetCursorPos")
	procSetCursorPos               = user32.NewProc("SetCursorPos")
	procSendInput                  = user32.NewProc("SendInput")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
)

const (
	inputMouse           = 0
	inputKeyboard        = 1
	keyEventKeyUp        = 0x0002
	mouseEventMove       = 0x0001
	mouseEventAbsolute   = 0x8000
	mouseEventLeftDown   = 0x0002
	mouseEventLeftUp     = 0x0004
	mouseEventRightDown  = 0x0008
	mouseEventRightUp    = 0x0010
	mouseEventMiddleDown = 0x0020
	mouseEventMiddleUp   = 0x0040
	mouseEventWheel      = 0x0800
	mouseEventHWheel     = 0x1000
	cfUnicodeText        = 13
	cfHDrop              = 15
	gmemMoveable         = 0x0002
)

type point struct{ X, Y int32 }
type mouseInput struct {
	DX, DY    int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}
type keyInput struct {
	Vk, Scan  uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// winInput mirrors Win32 INPUT: a type tag followed by a union sized by its
// largest member (MOUSEINPUT). The mouse member defines the union alignment and
// size, so the struct matches sizeof(INPUT) on both 32- and 64-bit Windows.
type winInput struct {
	Type  uint32
	Mouse mouseInput
}

// WindowsBackend implements input.Backend using Win32 APIs.
type WindowsBackend struct {
	events    chan Event
	clipboard chan uint32
	mu        sync.Mutex
	entered   atomic.Bool
	stop      chan struct{}
	stopOnce  sync.Once
	lastSeq   uint32
	heldMu    sync.Mutex
	heldMods  uint16
	pressed   map[uint16]bool
	// suppress is set while remote input controls this desktop (swallow local input).
	suppress atomic.Bool
	// capture is set on a server while the cursor is on a secondary computer:
	// local motion is swallowed, recentred and reported as relative deltas.
	capture atomic.Bool
	// hook state for relative mouse capture (guarded by hookMu).
	hookMu       sync.Mutex
	captureState captureTracker
	// modifier state observed from the low-level keyboard hook (hookMu).
	modMask uint16
	// injector runs all synthetic input on a dedicated OS thread whose desktop
	// follows the active input desktop (Default or Winlogon secure desktop).
	injector *desktopInjector
	// Optional SYSTEM helper process for injecting into the secure desktop.
	helperMu      sync.Mutex
	helper        *inputHelperClient
	helperNextTry time.Time
}

// newWindowsBackend creates the Windows input backend.
func newWindowsBackend() *WindowsBackend {
	return &WindowsBackend{events: make(chan Event, 512), clipboard: make(chan uint32, 16), stop: make(chan struct{}), pressed: map[uint16]bool{}, injector: newDesktopInjector()}
}

func (b *WindowsBackend) Start() error {
	if err := b.installHooks(); err != nil {
		return err
	}
	go b.pollClipboard()
	return nil
}
func (b *WindowsBackend) Stop() error {
	b.stopOnce.Do(func() {
		_ = b.ReleaseAllKeys()
		close(b.stop)
		b.stopHookThread()
		b.closeInputHelper()
		b.injector.close()
	})
	return nil
}
func (b *WindowsBackend) Shape() image.Rectangle {
	w, _, _ := procGetSystemMetrics.Call(0)
	h, _, _ := procGetSystemMetrics.Call(1)
	return image.Rect(0, 0, int(w), int(h))
}
func (b *WindowsBackend) CursorPos() (int, int) {
	if h := b.inputHelper(); h != nil {
		if x, y, err := h.cursorPos(); err == nil {
			return x, y
		}
		b.dropInputHelper(h)
	}
	var p point
	_ = b.injector.do(func() error {
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		return nil
	})
	return int(p.X), int(p.Y)
}

// absoluteMouseInput builds a SendInput absolute mouse move for pixel (x, y)
// inside shape. Absolute SendInput coordinates are normalised to 0..65535 over
// the primary screen (MOUSEEVENTF_VIRTUALDESK is not set). Moving with
// SendInput rather than SetCursorPos generates a real mouse-move input event,
// so a cursor hidden by Windows (hide-while-typing, touch/pen input, or an
// application) becomes visible again and WM_MOUSEMOVE / WM_SETCURSOR fire.
func absoluteMouseInput(x, y int, shape image.Rectangle) winInput {
	in := winInput{Type: inputMouse}
	in.Mouse.Flags = mouseEventMove | mouseEventAbsolute
	in.Mouse.DX = absoluteMouseAxis(x, shape.Min.X, shape.Dx())
	in.Mouse.DY = absoluteMouseAxis(y, shape.Min.Y, shape.Dy())
	return in
}

func absoluteMouseAxis(v, min, span int) int32 {
	if span <= 1 {
		return 0
	}
	r := v - min
	if r < 0 {
		r = 0
	} else if r > span-1 {
		r = span - 1
	}
	return int32((r*65535 + (span-1)/2) / (span - 1))
}

func sendAbsoluteMouse(in winInput) error {
	r, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if r == 0 {
		return e
	}
	return nil
}

func (b *WindowsBackend) MoveCursor(x, y int) error {
	if h := b.inputHelper(); h != nil {
		if err := h.setCursor(x, y); err == nil {
			return nil
		}
		b.dropInputHelper(h)
	}
	in := absoluteMouseInput(x, y, b.Shape())
	return b.injector.do(func() error {
		return sendAbsoluteMouse(in)
	})
}

func (b *WindowsBackend) sendMouse(flags, data uint32) error {
	if h := b.inputHelper(); h != nil {
		if err := h.sendMouse(flags, data); err == nil {
			return nil
		}
		b.dropInputHelper(h)
	}
	return b.injector.do(func() error {
		in := winInput{Type: inputMouse}
		in.Mouse.Flags = flags
		in.Mouse.MouseData = data
		r, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		if r == 0 {
			return e
		}
		return nil
	})
}
func (b *WindowsBackend) MoveRelative(dx, dy int) error {
	if h := b.inputHelper(); h != nil {
		if err := h.moveRelative(dx, dy); err == nil {
			return nil
		}
		b.dropInputHelper(h)
	}
	return b.injector.do(func() error {
		in := winInput{Type: inputMouse}
		in.Mouse.Flags = mouseEventMove
		in.Mouse.DX, in.Mouse.DY = int32(dx), int32(dy)
		r, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		if r == 0 {
			return e
		}
		return nil
	})
}
func (b *WindowsBackend) MouseDown(btn MouseButton) error {
	switch btn {
	case 1:
		return b.sendMouse(mouseEventLeftDown, 0)
	case 2:
		return b.sendMouse(mouseEventMiddleDown, 0)
	case 3:
		return b.sendMouse(mouseEventRightDown, 0)
	}
	return fmt.Errorf("unsupported mouse button %d", btn)
}
func (b *WindowsBackend) MouseUp(btn MouseButton) error {
	switch btn {
	case 1:
		return b.sendMouse(mouseEventLeftUp, 0)
	case 2:
		return b.sendMouse(mouseEventMiddleUp, 0)
	case 3:
		return b.sendMouse(mouseEventRightUp, 0)
	}
	return fmt.Errorf("unsupported mouse button %d", btn)
}
func (b *WindowsBackend) Wheel(dx, dy int) error {
	// Protocol wheel deltas use Windows units of 120 per notch.
	if dy != 0 {
		_ = b.sendMouse(mouseEventWheel, uint32(int32(dy)))
	}
	if dx != 0 {
		_ = b.sendMouse(mouseEventHWheel, uint32(int32(dx)))
	}
	return nil
}

func (b *WindowsBackend) keyInput(vk, scan uint16, up bool) error {
	if h := b.inputHelper(); h != nil {
		if err := h.sendKey(vk, scan, up); err == nil {
			return nil
		}
		b.dropInputHelper(h)
	}
	return b.injector.do(func() error {
		in := winInput{Type: inputKeyboard}
		k := (*keyInput)(unsafe.Pointer(&in.Mouse))
		k.Vk, k.Scan = vk, scan
		if up {
			k.Flags = keyEventKeyUp
		}
		r, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		if r == 0 {
			return e
		}
		return nil
	})
}

const (
	modShift = 0x0001
	modCtrl  = 0x0002
	modAlt   = 0x0004
	modMeta  = 0x0010
	modAltGr = 0x0020
)

func (b *WindowsBackend) syncModifiers(mask uint16) {
	b.heldMu.Lock()
	defer b.heldMu.Unlock()
	// Press modifiers required by the event first.
	want := mask & (modShift | modCtrl | modAlt | modMeta)
	for bit, vk := range map[uint16]uint16{modShift: 0xA0, modCtrl: 0xA2, modAlt: 0xA4, modMeta: 0x5B} {
		if want&bit != 0 && b.heldMods&bit == 0 {
			_ = b.keyInput(vk, 0, false)
			b.heldMods |= bit
		}
	}
	// Release modifiers that are no longer held.
	for bit, vk := range map[uint16]uint16{modShift: 0xA0, modCtrl: 0xA2, modAlt: 0xA4, modMeta: 0x5B} {
		if want&bit == 0 && b.heldMods&bit != 0 {
			_ = b.keyInput(vk, 0, true)
			b.heldMods &^= bit
		}
	}
}

func (b *WindowsBackend) SynthesizeKey(ev KeyEvent) error {
	vk, scan := keyIDToVK(ev.KeyID)
	if vk == 0 {
		return nil
	}
	b.syncModifiers(ev.Mask)
	up := ev.KeyUp
	if err := b.keyInput(vk, scan, up); err != nil {
		return err
	}
	b.heldMu.Lock()
	if up {
		delete(b.pressed, vk)
	} else {
		b.pressed[vk] = true
	}
	b.heldMu.Unlock()
	return nil
}

func (b *WindowsBackend) ReleaseAllKeys() error {
	b.heldMu.Lock()
	pressed := make([]uint16, 0, len(b.pressed))
	for vk := range b.pressed {
		pressed = append(pressed, vk)
	}
	mods := b.heldMods
	b.pressed = map[uint16]bool{}
	b.heldMods = 0
	b.heldMu.Unlock()
	var first error
	for _, vk := range pressed {
		if err := b.keyInput(vk, 0, true); err != nil && first == nil {
			first = err
		}
	}
	for bit, vk := range map[uint16]uint16{modShift: 0xA0, modCtrl: 0xA2, modAlt: 0xA4, modMeta: 0x5B} {
		if mods&bit != 0 {
			if err := b.keyInput(vk, 0, true); err != nil && first == nil {
				first = err
			}
		}
	}
	return first
}

func (b *WindowsBackend) ActiveModifiers() uint16 {
	b.heldMu.Lock()
	defer b.heldMu.Unlock()
	return b.heldMods
}
func (b *WindowsBackend) ToggleMask() uint16 { return 0 }

func (b *WindowsBackend) openClipboard() error {
	var last error
	for i := 0; i < 10; i++ {
		if r, _, e := procOpenClipboard.Call(0); r != 0 {
			return nil
		} else {
			last = e
		}
		time.Sleep(10 * time.Millisecond)
	}
	if last == nil {
		last = fmt.Errorf("OpenClipboard failed")
	}
	return last
}

func (b *WindowsBackend) Clipboard(format uint32) ([]byte, error) {
	if format != FormatText {
		return nil, ErrUnsupported
	}
	if r, _, _ := procIsClipboardFormatAvailable.Call(cfUnicodeText); r == 0 {
		return nil, nil
	}
	if err := b.openClipboard(); err != nil {
		return nil, err
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return nil, nil
	}
	size, _, _ := procGlobalSize.Call(h)
	if size == 0 {
		return nil, nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil, fmt.Errorf("GlobalLock failed")
	}
	defer procGlobalUnlock.Call(h)
	// GlobalSize returns the full allocation in bytes; UTF16ToString stops at
	// the terminator, so there is no artificial character limit.
	n := int(size / 2)
	if n <= 0 {
		return nil, nil
	}
	text := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), n))
	return []byte(text), nil
}
func (b *WindowsBackend) SetClipboard(format uint32, data []byte) error {
	if format != FormatText {
		return ErrUnsupported
	}
	utf16 := syscall.StringToUTF16(string(data))
	size := len(utf16) * 2
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(size))
	if h == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("GlobalLock failed")
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(utf16))
	copy(dst, utf16)
	procGlobalUnlock.Call(h)
	if err := b.openClipboard(); err != nil {
		procGlobalFree.Call(h)
		return err
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	if r, _, e := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		// Ownership stays with us when SetClipboardData fails.
		procGlobalFree.Call(h)
		return e
	}
	return nil
}

// encodeHDrop builds a CF_HDROP payload (DROPFILES header + UTF-16 path list).
func encodeHDrop(paths []string) []byte {
	var body []uint16
	for _, p := range paths {
		if p == "" {
			continue
		}
		body = append(body, syscall.StringToUTF16(p)...)
	}
	if len(body) == 0 {
		return nil
	}
	body = append(body, 0) // double NUL terminator
	out := make([]byte, 20+len(body)*2)
	binary.LittleEndian.PutUint32(out[0:4], 20)  // pFiles
	binary.LittleEndian.PutUint32(out[16:20], 1) // fWide
	for i, v := range body {
		binary.LittleEndian.PutUint16(out[20+i*2:], v)
	}
	return out
}

// decodeHDrop parses a CF_HDROP payload into a file path list.
func decodeHDrop(buf []byte) ([]string, error) {
	if len(buf) < 20 {
		return nil, fmt.Errorf("short CF_HDROP payload")
	}
	off := int(binary.LittleEndian.Uint32(buf[0:4]))
	wide := binary.LittleEndian.Uint32(buf[16:20])
	if wide == 0 {
		return nil, fmt.Errorf("ANSI CF_HDROP unsupported")
	}
	if off < 20 || off >= len(buf) {
		return nil, fmt.Errorf("invalid CF_HDROP offset")
	}
	var out []string
	for off+2 <= len(buf) {
		start := off
		for off+2 <= len(buf) {
			ch := binary.LittleEndian.Uint16(buf[off:])
			if ch == 0 {
				break
			}
			off += 2
		}
		if off == start {
			break // empty string terminates the list
		}
		u := make([]uint16, 0, (off-start)/2)
		for i := start; i < off; i += 2 {
			u = append(u, binary.LittleEndian.Uint16(buf[i:]))
		}
		out = append(out, syscall.UTF16ToString(u))
		if off+2 > len(buf) {
			break
		}
		off += 2 // skip NUL
	}
	return out, nil
}

func (b *WindowsBackend) ClipboardFiles() ([]string, error) {
	if r, _, _ := procIsClipboardFormatAvailable.Call(cfHDrop); r == 0 {
		return nil, nil
	}
	if err := b.openClipboard(); err != nil {
		return nil, err
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfHDrop)
	if h == 0 {
		return nil, nil
	}
	size, _, _ := procGlobalSize.Call(h)
	if size == 0 {
		return nil, nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil, fmt.Errorf("GlobalLock failed")
	}
	defer procGlobalUnlock.Call(h)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(p)), int(size))
	paths, err := decodeHDrop(buf)
	if err != nil {
		return nil, err
	}
	return paths, nil
}

func (b *WindowsBackend) SetClipboardFiles(paths []string) error {
	data := encodeHDrop(paths)
	if len(data) == 0 {
		return nil
	}
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("GlobalLock failed")
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(data)), data)
	procGlobalUnlock.Call(h)
	if err := b.openClipboard(); err != nil {
		procGlobalFree.Call(h)
		return err
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	if r, _, e := procSetClipboardData.Call(cfHDrop, h); r == 0 {
		procGlobalFree.Call(h)
		return e
	}
	return nil
}

func (b *WindowsBackend) ClipboardChanged() <-chan uint32 { return b.clipboard }
func (b *WindowsBackend) InputEvents() <-chan Event       { return b.events }
func (b *WindowsBackend) Enter(uint16) error              { b.entered.Store(true); return nil }
func (b *WindowsBackend) Leave() error                    { b.entered.Store(false); return nil }

func (b *WindowsBackend) pollClipboard() {
	if seq, _, _ := procGetClipboardSequenceNumber.Call(); seq != 0 {
		b.lastSeq = uint32(seq)
	}
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-t.C:
			seq, _, _ := procGetClipboardSequenceNumber.Call()
			if uint32(seq) != b.lastSeq {
				b.lastSeq = uint32(seq)
				select {
				case b.clipboard <- 0:
				default:
				}
			}
		}
	}
}

// SuppressLocal swallows local physical input while a remote computer is
// active. It never moves the cursor: a client must keep the cursor exactly
// where the server's absolute moves put it.
func (b *WindowsBackend) SuppressLocal(v bool) { b.suppress.Store(v) }

// CaptureCursor captures the local cursor on a server: motion is reported as
// relative deltas. Swallowed mouse-move events never move the real cursor, so
// it stays parked at the screen centre and cannot stall at an edge.
func (b *WindowsBackend) CaptureCursor(v bool) {
	b.capture.Store(v)
	b.hookMu.Lock()
	if v {
		r := b.Shape()
		c := centerPoint(r)
		b.captureState.reset()
		procSetCursorPos.Call(uintptr(c.X), uintptr(c.Y))
	}
	b.hookMu.Unlock()
}

// captureTracker accumulates relative motion from swallowed hook events. A
// swallowed move never changes the real cursor, so each hook point is the real
// cursor position plus that packet's delta; deltas are measured against the
// real cursor, not the previous proposed point.
type captureTracker struct {
	synthX, synthY int
}

func (t *captureTracker) reset() { t.synthX, t.synthY = 0, 0 }

func (t *captureTracker) delta(proposed, actual point) (int, int, bool) {
	dx := int(proposed.X - actual.X)
	dy := int(proposed.Y - actual.Y)
	if dx == 0 && dy == 0 {
		return 0, 0, false
	}
	t.synthX += dx
	t.synthY += dy
	return t.synthX, t.synthY, true
}

func centerPoint(r image.Rectangle) point {
	return point{X: int32(r.Min.X + r.Dx()/2), Y: int32(r.Min.Y + r.Dy()/2)}
}

func keyIDToVK(id uint32) (uint16, uint16) {
	switch id {
	case 0xEF08:
		return 0x08, 0
	case 0xEF09:
		return 0x09, 0
	case 0xEF0D:
		return 0x0D, 0
	case 0xEF1B:
		return 0x1B, 0
	case 0xEF13:
		return 0x13, 0
	case 0xEF61:
		return 0x2C, 0
	case 0xEF67:
		return 0x5D, 0
	case 0xEF60:
		return 0x2D, 0
	case 0xEF50:
		return 0x24, 0
	case 0xEF51:
		return 0x25, 0
	case 0xEF52:
		return 0x26, 0
	case 0xEF53:
		return 0x27, 0
	case 0xEF54:
		return 0x28, 0
	case 0xEF55:
		return 0x21, 0
	case 0xEF56:
		return 0x22, 0
	case 0xEF57:
		return 0x23, 0
	case 0xEF63:
		return 0x2D, 0
	case 0xEFFF:
		return 0x2E, 0
	case 0xEFE1:
		return 0xA0, 0
	case 0xEFE2:
		return 0xA1, 0
	case 0xEFE3:
		return 0xA2, 0
	case 0xEFE4:
		return 0xA3, 0
	case 0xEFE7:
		return 0x5B, 0
	case 0xEFE8:
		return 0x5C, 0
	case 0xEFE9:
		return 0xA4, 0
	case 0xEFEA:
		return 0xA5, 0
	case 0xEFEB:
		return 0x5B, 0
	case 0xEFEC:
		return 0x5C, 0
	case 0xEFE5:
		return 0x14, 0
	case 0xEF7F:
		return 0x90, 0
	case 0xEF14:
		return 0x91, 0
	}
	if id >= 0xEFBE && id <= 0xEFE0 {
		return uint16(0x70 + (id - 0xEFBE)), 0
	}
	if id >= 0xEFB0 && id <= 0xEFB9 {
		return uint16(0x60 + (id - 0xEFB0)), 0
	}
	if id >= 0xEFAA && id <= 0xEFAF {
		return uint16(0x6A + (id - 0xEFAA)), 0
	}
	if id == 0xEF8D {
		return 0x0D, 0
	}
	if id >= 0x61 && id <= 0x7A {
		return uint16(id - 0x20), 0
	}
	if id >= 0x41 && id <= 0x5A {
		return uint16(id), 0
	}
	if id >= 0x30 && id <= 0x39 {
		return uint16(id), 0
	}
	switch id {
	case ' ':
		return 0x20, 0
	case '!':
		return 0x31, 0
	case '\'', '"':
		return 0xDE, 0
	case '#':
		return 0x33, 0
	case '$':
		return 0x34, 0
	case '%':
		return 0x35, 0
	case '&':
		return 0x37, 0
	case '(':
		return 0x39, 0
	case ')':
		return 0x30, 0
	case '*':
		return 0x38, 0
	case '+', '=':
		return 0xBB, 0
	case ',', '<':
		return 0xBC, 0
	case '-', '_':
		return 0xBD, 0
	case '.', '>':
		return 0xBE, 0
	case '/', '?':
		return 0xBF, 0
	case ';', ':':
		return 0xBA, 0
	case '@':
		return 0x32, 0
	case '[':
		return 0xDB, 0
	case '\\', '|':
		return 0xDC, 0
	case ']':
		return 0xDD, 0
	case '^':
		return 0x36, 0
	case '`', '~':
		return 0xC0, 0
	}
	return 0, 0
}
