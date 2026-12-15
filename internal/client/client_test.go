package client

import (
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/protocol"
)

func TestApplyOptions(t *testing.T) {
	c := New(Options{Name: "client"})
	opts := map[uint32]int32{protocol.OptionClipboardSharing: 1, protocol.OptionClipboardSharingSize: 1024}
	c.applyOptions(opts)
	if !c.clipboardEnabled { t.Fatal("clipboard should be enabled") }
	c.applyOptions(map[uint32]int32{protocol.OptionClipboardSharingSize: 0})
	if c.clipboardEnabled { t.Fatal("zero size must disable clipboard") }
}

func TestScrollTransforms(t *testing.T) {
	c := New(Options{Name: "client"})
	c.xScale, c.yScale = 1.5, 1.5
	c.invertY = true
	if got := c.scaled(120, true); got != -180 { t.Fatalf("scaled = %d", got) }
	if got := c.scaled(120, false); got != 180 { t.Fatalf("scaled = %d", got) }
}
