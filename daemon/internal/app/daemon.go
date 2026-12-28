package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/rpc"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/snapshot"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/startup"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
	"github.com/Aelion-Solutions/aelion-cloud/pkg/updater/sdnotify"
)

const (
	// Strictly below systemd TimeoutStopSec=90 so ephemeral cleanup, RPC flush,
	// and lock release always complete before SIGKILL.
	shutdownTimeout         = 75 * time.Second
	reconnectBaseDelay      = 1 * time.Second
	reconnectJitterRatio    = 0.2
	imageCachePruneInterval = time.Hour
)

// reconnectMaxDelay caps jittered exponential reconnect backoff.
// reconnectStableWindow is how long a post-handshake session must remain
// connected before reconnect backoff resets to attempt 0 (strictly greater
// than rpcDialTimeout = 15s).
var (
	reconnectMaxDelay     = 60 * time.Second
	reconnectStableWindow = 20 * time.Second
)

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
	sessionGen      uint64
	adminServer     *admin.Server
	servicesStarted bool
	reconnectMu     sync.Mutex
	reconnectTimer  *time.Timer
	stableTimer     *time.Timer
}

// StartDaemon runs the daemon service in foreground mode.
func StartDaemon() error {
	return StartDaemonContext(context.Background())
}

// StartDaemonContext runs the daemon service until parent is canceled or shutdown is requested.
func StartDaemonContext(parent context.Context) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	setProcessCancel(cancel)
	defer setProcessCancel(nil)

	if ctx.Err() != nil {
		return nil
	}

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
	snapshot.Default.SetServerRunningChecker(func(serverID string) bool {
		_, running := server.Default.GetServerStatus(serverID)
		return running
	})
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

	stopImageCacheJanitor := provision.StartImageCacheJanitor(ctx, imageCachePruneInterval)
	defer stopImageCacheJanitor()

	if err := sftp.Default.Start(); err != nil {
		log.Error("SFTP listener failed to start", "error", err)
	} else {
		defer sftp.Default.Stop()
	}

	if ctx.Err() != nil {
		return nil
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
	adminSrv.SetOnShutdown(cancel)

	if ctx.Err() != nil {
		return nil
	}

	if err := adminSrv.Start(); err != nil {
		return fmt.Errorf("admin server start: %w", err)
	}
	defer adminSrv.Stop()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		select {
		case <-sigCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	// Notify systemd readiness as soon as local initialization and admin server
	// are up, BEFORE attempting panel RPC connection so a temporarily down panel
	// never blocks `systemctl start aelion-daemon`.
	notifyDaemonSystemd(sdnotify.StateReady + "\nSTATUS=Daemon active")
	stopWatchdog := startDaemonWatchdog(ctx, server.Default, adminSrv)
	defer stopWatchdog()

	connector := &rpcConnector{
		ctx:            ctx,
		daemon:         d,
		creds:          creds,
		baseDelay:      reconnectBaseDelay,
		isFirstConnect: true,
	}

	fmt.Println("Connecting to backend...")
	connector.connect()

	<-ctx.Done()
	stopWatchdog()
	notifyDaemonSystemd(sdnotify.StateStopping + "\nSTATUS=Stopping servers")
	return d.gracefulShutdown(creds)
}

type daemonLivenessChecker interface {
	CheckLiveness(context.Context) error
}

func notifyDaemonSystemd(state string) {
	if _, err := sdnotify.Notify(state); err != nil {
		log.Warn("systemd sd_notify failed", "error", err)
	}
}

// daemonWatchdogProbe verifies internal daemon liveness (server manager locks
// and local admin server). It is intentionally NOT gated on panel RPC
// reachability so a panel outage or restart never kills running game servers.
func daemonWatchdogProbe(srvMgr, adminSrv daemonLivenessChecker) func(context.Context) error {
	return func(probeCtx context.Context) error {
		if srvMgr == nil {
			return errors.New("daemon watchdog: server manager is nil")
		}
		if err := srvMgr.CheckLiveness(probeCtx); err != nil {
			return fmt.Errorf("daemon watchdog: server manager: %w", err)
		}
		if adminSrv == nil {
			return errors.New("daemon watchdog: admin server is nil")
		}
		if err := adminSrv.CheckLiveness(probeCtx); err != nil {
			return fmt.Errorf("daemon watchdog: admin server: %w", err)
		}
		return nil
	}
}

func startDaemonWatchdog(ctx context.Context, srvMgr, adminSrv daemonLivenessChecker) func() {
	interval, enabled := sdnotify.WatchdogInterval()
	if !enabled {
		return func() {}
	}
	log.Info("systemd watchdog enabled", "interval", interval)
	return sdnotify.StartWatchdog(ctx, interval, daemonWatchdogProbe(srvMgr, adminSrv), func(err error) {
		log.Warn("systemd watchdog probe failed; skipping keepalive", "error", err)
	})
}

type rpcConnector struct {
	ctx               context.Context
	daemon            *Daemon
	creds             *auth.Credentials
	baseDelay         time.Duration
	reconnectAttempts int
	isFirstConnect    bool
}

func (c *rpcConnector) startBackgroundServices() {
	healing.Default.Start(30 * time.Second)
	monitor.Default.Start(5 * time.Second)
	statsMs := config.C.Servers.StatsIntervalMs
	if statsMs < 1000 {
		statsMs = 1000
	}
	server.Default.StartStatsCollection(time.Duration(statsMs) * time.Millisecond)
}

func (c *rpcConnector) resetAttemptsIfCurrent(gen uint64) {
	c.daemon.sessionMu.Lock()
	if c.daemon.sessionGen == gen && c.ctx.Err() == nil {
		c.reconnectAttempts = 0
	}
	c.daemon.sessionMu.Unlock()
}

func (c *rpcConnector) isStale(gen uint64) bool {
	c.daemon.sessionMu.Lock()
	stale := c.daemon.sessionGen != gen
	c.daemon.sessionMu.Unlock()
	return stale
}

func (c *rpcConnector) onConnected(gen uint64, rpcURL string) {
	c.daemon.sessionMu.Lock()
	if c.daemon.sessionGen != gen {
		c.daemon.sessionMu.Unlock()
		return
	}
	first := c.isFirstConnect
	startServices := first && !c.daemon.servicesStarted
	if first {
		c.isFirstConnect = false
		c.daemon.servicesStarted = true
	}
	c.daemon.sessionMu.Unlock()

	connectedAt := time.Now().UTC().Format(time.RFC3339)
	c.daemon.adminServer.Update(func(st *admin.RuntimeStatus) {
		st.RpcStatus = admin.RpcStatusConnected
		st.PanelURL = c.creds.BackendURL
		st.RpcURL = rpcURL
		st.ConnectedAt = connectedAt
		st.LastError = ""
	})
	// Reset reconnectAttempts only after the post-handshake session stays
	// connected for reconnectStableWindow so flapping/failing dials never loop at 1s.
	c.daemon.scheduleStableReset(c.ctx, reconnectStableWindow, func() {
		c.resetAttemptsIfCurrent(gen)
	})
	if !first {
		log.Info("reconnected to backend via RPC", "rpcUrl", rpcURL)
		return
	}
	log.Info("connected to backend via RPC", "rpcUrl", rpcURL)
	startup.DisplayStartupComplete()
	if startServices {
		c.startBackgroundServices()
	}
}

func (c *rpcConnector) onDisconnected(gen uint64, reason string) {
	if c.isStale(gen) {
		return
	}
	c.daemon.stopStableTimer()
	log.Warn("disconnected from backend RPC", "reason", reason)
	c.daemon.adminServer.Update(func(st *admin.RuntimeStatus) {
		st.RpcStatus = admin.RpcStatusDisconnected
		st.LastDisconnectAt = time.Now().UTC().Format(time.RFC3339)
		st.LastError = reason
	})
	if reason == "locked" {
		c.daemon.scheduleAfter(c.ctx, 60*time.Second, c.connect)
		return
	}
	scheduleReconnect(c.ctx, c.daemon, c.daemon.adminServer, &c.reconnectAttempts, 0, c.baseDelay, reason, c.connect)
}

func (c *rpcConnector) onAuthError(gen uint64, message string) {
	if c.isStale(gen) {
		return
	}
	c.daemon.stopStableTimer()
	if c.reloadRotatedCredentials() {
		log.Info("reloaded rotated credentials from disk after auth error; reconnecting")
		c.daemon.scheduleAfter(c.ctx, 250*time.Millisecond, c.connect)
		return
	}
	log.Error("authentication failed", "error", message)
	c.daemon.adminServer.Update(func(st *admin.RuntimeStatus) {
		st.RpcStatus = admin.RpcStatusAuthFailed
		st.LastDisconnectAt = time.Now().UTC().Format(time.RFC3339)
		st.LastError = message
	})
}

func (c *rpcConnector) reloadCredentialsFromDisk() *auth.Credentials {
	if c.daemon == nil || c.daemon.dataDir == "" {
		c.daemon.sessionMu.Lock()
		creds := c.creds
		c.daemon.sessionMu.Unlock()
		return creds
	}
	fresh, err := auth.LoadCredentials(c.daemon.dataDir)
	if err != nil {
		log.Warn("failed to reload daemon credentials from disk; keeping in-memory copy", "error", err)
	}
	c.daemon.sessionMu.Lock()
	if err == nil && fresh != nil {
		c.creds = fresh
	}
	creds := c.creds
	c.daemon.sessionMu.Unlock()
	return creds
}

func (c *rpcConnector) reloadRotatedCredentials() bool {
	if c.daemon == nil || c.daemon.dataDir == "" {
		return false
	}
	fresh, err := auth.LoadCredentials(c.daemon.dataDir)
	if err != nil || fresh == nil {
		return false
	}
	c.daemon.sessionMu.Lock()
	defer c.daemon.sessionMu.Unlock()
	if c.creds != nil && fresh.PrivateKey == c.creds.PrivateKey && fresh.NodeID == c.creds.NodeID && fresh.BackendURL == c.creds.BackendURL {
		return false
	}
	c.creds = fresh
	return true
}

func (c *rpcConnector) connect() {
	if c.ctx.Err() != nil {
		return
	}
	c.daemon.stopStableTimer()
	creds := c.reloadCredentialsFromDisk()
	c.daemon.sessionMu.Lock()
	c.daemon.sessionGen++
	gen := c.daemon.sessionGen
	prevSession := c.daemon.rpcSession
	c.daemon.rpcSession = nil
	c.daemon.sessionMu.Unlock()
	if prevSession != nil {
		_ = prevSession.Disconnect()
	}
	rpcURL := rpc.RPCBaseURL(creds.BackendURL)
	c.daemon.adminServer.Update(func(st *admin.RuntimeStatus) {
		st.RpcStatus = admin.RpcStatusConnecting
		st.PanelURL = creds.BackendURL
		st.RpcURL = rpcURL
		st.LastError = ""
	})

	session, err := rpc.StartSession(creds.NodeID, creds.PrivateKey, creds.BackendURL, rpc.StartSessionOptions{
		OnConnected:    func() { c.onConnected(gen, rpcURL) },
		OnDisconnected: func(reason string) { c.onDisconnected(gen, reason) },
		OnAuthError:    func(message string) { c.onAuthError(gen, message) },
	})
	if err != nil {
		c.daemon.stopStableTimer()
		log.Error("connection error", "error", err)
		scheduleReconnect(c.ctx, c.daemon, c.daemon.adminServer, &c.reconnectAttempts, 0, c.baseDelay, err.Error(), c.connect)
		return
	}
	c.daemon.sessionMu.Lock()
	if c.daemon.sessionGen != gen || c.ctx.Err() != nil {
		c.daemon.sessionMu.Unlock()
		_ = session.Disconnect()
		return
	}
	c.daemon.rpcSession = session
	c.daemon.sessionMu.Unlock()
}

func randomJitterUnit() float64 {
	var b [1]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0.5
	}
	return float64(b[0]) / 256.0
}

func clampJitterUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v >= 1 {
		return 0.999999
	}
	return v
}

func computeReconnectDelay(baseDelay, maxDelay time.Duration, attempt int, jitterUnit float64) time.Duration {
	if baseDelay <= 0 {
		baseDelay = reconnectBaseDelay
	}
	if maxDelay <= 0 {
		maxDelay = reconnectMaxDelay
	}
	delay := baseDelay
	for i := 1; i < attempt && delay < maxDelay; i++ {
		if delay > maxDelay/2 {
			delay = maxDelay
			break
		}
		delay *= 2
	}
	delay = min(delay, maxDelay)
	factor := (1 - reconnectJitterRatio) + (2 * reconnectJitterRatio * clampJitterUnit(jitterUnit))
	jittered := min(time.Duration(float64(delay)*factor), maxDelay)
	return max(jittered, time.Millisecond)
}

func scheduleReconnect(ctx context.Context, d *Daemon, adminSrv *admin.Server, attempts *int, max int, baseDelay time.Duration, reason string, connect func()) {
	if ctx.Err() != nil {
		return
	}
	d.sessionMu.Lock()
	if max > 0 && *attempts >= max {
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
	delay := computeReconnectDelay(baseDelay, reconnectMaxDelay, attempt, randomJitterUnit())
	log.Info("scheduling reconnect", "delay", delay, "attempt", attempt, "reason", reason)
	d.scheduleAfter(ctx, delay, connect)
}

func (d *Daemon) scheduleStableReset(ctx context.Context, delay time.Duration, fn func()) {
	if ctx.Err() != nil || delay <= 0 {
		return
	}
	d.reconnectMu.Lock()
	defer d.reconnectMu.Unlock()
	if d.stableTimer != nil {
		d.stableTimer.Stop()
	}
	d.stableTimer = time.AfterFunc(delay, func() {
		if ctx.Err() != nil {
			return
		}
		fn()
	})
}

func (d *Daemon) stopStableTimer() {
	d.reconnectMu.Lock()
	defer d.reconnectMu.Unlock()
	if d.stableTimer != nil {
		d.stableTimer.Stop()
		d.stableTimer = nil
	}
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
	d.stopStableTimer()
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
