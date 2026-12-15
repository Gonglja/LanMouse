package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lan-mouse/lan-mouse/internal/version"
)

func titleWord(s string) string {
	if s == "" {
		return s
	}
	r := []rune(strings.ToLower(s))
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// Run starts the MyGo desktop event loop and the management UI.
// When autoStart is true (launch at login), the window stays hidden in the
// tray and the core starts automatically in the last persisted mode.
func Run(autoStart bool) error {
	mygo.App.SetName("Lan Mouse")
	mygo.App.SetVersion(version.Version)
	mygo.App.SetLanguages("zh-Hans", "en")
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	a, err := New("")
	if err != nil {
		return err
	}
	mygo.App.OnLocaleChanged(func(tag string) {
		a.syncLocale(tag)
		a.refreshChrome()
	})

	mygo.App.OnSecondInstance(func(_ []string, _ string) { a.ShowWindow() })
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			a.ShowWindow()
		}
	})
	// Use an explicit empty application menu so no native menu bar is shown.
	mygo.App.SetMenu(mygo.NewMenu(nil))
	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) { a.Shutdown() })

	mygo.App.WhenReady(func() {
		if !autoStart {
			a.ShowWindow()
		}
		a.setupTray()
		a.registerShortcuts()
		go a.pollLoop()
		go a.updateLoop()
		if autoStart {
			a.startLastMode()
		}
	})
	if err := mygo.App.Run(); err != nil {
		a.Shutdown()
		return err
	}
	a.Shutdown()
	return nil
}

func (a *App) ShowWindow() {
	a.mu.Lock()
	w := a.win
	quitting := a.quitting
	a.mu.Unlock()
	if quitting {
		return
	}
	if w != nil && !w.IsDestroyed() {
		w.Show()
		w.Restore()
		w.Focus()
		return
	}
	w = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Lan Mouse",
		Width:           760,
		Height:          520,
		MinWidth:        600,
		MinHeight:       390,
		StateKey:        "lan-mouse-main",
		BackgroundColor: "light-dark(#f5f5f7, #1c1c1e)",
		Content:         ui.View(a.view),
	})
	a.mu.Lock()
	a.win = w
	a.mu.Unlock()
	w.OnClosed(func() {
		a.mu.Lock()
		if a.win == w {
			a.win = nil
		}
		a.mu.Unlock()
	})
	a.refreshSnapshot()
	a.snapMu.Lock()
	snap := a.snap
	a.snapMu.Unlock()
	w.Update(func() { a.applySnapshot(snap) })
}

func (a *App) setupTray() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: tr("Show Lan Mouse"), Click: func(*mygo.MenuItem, *mygo.Window) { a.ShowWindow() }},
		mygo.Separator(),
		{Label: tr("Start as Server"), Click: func(*mygo.MenuItem, *mygo.Window) { a.startFromUI("server") }},
		{Label: tr("Start as Client"), Click: func(*mygo.MenuItem, *mygo.Window) { a.startFromUI("client") }},
		{Label: tr("Stop Core"), Click: func(*mygo.MenuItem, *mygo.Window) { a.stopFromUI() }},
		mygo.Separator(),
		{Label: tr("Quit Lan Mouse"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "main", Icon: trayIconPNG(), IconIsTemplate: false, ToolTip: "Lan Mouse", Menu: menu,
	})
	if err != nil {
		a.log.Warn("system tray unavailable", "error", err)
		return
	}
	a.mu.Lock()
	a.tray = tray
	a.mu.Unlock()
	a.refreshSnapshot()
}

func (a *App) registerShortcuts() {
	err := mygo.GlobalShortcut.RegisterWith("CmdOrCtrl+Alt+Shift+D", mygo.GlobalShortcutOptions{
		ID: "show-lan-mouse", Description: tr("Show or focus Lan Mouse"),
	}, func() { a.ShowWindow() })
	if err != nil {
		a.log.Debug("global shortcut unavailable", "error", err)
	}
}

func trayIconPNG() []byte {
	const size = 32
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	accent := color.RGBA{R: 0x2f, G: 0x7d, B: 0xf6, A: 0xff}
	white := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			if dx*dx+dy*dy <= 14.5*14.5 {
				img.SetRGBA(x, y, accent)
			}
		}
	}
	// A simple mouse-arrow silhouette.
	pts := []image.Point{{10, 8}, {10, 23}, {14, 19}, {17, 25}, {20, 23}, {17, 18}, {22, 18}}
	for i := 0; i < len(pts)-2; i++ {
		fillTriangle(img, pts[0], pts[i+1], pts[i+2], white)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func fillTriangle(img *image.RGBA, a, b, c image.Point, col color.RGBA) {
	minX, maxX := min(a.X, b.X, c.X), max(a.X, b.X, c.X)
	minY, maxY := min(a.Y, b.Y, c.Y), max(a.Y, b.Y, c.Y)
	sign := func(p1, p2, p3 image.Point) int { return (p1.X-p3.X)*(p2.Y-p3.Y) - (p2.X-p3.X)*(p1.Y-p3.Y) }
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			p := image.Pt(x, y)
			d1, d2, d3 := sign(p, a, b), sign(p, b, c), sign(p, c, a)
			hasNeg := d1 < 0 || d2 < 0 || d3 < 0
			hasPos := d1 > 0 || d2 > 0 || d3 > 0
			if !(hasNeg && hasPos) {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

// refreshChrome rebuilds the application and tray menus after a language change.
func (a *App) refreshChrome() {
	a.mu.Lock()
	tray := a.tray
	a.tray = nil
	a.mu.Unlock()
	if tray != nil {
		tray.Destroy()
		a.setupTray()
	}
}
