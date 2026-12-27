package rpcserver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

func generateTestCertFiles(t *testing.T) (certPath, keyPath string) {
	t.Helper()

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "localhost"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:              []string{"localhost"},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	dir := t.TempDir()
	certPath = filepath.Join(dir, "cert.pem")
	keyPath = filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return certPath, keyPath
}

func reserveFreeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ephemeral port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func waitForTCPReady(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
	}
	t.Fatalf("server at %s did not accept TCP within %v", addr, timeout)
}

func TestTimeoutContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := timeoutContext(2 * time.Second)
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) <= 0 {
		t.Fatalf("expected active deadline, got ok=%v deadline=%v", ok, deadline)
	}
}

func TestLoadClientCAPool(t *testing.T) {
	t.Parallel()

	t.Run("missing file returns error", func(t *testing.T) {
		t.Parallel()
		if _, err := loadClientCAPool(filepath.Join(t.TempDir(), "missing.pem")); err == nil {
			t.Fatal("expected read error for missing file")
		}
	})

	t.Run("invalid PEM returns error", func(t *testing.T) {
		t.Parallel()
		bad := filepath.Join(t.TempDir(), "bad.pem")
		if err := os.WriteFile(bad, []byte("not-a-pem"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadClientCAPool(bad); err == nil || !strings.Contains(err.Error(), "no valid certificates") {
			t.Fatalf("expected invalid cert error, got %v", err)
		}
	})

	t.Run("valid PEM returns pool", func(t *testing.T) {
		t.Parallel()
		certPath, _ := generateTestCertFiles(t)
		pool, err := loadClientCAPool(certPath)
		if err != nil || pool == nil {
			t.Fatalf("loadClientCAPool = (%v, %v)", pool, err)
		}
	})
}

func TestNewServerTLSAndCleartextConfigurations(t *testing.T) {
	applog.InitTest()
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	t.Run("cleartext wraps h2c", func(t *testing.T) {
		srv := New("127.0.0.1:0", handler, nil)
		if srv.tls != nil || srv.http.TLSConfig != nil {
			t.Fatalf("expected cleartext config, got tls=%v tlsConf=%v", srv.tls, srv.http.TLSConfig)
		}
		if srv.http.ReadHeaderTimeout != 15*time.Second {
			t.Fatalf("ReadHeaderTimeout = %v", srv.http.ReadHeaderTimeout)
		}
		if srv.http.IdleTimeout != 2*time.Minute {
			t.Fatalf("IdleTimeout = %v", srv.http.IdleTimeout)
		}
	})

	t.Run("TLS without CA", func(t *testing.T) {
		certPath, keyPath := generateTestCertFiles(t)
		srv := New("127.0.0.1:0", handler, &config.TLS{CertPath: certPath, KeyPath: keyPath})
		if srv.http.TLSConfig == nil || srv.http.TLSConfig.MinVersion != tls.VersionTLS12 {
			t.Fatalf("unexpected TLSConfig: %+v", srv.http.TLSConfig)
		}
		if srv.http.TLSConfig.ClientCAs != nil || srv.http.TLSConfig.ClientAuth != tls.NoClientCert {
			t.Fatal("expected mTLS disabled without CAPath")
		}
	})

	t.Run("TLS with valid CA enables mTLS", func(t *testing.T) {
		certPath, keyPath := generateTestCertFiles(t)
		srv := New("127.0.0.1:0", handler, &config.TLS{CertPath: certPath, KeyPath: keyPath, CAPath: certPath})
		if srv.http.TLSConfig.ClientCAs == nil || srv.http.TLSConfig.ClientAuth != tls.RequireAndVerifyClientCert {
			t.Fatalf("expected mTLS enabled, got auth=%v", srv.http.TLSConfig.ClientAuth)
		}
	})

	t.Run("TLS with bad CA fails closed and refuses to start", func(t *testing.T) {
		certPath, keyPath := generateTestCertFiles(t)
		srv := New("127.0.0.1:0", handler, &config.TLS{
			CertPath: certPath,
			KeyPath:  keyPath,
			CAPath:   filepath.Join(t.TempDir(), "nonexistent.pem"),
		})
		if srv.initErr == nil {
			t.Fatal("expected initErr when CAPath cannot be loaded")
		}
		if srv.http.TLSConfig.ClientCAs == nil || srv.http.TLSConfig.ClientAuth != tls.RequireAndVerifyClientCert {
			t.Fatalf("expected fail-closed mTLS config on invalid CA, got auth=%v", srv.http.TLSConfig.ClientAuth)
		}
		if err := srv.Start(); err == nil || !strings.Contains(err.Error(), "load TLS client CA") {
			t.Fatalf("expected Start() to fail closed with CA error, got %v", err)
		}
	})

	t.Run("HTTP/2 server configures ReadIdleTimeout and PingTimeout", func(t *testing.T) {
		h2s := newHTTP2Server()
		if h2s.ReadIdleTimeout != 30*time.Second || h2s.PingTimeout != 15*time.Second || h2s.IdleTimeout != 5*time.Minute {
			t.Fatalf("unexpected http2 server timeouts: %+v", h2s)
		}
	})
}

func TestServerBaseContextAndForceClose(t *testing.T) {
	applog.InitTest()
	streamStarted := make(chan struct{})
	streamCanceled := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(streamStarted)
		<-r.Context().Done()
		close(streamCanceled)
		w.WriteHeader(http.StatusOK)
	})

	addr := reserveFreeAddr(t)
	srv := New(addr, handler, nil)
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	srv.SetBaseContext(func(net.Listener) context.Context { return baseCtx })

	done := make(chan error, 1)
	go func() { done <- srv.Start() }()
	waitForTCPReady(t, addr, 2*time.Second)

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := http.Get("http://" + addr)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	select {
	case <-streamStarted:
	case <-time.After(2 * time.Second):
		_ = srv.Close()
		t.Fatal("handler did not start")
	}

	cancelBase()
	select {
	case <-streamCanceled:
	case <-time.After(2 * time.Second):
		_ = srv.Close()
		t.Fatal("SetBaseContext cancellation did not propagate to active request")
	}

	if err := srv.Shutdown(2 * time.Second); err != nil {
		t.Fatalf("Shutdown after BaseContext cancel failed: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	<-reqDone
	<-done
}

func TestServerStartAndShutdownCleartextAndTLS(t *testing.T) {
	applog.InitTest()
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("pong"))
	})

	t.Run("cleartext Start and Shutdown", func(t *testing.T) {
		addr := reserveFreeAddr(t)
		srv := New(addr, handler, nil)

		done := make(chan error, 1)
		go func() { done <- srv.Start() }()

		waitForTCPReady(t, addr, 2*time.Second)

		resp, err := http.Get("http://" + addr)
		if err != nil {
			t.Fatalf("HTTP GET failed: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != "pong" {
			t.Fatalf("response = (%d, %q)", resp.StatusCode, string(body))
		}

		if err := srv.Shutdown(2 * time.Second); err != nil {
			t.Fatalf("Shutdown failed: %v", err)
		}
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Fatalf("Start returned unexpected error: %v", err)
		}
	})

	t.Run("TLS Start and Shutdown", func(t *testing.T) {
		certPath, keyPath := generateTestCertFiles(t)
		addr := reserveFreeAddr(t)
		srv := New(addr, handler, &config.TLS{CertPath: certPath, KeyPath: keyPath})

		done := make(chan error, 1)
		go func() { done <- srv.Start() }()

		waitForTCPReady(t, addr, 2*time.Second)

		pool, err := loadClientCAPool(certPath)
		if err != nil {
			t.Fatalf("load CA pool: %v", err)
		}
		client := &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
			},
		}
		resp, err := client.Get("https://" + addr)
		if err != nil {
			t.Fatalf("HTTPS GET failed: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != "pong" {
			t.Fatalf("HTTPS response = (%d, %q)", resp.StatusCode, string(body))
		}

		if err := srv.Shutdown(2 * time.Second); err != nil {
			t.Fatalf("TLS Shutdown failed: %v", err)
		}
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Fatalf("TLS Start returned unexpected error: %v", err)
		}
	})

	t.Run("TLS Start fails cleanly on missing cert", func(t *testing.T) {
		srv := New("127.0.0.1:0", handler, &config.TLS{
			CertPath: filepath.Join(t.TempDir(), "missing.crt"),
			KeyPath:  filepath.Join(t.TempDir(), "missing.key"),
		})
		if err := srv.Start(); err == nil {
			t.Fatal("expected error starting TLS server with missing cert")
		}
	})
}

