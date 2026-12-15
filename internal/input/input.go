// Package input defines the platform input and clipboard abstraction.
package input

import (
	"errors"
	"image"
	"sync"
)

// KeyEvent is one synthetic or captured keyboard event.
type KeyEvent struct {
	KeyID    uint32
	Mask     uint16
	Button   uint16
	Repeat   uint16
	Lang     string
	IsRepeat bool
	// KeyUp marks a remote key-release event rather than a key press.
	KeyUp bool
}

// MouseButton is a protocol mouse button number (1=left, 2=middle, 3=right).
type MouseButton uint8

// Backend is implemented by each platform.
type Backend interface {
	Start() error
	Stop() error
	Shape() image.Rectangle
	CursorPos() (int, int)
	MoveCursor(x, y int) error
	MoveRelative(dx, dy int) error
	MouseDown(button MouseButton) error
	MouseUp(button MouseButton) error
	Wheel(dx, dy int) error
	SynthesizeKey(event KeyEvent) error
	ReleaseAllKeys() error
	ActiveModifiers() uint16
	ToggleMask() uint16
	Clipboard(format uint32) ([]byte, error)
	SetClipboard(format uint32, data []byte) error
	ClipboardChanged() <-chan uint32
	// InputEvents reports captured physical input while the core is in server mode.
	InputEvents() <-chan Event
	// Enter/Leave tell a client backend whether it should capture or release input.
	Enter(mask uint16) error
	Leave() error
}

// Event is a captured local input event.
type Event struct {
	Kind           EventKind
	Key            KeyEvent
	Button         MouseButton
	X, Y           int
	DX, DY         int
	WheelX, WheelY int
}

// EventKind identifies an input event.
type EventKind int

const (
	EventKeyDown EventKind = iota
	EventKeyUp
	EventKeyRepeat
	EventMouseDown
	EventMouseUp
	EventMouseMove
	EventMouseRelative
	EventWheel
	EventClipboard
)

// Clipboard formats exposed for convenience.
const (
	FormatText   = 0
	FormatHTML   = 1
	FormatBitmap = 2
	// FormatFiles is a local event identifier for file-list clipboard changes.
	// It is not transmitted as a protocol clipboard format.
	FormatFiles uint32 = 3
)

// FileClipboard is optionally implemented by backends that can read and write
// file lists on the system clipboard.
type FileClipboard interface {
	ClipboardFiles() ([]string, error)
	SetClipboardFiles(paths []string) error
}

// ErrUnsupported is returned when a platform feature is unavailable.
var ErrUnsupported = errors.New("input feature not supported on this platform")

// Suppressor is optionally implemented by backends that can swallow local
// physical input while a remote computer is active.
type Suppressor interface {
	SuppressLocal(bool)
}

// CursorCapturer is optionally implemented by backends that can capture the
// local cursor and report physical motion as relative events (server mode).
// CaptureCursor differs from SuppressLocal: it recentres the local cursor and
// converts motion into relative deltas, while SuppressLocal only swallows
// input (used by a secondary client receiving absolute remote cursor moves).
type CursorCapturer interface {
	CaptureCursor(bool)
}

// Noop is a deterministic backend used by tests and headless diagnostics.
type Noop struct {
	events   chan Event
	changed  chan uint32
	shape    image.Rectangle
	stopOnce sync.Once
}

// NewNoop creates a headless input backend.
func NewNoop() *Noop {
	return &Noop{events: make(chan Event, 64), changed: make(chan uint32, 8), shape: image.Rect(0, 0, 1920, 1080)}
}

func (n *Noop) Start() error                      { return nil }
func (n *Noop) Stop() error                       { n.stopOnce.Do(func() { close(n.events) }); return nil }
func (n *Noop) Shape() image.Rectangle            { return n.shape }
func (n *Noop) CursorPos() (int, int)             { return n.shape.Dx() / 2, n.shape.Dy() / 2 }
func (n *Noop) MoveCursor(x, y int) error         { return nil }
func (n *Noop) MoveRelative(dx, dy int) error     { return nil }
func (n *Noop) MouseDown(MouseButton) error       { return nil }
func (n *Noop) MouseUp(MouseButton) error         { return nil }
func (n *Noop) Wheel(dx, dy int) error            { return nil }
func (n *Noop) SynthesizeKey(KeyEvent) error      { return nil }
func (n *Noop) ReleaseAllKeys() error             { return nil }
func (n *Noop) ActiveModifiers() uint16           { return 0 }
func (n *Noop) ToggleMask() uint16                { return 0 }
func (n *Noop) Clipboard(uint32) ([]byte, error)  { return nil, ErrUnsupported }
func (n *Noop) SetClipboard(uint32, []byte) error { return ErrUnsupported }
func (n *Noop) ClipboardChanged() <-chan uint32   { return n.changed }
func (n *Noop) InputEvents() <-chan Event         { return n.events }
func (n *Noop) Enter(uint16) error                { return nil }
func (n *Noop) Leave() error                      { return nil }

// Inject emits an event for integration tests.
func (n *Noop) Inject(e Event) { n.events <- e }
