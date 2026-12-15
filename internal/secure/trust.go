package secure

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/lan-mouse/lan-mouse/internal/logging"
)

// PeerPolicy controls first-use fingerprint handling.
type PeerPolicy struct {
	Database TrustedDatabase
	Check bool
	Log *logging.Logger
	// TrustPrompt asks the user to confirm a new fingerprint. When nil, the
	// headless policy records the fingerprint on first use (TOFU).
	TrustPrompt func(fingerprint string) bool
}

// Verify is a TLS VerifyPeerCertificate callback. Certificates are pinned by
// fingerprint rather than by a public CA chain. On first use, the fingerprint is
// recorded (trust-on-first-use) when checking is enabled, mirroring the GUI's
// fingerprint-confirmation workflow in headless form.
func (p PeerPolicy) Verify(rawCerts [][]byte, _ [][]*x509.Certificate) error {
	if len(rawCerts) == 0 { return fmt.Errorf("peer did not present a certificate") }
	sum := sha256.Sum256(rawCerts[0])
	fp := strings.ToUpper(hex.EncodeToString(sum[:]))
	if p.Log != nil { p.Log.Info("peer tls fingerprint", "fingerprint", FormatFingerprintColumns(fp)) }
	if !p.Check { return nil }
	if p.Database.IsTrusted(fp) { return nil }
	if p.TrustPrompt != nil && !p.TrustPrompt(fp) {
		return fmt.Errorf("peer TLS certificate %s was rejected", FormatFingerprintColumns(fp))
	}
	if err := p.Database.AddTrusted(fp); err != nil { return err }
	if p.Log != nil { p.Log.Warn("new peer certificate fingerprint trusted", "path", p.Database.Path) }
	return nil
}

// ApplyServer attaches peer verification to a server TLS config.
func ApplyServer(cfg *tls.Config, p PeerPolicy) *tls.Config {
	cfg.ClientAuth = tls.RequireAnyClientCert
	cfg.InsecureSkipVerify = true
	cfg.VerifyPeerCertificate = p.Verify
	return cfg
}

// ApplyClient attaches peer verification to a client TLS config.
func ApplyClient(cfg *tls.Config, p PeerPolicy) *tls.Config {
	cfg.InsecureSkipVerify = true
	cfg.VerifyPeerCertificate = p.Verify
	return cfg
}
