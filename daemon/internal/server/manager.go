package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

type Info struct {
	ID             string
	Name           string
	Port           int
	Memory         int
	Software       cloudv2.ServerSoftware
	JavaPath       string
	JvmArgs        []string
	ServerArgs     []string
	Environment    map[string]string
	RestartOnCrash bool
	MaxRestarts    int
}

type ConsoleMessage struct {
	ServerID  string
	Timestamp time.Time
	Type      cloudv2.ConsoleLineType
	Content   string
}

type StatusEvent struct {
	ServerID       string
	Status         cloudv2.ServerStatus
	Reason         string
	ExitCode       *int32
	Signal         string
	BootDurationMs *int64
}

type Stats struct {
	ServerID  string
	Timestamp time.Time
	CPU       float64
	Memory    uint64
	MemoryMax int32
	Players   *PlayerCount
	Uptime    int64
}

type PlayerCount struct {
	Online int
	Max    int
}

type startupConfig struct {
	StartupJar  string `json:"startupJar"`
	Source      string `json:"source"`
	GeneratedAt string `json:"generatedAt"`
}

type runtimeRecord struct {
	ServerID     string `json:"serverId"`
	PID          int    `json:"pid"`
	StartedAt    string `json:"startedAt"`
	RestartCount int    `json:"restartCount"`
	ServerInfo   Info   `json:"serverInfo"`
}

type runningServer struct {
	info         Info
	cmd          *exec.Cmd
	pid          int
	status       cloudv2.ServerStatus
	restartCount int
	startedAt    time.Time
	players      *PlayerCount
	stdin        io.WriteCloser
	stopping     bool
}

// Manager handles Minecraft server process lifecycle with callback-based events.
type Manager struct {
	mu           sync.RWMutex
	cbMu         sync.RWMutex
	servers      map[string]*runningServer
	statsTicker  *time.Ticker
	statsStop    chan struct{}
	startQueue   startQueue
	shuttingDown atomic.Bool

	OnConsole func(ConsoleMessage)
	OnStatus  func(StatusEvent)
	OnStats   func(Stats)
}

var Default = &Manager{servers: make(map[string]*runningServer)}

// SetEventHandlers atomically updates the event callbacks and returns the previous handlers.
func (m *Manager) SetEventHandlers(
	onConsole func(ConsoleMessage),
	onStatus func(StatusEvent),
	onStats func(Stats),
) (prevConsole func(ConsoleMessage), prevStatus func(StatusEvent), prevStats func(Stats)) {
	m.cbMu.Lock()
	prevConsole, prevStatus, prevStats = m.OnConsole, m.OnStatus, m.OnStats
	m.OnConsole, m.OnStatus, m.OnStats = onConsole, onStatus, onStats
	m.cbMu.Unlock()
	return prevConsole, prevStatus, prevStats
}

// BeginShutdown suppresses ERROR status from late queued starts during ephemeral wipe.
func (m *Manager) BeginShutdown() {
	m.shuttingDown.Store(true)
}

func (m *Manager) emitConsole(msg ConsoleMessage) {
	m.cbMu.RLock()
	fn := m.OnConsole
	m.cbMu.RUnlock()
	if fn != nil {
		fn(msg)
	}
}

func (m *Manager) emitStatus(ev StatusEvent) {
	m.cbMu.RLock()
	fn := m.OnStatus
	m.cbMu.RUnlock()
	if fn != nil {
		fn(ev)
	}
}

func (m *Manager) emitStats(st Stats) {
	m.cbMu.RLock()
	fn := m.OnStats
	m.cbMu.RUnlock()
	if fn != nil {
		fn(st)
	}
}

func isValidJavaPath(javaPath string) bool {
	if javaPath == "" || len(javaPath) > 512 {
		return false
	}
	unsafe := regexp.MustCompile(`[;|&$` + "`" + `\\\n\r\x00-\x1f]`)
	if unsafe.MatchString(javaPath) {
		return false
	}
	if strings.Contains(javaPath, "..") {
		return false
	}
	base := strings.ToLower(filepath.Base(javaPath))
	if base != "java" && base != "java.exe" {
		return false
	}
	return true
}

