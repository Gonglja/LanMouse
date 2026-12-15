package mobile

import (
	"sync"
	"testing"
	"time"
)

type statusRecorder struct {
	mu     sync.Mutex
	states []string
	detail []string
}

func (r *statusRecorder) OnStatus(state, detail string) {
	r.mu.Lock()
	r.states = append(r.states, state)
	r.detail = append(r.detail, detail)
	r.mu.Unlock()
}

func (r *statusRecorder) last() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.states) == 0 {
		return ""
	}
	return r.states[len(r.states)-1]
}

func (r *statusRecorder) has(state string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.states {
		if s == state {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestSessionValidation(t *testing.T) {
	s := NewSession(&recordBridge{})
	if msg := s.Start(Config{Host: "", DataDir: t.TempDir()}); msg == "" {
		t.Fatal("empty host must fail")
	}
	if msg := s.Start(Config{Host: "10.0.0.2", DataDir: ""}); msg == "" {
		t.Fatal("empty data dir must fail")
	}
	if s.Status() != "stopped" {
		t.Fatalf("status = %s", s.Status())
	}
}

func TestSessionReconnectsAndStops(t *testing.T) {
	dir := t.TempDir()
	s := NewSession(&recordBridge{})
	rec := &statusRecorder{}
	s.SetStatusListener(rec)
	if msg := s.Start(Config{Host: "127.0.0.1", Port: 1, Name: "Android", DataDir: dir}); msg != "" {
		t.Fatalf("start: %s", msg)
	}
	if msg := s.Start(Config{Host: "127.0.0.1", Port: 1, Name: "Android", DataDir: dir}); msg == "" {
		t.Fatal("second start must fail")
	}
	waitFor(t, 5*time.Second, func() bool { return rec.last() == "reconnecting" })
	s.Stop()
	if s.Status() != "stopped" {
		t.Fatalf("status after stop = %s", s.Status())
	}
	if !rec.has("connecting") || !rec.has("stopped") {
		t.Fatalf("states = %v", rec.states)
	}
}

func TestSessionNotifyClipboard(t *testing.T) {
	rb := &recordBridge{clip: []byte("abc")}
	s := NewSession(rb)
	ch := s.backend.ClipboardChanged()
	s.NotifyClipboardChanged()
	select {
	case id := <-ch:
		if id != 0 {
			t.Fatalf("id = %d", id)
		}
	default:
		t.Fatal("no clipboard notification")
	}
}
