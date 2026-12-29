package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/modules"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/monitor"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/pkg/updater/sdnotify"
)

const (
	// maxConsoleLineBytes caps emitted console lines while readOutput always
	// drains the full line to '\n' / EOF so oversized lines never deadlock a JVM.
	maxConsoleLineBytes = 16 * 1024

	// staleStartTimeTolerance accounts for OS tick quantization / RFC3339 rounding.
	staleStartTimeTolerance = 10 * time.Second

	// readinessGateFailedMarker is emitted by AelionAero when a server hard-fails
	// its configured readiness gate before/after startup.
	readinessGateFailedMarker = "[AelionAero] Readiness gate FAILED:"
	maxReadinessFailureLen    = 256
)

func parseReadinessGateFailureLine(content string) (string, bool) {
	idx := strings.Index(content, readinessGateFailedMarker)
	if idx < 0 {
		return "", false
	}
	detail := strings.TrimSpace(content[idx+len(readinessGateFailedMarker):])
	if detail == "" {
		return "Readiness gate failed", true
	}
	if len(detail) > maxReadinessFailureLen {
		detail = detail[:maxReadinessFailureLen]
	}
	return "Readiness gate failed: " + detail, true
}

// Test-only switches (always false in non-test production binaries because
// testing.Testing() is false outside `go test`). Security tests toggle these
// false to exercise strict production behavior directly.
var (
	allowTempJavaInTests       = true
	allowTestHelperKillInTests = true
)

type processIdentity struct {
	ExePath         string
	ExeName         string
	StartTimeUnixNS int64
}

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
	ServerID              string `json:"serverId"`
	PID                   int    `json:"pid"`
	StartedAt             string `json:"startedAt"`
	ProcessStartNS        int64  `json:"processStartNs,omitempty"`
	ExecutablePath        string `json:"executablePath,omitempty"`
	RestartCount          int    `json:"restartCount"`
	ReadinessFailedReason string `json:"readinessFailedReason,omitempty"`
	ServerInfo            Info   `json:"serverInfo"`
}

type runningServer struct {
	info                  Info
	cmd                   *exec.Cmd
	pid                   int
	status                cloudv2.ServerStatus
	restartCount          int
	startedAt             time.Time
	runningAt             time.Time
	players               *PlayerCount
	stdin                 io.WriteCloser
	stopping              bool
	readinessFailedReason string
	ioWG                  *sync.WaitGroup
}

// Manager handles Minecraft server process lifecycle with callback-based events.
type Manager struct {
	mu           sync.RWMutex
	cbMu         sync.RWMutex
	servers      map[string]*runningServer
	starting     map[string]struct{}
	crashTracker map[string]*crashState
	crashPolicy  crashPolicy
	statsTicker  *time.Ticker
	statsStop    chan struct{}
	startQueue   startQueue
	shuttingDown atomic.Bool

	OnConsole func(ConsoleMessage)
	OnStatus  func(StatusEvent)
	OnStats   func(Stats)
}

var Default = &Manager{
	servers:      make(map[string]*runningServer),
	starting:     make(map[string]struct{}),
	crashTracker: make(map[string]*crashState),
}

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

// BeginShutdown suppresses ERROR status from late queued starts during ephemeral wipe
// and cancels any pending crash-restart backoff timers.
func (m *Manager) BeginShutdown() {
	m.shuttingDown.Store(true)
	m.mu.Lock()
	m.cancelAllCrashBackoffsLocked()
	m.mu.Unlock()
}

