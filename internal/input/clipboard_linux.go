//go:build linux

package input

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// LinuxClipboard accesses the X11/Wayland clipboard using the standard
// xclip/wl-paste/wl-copy tools. It can be composed with a synthetic-input
// backend for a full Linux client implementation.
type LinuxClipboard struct {
	mu sync.Mutex
	last string
	stop chan struct{}
	stopOnce sync.Once
	changed chan uint32
	wayland atomic.Bool
}

// NewLinuxClipboard creates a clipboard helper.
func NewLinuxClipboard() *LinuxClipboard {
	b := &LinuxClipboard{stop: make(chan struct{}), changed: make(chan uint32, 8)}
	b.wayland.Store(IsWayland())
	return b
}

// Clipboard reads a clipboard format.
func (b *LinuxClipboard) Clipboard(format uint32) ([]byte, error) {
	if format != FormatText { return nil, ErrUnsupported }
	var cmd *exec.Cmd
	if b.wayland.Load() { cmd = exec.Command("wl-paste", "--no-newline") } else { cmd = exec.Command("xclip", "-selection", "clipboard", "-o") }
	out, err := cmd.Output(); if err != nil { return nil, err }; return out, nil
}

// SetClipboard writes a clipboard format.
func (b *LinuxClipboard) SetClipboard(format uint32, data []byte) error {
	if format != FormatText { return ErrUnsupported }
	var cmd *exec.Cmd
	if b.wayland.Load() { cmd = exec.Command("wl-copy") } else { cmd = exec.Command("xclip", "-selection", "clipboard", "-i") }
	cmd.Stdin = bytes.NewReader(data)
	if err := cmd.Run(); err != nil { return err }
	b.mu.Lock(); b.last = string(data); b.mu.Unlock()
	return nil
}

// ClipboardChanged polls the clipboard for changes.
func (b *LinuxClipboard) ClipboardChanged() <-chan uint32 { return b.changed }

// Stop ends the clipboard poller.
func (b *LinuxClipboard) Stop() { b.stopOnce.Do(func() { close(b.stop) }) }

// Watch starts the clipboard poller.
func (b *LinuxClipboard) Watch() {
	go func(){ for { select { case <-b.stop: return; default: } ; d, err := b.Clipboard(FormatText); if err == nil { s := string(d); b.mu.Lock(); if s != b.last { b.last = s; select { case b.changed <- 0: default: } }; b.mu.Unlock() } ; time.Sleep(250 * time.Millisecond) } }()
}

// IsWayland reports whether a Wayland session is active.
func IsWayland() bool { return strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != "" }
