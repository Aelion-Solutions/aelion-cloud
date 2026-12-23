// Package rpcserver wraps the panel HTTP handler with HTTP/2 (h2c or TLS).
// Browsers and daemons share one listener: REST, panel /rpc, and DaemonService.
package rpcserver

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"time"

	"golang.org/x/net/http2"
	//nolint:staticcheck // SA1019: h2c still required for cleartext HTTP/2 daemon RPC
	"golang.org/x/net/http2/h2c"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

// Server wraps the unified panel HTTP/2 listener.
type Server struct {
	http *http.Server
	tls  *config.TLS
}

// WrapH2C enables cleartext HTTP/2 so Connect bidi streams work without TLS.
func WrapH2C(handler http.Handler) http.Handler {
	h2s := &http2.Server{IdleTimeout: 5 * time.Minute}
	//nolint:staticcheck // SA1019: h2c.NewHandler wraps cleartext HTTP/2
	return h2c.NewHandler(handler, h2s)
}

// New builds an HTTP server. When tlsCfg is set, ALPN negotiates h2.
// Otherwise the handler is wrapped with h2c.
func New(addr string, handler http.Handler, tlsCfg *config.TLS) *Server {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
	}
	if tlsCfg != nil {
		tlsConf := &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}
		if tlsCfg.CAPath != "" {
			pool, err := loadClientCAPool(tlsCfg.CAPath)
			if err != nil {
				applog.With("rpc").Error("failed to load TLS client CA; mTLS not enabled", "error", err)
			} else {
				tlsConf.ClientCAs = pool
				tlsConf.ClientAuth = tls.RequireAndVerifyClientCert
			}
		}
		srv.TLSConfig = tlsConf
	} else {
		srv.Handler = WrapH2C(handler)
	}
	return &Server{http: srv, tls: tlsCfg}
}

func loadClientCAPool(caPath string) (*x509.CertPool, error) {
	raw, err := os.ReadFile(caPath)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(raw) {
		return nil, fmt.Errorf("no valid certificates found in %s", caPath)
	}
	return pool, nil
}

// Start begins listening; blocks until shutdown or listen failure.
func (s *Server) Start() error {
	logger := applog.With("http")
	if s.tls != nil {
		logger.Info("panel listening (TLS)", "addr", s.http.Addr)
		return s.http.ListenAndServeTLS(s.tls.CertPath, s.tls.KeyPath)
	}
	logger.Info("panel listening (h2c)", "addr", s.http.Addr)
	return s.http.ListenAndServe()
}

// Shutdown gracefully stops the listener.
func (s *Server) Shutdown(timeout time.Duration) error {
	ctx, cancel := timeoutContext(timeout)
	defer cancel()
	return s.http.Shutdown(ctx)
}
