//go:build windows

package input

import (
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	procOpenInputDesktop         = user32.NewProc("OpenInputDesktop")
	procSetThreadDesktop         = user32.NewProc("SetThreadDesktop")
	procGetThreadDesktop         = user32.NewProc("GetThreadDesktop")
	procCloseDesktop             = user32.NewProc("CloseDesktop")
	procGetUserObjectInformation = user32.NewProc("GetUserObjectInformationW")
)

// desktopInjector serialises input injection on one dedicated OS thread. The
// thread switches to whichever desktop currently receives input, so synthetic
// mouse/keyboard events reach the lock screen password prompt (Winlogon secure
// desktop) and UAC prompts as well as the normal Default desktop.
type desktopInjector struct {
	reqs     chan injectRequest
	stop     chan struct{}
	stopOnce sync.Once
}

type injectRequest struct {
	fn   func() error
	done chan error
}

func newDesktopInjector() *desktopInjector {
	d := &desktopInjector{reqs: make(chan injectRequest, 128), stop: make(chan struct{})}
	go d.loop()
	return d
}

// do executes fn on the desktop-aware injection thread.
func (d *desktopInjector) do(fn func() error) error {
	done := make(chan error, 1)
	select {
	case d.reqs <- injectRequest{fn: fn, done: done}:
	case <-d.stop:
		return errors.New("input injector stopped")
	}
	select {
	case err := <-done:
		return err
	case <-d.stop:
		return errors.New("input injector stopped")
	}
}

func (d *desktopInjector) close() { d.stopOnce.Do(func() { close(d.stop) }) }

func (d *desktopInjector) loop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	lastCheck := time.Time{}
	ensure := func() {
		now := time.Now()
		if now.Sub(lastCheck) < 50*time.Millisecond {
			return
		}
		lastCheck = now
		switchToInputDesktop()
	}
	ensure()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-ticker.C:
			lastCheck = time.Time{}
			ensure()
		case r := <-d.reqs:
			ensure()
			r.done <- r.fn()
		}
	}
}

// switchToInputDesktop attaches the calling thread to the active input desktop.
// It is a no-op when already attached. Access is denied on the Winlogon secure
// desktop for ordinary user processes; the SYSTEM helper process has access.
func switchToInputDesktop() {
	// GENERIC_ALL is required for SetThreadDesktop to succeed.
	active, _, _ := procOpenInputDesktop.Call(0, 0, 0x10000000)
	if active == 0 {
		return
	}
	tid, _, _ := procGetCurrentThreadId.Call()
	cur, _, _ := procGetThreadDesktop.Call(tid)
	if cur != 0 && sameDesktop(cur, active) {
		procCloseDesktop.Call(active)
		return
	}
	if r, _, _ := procSetThreadDesktop.Call(active); r == 0 {
		procCloseDesktop.Call(active)
		return
	}
	// The thread remains attached to the desktop after its handle is closed.
	procCloseDesktop.Call(active)
}

func sameDesktop(a, b uintptr) bool {
	na, oka := desktopName(a)
	if !oka {
		return false
	}
	nb, okb := desktopName(b)
	return okb && na == nb
}

func desktopName(h uintptr) (string, bool) {
	var buf [128]uint16
	var needed uint32
	// UOI_NAME = 2
	r, _, _ := procGetUserObjectInformation.Call(h, 2, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), uintptr(unsafe.Pointer(&needed)))
	if r == 0 {
		return "", false
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(buf[:n]), true
}
