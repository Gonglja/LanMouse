package gui

import (
	"fmt"
	"math"
	"strings"

	"github.com/Gonglja/LanMouse/internal/layout"
	dc "github.com/Gonglja/LanMouse/serverconfig"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	layoutMaxW     = 860
	layoutMaxH     = 300
	layoutPad      = 20
	layoutSnapDIP  = 8
	layoutCanvasHz = layoutMaxH + 2*layoutPad
)

func cloneMonitors(mons []layout.Monitor) []layout.Monitor {
	out := make([]layout.Monitor, len(mons))
	copy(out, mons)
	return out
}

// syncMachinesFromDisk reloads settings written by the core (for example the
// automatic client registration) into the GUI signals.
func (a *App) syncMachinesFromDisk() {
	if a.manager == nil || a.manager.File == "" {
		return
	}
	if err := a.manager.Values.Load(a.manager.File); err != nil {
		a.log.Warn("could not reload settings after client change", "error", err)
		return
	}
	a.loadSignals()
	a.rebuildComputers()
	a.reloadServerConfig()
	a.notice.Set(tr("Updated layout with newly connected clients."))
}

func (a *App) setMonitors(mons []layout.Monitor) {
	a.monitors.Set(cloneMonitors(mons))
	a.rebuildComputers()
}

// coreLocalShape returns the local display size when the core is running.
func (a *App) coreLocalShape() (int, int, bool) {
	a.mu.Lock()
	core := a.core
	a.mu.Unlock()
	if core != nil && core.Input != nil {
		r := core.Input.Shape()
		if r.Dx() > 0 && r.Dy() > 0 {
			return r.Dx(), r.Dy(), true
		}
	}
	return 0, 0, false
}

func (a *App) refreshMonitorResolutions() {
	mons := cloneMonitors(a.monitors.Peek())
	if w, h, ok := a.coreLocalShape(); ok {
		local := a.computerName.Peek()
		for i := range mons {
			if strings.EqualFold(mons[i].Name, local) {
				mons[i].W, mons[i].H = w, h
			}
		}
		a.setMonitors(mons)
		a.notice.Set(tr("Monitor resolutions refreshed."))
		return
	}
	a.notice.Set(tr("Start the server to detect the local resolution."))
}

func (a *App) autoArrangeLayout() {
	mons := layout.AutoArrange(cloneMonitors(a.monitors.Peek()))
	a.setMonitors(mons)
	a.notice.Set(tr("Monitors arranged in a row."))
}

func (a *App) removeMonitorFromLayout(name string) {
	mons := cloneMonitors(a.monitors.Peek())
	out := make([]layout.Monitor, 0, len(mons))
	for _, m := range mons {
		if !strings.EqualFold(m.Name, name) {
			out = append(out, m)
		}
	}
	a.setMonitors(out)
	a.notice.Set(fmt.Sprintf(tr("Removed %s from the layout."), name))
}

func (a *App) placeUnplacedComputer(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	mons := cloneMonitors(a.monitors.Peek())
	for _, m := range mons {
		if strings.EqualFold(m.Name, name) {
			a.notice.Set(fmt.Sprintf(tr("%s is already on the layout."), name))
			return
		}
	}
	w, h := 1920, 1080
	if strings.EqualFold(name, a.computerName.Peek()) {
		if lw, lh, ok := a.coreLocalShape(); ok {
			w, h = lw, lh
		}
	}
	x, y := 0, 0
	if len(mons) > 0 {
		rightIdx := 0
		for i := 1; i < len(mons); i++ {
			if mons[i].X+mons[i].W > mons[rightIdx].X+mons[rightIdx].W {
				rightIdx = i
			}
		}
		r := mons[rightIdx]
		x, y = r.X+r.W, r.Y
	}
	mons = append(mons, layout.Monitor{Name: name, X: x, Y: y, W: w, H: h})
	a.setMonitors(mons)
	a.notice.Set(fmt.Sprintf(tr("Placed %s on the layout."), name))
}

