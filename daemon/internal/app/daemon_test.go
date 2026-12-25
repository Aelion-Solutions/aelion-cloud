package app

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestScheduleAfterRespectsContextCancel(t *testing.T) {
	d := &Daemon{}
	ctx, cancel := context.WithCancel(context.Background())
	var called int32
	d.scheduleAfter(ctx, 10*time.Millisecond, func() {
		atomic.StoreInt32(&called, 1)
	})
	cancel()
	d.stopReconnectTimer()
	time.Sleep(50 * time.Millisecond)
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("reconnect callback ran after context cancel")
	}
}

func TestStopReconnectTimerPreventsCallback(t *testing.T) {
	d := &Daemon{}
	ctx := context.Background()
	var called int32
	d.scheduleAfter(ctx, 10*time.Millisecond, func() {
		atomic.StoreInt32(&called, 1)
	})
	d.stopReconnectTimer()
	time.Sleep(50 * time.Millisecond)
	if atomic.LoadInt32(&called) != 0 {
		t.Fatal("reconnect callback ran after timer stop")
	}
}

func TestScheduleAfterReplacesPendingTimer(t *testing.T) {
	d := &Daemon{}
	ctx := context.Background()
	var first, second int32
	d.scheduleAfter(ctx, 50*time.Millisecond, func() {
		atomic.StoreInt32(&first, 1)
	})
	d.scheduleAfter(ctx, 10*time.Millisecond, func() {
		atomic.StoreInt32(&second, 1)
	})
	time.Sleep(80 * time.Millisecond)
	if atomic.LoadInt32(&first) != 0 {
		t.Fatal("superseded reconnect timer still fired")
	}
	if atomic.LoadInt32(&second) != 1 {
		t.Fatal("latest reconnect timer did not fire")
	}
}

func TestComputeReconnectDelay_ExponentialCappedWithJitter(t *testing.T) {
	// Attempt 1 with midpoint jitter (0.5) => exact 1s base delay.
	if got := computeReconnectDelay(1*time.Second, 60*time.Second, 1, 0.5); got != 1*time.Second {
		t.Fatalf("attempt 1 midpoint = %v, want 1s", got)
	}
	// Jitter bounds at attempt 1: [0.8s, 1.2s].
	low := computeReconnectDelay(1*time.Second, 60*time.Second, 1, 0.0)
	high := computeReconnectDelay(1*time.Second, 60*time.Second, 1, 0.999999)
	if low != 800*time.Millisecond {
		t.Fatalf("attempt 1 low jitter = %v, want 800ms", low)
	}
	if high < 1199*time.Millisecond || high > 1200*time.Millisecond {
		t.Fatalf("attempt 1 high jitter = %v, want ~1.2s", high)
	}

	// Attempt 4 => 8s base delay at midpoint.
	if got := computeReconnectDelay(1*time.Second, 60*time.Second, 4, 0.5); got != 8*time.Second {
		t.Fatalf("attempt 4 midpoint = %v, want 8s", got)
	}

	// Very large attempt (infinite retries) never overflows and never exceeds maxDelay.
	for _, attempt := range []int{10, 50, 1000} {
		got := computeReconnectDelay(1*time.Second, 60*time.Second, attempt, 1.0)
		if got > 60*time.Second || got < 48*time.Second {
			t.Fatalf("attempt %d delay = %v, want within [48s, 60s]", attempt, got)
		}
	}

	// Non-positive defaults & out-of-range jitter inputs clamp cleanly.
	clamped := computeReconnectDelay(0, 0, 0, -5.0)
	if clamped != 800*time.Millisecond {
		t.Fatalf("clamped delay = %v, want 800ms", clamped)
	}
	if tiny := computeReconnectDelay(100*time.Nanosecond, time.Second, 1, 0.0); tiny != time.Millisecond {
		t.Fatalf("minimum floor = %v, want 1ms", tiny)
	}
}

func TestScheduleReconnect_InfiniteWhenMaxZero(t *testing.T) {
	log.InitTest()
	origMax := reconnectMaxDelay
	reconnectMaxDelay = 20 * time.Millisecond
	t.Cleanup(func() { reconnectMaxDelay = origMax })

	d := &Daemon{}
	defer d.stopReconnectTimer()
	adm := newTestAdminServer(t)

	attempts := 50
	fired := make(chan struct{}, 1)
	scheduleReconnect(context.Background(), d, adm, &attempts, 0, 5*time.Millisecond, "panel down", func() {
		select {
		case fired <- struct{}{}:
		default:
		}
	})
	if attempts != 51 {
		t.Fatalf("attempts = %d, want 51 (max=0 must never strand)", attempts)
	}
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("infinite reconnect callback did not fire at attempt 51")
	}
}

func TestScheduleStableResetAndStop(t *testing.T) {
	d := &Daemon{}
	var called atomic.Int32

	// Cancelled context does not schedule.
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	d.scheduleStableReset(cancelledCtx, 5*time.Millisecond, func() { called.Add(1) })
	d.stopStableTimer()

	// Stop prevents firing.
	d.scheduleStableReset(context.Background(), 40*time.Millisecond, func() { called.Add(1) })
	d.stopStableTimer()
	time.Sleep(60 * time.Millisecond)
	if called.Load() != 0 {
		t.Fatalf("expected stopped stable timer not to fire, got %d", called.Load())
	}

	// Active timer fires once.
	done := make(chan struct{}, 1)
	d.scheduleStableReset(context.Background(), 10*time.Millisecond, func() {
		called.Add(1)
		select {
		case done <- struct{}{}:
		default:
		}
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("expected stable reset timer to fire")
	}
	if called.Load() != 1 {
		t.Fatalf("called = %d, want 1", called.Load())
	}
}

func TestStartDaemonContext_PreCanceledExitsImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := StartDaemonContext(ctx); err != nil {
		t.Fatalf("StartDaemonContext(canceled) = %v, want nil", err)
	}
}

