package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/redisx"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpcserver"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/ui"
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

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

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
		redirect := rpcserver.New(httpAddr, httpsRedirect(cfg.Server.HTTPSPort), nil)
		httpsAddr := net.JoinHostPort("", strconv.Itoa(cfg.Server.HTTPSPort))
		httpsSrv := rpcserver.New(httpsAddr, handler, cfg.Server.TLS)
		servers = []*rpcserver.Server{redirect, httpsSrv}
	} else if cfg.Server.TLS != nil {
		servers = []*rpcserver.Server{rpcserver.New(httpAddr, handler, cfg.Server.TLS)}
	} else {
		servers = []*rpcserver.Server{rpcserver.New(httpAddr, handler, nil)}
	}

	errCh := make(chan error, len(servers))
	for _, srv := range servers {
		go func(s *rpcserver.Server) {
			if err := s.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		}(srv)
	}

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		return fmt.Errorf("panel server: %w", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if mods.StopJobs != nil {
		if err := mods.StopJobs(shutdownCtx); err != nil {
			logger.Warn("river client stop", "error", err)
		}
	}
	for _, srv := range servers {
		_ = srv.Shutdown(15 * time.Second)
	}
	logger.Info("shutdown complete")
	return nil
}

func httpsRedirect(httpsPort int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(r.Host); err == nil {
			host = h
		}
		targetHost := host
		if httpsPort != 443 {
			targetHost = net.JoinHostPort(host, strconv.Itoa(httpsPort))
		}
		http.Redirect(w, r, "https://"+targetHost+r.URL.RequestURI(), http.StatusMovedPermanently)
	})
}