func (a *App) commitMonitorMove(name string, nx, ny int) {
	mons := cloneMonitors(a.monitors.Peek())
	idx := -1
	for i := range mons {
		if strings.EqualFold(mons[i].Name, name) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	m := mons[idx]
	m.X, m.Y = nx, ny
	others := make([]layout.Monitor, 0, len(mons)-1)
	for i, o := range mons {
		if i != idx {
			others = append(others, o)
		}
	}
	m.X, m.Y = layout.ResolvePosition(m, others, a.snapThreshold())
	mons[idx] = m
	a.setMonitors(mons)
}

// snapThreshold converts the magnetic snap distance from DIP to virtual pixels.
func (a *App) snapThreshold() int {
	threshold := 1
	if a.canvasScale > 0 {
		threshold = int(math.Ceil(float64(layoutSnapDIP) / float64(a.canvasScale)))
	}
	if threshold < 1 {
		threshold = 1
	}
	return threshold
}

func (a *App) dropComputerOnCanvas(name string, at ui.Point) {
	lx, ly, ok := a.canvasEl.WindowToLocal(at.X, at.Y)
	if !ok {
		return
	}
	mons := cloneMonitors(a.monitors.Peek())
	for _, m := range mons {
		if strings.EqualFold(m.Name, name) {
			a.notice.Set(fmt.Sprintf(tr("%s is already on the layout."), name))
			return
		}
	}
	if len(mons) > 0 {
		minX, minY, _, _ := monitorBounds(mons)
		vx := minX + int(math.Round(float64(lx-float32(layoutPad))/float64(a.canvasScale)))
		vy := minY + int(math.Round(float64(ly-float32(layoutPad))/float64(a.canvasScale)))
		w, h := 1920, 1080
		if strings.EqualFold(name, a.computerName.Peek()) {
			if lw, lh, ok := a.coreLocalShape(); ok {
				w, h = lw, lh
			}
		}
		m := layout.Monitor{Name: name, X: vx - w/2, Y: vy - h/2, W: w, H: h}
		m.X, m.Y = layout.ResolvePosition(m, mons, a.snapThreshold())
		mons = append(mons, m)
		a.setMonitors(mons)
		a.notice.Set(fmt.Sprintf(tr("Placed %s on the layout."), name))
		return
	}
	a.placeUnplacedComputer(name)
}

func monitorBounds(mons []layout.Monitor) (minX, minY, maxX, maxY int) {
	if len(mons) == 0 {
		return 0, 0, 1, 1
	}
	minX, minY = mons[0].X, mons[0].Y
	maxX, maxY = mons[0].X+mons[0].W, mons[0].Y+mons[0].H
	for _, m := range mons[1:] {
		if m.X < minX {
			minX = m.X
		}
		if m.Y < minY {
			minY = m.Y
		}
		if m.X+m.W > maxX {
			maxX = m.X + m.W
		}
		if m.Y+m.H > maxY {
			maxY = m.Y + m.H
		}
	}
	return minX, minY, maxX, maxY
}

func (a *App) applyLayoutToConfig() {
	mons := cloneMonitors(a.monitors.Peek())
	if len(mons) == 0 {
		a.notice.Set(tr("No monitors are placed on the layout."))
		return
	}
	if w, h, ok := a.coreLocalShape(); ok {
		local := a.computerName.Peek()
		for i := range mons {
			if strings.EqualFold(mons[i].Name, local) {
				mons[i].W, mons[i].H = w, h
			}
		}
	}
	v := a.manager.Values
	v.SaveMonitors(mons)
	for _, m := range mons {
		if m.Name != "" {
			v.Set("computer_"+m.Name+"/name", m.Name)
		}
	}
	if err := a.manager.Save(); err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.monitors.Set(cloneMonitors(mons))

	var cur *dc.Config
	var err error
	if text := strings.TrimSpace(a.serverConfig.Peek()); text != "" {
		cur, err = dc.Parse(strings.NewReader(text))
	}
	if cur == nil || err != nil {
		cur = dc.New()
		for _, line := range hotkeyLinesOf(a.hotkeyRows.Peek()) {
			if h, e := dc.ParseHotkeyRule(line); e == nil {
				cur.Hotkeys = append(cur.Hotkeys, h)
			}
		}
	}
	gen := dc.New()
	for _, m := range mons {
		if m.Name != "" && !gen.IsComputer(m.Name) {
			_ = gen.AddComputer(m.Name)
		}
	}
	gen.Links = layout.MonitorsToLinks(mons)
	cur.Computers = gen.Computers
	cur.Links = gen.Links
	text := cur.Format()
	a.serverConfig.Set(text)
	if err := a.writeServerConfig(text); err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.syncHotkeySignalFromText(text)

	applied := false
	if parsed, err := dc.Parse(strings.NewReader(text)); err == nil {
		a.mu.Lock()
		core := a.core
		a.mu.Unlock()
		if core != nil && core.Server != nil {
			core.Server.UpdateConfig(parsed)
			applied = true
		}
	}
	a.rebuildComputers()
	if applied {
		a.notice.Set(tr("Layout applied and active on the running server."))
	} else {
		a.notice.Set(tr("Screen layout written to the server configuration."))
	}
}

func (a *App) resetGridSignals() {}

const (
	layoutZoomMin = 0.2
	layoutZoomMax = 5
)

// adjustLayoutZoom multiplies the layout canvas zoom, clamped to a useful range.
func (a *App) adjustLayoutZoom(factor float32) {
	if factor <= 0 || math.IsNaN(float64(factor)) || math.IsInf(float64(factor), 0) {
		return
	}
	z := a.layoutZoom.Peek()
	if z <= 0 {
		z = 1
	}
	z *= factor
	if z < layoutZoomMin {
		z = layoutZoomMin
	}
	if z > layoutZoomMax {
		z = layoutZoomMax
	}
	a.layoutZoom.Set(z)
}

func (a *App) resetLayoutZoom() { a.layoutZoom.Set(1) }

func layoutZoomPercent(z float32) string {
	if z <= 0 {
		z = 1
	}
	return fmt.Sprintf("%d%%", int(math.Round(float64(z)*100)))
}

// monitorCanvas renders the free-form monitor arrangement canvas.
func (a *App) monitorCanvas() {
	mons := a.monitors.Get()
	if len(mons) == 0 {
		ui.Text(tr("No monitors placed yet. Add one from the unplaced computers below.")).Style(mutedStyle)
		return
	}
	minX, minY, maxX, maxY := monitorBounds(mons)
	bw, bh := maxX-minX, maxY-minY
	if bw < 1 {
		bw = 1
	}
	if bh < 1 {
		bh = 1
	}
	scale := float32(layoutMaxW) / float32(bw)
	if sy := float32(layoutMaxH) / float32(bh); sy < scale {
		scale = sy
	}
	if scale > 1 {
		scale = 1
	}
	if scale < 0.02 {
		scale = 0.02
	}
	zoom := a.layoutZoom.Get()
	if zoom <= 0 {
		zoom = 1
	}
	scale *= zoom
	if scale < 0.01 {
		scale = 0.01
	}
	a.canvasMinX, a.canvasMinY, a.canvasScale = minX, minY, scale

	canvas := ui.Box().
		Style(
			s.Width(s.Fill),
			s.Height(float32(layoutCanvasHz)),
			s.Radius(8),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Overflow(s.Clip),
		).
		OnScroll(func(ev ui.ScrollEvent) bool {
			_, dy := ev.Distance()
			if dy == 0 {
				return false
			}
			a.adjustLayoutZoom(float32(math.Exp(-float64(dy) * 0.003)))
			return true
		}).
		OnPinch(func(pn ui.Pinch) {
			if pn.Scale > 0 {
				a.adjustLayoutZoom(pn.Scale)
			}
		}).
		OnDrop(func(name string, at ui.Point) { a.dropComputerOnCanvas(name, at) })
	a.canvasEl = canvas
	canvas.Children(func() {
		for _, mon := range mons {
			mon := mon
			left := float32(layoutPad) + float32(mon.X-minX)*scale
			top := float32(layoutPad) + float32(mon.Y-minY)*scale
			w := float32(mon.W) * scale
			h := float32(mon.H) * scale
			if w < 54 {
				w = 54
			}
			if h < 40 {
				h = 40
			}
			isLocal := strings.EqualFold(mon.Name, a.computerName.Peek())
			offset := ui.NewSignal(ui.Point{})
			box := ui.Column().
				Style(
					s.Position(s.Absolute),
					s.Left(left), s.Top(top), s.Width(w), s.Height(h),
					s.Padding(6), s.Gap(1), s.Radius(8),
					s.Background(s.Palette.Surface),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
					s.Cursor(s.CursorGrab),
				).
				Children(func() {
					ui.Text(mon.Name).Style(s.Of(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true)))
					ui.Textf("%d×%d", mon.W, mon.H).Style(smallStyle)
					if isLocal {
						ui.Text(tr("SERVER")).Style(s.Of(s.FontSize(9), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent)))
					}
				})
			box.Draggable(offset, ui.DraggableOptions{
				OnSettle: func(at ui.Point) {
					dx := int(math.Round(float64(at.X) / float64(scale)))
					dy := int(math.Round(float64(at.Y) / float64(scale)))
					a.commitMonitorMove(mon.Name, mon.X+dx, mon.Y+dy)
				},
			}).ContextMenu(func(m *ui.Menu) {
				m.Item(tr("Remove from layout")).Danger().OnClick(func() { a.removeMonitorFromLayout(mon.Name) })
			})
		}
	})
}

