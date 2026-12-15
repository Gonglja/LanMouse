package gui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lan-mouse/lan-mouse/internal/layout"
)

func TestLayoutZoomControlsAndWheel(t *testing.T) {
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a.setMonitors([]layout.Monitor{{Name: "local", X: 0, Y: 0, W: 1920, H: 1080}})
	tt := ui.NewTester(a.view, 1000, 700)
	defer tt.Close()
	if err := tt.Click("Screen layout"); err != nil {
		t.Fatalf("open layout page: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	base := a.canvasScale
	if base <= 0 {
		t.Fatalf("canvas scale = %v", base)
	}
	if err := tt.Click("+"); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	if z := a.layoutZoom.Peek(); z <= 1 {
		t.Fatalf("zoom after + = %v", z)
	}
	if a.canvasScale <= base {
		t.Fatalf("canvas scale did not grow: %v -> %v", base, a.canvasScale)
	}
	if err := tt.Click("Reset zoom"); err != nil {
		t.Fatalf("click reset zoom: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	if z := a.layoutZoom.Peek(); z != 1 {
		t.Fatalf("zoom after reset = %v", z)
	}
	r := a.canvasEl.Bounds()
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 40)
	if z := a.layoutZoom.Peek(); z >= 1 {
		t.Fatalf("zoom after wheel down = %v", z)
	}
	a.layoutZoom.Set(100)
	a.adjustLayoutZoom(1)
	if z := a.layoutZoom.Peek(); z != layoutZoomMax {
		t.Fatalf("zoom clamp max = %v", z)
	}
	a.layoutZoom.Set(0)
	a.adjustLayoutZoom(0.001)
	if z := a.layoutZoom.Peek(); z != layoutZoomMin {
		t.Fatalf("zoom clamp min = %v", z)
	}
}
