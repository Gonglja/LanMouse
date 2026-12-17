package gui

import (
	"strings"
	"unicode"

	"github.com/Gonglja/LanMouse/internal/version"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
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
		// Apply the interface language stored in the settings file, since the
		// language no longer depends on MyGo's own locale file.
		if a.lang != nil {
			if tag := normalizeLang(a.lang.Peek()); tag != normalizeLang(mygo.App.Locale()) {
				mygo.App.SetLocale(tag)
			}
		}
		// Apply the app icon (Dock on macOS, default window/taskbar icon on
		// Windows and Linux).
		if err := mygo.App.Dock.SetIcon(appIconPNG); err != nil {
			a.log.Debug("app icon unavailable", "error", err)
		}
		if !autoStart {
			a.ShowWindow()
		}
		a.setupTray()
		a.registerShortcuts()
		a.startFloatingBall()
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
		Title:     "Lan Mouse",
		Width:     760,
		Height:    520,
		MinWidth:  600,
		MinHeight: 390,
		StateKey:  "lan-mouse-main",
		// Hide the native title bar and its controls: the page header draws
		// its own minimize and close buttons (no maximize) in the top right.
		// The acrylic/glass vibrancy shows wherever the page paints
		// translucently, giving the window its frosted look.
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		DisableMaximize:   true,
		Transparent:       true,
		Vibrancy:          mygo.VibrancyGlass,
		Content:           ui.View(a.view),
	})
	if err := w.SetIcon(appIconPNG); err != nil {
		a.log.Debug("window icon unavailable", "error", err)
	}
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
		{Label: tr("Quit"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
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
