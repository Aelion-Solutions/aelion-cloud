// Package autotls gives the panel HTTPS without a reverse proxy.
//
// Hosts listed in AUTO_HTTPS_HOSTS get a certificate from Let's Encrypt, which
// is renewed in the background. Until one is issued, and for every other
// address, the panel answers with a self-signed certificate so the setup
// wizard stays reachable.
package autotls

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/caddyserver/certmagic"
	"go.uber.org/zap"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
)

// ipProfile is the Let's Encrypt profile that may contain IP addresses.
const ipProfile = "shortlived"

// Options configures a Manager.
type Options struct {
	Hosts     []string // domains or public IPs that get a trusted certificate
	Email     string   // optional ACME account address
	CA        string   // ACME directory URL; empty means Let's Encrypt
	Dir       string   // where keys and certificates are stored
	HTTPPort  int
	HTTPSPort int
	// TrustProxy is set when a reverse proxy may handle HTTPS in front.
	TrustProxy bool
	Logger     *slog.Logger
}

// Manager obtains certificates and picks one for every TLS handshake.
type Manager struct {
	opts    Options
	cache   *certmagic.Cache
	domains *certmagic.Config
	ips     *certmagic.Config
	// Both issuers share the storage in Dir, so either one can answer the
	// HTTP challenges of the other.
	issuer   *certmagic.ACMEIssuer
	fallback *tls.Certificate
	ipHost   string
}

// New prepares the manager and loads or creates the self-signed certificate.
func New(opts Options) (*Manager, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.CA == "" {
		opts.CA = certmagic.LetsEncryptProductionCA
	}
	hosts := make([]string, 0, len(opts.Hosts))
	for _, h := range opts.Hosts {
		h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "[]"))
		if h == "" {
			continue
		}
		if !certmagic.SubjectIsIP(h) && (!certmagic.SubjectQualifiesForPublicCert(h) || !strings.Contains(h, ".")) {
			return nil, fmt.Errorf("AUTO_HTTPS_HOSTS: %q is not a public domain or IP address", h)
		}
		if ip := net.ParseIP(h); ip != nil {
			if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				return nil, fmt.Errorf("AUTO_HTTPS_HOSTS: %s is a private address and cannot get a certificate", h)
			}
			// Certificates hold the short form of an IPv6 address.
			h = ip.String()
		}
		if strings.Contains(h, "*") {
			return nil, fmt.Errorf("AUTO_HTTPS_HOSTS: wildcard %q is not supported", h)
		}
		hosts = append(hosts, h)
	}
	opts.Hosts = hosts

	fallback, err := loadOrCreateSelfSigned(opts.Dir, hosts)
	if err != nil {
		return nil, fmt.Errorf("self-signed certificate: %w", err)
	}

	m := &Manager{opts: opts, fallback: fallback}
	quiet := zap.NewNop()
	m.cache = certmagic.NewCache(certmagic.CacheOptions{
		GetConfigForCert: func(cert certmagic.Certificate) (*certmagic.Config, error) {
			if len(cert.Names) > 0 && certmagic.SubjectIsIP(cert.Names[0]) {
				return m.ips, nil
			}
			return m.domains, nil
		},
		Logger: quiet,
	})
	storage := &certmagic.FileStorage{Path: filepath.Join(opts.Dir, "acme")}
	newConfig := func(profile string) (*certmagic.Config, *certmagic.ACMEIssuer) {
		cfg := certmagic.New(m.cache, certmagic.Config{
			Storage: storage,
			Logger:  quiet,
			OnEvent: m.onEvent,
		})
		issuer := certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{
			CA:             opts.CA,
			Email:          opts.Email,
			Agreed:         true,
			Profile:        profile,
			AltHTTPPort:    opts.HTTPPort,
			AltTLSALPNPort: opts.HTTPSPort,
			Logger:         quiet,
		})
		cfg.Issuers = []certmagic.Issuer{issuer}
		return cfg, issuer
	}
	m.domains, m.issuer = newConfig("")
	m.ips, _ = newConfig(ipProfile)
	for _, h := range hosts {
		if certmagic.SubjectIsIP(h) {
			m.ipHost = h
			break
		}
	}
	return m, nil
}

// Start obtains missing certificates in the background and keeps them renewed
// until ctx ends. The panel must already listen on its HTTP and HTTPS ports.
func (m *Manager) Start(ctx context.Context) error {
	var domains, ips []string
	for _, h := range m.opts.Hosts {
		if certmagic.SubjectIsIP(h) {
			ips = append(ips, h)
		} else {
			domains = append(domains, h)
		}
	}
	if len(domains) > 0 {
		if err := m.domains.ManageAsync(ctx, domains); err != nil {
			return err
		}
	}
	if len(ips) > 0 {
		if err := m.ips.ManageAsync(ctx, ips); err != nil {
			return err
		}
	}
	return nil
}

// Stop ends certificate maintenance.
func (m *Manager) Stop() { m.cache.Stop() }

// TLSConfig returns the configuration for the HTTPS listener.
func (m *Manager) TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"h2", "http/1.1", "acme-tls/1"},
		GetCertificate: m.getCertificate,
	}
}

func (m *Manager) getCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	challenge := len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == "acme-tls/1"
	if challenge {
		return m.domains.GetCertificate(hello)
	}
	// Clients send no server name for a plain IP address, and behind NAT the
	// local address differs from the public one.
	if hello.ServerName == "" {
		if m.ipHost == "" {
			return m.fallback, nil
		}
		named := *hello
		named.ServerName = m.ipHost
		hello = &named
	}
	for _, host := range m.opts.Hosts {
		if !strings.EqualFold(host, hello.ServerName) {
			continue
		}
		if cert, err := m.domains.GetCertificate(hello); err == nil && cert != nil {
			return cert, nil
		}
		break
	}
	return m.fallback, nil
}

// HTTPHandler answers ACME challenges and moves requests for public addresses
// to HTTPS, because signing in over plain HTTP is only allowed for localhost
// and private addresses. Those keep working over HTTP.
func (m *Manager) HTTPHandler(next http.Handler) http.Handler {
	return m.issuer.HTTPChallengeHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		// Behind a proxy that already speaks HTTPS a redirect would never end.
		proxied := m.opts.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
		if proxied || host == "" || r.URL.Path == "/api/health" || auth.IsTrustedInsecureHost(r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		if !validHost(host) {
			http.Error(w, "Invalid host", http.StatusBadRequest)
			return
		}
		target := host
		if m.opts.HTTPSPort != 443 {
			target = net.JoinHostPort(host, strconv.Itoa(m.opts.HTTPSPort))
		} else if strings.Contains(host, ":") {
			target = "[" + host + "]"
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "https://"+target+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	}))
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) > 253 {
		return false
	}
	for _, r := range host {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '.' {
			return false
		}
	}
	return true
}

func (m *Manager) onEvent(_ context.Context, event string, data map[string]any) error {
	switch event {
	case "cert_obtained":
		m.opts.Logger.Info("HTTPS certificate ready", "host", data["identifier"], "renewal", data["renewal"])
	case "cert_failed":
		m.opts.Logger.Warn("HTTPS certificate not issued yet, retrying. Ports 80 and 443 must be reachable from the internet and the domain must point to this machine",
			"host", data["identifier"], "error", fmt.Sprint(data["error"]))
	}
	return nil
}

const selfSignedLifetime = 2 * 365 * 24 * time.Hour
