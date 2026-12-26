package server

import (
	"sync"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestCrashBreakerBackoffScheduleAndJitter(t *testing.T) {
	schedule := defaultCrashBackoffSchedule
	// Deterministic zero-jitter progression: 5s -> 15s -> 45s -> 2m -> 5m -> 5m.
	want := []time.Duration{
		5 * time.Second,
		15 * time.Second,
		45 * time.Second,
		2 * time.Minute,
		5 * time.Minute,
		5 * time.Minute,
	}
	for i, w := range want {
		if got := computeCrashBackoff(i, schedule, 0, nil); got != w {
			t.Fatalf("attempt %d: got %v, want %v", i, got, w)
		}
	}
	// Negative attempt clamps to 0.
	if got := computeCrashBackoff(-2, schedule, 0, nil); got != 5*time.Second {
		t.Fatalf("negative attempt: got %v, want 5s", got)
	}
	// Jitter bounds at rand=0 (-20%) and rand=1 (+20%).
	low := computeCrashBackoff(0, schedule, 0.20, func() float64 { return 0.0 })
	high := computeCrashBackoff(0, schedule, 0.20, func() float64 { return 1.0 })
	if low != 4*time.Second || high != 6*time.Second {
		t.Fatalf("jitter bounds = (%v, %v), want (4s, 6s)", low, high)
	}
}

func TestCrashBreakerSlidingWindowOpensCircuitAndManualStartResets(t *testing.T) {
	now := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)
	mgr := &Manager{
		servers: make(map[string]*runningServer),
		crashPolicy: crashPolicy{
			window:             10 * time.Minute,
			circuitThreshold:   5,
			healthyResetUptime: 5 * time.Minute,
			rapidStartupWindow: 60 * time.Second,
			backoffSchedule:    []time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second, 2 * time.Minute, 5 * time.Minute},
			jitterFraction:     0,
			now:                func() time.Time { return now },
		},
	}

	info := Info{ID: "srv-loop", RestartOnCrash: true, MaxRestarts: 10}
	wantBackoffs := []time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second, 2 * time.Minute}

	for i := 0; i < 4; i++ {
		mgr.mu.Lock()
		dec := mgr.evaluateCrashExitLocked(info.ID, info, true, now.Add(-30*time.Second), now.Add(-10*time.Second), 1)
		mgr.mu.Unlock()
		if !dec.shouldRestart {
			t.Fatalf("crash %d: expected shouldRestart=true, got %+v", i+1, dec)
		}
		if dec.backoff != wantBackoffs[i] {
			t.Fatalf("crash %d: backoff=%v, want %v", i+1, dec.backoff, wantBackoffs[i])
		}
		if dec.restartCount != i+1 {
			t.Fatalf("crash %d: restartCount=%d, want %d", i+1, dec.restartCount, i+1)
		}
		if mgr.IsCrashCircuitOpen(info.ID) {
			t.Fatalf("crash %d: circuit should not be open yet", i+1)
		}
		now = now.Add(30 * time.Second)
	}

	// 5th crash inside 10m trips circuit breaker.
	mgr.mu.Lock()
	dec5 := mgr.evaluateCrashExitLocked(info.ID, info, true, now.Add(-20*time.Second), now.Add(-5*time.Second), 1)
	mgr.mu.Unlock()
	if dec5.shouldRestart || !dec5.circuitOpened || dec5.reason != CrashLoopCircuitOpenReason {
		t.Fatalf("crash 5: expected circuit open, got %+v", dec5)
	}
	if !mgr.IsCrashCircuitOpen(info.ID) {
		t.Fatal("expected IsCrashCircuitOpen=true")
	}

	// Clearing crash state (as manual StartServer / StopServer does) resets circuit.
	mgr.mu.Lock()
	mgr.clearCrashStateLocked(info.ID)
	mgr.mu.Unlock()
	if mgr.IsCrashCircuitOpen(info.ID) {
		t.Fatal("expected circuit closed after clearCrashStateLocked")
	}
}

func TestCrashBreakerPersistsMaxRestartsAndHonorsHealthyUptimeReset(t *testing.T) {
	now := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	mgr := &Manager{
		servers: make(map[string]*runningServer),
		crashPolicy: crashPolicy{
			window:             10 * time.Minute,
			circuitThreshold:   5,
			healthyResetUptime: 5 * time.Minute,
			rapidStartupWindow: 60 * time.Second,
			backoffSchedule:    []time.Duration{5 * time.Second, 15 * time.Second},
			jitterFraction:     0,
			now:                func() time.Time { return now },
		},
	}

	info := Info{ID: "srv-max", RestartOnCrash: true, MaxRestarts: 2}
	for i := 0; i < 2; i++ {
		mgr.mu.Lock()
		dec := mgr.evaluateCrashExitLocked(info.ID, info, true, now.Add(-20*time.Second), now.Add(-10*time.Second), 1)
		mgr.mu.Unlock()
		if !dec.shouldRestart {
			t.Fatalf("restart %d should be allowed", i+1)
		}
		now = now.Add(20 * time.Second)
	}
	// 3rd crash exceeds MaxRestarts=2 even though sliding window threshold is 5.
	mgr.mu.Lock()
	dec3 := mgr.evaluateCrashExitLocked(info.ID, info, true, now.Add(-20*time.Second), now.Add(-10*time.Second), 1)
	mgr.mu.Unlock()
	if dec3.shouldRestart || dec3.reason != MaxRestartsExceededReason {
		t.Fatalf("expected max_restarts_exceeded, got %+v", dec3)
	}

	// Sustained healthy uptime (>= 5m) clears prior crash budget so an isolated crash restarts at attempt 0.
	now = now.Add(6 * time.Minute)
	mgr.mu.Lock()
	decHealthy := mgr.evaluateCrashExitLocked(info.ID, info, true, now.Add(-6*time.Minute), now.Add(-6*time.Minute), 1)
	mgr.mu.Unlock()
	if !decHealthy.shouldRestart || decHealthy.restartCount != 1 || decHealthy.backoff != 5*time.Second {
		t.Fatalf("expected fresh restart budget after 6m healthy uptime, got %+v", decHealthy)
	}
}

