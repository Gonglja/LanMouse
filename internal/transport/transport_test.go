package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/lan-mouse/lan-mouse/internal/secure"
)

func testServerTLS(t *testing.T) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "server.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := secure.ServerConfig(id, false)
	cfg.ClientAuth = tls.NoClientCert
	return cfg
}

func testClientTLS(t *testing.T) *tls.Config {
	t.Helper()
	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := secure.ClientConfig(id, false)
	cfg.InsecureSkipVerify = true
	return cfg
}

func echoServer(t *testing.T, ln Listener) {
	t.Helper()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				// The server writes first, mirroring the reference server hello.
				_, _ = c.Write([]byte("ready"))
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()
}

func TestStreamConnEcho(t *testing.T) {
	ln, err := ListenQUIC("127.0.0.1:0", testServerTLS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	echoServer(t, ln)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := DialQUIC(ctx, ln.Addr().String(), testClientTLS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ready" {
		t.Fatalf("greeting = %q", buf)
	}
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf = make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q", buf)
	}

	// An expired read deadline must surface as an error instead of hanging.
	_ = conn.SetReadDeadline(time.Now().Add(-time.Second))
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("expected deadline error")
	}
}

func TestTCPListenerWithTLS(t *testing.T) {
	ln, err := ListenTCP("127.0.0.1:0", testServerTLS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	echoServer(t, ln)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := DialTCP(ctx, ln.Addr().String(), testClientTLS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	greeting := make([]byte, 5)
	if _, err := io.ReadFull(conn, greeting); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("pong")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "pong" {
		t.Fatalf("echo = %q", buf)
	}
}

func TestQUICRejectsPeerAndMarksError(t *testing.T) {
	ln, err := ListenQUIC("127.0.0.1:0", testServerTLS(t))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() { _, _ = ln.Accept() }()

	id, err := secure.LoadOrCreate(filepath.Join(t.TempDir(), "client.pem"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := secure.ClientConfig(id, false)
	cfg.InsecureSkipVerify = true
	cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		return errors.New("rejected by test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err = DialQUIC(ctx, ln.Addr().String(), cfg)
	if !errors.Is(err, ErrPeerRejected) {
		t.Fatalf("expected ErrPeerRejected, got %v", err)
	}
}
