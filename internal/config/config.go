// Package config reads and writes INI settings compatible with the wire protocol configuration format.
package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sort"
	"strings"
	"sync"
)

// Values stores normalized INI keys. Keys are joined with "/" and section is
// represented as the first path component, matching QSettings' logical keys.
type Values struct {
	mu     sync.RWMutex
	values map[string]string
	path   string
	order  []string
}

// New returns an empty settings set.
func New() *Values { return &Values{values: map[string]string{}} }

// Path returns the backing file path.
func (v *Values) Path() string { v.mu.RLock(); defer v.mu.RUnlock(); return v.path }

// SetPath changes the backing file path.
func (v *Values) SetPath(path string) { v.mu.Lock(); defer v.mu.Unlock(); v.path = path }

// Load reads an INI file if it exists. Missing files leave values empty.
func (v *Values) Load(path string) error {
	v.mu.Lock(); defer v.mu.Unlock()
	v.path = path
	v.values = map[string]string{}
	v.order = nil
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) { return nil }
		return err
	}
	defer f.Close()
	section := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 4096), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") { continue }
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1:len(line)-1]); continue
		}
		i := strings.IndexByte(line, '=')
		if i < 0 { continue }
		key := strings.TrimSpace(line[:i]); val := strings.TrimSpace(line[i+1:])
		if section != "" { key = section + "/" + key }
		key = normalizeKey(key)
		if _, ok := v.values[key]; !ok { v.order = append(v.order, key) }
		v.values[key] = unquote(val)
	}
	return sc.Err()
}

// Save atomically writes the settings in INI format.
func (v *Values) Save() error {
	v.mu.RLock()
	path := v.path
	values := make(map[string]string, len(v.values))
	order := append([]string(nil), v.order...)
	for k, val := range v.values { values[k] = val }
	v.mu.RUnlock()
	if path == "" { return nil }
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { return err }
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lan-mouse-*.tmp")
	if err != nil { return err }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	sections := map[string][]string{}
	var sectionOrder []string
	seen := map[string]bool{}
	add := func(key string) {
		key = normalizeKey(key)
		sec := ""
		name := key
		if i := strings.IndexByte(key, '/'); i >= 0 { sec, name = key[:i], key[i+1:] }
		if !seen[sec] { seen[sec] = true; sectionOrder = append(sectionOrder, sec) }
		sections[sec] = append(sections[sec], name+"="+escapeValue(values[key]))
	}
	for _, k := range order { if _, ok := values[k]; ok { add(k) } }
	for k := range values { if !contains(order, k) { add(k) } }
	for _, sec := range sectionOrder {
		if sec != "" { fmt.Fprintf(tmp, "[%s]\n", sec) }
		for _, line := range sections[sec] { fmt.Fprintln(tmp, line) }
		fmt.Fprintln(tmp)
	}
	if err := tmp.Close(); err != nil { return err }
	return os.Rename(tmpName, path)
}

func contains(xs []string, s string) bool { for _, x := range xs { if x == s { return true } }; return false }

func normalizeKey(k string) string {
	k = strings.TrimSpace(k)
	k = strings.ReplaceAll(k, "\\", "/")
	return strings.Trim(k, "/")
}

func unquote(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) { return s[1:len(s)-1] }
	return s
}
func escapeValue(s string) string {
	if s == "" { return "" }
	if strings.ContainsAny(s, " \t\n\r;") { return strconv.Quote(s) }
	return s
}

// Has reports whether a key exists.
func (v *Values) Has(key string) bool { v.mu.RLock(); defer v.mu.RUnlock(); _, ok := v.values[normalizeKey(key)]; return ok }

// Get returns a raw value.
func (v *Values) Get(key string) string { v.mu.RLock(); defer v.mu.RUnlock(); return v.values[normalizeKey(key)] }

// Set stores a raw value.
func (v *Values) Set(key, value string) {
	key = normalizeKey(key)
	v.mu.Lock(); defer v.mu.Unlock()
	if _, ok := v.values[key]; !ok { v.order = append(v.order, key) }
	if value == "" { delete(v.values, key) } else { v.values[key] = value }
}

