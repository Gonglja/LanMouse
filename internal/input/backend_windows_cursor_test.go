//go:build windows

package input

import (
	"image"
	"testing"
)

// Windows absolute cursor moves must go through SendInput (MOUSEEVENTF_MOVE |
// MOUSEEVENTF_ABSOLUTE) rather than SetCursorPos alone: SetCursorPos changes
// the position without emitting a mouse-move input event, so a cursor hidden by
// Windows (hide-while-typing, touch/pen, or an app) never reappears. SendInput
// absolute coordinates are normalised to 0..65535 over the primary screen.
func TestAbsoluteMouseInputUsesAbsoluteMoveFlags(t *testing.T) {
	shape := image.Rect(0, 0, 2560, 1600)
	in := absoluteMouseInput(2559, 1599, shape)
	if in.Type != inputMouse {
		t.Fatalf("input type = %d, want %d", in.Type, inputMouse)
	}
	wantFlags := uint32(mouseEventMove | mouseEventAbsolute)
	if in.Mouse.Flags != wantFlags {
		t.Fatalf("flags = 0x%x, want 0x%x", in.Mouse.Flags, wantFlags)
	}
	if in.Mouse.DX != 65535 || in.Mouse.DY != 65535 {
		t.Fatalf("normalised end point = (%d,%d), want (65535,65535)", in.Mouse.DX, in.Mouse.DY)
	}
	origin := absoluteMouseInput(0, 0, shape)
	if origin.Mouse.DX != 0 || origin.Mouse.DY != 0 {
		t.Fatalf("normalised origin = (%d,%d), want (0,0)", origin.Mouse.DX, origin.Mouse.DY)
	}
	mid := absoluteMouseInput(1280, 800, image.Rect(0, 0, 2561, 1601))
	if mid.Mouse.DX < 32765 || mid.Mouse.DX > 32770 || mid.Mouse.DY < 32765 || mid.Mouse.DY > 32770 {
		t.Fatalf("normalised midpoint = (%d,%d), want near (32768,32768)", mid.Mouse.DX, mid.Mouse.DY)
	}
}

func TestAbsoluteMouseInputClampsAndHandlesDegenerateShape(t *testing.T) {
	shape := image.Rect(0, 0, 1920, 1080)
	out := absoluteMouseInput(-50, 5000, shape)
	if out.Mouse.DX != 0 || out.Mouse.DY != 65535 {
		t.Fatalf("out-of-range point = (%d,%d), want (0,65535)", out.Mouse.DX, out.Mouse.DY)
	}
	small := absoluteMouseInput(0, 0, image.Rect(0, 0, 1, 1))
	if small.Mouse.DX != 0 || small.Mouse.DY != 0 {
		t.Fatalf("degenerate shape = (%d,%d), want (0,0)", small.Mouse.DX, small.Mouse.DY)
	}
}
