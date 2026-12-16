// Package interop verifies the Go core against minimal peers that implement
// the documented wire protocol.
package interop

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/Gonglja/LanMouse/internal/client"
	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/input"
	"github.com/Gonglja/LanMouse/internal/logging"
	"github.com/Gonglja/LanMouse/internal/protocol"
)

type recordingInput struct {
	*input.Noop
	mu   sync.Mutex
	keys []input.KeyEvent
}

func (r *recordingInput) SynthesizeKey(ev input.KeyEvent) error {
	r.mu.Lock()
	r.keys = append(r.keys, ev)
	r.mu.Unlock()
	return nil
}

func (r *recordingInput) Keys() []input.KeyEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]input.KeyEvent(nil), r.keys...)
}

func TestClientAgainstReferenceServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_ = protocol.WritePacket(conn, protocol.Hello("Barrier", 1, 8))
		p, err := protocol.ReadPacket(conn)
		if err != nil {
			got <- "read hello-back: " + err.Error()
			return
		}
		name, major, minor, clientName, err := protocol.ParseHelloBack(p)
		if err != nil || name != "Barrier" || major != 1 || minor != 8 || clientName != "node-a" {
			got <- "bad hello"
			return
		}
		// The server asks for info with QINF; the client answers DINF.
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgQInfo))
		p, err = protocol.ReadPacket(conn)
		if err != nil || protocol.Code(p) != protocol.MsgDInfo {
			got <- "expected DINF"
			return
		}
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgCInfoAck))
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgCResetOptions))
		_ = protocol.WritePacket(conn, protocol.SetOptions([]uint32{protocol.OptionClipboardSharing, 1, protocol.OptionClipboardSharingSize, 3072, protocol.OptionHeartbeat, 5000}))
		_ = protocol.WritePacket(conn, protocol.Enter(100, 200, 9, 0))
		_ = protocol.WritePacket(conn, protocol.KeyDown(8, 0x61, protocol.ModifierShift, 0x1E, "en"))
		_ = protocol.WritePacket(conn, protocol.KeyUp(8, 0x61, protocol.ModifierShift, 0x1E))
		_ = protocol.WritePacket(conn, protocol.MouseMove(10, 20))
		_ = protocol.WritePacket(conn, protocol.MouseWheel(8, 0, -120))
		time.Sleep(150 * time.Millisecond)
		got <- "ok"
	}()
	settings := config.New()
	settings.Set(config.KeyClientRemoteHost, ln.Addr().String())
	rec := &recordingInput{Noop: input.NewNoop()}
	c := client.New(client.Options{Settings: settings, Input: rec, Log: logging.New("error", ""), ServerHosts: []string{ln.Addr().String()}, Port: 1, Name: "node-a"})
	go func() { _ = c.Run() }()
	defer c.Stop()
	select {
	case result := <-got:
		if result != "ok" {
			t.Fatalf("server observed %q", result)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out")
	}
	// Wait for the last injected event to be synthesized.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if len(rec.Keys()) >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	keys := rec.Keys()
	if len(keys) < 2 {
		t.Fatalf("keys = %+v", keys)
	}
	if keys[0].KeyID != 0x61 || keys[0].KeyUp || !keys[1].KeyUp {
		t.Fatalf("key down/up not synthesized correctly: %+v", keys)
	}
	if keys[0].Lang != "en" || keys[0].Mask != protocol.ModifierShift {
		t.Fatalf("key metadata lost: %+v", keys[0])
	}
}

func TestClientLegacyKeyMessages(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_ = protocol.WritePacket(conn, protocol.Hello("Barrier", 1, 7))
		p, err := protocol.ReadPacket(conn)
		if err != nil {
			done <- err
			return
		}
		_, _, minor, _, err := protocol.ParseHelloBack(p)
		if err != nil || minor != 7 {
			done <- err
			return
		}
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgQInfo))
		if _, err = protocol.ReadPacket(conn); err != nil {
			done <- err
			return
		}
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgCInfoAck))
		_ = protocol.WritePacket(conn, protocol.Simple(protocol.MsgCResetOptions))
		_ = protocol.WritePacket(conn, protocol.SetOptions([]uint32{protocol.OptionClipboardSharing, 1}))
		_ = protocol.WritePacket(conn, protocol.KeyDown(7, 0x62, 0, 0x30, ""))
		_ = protocol.WritePacket(conn, protocol.KeyUp(7, 0x62, 0, 0x30))
		time.Sleep(100 * time.Millisecond)
		done <- nil
	}()
	settings := config.New()
	rec := &recordingInput{Noop: input.NewNoop()}
	c := client.New(client.Options{Settings: settings, Input: rec, Log: logging.New("error", ""), ServerHosts: []string{ln.Addr().String()}, Port: 1, Name: "legacy-node"})
	go func() { _ = c.Run() }()
	defer c.Stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if len(rec.Keys()) >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	keys := rec.Keys()
	if len(keys) < 2 || keys[0].KeyID != 0x62 || keys[0].KeyUp || !keys[1].KeyUp {
		t.Fatalf("legacy DKDN/DKUP not decoded: %+v", keys)
	}
	if c.Version() != 7 {
		t.Fatalf("negotiated version = %d, want 7", c.Version())
	}
}