// Remove deletes a key.
// Remove deletes a key and drops it from the write order.
func (v *Values) Remove(key string) {
	key = normalizeKey(key)
	v.mu.Lock(); defer v.mu.Unlock()
	delete(v.values, key)
	for i, k := range v.order {
		if k == key { v.order = append(v.order[:i], v.order[i+1:]...); break }
	}
}

// KeysWithPrefix returns keys beginning with a prefix.
func (v *Values) KeysWithPrefix(prefix string) []string {
	v.mu.RLock(); defer v.mu.RUnlock()
	prefix = normalizeKey(prefix)
	out := []string{}
	for _, k := range v.order { if strings.HasPrefix(k, prefix) { out = append(out, k) } }
	return out
}

// Groups returns first-level group names.
func (v *Values) Groups() []string {
	v.mu.RLock(); defer v.mu.RUnlock()
	seen := map[string]bool{}; out := []string{}
	for _, k := range v.order { if i := strings.IndexByte(k, '/'); i > 0 { g := k[:i]; if !seen[g] { seen[g] = true; out = append(out, g) } } }
	return out
}

// Bool interprets the value as a boolean.
func (v *Values) Bool(key string, def bool) bool {
	s := strings.ToLower(strings.TrimSpace(v.Get(key)))
	switch s { case "1", "true", "yes", "on": return true; case "0", "false", "no", "off": return false }
	return def
}

// Int interprets the value as an integer.
func (v *Values) Int(key string, def int) int { s := strings.TrimSpace(v.Get(key)); if s == "" { return def }; n, err := strconv.Atoi(s); if err != nil { return def }; return n }

// Float interprets the value as a float.
func (v *Values) Float(key string, def float64) float64 { s := strings.TrimSpace(v.Get(key)); if s == "" { return def }; n, err := strconv.ParseFloat(s, 64); if err != nil { return def }; return n }

// List interprets the value as a comma-separated list.
func (v *Values) List(key string) []string {
	s := v.Get(key); if s == "" { return nil }
	s = strings.Trim(s, "[]")
	parts := strings.Split(s, ","); out := make([]string, 0, len(parts))
	for _, p := range parts { if x := strings.Trim(strings.TrimSpace(p), "\"'"); x != "" { out = append(out, x) } }
	return out
}

// Setting accessors matching shared configuration key names.
const (
	KeyCoreMode = "core/coreMode"
	KeyCoreInterface = "core/interface"
	KeyCorePort = "core/port"
	KeyCoreComputerName = "core/computerName"
	KeyCoreProcessMode = "core/processMode"
	KeyCorePreventSleep = "core/preventSleep"
	KeyCoreEnterCommand = "core/enterCommand"
	KeyCoreExitCommand = "core/exitCommand"
	KeyCoreEnableEnterCommand = "core/enableEnterCommand"
	KeyCoreEnableExitCommand = "core/enableExitCommand"
	KeyCoreDisplay = "core/display"
	KeyCoreUseHooks = "core/useHooks"
	KeyClientRemoteHost = "client/remoteHost"
	KeyClientDynamicRetry = "client/dynamicConnectionInterval"
	KeyClientLanguageSync = "client/languageSync"
	KeyClientXScrollScale = "client/xScrollScale"
	KeyClientYScrollScale = "client/yScrollScale"
	KeyClientInvertXScroll = "client/invertXScroll"
	KeyClientInvertYScroll = "client/invertYScroll"
	KeyServerClipboardSize = "server/clipboardSize"
	KeyServerEnableClipboard = "server/enableClipboard"
	KeyServerExternalConfig = "server/externalConfig"
	KeyServerExternalConfigFile = "server/externalConfigFile"
	KeyServerGridWidth = "server/gridWidth"
	KeyServerGridHeight = "server/gridHeight"
	KeyServerProtocol = "server/protocol"
	KeyServerRelativeMouse = "server/relativeMouseMoves"
	KeyServerSwitchDelay = "server/switchDelay"
	KeyServerEnableSwitchDelay = "server/enableSwitchDelay"
	KeyServerSwitchDoubleTap = "server/switchDoubleTap"
	KeyServerEnableSwitchDoubleTap = "server/enableSwitchDoubleTap"
	KeyServerDefaultLock = "server/defaultLockToComputerState"
	KeyServerDisableLock = "server/disableLockToComputer"
	KeyServerHeartbeat = "server/heartbeat"
	KeyServerEnableHeartbeat = "server/enableHeartbeat"
	KeyServerWin32KeepForeground = "server/win32KeepForeground"
	KeySecurityTLS = "security/tlsEnabled"
	KeySecurityCertificate = "security/certificate"
	KeySecurityKeySize = "security/keySize"
	KeySecurityCheckPeers = "security/checkPeerFingerprints"
	KeyLogLevel = "log/level"
	KeyLogFile = "log/file"
	KeyLogToFile = "log/toFile"
	KeyDaemonConfigFile = "daemon/configFile"
	KeyDaemonLogFile = "daemon/logFile"
	KeyDaemonLogLevel = "daemon/logLevel"
)