func TestServerListenServeAndIsClosed(t *testing.T) {
	applog.InitTest()
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("alive"))
	})

	t.Run("Listen then Serve tracks IsClosed lifecycle", func(t *testing.T) {
		srv := New("127.0.0.1:0", handler, nil)
		if srv.IsClosed() {
			t.Fatal("new server should not be closed")
		}
		ln, err := srv.Listen()
		if err != nil {
			t.Fatalf("Listen: %v", err)
		}
		if srv.IsClosed() {
			_ = ln.Close()
			t.Fatal("listening server should not be closed")
		}
		done := make(chan error, 1)
		go func() { done <- srv.Serve(ln) }()

		waitForTCPReady(t, ln.Addr().String(), 2*time.Second)
		if srv.IsClosed() {
			_ = srv.Close()
			t.Fatal("serving server should not be closed")
		}

		if err := srv.Shutdown(2 * time.Second); err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
		if !srv.IsClosed() {
			t.Fatal("expected IsClosed() == true after Shutdown")
		}
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Fatalf("Serve returned unexpected error: %v", err)
		}
	})

	t.Run("Serve nil listener marks server closed and returns error", func(t *testing.T) {
		srv := New("127.0.0.1:0", handler, nil)
		if err := srv.Serve(nil); err == nil {
			t.Fatal("expected error from Serve(nil)")
		}
		if !srv.IsClosed() {
			t.Fatal("expected IsClosed() == true after Serve(nil)")
		}
	})
}
