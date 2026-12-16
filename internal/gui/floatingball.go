package gui

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	ballWindowWidth  = 200
	ballHeaderHeight = 20
	ballRowHeight    = 32
	ballRowGap       = 5
	ballMsgHeight    = 13
	ballMargin       = 20
	ballCardPadding  = 6
	ballDoubleClick  = 450 * time.Millisecond
	ballDragSlop     = 5
)

// floatingBallState tracks the transient send message shown under the
// floating device list.
type floatingBallState struct {
	mu    sync.Mutex
	gen   uint64
	timer *time.Timer
}

var (
	// deviceRowIdleStyle sizes the placeholder row to one fixed row height;
	// Height(Fill) here would stretch it across the whole window below the
	// status header in the empty state. The translucent background reads as
	// glass over the acrylic backdrop.
	deviceRowIdleStyle = s.Of(s.Width(s.Fill), s.Height(float32(ballRowHeight)), s.Radius(8), s.Background(s.Palette.Background.Alpha(0.30)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center))
	deviceRowActiveStyle = s.Of(s.Width(s.Fill), s.Height(float32(ballRowHeight)), s.Radius(8), s.Background(s.Palette.SurfaceHover),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
)

// deviceRowCount returns how many rows the floating list shows. It is always
// at least one so that the empty or disconnected state stays visible.
func (a *App) deviceRowCount() int {
	if a.isClient() {
		return 1
	}
	n := len(a.connectedClients.Peek())
	if n < 1 {
		return 1
	}
	return n
}

// activeTransfersOf returns the transfers that are still running.
func activeTransfersOf(transfers []filetransfer.Progress) []filetransfer.Progress {
	var out []filetransfer.Progress
	for _, p := range transfers {
		if p.State == filetransfer.TransferActive {
			out = append(out, p)
		}
	}
	return out
}

// countActiveTransfers returns how many transfers are still running.
func countActiveTransfers(transfers []filetransfer.Progress) int {
	n := 0
	for _, p := range transfers {
		if p.State == filetransfer.TransferActive {
			n++
		}
	}
	return n
}

// ballWindowHeight returns the height of the frosted card: its padding, the
// status header, rows device rows and the optional message line below.
func ballWindowHeight(rows int, withMsg bool) int {
	if rows < 1 {
		rows = 1
	}
	h := ballCardPadding*2 + ballHeaderHeight + ballRowGap + rows*ballRowHeight + (rows-1)*ballRowGap
	if withMsg {
		h += ballRowGap + ballMsgHeight
	}
	return h
}

// sortClientNames orders clients by the user's saved order; devices not
// seen before are appended alphabetically at the end.
func sortClientNames(clients, order []string) []string {
	pos := map[string]int{}
	for i, n := range order {
		pos[n] = i
	}
	out := append([]string(nil), clients...)
	sort.SliceStable(out, func(i, j int) bool {
		pi, oki := pos[out[i]]
		pj, okj := pos[out[j]]
		switch {
		case oki && okj:
			return pi < pj
		case oki:
			return true
		case okj:
			return false
		}
		return out[i] < out[j]
	})
	return out
}

// orderedClients returns the connected clients in the user's saved order.
func (a *App) orderedClients() []string {
	a.ballMu.Lock()
	defer a.ballMu.Unlock()
	return sortClientNames(a.connectedClients.Peek(), a.ballOrder)
}

// ballToggleSelect flips name's membership in the batch selection set.
func (a *App) ballToggleSelect(name string) {
	a.ballMu.Lock()
	if a.ballSel == nil {
		a.ballSel = map[string]bool{}
	}
	if a.ballSel[name] {
		delete(a.ballSel, name)
	} else {
		a.ballSel[name] = true
	}
	a.ballMu.Unlock()
	a.ballSelRev.Set(a.ballSelRev.Peek() + 1)
}

// ballSelection returns a copy of the current selection set; reading the
// revision signal first makes callers reactive to selection changes.
func (a *App) ballSelection() map[string]bool {
	a.ballSelRev.Get()
	a.ballMu.Lock()
	defer a.ballMu.Unlock()
	out := make(map[string]bool, len(a.ballSel))
	for n := range a.ballSel {
		out[n] = true
	}
	return out
}

// ballRowSelected reports whether a device row is in the batch selection.
func (a *App) ballRowSelected(name string) bool {
	return a.ballSelection()[name]
}

// ballSelectedOrdered returns the selected device names in display order.
func (a *App) ballSelectedOrdered() []string {
	sel := a.ballSelection()
	if len(sel) == 0 {
		return nil
	}
	var out []string
	for _, n := range a.orderedClients() {
		if sel[n] {
			out = append(out, n)
		}
	}
	return out
}

// ballTargets returns the devices a send should go to: the selection plus
// the row the gesture started on, deduplicated in display order.
func (a *App) ballTargets(name string) []string {
	seen := map[string]bool{tr("Server"): true}
	var out []string
	add := func(n string) {
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	if a.isClient() {
		return []string{""}
	}
	for _, n := range a.ballSelectedOrdered() {
		add(n)
	}
	add(name)
	if len(out) == 0 {
		return []string{name}
	}
	return out
}

// deviceProgress returns the share of the active transfer that targets name,
// or -1 when no transfer is running for it. On the client every active
// transfer is with the server.
func (a *App) deviceProgress(name string, transfers []filetransfer.Progress) float64 {
	client := a.isClient()
	for _, p := range transfers {
		if client || p.Peer == name {
			return transferPercent(p)
		}
	}
	return -1
}

func (a *App) ballWindow() *mygo.Window {
	a.ballMu.Lock()
	defer a.ballMu.Unlock()
	return a.ballWin
}

func (a *App) runOnBallWindow(fn func()) {
	w := a.ballWindow()
	if w == nil || w.IsDestroyed() {
		return
	}
	w.Update(fn)
}

// syncFloatingBall creates or closes the floating device list according to
// the saved setting. It is a no-op before the MyGo application is ready.
func (a *App) syncFloatingBall() {
	if !mygo.App.IsReady() {
		return
	}
	enabled := a.floatingBall.Peek()
	w := a.ballWindow()
	if !enabled {
		if w != nil && !w.IsDestroyed() {
			a.closeFloatingBall()
		}
		return
	}
	if w != nil && !w.IsDestroyed() {
		return
	}
	a.ballMsg.Set("")
	h := ballWindowHeight(a.deviceRowCount(), false)
	work := mygo.Screen.PrimaryDisplay().WorkArea
	x := work.X + work.Width - ballWindowWidth - ballMargin
	y := work.Y + work.Height - h - ballMargin
	w = mygo.NewWindow(mygo.WindowOptions{
		Width:             ballWindowWidth,
		Height:            h,
		X:                 x,
		Y:                 y,
		Frameless:         true,
		Transparent:       true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		DisableShadow:     true,
		// Frosted glass: on Windows 11 the acrylic backdrop blurs the
		// desktop behind the window; the translucent card below completes
		// the look and stays readable where backdrops are unavailable.
		// CornerRadius makes DWM clip the window and its backdrop to a
		// rounded shape, so the area outside the corners is truly
		// transparent instead of showing square acrylic.
		Vibrancy:     mygo.VibrancyGlass,
		CornerRadius: 14,
		Content:      ui.View(a.floatingBallView),
	})
	a.ballMu.Lock()
	a.ballWin = w
	a.ballMu.Unlock()
	w.OnClosed(func() {
		a.ballMu.Lock()
		if a.ballWin == w {
			a.ballWin = nil
		}
		a.ballMu.Unlock()
	})
}

func (a *App) closeFloatingBall() {
	a.cancelBallMsg()
	a.ballMu.Lock()
	w := a.ballWin
	a.ballWin = nil
	a.ballMu.Unlock()
	if w != nil && !w.IsDestroyed() {
		w.Close()
	}
}

// resizeBallWindow fits the floating window to its current rows and message
// while keeping it anchored to the bottom-right corner.
func (a *App) resizeBallWindow() {
	w := a.ballWindow()
	if w == nil || w.IsDestroyed() {
		return
	}
	h := ballWindowHeight(a.deviceRowCount(), a.ballMsg.Peek() != "")
	b := w.Bounds()
	if b.Width == ballWindowWidth && b.Height == h {
		return
	}
	right, bottom := b.X+b.Width, b.Y+b.Height
	w.SetBounds(mygo.Rectangle{X: right - ballWindowWidth, Y: bottom - h, Width: ballWindowWidth, Height: h})
}

// relayoutBallWindow resizes the floating window after the connected device
// list changes.
func (a *App) relayoutBallWindow() {
	a.runOnBallWindow(func() { a.resizeBallWindow() })
}

func (a *App) cancelBallMsg() {
	a.ballState.mu.Lock()
	a.ballState.gen++
	if a.ballState.timer != nil {
		a.ballState.timer.Stop()
		a.ballState.timer = nil
	}
	a.ballState.mu.Unlock()
}

// showBallMsg displays message under the device rows for a short while.
func (a *App) showBallMsg(msg string, delay time.Duration) {
	a.cancelBallMsg()
	a.ballState.mu.Lock()
	a.ballState.gen++
	gen := a.ballState.gen
	a.ballState.timer = time.AfterFunc(delay, func() {
		a.ballState.mu.Lock()
		current := a.ballState.gen
		a.ballState.mu.Unlock()
		if current != gen {
			return
		}
		a.runOnBallWindow(func() {
			a.ballMsg.Set("")
			a.resizeBallWindow()
		})
	})
	a.ballState.mu.Unlock()
	a.runOnBallWindow(func() {
		a.ballMsg.Set(msg)
		a.resizeBallWindow()
	})
}

// ballSendMulti sends files to several devices at once and reports the
// outcome in one message line. An empty name means the server (client role).
func (a *App) ballSendMulti(names []string, files []string) {
	if len(names) == 0 {
		return
	}
	var ok []string
	var fails []string
	for _, n := range names {
		var err error
		if a.isClient() {
			err = a.sendFiles(files)
		} else {
			err = a.sendFilesTo(files, n)
		}
		if err != nil {
			fails = append(fails, n+": "+err.Error())
			a.log.Warn("batch send failed", "device", n, "error", err)
			continue
		}
		if n != "" {
			ok = append(ok, n)
		}
	}
	var msg string
	switch {
	case len(fails) > 0:
		msg = strings.Join(fails, " · ")
	case a.isClient():
		msg = fmt.Sprintf(tr("Sent %d item(s)"), len(files))
	case len(ok) == 1:
		msg = fmt.Sprintf(tr("Sending %d item(s) to %s"), len(files), ok[0])
	default:
		msg = fmt.Sprintf(tr("Sending %d item(s) to %d devices"), len(files), len(ok))
	}
	a.showBallMsg(msg, 2500*time.Millisecond)
}

// rowGesture is the per-row pointer state for drag-to-reorder, selection
// and the manual double click.
type rowGesture struct {
	mu         sync.Mutex
	pressed    bool
	dragging   bool
	skipClick  bool
	lastToggle bool
	windowY    float32
	lastTap    time.Time
}

// rowPointer handles the gestures of one device row: a drag reorders the
// rows live, a double click sends to the selection plus this row, and a
// plain click (pressed and released without dragging) toggles the row's
// membership in the batch selection.
func (a *App) rowPointer(name string, ev ui.PointerEvent, st *rowGesture) {
	switch ev.Kind {
	case ui.PointerPress:
		st.mu.Lock()
		now := time.Now()
		dbl := now.Sub(st.lastTap) < ballDoubleClick
		prevToggle := st.lastToggle
		st.lastTap = now
		st.pressed = true
		st.dragging = false
		st.skipClick = dbl
		st.lastToggle = false
		st.windowY = ev.Window.Y
		st.mu.Unlock()
		if dbl {
			// The first click already toggled the selection on release; undo
			// that so a double click sends without changing the selection.
			if prevToggle {
				a.ballToggleSelect(name)
			}
			a.ballSelectAndSend(name)
		}
	case ui.PointerMove:
		st.mu.Lock()
		pressed, dragging, y0 := st.pressed, st.dragging, st.windowY
		st.mu.Unlock()
		if !pressed || a.isClient() {
			return
		}
		dy := ev.Window.Y - y0
		if !dragging {
			if math.Abs(float64(dy)) < ballDragSlop {
				return
			}
			st.mu.Lock()
			st.dragging = true
			st.mu.Unlock()
		}
		step := float32(ballRowHeight + ballRowGap)
		for dy >= step/2 {
			if !a.ballSwap(name, 1) {
				break
			}
			dy -= step
		}
		for dy <= -step/2 {
			if !a.ballSwap(name, -1) {
				break
			}
			dy += step
		}
		st.mu.Lock()
		st.windowY = ev.Window.Y - dy
		st.mu.Unlock()
	case ui.PointerRelease:
		st.mu.Lock()
		toggle := st.pressed && !st.dragging && !st.skipClick
		st.pressed = false
		st.dragging = false
		st.skipClick = false
		st.lastToggle = toggle && !a.isClient()
		st.mu.Unlock()
		if toggle && !a.isClient() {
			a.ballToggleSelect(name)
		}
	case ui.PointerCancel:
		st.mu.Lock()
		st.pressed = false
		st.dragging = false
		st.skipClick = false
		st.lastToggle = false
		st.mu.Unlock()
	}
}

// ballSwap moves name one row down (+1) or up (-1) in the order; it reports
// whether the swap happened.
func (a *App) ballSwap(name string, dir int) bool {
	a.ballMu.Lock()
	// Sort under the lock we already hold: orderedClients takes ballMu itself,
	// so calling it here would deadlock the UI thread.
	order := sortClientNames(a.connectedClients.Peek(), a.ballOrder)
	at := -1
	for i, n := range order {
		if n == name {
			at = i
			break
		}
	}
	to := at + dir
	if at < 0 || to < 0 || to >= len(order) {
		a.ballMu.Unlock()
		return false
	}
	order[at], order[to] = order[to], order[at]
	a.ballOrder = order
	values := a.manager.Values
	values.Set(config.KeyCoreBallDeviceOrder, strings.Join(order, ","))
	saveErr := a.manager.Save()
	a.ballMu.Unlock()
	if saveErr != nil {
		a.log.Warn("could not save device order", "error", saveErr)
	}
	a.connectedClients.Set(order)
	return true
}

// ballMove is ballSwap kept for API clarity at call sites that nudge a row.
func (a *App) ballMove(name string, dir int) { a.ballSwap(name, dir) }

// ballSelectAndSend opens the file dialog and sends the chosen files to the
// batch selection plus the row that was double-clicked.
func (a *App) ballSelectAndSend(name string) {
	targets := a.ballTargets(name)
	a.runOnBallWindow(func() {})
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.currentWindow(),
			Title:    tr("Choose files to send"),
			Multiple: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.showBallMsg(fmt.Sprintf(tr("Sending %d item(s)"), len(paths)), 1500*time.Millisecond)
		a.ballSendMulti(targets, paths)
	}()
}

// deviceRow renders one connected device as a drag-and-drop target with
// three gestures: drag vertically to reorder, click to toggle batch
// selection, double click to open the file dialog. While a transfer to it
// runs, a translucent accent fill sweeps across the row behind the name.
func (a *App) deviceRow(name string, send func([]string) error) ui.Element {
	over := ui.NewSignal(false)
	gesture := &rowGesture{}
	return ui.ZStack().Style(s.Of(s.Width(s.Fill), s.Height(ballRowHeight), s.Justify(s.Start), s.Align(s.Center))).
		OnPointer(func(ev ui.PointerEvent) { a.rowPointer(name, ev, gesture) }).
		OnFileDragOver(func(v bool) {
			over.Set(v)
		}).OnFileDrop(func(files []string) {
		over.Set(false)
		a.ballSendMulti(a.ballTargets(name), files)
	}).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8), s.Background(s.Palette.Background.Alpha(0.30))))
		// Highlighter fill: sweeps left to right with the transfer.
		ui.Row().Style(s.Dynamic(func() s.Attr {
			percent := a.deviceProgress(name, a.activeTransfers.Get())
			if percent < 0 {
				return s.Of(s.Width(0), s.Height(0))
			}
			if percent < 0.02 {
				percent = 0.02
			}
			return s.Of(s.Width(float32(ballWindowWidth)*float32(percent)), s.Height(s.Fill), s.Radius(8),
				s.Background(s.Palette.Accent.Alpha(0.32)))
		}))
		ui.Row().Style(s.Dynamic(func() s.Attr {
			base := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal), s.Gap(5),
				s.Align(s.Center), s.Padding(0, 8), s.Radius(8), s.BorderWidth(1))
			if over.Get() {
				return s.Of(base, s.BorderColor(s.Palette.Accent))
			}
			if a.ballRowSelected(name) {
				return s.Of(base, s.BorderColor(s.Palette.Accent.Alpha(0.45)), s.Background(s.Palette.Accent.Alpha(0.10)))
			}
			return s.Of(base, s.BorderColor(s.Palette.Border))
		})).Children(func() {
			// Batch-selection check box; the whole row toggles on click.
			ui.Box().Style(s.Dynamic(func() s.Attr {
				base := s.Of(s.Width(13), s.Height(13), s.Radius(4), s.NoShrink(true), s.BorderWidth(1),
					s.Align(s.Center), s.Justify(s.Center))
				if a.ballRowSelected(name) {
					return s.Of(base, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent))
				}
				return s.Of(base, s.Background(s.Palette.Background), s.BorderColor(s.Palette.BorderStrong))
			})).Children(func() {
				ui.Show(func() bool { return a.ballRowSelected(name) }, func() {
					ui.Text("✓").Style(s.Of(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText)))
				})
			})
			// Online status dot.
			ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.Background(s.Palette.Success)))
			ui.Text(name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Grow(1))).Style(s.SingleLine(true))
			ui.Show(func() bool { return over.Get() }, func() {
				ui.Text(tr("Drop here")).Style(smallStyle)
			}, func() {
				ui.Show(func() bool {
					return a.deviceProgress(name, a.activeTransfers.Get()) >= 0
				}, func() {
					ui.Text(func() string {
						percent := a.deviceProgress(name, a.activeTransfers.Get())
						if percent < 0 {
							percent = 0
						}
						return fmt.Sprintf("%d%%", int(math.Round(percent*100)))
					}).Style(s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent)))
				}, func() {
					ui.Text("⇩").Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
				})
			})
		})
	})
}

