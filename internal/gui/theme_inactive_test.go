package gui

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPrimaryButtonsKeepAccentWhenWindowInactive(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(t.TempDir() + "/settings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 3000)
	if err := tt.Click("Server settings"); err != nil {
		t.Fatalf("click Server settings: %v", err)
	}
	r, ok := tt.Find("Save settings")
	if !ok {
		t.Fatal("Save settings button not found")
	}
	ac := ui.LightTheme().Resolve(ui.LightTheme().Accent)
	accent := color.RGBA{R: ac.R, G: ac.G, B: ac.B, A: ac.A}
	sample := func() color.RGBA {
		img := tt.Image()
		return color.RGBAModel.Convert(img.At(int(r.X+4), int(r.Y+r.H/2))).(color.RGBA)
	}
	if got := sample(); got != accent {
		t.Fatalf("active window button color = %v, want accent %v", got, accent)
	}
	tt.SetWindowActive(false)
	if got := sample(); got != accent {
		t.Fatalf("inactive window button color = %v, want accent %v (buttons must not fade gray)", got, accent)
	}
}
