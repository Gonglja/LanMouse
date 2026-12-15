package secure

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIdentityAndFingerprint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lan-mouse.pem")
	id, err := LoadOrCreate(path, 2048); if err != nil { t.Fatal(err) }
	if len(id.Fingerprint) != 64 { t.Fatalf("fingerprint length %d", len(id.Fingerprint)) }
	again, err := LoadOrCreate(path, 2048); if err != nil { t.Fatal(err) }
	if again.Fingerprint != id.Fingerprint { t.Fatalf("fingerprint changed between loads") }
	db := TrustedDatabase{Path: filepath.Join(t.TempDir(), "trusted")}
	if db.IsTrusted(id.Fingerprint) { t.Fatal("unexpected trusted entry") }
	if err := db.AddTrusted(id.Fingerprint); err != nil { t.Fatal(err) }
	if !db.IsTrusted(id.Fingerprint) { t.Fatal("fingerprint not trusted after add") }
}

func TestLoadOrCreateRejectsCorruptIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lan-mouse.pem")
	if err := os.WriteFile(path, []byte("not a certificate"), 0o600); err != nil { t.Fatal(err) }
	if _, err := LoadOrCreate(path, 2048); err == nil {
		t.Fatal("expected error for corrupt certificate instead of silent overwrite")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "not a certificate" {
		t.Fatalf("corrupt identity was overwritten: %q", data)
	}
}
