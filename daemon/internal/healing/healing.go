package healing

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

type IssueType string
type IssueSeverity string

const (
	IssueConnection IssueType = "connection"
	IssueMemory     IssueType = "memory"
	IssueDisk       IssueType = "disk"
	IssueProcess    IssueType = "process"
	IssueState      IssueType = "state"

	SeverityWarning  IssueSeverity = "warning"
	SeverityCritical IssueSeverity = "critical"

	legacyRuntimeFileName = ".aelion-runtime.ae"
	legacyPIDFileName     = "server.pid"
)

type Issue struct {
	Type         IssueType     `json:"type"`
	Severity     IssueSeverity `json:"severity"`
	Message      string        `json:"message"`
	AutoFixable  bool          `json:"autoFixable"`
	FixAttempted bool          `json:"fixAttempted,omitempty"`
	FixSucceeded *bool         `json:"fixSucceeded,omitempty"`
}

type Status struct {
	Healthy   bool      `json:"healthy"`
	Issues    []Issue   `json:"issues"`
	LastCheck time.Time `json:"lastCheck"`
}

type Action struct {
	Issue     Issue     `json:"issue"`
	Action    string    `json:"action"`
	Timestamp time.Time `json:"timestamp"`
	Success   bool      `json:"success"`
	Error     string    `json:"error,omitempty"`
}

type runtimePIDRecord struct {
	ServerID string `json:"serverId"`
	PID      int    `json:"pid"`
}

type orphanedRuntimeFile struct {
	serverID string
	path     string
}

type Manager struct {
	mu            sync.Mutex
	status        Status
	history       []Action
	ticker        *time.Ticker
	stopCh        chan struct{}
	loopDone      chan struct{}
	healing       bool
	dataDir       string
	onHealthCheck func(Status)
	onHealingDone func([]Action)
}

var Default = &Manager{
	status: Status{Healthy: true, LastCheck: time.Now()},
}

func (m *Manager) SetDataDir(dataDir string) {
	m.mu.Lock()
	m.dataDir = dataDir
	m.mu.Unlock()
}

func (m *Manager) getDataDir(fallback func() string) string {
	m.mu.Lock()
	d := m.dataDir
	m.mu.Unlock()
	if d != "" {
		return d
	}
	return fallback()
}

func (m *Manager) SetHandlers(onHealth func(Status), onHealing func([]Action)) {
	m.mu.Lock()
	m.onHealthCheck = onHealth
	m.onHealingDone = onHealing
	m.mu.Unlock()
}

func (m *Manager) Start(interval time.Duration) {
	m.mu.Lock()
	if m.ticker != nil {
		m.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	loopDone := make(chan struct{})
	ticker := time.NewTicker(interval)
	m.stopCh = stopCh
	m.loopDone = loopDone
	m.ticker = ticker
	m.mu.Unlock()

	log.Info("self-healing service started")
	go func(t *time.Ticker, stop <-chan struct{}, done chan struct{}) {
		defer close(done)
		_, _ = m.PerformHealthCheck()
		for {
			select {
			case <-t.C:
				_, _ = m.PerformHealthCheck()
			case <-stop:
				return
			}
		}
	}(ticker, stopCh, loopDone)
}

func (m *Manager) Stop() {
	m.mu.Lock()
	ticker := m.ticker
	stopCh := m.stopCh
	loopDone := m.loopDone
	m.ticker = nil
	m.stopCh = nil
	m.loopDone = nil
	m.mu.Unlock()

	if ticker != nil {
		ticker.Stop()
	}
	if stopCh != nil {
		close(stopCh)
	}
	if loopDone != nil {
		<-loopDone
	}
	log.Info("self-healing service stopped")
}

func (m *Manager) GetStatus() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) GetHistory() []Action {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Action, len(m.history))
	copy(out, m.history)
	return out
}

