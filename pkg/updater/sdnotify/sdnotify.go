// Package sdnotify implements a pure-stdlib systemd sd_notify and watchdog
// client (READY=1, WATCHDOG=1, STOPPING=1) with zero external dependencies.
package sdnotify

import (
	"context"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// StateReady signals to systemd that service startup is complete.
	StateReady = "READY=1"
	// StateWatchdog resets the systemd watchdog timer.
	StateWatchdog = "WATCHDOG=1"
	// StateStopping signals to systemd that graceful shutdown has begun.
	StateStopping = "STOPPING=1"

	envWatchdogUsec = "WATCHDOG_USEC"
	envWatchdogPID  = "WATCHDOG_PID"

	minWatchdogTick  = 100 * time.Millisecond
	minProbeTimeout  = 25 * time.Millisecond
	maxProbeTimeout  = 5 * time.Second
	lockPollInterval = 10 * time.Millisecond
)

// WatchdogInterval parses systemd's WATCHDOG_USEC and WATCHDOG_PID environment
// variables per sd_watchdog_enabled(3). It returns (0, false) when watchdog
// supervision is disabled, invalid, or targeted at a different PID.
func WatchdogInterval() (time.Duration, bool) {
	rawUsec := strings.TrimSpace(os.Getenv(envWatchdogUsec))
	if rawUsec == "" {
		return 0, false
	}
	usec, err := strconv.ParseInt(rawUsec, 10, 64)
	if err != nil || usec <= 0 || usec > math.MaxInt64/int64(time.Microsecond) {
		return 0, false
	}
	if rawPID := strings.TrimSpace(os.Getenv(envWatchdogPID)); rawPID != "" {
		pid, err := strconv.Atoi(rawPID)
		if err != nil || pid != os.Getpid() {
			return 0, false
		}
	}
	return time.Duration(usec) * time.Microsecond, true
}

// StartWatchdog periodically runs probe at interval/2 (clamped to a 100ms
// floor) and sends WATCHDOG=1 via Notify when probe returns nil. When probe
// returns an error, onWarn is invoked and WATCHDOG=1 is skipped so systemd can
// recover persistent hangs or deadlocks.
//
// Calling the returned stop function (or cancelling ctx) cleanly stops the
// ticker and joins the background goroutine with zero goroutine leaks.
func StartWatchdog(
	ctx context.Context,
	interval time.Duration,
	probe func(context.Context) error,
	onWarn func(error),
) (stop func()) {
	return startWatchdog(ctx, interval, probe, onWarn, Notify)
}

func startWatchdog(
	ctx context.Context,
	interval time.Duration,
	probe func(context.Context) error,
	onWarn func(error),
	notify func(string) (bool, error),
) func() {
	if interval <= 0 {
		return func() {}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	tickInterval := computeTickInterval(interval)
	probeTimeout := computeProbeTimeout(interval, tickInterval)

	watchCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)
		defer cancel()

		ticker := time.NewTicker(tickInterval)
		defer ticker.Stop()

		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				runWatchdogTick(watchCtx, probeTimeout, probe, onWarn, notify)
			}
		}
	}()

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() {
			cancel()
			<-done
		})
	}
}

func computeTickInterval(interval time.Duration) time.Duration {
	return max(interval/2, minWatchdogTick)
}

func computeProbeTimeout(interval, tickInterval time.Duration) time.Duration {
	timeout := min(interval/4, maxProbeTimeout)
	timeout = max(timeout, minProbeTimeout)
	return min(timeout, tickInterval)
}

func runWatchdogTick(
	ctx context.Context,
	probeTimeout time.Duration,
	probe func(context.Context) error,
	onWarn func(error),
	notify func(string) (bool, error),
) {
	if probe != nil {
		probeCtx, probeCancel := context.WithTimeout(ctx, probeTimeout)
		err := probe(probeCtx)
		probeCancel()
		if err != nil {
			if ctx.Err() == nil && onWarn != nil {
				onWarn(err)
			}
			return
		}
	}
	if ctx.Err() != nil {
		return
	}
	if _, err := notify(StateWatchdog); err != nil && onWarn != nil {
		onWarn(err)
	}
}

// CheckRWMutex verifies that mu can be read-locked before ctx expires.
// Non-blocking TryRLock polling detects write-lock deadlocks without blocking
// indefinitely or leaking a goroutine.
func CheckRWMutex(ctx context.Context, mu *sync.RWMutex) error {
	if mu == nil {
		return errors.New("sdnotify: nil mutex")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if mu.TryRLock() {
		mu.RUnlock()
		return nil
	}

	timer := time.NewTimer(lockPollInterval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			if mu.TryRLock() {
				mu.RUnlock()
				return nil
			}
			timer.Reset(lockPollInterval)
		}
	}
}
