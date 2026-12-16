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
	// The save button is gone; the Console page's Start button is the
	// primary accent control to sample.
	r, ok := tt.Find("Start")
	if !ok {
		t.Fatal("Start button not found")
	}
	// The app's own accent is the indigo preset of the redesigned theme,
	// not mygo's stock blue.
	th := appLightTheme()
	ac := th.Resolve(th.Accent)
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
