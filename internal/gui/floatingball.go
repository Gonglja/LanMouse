package gui

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	ballWindowWidth = 140
	ballRowHeight   = 32
	ballRowGap      = 5
	ballMsgHeight   = 13
	ballMargin      = 20
)

// floatingBallState tracks the transient send message shown under the
// floating device list.
type floatingBallState struct {
	mu    sync.Mutex
	gen   uint64
	timer *time.Timer
}

var (
	deviceRowIdleStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	deviceRowActiveStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8), s.Background(s.Palette.SurfaceHover),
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

// ballWindowHeight returns the height of the floating list with rows device
// rows and the optional message line below.
func ballWindowHeight(rows int, withMsg bool) int {
	if rows < 1 {
		rows = 1
	}
	h := rows*ballRowHeight + (rows-1)*ballRowGap
	if withMsg {
		h += ballRowGap + ballMsgHeight
	}
	return h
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
		Content:           ui.View(a.floatingBallView),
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

// ballSend sends files to one device and shows the result briefly.
func (a *App) ballSend(name string, files []string, send func([]string) error) {
	msg := fmt.Sprintf(tr("Sending %d item(s) to %s"), len(files), name)
	if err := send(files); err != nil {
		a.log.Warn("file drop rejected", "error", err)
		msg = err.Error()
	}
	a.showBallMsg(msg, 2500*time.Millisecond)
}

// deviceRow renders one connected device as a drag-and-drop target. While a
// transfer to it runs, a translucent accent fill sweeps across the row behind
// the name like a highlighter, with the percentage at the right.
func (a *App) deviceRow(name string, send func([]string) error) ui.Element {
	over := ui.NewSignal(false)
	return ui.ZStack().Style(s.Of(s.Width(s.Fill), s.Height(ballRowHeight), s.Justify(s.Start), s.Align(s.Center))).
		DragWindow().OnWindowDoubleClick(func() { a.chooseBallFiles(name) }).
		OnFileDragOver(func(v bool) {
			over.Set(v)
		}).OnFileDrop(func(files []string) {
		over.Set(false)
		a.ballSend(name, files, send)
	}).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8), s.Background(s.Palette.Surface)))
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
			if over.Get() {
				return s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal), s.Gap(5),
					s.Align(s.Center), s.Padding(0, 8), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
			}
			return s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal), s.Gap(5),
				s.Align(s.Center), s.Padding(0, 8), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		})).Children(func() {
			ui.Text("●").Style(s.Of(s.FontSize(7), s.TextColor(s.Palette.Accent)))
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
		ui.Text(name).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Grow(1), s.TextColor(s.Palette.TextMuted))).Style(s.SingleLine(true))
		if hint != "" {
			ui.Text(hint).Style(smallStyle).Style(s.SingleLine(true))
		}
	})
}

// floatingBallView renders the connected devices as floating drop targets.
func (a *App) floatingBallView() {
	// The window never takes focus, so keep the accent color active.
	ui.Current().SetThemes(appLightTheme(), appDarkTheme())
	// The root element paints the theme background by default; keep the
	// window clear so only the device rows are visible.
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent), s.Justify(s.End), s.Gap(ballRowGap), s.Cursor(s.CursorGrab))).
		DragWindow().OnWindowDoubleClick(func() {}).Children(func() {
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

// ballSendFor returns the send function for a device name.
func (a *App) ballSendFor(name string) func([]string) error {
	if a.isClient() {
		return a.sendFiles
	}
	return func(files []string) error { return a.sendFilesTo(files, name) }
}

// chooseBallFiles opens the system file dialog and sends the selected files
// to the device that was double-clicked.
func (a *App) chooseBallFiles(name string) {
	if name == "" {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.currentWindow(),
			Title:    tr("Choose files to send"),
			Multiple: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.ballSend(name, paths, a.ballSendFor(name))
	}()
}

// startFloatingBall is called by Run once the app is ready.
func (a *App) startFloatingBall() {
	a.syncFloatingBall()
}
