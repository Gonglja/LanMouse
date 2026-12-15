// Package secure implements TLS identity and fingerprints compatible with the
// wire protocol.
package secure

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Identity holds generated or loaded certificate material.
type Identity struct {
	Certificate tls.Certificate
	CertPEM     []byte
	KeyPEM      []byte
	Fingerprint string
}

// LoadOrCreate loads a PEM certificate and key, creating them if missing.
// The identity is a self-signed certificate with a stable SHA-256 fingerprint.
func LoadOrCreate(certPath string, keySize int) (*Identity, error) {
	if certPath == "" { return nil, fmt.Errorf("tls certificate path is empty") }
	if err := os.MkdirAll(filepath.Dir(certPath), 0o700); err != nil { return nil, err }
	if _, statErr := os.Stat(certPath); statErr == nil {
		// An existing identity must load cleanly; never overwrite it because
		// that would silently change the peer fingerprint.
		cert, err := tls.LoadX509KeyPair(certPath, certPath)
		if err != nil { return nil, fmt.Errorf("load tls identity %s: %w", certPath, err) }
		id := &Identity{Certificate: cert}
		if raw, err := os.ReadFile(certPath); err == nil { id.CertPEM = raw }
		if len(cert.Certificate) > 0 { id.Fingerprint = FingerprintDER(cert.Certificate[0]) }
		return id, nil
	} else if !os.IsNotExist(statErr) {
		return nil, statErr
	}
	if keySize < 1024 { keySize = 2048 }
	key, err := rsa.GenerateKey(rand.Reader, keySize)
	if err != nil { return nil, err }
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil { return nil, err }
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{CommonName: "Lan Mouse"},
		NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(365 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil { return nil, err }
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil { return nil, err }
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	// The private key and certificate share one PEM file. Write it
	// atomically so a crash never leaves a truncated identity behind.
	combined := append(append([]byte{}, keyPEM...), certPEM...)
	tmp, err := os.CreateTemp(filepath.Dir(certPath), ".lan-mouse-cert-*.tmp")
	if err != nil { return nil, err }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil { tmp.Close(); return nil, err }
	if _, err := tmp.Write(combined); err != nil { tmp.Close(); return nil, err }
	if err := tmp.Close(); err != nil { return nil, err }
	if err := os.Rename(tmpName, certPath); err != nil { return nil, err }
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil { return nil, err }
	return &Identity{Certificate: tlsCert, CertPEM: certPEM, KeyPEM: keyPEM, Fingerprint: FingerprintDER(der)}, nil
}

// FingerprintDER calculates the upper-case colon-free SHA-256 fingerprint used on the wire.
func FingerprintDER(der []byte) string { sum := sha256.Sum256(der); return strings.ToUpper(hex.EncodeToString(sum[:])) }

// FingerprintCert calculates the fingerprint from a certificate.
func FingerprintCert(cert *x509.Certificate) string { return FingerprintDER(cert.Raw) }

// ServerConfig creates a TLS server config that requests but does not chain-verify
// a client certificate, as required by pin-based peer authentication.
func ServerConfig(id *Identity, peerAuth bool) *tls.Config {
	cfg := &tls.Config{Certificates: []tls.Certificate{id.Certificate}, MinVersion: tls.VersionTLS12}
	if peerAuth { cfg.ClientAuth = tls.RequireAnyClientCert }
	return cfg
}

// ClientConfig creates a TLS client config. Peers are authenticated by
// fingerprint instead of PKI trust chains.
func ClientConfig(id *Identity, peerAuth bool) *tls.Config {
	cfg := &tls.Config{Certificates: []tls.Certificate{id.Certificate}, MinVersion: tls.VersionTLS12}
	if peerAuth { cfg.InsecureSkipVerify = true }
	return cfg
}

// PeerFingerprint returns the SHA-256 fingerprint of the peer certificate.
func PeerFingerprint(state tls.ConnectionState) (string, error) {
	if len(state.PeerCertificates) == 0 { return "", fmt.Errorf("peer did not present a certificate") }
	return FingerprintCert(state.PeerCertificates[0]), nil
}

// TrustedDatabase manages the trusted fingerprint database.
type TrustedDatabase struct{ Path string }

// IsTrusted reports whether a fingerprint is present.
func (d TrustedDatabase) IsTrusted(fp string) bool {
	b, err := os.ReadFile(d.Path); if err != nil { return false }
	fp = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(fp), ":", ""))
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "v2:sha256:") { line = strings.TrimPrefix(line, "v2:sha256:") }
		line = strings.ToUpper(strings.ReplaceAll(line, ":", ""))
		if line == fp && fp != "" { return true }
	}
	return false
}

// AddTrusted appends a fingerprint if it is not already trusted.
func (d TrustedDatabase) AddTrusted(fp string) error {
	if d.IsTrusted(fp) { return nil }
	if err := os.MkdirAll(filepath.Dir(d.Path), 0o700); err != nil { return err }
	f, err := os.OpenFile(d.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); if err != nil { return err }
	defer f.Close()
	_, err = fmt.Fprintf(f, "v2:sha256:%s\n", strings.ToLower(strings.ReplaceAll(fp, ":", "")))
	return err
}

// FormatFingerprintColumns formats a fingerprint for dialogs and logs.
func FormatFingerprintColumns(fp string) string {
	fp = strings.ToUpper(fp)
	if fp == "" { return fp }
	var b strings.Builder
	for len(fp) > 0 {
		n := 24; if len(fp) < n { n = len(fp) }
		b.WriteString(fp[:n]); b.WriteByte('\n'); fp = fp[n:]
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Art produces an OpenSSH-style human-readable random-art representation.
func Art(rawDigest []byte) string {
	const baseSize = 8
	rows, columns := baseSize+1, baseSize*2+1
	pool := []rune(" .o+=*BOX@%&#/^SE")
	field := make([][]int, rows)
	for y := range field { field[y] = make([]int, columns) }
	x, y := columns/2, rows/2
	for _, by := range rawDigest {
		b := int(by)
		for i := 0; i < 4; i++ {
			if b&1 != 0 { x++ } else { x-- }
			if b&2 != 0 { y++ } else { y-- }
			if x < 0 { x = 0 }; if x >= columns { x = columns-1 }
			if y < 0 { y = 0 }; if y >= rows { y = rows-1 }
			if field[y][x] < len(pool)-3 { field[y][x]++ }
			b >>= 2
		}
	}
	field[rows/2][columns/2] = len(pool)-2
	field[y][x] = len(pool)-1
	var b strings.Builder
	b.WriteString("╔═════════════════╗\n")
	for yy := 0; yy < rows; yy++ {
		b.WriteRune('║')
		for xx := 0; xx < columns; xx++ { b.WriteRune(pool[field[yy][xx]]) }
		b.WriteString("║\n")
	}
	b.WriteString("╚═════════════════╝")
	return b.String()
}