// saveComputersAndLayout persists settings and the computer list, then applies
// the monitor layout to server.yaml and hot-updates a running server.
func (a *App) saveComputersAndLayout() {
	if len(a.monitors.Peek()) == 0 {
		a.notice.Set(tr("No monitors are placed on the layout."))
		return
	}
	if err := a.applySettingsFromSignals(); err != nil {
		a.notice.Set(err.Error())
		a.log.Error("could not save settings", "error", err)
		return
	}
	a.applyLayoutToConfig()
}

// computersList renders every configured computer together with its layout
// state. Unplaced rows can be dragged onto the canvas above or placed with the
// Place button.
func (a *App) computersList() {
	names := a.computers.Get()
	placed := map[string]bool{}
	for _, m := range a.monitors.Get() {
		if m.Name != "" {
			placed[strings.ToLower(m.Name)] = true
		}
	}
	local := a.computerName.Get()
	if len(names) == 0 {
		ui.Text(tr("No computers configured yet. Add one above.")).Style(mutedStyle)
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		for _, name := range names {
			name := name
			isLocal := strings.EqualFold(local, name)
			onLayout := placed[strings.ToLower(name)]
			row := ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)))
			if !onLayout {
				row = row.Style(s.Cursor(s.CursorGrab)).Drag(name)
			}
			row.Children(func() {
				ui.Column().Style(s.Of(s.Gap(2), s.Grow(1))).Children(func() {
					ui.Text(name).Style(s.FontWeight(s.Bold))
					ui.Text(func() string {
						role := tr("Remote client computer")
						if isLocal {
							role = tr("This is the local server computer")
						}
						state := tr("Not on the layout")
						if onLayout {
							state = tr("On the layout")
						}
						return role + " · " + state
					}).Style(smallStyle)
				})
				if isLocal {
					ui.Badge(tr("SERVER")).Style(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
				}
				if onLayout {
					secondaryAction(tr("Remove from layout"), nil, func() { a.removeMonitorFromLayout(name) })
				} else {
					secondaryAction(tr("Place"), nil, func() { a.placeUnplacedComputer(name) })
				}
				secondaryAction(tr("Set as server"), func() bool { return isLocal }, func() { a.setServerComputer(name) })
				dangerAction(tr("Remove"), func() { a.removeComputer(name) })
			})
		}
	})
}
