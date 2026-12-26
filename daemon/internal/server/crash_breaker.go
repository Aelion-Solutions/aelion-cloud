package server

import (
	"math/rand/v2"
	"time"
)

const (
	// CrashLoopCircuitOpenReason is emitted in StatusEvent.Reason when the
	// sliding-window crash-loop circuit breaker trips and refuses auto-restart.
	CrashLoopCircuitOpenReason = "crash_loop_circuit_open"

	// MaxRestartsExceededReason is emitted when a server exhausts its configured
	// MaxRestarts budget before tripping the sliding-window circuit breaker.
	MaxRestartsExceededReason = "max_restarts_exceeded"

	defaultCrashWindow             = 10 * time.Minute
	defaultCrashCircuitThreshold   = 5
	defaultHealthyResetUptime      = 5 * time.Minute
	defaultRapidStartupCrashWindow = 60 * time.Second
	crashBackoffJitterFraction     = 0.20
)

var defaultCrashBackoffSchedule = []time.Duration{
	5 * time.Second,
	15 * time.Second,
	45 * time.Second,
	2 * time.Minute,
	5 * time.Minute,
}

type crashPolicy struct {
	window             time.Duration
	circuitThreshold   int
	healthyResetUptime time.Duration
	rapidStartupWindow time.Duration
	backoffSchedule    []time.Duration
	jitterFraction     float64
	now                func() time.Time
	randFloat          func() float64
}

func (m *Manager) effectiveCrashPolicy() crashPolicy {
	p := m.crashPolicy
	if p.window <= 0 {
		p.window = defaultCrashWindow
	}
	if p.circuitThreshold <= 0 {
		p.circuitThreshold = defaultCrashCircuitThreshold
	}
	if p.healthyResetUptime <= 0 {
		p.healthyResetUptime = defaultHealthyResetUptime
	}
	if p.rapidStartupWindow <= 0 {
		p.rapidStartupWindow = defaultRapidStartupCrashWindow
	}
	if len(p.backoffSchedule) == 0 {
		p.backoffSchedule = defaultCrashBackoffSchedule
	}
	if p.jitterFraction == 0 && len(m.crashPolicy.backoffSchedule) == 0 {
		p.jitterFraction = crashBackoffJitterFraction
	}
	if p.now == nil {
		p.now = time.Now
	}
	if p.randFloat == nil {
		p.randFloat = rand.Float64
	}
	return p
}

// crashState tracks crash-loop circuit breaker state outside *runningServer so
// restart counts and sliding-window crash history persist across restarts.
type crashState struct {
	crashes             []time.Time
	consecutiveRestarts int
	circuitOpen         bool
	backoffCancel       chan struct{}
	healthyTimer        *time.Timer
}

func (s *crashState) cancelPendingLocked() {
	if s == nil {
		return
	}
	if s.healthyTimer != nil {
		s.healthyTimer.Stop()
		s.healthyTimer = nil
	}
	if s.backoffCancel != nil {
		close(s.backoffCancel)
		s.backoffCancel = nil
	}
}

func computeCrashBackoff(attempt int, schedule []time.Duration, jitterFraction float64, randFloat func() float64) time.Duration {
	if len(schedule) == 0 {
		schedule = defaultCrashBackoffSchedule
	}
	idx := attempt
	if idx < 0 {
		idx = 0
	}
	if idx >= len(schedule) {
		idx = len(schedule) - 1
	}
	base := schedule[idx]
	if jitterFraction <= 0 || base <= 0 {
		return base
	}
	if randFloat == nil {
		randFloat = rand.Float64
	}
	// Uniform jitter in [1 - jitterFraction, 1 + jitterFraction].
	factor := (1.0 - jitterFraction) + 2.0*jitterFraction*randFloat()
	d := time.Duration(float64(base) * factor)
	if d < 0 {
		return 0
	}
	return d
}

// crashDecision captures the outcome of evaluating a server exit against the
// crash-loop circuit breaker and restart policy.
type crashDecision struct {
	shouldRestart bool
	backoff       time.Duration
	cancelCh      <-chan struct{}
	reason        string
	circuitOpened bool
	restartCount  int
}

