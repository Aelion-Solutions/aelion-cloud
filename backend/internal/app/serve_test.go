package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/loops"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpcserver"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
)

func writeTempTestCert(t *testing.T, dnsNames []string, ips []net.IP) string {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     dnsNames,
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "cert.pem")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHTTPSRedirectHardeningAndHostResolution(t *testing.T) {
	t.Parallel()

	// 1. Fails closed with 400 when canonical host is missing or invalid (never reflects r.Host).
	for _, bad := range []string{"", "   ", "evil.com/path", "user@evil.com", "*.wildcard.example.com", "bad..host", "://invalid"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://attacker.example.com/login", nil)
		req.Host = "attacker.example.com"
		httpsRedirect(443, bad).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("httpsRedirect(443, %q) = %d, want 400", bad, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Fatalf("unexpected Location header %q for invalid canonical host %q", loc, bad)
		}
	}

	// 2. Ignores attacker Host header and collapses protocol-relative paths.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://evil.example.com///evil.net/phish?x=1", nil)
	req.Host = "evil.example.com"
	httpsRedirect(443, "https://panel.example.com:8443/prefix").ServeHTTP(rec, req)
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "https://panel.example.com/evil.net/phish?x=1" {
		t.Fatalf("redirect = (%d, %q)", rec.Code, rec.Header().Get("Location"))
	}

	// 3. IPv6 canonical host formats cleanly on 443 and non-443.
	recV6 := httptest.NewRecorder()
	httpsRedirect(443, "[::1]").ServeHTTP(recV6, httptest.NewRequest(http.MethodGet, "http://evil.test/status", nil))
	if recV6.Code != http.StatusMovedPermanently || recV6.Header().Get("Location") != "https://[::1]/status" {
		t.Fatalf("ipv6 443 = (%d, %q)", recV6.Code, recV6.Header().Get("Location"))
	}
	recV6Custom := httptest.NewRecorder()
	httpsRedirect(8443, "::1").ServeHTTP(recV6Custom, httptest.NewRequest(http.MethodGet, "http://evil.test/status", nil))
	if recV6Custom.Code != http.StatusMovedPermanently || recV6Custom.Header().Get("Location") != "https://[::1]:8443/status" {
		t.Fatalf("ipv6 8443 = (%d, %q)", recV6Custom.Code, recV6Custom.Header().Get("Location"))
	}

	// 4. resolveCanonicalRedirectHost precedence: PublicBackendURL > FrontendURL > CORS.Origins > TLS cert DNS/IP.
	if got := resolveCanonicalRedirectHost(nil); got != "" {
		t.Fatalf("nil cfg = %q", got)
	}
	if got := resolveCanonicalRedirectHost(&config.Config{
		URLs: config.URLs{PublicBackendURL: "https://api.example.com", FrontendURL: "https://ui.example.com"},
	}); got != "api.example.com" {
		t.Fatalf("public url precedence = %q", got)
	}
	if got := resolveCanonicalRedirectHost(&config.Config{
		URLs: config.URLs{FrontendURL: "https://ui.example.com:8443"},
	}); got != "ui.example.com" {
		t.Fatalf("frontend url fallback = %q", got)
	}
	if got := resolveCanonicalRedirectHost(&config.Config{
		CORS: config.CORS{Origins: []string{"*", "https://cors.example.com"}},
	}); got != "cors.example.com" {
		t.Fatalf("cors origin fallback = %q", got)
	}

	certDNS := writeTempTestCert(t, []string{"*.wild.example.com", "cert.example.com"}, nil)
	if got := resolveCanonicalRedirectHost(&config.Config{
		Server: config.Server{TLS: &config.TLS{CertPath: certDNS}},
	}); got != "cert.example.com" {
		t.Fatalf("cert DNS fallback = %q", got)
	}

	certIP := writeTempTestCert(t, nil, []net.IP{net.ParseIP("127.0.0.1")})
	if got := resolveCanonicalRedirectHost(&config.Config{
		Server: config.Server{TLS: &config.TLS{CertPath: certIP}},
	}); got != "127.0.0.1" {
		t.Fatalf("cert IP fallback = %q", got)
	}

	// Bad cert files return empty cleanly.
	if got := extractHostFromCertFile(filepath.Join(t.TempDir(), "missing.pem")); got != "" {
		t.Fatalf("missing cert = %q", got)
	}
	badPEM := filepath.Join(t.TempDir(), "bad.pem")
	_ = os.WriteFile(badPEM, []byte("not-pem"), 0o600)
	if got := extractHostFromCertFile(badPEM); got != "" {
		t.Fatalf("bad pem = %q", got)
	}
	badDER := filepath.Join(t.TempDir(), "badder.pem")
	_ = os.WriteFile(badDER, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("corrupt")}), 0o600)
	if got := extractHostFromCertFile(badDER); got != "" {
		t.Fatalf("bad der = %q", got)
	}
}