// Default returns the default value for a key.
func Default(key string) string {
	switch key {
	case KeyCorePort: return "24800"
	case KeyCoreUseHooks: return "true"
	case KeySecurityTLS, KeySecurityCheckPeers: return "true"
	case KeySecurityKeySize: return "2048"
	case KeyServerEnableClipboard, KeyServerWin32KeepForeground: return "true"
	case KeyServerProtocol: return "barrier"
	case KeyServerGridWidth: return "5"
	case KeyServerGridHeight: return "3"
	case KeyServerHeartbeat: return "5000"
	case KeyServerSwitchDelay, KeyServerSwitchDoubleTap: return "250"
	case KeyServerClipboardSize: return "3"
	case KeyClientXScrollScale, KeyClientYScrollScale: return "1"
	case KeyClientLanguageSync: return "true"
	case KeyLogLevel: return "info"
	}
	return ""
}

// GetDefaulted returns a value or its default.
func (v *Values) GetDefaulted(key string) string { if x := v.Get(key); x != "" { return x }; return Default(key) }

// BoolDefaulted reads a bool with protocol defaults.
func (v *Values) BoolDefaulted(key string) bool {
	def := Default(key) == "true"
	return v.Bool(key, def)
}

// IntDefaulted reads an integer with protocol defaults.
func (v *Values) IntDefaulted(key string) int {
	n, _ := strconv.Atoi(Default(key)); return v.Int(key, n)
}

// FloatDefaulted reads a float with protocol defaults.
func (v *Values) FloatDefaulted(key string) float64 {
	n, _ := strconv.ParseFloat(Default(key), 64); return v.Float(key, n)
}

// ArrayValues reads QSettings-style \"group/size\" and indexed entries.
func (v *Values) ArrayValues(group string) []map[string]string {
	group = normalizeKey(group)
	v.mu.RLock()
	defer v.mu.RUnlock()
	size, _ := strconv.Atoi(strings.TrimSpace(v.values[group+"/size"]))
	out := make([]map[string]string, 0, size)
	for i := 1; i <= size; i++ {
		prefix := fmt.Sprintf("%s/%d/", group, i)
		m := map[string]string{}
		for _, k := range v.order {
			if strings.HasPrefix(k, prefix) { m[strings.TrimPrefix(k, prefix)] = v.values[k] }
		}
		out = append(out, m)
	}
	return out
}

// KnownComputers discovers computer names from computer_ groups.
func (v *Values) KnownComputers() []string {
	var names []string
	for _, g := range v.Groups() {
		if !strings.HasPrefix(g, "computer_") { continue }
		name := v.Get(g + "/name")
		if name == "" { name = strings.TrimPrefix(g, "computer_") }
		if name != "" { names = append(names, name) }
	}
	sort.Strings(names)
	return names
}

// ComputerOption reads a per-computer option.
func (v *Values) ComputerOption(name, option string) string {
	return v.Get("computer_" + name + "/" + option)
}