func (m *Manager) evaluateCrashExitLocked(serverID string, info Info, wasRunning bool, startedAt, runningAt time.Time, exitCode int) crashDecision {
	policy := m.effectiveCrashPolicy()
	now := policy.now()

	if m.crashTracker == nil {
		m.crashTracker = make(map[string]*crashState)
	}
	state := m.crashTracker[serverID]
	if state != nil && state.healthyTimer != nil {
		state.healthyTimer.Stop()
		state.healthyTimer = nil
	}

	// If the server sustained healthy uptime >= healthyResetUptime before this
	// exit, clear prior crash history so isolated crashes weeks apart do not
	// accumulate toward the circuit breaker or backoff ladder.
	if wasRunning && !runningAt.IsZero() && now.Sub(runningAt) >= policy.healthyResetUptime {
		if state != nil {
			state.cancelPendingLocked()
			delete(m.crashTracker, serverID)
			state = nil
		}
	}

	rapidStartupCrash := !wasRunning && exitCode != 0 && now.Sub(startedAt) <= policy.rapidStartupWindow
	if !wasRunning && !rapidStartupCrash {
		return crashDecision{}
	}
	// Clean exit (code 0) from a running server when RestartOnCrash is false is a normal stop.
	if !info.RestartOnCrash && exitCode == 0 {
		return crashDecision{}
	}

	if state == nil {
		state = &crashState{}
		m.crashTracker[serverID] = state
	}

	// Prune crash timestamps outside the sliding window.
	cutoff := now.Add(-policy.window)
	kept := state.crashes[:0]
	for _, ts := range state.crashes {
		if !ts.Before(cutoff) {
			kept = append(kept, ts)
		}
	}
	state.crashes = append(kept, now)

	// Trip the circuit breaker if crash frequency hits the threshold.
	if len(state.crashes) >= policy.circuitThreshold {
		state.cancelPendingLocked()
		state.circuitOpen = true
		return crashDecision{
			shouldRestart: false,
			reason:        CrashLoopCircuitOpenReason,
			circuitOpened: true,
			restartCount:  state.consecutiveRestarts,
		}
	}

	if !info.RestartOnCrash || m.shuttingDown.Load() {
		return crashDecision{restartCount: state.consecutiveRestarts}
	}
	if info.MaxRestarts <= 0 {
		return crashDecision{restartCount: state.consecutiveRestarts}
	}
	if state.consecutiveRestarts >= info.MaxRestarts {
		return crashDecision{
			shouldRestart: false,
			reason:        MaxRestartsExceededReason,
			restartCount:  state.consecutiveRestarts,
		}
	}

	backoff := computeCrashBackoff(state.consecutiveRestarts, policy.backoffSchedule, policy.jitterFraction, policy.randFloat)
	state.consecutiveRestarts++
	if state.backoffCancel != nil {
		close(state.backoffCancel)
	}
	cancelCh := make(chan struct{})
	state.backoffCancel = cancelCh
	return crashDecision{
		shouldRestart: true,
		backoff:       backoff,
		cancelCh:      cancelCh,
		restartCount:  state.consecutiveRestarts,
	}
}

func (m *Manager) scheduleHealthyResetLocked(serverID string, rs *runningServer) {
	if m.crashTracker == nil {
		return
	}
	state := m.crashTracker[serverID]
	if state == nil {
		return
	}
	if state.healthyTimer != nil {
		state.healthyTimer.Stop()
	}
	uptime := m.effectiveCrashPolicy().healthyResetUptime
	state.healthyTimer = time.AfterFunc(uptime, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		cur, ok := m.servers[serverID]
		if !ok || cur != rs || cur.status != rs.status || cur.stopping {
			return
		}
		if st := m.crashTracker[serverID]; st != nil {
			st.healthyTimer = nil
			st.crashes = nil
			st.consecutiveRestarts = 0
			st.circuitOpen = false
			if st.backoffCancel == nil {
				delete(m.crashTracker, serverID)
			}
		}
	})
}

func (m *Manager) clearCrashStateLocked(serverID string) {
	if m.crashTracker == nil {
		return
	}
	if st, ok := m.crashTracker[serverID]; ok {
		st.cancelPendingLocked()
		delete(m.crashTracker, serverID)
	}
}

func (m *Manager) cancelAllCrashBackoffsLocked() {
	for id, st := range m.crashTracker {
		st.cancelPendingLocked()
		delete(m.crashTracker, id)
	}
}

func (m *Manager) currentRestartCountLocked(serverID string) int {
	if m.crashTracker == nil {
		return 0
	}
	if st, ok := m.crashTracker[serverID]; ok {
		return st.consecutiveRestarts
	}
	return 0
}

// IsCrashCircuitOpen reports whether serverID's crash-loop circuit breaker is
// currently open (refusing automatic restarts until a manual StartServer call).
func (m *Manager) IsCrashCircuitOpen(serverID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.crashTracker == nil {
		return false
	}
	st, ok := m.crashTracker[serverID]
	return ok && st.circuitOpen
}
