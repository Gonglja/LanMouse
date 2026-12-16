//go:build windows

package input

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procGetCurrentThreadId  = kernel32.NewProc("GetCurrentThreadId")
	procGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	procPostThreadMessage   = user32.NewProc("PostThreadMessageW")
	procGetMessage          = user32.NewProc("GetMessageW")
	procSetWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	windowsHookMu           sync.Mutex
	windowsHooks            struct {
		backend  *WindowsBackend
		keyboard uintptr
		mouse    uintptr
		thread   uint32
	}
)

const (
	whKeyboardLL  = 13
	whMouseLL     = 14
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmSysKeyDown  = 0x0104
	wmSysKeyUp    = 0x0105
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmMouseWheel  = 0x020A
	wmMouseHWheel = 0x020E
	wmMouseMove   = 0x0200
	wmQuit        = 0x0012
	// Low-level hook flags marking synthetic SendInput events.
	llkhfInjected = 0x10
	llmhfInjected = 0x01
)

type msg struct {
	HWnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
}
type kbdLLHook struct {
	VkCode, ScanCode, Flags, Time uint32
	ExtraInfo                     uintptr
}
type msLLHook struct {
	Pt                     point
	MouseData, Flags, Time uint32
	ExtraInfo              uintptr
}

func (b *WindowsBackend) installHooks() error {
	ready := make(chan error, 1)
	go func() {
		// Low-level hooks receive callbacks on the thread that installed them and
		// that thread must pump messages, so pin the goroutine to its OS thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		windowsHookMu.Lock()
		windowsHooks.backend = b
		windowsHookMu.Unlock()
		tid, _, _ := procGetCurrentThreadId.Call()
		windowsHookMu.Lock()
		windowsHooks.thread = uint32(tid)
		windowsHookMu.Unlock()
		hmod, _, _ := procGetModuleHandle.Call(0)
		kb, _, err := procSetWindowsHookEx.Call(whKeyboardLL, syscall.NewCallback(windowsKeyboardProc), hmod, 0)
		if kb == 0 {
			ready <- err
			return
		}
		ms, _, err := procSetWindowsHookEx.Call(whMouseLL, syscall.NewCallback(windowsMouseProc), hmod, 0)
		if ms == 0 {
			procUnhookWindowsHookEx.Call(kb)
			ready <- err
			return
		}
		windowsHookMu.Lock()
		windowsHooks.keyboard, windowsHooks.mouse = kb, ms
		windowsHookMu.Unlock()
		ready <- nil
		var m msg
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			// Low-level hooks are called by the OS while this thread pumps messages.
		}
		windowsHookMu.Lock()
		if windowsHooks.backend == b {
			windowsHooks.backend = nil
		}
		windowsHooks.keyboard, windowsHooks.mouse, windowsHooks.thread = 0, 0, 0
		windowsHookMu.Unlock()
		procUnhookWindowsHookEx.Call(kb)
		procUnhookWindowsHookEx.Call(ms)
	}()
	return <-ready
}

func (b *WindowsBackend) stopHookThread() {
	windowsHookMu.Lock()
	id := windowsHooks.thread
	windowsHookMu.Unlock()
	if id != 0 {
		procPostThreadMessage.Call(uintptr(id), wmQuit, 0, 0)
	}
}

func windowsKeyboardProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	swallow := false
	if nCode >= 0 {
		windowsHookMu.Lock()
		b := windowsHooks.backend
		windowsHookMu.Unlock()
		if b != nil {
			k := (*kbdLLHook)(unsafe.Pointer(lParam)) //nolint:govet // Win32 callback pointer
			if k.Flags&llkhfInjected == 0 {
				vk := uint16(k.VkCode)
				up := wParam == wmKeyUp || wParam == wmSysKeyUp
				isMod := modifierMaskFromVK(vk) != 0
				b.hookMu.Lock()
				if !up && isMod {
					b.modMask |= modifierMaskFromVK(vk)
				}
				mods := b.modMask
				if up && isMod {
					b.modMask &^= modifierMaskFromVK(vk)
				}
				b.hookMu.Unlock()
				ev := Event{Kind: EventKeyDown, Key: KeyEvent{KeyID: vkToKeyID(vk), Button: uint16(k.ScanCode), Mask: mods}}
				if up {
					ev.Kind = EventKeyUp
				}
				if b.entered.Load() {
					select {
					case b.events <- ev:
					default:
					}
				}
				swallow = b.suppress.Load() || b.capture.Load()
			}
		}
	}
	if swallow {
		return 1
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

func windowsMouseProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	swallow := false
	if nCode >= 0 {
		windowsHookMu.Lock()
		b := windowsHooks.backend
		windowsHookMu.Unlock()
		if b != nil {
			m := (*msLLHook)(unsafe.Pointer(lParam)) //nolint:govet // Win32 callback pointer
			if m.Flags&llmhfInjected == 0 {
				suppress := b.suppress.Load()
				capture := b.capture.Load()
				swallowAll := suppress || capture
				switch wParam {
				case wmMouseMove:
					if capture {
						swallow = true
						b.emitRelativeMove(m.Pt)
					} else if suppress {
						// Swallow only: never recentre the cursor that the
						// remote server is positioning with absolute moves.
						swallow = true
					} else if b.entered.Load() {
						select {
						case b.events <- Event{Kind: EventMouseMove, X: int(m.Pt.X), Y: int(m.Pt.Y)}:
						default:
						}
					}
				default:
					var ev Event
					send := true
					switch wParam {
					case wmLButtonDown:
						ev = Event{Kind: EventMouseDown, Button: 1}
					case wmLButtonUp:
						ev = Event{Kind: EventMouseUp, Button: 1}
					case wmRButtonDown:
						ev = Event{Kind: EventMouseDown, Button: 3}
					case wmRButtonUp:
						ev = Event{Kind: EventMouseUp, Button: 3}
					case wmMButtonDown:
						ev = Event{Kind: EventMouseDown, Button: 2}
					case wmMButtonUp:
						ev = Event{Kind: EventMouseUp, Button: 2}
					case wmMouseWheel:
						ev = Event{Kind: EventWheel, WheelY: int(int16(uint16(m.MouseData >> 16)))}
					case wmMouseHWheel:
						ev = Event{Kind: EventWheel, WheelX: int(int16(uint16(m.MouseData >> 16)))}
					default:
						send = false
					}
					if send {
						if b.entered.Load() {
							select {
							case b.events <- ev:
							default:
							}
						}
						swallow = swallowAll
					}
				}
			}
		}
	}
	if swallow {
		return 1
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

// emitRelativeMove converts swallowed local mouse movement into synthetic
// absolute coordinates whose deltas drive the remote cursor. Because the hook
// swallows the move, Windows leaves the real cursor untouched; the hook point
// is the real cursor plus this packet's motion, so the delta is measured
// against the real cursor position obtained from GetCursorPos.
func (b *WindowsBackend) emitRelativeMove(pt point) {
	var actual point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&actual)))
	b.hookMu.Lock()
	sx, sy, ok := b.captureState.delta(pt, actual)
	b.hookMu.Unlock()
	if !ok {
		return
	}
	ev := Event{Kind: EventMouseMove, X: sx, Y: sy}
	select {
	case b.events <- ev:
	default:
	}
}

func vkToKeyID(vk uint16) uint32 {
	switch vk {
	case 0x08:
		return 0xEF08
	case 0x09:
		return 0xEF09
	case 0x0D:
		return 0xEF0D
	case 0x1B:
		return 0xEF1B
	case 0x10, 0xA0:
		return 0xEFE1
	case 0xA1:
		return 0xEFE2
	case 0x11, 0xA2:
		return 0xEFE3
	case 0xA3:
		return 0xEFE4
	case 0x12, 0xA4:
		return 0xEFE9
	case 0xA5:
		return 0xEF7E
	case 0x5B:
		return 0xEFEB
	case 0x5C:
		return 0xEFEC
	case 0x14:
		return 0xEFE5
	case 0x90:
		return 0xEF7F
	case 0x91:
		return 0xEF14
	case 0x24:
		return 0xEF50
	case 0x25:
		return 0xEF51
	case 0x26:
		return 0xEF52
	case 0x27:
		return 0xEF53
	case 0x28:
		return 0xEF54
	case 0x21:
		return 0xEF55
	case 0x22:
		return 0xEF56
	case 0x23:
		return 0xEF57
	case 0x2D:
		return 0xEF63
	case 0x2E:
		return 0xEFFF
	case 0x13:
		return 0xEF13
	case 0x2C:
		return 0xEF61
	case 0x5D:
		return 0xEF67
	case 0xBA:
		return ';'
	case 0xBB:
		return '='
	case 0xBC:
		return ','
	case 0xBD:
		return '-'
	case 0xBE:
		return '.'
	case 0xBF:
		return '/'
	case 0xC0:
		return '`'
	case 0xDB:
		return '['
	case 0xDC:
		return '\\'
	case 0xDD:
		return ']'
	case 0xDE:
		return '\''
	}
	if vk >= 0x70 && vk <= 0x87 {
		return 0xEFBE + uint32(vk-0x70)
	}
	if vk >= 0x60 && vk <= 0x69 {
		return 0xEFB0 + uint32(vk-0x60)
	}
	if vk >= 0x6A && vk <= 0x6F {
		return 0xEFAA + uint32(vk-0x6A)
	}
	if vk >= 0x41 && vk <= 0x5A {
		return uint32(vk + 0x20)
	}
	if vk >= 0x30 && vk <= 0x39 {
		return uint32(vk)
	}
	return uint32(vk)
}

func modifierMaskFromVK(vk uint16) uint16 {
	switch vk {
	case 0x10, 0xA0, 0xA1:
		return 0x0001
	case 0x11, 0xA2, 0xA3:
		return 0x0002
	case 0x12, 0xA4:
		return 0x0004
	case 0xA5:
		return 0x0020
	case 0x5B, 0x5C:
		return 0x0010
	case 0x14:
		return 0x1000
	case 0x90:
		return 0x2000
	case 0x91:
		return 0x4000
	}
	return 0
}
