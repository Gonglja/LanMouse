package layout

import (
	"math"
	"testing"

	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestMonitorsToLinksRightLeftDifferentResolutions(t *testing.T) {
	monitors := []Monitor{
		{Name: "server", X: 0, Y: 0, W: 2560, H: 1440},
		{Name: "laptop", X: 2560, Y: 360, W: 1920, H: 1080},
	}
	links := MonitorsToLinks(monitors)
	if len(links) != 2 {
		t.Fatalf("links = %+v, want 2 directional links", links)
	}
	var right *serverconfig.Link
	for i := range links {
		if links[i].Computer == "server" && links[i].Side == serverconfig.Right {
			right = &links[i]
		}
	}
	if right == nil || right.Target != "laptop" {
		t.Fatalf("missing right link: %+v", links)
	}
	// server's 1440 high edge, laptop spans y 360..1440 -> src [360/1440, 1]
	if !near(right.Src.Start, 0.25) || !near(right.Src.End, 1.0) {
		t.Fatalf("src = %+v", right.Src)
	}
	// full height of laptop -> dst [0, 1]
	if !near(right.Dst.Start, 0) || !near(right.Dst.End, 1) {
		t.Fatalf("dst = %+v", right.Dst)
	}
}

func TestMonitorsToLinksPartialOverlap(t *testing.T) {
	monitors := []Monitor{
		{Name: "a", X: 0, Y: 0, W: 1000, H: 1000},
		{Name: "b", X: 1000, Y: 500, W: 500, H: 500},
	}
	links := MonitorsToLinks(monitors)
	if len(links) != 2 {
		t.Fatalf("links = %d, want 2", len(links))
	}
	for _, l := range links {
		if l.Computer == "a" && l.Side == serverconfig.Right {
			if !near(l.Src.Start, 0.5) || !near(l.Src.End, 1.0) {
				t.Fatalf("src = %+v", l.Src)
			}
			if !near(l.Dst.Start, 0) || !near(l.Dst.End, 1) {
				t.Fatalf("dst = %+v", l.Dst)
			}
		}
	}
}

func TestMonitorsToLinksVertical(t *testing.T) {
	monitors := []Monitor{
		{Name: "top", X: 0, Y: 0, W: 1920, H: 1080},
		{Name: "bottom", X: 960, Y: 1080, W: 1000, H: 800},
	}
	links := MonitorsToLinks(monitors)
	if len(links) != 2 {
		t.Fatalf("links = %+v", links)
	}
	for _, l := range links {
		if l.Computer == "top" && l.Side == serverconfig.Bottom {
			if !near(l.Src.Start, 0.5) || !near(l.Src.End, 1.0) {
				t.Fatalf("src = %+v", l.Src)
			}
			if !near(l.Dst.Start, 0) || !near(l.Dst.End, 0.96) {
				t.Fatalf("dst = %+v", l.Dst)
			}
		}
	}
}

func TestMonitorsToLinksNoTouch(t *testing.T) {
	monitors := []Monitor{
		{Name: "a", X: 0, Y: 0, W: 1920, H: 1080},
		{Name: "b", X: 2000, Y: 0, W: 1920, H: 1080},
	}
	if links := MonitorsToLinks(monitors); len(links) != 0 {
		t.Fatalf("expected no links, got %+v", links)
	}
}

func TestSnapMonitor(t *testing.T) {
	other := []Monitor{{Name: "server", X: 0, Y: 0, W: 1920, H: 1080}}
	m := Monitor{Name: "client", X: 1915, Y: 40, W: 1600, H: 900}
	x, y := SnapMonitor(m, other, 10)
	if x != 1920 {
		t.Fatalf("snapped x = %d, want 1920", x)
	}
	if y != 40 {
		t.Fatalf("y should stay 40, got %d", y)
	}
}

func TestAutoArrange(t *testing.T) {
	in := []Monitor{
		{Name: "a", X: 50, Y: 99, W: 1920, H: 1080},
		{Name: "b", X: 0, Y: 0, W: 2560, H: 1440},
	}
	out := AutoArrange(in)
	if out[0].X != 0 || out[0].Y != 0 || out[1].X != 1920 || out[1].Y != 0 {
		t.Fatalf("unexpected arrangement: %+v", out)
	}
	if out[1].W != 2560 || out[1].H != 1440 {
		t.Fatalf("dimensions changed: %+v", out[1])
	}
}

func TestResolvePositionSnapAvoidsOverlap(t *testing.T) {
	other := []Monitor{{Name: "server", X: 0, Y: 0, W: 1000, H: 1000}}
	m := Monitor{Name: "client", X: 990, Y: 100, W: 1000, H: 1000}
	x, y := ResolvePosition(m, other, 10)
	if x != 1000 || y != 100 {
		t.Fatalf("resolved = (%d, %d), want (1000, 100)", x, y)
	}
	got := m
	got.X, got.Y = x, y
	if overlapsAny(got, other) {
		t.Fatalf("resolved position still overlaps: %+v", got)
	}
}

func TestResolvePositionPushesOverlapToNearestEdge(t *testing.T) {
	other := []Monitor{{Name: "server", X: 0, Y: 0, W: 1920, H: 1080}}
	m := Monitor{Name: "client", X: 1900, Y: 100, W: 1600, H: 900}
	x, y := ResolvePosition(m, other, 10)
	if x != 1920 || y != 100 {
		t.Fatalf("resolved = (%d, %d), want (1920, 100)", x, y)
	}
}

func TestResolvePositionPrefersLeftWhenCloser(t *testing.T) {
	other := []Monitor{{Name: "server", X: 0, Y: 0, W: 1000, H: 1000}}
	m := Monitor{Name: "client", X: 5, Y: 400, W: 200, H: 200}
	x, y := ResolvePosition(m, other, 10)
	if x != -200 || y != 400 {
		t.Fatalf("resolved = (%d, %d), want (-200, 400)", x, y)
	}
}

func TestResolvePositionSkipsBlockedCandidate(t *testing.T) {
	others := []Monitor{
		{Name: "a", X: 0, Y: 0, W: 1000, H: 1000},
		{Name: "b", X: 1000, Y: 0, W: 1000, H: 1000},
	}
	m := Monitor{Name: "client", X: 900, Y: 900, W: 200, H: 200}
	x, y := ResolvePosition(m, others, 10)
	got := m
	got.X, got.Y = x, y
	if overlapsAny(got, others) {
		t.Fatalf("resolved = (%d, %d) overlaps: %+v", x, y, got)
	}
	if x != 900 || y != 1000 {
		t.Fatalf("resolved = (%d, %d), want (900, 1000)", x, y)
	}
}

func TestResolvePositionTouchingIsNotOverlap(t *testing.T) {
	other := []Monitor{{Name: "server", X: 0, Y: 0, W: 1000, H: 1000}}
	m := Monitor{Name: "client", X: 1000, Y: 100, W: 1000, H: 1000}
	x, y := ResolvePosition(m, other, 10)
	if x != 1000 || y != 100 {
		t.Fatalf("resolved = (%d, %d), want (1000, 100)", x, y)
	}
}
