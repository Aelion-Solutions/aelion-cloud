package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/configmgr"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/healing"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/lock"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/monitor"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/rpc"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/snapshot"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/startup"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
)

const shutdownTimeout = 90 * time.Second

var (
	processCancelMu sync.Mutex
	processCancel   context.CancelFunc
)

func setProcessCancel(fn context.CancelFunc) {
	processCancelMu.Lock()
	defer processCancelMu.Unlock()
	processCancel = fn
}

// RequestShutdown cancels the running daemon (used by the OS service Stop hook).
func RequestShutdown() {
	processCancelMu.Lock()
	fn := processCancel
	processCancelMu.Unlock()
	if fn != nil {
		fn()
	}
}

// Daemon holds runtime state for the foreground daemon process.
type Daemon struct {
	dataDir         string
	lockHandle      *lock.Handle
	sessionMu       sync.Mutex
	rpcSession      rpc.Session
	adminServer     *admin.Server
	servicesStarted bool
	reconnectMu     sync.Mutex
	reconnectTimer  *time.Timer
}

// StartDaemon runs the daemon service in foreground mode.
func StartDaemon() error {
	dataDir := paths.DataDir()
	d := &Daemon{dataDir: dataDir}

	handle, err := lock.Acquire(dataDir)
	if err != nil {
		return err
	}
	d.lockHandle = handle
	defer func() {
		if d.lockHandle != nil {
			_ = d.lockHandle.Release()
			d.lockHandle = nil
		}
	}()

	if startup.IsTTY() {
		startup.DisplayBanner()
		startup.DisplaySeparator()
	} else {
		startup.DisplayCompactBanner()
	}

	checks, err := startup.RunSelfChecks(dataDir)
	if err != nil {
		return err
	}
	if checks.CriticalFailure {
		fmt.Fprintln(os.Stderr, "\nCannot start daemon due to critical issues.")
		return fmt.Errorf("self-check failed")
	}
	startup.DisplaySeparator()

	creds, err := auth.LoadCredentials(dataDir)
	if err != nil || creds == nil {
		return fmt.Errorf("failed to load credentials; please re-register")
	}

	if err := configmgr.Default.Initialize(dataDir); err != nil {
		return err
	}
	healing.Default.SetDataDir(dataDir)
	startup.DisplayConnectionInfo(creds.NodeName, creds.NodeID, creds.BackendURL)

	if auth.KeysNeedRotation(creds) {
		log.Warn("keys are overdue for rotation; run: aelion-daemon rotate-keys")
	}

	for _, path := range []string{
		config.C.Paths.Servers,
		config.C.Paths.Templates,
		config.C.Paths.Logs,
		config.C.Paths.Cache,
	} {
		if err := os.MkdirAll(path, fsperm.Dir); err != nil {
			return fmt.Errorf("create daemon directory %s: %w", path, err)
		}
		fsperm.ChmodDir(path)
	}

	if err := sftp.Default.Start(); err != nil {
		log.Error("SFTP listener failed to start", "error", err)
	}

	// Kill leftover JVMs from a previous daemon process. Do not adopt them -
	// external PIDs have no stdout/stdin pipes (no console/metrics/commands).
	// Backend desired-sync then clean-starts any servers that should still be up.
	if n, err := server.Default.KillStaleRuntimeServers(); err != nil {
		log.Warn("failed to clean stale runtime processes", "error", err)
	} else if n > 0 {
		log.Info("killed stale runtime processes", "count", n)
	}

	adminSrv, err := admin.NewServer(admin.ResolveBind(), admin.RuntimeStatus{
		NodeID:    creds.NodeID,
		NodeName:  creds.NodeName,
		PanelURL:  creds.BackendURL,
		Version:   version.Version,
		PID:       os.Getpid(),
		RpcStatus: admin.RpcStatusDisconnected,
	})
	if err != nil {
		return fmt.Errorf("admin server: %w", err)
	}
	d.adminServer = adminSrv

	// Wire the shutdown callback before starting the listener so a POST /shutdown
	// that races the daemon's startup cannot be accepted without triggering cancel.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	setProcessCancel(cancel)
	defer setProcessCancel(nil)
	adminSrv.SetOnShutdown(cancel)

	if err := adminSrv.Start(); err != nil {
		return fmt.Errorf("admin server start: %w", err)
	}
	defer adminSrv.Stop()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	reconnectAttempts := 0
	maxReconnect := 10
	baseDelay := 3 * time.Second
	isFirstConnect := true

	var connect func()
	connect = func() {
		if ctx.Err() != nil {
			return
		}
		d.sessionMu.Lock()
		prevSession := d.rpcSession
		d.rpcSession = nil
		d.sessionMu.Unlock()
		if prevSession != nil {
			_ = prevSession.Disconnect()
		}
		rpcURL := rpc.RPCBaseURL(creds.BackendURL)
		d.adminServer.Update(func(st *admin.RuntimeStatus) {
			st.RpcStatus = admin.RpcStatusConnecting
			st.PanelURL = creds.BackendURL
			st.RpcURL = rpcURL
			st.LastError = ""
		})

		session, err := rpc.StartSession(creds.NodeID, creds.PrivateKey, creds.BackendURL, rpc.StartSessionOptions{
			OnConnected: func() {
				connectedAt := time.Now().UTC().Format(time.RFC3339)
				d.adminServer.Update(func(st *admin.RuntimeStatus) {
					st.RpcStatus = admin.RpcStatusConnected
					st.PanelURL = creds.BackendURL
					st.RpcURL = rpcURL
					st.ConnectedAt = connectedAt
					st.LastError = ""
				})
				d.sessionMu.Lock()
				first := isFirstConnect
				startServices := first && !d.servicesStarted
				if first {
					isFirstConnect = false
					d.servicesStarted = true
				}
				reconnectAttempts = 0
				d.sessionMu.Unlock()
				if first {
					log.Info("connected to backend via RPC", "rpcUrl", rpcURL)
					startup.DisplayStartupComplete()
					if startServices {
						healing.Default.Start(30 * time.Second)
						monitor.Default.Start(5 * time.Second)
						statsMs := config.C.Servers.StatsIntervalMs
						if statsMs < 1000 {
							statsMs = 1000
						}
						server.Default.StartStatsCollection(time.Duration(statsMs) * time.Millisecond)
					}
				} else {
					log.Info("reconnected to backend via RPC", "rpcUrl", rpcURL)
				}
			},
			OnDisconnected: func(reason string) {
				log.Warn("disconnected from backend RPC", "reason", reason)
				d.adminServer.Update(func(st *admin.RuntimeStatus) {
					st.RpcStatus = admin.RpcStatusDisconnected
					st.LastDisconnectAt = time.Now().UTC().Format(time.RFC3339)
					st.LastError = reason
				})
				if reason == "locked" {
					d.scheduleAfter(ctx, 60*time.Second, connect)
					return
				}
				scheduleReconnect(ctx, d, d.adminServer, &reconnectAttempts, maxReconnect, baseDelay, reason, connect)
			},
			OnAuthError: func(message string) {
				log.Error("authentication failed", "error", message)
				d.adminServer.Update(func(st *admin.RuntimeStatus) {
					st.RpcStatus = admin.RpcStatusAuthFailed
					st.LastDisconnectAt = time.Now().UTC().Format(time.RFC3339)
					st.LastError = message
				})
			},
		})
		if err != nil {
			log.Error("connection error", "error", err)
			scheduleReconnect(ctx, d, d.adminServer, &reconnectAttempts, maxReconnect, baseDelay, err.Error(), connect)
			return
		}
		d.sessionMu.Lock()
		d.rpcSession = session
		d.sessionMu.Unlock()
	}

	fmt.Println("Connecting to backend...")
	connect()

	<-ctx.Done()
	return d.gracefulShutdown(creds)
}