func TestGracefulDrainCancelsStreamsClosesSessionsAndJoinsLoops(t *testing.T) {
	applog.InitTest()
	logger := applog.With("test")

	runCtx, cancelRun := context.WithCancel(context.Background())
	streamCtx, cancelStreams := context.WithCancel(context.Background())

	// Start a real loopback HTTP server with a long-lived stream handler bound to streamCtx.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	streamStarted := make(chan struct{})
	srv := rpcserver.New(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(streamStarted)
		<-r.Context().Done()
		w.WriteHeader(http.StatusOK)
	}), nil)
	srv.SetBaseContext(func(net.Listener) context.Context { return streamCtx })
	srvDone := make(chan error, 1)
	go func() { srvDone <- srv.Start() }()

	// Wait for TCP readiness.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c, dialErr := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if dialErr == nil {
			_ = c.Close()
			break
		}
	}

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, reqErr := http.Get("http://" + addr)
		if reqErr == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-streamStarted:
	case <-time.After(2 * time.Second):
		_ = srv.Close()
		t.Fatal("stream handler did not start")
	}

	// Register a live daemon session, a Manager heartbeat loop, a package loop, and StopJobs.
	reg := sessionregistry.New()
	var sessionClosed atomic.Bool
	reg.Register("node-drain", func(*services.ControlEvent) error { return nil }, func() {
		sessionClosed.Store(true)
	})
	mgr := nodes.NewManager(reg, nil, nil, 0)
	mgr.StartHeartbeatLoop(runCtx)

	var loopExited atomic.Bool
	loopStarted := make(chan struct{})
	loops.Start(runCtx, time.Hour, func(c context.Context) {
		close(loopStarted)
		<-c.Done()
		loopExited.Store(true)
	})
	select {
	case <-loopStarted:
	case <-time.After(2 * time.Second):
		cancelRun()
		cancelStreams()
		_ = srv.Close()
		t.Fatal("background loop did not start")
	}

	var stopJobsCalled atomic.Bool
	mods := &Modules{
		Registry:    reg,
		NodeManager: mgr,
		StopJobs: func(context.Context) error {
			stopJobsCalled.Store(true)
			return errors.New("simulated stop warning")
		},
	}

	gracefulDrain(logger, cancelRun, cancelStreams, []*rpcserver.Server{srv}, mods, 2*time.Second, 2*time.Second, 2*time.Second)

	<-reqDone
	<-srvDone

	if !sessionClosed.Load() {
		t.Fatal("expected daemon session closed during gracefulDrain")
	}
	if !stopJobsCalled.Load() {
		t.Fatal("expected StopJobs invoked during gracefulDrain")
	}
	if !loopExited.Load() {
		t.Fatal("expected background loop to exit before gracefulDrain returned")
	}
}

func TestGracefulDrainForceClosesStubbornServerOnTimeout(t *testing.T) {
	applog.InitTest()
	logger := applog.With("test")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	entered := make(chan struct{})
	release := make(chan struct{})
	srv := rpcserver.New(addr, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		w.WriteHeader(http.StatusOK)
	}), nil)
	srvDone := make(chan error, 1)
	go func() { srvDone <- srv.Start() }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c, dialErr := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if dialErr == nil {
			_ = c.Close()
			break
		}
	}

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, reqErr := http.Get("http://" + addr)
		if reqErr == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		_ = srv.Close()
		t.Fatal("stubborn handler did not start")
	}

	// Short shutdown timeout triggers forced s.Close() without hanging.
	gracefulDrain(logger, nil, nil, []*rpcserver.Server{srv}, nil, 30*time.Millisecond, 30*time.Millisecond, 30*time.Millisecond)
	close(release)
	<-reqDone
	<-srvDone
}
