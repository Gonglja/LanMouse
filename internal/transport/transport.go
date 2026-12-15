// Package transport provides TCP and QUIC listeners/dialers that expose
// connections as net.Conn streams carrying the protocol framing.
package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
)

// ALPN is the QUIC application protocol identifier used by Lan Mouse peers.
const ALPN = "lan-mouse/1"

// ErrPeerRejected marks a TLS peer verification failure. Callers must not
// silently fall back to another transport when this error occurs.
var ErrPeerRejected = errors.New("peer TLS certificate rejected")

// Listener accepts connections as net.Conn values.
type Listener interface {
	Accept() (net.Conn, error)
	Addr() net.Addr
	Close() error
}

// StreamConn adapts a QUIC connection and one bidirectional stream to the
// net.Conn interface expected by the protocol state machines.
type StreamConn struct {
	Conn   *quic.Conn
	Stream *quic.Stream
	once   sync.Once
}

func (c *StreamConn) Read(p []byte) (int, error)  { return c.Stream.Read(p) }
func (c *StreamConn) Write(p []byte) (int, error) { return c.Stream.Write(p) }

func (c *StreamConn) Close() error {
	var err error
	c.once.Do(func() {
		err = c.Stream.Close()
		_ = c.Conn.CloseWithError(0, "")
	})
	return err
}

func (c *StreamConn) LocalAddr() net.Addr  { return c.Conn.LocalAddr() }
func (c *StreamConn) RemoteAddr() net.Addr { return c.Conn.RemoteAddr() }

func (c *StreamConn) SetDeadline(t time.Time) error      { return c.Stream.SetDeadline(t) }
func (c *StreamConn) SetReadDeadline(t time.Time) error  { return c.Stream.SetReadDeadline(t) }
func (c *StreamConn) SetWriteDeadline(t time.Time) error { return c.Stream.SetWriteDeadline(t) }

func quicTLSConfig(base *tls.Config) *tls.Config {
	cfg := base.Clone()
	cfg.MinVersion = tls.VersionTLS13
	cfg.NextProtos = []string{ALPN}
	return cfg
}

// markPeerRejected clones cfg and records whether peer verification failed so
// dial callers can distinguish certificate rejection from an unreachable peer.
func markPeerRejected(cfg *tls.Config, rejected *atomic.Bool) *tls.Config {
	cfg = cfg.Clone()
	orig := cfg.VerifyPeerCertificate
	cfg.VerifyPeerCertificate = func(rawCerts [][]byte, chains [][]*x509.Certificate) error {
		var err error
		if orig != nil {
			err = orig(rawCerts, chains)
		}
		if err != nil {
			rejected.Store(true)
		}
		return err
	}
	return cfg
}

func wrapRejected(err error, rejected *atomic.Bool) error {
	if rejected.Load() {
		return fmt.Errorf("%w: %v", ErrPeerRejected, err)
	}
	return err
}

// ListenTCP starts a TCP listener. When tlsCfg is non-nil each accepted
// connection is wrapped with TLS.
func ListenTCP(addr string, tlsCfg *tls.Config) (Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &tcpListener{ln: ln, tlsCfg: tlsCfg}, nil
}

type tcpListener struct {
	ln     net.Listener
	tlsCfg *tls.Config
}

func (l *tcpListener) Accept() (net.Conn, error) {
	raw, err := l.ln.Accept()
	if err != nil {
		return nil, err
	}
	if l.tlsCfg == nil {
		return raw, nil
	}
	var rejected atomic.Bool
	tc := tls.Server(raw, markPeerRejected(l.tlsCfg, &rejected))
	_ = raw.SetDeadline(time.Now().Add(10 * time.Second))
	if err := tc.Handshake(); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("tls handshake failed: %w", wrapRejected(err, &rejected))
	}
	_ = raw.SetDeadline(time.Time{})
	return tc, nil
}

func (l *tcpListener) Addr() net.Addr { return l.ln.Addr() }
func (l *tcpListener) Close() error   { return l.ln.Close() }

// DialTCP connects to addr over TCP, performing the TLS handshake when tlsCfg
// is non-nil.
func DialTCP(ctx context.Context, addr string, tlsCfg *tls.Config) (net.Conn, error) {
	var d net.Dialer
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if tlsCfg == nil {
		return raw, nil
	}
	var rejected atomic.Bool
	tc := tls.Client(raw, markPeerRejected(tlsCfg, &rejected))
	if err := tc.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("tls handshake failed: %w", wrapRejected(err, &rejected))
	}
	return tc, nil
}

func quicConfig() *quic.Config {
	return &quic.Config{
		HandshakeIdleTimeout: 2 * time.Second,
		MaxIdleTimeout:       30 * time.Second,
		KeepAlivePeriod:      10 * time.Second,
		EnableDatagrams:      false,
	}
}

// ListenQUIC starts a QUIC listener on a UDP address. TLS 1.3 and the
// lan-mouse ALPN are enforced on a clone of tlsCfg.
func ListenQUIC(addr string, tlsCfg *tls.Config) (Listener, error) {
	if tlsCfg == nil {
		return nil, errors.New("quic requires a TLS config")
	}
	ln, err := quic.ListenAddr(addr, quicTLSConfig(tlsCfg), quicConfig())
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &quicListener{ln: ln, ctx: ctx, cancel: cancel}, nil
}

type quicListener struct {
	ln     *quic.Listener
	ctx    context.Context
	cancel context.CancelFunc
}

// Accept waits for a QUIC connection and opens the server-initiated
// bidirectional stream. The server writes the first protocol message, which
// creates the stream on the wire and unblocks the client's stream accept.
func (l *quicListener) Accept() (net.Conn, error) {
	qc, err := l.ln.Accept(l.ctx)
	if err != nil {
		return nil, err
	}
	stream, err := qc.OpenStreamSync(l.ctx)
	if err != nil {
		_ = qc.CloseWithError(0, "open stream failed")
		return nil, err
	}
	return &StreamConn{Conn: qc, Stream: stream}, nil
}

func (l *quicListener) Addr() net.Addr { return l.ln.Addr() }

func (l *quicListener) Close() error {
	l.cancel()
	return l.ln.Close()
}

// DialQUIC connects to addr over QUIC and accepts the server-initiated
// bidirectional stream.
func DialQUIC(ctx context.Context, addr string, tlsCfg *tls.Config) (net.Conn, error) {
	if tlsCfg == nil {
		return nil, errors.New("quic requires a TLS config")
	}
	var rejected atomic.Bool
	qc, err := quic.DialAddr(ctx, addr, markPeerRejected(quicTLSConfig(tlsCfg), &rejected), quicConfig())
	if err != nil {
		return nil, wrapRejected(err, &rejected)
	}
	stream, err := qc.AcceptStream(ctx)
	if err != nil {
		_ = qc.CloseWithError(0, "accept stream failed")
		return nil, err
	}
	return &StreamConn{Conn: qc, Stream: stream}, nil
}