// CheckLiveness verifies that the server manager's internal state and callback
// locks can be acquired before ctx expires, catching deadlocks without leaking
// goroutines.
func (m *Manager) CheckLiveness(ctx context.Context) error {
	if m == nil {
		return errors.New("server manager is nil")
	}
	if err := sdnotify.CheckRWMutex(ctx, &m.mu); err != nil {
		return fmt.Errorf("server manager state lock: %w", err)
	}
	if err := sdnotify.CheckRWMutex(ctx, &m.cbMu); err != nil {
		return fmt.Errorf("server manager callback lock: %w", err)
	}
	return nil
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

var (
	unsafeJavaPathRE          = regexp.MustCompile(`[;|&$` + "`" + `<>(){}*?!~'"\\\n\r\x00-\x1f\x7f]`)
	windowsAbsPathRE          = regexp.MustCompile(`^[A-Za-z]:/`)
	windowsBackslashAbsPathRE = regexp.MustCompile(`^[A-Za-z]:\\`)
	javaVersionBinRE          = regexp.MustCompile(`^java([0-9]+|-[0-9]+)?(\.exe)?$`)
)

func isJavaExecutableName(name string) bool {
	base := strings.ToLower(strings.TrimSpace(filepath.Base(name)))
	return base == "java" || base == "java.exe" || base == "javaw.exe" || javaVersionBinRE.MatchString(base)
}

// stripLegacyDefaultXms removes the exact legacy default "-Xms512M" that pre-hardening
// servers stored in Postgres (daemon BuildLaunchArgs manages -Xms/-Xmx automatically),
// while leaving any other -Xms* or -Xmx* flag intact so ValidateJvmArgs rejects it.
func stripLegacyDefaultXms(args []string) ([]string, bool) {
	if len(args) == 0 {
		return args, false
	}
	out := make([]string, 0, len(args))
	stripped := false
	for _, a := range args {
		if strings.EqualFold(a, "-xms512m") {
			stripped = true
			continue
		}
		out = append(out, a)
	}
	return out, stripped
}

func normalizeJavaPathForValidation(javaPath string) string {
	// Normalize standard Windows drive-letter backslash paths (e.g. C:\Program Files\...\java.exe)
	// while preserving strict rejection of UNC paths (\\server\share) and backslashes in Unix paths.
	if windowsBackslashAbsPathRE.MatchString(javaPath) && !strings.HasPrefix(javaPath, `\\`) {
		return strings.ReplaceAll(javaPath, `\`, "/")
	}
	return javaPath
}

func isValidJavaPath(javaPath string) bool {
	if javaPath == "" || len(javaPath) > 512 {
		return false
	}
	if strings.HasPrefix(javaPath, `\\`) {
		return false
	}
	normalized := normalizeJavaPathForValidation(javaPath)
	if unsafeJavaPathRE.MatchString(normalized) {
		return false
	}
	if strings.Contains(normalized, "..") {
		return false
	}
	lower := strings.ToLower(normalized)
	if lower == "java" || lower == "java.exe" {
		return true
	}
	if !strings.HasPrefix(normalized, "/") && !windowsAbsPathRE.MatchString(normalized) {
		return false
	}
	base := strings.ToLower(filepath.Base(normalized))
	return base == "java" || base == "java.exe"
}

// trustedJavaPrefixes are standard OS-managed JVM installation directories.
var trustedJavaPrefixes = []string{
	"/usr/bin/",
	"/usr/local/bin/",
	"/usr/lib/jvm/",
	"/usr/lib64/jvm/",
	"/etc/alternatives/",
	"/opt/java/",
	"/opt/jdk",
	"/opt/jvm/",
	"/opt/temurin",
	"/opt/corretto",
	"/opt/zulu",
	"/opt/graalvm",
	"/opt/homebrew/",
	"/snap/",
	"/nix/store/",
	"/library/java/",
	"/system/library/frameworks/javavm.framework/",
	"c:/program files/java/",
	"c:/program files/eclipse adoptium/",
	"c:/program files/adoptopenjdk/",
	"c:/program files/microsoft/",
	"c:/program files/zulu/",
	"c:/program files/amazon corretto/",
	"c:/program files/bellsoft/",
	"c:/program files/semeru/",
	"c:/program files/sapmachine/",
	"c:/program files/graalvm/",
	"c:/program files/openjdk/",
	"c:/program files (x86)/java/",
}

func isAllowedJavaLocation(javaPath string) bool {
	normInput := strings.ReplaceAll(filepath.ToSlash(strings.TrimSpace(javaPath)), `\`, "/")
	lower := strings.ToLower(normInput)
	if lower == "java" || lower == "java.exe" {
		return true
	}
	if def := strings.TrimSpace(config.C.Java.DefaultPath); def != "" && strings.EqualFold(strings.ReplaceAll(filepath.ToSlash(def), `\`, "/"), normInput) {
		return true
	}
	if allowEnv := strings.TrimSpace(os.Getenv("AELION_ALLOWED_JAVA_PATHS")); allowEnv != "" {
		for _, entry := range strings.Split(allowEnv, ",") {
			p := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(filepath.ToSlash(entry), `\`, "/")))
			if p == "" {
				continue
			}
			if lower == p || (strings.HasSuffix(p, "/") && strings.HasPrefix(lower, p)) {
				return true
			}
		}
	}
	norm := lower
	if norm == "/opt/java" {
		return true
	}
	for _, prefix := range trustedJavaPrefixes {
		if strings.HasPrefix(norm, prefix) {
			return true
		}
	}
	if testing.Testing() && allowTempJavaInTests {
		tmpAbs, err1 := filepath.Abs(os.TempDir())
		javaAbs, err2 := filepath.Abs(filepath.FromSlash(javaPath))
		if err1 == nil && err2 == nil && javaPathUnderManagedRoot(javaAbs, tmpAbs) {
			return true
		}
	}
	return false
}

func validateJavaBinary(javaPath string) error {
	if !isValidJavaPath(javaPath) {
		return errors.New("unsafe java path rejected")
	}
	if !isAllowedJavaLocation(javaPath) {
		return errors.New("java path outside allowed locations rejected")
	}

	managedRoots := []string{
		config.C.Paths.Servers,
		config.C.Paths.Templates,
		config.C.Paths.Backups,
		config.C.Paths.Cache,
		config.C.Paths.Logs,
	}
	for _, root := range managedRoots {
		if javaPathUnderManagedRoot(javaPath, root) {
			return errors.New("java path under managed data directory rejected")
		}
	}

	lower := strings.ToLower(javaPath)
	resolved := javaPath
	if lower == "java" || lower == "java.exe" {
		lookedUp, err := exec.LookPath(javaPath)
		if err != nil {
			// Let exec.Command report the exact lookup failure if PATH lacks java,
			// unless a resolved binary exists and fails policy.
			return nil
		}
		resolved = lookedUp
	}

	realTarget, err := filepath.EvalSymlinks(filepath.FromSlash(resolved))
	if err == nil {
		for _, root := range managedRoots {
			if javaPathUnderManagedRoot(realTarget, root) {
				return errors.New("java path resolves under managed data directory")
			}
		}
		if st, statErr := os.Stat(realTarget); statErr == nil && st.IsDir() {
			return errors.New("java path is a directory")
		}
		if !isJavaExecutableName(realTarget) {
			return errors.New("java symlink target is not a java executable")
		}
	}
	return nil
}

// allowedBaseEnvKeys restricts daemon host environment variables inherited by
// spawned Minecraft JVMs so daemon tokens, credentials, and secrets never leak.
var allowedBaseEnvKeys = map[string]struct{}{
	"PATH":   {},
	"HOME":   {},
	"LANG":   {},
	"LC_ALL": {},
	"TZ":     {},
	"TMPDIR": {},
	"TERM":   {},
}

var allowedWindowsBaseEnvKeys = map[string]struct{}{
	"SYSTEMROOT": {},
	"WINDIR":     {},
	"COMSPEC":    {},
	"TEMP":       {},
	"TMP":        {},
}

// filterBaseEnvironment strips the daemon process environment down to the
// minimal allow-list required by Java processes (never leaking daemon secrets).
func filterBaseEnvironment(environ []string) []string {
	out := make([]string, 0, len(allowedBaseEnvKeys)+len(allowedWindowsBaseEnvKeys))
	for _, entry := range environ {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || k == "" {
			continue
		}
		upper := strings.ToUpper(k)
		if _, allowed := allowedBaseEnvKeys[upper]; allowed {
			out = append(out, entry)
			continue
		}
		if runtime.GOOS == "windows" {
			if _, allowed := allowedWindowsBaseEnvKeys[upper]; allowed {
				out = append(out, entry)
			}
		}
	}
	return out
}

// blockedProcessEnvKeys are variables that must not be injectable by panel
// server config (loader / JVM option / shell injection → host RCE).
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
	"COMSPEC":                   {},
	"SYSTEMROOT":                {},
	"WINDIR":                    {},
	"SHELL":                     {},
	"BASH_ENV":                  {},
	"ENV":                       {},
	"GCONV_PATH":                {},
	"IFS":                       {},
	"CDPATH":                    {},
	"PROMPT_COMMAND":            {},
	"ZDOTDIR":                   {},
	"PYTHONPATH":                {},
	"PERL5OPT":                  {},
	"RUBYOPT":                   {},
	"NODE_OPTIONS":              {},
	"JAVA_TOOL_OPTIONS":         {},
	"_JAVA_OPTIONS":             {},
	"JDK_JAVA_OPTIONS":          {},
	"IBM_JAVA_OPTIONS":          {},
	"OPENJ9_JAVA_OPTIONS":       {},
	"JAVA_OPTS":                 {},
	"CLASSPATH":                 {},
	"JAVA_HOME":                 {},
	"HOME":                      {},
	"TMPDIR":                    {},
	"TEMP":                      {},
	"TMP":                       {},
	"AELION_SERVER_ID":          {},
	"AELION_SERVER_NAME":        {},
}

func sanitizeProcessEnvironment(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		if k == "" || strings.ContainsAny(k, "=\x00\r\n") || strings.ContainsRune(v, '\x00') {
			continue
		}
		upper := strings.ToUpper(k)
		if _, blocked := blockedProcessEnvKeys[upper]; blocked {
			continue
		}
		if strings.HasPrefix(upper, "LD_") ||
			strings.HasPrefix(upper, "DYLD_") ||
			strings.HasPrefix(upper, "AELION_") ||
			strings.HasPrefix(upper, "_JAVA_") ||
			strings.HasPrefix(upper, "JAVA_TOOL_") ||
			strings.HasPrefix(upper, "JDK_JAVA_") {
			continue
		}
		out[k] = v
	}
	return out
}

// buildProcessEnvironment constructs the child process env from the filtered
// daemon base env, sanitized server env overrides, and authoritative daemon identity vars.
func buildProcessEnvironment(base []string, userEnv map[string]string, info Info) []string {
	env := make([]string, 0, len(base)+len(userEnv)+2)
	for _, entry := range base {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || k == "" {
			continue
		}
		upper := strings.ToUpper(k)
		if upper == "AELION_SERVER_ID" || upper == "AELION_SERVER_NAME" || strings.HasPrefix(upper, "AELION_") {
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
	if realRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = realRoot
	}
	if realJava, err := filepath.EvalSymlinks(absJava); err == nil {
		absJava = realJava
	}
	sep := string(filepath.Separator)
	prefix := absRoot
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	if runtime.GOOS == "windows" {
		absJava = strings.ToLower(absJava)
		absRoot = strings.ToLower(absRoot)
		prefix = strings.ToLower(prefix)
	}
	return absJava == absRoot || strings.HasPrefix(absJava, prefix)
}

func (m *Manager) startupConfigPath(serverID string) string {
	return filepath.Join(config.C.Paths.Servers, serverID, ".aelion-start.ae")
}

func (m *Manager) runtimeDir() string {
	if envData := strings.TrimSpace(os.Getenv("AELION_DATA_DIR")); envData != "" {
		return filepath.Join(envData, "daemon", "runtime")
	}
	if !paths.LaunchedFromGoTool() {
		return filepath.Join(paths.DataDir(), "runtime")
	}
	if serversRoot := strings.TrimSpace(config.C.Paths.Servers); serversRoot != "" {
		return filepath.Join(filepath.Dir(filepath.Clean(serversRoot)), ".daemon-runtime")
	}
	return filepath.Join(os.TempDir(), ".aelion-daemon-runtime")
}

func sanitizeRuntimeServerID(serverID string) string {
	var b strings.Builder
	for _, r := range serverID {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	s := strings.Trim(b.String(), ".")
	if s == "" || s == "." || s == ".." {
		return "unknown"
	}
	return s
}

func (m *Manager) runtimeRecordPath(serverID string) string {
	dir := m.runtimeDir()
	_ = fsperm.MkdirPrivate(dir)
	return filepath.Join(dir, sanitizeRuntimeServerID(serverID)+".ae")
}

func (m *Manager) legacyRuntimeRecordPath(serverID string) string {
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
	m.mu.RLock()
	pid := s.pid
	rec := runtimeRecord{
		ServerID:              s.info.ID,
		PID:                   pid,
		StartedAt:             s.startedAt.UTC().Format(time.RFC3339),
		RestartCount:          s.restartCount,
		ReadinessFailedReason: s.readinessFailedReason,
		ServerInfo:            s.info,
	}
	m.mu.RUnlock()
	if pid == 0 {
		return nil
	}
	if ident, ok := inspectProcess(pid); ok {
		rec.ProcessStartNS = ident.StartTimeUnixNS
		rec.ExecutablePath = ident.ExePath
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	_ = os.Remove(m.legacyRuntimeRecordPath(rec.ServerID))
	return fsperm.WriteFilePrivate(m.runtimeRecordPath(rec.ServerID), data)
}

func (m *Manager) removeRuntimeRecord(serverID string) {
	_ = os.Remove(m.runtimeRecordPath(serverID))
	_ = os.Remove(m.legacyRuntimeRecordPath(serverID))
}

func verifyStaleProcessIdentity(rec runtimeRecord) bool {
	actual, ok := inspectProcess(rec.PID)
	if !ok {
		return false
	}

	exeOK := isJavaExecutableName(actual.ExeName)
	if !exeOK && testing.Testing() && allowTestHelperKillInTests && rec.ExecutablePath == "" {
		// Existing unit tests spawn the Go test binary (os.Args[0]) as a helper subprocess.
		if selfExe, err := os.Executable(); err == nil && strings.EqualFold(filepath.Clean(actual.ExePath), filepath.Clean(selfExe)) {
			exeOK = true
		}
	}
	if !exeOK {
		return false
	}
	if rec.ExecutablePath != "" && !strings.EqualFold(filepath.Base(actual.ExePath), filepath.Base(rec.ExecutablePath)) {
		return false
	}

	if rec.ProcessStartNS > 0 {
		diff := actual.StartTimeUnixNS - rec.ProcessStartNS
		if diff < 0 {
			diff = -diff
		}
		return time.Duration(diff) <= staleStartTimeTolerance
	}
	if rec.StartedAt != "" {
		recorded, err := time.Parse(time.RFC3339, rec.StartedAt)
		if err != nil {
			return false
		}
		diff := time.Unix(0, actual.StartTimeUnixNS).Sub(recorded)
		if diff < 0 {
			diff = -diff
		}
		return diff <= staleStartTimeTolerance
	}
	return false
}

func waitProcessExit(pid int, timeout time.Duration) {
	waitProcessExitContext(context.Background(), pid, timeout)
}

func waitProcessExitContext(ctx context.Context, pid int, timeout time.Duration) {
	if pid == 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		if !sleepContext(ctx, 100*time.Millisecond) {
			return
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	if ctx == nil {
		time.Sleep(d)
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// KillStaleRuntimeServers force-kills verified leftover Java processes recorded
// in the daemon-private runtime directory by a previous daemon process, cleans
// up any legacy user-directory .aelion-runtime.ae files without trusting their
// PIDs, and removes all processed runtime records. Does not adopt PIDs.
func (m *Manager) KillStaleRuntimeServers() (int, error) {
	serverRoot := config.C.Paths.Servers
	entries, err := os.ReadDir(serverRoot)
	if err != nil {
		return 0, err
	}
	// Clean up any legacy .aelion-runtime.ae files inside user-writable server
	// directories without ever trusting or signaling PIDs stored there.
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		legacyPath := m.legacyRuntimeRecordPath(entry.Name())
		if st, statErr := os.Lstat(legacyPath); statErr == nil && !st.IsDir() {
			_ = os.Remove(legacyPath)
		}
	}

	rtDir := m.runtimeDir()
	rtEntries, err := os.ReadDir(rtDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	killed := 0
	for _, entry := range rtEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".ae") {
			continue
		}
		recPath := filepath.Join(rtDir, entry.Name())
		data, readErr := os.ReadFile(recPath)
		if readErr != nil {
			continue
		}
		var rec runtimeRecord
		if err := json.Unmarshal(data, &rec); err != nil || rec.PID <= 0 {
			_ = os.Remove(recPath)
			continue
		}
		serverID := rec.ServerID
		if serverID == "" {
			serverID = strings.TrimSuffix(entry.Name(), ".ae")
		}
		if processAlive(rec.PID) {
			if verifyStaleProcessIdentity(rec) {
				log.Warn("killing stale runtime process from previous daemon", "serverId", serverID, "pid", rec.PID)
				_ = terminateProcess(rec.PID)
				waitProcessExit(rec.PID, 15*time.Second)
				killed++
			} else {
				log.Warn("skipping stale runtime PID kill: process identity mismatch (possible PID reuse)", "serverId", serverID, "pid", rec.PID)
			}
		}
		m.mu.Lock()
		delete(m.servers, serverID)
		m.mu.Unlock()
		_ = os.Remove(recPath)
		_ = os.Remove(m.legacyRuntimeRecordPath(serverID))
	}
	return killed, nil
}

func (m *Manager) StartServer(info Info) (bool, error) {
	return m.startServerInternal(info, false)
}

func (m *Manager) startServerInternal(info Info, fromAutoRestart bool) (bool, error) {
	m.mu.Lock()
	if m.shuttingDown.Load() {
		m.mu.Unlock()
		return false, nil
	}
	if m.starting == nil {
		m.starting = make(map[string]struct{})
	}
	if _, inFlight := m.starting[info.ID]; inFlight {
		m.mu.Unlock()
		log.Warn("server start already in progress", "serverId", info.ID)
		return false, nil
	}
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
	if !fromAutoRestart {
		// Manual start clears any open crash-loop circuit and pending backoff.
		m.clearCrashStateLocked(info.ID)
	}
	m.starting[info.ID] = struct{}{}
	restartCount := m.currentRestartCountLocked(info.ID)
	m.mu.Unlock()

	reserved := true
	defer func() {
		if reserved {
			m.mu.Lock()
			delete(m.starting, info.ID)
			m.mu.Unlock()
		}
	}()

	if err := paths.ValidateResourceID(info.ID); err != nil {
		return false, fmt.Errorf("invalid server id: %w", err)
	}

	serverPath := filepath.Join(config.C.Paths.Servers, info.ID)
	if _, err := os.Stat(serverPath); err != nil {
		log.Error("server directory not found", "path", serverPath)
		return false, err
	}
	startupJar, err := m.resolveStartupJar(info.ID)
	if err != nil {
		return false, err
	}
	if err := validateJavaBinary(info.JavaPath); err != nil {
		return false, err
	}
	jvmArgs, strippedLegacyXms := stripLegacyDefaultXms(info.JvmArgs)
	if strippedLegacyXms {
		log.Info("ignoring legacy default -Xms512M JVM arg (daemon manages heap sizing)", "serverId", info.ID)
	}
	if err := profile.ValidateJvmArgs(jvmArgs); err != nil {
		return false, fmt.Errorf("unsafe jvm argument rejected: %w", err)
	}
	info.JvmArgs = jvmArgs
	if err := profile.ValidateServerArgs(info.ServerArgs); err != nil {
		return false, fmt.Errorf("unsafe server argument rejected: %w", err)
	}

	meta := servermetadata.Load(info.ID, info.Port)
	if info.Software == cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
		info.Software = meta.Software
	}
	if info.Port == 0 {
		info.Port = meta.Port
	}

	// A failed module change must not keep a server down: it starts with what it has.
	if err := modules.Default().Apply(info.ID, serverPath, info.Software); err != nil {
		log.Error("module set not applied, starting with the installed modules", "serverId", info.ID, "error", err)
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
	cmd.Env = buildProcessEnvironment(filterBaseEnvironment(os.Environ()), info.Environment, info)
	configureHiddenCommand(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return false, fmt.Errorf("create stderr pipe: %w", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return false, fmt.Errorf("create stdin pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return false, err
	}

	var ioWG sync.WaitGroup
	rs := &runningServer{
		info: info, cmd: cmd, pid: cmd.Process.Pid, stdin: stdin,
		status:       cloudv2.ServerStatus_SERVER_STATUS_STARTING,
		restartCount: restartCount,
		startedAt:    time.Now(),
		ioWG:         &ioWG,
	}
	m.mu.Lock()
	if m.servers == nil {
		m.servers = make(map[string]*runningServer)
	}
	m.servers[info.ID] = rs
	delete(m.starting, info.ID)
	reserved = false
	m.mu.Unlock()
	_ = m.writeRuntimeRecord(rs)
	m.emitStatus(StatusEvent{ServerID: info.ID, Status: cloudv2.ServerStatus_SERVER_STATUS_STARTING})

	ioWG.Add(2)
	go func() {
		defer ioWG.Done()
		m.readOutput(info.ID, stdout, cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, rs)
	}()
	go func() {
		defer ioWG.Done()
		m.readOutput(info.ID, stderr, cloudv2.ConsoleLineType_CONSOLE_LINE_STDERR, rs)
	}()
	go m.waitProcess(info, rs)
	return true, nil
}

// readOutput drains r continuously until EOF using bufio.Reader so single lines
// exceeding bufio.Scanner's 64 KiB token limit never abort reading and deadlock
// the child JVM. Oversized lines are cleanly truncated for log emission.
func (m *Manager) readOutput(serverID string, r io.Reader, lineType cloudv2.ConsoleLineType, rs *runningServer) {
	if r == nil {
		return
	}
	prof := profile.ForSoftware(rs.info.Software)
	br := bufio.NewReaderSize(r, 8*1024)
	var lineBuf []byte
	truncated := false

	flushLine := func() {
		if len(lineBuf) == 0 && !truncated {
			return
		}
		raw := string(lineBuf)
		if truncated {
			raw += " ... [truncated]"
		}
		lineBuf = lineBuf[:0]
		truncated = false

		content := strings.TrimSpace(raw)
		if content == "" {
			return
		}
		m.emitConsole(ConsoleMessage{
			ServerID: serverID, Timestamp: time.Now(), Type: lineType, Content: content,
		})
		if reason, failed := parseReadinessGateFailureLine(content); failed {
			m.mu.Lock()
			matched := false
			if cur, ok := m.servers[serverID]; ok && cur == rs {
				rs.readinessFailedReason = reason
				matched = true
			}
			m.mu.Unlock()
			if matched {
				_ = m.writeRuntimeRecord(rs)
				log.Warn("server readiness gate failed", "serverId", serverID, "reason", reason)
			}
		}
		if prof.IsReadyLine(content) {
			bootMs := time.Since(rs.startedAt).Milliseconds()
			if parsed, ok := profile.ParseReadyBootMs(content); ok {
				bootMs = parsed
			}
			m.markReady(serverID, rs, bootMs)
		}
	}

	for {
		chunk, isPrefix, err := br.ReadLine()
		if len(chunk) > 0 && !truncated {
			remaining := maxConsoleLineBytes - len(lineBuf)
			if len(chunk) <= remaining {
				lineBuf = append(lineBuf, chunk...)
			} else {
				if remaining > 0 {
					lineBuf = append(lineBuf, chunk[:remaining]...)
				}
				truncated = true
			}
		}
		if !isPrefix {
			flushLine()
		}
		if err != nil {
			flushLine()
			return
		}
	}
}

// markReady moves a starting server to RUNNING and reports it.
func (m *Manager) markReady(serverID string, rs *runningServer, bootMs int64) bool {
	bootMs = max(bootMs, 0)
	m.mu.Lock()
	if cur, ok := m.servers[serverID]; !ok || cur != rs || rs.stopping || rs.status != cloudv2.ServerStatus_SERVER_STATUS_STARTING {
		m.mu.Unlock()
		return false
	}
	rs.status = cloudv2.ServerStatus_SERVER_STATUS_RUNNING
	rs.runningAt = m.effectiveCrashPolicy().now()
	m.scheduleHealthyResetLocked(serverID, rs)
	m.mu.Unlock()
	_ = m.writeRuntimeRecord(rs)
	log.Info("server ready", "serverId", serverID, "bootDurationMs", bootMs)
	m.emitStatus(StatusEvent{
		ServerID:       serverID,
		Status:         cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		BootDurationMs: &bootMs,
	})
	return true
}

func (m *Manager) waitProcess(info Info, rs *runningServer) {
	// Honor os/exec.Cmd.StdoutPipe contract: drain stdout/stderr readers to EOF
	// before calling cmd.Wait() so pipes are never closed prematurely.
	if rs.ioWG != nil {
		rs.ioWG.Wait()
	}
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
		m.clearCrashStateLocked(info.ID)
		m.mu.Unlock()
		m.removeRuntimeRecord(info.ID)
		return
	}
	wasRunning := s.status == cloudv2.ServerStatus_SERVER_STATUS_RUNNING
	startedAt := s.startedAt
	runningAt := s.runningAt
	readinessFailedReason := s.readinessFailedReason
	delete(m.servers, info.ID)
	if readinessFailedReason != "" {
		m.clearCrashStateLocked(info.ID)
		m.mu.Unlock()
		m.emitReadinessFailedExit(info.ID, exitCode, readinessFailedReason)
		return
	}
	decision := m.evaluateCrashExitLocked(info.ID, info, wasRunning, startedAt, runningAt, exitCode)
	m.mu.Unlock()

	m.removeRuntimeRecord(info.ID)

	if decision.shouldRestart {
		log.Warn("scheduling crash auto-restart with backoff",
			"serverId", info.ID,
			"attempt", decision.restartCount,
			"backoff", decision.backoff.String(),
		)
		m.emitStatus(StatusEvent{ServerID: info.ID, Status: cloudv2.ServerStatus_SERVER_STATUS_RESTARTING})
		timer := time.NewTimer(decision.backoff)
		select {
		case <-decision.cancelCh:
			timer.Stop()
			log.Info("cancelled pending crash auto-restart", "serverId", info.ID)
			return
		case <-timer.C:
		}
		m.mu.Lock()
		if st := m.crashTracker[info.ID]; st != nil && st.backoffCancel == decision.cancelCh {
			st.backoffCancel = nil
		}
		m.mu.Unlock()
		if m.shuttingDown.Load() {
			return
		}
		started, startErr := m.startServerQueuedInternal(info, true)
		if startErr != nil && !m.shuttingDown.Load() {
			log.Error("crash auto-restart failed", "serverId", info.ID, "error", startErr)
			m.emitStatus(StatusEvent{
				ServerID: info.ID,
				Status:   cloudv2.ServerStatus_SERVER_STATUS_ERROR,
				Reason:   startErr.Error(),
			})
		} else if !started && !m.shuttingDown.Load() {
			m.mu.RLock()
			_, active := m.servers[info.ID]
			_, inFlight := m.starting[info.ID]
			m.mu.RUnlock()
			if !active && !inFlight {
				log.Warn("crash auto-restart did not start server", "serverId", info.ID)
				m.emitStatus(StatusEvent{
					ServerID: info.ID,
					Status:   cloudv2.ServerStatus_SERVER_STATUS_ERROR,
					Reason:   "crash auto-restart failed to start server",
				})
			}
		}
		return
	}

	status := cloudv2.ServerStatus_SERVER_STATUS_STOPPED
	if exitCode != 0 || decision.circuitOpened || decision.reason != "" {
		status = cloudv2.ServerStatus_SERVER_STATUS_CRASHED
	}
	if decision.circuitOpened {
		log.Error("crash-loop circuit breaker opened; refusing auto-restart until manual start",
			"serverId", info.ID,
			"reason", decision.reason,
		)
	}
	code := int32(exitCode)
	m.emitStatus(StatusEvent{
		ServerID: info.ID,
		Status:   status,
		Reason:   decision.reason,
		ExitCode: &code,
	})
}

func (m *Manager) emitReadinessFailedExit(serverID string, exitCode int, reason string) {
	m.removeRuntimeRecord(serverID)
	code := int32(exitCode)
	log.Warn("server exited after readiness gate failure",
		"serverId", serverID,
		"exitCode", exitCode,
		"reason", reason,
	)
	m.emitStatus(StatusEvent{
		ServerID: serverID,
		Status:   cloudv2.ServerStatus_SERVER_STATUS_CRASHED,
		Reason:   reason,
		ExitCode: &code,
	})
}

func (m *Manager) StopServer(serverID string, graceful bool) (bool, error) {
	return m.stopServerContext(context.Background(), serverID, graceful)
}

func (m *Manager) stopServerContext(ctx context.Context, serverID string, graceful bool) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	hadPendingRestart := m.crashTracker != nil && m.crashTracker[serverID] != nil && m.crashTracker[serverID].backoffCancel != nil
	m.clearCrashStateLocked(serverID)
	s, ok := m.servers[serverID]
	if !ok {
		m.mu.Unlock()
		if hadPendingRestart {
			log.Info("cancelled pending crash-restart via StopServer", "serverId", serverID)
			m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
			return true, nil
		}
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
		ok, err := m.stopPIDContext(ctx, serverID, s.pid, graceful)
		if ok && err == nil {
			log.Info("stopped server", "name", name, "id", serverID)
		}
		return ok, err
	}
	if graceful && ctx.Err() == nil {
		tryAeroPluginShutdownContext(ctx, serverID)
	}
	if graceful && s.stdin != nil && ctx.Err() == nil {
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
			if !sleepContext(ctx, 250*time.Millisecond) {
				break
			}
		}
	}
	if processAlive(pid) {
		log.Warn("graceful stop timed out; force-killing", "serverId", serverID, "pid", pid)
		_ = terminateProcess(pid)
		waitProcessExitContext(ctx, pid, 10*time.Second)
	} else {
		waitProcessExitContext(ctx, pid, 10*time.Second)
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
	tryAeroPluginShutdownContext(context.Background(), serverID)
}

func tryAeroPluginShutdownContext(ctx context.Context, serverID string) {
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
	sleepContext(ctx, 2*time.Second)
}

func (m *Manager) stopPIDContext(ctx context.Context, serverID string, pid int, graceful bool) (bool, error) {
	if pid == 0 || !processAlive(pid) {
		m.mu.Lock()
		delete(m.servers, serverID)
		m.mu.Unlock()
		m.removeRuntimeRecord(serverID)
		m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
		return true, nil
	}
	if ctx.Err() == nil {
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
			if !sleepContext(ctx, 250*time.Millisecond) {
				break
			}
		}
	}
	if processAlive(pid) {
		_ = terminateProcess(pid)
	}
	waitProcessExitContext(ctx, pid, 10*time.Second)
	m.mu.Lock()
	delete(m.servers, serverID)
	m.mu.Unlock()
	m.removeRuntimeRecord(serverID)
	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
	return true, nil
}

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
	m.mu.Lock()
	hadPendingRestart := m.crashTracker != nil && m.crashTracker[serverID] != nil && m.crashTracker[serverID].backoffCancel != nil
	m.clearCrashStateLocked(serverID)
	s, ok := m.servers[serverID]
	if !ok || s.pid == 0 {
		m.mu.Unlock()
		if hadPendingRestart {
			log.Info("cancelled pending crash-restart via KillServer", "serverId", serverID)
			m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
			return true
		}
		return false
	}
	pid := s.pid
	s.stopping = true
	s.status = cloudv2.ServerStatus_SERVER_STATUS_STOPPING
	m.mu.Unlock()

	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPING})
	if err := terminateProcess(pid); err != nil && processAlive(pid) {
		return false
	}
	waitProcessExit(pid, 10*time.Second)

	m.mu.Lock()
	if cur, exists := m.servers[serverID]; exists && cur.pid == pid {
		delete(m.servers, serverID)
	}
	m.mu.Unlock()
	m.removeRuntimeRecord(serverID)
	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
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

// GetStartingServers returns the servers whose process is up but which neither
// printed a ready line nor answered a status ping yet.
func (m *Manager) GetStartingServers() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := []string{}
	for id, s := range m.servers {
		if s.status == cloudv2.ServerStatus_SERVER_STATUS_STARTING {
			ids = append(ids, id)
		}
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

// GetHostResourceUsage collects real host CPU %, used memory (MiB), and used
// disk (MiB) for node heartbeat telemetry, falling back to allocated server
// memory only if host memory probing is unavailable.
func (m *Manager) GetHostResourceUsage() (cpuPercent float64, memoryUsedMB, diskUsedMB int32) {
	usage := monitor.Default.CollectHostUsage(config.C.Paths.Servers)
	memUsed := usage.MemoryUsedMB
	if usage.MemoryTotalMB <= 0 {
		_, memUsed, _ = m.GetAllocatedResources()
	}
	return usage.CPUPercent, memUsed, usage.DiskUsedMB
}

// StopAll gracefully stops every running server in parallel (profile stop command, then force-kill).
// It honors ctx cancellation by escalating remaining processes to force-terminate and returning
// promptly instead of blocking past the caller's deadline.
func (m *Manager) StopAll(ctx context.Context) {
	ids := m.GetRunningServers()
	if len(ids) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var wg sync.WaitGroup
	aborted := false
	for i, id := range ids {
		if ctx.Err() != nil {
			log.Warn("StopAll aborted: context cancelled", "skipped", len(ids)-i)
			aborted = true
			break
		}
		wg.Add(1)
		go func(serverID string) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			ok, err := m.stopServerContext(ctx, serverID, true)
			if err != nil {
				log.Warn("StopAll: stop failed", "serverId", serverID, "error", err)
				return
			}
			if !ok {
				log.Warn("StopAll: stop ignored", "serverId", serverID)
			}
		}(id)
	}
	if aborted {
		m.forceTerminateRemaining()
		return
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		log.Warn("StopAll: context deadline reached while waiting for servers to stop; force-terminating remaining processes")
		m.forceTerminateRemaining()
	}
}

func (m *Manager) forceTerminateRemaining() {
	m.mu.Lock()
	pids := make([]int, 0, len(m.servers))
	for _, s := range m.servers {
		if s.pid > 0 {
			s.stopping = true
			s.status = cloudv2.ServerStatus_SERVER_STATUS_STOPPING
			pids = append(pids, s.pid)
		}
	}
	m.mu.Unlock()
	for _, pid := range pids {
		if processAlive(pid) {
			_ = terminateProcess(pid)
		}
	}
}
