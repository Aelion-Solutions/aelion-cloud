package app

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/loops"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/redisx"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpcserver"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/ui"
)

const (
	shutdownHTTPTimeout  = 10 * time.Second
	shutdownJobsTimeout  = 10 * time.Second
	shutdownLoopsTimeout = 5 * time.Second
)

// Run loads config, wires modules, and serves UI + API + daemon RPC on one listener.
func Run(parent context.Context) error {
	if err := appdir.Ensure(); err != nil {
		return fmt.Errorf("app dir: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.ApplyDevSecrets(func() string {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		return base64.RawURLEncoding.EncodeToString(buf)
	})

	applog.Init(cfg.Logging, cfg.Server.Env)
	logger := applog.With("startup")
	logger.Info("starting aelion panel",
		"env", string(cfg.Server.Env),
		"port", cfg.Server.Port,
		"httpsPort", cfg.Server.HTTPSPort,
		"serveUI", cfg.Server.ServeUI,
		"dataDir", appdir.DataDir(),
		"logFile", cfg.Logging.FilePath,
		"envFile", appdir.EnvFile(),
	)
	if cfg.Daemon.RPCPort != 0 {
		logger.Warn("DAEMON_RPC_PORT is deprecated and ignored; UI, API, and daemon RPC share PORT/HTTPS_PORT")
	}

	sigCtx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancelRun := context.WithCancel(sigCtx)
	defer cancelRun()

	st, err := store.Connect(ctx, cfg.Database.URL)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := jobs.MigrateRiver(ctx, st.Pool); err != nil {
		return fmt.Errorf("migrate river: %w", err)
	}
	logger.Info("database ready (migrations applied)")

	bus := eventbus.NewBus()
	publisher := eventbus.NewPublisher(bus, st.Queries)

	logSink := store.NewLogSink(st, publisher)
	defer logSink.Close()

	rdb, err := redisx.Connect(ctx, cfg.Redis.URL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()
	logger.Info("redis ready")

	deps := &httpapi.Deps{
		Config: cfg,
		Mounts: map[string]http.Handler{},
	}
	mods, err := RegisterModules(ctx, Options{
		DataDir:     appdir.DataDir(),
		InstallPath: appdir.InstallPath(),
	}, deps, st, rdb, bus, publisher)
	if err != nil {
		return err
	}

	if cfg.Server.ServeUI {
		uiHandler, err := ui.New(cfg.Server.UIDir)
		if err != nil {
			return fmt.Errorf("ui: %w", err)
		}
		deps.UI = uiHandler
	}

	handler := httpapi.NewRouter(deps)
	httpAddr := net.JoinHostPort("", strconv.Itoa(cfg.Server.Port))

	var servers []*rpcserver.Server
	if cfg.Server.TLS != nil && cfg.Server.HTTPSPort > 0 {
		canonicalHost := resolveCanonicalRedirectHost(cfg)
		if canonicalHost == "" {
			logger.Warn("HTTP->HTTPS redirect enabled without a configured canonical host; set AELION_PUBLIC_URL")
		}
		redirect := rpcserver.New(httpAddr, httpsRedirect(cfg.Server.HTTPSPort, canonicalHost), nil)
		httpsAddr := net.JoinHostPort("", strconv.Itoa(cfg.Server.HTTPSPort))
		httpsSrv := rpcserver.New(httpsAddr, handler, cfg.Server.TLS)
		servers = []*rpcserver.Server{redirect, httpsSrv}
	} else if cfg.Server.TLS != nil {
		servers = []*rpcserver.Server{rpcserver.New(httpAddr, handler, cfg.Server.TLS)}
	} else {
		servers = []*rpcserver.Server{rpcserver.New(httpAddr, handler, nil)}
	}

	streamCtx, cancelStreams := context.WithCancel(context.Background())
	defer cancelStreams()
	for _, srv := range servers {
		srv.SetBaseContext(func(net.Listener) context.Context { return streamCtx })
	}

	errCh := make(chan error, len(servers))
	for _, srv := range servers {
		go func(s *rpcserver.Server) {
			if err := s.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}(srv)
	}

	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		logger.Error("panel listener failed; shutting down", "error", err)
		runErr = fmt.Errorf("panel server: %w", err)
	}

	gracefulDrain(logger, cancelRun, cancelStreams, servers, mods, shutdownHTTPTimeout, shutdownJobsTimeout, shutdownLoopsTimeout)
	logger.Info("shutdown complete")
	return runErr
}

