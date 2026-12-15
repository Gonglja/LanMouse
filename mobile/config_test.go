package mobile

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func certDER(seed string) []byte {
	sum := sha256.Sum256([]byte(seed))
	return sum[:]
}

func TestTrustStoreTOFUAndChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trusted_server.json")
	st, err := loadTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	newPins := 0
	st.onNewPin = func(host, fp string) { newPins++ }
	fp1Raw := sha256.Sum256(certDER("one"))
	fp1 := strings.ToUpper(hex.EncodeToString(fp1Raw[:]))
	if err := st.verify("10.0.0.2", [][]byte{certDER("one")}); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	if newPins != 1 || st.fingerprint("10.0.0.2") != fp1 {
		t.Fatalf("TOFU not recorded: pins=%d fp=%s", newPins, st.fingerprint("10.0.0.2"))
	}
	if err := st.verify("10.0.0.2", [][]byte{certDER("one")}); err != nil {
		t.Fatalf("same cert must pass: %v", err)
	}
	if err := st.verify("10.0.0.2", [][]byte{certDER("changed")}); err != errFingerprintChanged {
		t.Fatalf("changed cert err = %v", err)
	}
	if !st.fingerprintChanged("10.0.0.2") {
		t.Fatal("fingerprintChanged flag not set")
	}
	if err := st.reset("10.0.0.2"); err != nil {
		t.Fatal(err)
	}
	if st.fingerprintChanged("10.0.0.2") || st.fingerprint("10.0.0.2") != "" {
		t.Fatal("reset did not clear pin")
	}
	// Persisted: reload sees new pin.
	if err := st.verify("10.0.0.2", [][]byte{certDER("two")}); err != nil {
		t.Fatal(err)
	}
	st2, err := loadTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	fp2Raw := sha256.Sum256(certDER("two"))
	if st2.fingerprint("10.0.0.2") != strings.ToUpper(hex.EncodeToString(fp2Raw[:])) {
		t.Fatal("pin was not persisted")
	}
}

func TestMobileTLSConfigCreatesIdentity(t *testing.T) {
	dir := t.TempDir()
	st, err := loadTrustStore(filepath.Join(dir, "trusted_server.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := mobileTLSConfig(dir, "10.0.0.2", st)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VerifyPeerCertificate == nil || !cfg.InsecureSkipVerify {
		t.Fatal("custom fingerprint verifier not installed")
	}
	if _, err := os.Stat(filepath.Join(dir, "tls", "client.pem")); err != nil {
		t.Fatalf("client identity not created: %v", err)
	}
}