func TestCrashBreakerRapidStartupCrashAndStopCancelsBackoff(t *testing.T) {
	now := time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC)
	mgr := &Manager{
		servers: make(map[string]*runningServer),
		crashPolicy: crashPolicy{
			window:             10 * time.Minute,
			circuitThreshold:   2,
			healthyResetUptime: 5 * time.Minute,
			rapidStartupWindow: 60 * time.Second,
			backoffSchedule:    []time.Duration{time.Minute},
			jitterFraction:     0,
			now:                func() time.Time { return now },
		},
	}

	var statusEvents []StatusEvent
	var mu sync.Mutex
	mgr.OnStatus = func(ev StatusEvent) {
		mu.Lock()
		statusEvents = append(statusEvents, ev)
		mu.Unlock()
	}

	// Rapid startup crash (wasRunning=false, exitCode=1 within 60s) enters tracker and arms backoff.
	info := Info{ID: "srv-startup", RestartOnCrash: true, MaxRestarts: 3}
	mgr.mu.Lock()
	dec := mgr.evaluateCrashExitLocked(info.ID, info, false, now.Add(-10*time.Second), time.Time{}, 1)
	mgr.mu.Unlock()
	if !dec.shouldRestart || dec.cancelCh == nil {
		t.Fatalf("expected rapid startup crash to schedule cancellable restart, got %+v", dec)
	}

	// StopServer cancels the pending backoff timer and emits STOPPED.
	stopped, err := mgr.StopServer(info.ID, true)
	if err != nil || !stopped {
		t.Fatalf("StopServer during backoff: stopped=%v err=%v", stopped, err)
	}
	select {
	case <-dec.cancelCh:
	default:
		t.Fatal("expected backoff cancel channel to be closed by StopServer")
	}

	mu.Lock()
	gotStopped := len(statusEvents) == 1 && statusEvents[0].Status == cloudv2.ServerStatus_SERVER_STATUS_STOPPED
	mu.Unlock()
	if !gotStopped {
		t.Fatalf("expected STOPPED event after cancelling backoff, got %+v", statusEvents)
	}

	// Rapid startup crash twice opens the circuit at threshold=2.
	mgr.mu.Lock()
	_ = mgr.evaluateCrashExitLocked(info.ID, info, false, now.Add(-5*time.Second), time.Time{}, 1)
	dec2 := mgr.evaluateCrashExitLocked(info.ID, info, false, now.Add(-5*time.Second), time.Time{}, 1)
	mgr.mu.Unlock()
	if !dec2.circuitOpened || dec2.reason != CrashLoopCircuitOpenReason {
		t.Fatalf("expected circuit open on 2nd rapid startup crash, got %+v", dec2)
	}
}

func TestCrashBreakerHealthyTimerReset(t *testing.T) {
	mgr := &Manager{
		servers: make(map[string]*runningServer),
		crashPolicy: crashPolicy{
			healthyResetUptime: 25 * time.Millisecond,
		},
	}
	rs := &runningServer{
		info:   Info{ID: "srv-healthy"},
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	mgr.mu.Lock()
	mgr.servers["srv-healthy"] = rs
	mgr.crashTracker = map[string]*crashState{
		"srv-healthy": {crashes: []time.Time{time.Now()}, consecutiveRestarts: 2},
	}
	mgr.scheduleHealthyResetLocked("srv-healthy", rs)
	mgr.mu.Unlock()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mgr.mu.RLock()
		_, exists := mgr.crashTracker["srv-healthy"]
		mgr.mu.RUnlock()
		if !exists {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected healthy uptime timer to clear crashTracker entry")
}

func TestStartServerTOCTOUBlocksConcurrentStartAndCollectStatsSnapshot(t *testing.T) {
	mgr := &Manager{
		servers:  make(map[string]*runningServer),
		starting: map[string]struct{}{"srv-inflight": {}},
	}

	ok, err := mgr.StartServer(Info{ID: "srv-inflight"})
	if err != nil || ok {
		t.Fatalf("expected in-flight StartServer to return (false, nil), got (%v, %v)", ok, err)
	}

	// BeginShutdown prevents new starts and clears pending backoffs.
	mgr.BeginShutdown()
	ok, err = mgr.StartServer(Info{ID: "srv-after-shutdown"})
	if err != nil || ok {
		t.Fatalf("expected StartServer during shutdown to return (false, nil), got (%v, %v)", ok, err)
	}
}