// devicePlaceholderRow renders a non-droppable row for the empty or
// disconnected state.
func (a *App) devicePlaceholderRow(name, hint string) ui.Element {
	return ui.Row().Style(deviceRowIdleStyle).Children(func() {
		ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.Margin(0, 2), s.Background(s.Palette.TextMuted)))
		ui.Text(name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Grow(1), s.TextColor(s.Palette.TextMuted))).Style(s.SingleLine(true))
		if hint != "" {
			ui.Text(hint).Style(smallStyle).Style(s.SingleLine(true))
		}
	})
}

// floatingBallView renders the connected devices as floating drop targets
// under a compact status header: a green dot, the device count, and the
// batch selection count while any rows are checked.
func (a *App) floatingBallView() {
	// Follow the main window's appearance mode and accent.
	a.applyBallTheme()
	// The root element paints the theme background by default; keep the
	// window clear so only the device rows are visible.
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface.Alpha(0.60)), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(ballCardPadding), s.Justify(s.End), s.Gap(ballRowGap), s.Cursor(s.CursorGrab))).
		DragWindow().OnWindowDoubleClick(func() {}).Children(func() {
		// Status header. It also carries the window drag handle.
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(ballHeaderHeight), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, 4))).Children(func() {
			ui.Box().Style(s.Of(s.Width(7), s.Height(7), s.Radius(4), s.Background(func() s.Color {
				if a.isClient() {
					if a.serverOnline.Get() {
						return s.Palette.Success
					}
					return s.Palette.TextMuted
				}
				if len(a.connectedClients.Get()) > 0 {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(tr("Devices")).Style(s.Of(s.FontSize(11), s.FontWeight(s.Semibold)))
			ui.Text(func() string {
				sel := a.ballSelection()
				if !a.isClient() && len(sel) > 0 {
					return fmt.Sprintf(tr("%d selected"), len(sel))
				}
				if a.isClient() {
					return tr("server")
				}
				return fmt.Sprintf(tr("%d online"), len(a.connectedClients.Get()))
			}).Style(smallStyle)
			ui.Spacer()
		})
		if a.isClient() {
			ui.Show(func() bool { return a.serverOnline.Get() }, func() {
				a.deviceRow(tr("Server"), a.sendFiles)
			}, func() {
				a.devicePlaceholderRow(tr("Server"), tr("Not connected."))
			})
		} else {
			ui.Show(func() bool { return len(a.connectedClients.Get()) == 0 }, func() {
				a.devicePlaceholderRow(tr("No computers connected"), "")
			}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(ballRowGap))).Children(func() {
					ui.For(a.connectedClients, func(name string) string { return name }, func(name string) {
						n := name
						a.deviceRow(n, func(files []string) error { return a.sendFilesTo(files, n) })
					})
				})
			})
		}
		ui.Show(func() bool { return a.ballMsg.Get() != "" }, func() {
			ui.Text(a.ballMsg.Get()).Style(smallStyle).Style(s.SingleLine(true))
		})
	})
}

// startFloatingBall is called by Run once the app is ready.
func (a *App) startFloatingBall() {
	a.syncFloatingBall()
}