func gracefulDrain(
	logger *slog.Logger,
	cancelRun context.CancelFunc,
	cancelStreams context.CancelFunc,
	servers []*rpcserver.Server,
	mods *Modules,
	serverTimeout time.Duration,
	jobsTimeout time.Duration,
	loopsTimeout time.Duration,
) {
	if cancelRun != nil {
		cancelRun()
	}
	if cancelStreams != nil {
		cancelStreams()
	}
	if mods != nil && mods.Registry != nil {
		for _, id := range mods.Registry.ConnectedNodeIDs() {
			mods.Registry.CloseSession(id)
		}
	}

	var wg sync.WaitGroup
	for _, srv := range servers {
		wg.Add(1)
		go func(s *rpcserver.Server) {
			defer wg.Done()
			if err := s.Shutdown(serverTimeout); err != nil {
				logger.Warn("http server shutdown timed out; forcing close", "error", err)
				_ = s.Close()
			}
		}(srv)
	}
	if mods != nil && mods.StopJobs != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			stopCtx, cancel := context.WithTimeout(context.Background(), jobsTimeout)
			defer cancel()
			if err := mods.StopJobs(stopCtx); err != nil {
				logger.Warn("river client stop", "error", err)
			}
		}()
	}
	wg.Wait()

	waitCtx, waitCancel := context.WithTimeout(context.Background(), loopsTimeout)
	defer waitCancel()
	if err := loops.Wait(waitCtx); err != nil {
		logger.Warn("background loops did not exit before shutdown deadline", "error", err)
	}
	if mods != nil && mods.NodeManager != nil {
		if err := mods.NodeManager.Wait(waitCtx); err != nil {
			logger.Warn("node manager loop did not exit before shutdown deadline", "error", err)
		}
	}
}

func resolveCanonicalRedirectHost(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	if host := extractCanonicalHost(cfg.URLs.PublicBackendURL); host != "" {
		return host
	}
	if host := extractCanonicalHost(cfg.URLs.FrontendURL); host != "" {
		return host
	}
	for _, origin := range cfg.CORS.Origins {
		if strings.TrimSpace(origin) == "*" {
			continue
		}
		if host := extractCanonicalHost(origin); host != "" {
			return host
		}
	}
	if cfg.Server.TLS != nil && cfg.Server.TLS.CertPath != "" {
		if host := extractHostFromCertFile(cfg.Server.TLS.CertPath); host != "" {
			return host
		}
	}
	return ""
}

func extractCanonicalHost(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var host string
	if strings.Contains(trimmed, "://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return ""
		}
		host = u.Hostname()
	} else {
		host = trimmed
		if h, _, err := net.SplitHostPort(trimmed); err == nil {
			host = h
		} else if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			host = trimmed[1 : len(trimmed)-1]
		}
	}
	if !isSafeRedirectHost(host) {
		return ""
	}
	return host
}

func isSafeRedirectHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if strings.ContainsAny(host, " \t\r\n/\\@?#*:") {
		return false
	}
	for _, r := range host {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '.'
		if !valid {
			return false
		}
	}
	return !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".") && !strings.Contains(host, "..")
}

func extractHostFromCertFile(certPath string) string {
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return ""
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return ""
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return ""
	}
	for _, name := range cert.DNSNames {
		if isSafeRedirectHost(name) {
			return name
		}
	}
	for _, ip := range cert.IPAddresses {
		if ipStr := ip.String(); isSafeRedirectHost(ipStr) {
			return ipStr
		}
	}
	return ""
}

func httpsRedirect(httpsPort int, canonicalHost string) http.Handler {
	host := extractCanonicalHost(canonicalHost)
	if host == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "HTTPS redirect host is not configured", http.StatusBadRequest)
		})
	}
	targetHost := host
	if httpsPort > 0 && httpsPort != 443 {
		targetHost = net.JoinHostPort(host, strconv.Itoa(httpsPort))
	} else if strings.Contains(host, ":") {
		targetHost = "[" + host + "]"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := r.URL.Path
		if !strings.HasPrefix(cleanPath, "/") {
			cleanPath = "/" + cleanPath
		}
		for strings.HasPrefix(cleanPath, "//") {
			cleanPath = cleanPath[1:]
		}
		target := (&url.URL{
			Scheme:   "https",
			Host:     targetHost,
			Path:     cleanPath,
			RawQuery: r.URL.RawQuery,
		}).String()
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	})
}