// blockedProcessEnvKeys are variables that must not be injectable by panel
// server config (loader / JVM option injection → host RCE).
var blockedProcessEnvKeys = map[string]struct{}{
	"LD_PRELOAD":                {},
	"LD_LIBRARY_PATH":           {},
	"LD_AUDIT":                  {},
	"LD_DEBUG":                  {},
	"DYLD_INSERT_LIBRARIES":     {},
	"DYLD_LIBRARY_PATH":         {},
	"DYLD_FORCE_FLAT_NAMESPACE": {},
	"PATH":                      {},
	"PATHEXT":                   {},
	"JAVA_TOOL_OPTIONS":         {},
	"_JAVA_OPTIONS":             {},
	"JDK_JAVA_OPTIONS":          {},
	"JAVA_OPTS":                 {},
	"CLASSPATH":                 {},
	"JAVA_HOME":                 {},
	"AELION_SERVER_ID":          {},
	"AELION_SERVER_NAME":        {},
}

func sanitizeProcessEnvironment(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		upper := strings.ToUpper(k)
		if _, blocked := blockedProcessEnvKeys[upper]; blocked {
			continue
		}
		if strings.HasPrefix(upper, "LD_") || strings.HasPrefix(upper, "DYLD_") {
			continue
		}
		out[k] = v
	}
	return out
}

// buildProcessEnvironment constructs the child process env from the daemon base
// env, sanitized server env overrides, and authoritative daemon identity vars.
func buildProcessEnvironment(base []string, userEnv map[string]string, info Info) []string {
	env := make([]string, 0, len(base)+len(userEnv)+2)
	for _, entry := range base {
		k, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		upper := strings.ToUpper(k)
		if upper == "AELION_SERVER_ID" || upper == "AELION_SERVER_NAME" {
			continue
		}
		env = append(env, entry)
	}
	for k, v := range sanitizeProcessEnvironment(userEnv) {
		env = append(env, k+"="+v)
	}
	if id := strings.TrimSpace(info.ID); id != "" {
		env = append(env, "AELION_SERVER_ID="+id)
	}
	if name := strings.TrimSpace(info.Name); name != "" {
		env = append(env, "AELION_SERVER_NAME="+name)
	}
	return env
}

func javaPathUnderManagedRoot(javaPath, root string) bool {
	if root == "" || javaPath == "" || !filepath.IsAbs(javaPath) {
		return false
	}
	absJava, err := filepath.Abs(javaPath)
	if err != nil {
		return true
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	sep := string(filepath.Separator)
	prefix := absRoot
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	return absJava == absRoot || strings.HasPrefix(absJava, prefix)
}

func (m *Manager) startupConfigPath(serverID string) string {
	return filepath.Join(config.C.Paths.Servers, serverID, ".aelion-start.ae")
}

func (m *Manager) runtimeRecordPath(serverID string) string {
	return filepath.Join(config.C.Paths.Servers, serverID, ".aelion-runtime.ae")
}

func (m *Manager) resolveStartupJar(serverID string) (string, error) {
	defaultJar := "server.jar"
	jar := defaultJar
	cfgPath := m.startupConfigPath(serverID)
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
	} else {
		var cfg startupConfig
		if err := json.Unmarshal(data, &cfg); err == nil && cfg.StartupJar != "" {
			normalized, err := normalizeStartupJar(cfg.StartupJar)
			if err != nil {
				return "", err
			}
			jar = normalized
		}
	}
	jarPath := filepath.Join(config.C.Paths.Servers, serverID, jar)
	if _, err := os.Stat(jarPath); err != nil {
		return "", err
	}
	return jar, nil
}

