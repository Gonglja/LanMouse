package mobile

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/client"
	"github.com/lan-mouse/lan-mouse/internal/config"
	"github.com/lan-mouse/lan-mouse/internal/input"
	"github.com/lan-mouse/lan-mouse/internal/logging"
)

// Session owns one Android client connection lifecycle.
type Session struct {
	mu       sync.Mutex
	bridge   Bridge
	backend  *androidBackend
	listener StatusListener
	client   *client.Client
	log      *logging.Logger
	store    *trustStore
	host     string
	state    string
	running  bool
	stopCh   chan struct{}
	done     chan struct{}
}

func NewSession(bridge Bridge) *Session {
	return &Session{bridge: bridge, backend: newAndroidBackend(bridge), state: "stopped"}
}

func (s *Session) SetStatusListener(l StatusListener) {
	s.mu.Lock()
	s.listener = l
	s.mu.Unlock()
}

func (s *Session) Status() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Session) setStatus(state, detail string) {
	s.mu.Lock()
	s.state = state
	l := s.listener
	s.mu.Unlock()
	if l != nil {
		l.OnStatus(state, detail)
	}
}

func (s *Session) Start(host string, port int, name, dataDir string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return "server address is required"
	}
	if dataDir == "" {
		return "data dir is required"
	}
	if port <= 0 {
		port = 24800
	}
	if strings.TrimSpace(name) == "" {
		name = "Android"
	}

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return "session already running"
	}
	s.running = true
	s.host = host
	s.mu.Unlock()

	fail := func(err error) string {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
		s.setStatus("stopped", err.Error())
		return err.Error()
	}

	store, err := loadTrustStore(filepath.Join(dataDir, "trusted_server.json"))
	if err != nil {
		return fail(err)
	}
	store.onNewPin = func(host, fp string) {
		s.setStatus("waiting_peer", "confirm on PC: "+fp)
	}
	tlsCfg, err := mobileTLSConfig(dataDir, host, store)
	if err != nil {
		return fail(err)
	}
	log := logging.NewWithBuffer("info", filepath.Join(dataDir, "lan-mouse.log"), logging.NewBuffer(500))
	settings := config.New()
	settings.Set(config.KeySecurityTLS, "true")
	settings.Set(config.KeySecurityCheckPeers, "true")
	settings.Set(config.KeyServerEnableClipboard, "true")
	settings.Set(config.KeyCoreQuic, "true")

	stopCh := make(chan struct{})
	done := make(chan struct{})
	s.mu.Lock()
	s.store = store
	s.log = log
	s.stopCh = stopCh
	s.done = done
	s.mu.Unlock()

	s.setStatus("connecting", host)
	cl := client.New(client.Options{
		Settings: settings, Input: s.backend, Log: log,
		ServerHosts: []string{host}, Port: port, TLSConfig: tlsCfg,
		QUIC: true, Name: name,
		ReconnectMin: time.Second, ReconnectMax: 10 * time.Second,
		OnError: func(err error) { s.onClientError(host, err) },
	})
	s.mu.Lock()
	s.client = cl
	s.mu.Unlock()

	go func() {
		defer close(done)
		if err := cl.Run(); err != nil {
			s.onClientError(host, err)
		}
	}()
	go s.monitor(cl, host, stopCh)
	return ""
}

func (s *Session) monitor(cl *client.Client, host string, stopCh <-chan struct{}) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	connected := false
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			s.mu.Lock()
			store := s.store
			running := s.running
			s.mu.Unlock()
			if !running {
				return
			}
			if store != nil && store.fingerprintChanged(host) {
				s.setStatus("fingerprint_changed", "server certificate changed; reset trust")
				cl.Stop()
				return
			}
			now := cl.Connected()
			if now && !connected {
				connected = true
				s.setStatus("connected", host)
			} else if !now && connected {
				connected = false
				s.setStatus("reconnecting", host)
			}
		}
	}
}

func (s *Session) onClientError(host string, err error) {
	if err == nil {
		return
	}
	s.mu.Lock()
	store := s.store
	running := s.running
	cl := s.client
	s.mu.Unlock()
	if !running {
		return
	}
	if store != nil && store.fingerprintChanged(host) {
		s.setStatus("fingerprint_changed", "server certificate changed; reset trust")
		if cl != nil {
			cl.Stop()
		}
		return
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "server refused") ||
		strings.Contains(lower, "rejected") ||
		strings.Contains(lower, "bad certificate") ||
		strings.Contains(lower, "unknown ca") ||
		strings.Contains(lower, "alert") {
		s.setStatus("rejected", err.Error())
		return
	}
	s.setStatus("reconnecting", err.Error())
}

func (s *Session) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	cl := s.client
	log := s.log
	stopCh := s.stopCh
	done := s.done
	s.client = nil
	s.log = nil
	s.mu.Unlock()
	if stopCh != nil {
		close(stopCh)
	}
	if cl != nil {
		cl.Stop()
	}
	if done != nil {
		<-done
	}
	if log != nil {
		_ = log.Close()
	}
	s.backend.releaseAll()
	s.setStatus("stopped", "")
}

func (s *Session) ResetTrust() {
	s.mu.Lock()
	store := s.store
	host := s.host
	s.mu.Unlock()
	if store != nil {
		if err := store.reset(host); err != nil {
			s.setStatus("stopped", err.Error())
			return
		}
	}
	s.setStatus("stopped", "trust reset")
}

func (s *Session) NotifyClipboardChanged() {
	s.backend.notifyClipboard(input.FormatText)
}
