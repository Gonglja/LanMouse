package server

import (
	"image"
	"net"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/internal/protocol"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func TestOnClientConnectedCallbackAndGeometry(t *testing.T) {
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	joined := make(chan string, 1)
	geo := make(chan image.Rectangle, 2)
	s := New(Options{
		Config: cfg, Settings: config.New(), Input: input.NewNoop(),
		Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0",
		OnClientConnected: func(name string, shape image.Rectangle) { joined <- name },
		OnClientGeometry:  func(name string, shape image.Rectangle) { geo <- shape },
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })

	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	p, _ := protocol.ReadPacket(conn)
	name, _, _, _ := protocol.ParseHello(p)
	_ = protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "fresh-client"))
	p, _ = protocol.ReadPacket(conn)
	if protocol.Code(p) != protocol.MsgQInfo {
		t.Fatalf("expected QINF, got %q", protocol.Code(p))
	}
	_ = protocol.WritePacket(conn, protocol.Info(0, 0, 2560, 1440, 0, 1280, 720))
	select {
	case got := <-joined:
		if got != "fresh-client" {
			t.Fatalf("joined = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnClientConnected not called")
	}
	_ = protocol.WritePacket(conn, protocol.Info(0, 0, 1920, 1080, 0, 960, 540))
	select {
	case shape := <-geo:
		if shape.Dx() != 1920 || shape.Dy() != 1080 {
			t.Fatalf("geometry = %v", shape)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnClientGeometry not called")
	}
}

func TestUpdateConfigHotSwapNeighbor(t *testing.T) {
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	_ = cfg.AddComputer("laptop")
	s := New(Options{Config: cfg, Settings: config.New(), Input: input.NewNoop(), Log: logging.New("error", "")})
	if _, _, ok := s.currentConfig().Neighbor("host", serverconfig.Right, 0.5); ok {
		t.Fatal("unexpected neighbor before update")
	}
	next := serverconfig.New()
	_ = next.AddComputer("host")
	_ = next.AddComputer("laptop")
	_ = next.AddLink(serverconfig.Link{
		Computer: "host", Side: serverconfig.Right,
		Src: serverconfig.Interval{Start: 0, End: 1},
		Target: "laptop", Dst: serverconfig.Interval{Start: 0.25, End: 1},
	})
	s.UpdateConfig(next)
	name, mapped, ok := s.currentConfig().Neighbor("host", serverconfig.Right, 0.5)
	if !ok || name != "laptop" {
		t.Fatalf("after update: name=%q mapped=%v ok=%v", name, mapped, ok)
	}
	if mapped < 0.62 || mapped > 0.63 {
		t.Fatalf("mapped = %v, want ~0.625", mapped)
	}
}

func TestSameNameAsServerRejected(t *testing.T) {
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "host")
	s := New(Options{Config: cfg, Settings: settings, Input: input.NewNoop(), Log: logging.New("error", ""), Port: 0, ListenAddr: "127.0.0.1:0"})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	conn, err := net.Dial("tcp", s.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := protocol.ReadPacket(conn)
	name, _, _, _ := protocol.ParseHello(p)
	_ = protocol.WritePacket(conn, protocol.HelloBack(name, 1, 8, "host"))
	p, err = protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if protocol.Code(p) != protocol.MsgEBusy {
		t.Fatalf("expected EBUSY, got %q", protocol.Code(p))
	}
}
