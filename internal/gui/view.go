package gui

import (
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/Gonglja/LanMouse/internal/hotkey"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/version"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

var (
	// Translucent surfaces let the acrylic/glass backdrop show through;
	// the sidebar keeps a bit more opacity for readability.
	rootStyle    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal))
	sidebarStyle = s.Of(s.Width(200), s.Height(s.Fill), s.Padding(14, 12), s.Gap(14), s.Background(s.Palette.Surface.Alpha(0.62)), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	mainStyle    = s.Of(s.Grow(1), s.Height(s.Fill), s.Direction(s.Vertical), s.Background(s.Transparent))
	// A slim strip instead of a page header: no title, just the drag
	// handle with the window menu icon at the top right.
	topBarStyle    = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(6, 10, 6, 24), s.Justify(s.End))
	windowBtnStyle = s.Of(s.Width(38), s.Height(30), s.Radius(8), s.Padding(0), s.Justify(s.Center), s.Align(s.Center), s.FontSize(13), s.FontWeight(s.Medium),
		s.TextColor(s.Palette.TextMuted), s.Background(s.Transparent),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text)))
	scrollStyle      = s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(8, 24, 28))
	contentStyle     = s.Of(s.Width(s.Fill), s.Gap(20))
	cardStyle        = s.Of(s.Width(s.Fill), s.Padding(20, 22), s.Gap(12), s.Radius(22), s.Background(s.Palette.Surface.Alpha(0.72)), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	rowStyle         = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	rowWrapStyle     = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Wrap(true))
	stepBtnStyle     = s.Of(s.Width(32), s.Padding(0), s.Justify(s.Center))
	titleStyle       = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	headingStyle     = s.Of(s.FontSize(15), s.FontWeight(s.Semibold))
	mutedStyle       = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	smallStyle       = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	sectionStyle     = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
	statusPill       = s.Of(s.Direction(s.Horizontal), s.Gap(7), s.Align(s.Center), s.Padding(5, 13), s.Radius(999), s.Background(s.Palette.Success.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.Success.Alpha(0.3)))
	gridCellStyle    = s.Of(s.Grow(1), s.Padding(10), s.Gap(6), s.Radius(10), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	dragCardStyle    = s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(4), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorGrab))
	monoStyle        = s.Of(s.Font("monospace"), s.FontSize(12))
	transferBarStyle = s.Of(s.Width(s.Fill), s.Padding(16, 22), s.Gap(10), s.Radius(22), s.Background(s.Palette.Surface.Alpha(0.72)), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	transferRowStyle = s.Of(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4))

	// Flat sidebar navigation: idle items are quiet, the active page gets a
	// soft accent pill, as in the redesigned look.
	navItemIdle = s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10), s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent), s.TextColor(s.Palette.TextMuted), s.FontSize(13), s.FontWeight(s.Medium),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)))
	navItemActive = s.Of(navItemIdle, s.Background(s.Palette.Accent.Alpha(0.10)), s.BorderColor(s.Palette.Accent.Alpha(0.28)), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))

	settingListStyle    = s.Of(s.Width(s.Fill), s.Gap(0))
	settingRowStyle     = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(16), s.Align(s.Center), s.PaddingY(7))
	settingControlStyle = s.Of(s.Width(200), s.NoShrink(true), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8))
	settingWideControl  = s.Of(settingControlStyle, s.Width(260))

	// The role switch is a segmented control: a recessed track holding two
	// equal segments that share its width, so neither can spill past the
	// frame.
	roleSwitchStyle = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(2), s.Padding(2), s.Radius(10), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	roleTabStyle    = s.Of(s.Width(0), s.Grow(1), s.NoShrink(false), s.MaxLines(1), s.Padding(5, 6), s.Radius(8), s.BorderWidth(0), s.Justify(s.Center), s.FontSize(12))
	roleTabActive   = s.Of(roleTabStyle, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontWeight(s.Semibold), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
	roleTabIdle     = s.Of(roleTabStyle, s.Background(s.Palette.Background), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))
)

// accentPresets are the accent colors offered by the Appearance settings.
// Each carries the value it shows in the light and in the dark theme; the
// theme derives hover, pressed, selection and focus shades from it.
var accentPresets = []struct {
	name        string
	light, dark s.Color
}{
	{"indigo", s.Hex("#5b6bf0"), s.Hex("#6d7dff")},
	{"teal", s.Hex("#0e9f8a"), s.Hex("#2dd4bf")},
	{"amber", s.Hex("#d97706"), s.Hex("#f5a524")},
	{"rose", s.Hex("#d64570"), s.Hex("#f26d8d")},
	{"violet", s.Hex("#8b5cf6"), s.Hex("#a78bfa")},
}

func normalizeAccent(v string) string {
	for _, p := range accentPresets {
		if v == p.name {
			return v
		}
	}
	return "indigo"
}

func accentColor(name string, dark bool) s.Color {
	for _, p := range accentPresets {
		if p.name == name {
			if dark {
				return p.dark
			}
			return p.light
		}
	}
	return s.Color{}
}

// themeGuard guards the package-level accent name the theme builders read.
var themeGuard sync.Mutex
var themeAccentName = "indigo"

// buildAppTheme assembles one of the app's own themes. The palette follows
// the redesigned look: a warm gray ground, plain white surfaces in the light
// theme, deep neutral surfaces in the dark one, and the chosen accent.
func buildAppTheme(dark bool, accent string) *ui.Theme {
	th := &ui.Theme{Dark: dark}
	if dark {
		th.Background = s.Hex("#131418")
		th.Surface = s.Hex("#1c1e24")
		th.SurfaceHover = s.Hex("#282b33")
		th.SurfacePressed = s.Hex("#2e323b")
		th.Border = s.RGBA(255, 255, 255, 0.08)
		th.Text = s.Hex("#eceef2")
		th.TextMuted = s.Hex("#99a0ad")
		th.Danger = s.Hex("#ff6369")
		th.Warning = s.Hex("#ffb224")
		th.Success = s.Hex("#3dd68c")
		th.Scrollbar = s.RGBA(255, 255, 255, 0.30)
	} else {
		th.Background = s.Hex("#f5f6f8")
		th.Surface = s.Hex("#ffffff")
		th.SurfaceHover = s.Hex("#eceef2")
		th.SurfacePressed = s.Hex("#e2e4e9")
		th.Border = s.RGBA(18, 24, 38, 0.08)
		th.Text = s.Hex("#1a1d24")
		th.TextMuted = s.Hex("#697080")
		th.Danger = s.Hex("#e5484d")
		th.Warning = s.Hex("#e79215")
		th.Success = s.Hex("#1fa56e")
		th.Scrollbar = s.RGBA(0, 0, 0, 0.25)
	}
	if a := accentColor(normalizeAccent(accent), dark); a.IsSet() {
		th = th.WithAccent(a)
	}
	// Keep the accent at full strength when the window goes inactive so
	// primary buttons stay recognizable.
	th.InactiveAccent = th.Accent
	th.Radius = 10
	return th
}

func appLightTheme() *ui.Theme {
	themeGuard.Lock()
	defer themeGuard.Unlock()
	return buildAppTheme(false, themeAccentName)
}

func appDarkTheme() *ui.Theme {
	themeGuard.Lock()
	defer themeGuard.Unlock()
	return buildAppTheme(true, themeAccentName)
}

func normalizeThemeMode(v string) string {
	switch v {
	case "light", "dark":
		return v
	}
	return "system"
}

// mustSVG parses one of the embedded nav icons; the data is static, so a
// parse failure is a programming error.
func mustSVG(data string) *ui.SVG {
	svg, err := ui.ParseSVG([]byte(data))
	if err != nil {
		panic(err)
	}
	return svg
}