func normalizeStartupJar(jar string) (string, error) {
	n := strings.ReplaceAll(strings.TrimSpace(jar), "\\", "/")
	if n == "" || strings.HasPrefix(n, "/") || strings.Contains(n, "..") {
		return "", fmt.Errorf("invalid startup jar path: %s", jar)
	}
	return n, nil
}

func (m *Manager) writeRuntimeRecord(s *runningServer) error {
	if s.pid == 0 {
		return nil
	}
	rec := runtimeRecord{
		ServerID: s.info.ID, PID: s.pid, StartedAt: s.startedAt.UTC().Format(time.RFC3339),
		RestartCount: s.restartCount, ServerInfo: s.info,
	}
	data, _ := json.MarshalIndent(rec, "", "  ")
	return fsperm.WriteFile(m.runtimeRecordPath(s.info.ID), data)
}

func (m *Manager) removeRuntimeRecord(serverID string) {
	_ = os.Remove(m.runtimeRecordPath(serverID))
}

func waitProcessExit(pid int, timeout time.Duration) {
	if pid == 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// KillStaleRuntimeServers force-kills JVMs left behind by a previous daemon
// process (recorded in .aelion-runtime.ae) and removes the records. Orphans
// have no stdin, so a Minecraft `stop` is impossible - soft OS signals also
// fail for headless Java on Windows. Does not adopt those PIDs.
func (m *Manager) KillStaleRuntimeServers() (int, error) {
	serverRoot := config.C.Paths.Servers
	entries, err := os.ReadDir(serverRoot)
	if err != nil {
		return 0, err
	}
	killed := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		serverID := entry.Name()
		data, err := os.ReadFile(m.runtimeRecordPath(serverID))
		if err != nil {
			continue
		}
		var rec runtimeRecord
		if err := json.Unmarshal(data, &rec); err != nil || rec.PID == 0 {
			m.removeRuntimeRecord(serverID)
			continue
		}
		if processAlive(rec.PID) {
			log.Warn("killing stale runtime process from previous daemon", "serverId", serverID, "pid", rec.PID)
			_ = terminateProcess(rec.PID)
			waitProcessExit(rec.PID, 15*time.Second)
			killed++
		}
		m.mu.Lock()
		delete(m.servers, serverID)
		m.mu.Unlock()
		m.removeRuntimeRecord(serverID)
	}
	return killed, nil
}

func (m *Manager) StartServer(info Info) (bool, error) {
	m.mu.Lock()
	if existing, ok := m.servers[info.ID]; ok {
		pid := existing.pid
		if pid > 0 && processAlive(pid) {
			m.mu.Unlock()
			log.Warn("server already running", "serverId", info.ID)
			return false, nil
		}
		delete(m.servers, info.ID)
		m.removeRuntimeRecord(info.ID)
	}
	m.mu.Unlock()

	serverPath := filepath.Join(config.C.Paths.Servers, info.ID)
	if _, err := os.Stat(serverPath); err != nil {
		log.Error("server directory not found", "path", serverPath)
		return false, err
	}
	startupJar, err := m.resolveStartupJar(info.ID)
	if err != nil {
		return false, err
	}
	if !isValidJavaPath(info.JavaPath) {
		return false, errors.New("unsafe java path rejected")
	}
	if javaPathUnderManagedRoot(info.JavaPath, config.C.Paths.Servers) ||
		javaPathUnderManagedRoot(info.JavaPath, config.C.Paths.Templates) ||
		javaPathUnderManagedRoot(info.JavaPath, config.C.Paths.Backups) ||
		javaPathUnderManagedRoot(info.JavaPath, config.C.Paths.Cache) {
		return false, errors.New("java path under managed data directory rejected")
	}

	meta := servermetadata.Load(info.ID, info.Port)
	if info.Software == cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
		info.Software = meta.Software
	}
	if info.Port == 0 {
		info.Port = meta.Port
	}

	prof := profile.ForSoftware(info.Software)
	args := prof.BuildLaunchArgs(startupJar, profile.LaunchInput{
		Memory:     info.Memory,
		JvmArgs:    info.JvmArgs,
		ServerArgs: info.ServerArgs,
	})

	log.Info("starting server", "name", info.Name, "id", info.ID, "software", info.Software.String())
	cmd := exec.Command(info.JavaPath, args...)
	cmd.Dir = serverPath
	cmd.Env = buildProcessEnvironment(os.Environ(), info.Environment, info)
	configureHiddenCommand(cmd)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	stdin, _ := cmd.StdinPipe()
	if err := cmd.Start(); err != nil {
		return false, err
	}

	rs := &runningServer{
		info: info, cmd: cmd, pid: cmd.Process.Pid, stdin: stdin,
		status:    cloudv2.ServerStatus_SERVER_STATUS_STARTING,
		startedAt: time.Now(),
	}
	m.mu.Lock()
	m.servers[info.ID] = rs
	m.mu.Unlock()
	_ = m.writeRuntimeRecord(rs)
	m.emitStatus(StatusEvent{ServerID: info.ID, Status: cloudv2.ServerStatus_SERVER_STATUS_STARTING})

	go m.readOutput(info.ID, stdout, cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, rs)
	go m.readOutput(info.ID, stderr, cloudv2.ConsoleLineType_CONSOLE_LINE_STDERR, rs)
	go m.waitProcess(info, rs)
	return true, nil
}