func scheduleReconnect(ctx context.Context, d *Daemon, adminSrv *admin.Server, attempts *int, max int, baseDelay time.Duration, reason string, connect func()) {
	if ctx.Err() != nil {
		return
	}
	d.sessionMu.Lock()
	if *attempts >= max {
		d.sessionMu.Unlock()
		log.Error("max reconnection attempts reached", "max", max)
		adminSrv.SetRpcStatus(admin.RpcStatusDisconnected)
		return
	}
	*attempts++
	attempt := *attempts
	d.sessionMu.Unlock()
	adminSrv.Update(func(st *admin.RuntimeStatus) {
		st.RpcStatus = admin.RpcStatusReconnecting
		st.LastError = reason
	})
	delay := time.Duration(math.Min(float64(baseDelay)*math.Pow(1.5, float64(attempt-1)), float64(30*time.Second)))
	log.Info("scheduling reconnect", "delay", delay, "attempt", attempt, "reason", reason)
	d.scheduleAfter(ctx, delay, connect)
}

// scheduleAfter runs fn after delay unless ctx is cancelled or stopReconnectTimer is called.
// Only one pending reconnect timer is kept; a new schedule replaces the previous timer.
func (d *Daemon) scheduleAfter(ctx context.Context, delay time.Duration, fn func()) {
	if ctx.Err() != nil {
		return
	}
	d.reconnectMu.Lock()
	defer d.reconnectMu.Unlock()
	if d.reconnectTimer != nil {
		d.reconnectTimer.Stop()
	}
	d.reconnectTimer = time.AfterFunc(delay, func() {
		if ctx.Err() != nil {
			return
		}
		fn()
	})
}

func (d *Daemon) stopReconnectTimer() {
	d.reconnectMu.Lock()
	defer d.reconnectMu.Unlock()
	if d.reconnectTimer != nil {
		d.reconnectTimer.Stop()
		d.reconnectTimer = nil
	}
}

func (d *Daemon) gracefulShutdown(creds *auth.Credentials) error {
	log.Info("shutting down daemon")
	d.stopReconnectTimer()
	healing.Default.Stop()
	snapshot.Default.StopAll()
	monitor.Default.Stop()
	sftp.Default.Stop()
	server.Default.StopStatsCollection()
	if d.adminServer != nil {
		d.adminServer.Update(func(st *admin.RuntimeStatus) {
			st.RpcStatus = admin.RpcStatusShutdown
			st.LastDisconnectAt = time.Now().UTC().Format(time.RFC3339)
			st.LastError = "shutdown"
		})
	}
	// Stop JVMs and wipe ephemeral dirs while RPC is still up so STOPPED events
	// reach the panel. Disconnecting first left group members STARTING/RUNNING
	// with empty disks after a quick reconnect.
	server.Default.BeginShutdown()
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	server.Default.StopAll(ctx)
	if err := server.Default.RemoveEphemeralServerData(); err != nil {
		log.Warn("failed to remove ephemeral server data on shutdown", "error", err)
	}
	d.sessionMu.Lock()
	sess := d.rpcSession
	d.rpcSession = nil
	d.sessionMu.Unlock()
	if sess != nil {
		flushCtx, flushCancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := sess.FlushControl(flushCtx); err != nil {
			log.Warn("timed out flushing control events before disconnect", "error", err)
		}
		flushCancel()
		_ = sess.Disconnect()
	}
	if d.lockHandle != nil {
		_ = d.lockHandle.Release()
		d.lockHandle = nil
	}
	return nil
}