// brandBitmap decodes the embedded app icon once for the sidebar brand.
var brandBitmap = sync.OnceValue(func() *ui.Bitmap {
	bmp, err := ui.DecodeBitmap(appIconPNG)
	if err != nil {
		return nil
	}
	return bmp
})

// The sidebar navigation icons, drawn as 24×24 strokes that inherit the
// text color of the item they sit in.
var (
	navIconOverview  = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/></svg>`)
	navIconComputers = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/></svg>`)
	navIconFiles     = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12m0 0l-4-4m4 4l4-4"/><path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/></svg>`)
	navIconHotkeys   = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M6 14h.01M18 14h.01M9 14h6"/></svg>`)
	navIconSettings  = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1-1.6 1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.6-1 1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3h.1a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5h.1a1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9v.1a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/></svg>`)
	navIconSecurity  = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2l8 4v6c0 5-3.5 8.5-8 10-4.5-1.5-8-5-8-10V6z"/></svg>`)
	navIconLogs      = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 17l6-6-6-6M12 19h8"/></svg>`)
)

// primaryAction, secondaryAction and dangerAction keep buttons consistent:
// at most one primary action per card, plain buttons for everything else and
// a red label for destructive actions.
func primaryAction(label string, disabled func() bool, onClick func()) {
	btn := ui.PrimaryButton(label)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	btn.OnClick(onClick)
}

func secondaryAction(label string, disabled func() bool, onClick func()) {
	btn := ui.Button(label)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	btn.OnClick(onClick)
}

func dangerAction(label string, onClick func()) {
	ui.Button(label).Style(s.TextColor(s.Palette.Danger)).OnClick(onClick)
}

func stepButton(label string, onClick func()) {
	ui.Button(label).Style(stepBtnStyle).OnClick(onClick)
}

// saveBar renders the shared bottom-of-page save row: one primary save
// button followed by the page notice. Only the hotkey editor still uses it —
// its form needs an explicit submit; every other page saves automatically
// when its values change.
func (a *App) saveBar(onClick func()) {
	ui.Row().Style(rowStyle).Children(func() {
		primaryAction(tr("Save hotkey"), nil, onClick)
		ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
	})
}

func modeName(v string) string {
	if v == "client" {
		return tr("Client")
	}
	return tr("Server")
}

func themeModeName(v string) string {
	switch v {
	case "light":
		return tr("Light")
	case "dark":
		return tr("Dark")
	}
	return tr("Follow system")
}

func accentDisplayName(v string) string {
	switch normalizeAccent(v) {
	case "teal":
		return tr("Teal")
	case "amber":
		return tr("Amber")
	case "rose":
		return tr("Rose")
	case "violet":
		return tr("Violet")
	}
	return tr("Indigo")
}

func optionName(v string) string {
	if v == "" {
		return tr("(empty)")
	}
	return v
}

func receiveModeName(v string) string {
	switch filetransfer.NormalizeReceiveMode(v) {
	case filetransfer.ReceiveModeConfirm:
		return tr("Ask before keeping received files")
	case filetransfer.ReceiveModeForce:
		return tr("Force receive into a folder")
	default:
		return tr("Receive into inbox automatically")
	}
}

func (a *App) view() {
	a.applyTheme()
	_ = a.langRev.Get()
	// The window body runs once; reactive Show rebuilds the workspace when
	// the top-left role tab changes.
	ui.Show(func() bool { return a.role == nil || a.role.Get() != "client" }, func() { a.workspace("server") }, func() { a.workspace("client") })
	ui.Shortcut(ui.Cmd, ui.Key1, func() { a.page.Set("overview") })
	ui.Shortcut(ui.Cmd, ui.Key2, func() {
		if a.isServer() {
			a.page.Set("computers")
		} else if a.isClient() {
			a.page.Set("settings")
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key3, func() {
		if a.isServer() {
			a.page.Set("hotkeys")
		} else if a.isClient() {
			a.page.Set("security")
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key4, func() {
		if a.isClient() {
			a.page.Set("logs")
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key5, func() { a.page.Set("settings") })
	ui.Shortcut(ui.Cmd, ui.Key6, func() { a.page.Set("security") })
	ui.Shortcut(ui.Cmd, ui.Key7, func() { a.page.Set("logs") })
}

// applyTheme rebuilds both app themes from the current accent and applies
// them at once. Theme mode "system" follows the desktop appearance;
// "light" and "dark" pin the window to one appearance.
func (a *App) applyTheme() {
	name := "indigo"
	if a != nil && a.uiAccent != nil {
		name = normalizeAccent(a.uiAccent.Peek())
	}
	themeGuard.Lock()
	themeAccentName = name
	themeGuard.Unlock()
	light, dark := appLightTheme(), appDarkTheme()
	mode := "system"
	if a != nil && a.uiThemeMode != nil {
		mode = normalizeThemeMode(a.uiThemeMode.Peek())
	}
	switch mode {
	case "light":
		ui.Current().SetTheme(light)
	case "dark":
		ui.Current().SetTheme(dark)
	default:
		ui.Current().SetThemes(light, dark)
	}
	// The floating device window has a context of its own; keep it on the
	// same appearance mode and accent as the main window.
	a.runOnBallWindow(func() { a.applyBallTheme() })
}

// applyBallTheme applies the appearance mode to the floating device window.
func (a *App) applyBallTheme() {
	light, dark := appLightTheme(), appDarkTheme()
	mode := "system"
	if a != nil && a.uiThemeMode != nil {
		mode = normalizeThemeMode(a.uiThemeMode.Peek())
	}
	switch mode {
	case "light":
		ui.Current().SetTheme(light)
	case "dark":
		ui.Current().SetTheme(dark)
	default:
		ui.Current().SetThemes(light, dark)
	}
}

func (a *App) workspace(role string) {
	ui.Row().Style(rootStyle).Children(func() {
		a.sidebar(role)
		ui.Column().Style(mainStyle).Children(func() {
			a.topBar()
			a.transferBar()
			ui.ScrollView().Style(scrollStyle).Children(func() {
				ui.Column().Style(contentStyle).Children(func() {
					ui.Show(func() bool { return a.page.Get() == "overview" }, a.overviewView)
					if role == "server" {
						ui.Show(func() bool { return a.page.Get() == "computers" }, a.computersView)
						ui.Show(func() bool { return a.page.Get() == "hotkeys" }, a.hotkeysView)
					}
					ui.Show(func() bool { return a.page.Get() == "files" }, a.fileTransferView)
					ui.Show(func() bool { return a.page.Get() == "settings" }, a.settingsView)
					ui.Show(func() bool { return a.page.Get() == "security" }, a.securityView)
					ui.Show(func() bool { return a.page.Get() == "logs" }, a.logsView)
				})
			})
		})
	})
}

func (a *App) sidebar(role string) {
	ui.Column().Style(sidebarStyle).Children(func() {
		// Brand block, as in the redesign: an accent logo chip with the app
		// name and version beside it.
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Padding(4, 8))).Children(func() {
			// Just the app icon itself, no colored chip around it.
			if bmp := brandBitmap(); bmp != nil {
				ui.Image(bmp).Style(s.Of(s.Width(30), s.Height(30), s.Radius(8), s.NoShrink(true)))
			} else {
				ui.Text("🐁").Style(s.Of(s.FontSize(22)))
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(0))).Children(func() {
				ui.Text("Lan Mouse").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true)))
				ui.Text(fmt.Sprintf("%s v%s", tr("Keyboard & mouse sharing"), version.Version)).Style(smallStyle)
			})
		})
		a.roleTabs()
		// Flat navigation without section headers: one quiet item per page,
		// the current page highlighted with a soft accent pill.
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Gap(2))).Children(func() {
			a.navItem("overview", navIconOverview, tr("Console"))
			if role == "server" {
				a.navItem("computers", navIconComputers, tr("Computers"))
			}
			a.navItem("files", navIconFiles, tr("File transfer"))
			if role == "server" {
				a.navItem("hotkeys", navIconHotkeys, tr("Hotkeys"))
			}
			a.navItem("settings", navIconSettings, tr("Settings"))
			a.navItem("security", navIconSecurity, tr("Security"))
			a.navItem("logs", navIconLogs, tr("Logs"))
		})
	})
}

