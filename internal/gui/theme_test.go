package gui

import (
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestAndroidLightTheme(t *testing.T) {
	th := androidLightTheme()
	if th.Dark {
		t.Fatal("light theme must not be dark")
	}
	if th.Background != s.Hex("#F3F5F4") {
		t.Errorf("background = %v, want #F3F5F4", th.Background)
	}
	if th.Surface != s.Hex("#FFFFFF") {
		t.Errorf("surface = %v, want #FFFFFF", th.Surface)
	}
	if th.Text != s.Hex("#13201C") {
		t.Errorf("text = %v, want #13201C", th.Text)
	}
	if th.Accent != s.Hex("#0E9F6E") {
		t.Errorf("accent = %v, want #0E9F6E", th.Accent)
	}
	if th.AccentText != s.Hex("#FFFFFF") {
		t.Errorf("accent text = %v, want #FFFFFF", th.AccentText)
	}
	if th.Radius != 10 {
		t.Errorf("radius = %v, want 10", th.Radius)
	}
}

func TestAndroidDarkTheme(t *testing.T) {
	th := androidDarkTheme()
	if !th.Dark {
		t.Fatal("dark theme must be marked dark")
	}
	if th.Background != s.Hex("#0D1512") {
		t.Errorf("background = %v, want #0D1512", th.Background)
	}
	if th.Surface != s.Hex("#16211D") {
		t.Errorf("surface = %v, want #16211D", th.Surface)
	}
	if th.Text != s.Hex("#E8F1ED") {
		t.Errorf("text = %v, want #E8F1ED", th.Text)
	}
	if th.Success != s.Hex("#34D399") {
		t.Errorf("success = %v, want #34D399", th.Success)
	}
	if th.Radius != 10 {
		t.Errorf("radius = %v, want 10", th.Radius)
	}
}