func (m *Manager) PerformHealthCheck() (Status, error) {
	var issues []Issue
	if issue := m.checkMemory(); issue != nil {
		issues = append(issues, *issue)
	}
	if issue := m.checkDisk(); issue != nil {
		issues = append(issues, *issue)
	}
	issues = append(issues, m.checkStateFiles()...)

	critical := 0
	for _, i := range issues {
		if i.Severity == SeverityCritical {
			critical++
		}
	}
	status := Status{
		Healthy:   critical == 0,
		Issues:    issues,
		LastCheck: time.Now(),
	}

	m.mu.Lock()
	m.status = status
	needsHeal := false
	for _, i := range issues {
		if i.AutoFixable && !i.FixAttempted {
			needsHeal = true
			break
		}
	}
	healing := m.healing
	onHealth := m.onHealthCheck
	m.mu.Unlock()

	if onHealth != nil {
		onHealth(status)
	}
	if needsHeal && !healing {
		m.attemptHealing()
	}
	return status, nil
}

func (m *Manager) checkMemory() *Issue {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	usedPercent := int((ms.Alloc * 100) / (ms.Sys + 1))
	if usedPercent >= 95 {
		return &Issue{Type: IssueMemory, Severity: SeverityCritical, Message: "memory usage critical", AutoFixable: true}
	}
	if usedPercent >= 85 {
		return &Issue{Type: IssueMemory, Severity: SeverityWarning, Message: "memory usage high", AutoFixable: false}
	}
	return nil
}

func (m *Manager) checkDisk() *Issue {
	dataDir := m.getDataDir(paths.DataRootDir)
	testFile := filepath.Join(dataDir, ".health-check")
	if err := fsperm.WriteFile(testFile, []byte("ok")); err != nil {
		if strings.Contains(err.Error(), "no space") {
			return &Issue{Type: IssueDisk, Severity: SeverityCritical, Message: "disk full", AutoFixable: true}
		}
		return &Issue{Type: IssueDisk, Severity: SeverityWarning, Message: err.Error(), AutoFixable: false}
	}
	_ = os.Remove(testFile)
	return nil
}

func (m *Manager) checkStateFiles() []Issue {
	var issues []Issue
	dataDir := m.getDataDir(paths.DataDir)
	credPath := auth.CredentialsPath(dataDir)
	if data, err := os.ReadFile(credPath); err == nil {
		if !strings.Contains(string(data), "nodeId") {
			issues = append(issues, Issue{Type: IssueState, Severity: SeverityCritical, Message: "credentials file corrupted", AutoFixable: false})
		}
	}
	for _, orphan := range m.findOrphanedRuntimeFiles() {
		issues = append(issues, Issue{
			Type:        IssueProcess,
			Severity:    SeverityWarning,
			Message:     "orphaned PID file for server " + orphan.serverID,
			AutoFixable: true,
		})
	}
	return issues
}

func (m *Manager) runtimeDirs() []string {
	seen := make(map[string]struct{})
	var dirs []string
	add := func(dir string) {
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		if _, ok := seen[clean]; ok {
			return
		}
		seen[clean] = struct{}{}
		dirs = append(dirs, clean)
	}
	add(filepath.Join(m.getDataDir(paths.DataDir), "runtime"))
	if serversRoot := strings.TrimSpace(config.C.Paths.Servers); serversRoot != "" {
		add(filepath.Join(filepath.Dir(filepath.Clean(serversRoot)), ".daemon-runtime"))
	}
	return dirs
}

func (m *Manager) findOrphanedRuntimeFiles() []orphanedRuntimeFile {
	var orphans []orphanedRuntimeFile

	// 1. Daemon-private runtime records ({DATA_DIR}/runtime/*.ae).
	for _, rtDir := range m.runtimeDirs() {
		entries, err := os.ReadDir(rtDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".ae") {
				continue
			}
			recPath := filepath.Join(rtDir, entry.Name())
			serverID := strings.TrimSuffix(entry.Name(), ".ae")
			if recServerID, alive := inspectJSONRuntimeFile(recPath); !alive {
				if recServerID != "" {
					serverID = recServerID
				}
				orphans = append(orphans, orphanedRuntimeFile{serverID: serverID, path: recPath})
			}
		}
	}

	// 2. Legacy per-server .aelion-runtime.ae and server.pid files.
	serversDir := config.C.Paths.Servers
	entries, err := os.ReadDir(serversDir)
	if err != nil {
		return orphans
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		srvDir := filepath.Join(serversDir, entry.Name())
		runtimePath := filepath.Join(srvDir, legacyRuntimeFileName)
		if st, err := os.Lstat(runtimePath); err == nil && !st.IsDir() {
			if _, alive := inspectJSONRuntimeFile(runtimePath); !alive {
				orphans = append(orphans, orphanedRuntimeFile{serverID: entry.Name(), path: runtimePath})
			}
		}
		pidPath := filepath.Join(srvDir, legacyPIDFileName)
		if st, err := os.Lstat(pidPath); err == nil && !st.IsDir() {
			if !inspectLegacyPIDFile(pidPath) {
				orphans = append(orphans, orphanedRuntimeFile{serverID: entry.Name(), path: pidPath})
			}
		}
	}
	return orphans
}

