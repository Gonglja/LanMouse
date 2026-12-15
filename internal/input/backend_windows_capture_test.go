//go:build windows

package input

import "testing"

// A swallowed hook event never moves the real Windows cursor, so every event
// reports "actual cursor position + this packet's delta". Deltas must therefore
// be measured against the real cursor position; measuring against the previous
// proposed point collapses a continuous drag into a few pixels of drift.
func TestCaptureTrackerUsesRealCursorPosition(t *testing.T) {
	anchor := point{X: 960, Y: 540}
	var tr captureTracker
	var x, y int
	for _, proposed := range []point{{X: 969, Y: 540}, {X: 971, Y: 540}, {X: 970, Y: 541}} {
		var ok bool
		x, y, ok = tr.delta(proposed, anchor)
		if !ok {
			t.Fatal("expected movement")
		}
	}
	if x != 30 || y != 1 {
		t.Fatalf("accumulated synthetic motion = (%d,%d), want (30,1)", x, y)
	}
	tr.reset()
	if x, y, ok := tr.delta(anchor, anchor); ok || x != 0 || y != 0 {
		t.Fatalf("no-op delta = (%d,%d,%v), want no movement", x, y, ok)
	}
}
