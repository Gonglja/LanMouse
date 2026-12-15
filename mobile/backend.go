package mobile

import (
	"fmt"
	"image"
	"sync"

	"github.com/lan-mouse/lan-mouse/internal/input"
)

const maxMobileClipboard = 1 << 20

type androidBackend struct {
	bridge  Bridge
	mu      sync.Mutex
	x, y    int
	mask    uint16
	changed chan uint32
}

func newAndroidBackend(bridge Bridge) *androidBackend {
	b := &androidBackend{bridge: bridge, changed: make(chan uint32, 4)}
	b.x = b.width() / 2
	b.y = b.height() / 2
	return b
}

func (b *androidBackend) width() int {
	if w := b.bridge.ScreenWidth(); w > 0 {
		return w
	}
	return 1
}

func (b *androidBackend) height() int {
	if h := b.bridge.ScreenHeight(); h > 0 {
		return h
	}
	return 1
}

func (b *androidBackend) Start() error { return nil }
func (b *androidBackend) Stop() error  { return nil }

func (b *androidBackend) Shape() image.Rectangle {
	return image.Rect(0, 0, b.width(), b.height())
}

func (b *androidBackend) CursorPos() (int, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.x, b.y
}

func (b *androidBackend) clamp(x, y int) (int, int) {
	w, h := b.width(), b.height()
	if x < 0 {
		x = 0
	} else if x >= w {
		x = w - 1
	}
	if y < 0 {
		y = 0
	} else if y >= h {
		y = h - 1
	}
	return x, y
}

func (b *androidBackend) MoveCursor(x, y int) error {
	x, y = b.clamp(x, y)
	b.mu.Lock()
	b.x, b.y = x, y
	b.mu.Unlock()
	b.bridge.MoveCursor(x, y)
	return nil
}

func (b *androidBackend) MoveRelative(dx, dy int) error {
	b.mu.Lock()
	x, y := b.x+dx, b.y+dy
	b.mu.Unlock()
	return b.MoveCursor(x, y)
}

func (b *androidBackend) MouseDown(button input.MouseButton) error {
	b.bridge.MouseDown(int(button))
	return nil
}

func (b *androidBackend) MouseUp(button input.MouseButton) error {
	b.bridge.MouseUp(int(button))
	return nil
}

func (b *androidBackend) Wheel(dx, dy int) error {
	b.bridge.Wheel(dx, dy)
	return nil
}

func (b *androidBackend) SynthesizeKey(event input.KeyEvent) error {
	if !event.KeyUp {
		b.mu.Lock()
		b.mask = event.Mask
		b.mu.Unlock()
	}
	b.bridge.SynthesizeKey(int(event.KeyID), int(event.Mask), event.KeyUp, event.IsRepeat)
	return nil
}

func (b *androidBackend) ReleaseAllKeys() error {
	b.mu.Lock()
	b.mask = 0
	b.mu.Unlock()
	b.bridge.ReleaseAllKeys()
	return nil
}

func (b *androidBackend) ActiveModifiers() uint16 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.mask
}

func (b *androidBackend) ToggleMask() uint16 { return b.ActiveModifiers() }

func (b *androidBackend) Clipboard(format uint32) ([]byte, error) {
	if format != input.FormatText {
		return nil, input.ErrUnsupported
	}
	data := b.bridge.Clipboard(int(format))
	if len(data) == 0 {
		return nil, input.ErrUnsupported
	}
	if len(data) > maxMobileClipboard {
		b.bridge.Log(fmt.Sprintf("clipboard text too large: %d bytes", len(data)))
		return nil, input.ErrUnsupported
	}
	return data, nil
}

func (b *androidBackend) SetClipboard(format uint32, data []byte) error {
	if format != input.FormatText {
		return input.ErrUnsupported
	}
	if len(data) == 0 {
		return nil
	}
	if len(data) > maxMobileClipboard {
		b.bridge.Log(fmt.Sprintf("remote clipboard text too large: %d bytes", len(data)))
		return input.ErrUnsupported
	}
	b.bridge.SetClipboard(int(format), data)
	return nil
}

func (b *androidBackend) ClipboardChanged() <-chan uint32 { return b.changed }

func (b *androidBackend) InputEvents() <-chan input.Event { return nil }

func (b *androidBackend) Enter(mask uint16) error {
	b.mu.Lock()
	b.mask = mask
	b.mu.Unlock()
	b.bridge.SetPointerVisible(true)
	return nil
}

func (b *androidBackend) Leave() error {
	b.bridge.SetPointerVisible(false)
	return nil
}

func (b *androidBackend) notifyClipboard(format uint32) {
	select {
	case b.changed <- format:
	default:
	}
}

func (b *androidBackend) releaseAll() {
	b.mu.Lock()
	b.mask = 0
	b.mu.Unlock()
	b.bridge.ReleaseAllKeys()
}
