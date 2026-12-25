package sdnotify

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWatchdogInterval(t *testing.T) {
	myPID := strconv.Itoa(os.Getpid())

	tests := []struct {
		name     string
		usec     string
		pid      string
		wantDur  time.Duration
		wantBool bool
	}{
		{
			name:     "unset returns disabled",
			wantBool: false,
		},
		{
			name:     "valid microseconds without pid",
			usec:     "30000000",
			wantDur:  30 * time.Second,
			wantBool: true,
		},
		{
			name:     "valid microseconds with whitespace",
			usec:     " 500000 ",
			wantDur:  500 * time.Millisecond,
			wantBool: true,
		},
		{
			name:     "matching WATCHDOG_PID enables watchdog",
			usec:     "10000000",
			pid:      myPID,
			wantDur:  10 * time.Second,
			wantBool: true,
		},
		{
			name:     "mismatched WATCHDOG_PID disables watchdog",
			usec:     "10000000",
			pid:      strconv.Itoa(os.Getpid() + 1000),
			wantBool: false,
		},
		{
			name:     "non-numeric WATCHDOG_PID disables watchdog",
			usec:     "10000000",
			pid:      "not-a-pid",
			wantBool: false,
		},
		{
			name:     "zero WATCHDOG_USEC is invalid",
			usec:     "0",
			wantBool: false,
		},
		{
			name:     "negative WATCHDOG_USEC is invalid",
			usec:     "-5000",
			wantBool: false,
		},
		{
			name:     "non-numeric WATCHDOG_USEC is invalid",
			usec:     "abc",
			wantBool: false,
		},
		{
			name:     "overflowing WATCHDOG_USEC is rejected",
			usec:     "9223372036854775807",
			wantBool: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envWatchdogUsec, tc.usec)
			t.Setenv(envWatchdogPID, tc.pid)
			gotDur, gotOK := WatchdogInterval()
			if gotOK != tc.wantBool || gotDur != tc.wantDur {
				t.Fatalf("WatchdogInterval() = (%v, %v), want (%v, %v)", gotDur, gotOK, tc.wantDur, tc.wantBool)
			}
		})
	}
}

func TestComputeTimings(t *testing.T) {
	if got := computeTickInterval(30 * time.Second); got != 15*time.Second {
		t.Fatalf("computeTickInterval(30s) = %v, want 15s", got)
	}
	if got := computeTickInterval(40 * time.Millisecond); got != minWatchdogTick {
		t.Fatalf("computeTickInterval(40ms) = %v, want %v", got, minWatchdogTick)
	}
	if got := computeProbeTimeout(30*time.Second, 15*time.Second); got != maxProbeTimeout {
		t.Fatalf("computeProbeTimeout(30s) = %v, want %v", got, maxProbeTimeout)
	}
	if got := computeProbeTimeout(200*time.Millisecond, 100*time.Millisecond); got != 50*time.Millisecond {
		t.Fatalf("computeProbeTimeout(200ms) = %v, want 50ms", got)
	}
	if got := computeProbeTimeout(10*time.Millisecond, minWatchdogTick); got != minProbeTimeout {
		t.Fatalf("computeProbeTimeout(10ms) = %v, want %v", got, minProbeTimeout)
	}
}

func TestStartWatchdogNonPositiveInterval(t *testing.T) {
	before := runtime.NumGoroutine()
	stop := StartWatchdog(context.Background(), 0, nil, nil)
	stop()
	stop() // idempotent
	if after := runtime.NumGoroutine(); after > before+1 {
		t.Fatalf("goroutines grew from %d to %d for zero interval", before, after)
	}
}

func TestStartWatchdogHealthyTicksAndCleanStop(t *testing.T) {
	var ticks atomic.Int32
	var notifies atomic.Int32
	notifiedCh := make(chan string, 10)

	// Pass nil ctx to verify default context.Background() handling.
	stop := startWatchdog(
		//nolint:staticcheck // SA1012: intentionally verifying nil context fallback
		nil,
		200*time.Millisecond,
		func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("expected bounded deadline on probe context")
			}
			ticks.Add(1)
			return nil
		},
		func(err error) {
			t.Errorf("unexpected warning on healthy tick: %v", err)
		},
		func(state string) (bool, error) {
			notifies.Add(1)
			select {
			case notifiedCh <- state:
			default:
			}
			return true, nil
		},
	)

	select {
	case msg := <-notifiedCh:
		if msg != StateWatchdog {
			stop()
			t.Fatalf("notify state = %q, want %q", msg, StateWatchdog)
		}
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("timed out waiting for healthy watchdog tick")
	}

	stop()
	stop() // idempotent

	afterStop := notifies.Load()
	time.Sleep(150 * time.Millisecond)
	if notifies.Load() != afterStop {
		t.Fatalf("watchdog continued notifying after stop(): before=%d after=%d", afterStop, notifies.Load())
	}
	if ticks.Load() < 1 {
		t.Fatalf("expected at least 1 probe tick, got %d", ticks.Load())
	}
}