// navItem is one entry of the flat sidebar navigation, drawn as a button
// with radio semantics so assistive technology sees the selection. The icon
// inherits the item's text color, so it follows the active state.
func (a *App) navItem(id string, icon *ui.SVG, label string) {
	ui.Button("").
		Role(ui.RoleRadio).
		Checked(func() bool { return a.page.Get() == id }).
		Label(label).
		Style(s.Dynamic(func() s.Attr {
			if a.page.Get() == id {
				return navItemActive
			}
			return navItemIdle
		})).
		OnClick(func() { a.page.Set(id) }).
		Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Icon(icon).Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true)))
				ui.Text(label).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true)))
			})
		})
}

// roleTabs renders the server/client switch at the top-left of the window.
func (a *App) roleTabs() {
	ui.Row().Style(roleSwitchStyle).Role(ui.RoleRadioGroup).Label(tr("Role")).Children(func() {
		a.roleTab("server", tr("Server"))
		a.roleTab("client", tr("Client"))
	})
}

func (a *App) roleTab(role, label string) {
	ui.Button(label).
		Role(ui.RoleRadio).
		Checked(func() bool { return a.role.Get() == role }).
		Style(s.Dynamic(func() s.Attr {
			if a.role.Get() == role {
				return roleTabActive
			}
			return roleTabIdle
		})).
		OnClick(func() { a.setRole(role) })
}

func (a *App) topBar() {
	// No page title: the strip carries only the drag handle and the
	// window menu icon; the run controls and status live in the Console.
	ui.Row().Style(topBarStyle).DragWindow().Children(func() {
		a.windowControls()
	})
}

