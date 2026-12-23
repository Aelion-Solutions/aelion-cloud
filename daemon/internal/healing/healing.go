package healing

import (
	"fmt"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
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
	m.dataDir = dataDir
}

func (m *Manager) SetHandlers(onHealth func(Status), onHealing func([]Action)) {
	m.onHealthCheck = onHealth
	m.onHealingDone = onHealing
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
	m.mu.Unlock()

	if m.onHealthCheck != nil {
		m.onHealthCheck(status)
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
	dataDir := m.dataDir
	if dataDir == "" {
		dataDir = paths.DataRootDir()
	}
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
	dataDir := m.dataDir
	if dataDir == "" {
		dataDir = paths.DataDir()
	}
	credPath := auth.CredentialsPath(dataDir)
	if data, err := os.ReadFile(credPath); err == nil {
		if !strings.Contains(string(data), "nodeId") {
			issues = append(issues, Issue{Type: IssueState, Severity: SeverityCritical, Message: "credentials file corrupted", AutoFixable: false})
		}
	}
	serversDir := config.C.Paths.Servers
	entries, err := os.ReadDir(serversDir)
	if err != nil {
		return issues
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pidFile := filepath.Join(serversDir, entry.Name(), "server.pid")
		data, err := os.ReadFile(pidFile)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || !processAlive(pid) {
			issues = append(issues, Issue{
				Type: IssueProcess, Severity: SeverityWarning,
				Message: "orphaned PID file for server " + entry.Name(), AutoFixable: true,
			})
		}
	}
	return issues
}

func processAlive(pid int) bool {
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
	m.mu.Unlock()
	if m.onHealingDone != nil {
		m.onHealingDone(recent)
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
	serversDir := config.C.Paths.Servers
	cleaned := false
	entries, err := os.ReadDir(serversDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pidFile := filepath.Join(serversDir, entry.Name(), "server.pid")
		data, err := os.ReadFile(pidFile)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || processAlive(pid) {
			continue
		}
		if os.Remove(pidFile) == nil {
			cleaned = true
			log.Info("cleaned orphaned PID file", "server", entry.Name())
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