func inspectJSONRuntimeFile(path string) (serverID string, alive bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", true // unreadable/vanished concurrently; skip
	}
	var rec runtimePIDRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return "", false
	}
	if rec.PID <= 0 {
		return rec.ServerID, false
	}
	return rec.ServerID, processAlive(rec.PID)
}

func inspectLegacyPIDFile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return true // unreadable/vanished concurrently; skip
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return false
	}
	return processAlive(pid)
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		// On Windows, Signal(0) is unreliable for liveness probes.
		out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH").Output()
		if err != nil {
			return false
		}
		return strings.Contains(string(out), fmt.Sprintf(`"%d"`, pid))
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func (m *Manager) attemptHealing() {
	m.mu.Lock()
	if m.healing {
		m.mu.Unlock()
		return
	}
	m.healing = true
	issues := append([]Issue(nil), m.status.Issues...)
	m.mu.Unlock()

	log.Info("starting self-healing process")
	var recent []Action
	for i := range issues {
		if !issues[i].AutoFixable || issues[i].FixAttempted {
			continue
		}
		issues[i].FixAttempted = true
		var success bool
		var action string
		switch issues[i].Type {
		case IssueMemory:
			action = "force garbage collection"
			runtime.GC()
			success = true
		case IssueDisk:
			action = "clean temporary files"
			success = m.healDisk()
		case IssueProcess:
			action = "clean orphaned PID files"
			success = m.healOrphanedProcesses()
		default:
			action = "no action"
		}
		issues[i].FixSucceeded = &success
		act := Action{Issue: issues[i], Action: action, Timestamp: time.Now(), Success: success}
		m.recordAction(act)
		recent = append(recent, act)
		if success {
			log.Info("self-healed", "action", action)
		} else {
			log.Warn("self-healing failed", "action", action)
		}
	}

	m.mu.Lock()
	m.status.Issues = issues
	m.healing = false
	onDone := m.onHealingDone
	m.mu.Unlock()
	if onDone != nil {
		onDone(recent)
	}
}

func (m *Manager) healDisk() bool {
	logsDir := config.C.Paths.Logs
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	cleaned := false
	entries, err := os.ReadDir(logsDir)
	if err == nil {
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".log") {
				continue
			}
			path := filepath.Join(logsDir, e.Name())
			st, err := os.Stat(path)
			if err == nil && st.ModTime().Before(cutoff) {
				if os.Remove(path) == nil {
					cleaned = true
				}
			}
		}
	}
	return cleaned
}

func (m *Manager) healOrphanedProcesses() bool {
	cleaned := false
	for _, orphan := range m.findOrphanedRuntimeFiles() {
		if os.Remove(orphan.path) == nil {
			cleaned = true
			log.Info("cleaned orphaned runtime PID file", "server", orphan.serverID, "path", orphan.path)
		}
	}
	return cleaned
}

func (m *Manager) recordAction(a Action) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history = append(m.history, a)
	if len(m.history) > 100 {
		m.history = m.history[len(m.history)-100:]
	}
}

func (m *Manager) HealIssue(t IssueType) bool {
	switch t {
	case IssueMemory:
		runtime.GC()
		return true
	case IssueDisk:
		return m.healDisk()
	case IssueProcess:
		return m.healOrphanedProcesses()
	default:
		return false
	}
}
