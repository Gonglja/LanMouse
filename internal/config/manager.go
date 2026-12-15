package config

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/lan-mouse/lan-mouse/serverconfig"
)

// Manager coordinates the main settings file and state file.
type Manager struct {
	mu sync.RWMutex
	Values *Values
	State *Values
	Paths Paths
	File string
	StateFile string
}

// Open loads the YAML settings file (or an explicit override).
func Open(explicit string) (*Manager, error) {
	p := DefaultPaths()
	file := explicit
	if file == "" { file = p.ResolveSettingsFile() }
	v := New()
	if err := v.Load(file); err != nil { return nil, err }
	if v.Get(KeyCoreComputerName) == "" { v.Set(KeyCoreComputerName, ComputerName("")) }
	state := New()
	statePath := p.StateFile
	if explicit != "" { statePath = filepath.Join(filepath.Dir(file), "state.yaml") }
	_ = state.Load(statePath)
	return &Manager{Values: v, State: state, Paths: p, File: file, StateFile: statePath}, nil
}

// Save persists the main and state files.
func (m *Manager) Save() error {
	if err := m.Values.Save(); err != nil { return err }
	return m.State.Save()
}

// SettingsPath is the directory for certificates, logs and server configs.
func (m *Manager) SettingsPath() string { return m.Paths.SettingsPath(m.File) }

// TLSDir is the certificate directory.
func (m *Manager) TLSDir() string { return m.Paths.TLSDir(m.SettingsPath()) }

// CertificatePath returns the configured PEM path.
func (m *Manager) CertificatePath() string {
	p := m.Values.GetDefaulted(KeySecurityCertificate)
	if p == "" { p = filepath.Join(m.TLSDir(), "lan-mouse.pem") }
	return p
}

// TrustedServersPath is the client fingerprint database.
func (m *Manager) TrustedServersPath() string { return filepath.Join(m.TLSDir(), "trusted-servers") }

// TrustedClientsPath is the server fingerprint database.
func (m *Manager) TrustedClientsPath() string { return filepath.Join(m.TLSDir(), "trusted-clients") }

// EffectiveServerConfigPath resolves the external or generated server config.
func (m *Manager) EffectiveServerConfigPath() string {
	if m.Values.BoolDefaulted(KeyServerExternalConfig) && m.Values.Get(KeyServerExternalConfigFile) != "" { return m.Values.Get(KeyServerExternalConfigFile) }
	return filepath.Join(m.SettingsPath(), "server.yaml")
}

// EnsureLayoutConfig writes a default server config when none exists.
func (m *Manager) EnsureLayoutConfig() error {
	path := m.EffectiveServerConfigPath()
	if _, err := os.Stat(path); err == nil { return nil }
	name := m.Values.GetDefaulted(KeyCoreComputerName)
	cfg := serverconfig.New()
	if name != "" { _ = cfg.AddComputer(name) }
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { return err }
	return os.WriteFile(path, []byte(cfg.Format()), 0o600)
}
