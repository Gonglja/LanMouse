package mobile

import (
	"math"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/config"
)

func TestApplyClientSettings(t *testing.T) {
	v := config.New()
	applyClientSettings(v, false, 2.5, 0.5, true, false)
	if got := v.Get(config.KeyCoreQuic); got != "false" {
		t.Fatalf("core/quic = %q", got)
	}
	if got := v.Get(config.KeyClientXScrollScale); got != "2.5" {
		t.Fatalf("xScrollScale = %q", got)
	}
	if got := v.Get(config.KeyClientYScrollScale); got != "0.5" {
		t.Fatalf("yScrollScale = %q", got)
	}
	if got := v.Get(config.KeyClientInvertXScroll); got != "true" {
		t.Fatalf("invertXScroll = %q", got)
	}
	if got := v.Get(config.KeyClientInvertYScroll); got != "false" {
		t.Fatalf("invertYScroll = %q", got)
	}
}

func TestClampScrollScale(t *testing.T) {
	cases := []struct {
		in, want float64
	}{
		{1, 1},
		{0.1, 0.1},
		{10, 10},
		{0, 0.1},
		{-5, 0.1},
		{20, 10},
		{math.NaN(), 1},
		{math.Inf(1), 1},
	}
	for _, c := range cases {
		if got := clampScrollScale(c.in); got != c.want {
			t.Fatalf("clampScrollScale(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestSetOptionsDefaultsAndClamp(t *testing.T) {
	s := NewSession(&recordBridge{})
	if !s.quic || s.scrollX != 1 || s.scrollY != 1 || s.invertX || s.invertY {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	s.SetOptions(false, 0, 50, true, true)
	if s.quic || s.scrollX != 0.1 || s.scrollY != 10 || !s.invertX || !s.invertY {
		t.Fatalf("options not applied: %+v", s)
	}
}
