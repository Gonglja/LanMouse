package mobile

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/lan-mouse/lan-mouse/internal/secure"
)

var errFingerprintChanged = errors.New("server certificate fingerprint changed")

type trustStore struct {
	mu       sync.Mutex
	path     string
	pins     map[string]string
	changed  string
	onNewPin func(host, fp string)
}

func loadTrustStore(path string) (*trustStore, error) {
	t := &trustStore{path: path, pins: map[string]string{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return t, nil
		}
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &t.pins); err != nil {
			return nil, fmt.Errorf("trust store: %w", err)
		}
	}
	return t, nil
}

func (t *trustStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(t.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(t.pins, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(t.path, raw, 0o600)
}

func (t *trustStore) verify(host string, rawCerts [][]byte) error {
	if len(rawCerts) == 0 {
		return fmt.Errorf("peer did not present a certificate")
	}
	sum := sha256.Sum256(rawCerts[0])
	fp := strings.ToUpper(hex.EncodeToString(sum[:]))
	t.mu.Lock()
	defer t.mu.Unlock()
	if host == "" {
		host = "default"
	}
	stored, ok := t.pins[host]
	if ok && stored != fp {
		t.changed = host
		return errFingerprintChanged
	}
	if !ok {
		t.pins[host] = fp
		if err := t.saveLocked(); err != nil {
			return err
		}
		if t.onNewPin != nil {
			t.onNewPin(host, fp)
		}
	}
	return nil
}

func (t *trustStore) fingerprintChanged(host string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.changed != "" && (host == "" || t.changed == host)
}

func (t *trustStore) reset(host string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if host == "" {
		t.pins = map[string]string{}
	} else {
		delete(t.pins, host)
	}
	t.changed = ""
	return t.saveLocked()
}

func (t *trustStore) fingerprint(host string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pins[host]
}

func mobileTLSConfig(dataDir, host string, store *trustStore) (*tls.Config, error) {
	id, err := secure.LoadOrCreate(filepath.Join(dataDir, "tls", "client.pem"), 2048)
	if err != nil {
		return nil, err
	}
	cfg := secure.ClientConfig(id, true)
	cfg.MinVersion = tls.VersionTLS12
	cfg.InsecureSkipVerify = true
	cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		return store.verify(host, rawCerts)
	}
	return cfg, nil
}
