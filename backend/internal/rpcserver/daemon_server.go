// Package rpcserver wraps the panel HTTP handler with HTTP/2 (h2c or TLS).
// Browsers and daemons share one listener: REST, panel /rpc, and DaemonService.
package rpcserver

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"golang.org/x/net/http2"
	//nolint:staticcheck // SA1019: h2c still required for cleartext HTTP/2 daemon RPC
	"golang.org/x/net/http2/h2c"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

const (
	h2IdleTimeout     = 5 * time.Minute
	h2ReadIdleTimeout = 30 * time.Second
	h2PingTimeout     = 15 * time.Second
	tcpKeepAlive      = 30 * time.Second
)

// Server wraps the unified panel HTTP/2 listener.
type Server struct {
	http    *http.Server
	tls     *config.TLS
	autoTLS bool
	initErr error
	closed  atomic.Bool
}

func newHTTP2Server() *http2.Server {
	return &http2.Server{
		IdleTimeout:     h2IdleTimeout,
		ReadIdleTimeout: h2ReadIdleTimeout,
		PingTimeout:     h2PingTimeout,
	}
}

// WrapH2C enables cleartext HTTP/2 so Connect bidi streams work without TLS.
func WrapH2C(handler http.Handler) http.Handler {
	//nolint:staticcheck // SA1019: h2c.NewHandler wraps cleartext HTTP/2
	return h2c.NewHandler(handler, newHTTP2Server())
}

// New builds an HTTP server. When tlsCfg is set, ALPN negotiates h2.
// Otherwise the handler is wrapped with h2c.
func New(addr string, handler http.Handler, tlsCfg *config.TLS) *Server {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	var initErr error
	if tlsCfg != nil {
		tlsConf := &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}
		if tlsCfg.CAPath != "" {
			pool, err := loadClientCAPool(tlsCfg.CAPath)
			if err != nil {
				applog.With("rpc").Error("failed to load TLS client CA; refusing to disable mTLS", "error", err)
				initErr = fmt.Errorf("load TLS client CA %q: %w", tlsCfg.CAPath, err)
				// Fail closed: require client certs against an empty pool so no unverified client can connect.
				tlsConf.ClientCAs = x509.NewCertPool()
				tlsConf.ClientAuth = tls.RequireAndVerifyClientCert
			} else {
				tlsConf.ClientCAs = pool
				tlsConf.ClientAuth = tls.RequireAndVerifyClientCert
			}
		}
		srv.TLSConfig = tlsConf
		_ = http2.ConfigureServer(srv, newHTTP2Server())
	} else {
		srv.Handler = WrapH2C(handler)
	}
	return &Server{http: srv, tls: tlsCfg, initErr: initErr}
}

// NewAutoTLS builds an HTTPS server whose certificates come from tlsConf.
func NewAutoTLS(addr string, handler http.Handler, tlsConf *tls.Config) *Server {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
		TLSConfig:         tlsConf,
	}
	_ = http2.ConfigureServer(srv, newHTTP2Server())
	return &Server{http: srv, autoTLS: true}
}

// SetBaseContext configures the base context for all incoming requests and streams.
func (s *Server) SetBaseContext(fn func(net.Listener) context.Context) {
	s.http.BaseContext = fn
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

// Listen validates server initialization and binds the TCP listener without
// entering the accept loop yet so callers know the socket is ready before
// emitting readiness notifications.
func (s *Server) Listen() (net.Listener, error) {
	if s.initErr != nil {
		return nil, s.initErr
	}
	if s.tls != nil {
		if _, err := tls.LoadX509KeyPair(s.tls.CertPath, s.tls.KeyPath); err != nil {
			return nil, err
		}
	}
	lc := net.ListenConfig{KeepAlive: tcpKeepAlive}
	return lc.Listen(context.Background(), "tcp", s.http.Addr)
}

// Serve accepts connections on an already-bound listener until shutdown.
func (s *Server) Serve(ln net.Listener) error {
	if ln == nil {
		s.closed.Store(true)
		return errors.New("rpcserver: nil listener")
	}
	defer func() {
		s.closed.Store(true)
		_ = ln.Close()
	}()

	logger := applog.With("http")
	if s.autoTLS {
		logger.Info("panel listening (automatic HTTPS)", "addr", s.http.Addr)
		return s.http.ServeTLS(ln, "", "")
	}
	if s.tls != nil {
		logger.Info("panel listening (TLS)", "addr", s.http.Addr)
		return s.http.ServeTLS(ln, s.tls.CertPath, s.tls.KeyPath)
	}
	logger.Info("panel listening (h2c)", "addr", s.http.Addr)
	return s.http.Serve(ln)
}

// Start begins listening; blocks until shutdown or listen failure.
func (s *Server) Start() error {
	ln, err := s.Listen()
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

// IsClosed reports whether the server has been shut down, closed, or exited.
func (s *Server) IsClosed() bool {
	return s.closed.Load()
}

// Shutdown gracefully stops the listener.
func (s *Server) Shutdown(timeout time.Duration) error {
	s.closed.Store(true)
	ctx, cancel := timeoutContext(timeout)
	defer cancel()
	return s.http.Shutdown(ctx)
}

// Close immediately closes all active listeners and connections.
func (s *Server) Close() error {
	s.closed.Store(true)
	return s.http.Close()
}