var (
	windowIconMinimize = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 12h14"/></svg>`)
	windowIconClose    = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>`)
)

// windowControls renders minimize and close as two small bare icons at the
// top right, without any button background or border; maximize is omitted.
func (a *App) windowControls() {
	bare := func(icon *ui.SVG, label string, onClick func()) {
		ui.Button("").
			Label(label).
			Style(s.Of(s.Width(26), s.Height(26), s.Padding(0), s.Radius(6), s.Justify(s.Center), s.Align(s.Center),
				s.TextColor(s.Palette.TextMuted), s.Background(s.Transparent), s.BorderWidth(0),
				s.Hover(s.Background(s.Transparent), s.TextColor(s.Palette.Text)),
				s.Pressed(s.Background(s.Transparent), s.TextColor(s.Palette.Text)))).
			Children(func() {
				ui.Icon(icon).Style(s.Of(s.Width(12), s.Height(12), s.NoShrink(true)))
			}).
			OnClick(onClick)
	}
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(2), s.Align(s.Center))).Children(func() {
		bare(windowIconMinimize, tr("Minimize"), func() {
			if w := a.currentWindow(); w != nil && !w.IsDestroyed() {
				w.Minimize()
			}
		})
		bare(windowIconClose, tr("Close"), func() {
			if w := a.currentWindow(); w != nil && !w.IsDestroyed() {
				w.Close()
			}
		})
	})
}

// runControls renders the Start/Stop buttons for the current role.
func (a *App) runControls() {
	ui.Show(func() bool { return a.isServer() }, func() {
		primaryAction(tr("Start"), func() bool { return a.running.Get() || a.busy.Load() }, func() { a.startFromUI("server") })
	}, func() {
		primaryAction(tr("Start"), func() bool { return a.running.Get() || a.busy.Load() }, func() { a.startFromUI("client") })
	})
	secondaryAction(tr("Stop"), func() bool { return !a.coreActive.Get() }, a.stopFromUI)
}

func card(title string, body func()) {
	ui.Column().Style(cardStyle).Children(func() {
		if title != "" {
			ui.Text(title).Style(headingStyle)
		}
		body()
	})
}

// fileDropRow renders a drag-and-drop send target. Files or folders dragged
// from the OS file manager are handed to send.
func (a *App) fileDropRow(name, hint string, send func([]string) error) ui.Element {
	dropOver := ui.NewSignal(false)
	result := ui.NewSignal("")
	return ui.Row().Style(s.Dynamic(func() s.Attr {
		if dropOver.Get() {
			return s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Padding(12, 14), s.Radius(10), s.BorderWidth(2), s.BorderColor(s.Palette.Accent), s.Background(s.Palette.SurfaceHover))
		}
		return s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Padding(12, 14), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background))
	})).OnFileDragOver(func(over bool) { dropOver.Set(over) }).OnFileDrop(func(files []string) {
		result.Set("")
		if err := send(files); err != nil {
			a.log.Warn("file drop rejected", "error", err)
			result.Set(err.Error())
			return
		}
		a.notice.Set("")
		result.Set(fmt.Sprintf(tr("Sent %d item(s) to %s"), len(files), name))
	}).Children(func() {
		ui.Text("⇩").Style(s.Of(s.FontSize(18), s.TextColor(s.Palette.Accent)))
		ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
			ui.Text(name).Style(s.Of(s.FontWeight(s.Medium)))
			ui.Text(func() string {
				if msg := result.Get(); msg != "" {
					return msg
				}
				return hint
			}).Style(smallStyle)
		})
		ui.Text(tr("Drop files here")).Style(smallStyle)
	})
}

func (a *App) fileTransferView() {
	card(tr("Send files"), func() {
		ui.Text(tr("Drag files or folders from your computer and drop them onto a target below.")).Style(mutedStyle)
		if a.isClient() {
			a.fileDropRow(tr("Server"), tr("Drop files here to send them to the server."), func(files []string) error { return a.sendFiles(files) })
			return
		}
		ui.Show(func() bool { return len(a.connectedClients.Get()) == 0 }, func() {
			ui.Text(tr("No computers connected. Start the server and connect a client to send files.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.connectedClients, func(name string) string { return name }, func(name string) {
					n := name
					a.fileDropRow(n, fmt.Sprintf(tr("Drop files here to send to %s."), n), func(files []string) error { return a.sendFilesTo(files, n) })
				})
			})
		})
	})
	card(tr("Received files"), func() {
		ui.Text(tr("Files received from other computers stay in this inbox for this session. Drag an item out to save a copy.")).Style(mutedStyle)
		ui.Show(func() bool { return len(a.receivedFiles.Get()) == 0 }, func() {
			ui.Text(tr("No files received yet.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.receivedFiles, func(rf filetransfer.ReceivedFile) string {
					return fmt.Sprintf("%d", rf.ID)
				}, func(rf filetransfer.ReceivedFile) {
					if rf.Pending {
						id := rf.ID
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
							ui.Text("?").Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent)))
							ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
								ui.Text(fmt.Sprintf(tr("From %s"), rf.Peer)).Style(s.Of(s.FontWeight(s.Medium)))
								ui.Text(receivedFileNames(rf.Files)).Style(smallStyle).Style(s.SingleLine(true))
								ui.Text(tr("Pending confirmation")).Style(smallStyle)
							})
							primaryAction(tr("Accept"), nil, func() { a.acceptReceivedFile(id) })
							secondaryAction(tr("Reject"), nil, func() { a.rejectReceivedFile(id) })
						})
						return
					}
					data, err := transfer.FileData(rf.Files...)
					if err != nil {
						return
					}
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorGrab))).DragData(data).Children(func() {
						ui.Text("⇧").Style(s.Of(s.FontSize(16), s.TextColor(s.Palette.Accent)))
						ui.Column().Style(s.Of(s.Grow(1), s.Gap(2))).Children(func() {
							ui.Text(fmt.Sprintf(tr("From %s"), rf.Peer)).Style(s.Of(s.FontWeight(s.Medium)))
							ui.Text(receivedFileNames(rf.Files)).Style(smallStyle).Style(s.SingleLine(true))
						})
						ui.Text(tr("Drag to save")).Style(smallStyle)
					})
				})
			})
		})
	})
}

func (a *App) transferBar() {
	ui.Show(func() bool { return len(a.transfers.Get()) > 0 }, func() {
		ui.Column().Style(transferBarStyle).Children(func() {
			ui.Text(tr("File transfers")).Style(sectionStyle)
			ui.For(a.transfers, func(p filetransfer.Progress) string {
				return fmt.Sprintf("%s:%d", p.Direction, p.ID)
			}, func(p filetransfer.Progress) {
				a.transferRow(p)
			})
		})
	})
}

func (a *App) transferRow(p filetransfer.Progress) {
	ui.Column().Style(transferRowStyle).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Text(transferDirectionLabel(p)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium)))
			ui.Text(transferDetailLabel(p)).Style(smallStyle)
			ui.Spacer()
			if p.Current != "" && p.State == filetransfer.TransferActive {
				ui.Text(p.Current).Style(smallStyle).Style(s.SingleLine(true))
			}
			if p.State == filetransfer.TransferActive {
				secondaryAction(tr("Cancel"), nil, func() { a.cancelTransfer(p.ID) })
			}
		})
		ui.ProgressBar(func() float64 { return transferPercent(p) }).Style(s.Of(s.Width(s.Fill), s.Height(8))).Label(tr("File transfers"))
	})
}

func (a *App) toggleRow(label, desc string, sig *ui.Signal[bool]) {
	a.toggleRowChange(label, desc, sig, nil)
}

func (a *App) toggleRowChange(label, desc string, sig *ui.Signal[bool], onChange func()) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
		ui.Column().Style(s.Of(s.Gap(2), s.Grow(1))).Children(func() {
			ui.Text(label)
			if desc != "" {
				ui.Text(desc).Style(mutedStyle)
			}
		})
		sw := ui.Switch(sig, "").Label(label)
		if onChange != nil {
			sw.OnChange(onChange)
		}
	})
}

func (a *App) overviewView() {
	if a.isClient() {
		a.clientOverviewView()
		return
	}
	a.serverOverviewView()
}

func (a *App) serverOverviewView() {
	card(tr("Core status"), func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
			ui.Box().Style(s.Of(s.Width(12), s.Height(12), s.Radius(6), s.Background(func() s.Color {
				if a.running.Get() {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(a.status).Style(s.Of(s.FontSize(19), s.FontWeight(s.Bold)))
			ui.Spacer()
			a.runControls()
		})
	})
	card(tr("Session"), func() {
		a.detailRow(tr("Computer name"), func() {
			ui.Text(func() string {
				if n := strings.TrimSpace(a.computerName.Get()); n != "" {
					return n
				}
				return "—"
			}).Selectable()
		})
		a.detailRow(tr("Connected clients"), func() { ui.Text(a.clientsText) })
		a.detailRow(tr("Active computer"), func() { ui.Text(a.activeText) })
		ui.Show(func() bool { return a.notice.Get() != "" }, func() {
			ui.Text(a.notice).Style(smallStyle)
		})
	})
	card(tr("Network"), func() {
		a.detailRow(tr("Local IP addresses"), func() {
			ui.Text(func() string {
				if ips := a.localIPsText.Get(); ips != "" {
					return ips
				}
				return tr("No LAN IPv4 address found.")
			}).Selectable().Style(smallStyle)
		})
		a.detailRow(tr("Listen address"), func() {
			ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
				ui.Text(a.listenAddrText).Selectable().Style(smallStyle)
				ui.Show(func() bool { return a.listenModeText.Get() != "" }, func() {
					ui.Text(func() string { return tr(a.listenModeText.Get()) }).Style(smallStyle)
				})
			})
		})
		a.detailRow(tr("Hostname"), func() {
			ui.Text(func() string {
				if h := a.hostnameText.Get(); h != "" {
					return h
				}
				return "—"
			}).Selectable()
		})
		a.detailRow(tr("Settings file"), func() { a.pathRow(a.SettingsFile()) })
		a.detailRow(tr("Server config"), func() { a.pathRow(a.serverConfigPath.Peek()) })
	})
}

// detailRow is one label-value row of a Console card. Unlike ui.Form, whose
// macOS-style labels right-align within their column, both the label and the
// value read left-aligned here.
func (a *App) detailRow(label string, body func()) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
		ui.Text(label).Style(s.Of(s.Width(130), s.NoShrink(true), s.FontSize(13), s.TextColor(s.Palette.TextMuted)))
		ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(body)
	})
}

// pathRow shows a file path with a quick Open button beside it.
func (a *App) pathRow(path string) {
	if path == "" {
		ui.Text("—").Style(smallStyle)
		return
	}
	ui.Row().Style(rowStyle).Children(func() {
		ui.Text(path).Selectable().Style(smallStyle).Style(s.Grow(1))
		secondaryAction(tr("Open"), nil, func() { _ = mygo.Shell.OpenPath(path) })
	})
}

func (a *App) clientOverviewView() {
	card(tr("Connection status"), func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))).Children(func() {
			ui.Box().Style(s.Of(s.Width(12), s.Height(12), s.Radius(6), s.Background(func() s.Color {
				if a.running.Get() {
					return s.Palette.Success
				}
				return s.Palette.TextMuted
			})))
			ui.Text(a.status).Style(s.Of(s.FontSize(19), s.FontWeight(s.Bold)))
			ui.Spacer()
			a.runControls()
		})
	})
	card(tr("Connection details"), func() {
		a.detailRow(tr("Connection"), func() { ui.Text(a.clientsText) })
		a.detailRow(tr("Settings file"), func() { a.pathRow(a.SettingsFile()) })
	})
}

func (a *App) computersView() {
	card(tr("Monitor arrangement"), func() {
		ui.Text(tr("Drag monitors freely to match their physical arrangement. Screens snap to nearby edges; touching edges with overlap create switch links. Resolutions scale proportionally and update automatically.")).Style(mutedStyle)
		ui.Row().Style(rowWrapStyle).Children(func() {
			secondaryAction(tr("Auto arrange"), nil, a.autoArrangeLayout)
			secondaryAction(tr("Refresh resolutions"), nil, a.refreshMonitorResolutions)
			secondaryAction(tr("Open layout file"), nil, func() {
				if a.serverConfigPath.Peek() != "" {
					_ = mygo.Shell.OpenPath(a.serverConfigPath.Peek())
				}
			})
		})
		ui.Dynamic(a.monitorCanvas)
		ui.Row().Style(rowStyle).Children(func() {
			stepButton("−", func() { a.adjustLayoutZoom(1 / 1.25) })
			ui.Text(func() string { return layoutZoomPercent(a.layoutZoom.Get()) }).Style(s.Of(s.Width(46), mutedStyle))
			stepButton("+", func() { a.adjustLayoutZoom(1.25) })
			secondaryAction(tr("Reset zoom"), nil, a.resetLayoutZoom)
			ui.Text(tr("Scroll to zoom · right-click a monitor to remove it.")).Style(s.Grow(1), smallStyle)
		})
	})
	card(tr("Configured computers"), func() {
		ui.Row().Style(rowStyle).Children(func() {
			ui.TextInput(a.newComputer).Placeholder(tr("e.g. laptop or workstation.local")).OnSubmit(a.addComputer).Label(tr("New computer")).Style(s.Grow(1))
			primaryAction(tr("Add computer"), nil, a.addComputer)
		})
		ui.Dynamic(a.computersList)
	})
}

func (a *App) hotkeysView() {
	card(tr("Hotkey editor"), func() {
		ui.Text(tr("Record a shortcut or edit the condition expression, such as keystroke(Control+Alt+F9) or and(active, screen(laptop)). Rules are stored in server.yaml.")).Style(mutedStyle)
		a.detailRow(tr("Hotkey condition"), func() {
			ui.TextInput(a.hotkeyCondition).Placeholder("keystroke(Control+Alt+F9)").Label(tr("Hotkey condition")).Style(s.Width(s.Fill))
		})
		a.detailRow(tr("Trigger method"), func() {
			ui.SelectNamed(a.hotkeyTriggerKind, []string{"keyboard", "mouse"}, hotkeyTriggerKindName).Label(tr("Trigger method")).Style(s.Width(s.Fill)).OnChange(func() {
				if a.hotkeyTriggerKind.Peek() == "mouse" {
					a.hotkeyCondition.Set("mousebutton(" + a.hotkeyMouseButton.Peek() + ")")
					return
				}
				if ks := a.hotkeyRecorder.Peek(); !ks.IsZero() {
					a.hotkeyCondition.Set("keystroke(" + comboFromShortcut(ks) + ")")
				} else {
					a.hotkeyCondition.Set("keystroke(Control+Alt+F9)")
				}
			})
		})
		ui.Show(func() bool { return a.hotkeyTriggerKind.Get() == "keyboard" }, func() {
			a.detailRow(tr("Record shortcut"), func() {
				ui.ShortcutRecorder(a.hotkeyRecorder).Validate(func(k ui.KeyShortcut) error {
					if k.IsZero() {
						return nil
					}
					combo := comboFromShortcut(k)
					if _, _, err := hotkey.CompileLine("keystroke(" + combo + ")=notify(x)"); err != nil {
						return err
					}
					a.hotkeyTriggerKind.Set("keyboard")
					a.hotkeyCondition.Set("keystroke(" + combo + ")")
					return nil
				}).Label(tr("Record shortcut")).Style(s.Width(s.Fill))
			})
		}, func() {
			a.detailRow(tr("Mouse button"), func() {
				ui.SelectNamed(a.hotkeyMouseButton, []string{"left", "middle", "right"}, hotkeyMouseButtonName).Label(tr("Mouse button")).Style(s.Width(s.Fill)).OnChange(func() {
					if a.hotkeyTriggerKind.Peek() == "mouse" {
						a.hotkeyCondition.Set("mousebutton(" + a.hotkeyMouseButton.Peek() + ")")
					}
				})
			})
		})
		a.detailRow(tr("Action type"), func() {
			ui.SelectNamed(a.hotkeyActionKind, hotkeyActionKindList(), hotkeyActionKindName).Label(tr("Action type")).Style(s.Width(s.Fill))
		})
		a.detailRow(tr("Action parameter"), func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
				ui.TextInput(a.hotkeyActionParam).Placeholder(tr("computer, direction, key, command or text")).Label(tr("Action parameter")).Style(s.Width(s.Fill))
				ui.Text(func() string { return hotkeyActionParamHint(a.hotkeyActionKind.Get()) }).Style(smallStyle)
			})
		})
		a.detailRow(tr("Actions"), func() {
			ui.Row().Style(rowStyle).Children(func() {
				ui.TextInput(a.hotkeyActions).Placeholder("switchToScreen(laptop)").Label(tr("Hotkey action")).Style(s.Grow(1))
				secondaryAction(tr("Add action"), nil, a.addHotkeyAction)
			})
		})
		a.detailRow(tr("On release"), func() {
			ui.TextInput(a.hotkeyRelease).Placeholder(tr("optional release actions")).Label(tr("Release actions")).Style(s.Width(s.Fill))
		})
		a.toggleRow(tr("Enabled"), "", a.hotkeyRuleEnabled)
		ui.Row().Style(rowStyle).Children(func() {
			secondaryAction(tr("New"), nil, a.resetHotkeyForm)
			secondaryAction(tr("Reload from server config"), nil, a.reloadHotkeysFromConfig)
		})
		ui.Text(a.hotkeyApplied).Style(mutedStyle)
	})
	card(tr("Supported conditions and actions"), func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
			ui.Text(tr("Conditions")).Style(headingStyle)
			for _, r := range hotkeyConditionRefs() {
				hotkeyRefRow(r)
			}
			ui.Divider()
			ui.Text(tr("Actions")).Style(headingStyle)
			for _, r := range hotkeyActionRefs() {
				hotkeyRefRow(r)
			}
		})
	})
	card(tr("Configured hotkeys"), func() {
		ui.Show(func() bool { return len(a.hotkeyRows.Get()) == 0 }, func() {
			ui.Text(tr("No hotkey rules yet. Add one above, or edit hotkeys in the server configuration.")).Style(mutedStyle)
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.For(a.hotkeyRows, func(r hotkeyRow) string { return r.Line }, func(r hotkeyRow) {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4), s.Padding(10, 12), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).Children(func() {
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).Children(func() {
							status := tr("Enabled")
							if !r.Enabled {
								status = tr("Disabled")
							}
							ui.Text(r.Summary).Style(s.Grow(1), monoStyle).Selectable()
							ui.Text(status).Style(mutedStyle)
							line := r.Line
							idx := a.hotkeyIndexByLine(line)
							secondaryAction(tr("Enable/Disable"), nil, func() { a.toggleHotkeyByLine(line) })
							secondaryAction(tr("Edit"), nil, func() { a.editHotkey(idx) })
							secondaryAction("↑", nil, func() { a.moveHotkey(idx, -1) })
							secondaryAction("↓", nil, func() { a.moveHotkey(idx, 1) })
							dangerAction(tr("Remove"), func() { a.removeHotkey(line) })
						})
						if r.Error != "" {
							ui.Text(r.Error).Style(s.TextColor(s.Palette.Danger))
						}
						if r.Conflict {
							ui.Text(tr("Conflicts with another rule using the same trigger.")).Style(s.TextColor(s.Palette.Danger))
						}
					})
				})
			})
		})
	})
	a.saveBar(a.submitHotkey)
}

func hotkeyTriggerKindName(kind string) string {
	switch kind {
	case "keyboard":
		return tr("Keyboard shortcut trigger")
	case "mouse":
		return tr("Mouse button trigger")
	}
	return kind
}

func hotkeyMouseButtonName(button string) string {
	switch button {
	case "left":
		return tr("Left button")
	case "middle":
		return tr("Middle button")
	case "right":
		return tr("Right button")
	}
	return button
}

func hotkeyActionKindName(kind string) string {
	var label string
	switch kind {
	case "switchToScreen":
		label = tr("Action: switch to a computer")
	case "switchInDirection":
		label = tr("Action: switch in a direction")
	case "switchToNextScreen":
		label = tr("Action: switch to next computer")
	case "switchToPreviousScreen":
		label = tr("Action: switch to previous computer")
	case "lockCursorToScreen":
		label = tr("Action: lock cursor to this computer")
	case "toggleCursor":
		label = tr("Action: toggle cursor lock")
	case "toggleEnabled":
		label = tr("Action: pause/resume all hotkeys")
	case "keystroke":
		label = tr("Action: send full keystroke")
	case "keydown":
		label = tr("Action: hold key down")
	case "keyup":
		label = tr("Action: release key")
	case "mousebutton":
		label = tr("Action: click mouse button")
	case "mousedown":
		label = tr("Action: press mouse button")
	case "mouseup":
		label = tr("Action: release mouse button")
	case "launch":
		label = tr("Action: run a command")
	case "notify":
		label = tr("Action: show a notification")
	case "clipboardClear":
		label = tr("Action: clear local clipboard")
	case "restartServer":
		label = tr("Action: restart the server")
	default:
		label = kind
	}
	return label + " · " + kind
}

func hotkeyActionParamHint(kind string) string {
	switch kind {
	case "switchToScreen":
		return tr("Parameter: target computer name, e.g. laptop")
	case "switchInDirection":
		return tr("Parameter: left, right, up or down")
	case "lockCursorToScreen":
		return tr("Parameter: toggle, on or off (default toggle)")
	case "keystroke", "keydown", "keyup":
		return tr("Parameter: key combo, e.g. Control+c or F9")
	case "mousebutton", "mousedown", "mouseup":
		return tr("Parameter: left, middle or right")
	case "launch":
		return tr("Parameter: command or program, e.g. notepad.exe")
	case "notify":
		return tr("Parameter: notification text")
	}
	return tr("No parameter needed for this action")
}

// hotkeyRef is one entry of the hotkey reference: the signature shown in
// monospace and a plain-language explanation beside it.
type hotkeyRef struct{ sig, desc string }

// hotkeyRefRow renders one reference entry, both sides left-aligned.
func hotkeyRefRow(r hotkeyRef) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Start))).Children(func() {
		ui.Text(r.sig).Style(monoStyle).Style(s.Grow(1)).Selectable()
		ui.Text(r.desc).Style(s.Of(s.Grow(2), s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
	})
}

func hotkeyConditionRefs() []hotkeyRef {
	return []hotkeyRef{
		{sig: "keystroke(combo)", desc: tr("Trigger when the key combination is pressed, e.g. keystroke(Control+Alt+F9).")},
		{sig: "mousebutton(button)", desc: tr("Trigger when a mouse button is pressed; button is left, middle or right. Alias: mousepress.")},
		{sig: "active()", desc: tr("True while the cursor is active on this computer.")},
		{sig: "screen(name)", desc: tr("True while the cursor is on the screen of the named computer.")},
		{sig: "connected(name)", desc: tr("True while the named computer is connected.")},
		{sig: "connect(name)", desc: tr("True when the named computer has just connected.")},
		{sig: "modifiers(combo)", desc: tr("True while the modifier keys are held, e.g. modifiers(Control+Alt).")},
		{sig: "and(...) or(...) not(...)", desc: tr("Combine or invert conditions, e.g. and(active, screen(laptop)).")},
	}
}

func hotkeyActionRefs() []hotkeyRef {
	return []hotkeyRef{
		{sig: "switchToScreen(name)", desc: tr("Switch to the named computer.")},
		{sig: "switchInDirection(dir)", desc: tr("Switch to the linked neighbor on that side; dir is left, right, up or down.")},
		{sig: "switchToNextScreen()", desc: tr("Cycle to the next computer in the layout.")},
		{sig: "switchToPreviousScreen()", desc: tr("Cycle to the previous computer in the layout.")},
		{sig: "lockCursorToScreen(mode)", desc: tr("Lock or unlock the cursor to this screen; mode is toggle, on or off.")},
		{sig: "toggleCursor()", desc: tr("Toggle the cursor lock.")},
		{sig: "toggleEnabled()", desc: tr("Pause or resume all hotkey rules.")},
		{sig: "keystroke(combo)", desc: tr("Inject a key press; keydown and keyup inject only the press or the release.")},
		{sig: "mousebutton(button)", desc: tr("Inject a mouse button press; mousedown and mouseup inject only one direction.")},
		{sig: "launch(command)", desc: tr("Run a command on this computer.")},
		{sig: "notify(text)", desc: tr("Show a desktop notification.")},
		{sig: "clipboardClear()", desc: tr("Clear the local clipboard.")},
		{sig: "restartServer()", desc: tr("Restart the server and reload server.yaml.")},
	}
}

func hotkeyActionKindList() []string {
	return []string{
		"switchToScreen", "switchInDirection", "switchToNextScreen", "switchToPreviousScreen",
		"lockCursorToScreen", "toggleCursor", "toggleEnabled",
		"keystroke", "keydown", "keyup", "mousebutton", "mousedown", "mouseup",
		"launch", "notify", "clipboardClear", "restartServer",
	}
}

// settingRow is one setting line — label on the left, control on the right —
// so fields, selects and switches line up instead of drifting across the
// page.
func (a *App) settingRow(label, desc string, controlStyle s.Attr, control func()) {
	ui.Row().Style(settingRowStyle).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label)
			if desc != "" {
				ui.Text(desc).Style(mutedStyle)
			}
		})
		ui.Row().Style(controlStyle).Children(control)
	})
}

func (a *App) settingToggleRow(label, desc string, sig *ui.Signal[bool]) {
	a.settingToggleRowChange(label, desc, sig, nil)
}

func (a *App) settingToggleRowChange(label, desc string, sig *ui.Signal[bool], onChange func()) {
	a.settingRow(label, desc, settingControlStyle, func() {
		sw := ui.Switch(sig, "").Label(label)
		if onChange != nil {
			sw.OnChange(onChange)
		}
	})
}

func (a *App) settingInputRow(label, desc, placeholder string, sig *ui.Signal[string], width float32) {
	a.settingRow(label, desc, settingControlStyle, func() {
		ui.TextInput(sig).Placeholder(placeholder).Label(label).Style(s.Width(width))
	})
}

func (a *App) settingsView() {
	card(tr("General"), func() {
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingRow(tr("Interface language"), "", settingControlStyle, func() {
				ui.SelectNamed(a.lang, []string{"zh-Hans", "en"}, languageName).Label(tr("Interface language")).Style(s.Width(s.Fill))
			})
			ui.Divider()
			a.settingToggleRowChange(tr("Launch at login"), tr("Start automatically when you sign in, using the last role."), a.autoStart, a.onAutoStartToggled)
		})
	})
	card(tr("Appearance"), func() {
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingRow(tr("Theme mode"), tr("Follow the system, or pin the window to light or dark."), settingControlStyle, func() {
				ui.SelectNamed(a.uiThemeMode, []string{"system", "light", "dark"}, themeModeName).Label(tr("Theme mode")).Style(s.Width(s.Fill)).OnChange(func() {
					a.applyTheme()
					a.notice.Set(tr("Theme updated."))
				})
			})
			ui.Divider()
			a.settingRow(tr("Accent color"), tr("Applied to buttons, selections and transfer progress."), settingControlStyle, func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center))).Children(func() {
					for _, p := range accentPresets {
						p := p
						ui.Button("").
							Role(ui.RoleRadio).
							Checked(func() bool { return a.uiAccent.Peek() == p.name }).
							Label(tr(accentDisplayName(p.name))).
							Style(s.Of(s.Width(22), s.Height(22), s.Radius(11), s.Padding(0),
								s.Background(p.light),
								s.Hover(s.Background(p.dark)),
								s.Dynamic(func() s.Attr {
									if a.uiAccent.Peek() != p.name {
										return s.Of()
									}
									return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
								}))).
							OnClick(func() {
								a.uiAccent.Set(p.name)
								a.applyTheme()
							})
					}
				})
			})
		})
	})
	if runtime.GOOS == "windows" {
		card(tr("Windows lock screen input"), func() {
			ui.Text(tr("Install the LanMouseInput service to control the Windows lock screen password prompt and UAC prompts. Requires administrator permission.")).Style(mutedStyle)
			ui.Row().Style(rowStyle).Children(func() {
				ui.Text(tr("Service status:")).Style(s.FontSize(12))
				ui.Text(a.winHelperStatus).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium)))
				secondaryAction(tr("Refresh"), func() bool { return a.winHelperBusy.Get() }, a.refreshWinHelperAsync)
			})
			ui.Row().Style(rowStyle).Children(func() {
				primaryAction(tr("Install & start service"), func() bool { return a.winHelperBusy.Get() || a.winHelperInstalled.Get() }, a.installWinHelper)
				secondaryAction(tr("Start service"), func() bool {
					return a.winHelperBusy.Get() || !a.winHelperInstalled.Get() || a.winHelperRunning.Get()
				}, a.startWinHelper)
				secondaryAction(tr("Uninstall service"), func() bool { return a.winHelperBusy.Get() || !a.winHelperInstalled.Get() }, a.uninstallWinHelper)
				ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
			})
		})
	}
	if a.isServer() {
		card(tr("Server & network"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingInputRow(tr("Computer name"), "", "my-computer", a.computerName, 200)
				ui.Divider()
				a.settingInputRow(tr("Listen interface"), "", tr("0.0.0.0 (all interfaces)"), a.interfaceAddr, 200)
				ui.Divider()
				a.settingInputRow(tr("Port"), "", "24800", a.port, 200)
				ui.Divider()
				a.settingRow(tr("Protocol"), "", settingControlStyle, func() {
					ui.SelectNamed(a.protocolName, []string{"barrier", "synergy"}, func(v string) string {
						if v == "synergy" {
							return "Synergy"
						}
						return "Barrier"
					}).Label(tr("Protocol")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingToggleRow(tr("Enable QUIC transport"), "", a.quicEnabled)
				ui.Divider()
				a.settingRow(tr("Log level"), "", settingControlStyle, func() {
					ui.Select(a.logLevel, []string{"debug", "info", "warn", "error"}).Label(tr("Log level")).Style(s.Width(s.Fill))
				})
			})
		})
		card(tr("Connection & sleep"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingInputRow(tr("Keep-alive interval (ms)"), "", "5000", a.heartbeat, 200)
				ui.Divider()
				a.settingToggleRow(tr("Server keep-alive"), "", a.heartbeatOn)
				ui.Divider()
				a.settingToggleRow(tr("Prevent sleep while sharing"), tr("Keep the computer awake while running."), a.preventSleep)
				ui.Divider()
				a.settingToggleRow(tr("Win32 keep foreground"), "", a.win32Foreground)
			})
		})
		card(tr("Clipboard"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingToggleRow(tr("Share clipboard"), tr("Sync text, HTML and image clipboard data with clients."), a.clipboardOn)
				ui.Divider()
				a.settingInputRow(tr("Clipboard limit (MB)"), "", "100", a.clipboardSize, 200)
			})
		})
		card(tr("Switching & locking"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingInputRow(tr("Switch delay (ms)"), "", "250", a.switchDelay, 200)
				ui.Divider()
				a.settingToggleRow(tr("Enable switch delay"), "", a.enableDelay)
				ui.Divider()
				a.settingInputRow(tr("Double-tap delay (ms)"), "", "250", a.doubleTap, 200)
				ui.Divider()
				a.settingToggleRow(tr("Enable double-tap switch"), "", a.enableDoubleTap)
				ui.Divider()
				a.settingToggleRow(tr("Relative mouse moves"), "", a.relativeMoves)
				ui.Divider()
				a.settingToggleRow(tr("Default lock to computer"), "", a.defaultLock)
				ui.Divider()
				a.settingToggleRow(tr("Disable lock to computer"), "", a.disableLock)
			})
		})
		card(tr("Commands"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingRow(tr("Enter command"), "", settingControlStyle, func() {
					ui.TextInput(a.enterCommand).Placeholder(tr("command run when cursor enters this computer")).Label(tr("Enter command")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingToggleRow(tr("Run enter command"), "", a.enableEnter)
				ui.Divider()
				a.settingRow(tr("Exit command"), "", settingControlStyle, func() {
					ui.TextInput(a.exitCommand).Placeholder(tr("command run when cursor leaves this computer")).Label(tr("Exit command")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingToggleRow(tr("Run exit command"), "", a.enableExit)
			})
		})
	} else {
		card(tr("Client & network"), func() {
			ui.Column().Style(settingListStyle).Children(func() {
				a.settingInputRow(tr("Computer name"), "", "my-computer", a.computerName, 200)
				ui.Divider()
				a.settingInputRow(tr("Port"), "", "24800", a.port, 200)
				ui.Divider()
				a.settingInputRow(tr("Remote server"), "", "192.168.1.10", a.remoteHost, 200)
				ui.Divider()
				a.settingToggleRow(tr("Prevent sleep while sharing"), tr("Keep the computer awake while running."), a.preventSleep)
				ui.Divider()
				a.settingInputRow(tr("Reconnect interval"), "", "1000", a.retryInterval, 200)
				ui.Divider()
				a.settingRow(tr("Log level"), "", settingControlStyle, func() {
					ui.Select(a.logLevel, []string{"debug", "info", "warn", "error"}).Label(tr("Log level")).Style(s.Width(s.Fill))
				})
				ui.Divider()
				a.settingToggleRow(tr("Enable QUIC transport"), "", a.quicEnabled)
				ui.Divider()
				a.settingInputRow(tr("Horizontal scroll scale"), "", "1", a.xScale, 200)
				ui.Divider()
				a.settingInputRow(tr("Vertical scroll scale"), "", "1", a.yScale, 200)
				ui.Divider()
				a.settingToggleRow(tr("Language synchronization"), "", a.languageSync)
				ui.Divider()
				a.settingToggleRow(tr("Invert horizontal scroll"), "", a.invertX)
				ui.Divider()
				a.settingToggleRow(tr("Invert vertical scroll"), "", a.invertY)
			})
		})
	}
	card(tr("File transfer"), func() {
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingToggleRow(tr("Desktop device widget"), tr("Show connected devices on the desktop. Drag files onto a device to send them."), a.floatingBall)
			ui.Divider()
			a.settingInputRow(tr("File transfer limit (MB)"), tr("Maximum size of a single transferred file."), "16384", a.fileTransferLimit, 200)
			ui.Divider()
			a.settingRow(tr("Receive mode"), "", settingControlStyle, func() {
				ui.SelectNamed(a.receiveMode, []string{filetransfer.ReceiveModeInbox, filetransfer.ReceiveModeConfirm, filetransfer.ReceiveModeForce}, receiveModeName).Label(tr("Receive mode")).Style(s.Width(s.Fill))
			})
			ui.Divider()
			a.settingRow(tr("Receive folder"), tr("Folder for forced receives. Leave empty to use the inbox."), settingWideControl, func() {
				ui.TextInput(a.receiveDir).Placeholder(tr("Leave empty to use the inbox")).Label(tr("Receive folder")).Style(s.Grow(1))
				secondaryAction(tr("Choose folder"), nil, a.chooseReceiveDir)
			})
		})
		ui.Text(tr("File transfer settings take effect after restarting the core.")).Style(smallStyle)
	})
	card(tr("Updates"), func() {
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingRow(tr("Current version"), "", settingControlStyle, func() {
				ui.Text("v" + version.Version).Style(mutedStyle)
			})
			ui.Divider()
			a.settingRow(tr("Update mode"), "", settingControlStyle, func() {
				ui.SelectNamed(a.updateMode, []string{updateModeAuto, updateModeManual, updateModeOff}, updateModeName).Label(tr("Update mode")).Style(s.Width(s.Fill))
			})
		})
		ui.Row().Style(rowStyle).Children(func() {
			secondaryAction(tr("Check now"), func() bool {
				return a.updateMode.Get() == updateModeOff || a.updateBusySignal.Get()
			}, a.manualUpdateCheck)
			primaryAction(tr("Install update"), func() bool {
				return !a.updateCanInstall.Get() || a.updateBusySignal.Get()
			}, a.installAvailableUpdate)
		})
		ui.Text(a.updateStatus).Style(mutedStyle)
	})
}

func (a *App) securityView() {
	card(tr("TLS identity"), func() {
		ui.Text(tr("Peers are authenticated with self-signed TLS certificates pinned by SHA-256 fingerprint. Trusted peer fingerprints are stored in v2:sha256: format.")).Style(mutedStyle)
		ui.Column().Style(settingListStyle).Children(func() {
			a.settingInputRow(tr("Certificate path"), "", "lan-mouse.pem", a.certPath, 200)
			ui.Divider()
			a.settingInputRow(tr("Key size"), "", "2048", a.keySize, 200)
			ui.Divider()
			a.settingToggleRow(tr("Enable TLS"), tr("Encrypt all protocol traffic and require peer certificates."), a.tlsEnabled)
			ui.Divider()
			a.settingToggleRow(tr("Check peer fingerprints"), tr("Pin peer certificates and trust new fingerprints on first use."), a.checkPeers)
		})
		ui.Row().Style(rowStyle).Children(func() {
			primaryAction(tr("Generate / load identity"), nil, func() {
				if err := a.generateIdentity(); err != nil {
					a.showError(tr("TLS identity error"), err)
					a.notice.Set(err.Error())
				}
			})
			secondaryAction(tr("Copy fingerprint"), func() bool { return a.fingerprint.Get() == "" }, func() {
				mygo.Clipboard.WriteText(a.fingerprint.Peek())
				a.notice.Set(tr("Fingerprint copied to the system clipboard."))
			})
		})
	})
	card(tr("Local certificate fingerprint"), func() {
		ui.Text("SHA-256").Style(sectionStyle)
		ui.Text(func() string {
			fp := a.fingerprint.Get()
			if fp == "" {
				return tr("No certificate has been generated yet.")
			}
			var b strings.Builder
			for len(fp) > 0 {
				n := 24
				if len(fp) < n {
					n = len(fp)
				}
				b.WriteString(fp[:n] + "\n")
				fp = fp[n:]
			}
			return strings.TrimSuffix(b.String(), "\n")
		}).Style(monoStyle).Selectable()
		ui.Show(func() bool { return a.certArt.Get() != "" }, func() {
			ui.Text(tr("Random art")).Style(sectionStyle)
			ui.Text(a.certArt).Style(s.Of(s.Font("monospace"), s.FontSize(11))).Selectable()
		})
	})
	card(tr("Trusted peers"), func() {
		ui.Text(tr("Review peers recorded by trust-on-first-use. Remove this file when you want to re-verify a peer.")).Style(mutedStyle)
		ui.TextArea(a.trustedText).ReadOnly(true).Lines(6, 16).Label(tr("Trusted peer fingerprints")).Style(s.Of(s.Width(s.Fill), s.MinHeight(120), monoStyle))
		ui.Row().Style(rowStyle).Children(func() {
			secondaryAction(tr("Refresh"), nil, a.refreshSecurity)
			dangerAction(tr("Clear trusted peers"), func() {
				go func() {
					res, err := mygo.Dialog.Message(mygo.MessageOptions{
						Type: mygo.MessageWarning, Title: tr("Clear trusted peers?"),
						Message: tr("Forget all trusted peer fingerprints?"),
						Detail:  tr("Peers will be trusted again on first use when fingerprint checking is enabled."),
						Buttons: []string{tr("Cancel"), tr("Clear")}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
					})
					if err != nil || res.Button != 1 {
						return
					}
					a.runOnUI(func() {
						if err := a.clearTrusted(); err != nil {
							a.notice.Set(tr("Could not clear trusted peers: ") + err.Error())
							return
						}
						a.notice.Set(tr("Trusted peer databases cleared."))
					})
				}()
			})
			ui.Text(a.notice).Style(s.Grow(1), mutedStyle)
		})
	})
}

// logLevelColor tints a log level label the same way the theme colors
// statuses: errors in danger, warnings in warning, debug quiet, info in
// the accent.
func logLevelColor(level string) s.Color {
	switch logLevelRank(level) {
	case 0:
		return s.Palette.TextMuted
	case 2:
		return s.Palette.Warning
	case 3:
		return s.Palette.Danger
	default:
		return s.Palette.Accent
	}
}

// logRow renders one log entry as a single monospace line: muted time, a
// colored level, the message and its muted key=value attributes.
func (a *App) logRow(e logging.Entry) {
	mono := s.Of(s.Font("monospace"), s.FontSize(12))
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(24), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center))).Children(func() {
		ui.Text(logEntryTime(e)).Style(mono, s.TextColor(s.Palette.TextMuted), s.Width(62), s.NoShrink(true), s.SingleLine(true))
		ui.Text(fmt.Sprintf("%-5s", logLevelText(e.Level))).Style(mono, s.FontWeight(s.Bold), s.TextColor(logLevelColor(e.Level)), s.Width(42), s.NoShrink(true), s.SingleLine(true))
		ui.RichText(func() {
			ui.Text(logOneLine(e.Msg))
			for _, at := range e.Attrs {
				ui.Text("  " + at.Key + "=" + logOneLine(at.Value)).Style(s.TextColor(s.Palette.TextMuted))
			}
		}).Style(mono, s.MaxLines(1), s.Grow(1), s.MinWidth(0))
	})
}

func (a *App) logsView() {
	ui.Column().Style(cardStyle).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Text(tr("Running log")).Style(headingStyle)
			ui.Spacer()
			ui.SelectNamed(a.logFilter, logFilterLevels, logFilterName).
				Label(tr("Filter by level")).
				Style(s.Of(s.Width(120), s.NoShrink(true))).
				OnChange(a.setLogEntries)
			secondaryAction(tr("Copy log"), nil, func() {
				mygo.Clipboard.WriteText(a.visibleLogText())
				a.notice.Set(tr("Log copied to the system clipboard."))
			})
			secondaryAction(tr("Export log"), nil, func() {
				text := a.visibleLogText()
				go a.exportLog(text)
			})
			dangerAction(tr("Clear log"), func() {
				a.clearLogs()
				a.notice.Set(tr("Log buffer cleared."))
			})
		})
		logBox := s.Of(s.Width(s.Fill), s.Height(360), s.Padding(8, 10), s.Radius(12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		ui.Show(func() bool { return len(a.logEntries.Get()) == 0 }, func() {
			ui.Column().Style(s.Of(logBox, s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Text(tr("No log entries to show.")).Style(mutedStyle)
			})
		}, func() {
			a.logList = ui.List(a.logEntries, func(e logging.Entry) uint64 { return e.Seq }, func(e logging.Entry, _ ui.ListRow) {
				a.logRow(e)
			}).RowHeight(24).Label(tr("Core log")).Style(logBox)
			if a.autoScroll.Peek() {
				a.logList.FollowEnd()
			}
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center))).Children(func() {
			if a.logPath != "" {
				ui.Text(tr("Logs are also written to ") + a.logPath).Style(smallStyle)
			} else {
				ui.Text(tr("Logs are kept in memory for this session only.")).Style(smallStyle)
			}
			ui.Spacer()
			ui.Text(tr("Auto-scroll")).Style(mutedStyle)
			sw := ui.Switch(a.autoScroll, "").Label(tr("Auto-scroll"))
			sw.OnChange(func() {
				if a.logList == nil || !a.logList.Valid() {
					return
				}
				if a.autoScroll.Peek() {
					a.logList.FollowEnd()
					a.logList.ScrollToEnd()
				} else {
					a.logList.HoldPlace()
				}
			})
		})
		ui.Text(a.notice).Style(smallStyle)
	})
}
