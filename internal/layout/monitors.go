package layout

import "github.com/lan-mouse/lan-mouse/serverconfig"

// Monitor is one screen placed in a virtual desktop in device pixels.
type Monitor struct {
	Name string
	X, Y int
	W, H int
}

// Right returns the right edge coordinate.
func (m Monitor) Right() int { return m.X + m.W }

// Bottom returns the bottom edge coordinate.
func (m Monitor) Bottom() int { return m.Y + m.H }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// MonitorsToLinks derives directional screen links from monitor rectangles.
// Two monitors are linked when a facing pair of edges touches exactly and the
// overlap along the shared edge is positive. Link intervals are expressed as
// fractions of each monitor's own edge length, so different resolutions map
// correctly.
func MonitorsToLinks(monitors []Monitor) []serverconfig.Link {
	var links []serverconfig.Link
	for _, a := range monitors {
		if a.Name == "" || a.W <= 0 || a.H <= 0 {
			continue
		}
		for _, b := range monitors {
			if b.Name == "" || b.Name == a.Name || b.W <= 0 || b.H <= 0 {
				continue
			}
			// Right side of a meets left side of b.
			if b.X == a.Right() {
				start := max(a.Y, b.Y)
				end := min(a.Bottom(), b.Bottom())
				if end > start {
					links = append(links, serverconfig.Link{
						Computer: a.Name, Side: serverconfig.Right, Target: b.Name,
						Src: serverconfig.Interval{Start: clamp01(float64(start-a.Y) / float64(a.H)), End: clamp01(float64(end-a.Y) / float64(a.H))},
						Dst: serverconfig.Interval{Start: clamp01(float64(start-b.Y) / float64(b.H)), End: clamp01(float64(end-b.Y) / float64(b.H))},
					})
				}
			}
			// Left side of a meets right side of b.
			if b.Right() == a.X {
				start := max(a.Y, b.Y)
				end := min(a.Bottom(), b.Bottom())
				if end > start {
					links = append(links, serverconfig.Link{
						Computer: a.Name, Side: serverconfig.Left, Target: b.Name,
						Src: serverconfig.Interval{Start: clamp01(float64(start-a.Y) / float64(a.H)), End: clamp01(float64(end-a.Y) / float64(a.H))},
						Dst: serverconfig.Interval{Start: clamp01(float64(start-b.Y) / float64(b.H)), End: clamp01(float64(end-b.Y) / float64(b.H))},
					})
				}
			}
			// Bottom side of a meets top side of b.
			if b.Y == a.Bottom() {
				start := max(a.X, b.X)
				end := min(a.Right(), b.Right())
				if end > start {
					links = append(links, serverconfig.Link{
						Computer: a.Name, Side: serverconfig.Bottom, Target: b.Name,
						Src: serverconfig.Interval{Start: clamp01(float64(start-a.X) / float64(a.W)), End: clamp01(float64(end-a.X) / float64(a.W))},
						Dst: serverconfig.Interval{Start: clamp01(float64(start-b.X) / float64(b.W)), End: clamp01(float64(end-b.X) / float64(b.W))},
					})
				}
			}
			// Top side of a meets bottom side of b.
			if b.Bottom() == a.Y {
				start := max(a.X, b.X)
				end := min(a.Right(), b.Right())
				if end > start {
					links = append(links, serverconfig.Link{
						Computer: a.Name, Side: serverconfig.Top, Target: b.Name,
						Src: serverconfig.Interval{Start: clamp01(float64(start-a.X) / float64(a.W)), End: clamp01(float64(end-a.X) / float64(a.W))},
						Dst: serverconfig.Interval{Start: clamp01(float64(start-b.X) / float64(b.W)), End: clamp01(float64(end-b.X) / float64(b.W))},
					})
				}
			}
		}
	}
	return links
}

// SnapMonitor returns the position of m snapped to the nearest edge alignment
// with any of the other monitors within threshold virtual pixels.
func SnapMonitor(m Monitor, others []Monitor, threshold int) (int, int) {
	if threshold <= 0 {
		return m.X, m.Y
	}
	nx, ny := m.X, m.Y
	bestX, bestY := threshold+1, threshold+1
	for _, o := range others {
		if o.Name == m.Name || o.W <= 0 || o.H <= 0 {
			continue
		}
		for _, c := range []int{o.X, o.Right(), o.X - m.W, o.Right() - m.W} {
			d := c - m.X
			if d < 0 {
				d = -d
			}
			if d <= threshold && d < bestX {
				bestX, nx = d, c
			}
		}
		for _, c := range []int{o.Y, o.Bottom(), o.Y - m.H, o.Bottom() - m.H} {
			d := c - m.Y
			if d < 0 {
				d = -d
			}
			if d <= threshold && d < bestY {
				bestY, ny = d, c
			}
		}
	}
	return nx, ny
}

// AutoArrange lays the monitors out in a horizontal row, preserving order,
// with the first monitor at the origin and all subsequent screens aligned to
// its top edge and touching the previous monitor.
func AutoArrange(monitors []Monitor) []Monitor {
	out := make([]Monitor, len(monitors))
	copy(out, monitors)
	x, y := 0, 0
	for i := range out {
		if out[i].W <= 0 {
			out[i].W = 1920
		}
		if out[i].H <= 0 {
			out[i].H = 1080
		}
		out[i].X = x
		out[i].Y = y
		x += out[i].W
	}
	return out
}