// UNTESTED: requires live process stdout/stderr pipe; extract ProcessRunner interface to enable mocking.
func (m *Manager) readOutput(serverID string, r io.Reader, lineType cloudv2.ConsoleLineType, rs *runningServer) {
	prof := profile.ForSoftware(rs.info.Software)
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		content := strings.TrimSpace(scanner.Text())
		if content == "" {
			continue
		}
		m.emitConsole(ConsoleMessage{
			ServerID: serverID, Timestamp: time.Now(), Type: lineType, Content: content,
		})
		if prof.IsReadyLine(content) {
			m.mu.Lock()
			if rs.status != cloudv2.ServerStatus_SERVER_STATUS_RUNNING {
				rs.status = cloudv2.ServerStatus_SERVER_STATUS_RUNNING
				bootMs := time.Since(rs.startedAt).Milliseconds()
				if parsed, ok := profile.ParseReadyBootMs(content); ok {
					bootMs = parsed
				}
				if bootMs < 0 {
					bootMs = 0
				}
				m.mu.Unlock()
				_ = m.writeRuntimeRecord(rs)
				log.Info("server ready", "serverId", serverID, "bootDurationMs", bootMs)
				m.emitStatus(StatusEvent{
					ServerID:       serverID,
					Status:         cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
					BootDurationMs: &bootMs,
				})
			} else {
				m.mu.Unlock()
			}
		}
	}
}

// UNTESTED: requires live JVM process lifecycle; extract ProcessRunner interface to enable mocking.
func (m *Manager) waitProcess(info Info, rs *runningServer) {
	err := rs.cmd.Wait()
	exitCode := 0
	if rs.cmd.ProcessState != nil {
		exitCode = rs.cmd.ProcessState.ExitCode()
	}
	log.Info("server exited", "serverId", info.ID, "code", exitCode, "err", err)

	m.mu.Lock()
	s, ok := m.servers[info.ID]
	if !ok || s.pid != rs.pid {
		m.mu.Unlock()
		return
	}
	// StopServer owns the final STOPPED event for intentional stops.
	if s.stopping || s.status == cloudv2.ServerStatus_SERVER_STATUS_STOPPING {
		delete(m.servers, info.ID)
		m.mu.Unlock()
		m.removeRuntimeRecord(info.ID)
		return
	}
	wasRunning := s.status == cloudv2.ServerStatus_SERVER_STATUS_RUNNING
	m.mu.Unlock()

	m.removeRuntimeRecord(info.ID)

	if wasRunning && info.RestartOnCrash && rs.restartCount < info.MaxRestarts {
		rs.restartCount++
		m.mu.Lock()
		if cur, ok := m.servers[info.ID]; ok && cur.pid == rs.pid {
			delete(m.servers, info.ID)
		}
		m.mu.Unlock()
		m.emitStatus(StatusEvent{ServerID: info.ID, Status: cloudv2.ServerStatus_SERVER_STATUS_RESTARTING})
		time.Sleep(5 * time.Second)
		_, _ = m.StartServerQueued(info)
		return
	}

	m.mu.Lock()
	if cur, ok := m.servers[info.ID]; ok && cur.pid == rs.pid {
		delete(m.servers, info.ID)
	}
	m.mu.Unlock()
	status := cloudv2.ServerStatus_SERVER_STATUS_STOPPED
	if exitCode != 0 {
		status = cloudv2.ServerStatus_SERVER_STATUS_CRASHED
	}
	code := int32(exitCode)
	m.emitStatus(StatusEvent{ServerID: info.ID, Status: status, ExitCode: &code})
}

