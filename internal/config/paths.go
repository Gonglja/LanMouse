package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Paths contains the platform-specific configuration locations.
type Paths struct {
	UserDir      string
	SystemDir    string
	UserFile     string
	SystemFile   string
	StateFile    string
	PortableFile string
}

// DefaultPaths returns the standard per-platform search locations.
func DefaultPaths() Paths {
	home, _ := os.UserHomeDir()
	var userDir, systemDir string
	switch runtime.GOOS {
	case "windows":
		appData := os.Getenv("APPDATA")
		if appData == "" { appData = filepath.Join(home, "AppData", "Roaming") }
		userDir = filepath.Join(appData, "LanMouse")
		systemDir = "C:\\ProgramData\\LanMouse"
	case "darwin":
		userDir = filepath.Join(home, "Library", "LanMouse")
		systemDir = "/Library/LanMouse"
	default:
		xdg := os.Getenv("XDG_CONFIG_HOME")
		if xdg == "" { xdg = filepath.Join(home, ".config") }
		userDir = filepath.Join(xdg, "LanMouse")
		systemDir = "/etc/LanMouse"
	}
	exe, _ := os.Executable()
	portable := filepath.Join(filepath.Dir(exe), "settings", "lan-mouse.conf")
	state := filepath.Join(userDir, "lan-mouse.state")
	if x := os.Getenv("XDG_STATE_HOME"); x != "" && runtime.GOOS != "windows" { state = filepath.Join(x, "LanMouse", "lan-mouse.state") }
	return Paths{
		UserDir: userDir, SystemDir: systemDir,
		UserFile: filepath.Join(userDir, "lan-mouse.conf"),
		SystemFile: filepath.Join(systemDir, "lan-mouse.conf"),
		StateFile: state, PortableFile: portable,
	}
}

// ResolveSettingsFile finds the first existing settings file using the standard search order.
func (p Paths) ResolveSettingsFile() string {
	if b, err := os.Stat(p.PortableFile); err == nil && !b.IsDir() { return p.PortableFile }
	if b, err := os.Stat(p.UserFile); err == nil && !b.IsDir() { return p.UserFile }
	if b, err := os.Stat(p.SystemFile); err == nil && !b.IsDir() { return p.SystemFile }
	return p.UserFile
}

// SettingsPath is the base directory for generated files. It always lives next
// to the active settings file so it stays writable for non-admin users on
// Windows instead of falling into ProgramData.
func (p Paths) SettingsPath(actual string) string {
	if actual == "" { return p.UserDir }
	return filepath.Dir(actual)
}

// IsPortable reports whether the portable settings file exists.
func (p Paths) IsPortable() bool { _, err := os.Stat(p.PortableFile); return err == nil }

// TLSDir returns the directory containing certificates and fingerprint databases.
func (p Paths) TLSDir(settingsPath string) string { return filepath.Join(settingsPath, "tls") }

// ServerConfigFile returns the configured external server configuration path,
// or an empty string when the built-in generated layout is used.
func (v *Values) ServerConfigFile(paths Paths) string {
	_ = paths
	if !v.BoolDefaulted(KeyServerExternalConfig) { return "" }
	return v.GetDefaulted(KeyServerExternalConfigFile)
}

// ComputerName normalizes a host name for use as a computer name.
func ComputerName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" { if h, err := os.Hostname(); err == nil { name = h } }
	name = strings.ReplaceAll(name, " ", "_")
	var b strings.Builder
	for _, r := range name { if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' { b.WriteRune(r) } }
	name = strings.Trim(b.String(), "-_.")
	if len(name) > 255 { name = strings.Trim(name[:255], "-_.") }
	if name == "" { name = "lan-mouse" }
	return name
}
