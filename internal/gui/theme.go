package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// androidLightTheme mirrors the Android client's light color tokens so the
// desktop window shares the same green state-first visual language.
func androidLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#F3F5F4")
	t.Surface = s.Hex("#FFFFFF")
	t.SurfaceHover = s.Hex("#EEF4F1")
	t.SurfacePressed = s.Hex("#E4ECEA")
	t.Border = s.Hex("#E2ECE7")
	t.Text = s.Hex("#13201C")
	t.TextMuted = s.Hex("#6B7A74")
	t.Accent = s.Hex("#0E9F6E")
	t.AccentHover = s.Hex("#0C8B60")
	t.AccentPressed = s.Hex("#0B7A55")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = s.Hex("#8EA39B")
	t.Danger = s.Hex("#DC2626")
	t.Warning = s.Hex("#D97706")
	t.Success = s.Hex("#0E9F6E")
	t.Selection = s.RGBA(14, 159, 110, 0.22)
	t.Focus = s.RGBA(14, 159, 110, 0.55)
	t.Scrollbar = s.RGBA(19, 32, 28, 0.30)
	t.Radius = 10
	t.Spacing = 4
	return t
}

func androidDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#0D1512")
	t.Surface = s.Hex("#16211D")
	t.SurfaceHover = s.Hex("#1D2C26")
	t.SurfacePressed = s.Hex("#24352E")
	t.Border = s.Hex("#22302B")
	t.Text = s.Hex("#E8F1ED")
	t.TextMuted = s.Hex("#8EA39B")
	t.Accent = s.Hex("#0E9F6E")
	t.AccentHover = s.Hex("#12B37C")
	t.AccentPressed = s.Hex("#0B7A55")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = s.Hex("#6B7A74")
	t.Danger = s.Hex("#F87171")
	t.Warning = s.Hex("#FBBF24")
	t.Success = s.Hex("#34D399")
	t.Selection = s.RGBA(52, 211, 153, 0.30)
	t.Focus = s.RGBA(52, 211, 153, 0.60)
	t.Scrollbar = s.RGBA(232, 241, 237, 0.32)
	t.Radius = 10
	t.Spacing = 4
	return t
}