// UNTESTED: requires live running process; covered by integration tests only.
func (m *Manager) StopServer(serverID string, graceful bool) (bool, error) {
	m.mu.Lock()
	s, ok := m.servers[serverID]
	if !ok {
		m.mu.Unlock()
		log.Warn("stop ignored: server not running on daemon", "serverId", serverID)
		return false, nil
	}
	name := s.info.Name
	pid := s.pid
	s.status = cloudv2.ServerStatus_SERVER_STATUS_STOPPING
	s.stopping = true
	m.mu.Unlock()
	log.Info("stopping server", "name", name, "id", serverID, "pid", pid, "graceful", graceful)
	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPING})

	if s.cmd == nil || s.cmd.Process == nil {
		ok, err := m.stopPID(serverID, s.pid, graceful)
		if ok && err == nil {
			log.Info("stopped server", "name", name, "id", serverID)
		}
		return ok, err
	}
	if graceful {
		tryAeroPluginShutdown(serverID)
	}
	if graceful && s.stdin != nil {
		stopCmd := profile.ForSoftware(s.info.Software).StopCommand
		if stopCmd == "" {
			stopCmd = "stop"
		}
		_, _ = io.WriteString(s.stdin, stopCmd+"\n")
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if !processAlive(pid) {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	// Only force-kill if the process is still alive after the graceful wait.
	// Previously we always taskkill /F, and a flaky processAlive=false skipped the wait.
	if processAlive(pid) {
		log.Warn("graceful stop timed out; force-killing", "serverId", serverID, "pid", pid)
		_ = terminateProcess(pid)
		waitProcessExit(pid, 10*time.Second)
	} else {
		// Let waitProcess finish Cmd.Wait(); don't call Wait a second time.
		waitProcessExit(pid, 10*time.Second)
	}

	m.mu.Lock()
	if cur, ok := m.servers[serverID]; ok && cur.pid == pid {
		delete(m.servers, serverID)
	}
	m.mu.Unlock()
	m.removeRuntimeRecord(serverID)
	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
	log.Info("stopped server", "name", name, "id", serverID)
	return true, nil
}

// tryAeroPluginShutdown asks Aero to drain + shutdown before stdin stop.
// Failures are logged and ignored so /stop + kill still run.
func tryAeroPluginShutdown(serverID string) {
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	cfg, err := aero.ReadSidecar(serverPath)
	if err != nil {
		log.Debug("aero sidecar missing; skip plugin shutdown", "serverId", serverID, "error", err)
		return
	}
	if !cfg.Control.Enabled || cfg.Control.Token == "" {
		return
	}
	if err := aero.NotifyShutdown(cfg); err != nil {
		log.Info("aero plugin shutdown notify failed", "serverId", serverID, "error", err)
		return
	}
	log.Info("aero plugin shutdown notified", "serverId", serverID)
	time.Sleep(2 * time.Second)
}

// UNTESTED: requires signaling a real PID; covered by integration tests only.
func (m *Manager) stopPID(serverID string, pid int, graceful bool) (bool, error) {
	if pid == 0 || !processAlive(pid) {
		m.mu.Lock()
		delete(m.servers, serverID)
		m.mu.Unlock()
		m.removeRuntimeRecord(serverID)
		m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
		return true, nil
	}
	_ = signalStopProcess(pid)
	timeout := 3 * time.Second
	if graceful {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if processAlive(pid) {
		_ = terminateProcess(pid)
	}
	waitProcessExit(pid, 10*time.Second)
	m.mu.Lock()
	delete(m.servers, serverID)
	m.mu.Unlock()
	m.removeRuntimeRecord(serverID)
	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
	return true, nil
}

// UNTESTED: requires live running process; covered by integration tests only.
func (m *Manager) RestartServer(serverID string) (bool, error) {
	m.mu.RLock()
	s, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok {
		log.Warn("restart ignored: server not running on daemon", "serverId", serverID)
		return false, nil
	}
	info := s.info
	pid := s.pid
	log.Info("restarting server", "name", info.Name, "id", serverID, "pid", pid)
	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_RESTARTING})
	if _, err := m.StopServer(serverID, true); err != nil {
		return false, err
	}
	waitProcessExit(pid, 30*time.Second)
	if runtime.GOOS == "windows" {
		time.Sleep(2 * time.Second)
	}
	ok2, err := m.StartServerQueued(info)
	return ok2, err
}

