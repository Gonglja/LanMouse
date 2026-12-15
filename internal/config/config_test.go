package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestIniRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "lan-mouse.conf")
	v := New(); v.SetPath(p)
	v.Set("core/computerName", "my host")
	v.Set("core/port", "24800")
	v.Set("server/enableClipboard", "false")
	if err := v.Save(); err != nil { t.Fatal(err) }
	got := New(); if err := got.Load(p); err != nil { t.Fatal(err) }
	if got.Get("core/computerName") != "my host" || got.Get("core/port") != "24800" || got.Bool("server/enableClipboard", true) { t.Fatalf("roundtrip failed") }
}

func TestDefaults(t *testing.T) {
	v := New()
	if v.GetDefaulted(KeyCorePort) != "24800" || v.GetDefaulted(KeyServerProtocol) != "barrier" || !v.BoolDefaulted(KeySecurityTLS) { t.Fatal("bad defaults") }
}

func TestComputerName(t *testing.T) {
	if got := ComputerName("  my host!  "); got != "my_host" { t.Fatalf("got %q", got) }
	if got := ComputerName("---___"); got != "lan-mouse" { t.Fatalf("fallback got %q", got) }
}

func TestPathsResolve(t *testing.T) {
	dir := t.TempDir()
	p := Paths{UserFile: filepath.Join(dir, "user.conf"), SystemFile: filepath.Join(dir, "system.conf"), PortableFile: filepath.Join(dir, "portable.conf")}
	if err := os.WriteFile(p.SystemFile, []byte("[core]\nport=1\n"), 0o600); err != nil { t.Fatal(err) }
	if p.ResolveSettingsFile() != p.SystemFile { t.Fatal("system file not selected") }
	if err := os.WriteFile(p.UserFile, []byte("[core]\nport=2\n"), 0o600); err != nil { t.Fatal(err) }
	if p.ResolveSettingsFile() != p.UserFile { t.Fatal("user file should win") }
}

func TestRemoveThenSetNoDuplicateAndArrayValues(t *testing.T) {
	dir := t.TempDir()
	v := New()
	v.SetPath(filepath.Join(dir, "d.conf"))
	v.Set("computer_a/name", "a")
	v.Remove("computer_a/name")
	v.Set("computer_a/name", "a")
	tmp := New()
	// ArrayValues must not race with concurrent writes.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); for i := 0; i < 50; i++ { v.Set("internalConfig/screens/size", "2"); v.Set("internalConfig/screens/1/name", "a") } }()
	for i := 0; i < 50; i++ { _ = v.ArrayValues("internalConfig/screens") }
	wg.Wait()
	if err := v.Save(); err != nil { t.Fatal(err) }
	if err := tmp.Load(v.Path()); err != nil { t.Fatal(err) }
	if err := tmp.Save(); err != nil { t.Fatal(err) }
	data, _ := os.ReadFile(v.Path())
	if strings.Count(string(data), "computer_a") != 1 {
		t.Fatalf("duplicate key written:\n%s", data)
	}
}
