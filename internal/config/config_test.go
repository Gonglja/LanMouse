package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestYAMLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.yaml")
	v := New()
	v.SetPath(p)
	v.Set("core/computerName", "my host")
	v.Set("core/port", "24800")
	v.Set("server/enableClipboard", "false")
	v.Set("computer_laptop/name", "laptop")
	v.Set("internalConfig/screens/size", "3")
	v.Set("internalConfig/screens/1/name", "my host")
	v.Set("internalConfig/screens/2/name", "laptop")
	v.Set("internalConfig/hotkeys/size", "1")
	v.Set("internalConfig/hotkeys/1/hotkey", "keystroke(Control+Alt+F9)=toggleCursor()")
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	text := string(raw)
	for _, want := range []string{"core:", "computerName: my host", "computers:", "- laptop", "layout:", "hotkeys:"} {
		if !strings.Contains(text, want) {
			t.Fatalf("yaml missing %q:\n%s", want, text)
		}
	}
	got := New()
	if err := got.Load(p); err != nil {
		t.Fatal(err)
	}
	if got.Get("core/computerName") != "my host" || got.Get("core/port") != "24800" || got.Bool("server/enableClipboard", true) {
		t.Fatalf("roundtrip failed: %v", got.values)
	}
	if names := got.KnownComputers(); len(names) != 1 || names[0] != "laptop" {
		t.Fatalf("computers = %v", names)
	}
	cells, _, _ := got.ReadInternalGrid()
	if cells[0].Name != "my host" || cells[1].Name != "laptop" {
		t.Fatalf("layout cells = %+v", cells[:2])
	}
	hotkeys := got.ArrayValues("internalConfig/hotkeys")
	if len(hotkeys) != 1 || hotkeys[0]["hotkey"] != "keystroke(Control+Alt+F9)=toggleCursor()" {
		t.Fatalf("hotkeys = %v", hotkeys)
	}
}

func TestDefaults(t *testing.T) {
	v := New()
	if v.GetDefaulted(KeyCorePort) != "24800" || v.GetDefaulted(KeyServerProtocol) != "barrier" || !v.BoolDefaulted(KeySecurityTLS) {
		t.Fatal("bad defaults")
	}
	if v.GetDefaulted(KeyServerClipboardSize) != "100" {
		t.Fatalf("clipboard default = %q", v.GetDefaulted(KeyServerClipboardSize))
	}
}

func TestComputerName(t *testing.T) {
	if got := ComputerName("  my host!  "); got != "my_host" {
		t.Fatalf("got %q", got)
	}
	if got := ComputerName("---___"); got != "lan-mouse" {
		t.Fatalf("fallback got %q", got)
	}
}

func TestPathsResolve(t *testing.T) {
	dir := t.TempDir()
	p := Paths{UserFile: filepath.Join(dir, "user.yaml"), SystemFile: filepath.Join(dir, "system.yaml"), PortableFile: filepath.Join(dir, "portable.yaml")}
	if err := os.WriteFile(p.SystemFile, []byte("core:\n  port: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.ResolveSettingsFile() != p.SystemFile {
		t.Fatal("system file not selected")
	}
	if err := os.WriteFile(p.UserFile, []byte("core:\n  port: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.ResolveSettingsFile() != p.UserFile {
		t.Fatal("user file should win")
	}
}

func TestRemoveThenSetNoDuplicateAndArrayValues(t *testing.T) {
	dir := t.TempDir()
	v := New()
	v.SetPath(filepath.Join(dir, "settings.yaml"))
	v.Set("computer_a/name", "a")
	v.Remove("computer_a/name")
	v.Set("computer_a/name", "a")
	tmp := New()
	// ArrayValues must not race with concurrent writes.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			v.Set("internalConfig/screens/size", "2")
			v.Set("internalConfig/screens/1/name", "a")
		}
	}()
	for i := 0; i < 50; i++ {
		_ = v.ArrayValues("internalConfig/screens")
	}
	wg.Wait()
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	if err := tmp.Load(v.Path()); err != nil {
		t.Fatal(err)
	}
	if err := tmp.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(v.Path())
	if strings.Count(string(data), "a") < 1 {
		t.Fatalf("key lost:\n%s", data)
	}
	if names := tmp.KnownComputers(); len(names) != 1 || names[0] != "a" {
		t.Fatalf("computers = %v", names)
	}
}

func TestQUICConfigDefault(t *testing.T) {
	v := New()
	if !v.BoolDefaulted(KeyCoreQuic) {
		t.Fatal("core/quic must default to true")
	}
	v.Set(KeyCoreQuic, "false")
	if v.BoolDefaulted(KeyCoreQuic) {
		t.Fatal("core/quic=false must disable QUIC")
	}
}

func TestClipboardFileLimitMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yaml")
	if err := os.WriteFile(path, []byte("server:\n  clipboardSize: 50\n  clipboardFileLimit: 500\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v := New()
	if err := v.Load(path); err != nil {
		t.Fatal(err)
	}
	if got := v.GetDefaulted(KeyServerClipboardSize); got != "50" {
		t.Fatalf("clipboard size = %q, want 50", got)
	}
	if got := v.GetDefaulted(KeyFileTransferLimit); got != "500" {
		t.Fatalf("migrated file transfer limit = %q, want 500", got)
	}
	if got := v.Get("server/clipboardFileLimit"); got != "" {
		t.Fatalf("legacy key kept: %q", got)
	}
	// A smaller legacy value keeps the fileTransfer/limit setting.
	path2 := filepath.Join(dir, "settings2.yaml")
	if err := os.WriteFile(path2, []byte("server:\n  clipboardSize: 800\n  clipboardFileLimit: 200\nfileTransfer:\n  limit: 900\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v2 := New()
	if err := v2.Load(path2); err != nil {
		t.Fatal(err)
	}
	if got := v2.GetDefaulted(KeyFileTransferLimit); got != "900" {
		t.Fatalf("file transfer limit = %q, want 900", got)
	}
}
