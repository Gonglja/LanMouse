//go:build linux

package input

import (
	"bytes"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// LinuxClipboard accesses the X11/Wayland clipboard using the standard
// xclip/wl-paste/wl-copy tools. It can be composed with a synthetic-input
// backend for a full Linux client implementation.
type LinuxClipboard struct {
	mu       sync.Mutex
	last     string
	stop     chan struct{}
	stopOnce sync.Once
	changed  chan uint32
	wayland  atomic.Bool
}

// NewLinuxClipboard creates a clipboard helper.
func NewLinuxClipboard() *LinuxClipboard {
	b := &LinuxClipboard{stop: make(chan struct{}), changed: make(chan uint32, 8)}
	b.wayland.Store(IsWayland())
	return b
}

// Clipboard reads a clipboard format.
func (b *LinuxClipboard) Clipboard(format uint32) ([]byte, error) {
	if format != FormatText {
		return nil, ErrUnsupported
	}
	var cmd *exec.Cmd
	if b.wayland.Load() {
		cmd = exec.Command("wl-paste", "--no-newline")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-o")
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SetClipboard writes a clipboard format.
func (b *LinuxClipboard) SetClipboard(format uint32, data []byte) error {
	if format != FormatText {
		return ErrUnsupported
	}
	var cmd *exec.Cmd
	if b.wayland.Load() {
		cmd = exec.Command("wl-copy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-i")
	}
	cmd.Stdin = bytes.NewReader(data)
	if err := cmd.Run(); err != nil {
		return err
	}
	b.mu.Lock()
	b.last = "text\x00" + string(data)
	b.mu.Unlock()
	return nil
}

// ClipboardFiles reads a text/uri-list file clipboard.
func (b *LinuxClipboard) ClipboardFiles() ([]string, error) {
	var cmd *exec.Cmd
	if b.wayland.Load() {
		cmd = exec.Command("wl-paste", "--no-newline", "--type", "text/uri-list")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-t", "text/uri-list", "-o")
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, nil
	}
	return parseURIList(out), nil
}

// SetClipboardFiles writes a text/uri-list file clipboard.
func (b *LinuxClipboard) SetClipboardFiles(paths []string) error {
	data := []byte(encodeURIList(paths))
	var cmd *exec.Cmd
	if b.wayland.Load() {
		cmd = exec.Command("wl-copy", "--type", "text/uri-list")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-t", "text/uri-list", "-i")
	}
	cmd.Stdin = bytes.NewReader(data)
	if err := cmd.Run(); err != nil {
		return err
	}
	b.mu.Lock()
	b.last = "files\x00" + strings.Join(paths, "\n")
	b.mu.Unlock()
	return nil
}

func parseURIList(data []byte) []string {
	var paths []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" {
			continue
		}
		p := u.Path
		if p == "" {
			continue
		}
		paths = append(paths, filepath.FromSlash(p))
	}
	return paths
}

func encodeURIList(paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		if p == "" {
			continue
		}
		u := url.URL{Scheme: "file", Path: filepath.ToSlash(p)}
		b.WriteString(u.String())
		b.WriteString("\r\n")
	}
	return b.String()
}

// ClipboardChanged polls the clipboard for changes.
func (b *LinuxClipboard) ClipboardChanged() <-chan uint32 { return b.changed }

// Stop ends the clipboard poller.
func (b *LinuxClipboard) Stop() { b.stopOnce.Do(func() { close(b.stop) }) }

// Watch starts the clipboard poller.
func (b *LinuxClipboard) Watch() {
	go func() {
		for {
			select {
			case <-b.stop:
				return
			default:
			}
			var sig string
			var id uint32 = FormatText
			if files, err := b.ClipboardFiles(); err == nil && len(files) > 0 {
				sig = "files\x00" + strings.Join(files, "\n")
				id = FormatFiles
			} else if d, err := b.Clipboard(FormatText); err == nil {
				sig = "text\x00" + string(d)
				id = FormatText
			} else {
				time.Sleep(250 * time.Millisecond)
				continue
			}
			b.mu.Lock()
			if sig != b.last {
				b.last = sig
				select {
				case b.changed <- id:
				default:
				}
			}
			b.mu.Unlock()
			time.Sleep(250 * time.Millisecond)
		}
	}()
}

// IsWayland reports whether a Wayland session is active.
func IsWayland() bool { return strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != "" }