func (m *Manager) KillServer(serverID string) bool {
	m.mu.RLock()
	s, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok || s.pid == 0 {
		return false
	}
	pid := s.pid
	if err := terminateProcess(pid); err != nil {
		return false
	}
	waitProcessExit(pid, 10*time.Second)
	return true
}

func (m *Manager) SendCommand(serverID, command string) bool {
	m.mu.RLock()
	s, ok := m.servers[serverID]
	m.mu.RUnlock()
	if !ok || s.stdin == nil {
		if ok && s.pid > 0 {
			log.Warn("console command rejected: no stdin attached", "serverId", serverID)
		}
		return false
	}
	sanitized := sanitizeCommand(command)
	if sanitized == "" {
		return false
	}
	_, err := io.WriteString(s.stdin, sanitized+"\n")
	return err == nil
}

func sanitizeCommand(command string) string {
	var b strings.Builder
	for _, r := range command {
		if r == '\n' || r == '\r' || (r >= 0 && r <= 31) || r == 127 {
			continue
		}
		b.WriteRune(r)
	}
	s := b.String()
	if len(s) > 1000 {
		s = s[:1000]
	}
	return strings.TrimSpace(s)
}

func (m *Manager) GetServerStatus(serverID string) (cloudv2.ServerStatus, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.servers[serverID]
	if !ok {
		return 0, false
	}
	return s.status, true
}

func (m *Manager) GetRunningServers() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(m.servers))
	for id := range m.servers {
		ids = append(ids, id)
	}
	return ids
}

func (m *Manager) GetAllocatedResources() (cpu, memory, disk int32) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.servers {
		memory += int32(s.info.Memory)
	}
	return 0, memory, 0
}

// StopAll gracefully stops every running server in parallel (profile stop command, then force-kill).
func (m *Manager) StopAll(ctx context.Context) {
	ids := m.GetRunningServers()
	if len(ids) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var wg sync.WaitGroup
	for i, id := range ids {
		if ctx.Err() != nil {
			log.Warn("StopAll aborted: context cancelled", "skipped", len(ids)-i)
			break
		}
		wg.Add(1)
		go func(serverID string) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			ok, err := m.StopServer(serverID, true)
			if err != nil {
				log.Warn("StopAll: stop failed", "serverId", serverID, "error", err)
				return
			}
			if !ok {
				log.Warn("StopAll: stop ignored", "serverId", serverID)
			}
		}(id)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		log.Warn("StopAll: context deadline reached while waiting for servers to stop")
		<-done
	}
}
