package server

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/hotkey"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
	"github.com/lan-mouse/lan-mouse/serverconfig"
)

func hotkeyTestServer(t *testing.T, hotkeys []serverconfig.Hotkey, onNotify func(string, string)) *Server {
	t.Helper()
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	_ = cfg.AddComputer("laptop")
	_ = cfg.AddComputer("tablet")
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "host")
	rules, errs := hotkey.ParseRules(hotkeys)
	if len(errs) != 0 {
		t.Fatalf("parse rules: %v", errs)
	}
	s := New(Options{
		Config: cfg, Settings: settings, Input: input.NewNoop(),
		Log: logging.New("error", ""), ListenAddr: "127.0.0.1:0",
		Hotkeys: rules, OnNotify: onNotify,
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	return s
}

func addPipedClient(t *testing.T, s *Server, name string) *Client {
	t.Helper()
	srv, cli := net.Pipe()
	t.Cleanup(func() { _ = srv.Close(); _ = cli.Close() })
	go func() { _, _ = io.Copy(io.Discard, cli) }()
	c := &Client{Name: name, Conn: srv, Version: 8}
	s.clientsMu.Lock()
	s.clients[name] = c
	s.clientsMu.Unlock()
	return c
}

func keyEvent(kind input.EventKind, key uint32) input.Event {
	return input.Event{Kind: kind, Key: input.KeyEvent{KeyID: key}}
}

func TestHotkeyFiresWhileControllingPeer(t *testing.T) {
	s := hotkeyTestServer(t, []serverconfig.Hotkey{
		{Condition: "keystroke(F9)", Actions: []string{"switchToScreen(host)"}},
	}, nil)
	peer := addPipedClient(t, s, "laptop")
	s.clientsMu.Lock()
	s.active = peer
	s.clientsMu.Unlock()
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFC6)) // F9
	if got := s.ActiveName(); got != "host" {
		t.Fatalf("active = %q, hotkey did not fire while controlling peer", got)
	}
}

func TestHotkeyReleaseMatchesTriggerKey(t *testing.T) {
	notices := make(chan string, 8)
	s := hotkeyTestServer(t, []serverconfig.Hotkey{
		{Condition: "keystroke(F1)", Actions: []string{"notify(a-press)"}, Release: []string{"notify(a-release)"}},
		{Condition: "keystroke(F2)", Actions: []string{"notify(b-press)"}, Release: []string{"notify(b-release)"}},
	}, func(_, body string) { notices <- body })
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBE)) // F1
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBF)) // F2
	s.handleEvent(keyEvent(input.EventKeyUp, 0xEFBE))   // F1 up
	seen := map[string]bool{}
	deadline := time.After(time.Second)
	for !seen["a-release"] {
		select {
		case got := <-notices:
			seen[got] = true
		case <-deadline:
			t.Fatalf("missing a-release; seen=%v", seen)
		}
	}
	s.handleEvent(keyEvent(input.EventKeyUp, 0xEFBF)) // F2 up
	for !seen["b-release"] {
		select {
		case got := <-notices:
			if got == "a-release" {
				t.Fatal("a-release fired twice")
			}
			seen[got] = true
		case <-deadline:
			t.Fatalf("missing b-release; seen=%v", seen)
		}
	}
}

func TestToggleEnabledKeepsItselfWorking(t *testing.T) {
	notices := make(chan string, 8)
	s := hotkeyTestServer(t, []serverconfig.Hotkey{
		{Condition: "keystroke(F1)", Actions: []string{"notify(work)"}},
		{Condition: "keystroke(F2)", Actions: []string{"toggleEnabled()"}},
	}, func(_, body string) { notices <- body })
	waitNotice := func(want string) {
		t.Helper()
		for {
			select {
			case got := <-notices:
				if got == want {
					return
				}
				if got == "hotkeys disabled" || got == "hotkeys enabled" {
					continue
				}
				t.Fatalf("notice %q want %q", got, want)
			case <-time.After(time.Second):
				t.Fatalf("missing notice %q", want)
			}
		}
	}
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBE)) // F1
	waitNotice("work")
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBF)) // F2 disable
	waitNotice("hotkeys disabled")
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBE)) // F1 ignored
	select {
	case got := <-notices:
		if got == "work" {
			t.Fatal("disabled rule still fired")
		}
	case <-time.After(150 * time.Millisecond):
	}
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBF)) // F2 enable
	waitNotice("hotkeys enabled")
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBE)) // F1 works
	waitNotice("work")
}

func TestPreviousScreenSwitch(t *testing.T) {
	s := hotkeyTestServer(t, []serverconfig.Hotkey{
		{Condition: "keystroke(F9)", Actions: []string{"switchToNextScreen()"}},
		{Condition: "keystroke(F8)", Actions: []string{"switchToPreviousScreen()"}},
	}, nil)
	addPipedClient(t, s, "laptop")
	addPipedClient(t, s, "tablet")
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFC6)) // F9 -> laptop (first sorted)
	if got := s.ActiveName(); got != "laptop" {
		t.Fatalf("after next = %q", got)
	}
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFC6)) // F9 -> tablet
	if got := s.ActiveName(); got != "tablet" {
		t.Fatalf("after second next = %q", got)
	}
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFC5)) // F8 -> previous laptop
	if got := s.ActiveName(); got != "laptop" {
		t.Fatalf("after previous = %q", got)
	}
}

func TestConnectHotkeyFires(t *testing.T) {
	notices := make(chan string, 4)
	s := hotkeyTestServer(t, []serverconfig.Hotkey{
		{Condition: "connect(laptop)", Actions: []string{"notify(joined)"}},
	}, func(_, body string) { notices <- body })
	_ = handshakeClient(t, s, "laptop")
	select {
	case got := <-notices:
		if got != "joined" {
			t.Fatalf("notice = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("connect hotkey did not fire")
	}
}

type keyRecordingBackend struct {
	*input.Noop
	keys []input.KeyEvent
}

func (b *keyRecordingBackend) SynthesizeKey(ev input.KeyEvent) error {
	b.keys = append(b.keys, ev)
	return nil
}

func TestKeystrokeActionSendsDownAndUp(t *testing.T) {
	cfg := serverconfig.New()
	_ = cfg.AddComputer("host")
	settings := config.New()
	settings.Set(config.KeyCoreComputerName, "host")
	rules, errs := hotkey.ParseRules([]serverconfig.Hotkey{
		{Condition: "keystroke(F1)", Actions: []string{"keystroke(Control+c)"}},
	})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	backend := &keyRecordingBackend{Noop: input.NewNoop()}
	s := New(Options{Config: cfg, Settings: settings, Input: backend, Log: logging.New("error", ""), ListenAddr: "127.0.0.1:0", Hotkeys: rules})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	s.handleEvent(keyEvent(input.EventKeyDown, 0xEFBE))
	if len(backend.keys) != 2 {
		t.Fatalf("keys = %#v, want down+up", backend.keys)
	}
	if backend.keys[0].KeyUp || !backend.keys[1].KeyUp {
		t.Fatalf("expected down then up: %#v", backend.keys)
	}
}