func TestStartDaemon_DeferredBackoffResetAndRecovery(t *testing.T) {
	origStable := reconnectStableWindow
	reconnectStableWindow = 5 * time.Second
	t.Cleanup(func() { reconnectStableWindow = origStable })

	var attempts atomic.Int32
	healthyConnected := make(chan struct{}, 1)
	svc := &w3MockDaemonRPC{
		sessionFn: func(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			n := attempts.Add(1)
			// Fail first attempt immediately without sending any valid frames.
			if n == 1 {
				return connect.NewError(connect.CodeUnavailable, errors.New("panel booting"))
			}
			// Second attempt sends a valid Ping frame (triggering OnHealthy) and stays up until shutdown.
			pingCID := "w2-healthy-ping"
			_ = stream.Send(&services.ControlEvent{
				CorrelationId: &pingCID,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			})
			select {
			case healthyConnected <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return nil
		},
	}
	ts := w3StartMockRPCServer(t, svc)
	w3SetupAppEnv(t, ts.URL)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- StartDaemonContext(ctx)
	}()

	select {
	case <-healthyConnected:
	case <-time.After(15 * time.Second):
		cancel()
		t.Fatal("timed out waiting for healthy reconnect after immediate failure")
	}

	w3WaitAdminStatus(t, 5*time.Second, func(st *admin.RuntimeStatus) bool {
		return st.RpcStatus == admin.RpcStatusConnected
	})

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("StartDaemonContext returned error: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("StartDaemonContext did not exit after cancel")
	}
}

type stubDaemonLiveness struct {
	err   error
	calls atomic.Int32
}

func (s *stubDaemonLiveness) CheckLiveness(ctx context.Context) error {
	s.calls.Add(1)
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.err
}

func TestDaemonWatchdogProbe(t *testing.T) {
	t.Run("healthy manager and admin passes", func(t *testing.T) {
		mgr := &stubDaemonLiveness{}
		adm := &stubDaemonLiveness{}
		probe := daemonWatchdogProbe(mgr, adm)
		if err := probe(context.Background()); err != nil {
			t.Fatalf("expected healthy probe, got %v", err)
		}
		if mgr.calls.Load() != 1 || adm.calls.Load() != 1 {
			t.Fatalf("calls = (mgr=%d, adm=%d), want (1, 1)", mgr.calls.Load(), adm.calls.Load())
		}
	})

	t.Run("nil or failing server manager fails", func(t *testing.T) {
		adm := &stubDaemonLiveness{}
		if err := daemonWatchdogProbe(nil, adm)(context.Background()); err == nil || !strings.Contains(err.Error(), "server manager is nil") {
			t.Fatalf("expected nil manager error, got %v", err)
		}
		mgrErr := errors.New("state lock deadlocked")
		err := daemonWatchdogProbe(&stubDaemonLiveness{err: mgrErr}, adm)(context.Background())
		if !errors.Is(err, mgrErr) {
			t.Fatalf("expected wrapped mgrErr, got %v", err)
		}
		if adm.calls.Load() != 0 {
			t.Fatalf("expected admin probe skipped after manager failure, got %d", adm.calls.Load())
		}
	})

	t.Run("nil or failing admin server fails", func(t *testing.T) {
		mgr := &stubDaemonLiveness{}
		if err := daemonWatchdogProbe(mgr, nil)(context.Background()); err == nil || !strings.Contains(err.Error(), "admin server is nil") {
			t.Fatalf("expected nil admin error, got %v", err)
		}
		admErr := errors.New("admin server is not listening")
		err := daemonWatchdogProbe(mgr, &stubDaemonLiveness{err: admErr})(context.Background())
		if !errors.Is(err, admErr) {
			t.Fatalf("expected wrapped admErr, got %v", err)
		}
	})
}

func TestStartDaemonWatchdogAndNotify(t *testing.T) {
	log.InitTest()
	t.Setenv("WATCHDOG_USEC", "")
	t.Setenv("WATCHDOG_PID", "")
	t.Setenv("NOTIFY_SOCKET", "")

	stop := startDaemonWatchdog(context.Background(), &stubDaemonLiveness{}, &stubDaemonLiveness{})
	stop()

	t.Setenv("WATCHDOG_USEC", "200000")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr := &stubDaemonLiveness{err: errors.New("simulated probe warn")}
	stopEnabled := startDaemonWatchdog(ctx, mgr, &stubDaemonLiveness{})
	deadline := time.Now().Add(2 * time.Second)
	for mgr.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stopEnabled()
	if mgr.calls.Load() == 0 {
		t.Fatal("expected enabled daemon watchdog to run probe")
	}

	notifyDaemonSystemd("READY=1")
	t.Setenv("NOTIFY_SOCKET", "invalid-relative-socket")
	notifyDaemonSystemd("STOPPING=1")
}
