package client

import (
	"sync"
	"testing"

	"github.com/lan-mouse/lan-mouse/internal/input"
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

type suppressRecorder struct {
	*input.Noop
	mu       sync.Mutex
	suppress []bool
}

func (r *suppressRecorder) SuppressLocal(v bool) {
	r.mu.Lock()
	r.suppress = append(r.suppress, v)
	r.mu.Unlock()
}

// When the server moves the cursor onto this client, the client's own physical
// keyboard must keep reaching local applications. Suppressing local input
// swallows physical keyboard events on Windows, so only remote (injected)
// input would work while the cursor is on the client.
func TestClientDoesNotSuppressLocalInputWhenActive(t *testing.T) {
	b := &suppressRecorder{Noop: input.NewNoop()}
	c := New(Options{Name: "client", Input: b})
	if err := c.handle(nil, protocol.Enter(100, 100, 1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := c.handle(nil, protocol.Simple(protocol.MsgCLeave)); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.suppress) != 0 {
		t.Fatalf("client called SuppressLocal(%v); local keyboard must keep working", b.suppress)
	}
}
