package autotls

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newManager(t *testing.T, dir string, httpsPort int, hosts ...string) *Manager {
	t.Helper()
	m, err := New(Options{Hosts: hosts, Dir: dir, HTTPPort: 80, HTTPSPort: httpsPort})
	require.NoError(t, err)
	t.Cleanup(m.Stop)
	return m
}

func TestNewRejectsHostsThatCannotGetACertificate(t *testing.T) {
	for _, host := range []string{"192.168.1.5", "127.0.0.1", "localhost", "*.example.com", "panel", "fe80::1"} {
		_, err := New(Options{Hosts: []string{host}, Dir: t.TempDir(), HTTPPort: 80, HTTPSPort: 443})
		assert.Error(t, err, host)
	}
	newManager(t, t.TempDir(), 443, "panel.example.com", "203.0.113.7", "[2001:db8::1]")
}

func TestHTTPHandlerRedirectsOnlyPublicHosts(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	cases := []struct {
		host, path string
		port       int
		status     int
		location   string
	}{
		{"192.168.1.5", "/login", 443, 200, ""},
		{"localhost:80", "/login", 443, 200, ""},
		{"[::1]", "/login", 443, 200, ""},
		{"203.0.113.7", "/api/health", 443, 200, ""},
		{"203.0.113.7", "/setup?a=1", 443, 307, "https://203.0.113.7/setup?a=1"},
		{"panel.example.com:80", "/", 443, 307, "https://panel.example.com/"},
		{"panel.example.com", "/", 8443, 307, "https://panel.example.com:8443/"},
		{"[2001:db8::1]", "/", 443, 307, "https://[2001:db8::1]/"},
		{"evil.example/x", "/", 443, 400, ""},
	}
	for _, tc := range cases {
		m := newManager(t, t.TempDir(), tc.port)
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Host = tc.host
		rec := httptest.NewRecorder()
		m.HTTPHandler(next).ServeHTTP(rec, req)
		assert.Equal(t, tc.status, rec.Code, tc.host)
		assert.Equal(t, tc.location, rec.Header().Get("Location"), tc.host)
	}
}

func TestHTTPHandlerDoesNotRedirectBehindAnHTTPSProxy(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	for trusted, status := range map[bool]int{true: http.StatusOK, false: http.StatusTemporaryRedirect} {
		m := newManager(t, t.TempDir(), 443)
		m.opts.TrustProxy = trusted
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = "panel.example.com"
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		m.HTTPHandler(next).ServeHTTP(rec, req)
		assert.Equal(t, status, rec.Code, "trusted proxy: %v", trusted)
	}
}

func servedCertificate(t *testing.T, m *Manager, serverName string) []byte {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", m.TLSConfig())
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	go func() {
		if conn, err := ln.Accept(); err == nil {
			_ = conn.(*tls.Conn).Handshake()
			_ = conn.Close()
		}
	}()
	//nolint:gosec // the test checks which certificate is served, not its trust
	conn, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{ServerName: serverName, InsecureSkipVerify: true})
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	return conn.ConnectionState().PeerCertificates[0].Raw
}

func TestIPv6HostsUseTheShortForm(t *testing.T) {
	m := newManager(t, t.TempDir(), 443, "2001:db8:0:0:0:0:0:1")
	assert.Equal(t, []string{"2001:db8::1"}, m.opts.Hosts)
}

func TestSelfSignedCertificateIsServedUntilATrustedOneExists(t *testing.T) {
	dir := t.TempDir()
	first := servedCertificate(t, newManager(t, dir, 443), "")
	restarted := newManager(t, dir, 443, "panel.example.com", "203.0.113.7")
	for _, name := range []string{"", "panel.example.com", "other.example.com"} {
		assert.Equal(t, first, servedCertificate(t, restarted, name), "server name %q", name)
	}
}
