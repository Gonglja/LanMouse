package serverconfig

import (
	"strings"
	"testing"
)

func TestParseLinksAndNeighbors(t *testing.T) {
	src := `computers:
  - server
  - laptop
  - phone
links:
  - computer: server
    side: right
    target: laptop
    src: { start: 0.1, end: 0.9 }
    dst: { start: 0, end: 1 }
  - computer: server
    side: left
    target: phone
  - computer: laptop
    side: left
    target: server
hotkeys:
  - condition: keystroke(Control+Alt+f)
    actions: [switchToScreen(laptop)]
`
	c, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsComputer("server") || !c.IsComputer("laptop") || !c.IsComputer("phone") {
		t.Fatalf("missing computers: %#v", c.Computers)
	}
	dest, pos, ok := c.Neighbor("server", Right, 0.5)
	if !ok || dest != "laptop" {
		t.Fatalf("neighbor = %q %v %v", dest, pos, ok)
	}
	if pos < 0.49 || pos > 0.51 {
		t.Fatalf("mapped position = %v", pos)
	}
	if _, _, ok := c.Neighbor("server", Right, 0.05); ok {
		t.Fatalf("position outside interval should not switch")
	}
	if dest, _, ok := c.Neighbor("laptop", Left, 0.2); !ok || dest != "server" {
		t.Fatalf("reverse link missing")
	}
	if len(c.Hotkeys) != 1 || c.Hotkeys[0].Condition != "keystroke(Control+Alt+f)" {
		t.Fatalf("hotkeys = %+v", c.Hotkeys)
	}
}

func TestFormatRoundTrip(t *testing.T) {
	c := New()
	for _, n := range []string{"alpha", "beta"} {
		if err := c.AddComputer(n); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.AddLink(Link{Computer: "alpha", Side: Right, Src: Interval{0, 1}, Target: "beta", Dst: Interval{0, 1}}); err != nil {
		t.Fatal(err)
	}
	out := c.Format()
	if !strings.Contains(out, "computers:") || !strings.Contains(out, "links:") {
		t.Fatalf("not yaml:\n%s", out)
	}
	again, err := Parse(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if !again.IsComputer("alpha") || len(again.Links) != 1 {
		t.Fatalf("roundtrip failed: %#v", again)
	}
}

func TestOverlapRejected(t *testing.T) {
	c := New()
	_ = c.AddComputer("a")
	_ = c.AddComputer("b")
	_ = c.AddComputer("c")
	if err := c.AddLink(Link{Computer: "a", Side: Right, Src: Interval{0, .5}, Target: "b", Dst: Interval{0, 1}}); err != nil {
		t.Fatal(err)
	}
	if err := c.AddLink(Link{Computer: "a", Side: Right, Src: Interval{.4, .9}, Target: "c", Dst: Interval{0, 1}}); err == nil {
		t.Fatal("expected overlap error")
	}
}

func TestValidName(t *testing.T) {
	for _, n := range []string{"host", "host-1", "host.example", "_a"} {
		if !ValidName(n) {
			t.Fatalf("%q should be valid", n)
		}
	}
	for _, n := range []string{"", "-host", "host-", "host name", "a..b"} {
		if ValidName(n) {
			t.Fatalf("%q should be invalid", n)
		}
	}
}

func TestOptionsRoundTripAndCombinedHotkey(t *testing.T) {
	src := `computers: [a, b]
links:
  - computer: a
    side: right
    target: b
globalOptions:
  screenSaverSync: "false"
  heartbeat: "5000"
hotkeys:
  - condition: and(keystroke(ctrl+f), active)
    actions: [switchToScreen(b)]
  - condition: keystroke(control+alt+f9)
    actions: [toggleCursor()]
`
	c, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Hotkeys) != 2 {
		t.Fatalf("want 2 hotkeys, got %d (%+v) globals=%v", len(c.Hotkeys), c.Hotkeys, c.GlobalOpts)
	}
	if c.GlobalOpts["screenSaverSync"] != "false" || c.GlobalOpts["heartbeat"] != "5000" {
		t.Fatalf("options lost: %v", c.GlobalOpts)
	}
	out := c.Format()
	re, err := Parse(strings.NewReader(out))
	if err != nil {
		t.Fatalf("reparse failed: %v\n%s", err, out)
	}
	if re.GlobalOpts["screenSaverSync"] != "false" || re.GlobalOpts["heartbeat"] != "5000" {
		t.Fatalf("format dropped options:\n%s", out)
	}
	if len(re.Hotkeys) != 2 {
		t.Fatalf("format dropped hotkeys: %+v\n%s", re.Hotkeys, out)
	}
}

func TestHotkeyRuleHelpers(t *testing.T) {
	h, err := ParseHotkeyRule("keystroke(Control+Alt+F9)=toggleCursor();keystroke(release)")
	if err != nil {
		t.Fatal(err)
	}
	if h.Condition != "keystroke(Control+Alt+F9)" || len(h.Actions) != 1 || len(h.Release) != 1 {
		t.Fatalf("hotkey = %+v", h)
	}
	if got := FormatHotkey(h); got != "keystroke(Control+Alt+F9)=toggleCursor();keystroke(release)" {
		t.Fatalf("format = %q", got)
	}
	if _, err := ParseHotkeyRule("justaname"); err == nil {
		t.Fatal("expected error")
	}
}

func TestHotkeyEnabledFieldRoundTrip(t *testing.T) {
	src := "computers: [a]\nhotkeys:\n  - condition: keystroke(F1)\n    actions: [notify(hi)]\n    enabled: false\n"
	c, err := Parse(strings.NewReader(src))
	if err != nil { t.Fatal(err) }
	if c.Hotkeys[0].Enabled == nil || c.Hotkeys[0].IsEnabled() { t.Fatal("enabled false lost") }
	again, err := Parse(strings.NewReader(c.Format()))
	if err != nil || again.Hotkeys[0].IsEnabled() { t.Fatalf("format lost enabled: %v %#v", err, again.Hotkeys) }
}

func TestHotkeyEnabledDefaultTrue(t *testing.T) {
	h := Hotkey{Condition: "keystroke(F1)", Actions: []string{"notify(hi)"}}
	if !h.IsEnabled() { t.Fatal("nil Enabled must mean enabled") }
}