func TestStartWatchdogFailingProbeSkipsNotify(t *testing.T) {
	probeErr := errors.New("database pool deadlocked")
	var notifies atomic.Int32
	warnCh := make(chan error, 10)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stop := startWatchdog(
		ctx,
		200*time.Millisecond,
		func(context.Context) error {
			return probeErr
		},
		func(err error) {
			select {
			case warnCh <- err:
			default:
			}
		},
		func(string) (bool, error) {
			notifies.Add(1)
			return true, nil
		},
	)
	defer stop()

	select {
	case err := <-warnCh:
		if !errors.Is(err, probeErr) {
			t.Fatalf("warning = %v, want %v", err, probeErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for probe warning")
	}

	if notifies.Load() != 0 {
		t.Fatalf("expected 0 WATCHDOG=1 notifications when probe fails, got %d", notifies.Load())
	}
}

func TestStartWatchdogSlowProbeTimesOutAndSkipsNotify(t *testing.T) {
	var notifies atomic.Int32
	warnCh := make(chan error, 5)

	stop := startWatchdog(
		context.Background(),
		200*time.Millisecond,
		func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		},
		func(err error) {
			select {
			case warnCh <- err:
			default:
			}
		},
		func(string) (bool, error) {
			notifies.Add(1)
			return true, nil
		},
	)
	defer stop()

	select {
	case err := <-warnCh:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("warning = %v, want DeadlineExceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for slow probe timeout warning")
	}
	if notifies.Load() != 0 {
		t.Fatalf("expected 0 notifications on probe timeout, got %d", notifies.Load())
	}
}

func TestStartWatchdogNotifyErrorReportsWarnAndNilProbeWorks(t *testing.T) {
	notifyErr := errors.New("socket refused")
	warnCh := make(chan error, 5)

	stop := startWatchdog(
		context.Background(),
		200*time.Millisecond,
		nil,
		func(err error) {
			select {
			case warnCh <- err:
			default:
			}
		},
		func(string) (bool, error) {
			return false, notifyErr
		},
	)
	defer stop()

	select {
	case err := <-warnCh:
		if !errors.Is(err, notifyErr) {
			t.Fatalf("warning = %v, want %v", err, notifyErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for notify error warning")
	}
}

func TestStartWatchdogContextCancellationStopsCleanly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	probeStarted := make(chan struct{}, 1)
	var warns atomic.Int32

	stop := startWatchdog(
		ctx,
		200*time.Millisecond,
		func(pCtx context.Context) error {
			select {
			case probeStarted <- struct{}{}:
			default:
			}
			<-pCtx.Done()
			return pCtx.Err()
		},
		func(error) { warns.Add(1) },
		func(string) (bool, error) { return true, nil },
	)

	select {
	case <-probeStarted:
	case <-time.After(2 * time.Second):
		cancel()
		stop()
		t.Fatal("probe did not start")
	}

	cancel()
	stop()
	if warns.Load() != 0 {
		t.Fatalf("expected 0 spurious warnings on parent context cancellation, got %d", warns.Load())
	}
}

func TestCheckRWMutex(t *testing.T) {
	t.Run("nil mutex returns error", func(t *testing.T) {
		if err := CheckRWMutex(context.Background(), nil); err == nil {
			t.Fatal("expected error for nil mutex")
		}
	})

	t.Run("unlocked mutex succeeds immediately", func(t *testing.T) {
		var mu sync.RWMutex
		if err := CheckRWMutex(context.Background(), &mu); err != nil {
			t.Fatalf("CheckRWMutex unlocked = %v", err)
		}
		//nolint:staticcheck // SA1012: intentionally verifying nil context fallback
		if err := CheckRWMutex(nil, &mu); err != nil {
			t.Fatalf("CheckRWMutex nil ctx = %v", err)
		}
	})

	t.Run("pre-canceled context fails immediately", func(t *testing.T) {
		var mu sync.RWMutex
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := CheckRWMutex(ctx, &mu); !errors.Is(err, context.Canceled) {
			t.Fatalf("CheckRWMutex canceled = %v, want Canceled", err)
		}
	})

	t.Run("temporarily write-locked mutex succeeds once released", func(t *testing.T) {
		var mu sync.RWMutex
		mu.Lock()
		go func() {
			time.Sleep(25 * time.Millisecond)
			mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if err := CheckRWMutex(ctx, &mu); err != nil {
			t.Fatalf("CheckRWMutex contended = %v, want nil", err)
		}
	})

	t.Run("held write lock times out cleanly without leaking", func(t *testing.T) {
		var mu sync.RWMutex
		mu.Lock()
		defer mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		if err := CheckRWMutex(ctx, &mu); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("CheckRWMutex deadlocked = %v, want DeadlineExceeded", err)
		}
	})
}
