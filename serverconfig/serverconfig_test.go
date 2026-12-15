package serverconfig

import (
	"strings"
	"testing"
)

func TestParseLinksAndNeighbors(t *testing.T) {
	src := "section: links\n\tserver:\n\t\tright(10,90) = laptop(0,100)\n\t\tleft = phone\n\tlaptop:\n\t\tleft = server\n\nend\n\nsection: options\nkeystroke(Control+Alt+f) = switchToScreen(laptop)\nend\n"
	c, err := Parse(strings.NewReader(src))
	if err != nil { t.Fatal(err) }
	if !c.IsComputer("server") || !c.IsComputer("laptop") || !c.IsComputer("phone") { t.Fatalf("missing computers: %#v", c.Computers) }
	dest, pos, ok := c.Neighbor("server", Right, 0.5)
	if !ok || dest != "laptop" { t.Fatalf("neighbor = %q %v %v", dest, pos, ok) }
	if pos < 0.49 || pos > 0.51 { t.Fatalf("mapped position = %v", pos) }
	if _, _, ok := c.Neighbor("server", Right, 0.05); ok { t.Fatalf("position outside interval should not switch") }
	if dest, _, ok := c.Neighbor("laptop", Left, 0.2); !ok || dest != "server" { t.Fatalf("reverse link missing") }
}

func TestFormatRoundTrip(t *testing.T) {
	c := New()
	for _, n := range []string{"alpha", "beta"} { if err := c.AddComputer(n); err != nil { t.Fatal(err) } }
	if err := c.AddLink(Link{Computer: "alpha", Side: Right, Src: Interval{0, 1}, Target: "beta", Dst: Interval{0, 1}}); err != nil { t.Fatal(err) }
	again, err := Parse(strings.NewReader(c.Format()))
	if err != nil { t.Fatal(err) }
	if !again.IsComputer("alpha") || len(again.Links) != 1 { t.Fatalf("roundtrip failed: %#v", again) }
}

func TestOverlapRejected(t *testing.T) {
	c := New(); _ = c.AddComputer("a"); _ = c.AddComputer("b"); _ = c.AddComputer("c")
	if err := c.AddLink(Link{Computer: "a", Side: Right, Src: Interval{0, .5}, Target: "b", Dst: Interval{0, 1}}); err != nil { t.Fatal(err) }
	if err := c.AddLink(Link{Computer: "a", Side: Right, Src: Interval{.4, .9}, Target: "c", Dst: Interval{0, 1}}); err == nil { t.Fatal("expected overlap error") }
}

func TestValidName(t *testing.T) {
	for _, n := range []string{"host", "host-1", "host.example", "_a"} { if !ValidName(n) { t.Fatalf("%q should be valid", n) } }
	for _, n := range []string{"", "-host", "host-", "host name", "a..b"} { if ValidName(n) { t.Fatalf("%q should be invalid", n) } }
}

func TestOptionsRoundTripAndCombinedHotkey(t *testing.T) {
	src := "section: links\na:\n\tright = b\nend\n\nsection: options\nscreenSaverSync = false\nheartbeat = 5000\nand(keystroke(ctrl+f), active) = switchToScreen(b)\nkeystroke(control+alt+f9) = toggleCursor()\nend\n"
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
