package rpc

import (
	"context"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestEgressMux_PrefersControl(t *testing.T) {
	m := newEgressMux()
	defer m.close()

	m.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ServerStats{
			ServerStats: &cloudv2.ServerStats{ServerId: "s1"},
		},
	})
	m.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ControlResponse{
			ControlResponse: &services.ControlResponse{CorrelationId: "c1", Success: true},
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	first, err := m.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := first.Event.(*services.DaemonEvent_ControlResponse); !ok {
		t.Fatalf("expected control first, got %T", first.Event)
	}

	second, err := m.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := second.Event.(*services.DaemonEvent_ServerStats); !ok {
		t.Fatalf("expected stats second, got %T", second.Event)
	}
}

func TestEgressMux_TelemetryDropsWhenFull(t *testing.T) {
	m := &egressMux{
		control:   newEventQueue("control", 4),
		telemetry: newEventQueue("telemetry", 2),
	}
	defer m.close()

	for i := 0; i < 10; i++ {
		m.telemetry.pushDroppable(&services.DaemonEvent{
			Event: &services.DaemonEvent_Heartbeat{
				Heartbeat: &cloudv2.NodeHeartbeat{NodeId: "n"},
			},
		})
	}
	if m.telemetry.droppedTotal.Load() == 0 {
		t.Fatal("expected telemetry drops when queue is full")
	}
}

func TestIsControlPlaneEvent(t *testing.T) {
	if !isControlPlaneEvent(&services.DaemonEvent{
		Event: &services.DaemonEvent_ControlResponse{ControlResponse: &services.ControlResponse{}},
	}) {
		t.Fatal("control_response should be control plane")
	}
	if isControlPlaneEvent(&services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{Heartbeat: &cloudv2.NodeHeartbeat{}},
	}) {
		t.Fatal("heartbeat should be telemetry")
	}
}

func TestEgressMux_ControlOutstandingTracksSend(t *testing.T) {
	m := newEgressMux()
	defer m.close()

	m.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ServerStatusChanged{
			ServerStatusChanged: &cloudv2.ServerStatusEvent{
				ServerId: "s1",
				Status:   cloudv2.ServerStatus_SERVER_STATUS_STOPPED,
			},
		},
	})
	if got := m.controlPending(); got != 1 {
		t.Fatalf("pending after push = %d, want 1", got)
	}
	if m.control.buffered() != 1 {
		t.Fatalf("buffered after push = %d, want 1", m.control.buffered())
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ev, err := m.next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if m.control.buffered() != 0 {
		t.Fatal("expected channel empty after dequeue")
	}
	if got := m.controlPending(); got != 1 {
		t.Fatalf("pending after dequeue (in-flight) = %d, want 1", got)
	}

	m.noteControlSent()
	if got := m.controlPending(); got != 0 {
		t.Fatalf("pending after send complete = %d, want 0", got)
	}
	_ = ev
}

func TestFlushControl_WaitsForInFlightSend(t *testing.T) {
	m := newEgressMux()
	defer m.close()
	sess := &daemonSession{queue: m}

	m.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ControlResponse{
			ControlResponse: &services.ControlResponse{CorrelationId: "c1", Success: true},
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := m.next(ctx); err != nil {
		t.Fatal(err)
	}

	flushCtx, flushCancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer flushCancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- sess.FlushControl(flushCtx)
	}()

	select {
	case err := <-errCh:
		t.Fatalf("FlushControl returned while send still in flight: %v", err)
	case <-time.After(40 * time.Millisecond):
	}

	m.noteControlSent()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("FlushControl after send complete: %v", err)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("FlushControl did not return after in-flight send completed")
	}
}
