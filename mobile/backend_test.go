package mobile

import (
	"bytes"
	"errors"
	"image"
	"strings"
	"sync"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/input"
)

type recordBridge struct {
	mu      sync.Mutex
	moves   [][2]int
	buttons []string
	wheels  [][2]int
	keys    []input.KeyEvent
	visible []bool
	clip    []byte
	setClip []byte
	logs    []string
}

func (b *recordBridge) ScreenWidth() int  { return 100 }
func (b *recordBridge) ScreenHeight() int { return 200 }
func (b *recordBridge) MoveCursor(x, y int) {
	b.mu.Lock()
	b.moves = append(b.moves, [2]int{x, y})
	b.mu.Unlock()
}
func (b *recordBridge) MouseDown(button int) {
	b.mu.Lock()
	b.buttons = append(b.buttons, "down"+string(rune('0'+button)))
	b.mu.Unlock()
}
func (b *recordBridge) MouseUp(button int) {
	b.mu.Lock()
	b.buttons = append(b.buttons, "up"+string(rune('0'+button)))
	b.mu.Unlock()
}
func (b *recordBridge) Wheel(dx, dy int) {
	b.mu.Lock()
	b.wheels = append(b.wheels, [2]int{dx, dy})
	b.mu.Unlock()
}
func (b *recordBridge) SynthesizeKey(keyID uint32, mask uint16, keyUp, isRepeat bool) {
	b.mu.Lock()
	b.keys = append(b.keys, input.KeyEvent{KeyID: keyID, Mask: mask, KeyUp: keyUp, IsRepeat: isRepeat})
	b.mu.Unlock()
}
func (b *recordBridge) ReleaseAllKeys() {
	b.mu.Lock()
	b.buttons = append(b.buttons, "releaseAll")
	b.mu.Unlock()
}
func (b *recordBridge) ActiveModifiers() uint16 { return 0 }
func (b *recordBridge) Clipboard(format uint32) []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.clip...)
}
func (b *recordBridge) SetClipboard(format uint32, data []byte) {
	b.mu.Lock()
	b.setClip = append([]byte(nil), data...)
	b.mu.Unlock()
}
func (b *recordBridge) SetPointerVisible(visible bool) {
	b.mu.Lock()
	b.visible = append(b.visible, visible)
	b.mu.Unlock()
}
func (b *recordBridge) Log(message string) {
	b.mu.Lock()
	b.logs = append(b.logs, message)
	b.mu.Unlock()
}

func TestAndroidBackendForwardsInput(t *testing.T) {
	rb := &recordBridge{clip: []byte("hello")}
	be := newAndroidBackend(rb)
	if got := be.Shape(); got != image.Rect(0, 0, 100, 200) {
		t.Fatalf("shape = %v", got)
	}
	if err := be.MoveCursor(150, -5); err != nil {
		t.Fatal(err)
	}
	if rb.moves[0] != [2]int{99, 0} {
		t.Fatalf("clamped move = %v", rb.moves[0])
	}
	_ = be.MoveRelative(-10, 5)
	if rb.moves[1] != [2]int{89, 5} {
		t.Fatalf("relative move = %v", rb.moves[1])
	}
	if x, y := be.CursorPos(); x != 89 || y != 5 {
		t.Fatalf("cursor = %d,%d", x, y)
	}
	_ = be.MouseDown(input.MouseButton(1))
	_ = be.MouseUp(input.MouseButton(1))
	_ = be.Wheel(0, -120)
	_ = be.SynthesizeKey(input.KeyEvent{KeyID: 0x61, Mask: 1})
	if len(rb.keys) != 1 || rb.keys[0].KeyID != 0x61 || rb.keys[0].Mask != 1 {
		t.Fatalf("keys = %+v", rb.keys)
	}
	if be.ActiveModifiers() != 1 {
		t.Fatalf("active modifiers = %d", be.ActiveModifiers())
	}
	_ = be.ReleaseAllKeys()
	if be.ActiveModifiers() != 0 {
		t.Fatal("modifiers not cleared")
	}
	if err := be.Enter(0); err != nil {
		t.Fatal(err)
	}
	_ = be.Leave()
	if len(rb.visible) != 2 || !rb.visible[0] || rb.visible[1] {
		t.Fatalf("pointer visibility = %v", rb.visible)
	}
	if len(rb.buttons) < 2 || rb.buttons[0] != "down1" || rb.buttons[1] != "up1" {
		t.Fatalf("buttons = %v", rb.buttons)
	}
}

func TestAndroidBackendClipboard(t *testing.T) {
	rb := &recordBridge{clip: []byte("hello")}
	be := newAndroidBackend(rb)
	data, err := be.Clipboard(input.FormatText)
	if err != nil || string(data) != "hello" {
		t.Fatalf("clipboard = %q, %v", data, err)
	}
	if _, err := be.Clipboard(input.FormatHTML); !errors.Is(err, input.ErrUnsupported) {
		t.Fatalf("html clipboard err = %v", err)
	}
	if err := be.SetClipboard(input.FormatText, []byte("world")); err != nil {
		t.Fatal(err)
	}
	if string(rb.setClip) != "world" {
		t.Fatalf("set clipboard = %q", rb.setClip)
	}
	big := bytes.Repeat([]byte("x"), maxMobileClipboard+1)
	if err := be.SetClipboard(input.FormatText, big); !errors.Is(err, input.ErrUnsupported) {
		t.Fatalf("oversize set err = %v", err)
	}
	rb.clip = big
	if _, err := be.Clipboard(input.FormatText); !errors.Is(err, input.ErrUnsupported) {
		t.Fatalf("oversize get err = %v", err)
	}
	if len(rb.logs) == 0 || !strings.Contains(rb.logs[0], "clipboard") {
		t.Fatalf("expected clipboard log, got %v", rb.logs)
	}
	ch := be.ClipboardChanged()
	be.notifyClipboard(input.FormatText)
	select {
	case id := <-ch:
		if id != input.FormatText {
			t.Fatalf("clipboard id = %d", id)
		}
	default:
		t.Fatal("clipboard change not delivered")
	}
}
