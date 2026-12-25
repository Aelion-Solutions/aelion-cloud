package sessionregistry

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

func TestMain(m *testing.M) {
	applog.InitTest()
	m.Run()
}

func noopSender(*services.ControlEvent) error { return nil }

func controlResponseEvent(resp *services.ControlResponse) *services.DaemonEvent {
	return &services.DaemonEvent{Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp}}
}

func TestRegisterReplacesSessionWithNewGeneration(t *testing.T) {
	r := New()

	gen1 := r.Register("node-1", noopSender, func() {})
	gen2 := r.Register("node-1", noopSender, func() {})

	assert.Greater(t, gen2, gen1)
	require.NotNil(t, r.Get("node-1"))
	assert.Equal(t, gen2, r.Get("node-1").Generation)
	assert.True(t, r.IsConnected("node-1"))
	assert.Equal(t, []string{"node-1"}, r.ConnectedNodeIDs())
}

func TestStaleUnregisterIsNoOp(t *testing.T) {
	r := New()

	gen1 := r.Register("node-1", noopSender, func() {})
	gen2 := r.Register("node-1", noopSender, func() {})

	// The stale (replaced) session's cleanup must not evict the new session.
	assert.False(t, r.Unregister("node-1", &gen1))
	assert.True(t, r.IsConnected("node-1"))

	// The matching generation removes it.
	assert.True(t, r.Unregister("node-1", &gen2))
	assert.False(t, r.IsConnected("node-1"))

	// Unregister with nil generation removes unconditionally.
	r.Register("node-1", noopSender, func() {})
	assert.True(t, r.Unregister("node-1", nil))
	assert.False(t, r.IsConnected("node-1"))
}

func TestRequestTimesOut(t *testing.T) {
	r := New()
	r.Register("node-1", noopSender, func() {})

	start := time.Now()
	result := r.Request(context.Background(), "node-1", func(cid string) *services.ControlEvent {
		return &services.ControlEvent{}
	}, 50*time.Millisecond)

	assert.False(t, result.Success)
	assert.Equal(t, "Request timed out", result.Error)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestRequestNotConnected(t *testing.T) {
	r := New()
	result := r.Request(context.Background(), "ghost", func(string) *services.ControlEvent {
		return &services.ControlEvent{}
	}, time.Second)
	assert.False(t, result.Success)
	assert.Equal(t, "Node not connected", result.Error)
}

func TestRequestResolvedByControlResponse(t *testing.T) {
	r := New()

	sent := make(chan *services.ControlEvent, 1)
	r.Register("node-1", func(event *services.ControlEvent) error {
		sent <- event
		return nil
	}, func() {})

	corrErr := make(chan error, 1)
	go func() {
		event := <-sent
		if event.CorrelationId == nil {
			corrErr <- errors.New("expected non-nil correlation id")
			return
		}
		corrErr <- nil
		resp := NewControlResponse(*event.CorrelationId, true, "", map[string]any{"healthy": true})
		r.HandleDaemonEvent("node-1", controlResponseEvent(resp))
	}()

	result := r.Request(context.Background(), "node-1", func(cid string) *services.ControlEvent {
		return &services.ControlEvent{}
	}, 5*time.Second)

	require.NoError(t, <-corrErr)

	assert.True(t, result.Success)
	assert.Empty(t, result.Error)
	assert.JSONEq(t, `{"healthy":true}`, string(result.Data))
}

func TestRequestRejectedOnDisconnect(t *testing.T) {
	r := New()

	sent := make(chan struct{}, 1)
	gen := r.Register("node-1", func(*services.ControlEvent) error {
		sent <- struct{}{}
		return nil
	}, func() {})

	done := make(chan Result, 1)
	go func() {
		done <- r.Request(context.Background(), "node-1", func(string) *services.ControlEvent {
			return &services.ControlEvent{}
		}, 5*time.Second)
	}()

	<-sent
	r.Unregister("node-1", &gen)

	result := <-done
	assert.False(t, result.Success)
	assert.Equal(t, "Node disconnected", result.Error)
}

func TestCloseSessionInvokesClose(t *testing.T) {
	r := New()
	closed := false
	r.Register("node-1", noopSender, func() { closed = true })

	assert.True(t, r.CloseSession("node-1"))
	assert.True(t, closed)
	// CloseSession does not unregister; the stream cleanup does.
	assert.True(t, r.IsConnected("node-1"))
	assert.False(t, r.CloseSession("ghost"))
}

func TestRegisterSupersedesOldSessionAndRejectsPendingRequests(t *testing.T) {
	r := New()

	gen1Closed := make(chan struct{}, 1)
	gen1Sent := make(chan struct{}, 1)
	r.Register("node-1", func(*services.ControlEvent) error {
		gen1Sent <- struct{}{}
		return nil
	}, func() {
		select {
		case gen1Closed <- struct{}{}:
		default:
		}
	})

	pendingDone := make(chan Result, 1)
	go func() {
		pendingDone <- r.Request(context.Background(), "node-1", func(string) *services.ControlEvent {
			return &services.ControlEvent{}
		}, 10*time.Second)
	}()

	<-gen1Sent

	// Reconnected gen 2 replaces gen 1: gen 1 must be closed and its pending request rejected.
	gen2Sent := make(chan *services.ControlEvent, 1)
	r.Register("node-1", func(ev *services.ControlEvent) error {
		gen2Sent <- ev
		return nil
	}, func() {})

	select {
	case <-gen1Closed:
	case <-time.After(2 * time.Second):
		t.Fatal("superseded gen 1 Close() was not invoked")
	}

	select {
	case res := <-pendingDone:
		assert.False(t, res.Success)
		assert.Equal(t, "Node disconnected", res.Error)
	case <-time.After(2 * time.Second):
		t.Fatal("pending request from superseded gen 1 was not rejected")
	}

	// Gen 2 handles new correlated requests normally.
	go func() {
		ev := <-gen2Sent
		resp := NewControlResponse(ev.GetCorrelationId(), true, "", map[string]any{"ok": true})
		r.HandleDaemonEvent("node-1", controlResponseEvent(resp))
	}()
	res2 := r.Request(context.Background(), "node-1", func(string) *services.ControlEvent {
		return &services.ControlEvent{}
	}, 2*time.Second)
	assert.True(t, res2.Success)
}

func TestRegistryEdgeCasesAndErrorPaths(t *testing.T) {
	r := New()

	// Generation and Unregister on missing node.
	_, ok := r.Generation("missing")
	assert.False(t, ok)
	assert.False(t, r.Unregister("missing", nil))

	// Non-control-response event is ignored cleanly.
	r.HandleDaemonEvent("node-1", &services.DaemonEvent{})

	// SendControl error cleans up pending and returns error message.
	r.Register("node-err", func(*services.ControlEvent) error {
		return errors.New("broken pipe")
	}, func() {})
	gen, ok := r.Generation("node-err")
	assert.True(t, ok)
	assert.Greater(t, gen, uint64(0))

	resErr := r.Request(context.Background(), "node-err", func(string) *services.ControlEvent {
		return &services.ControlEvent{}
	}, 0) // timeout <= 0 uses default 30s
	assert.False(t, resErr.Success)
	assert.Equal(t, "broken pipe", resErr.Error)

	// Request canceled via caller context returns timeout error.
	r.Register("node-cancel", noopSender, func() {})
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	resCancel := r.Request(cctx, "node-cancel", func(string) *services.ControlEvent {
		return &services.ControlEvent{}
	}, 5*time.Second)
	assert.False(t, resCancel.Success)
	assert.Equal(t, "Request timed out", resCancel.Error)

	// ControlResponse with explicit error field propagates error text.
	sent := make(chan *services.ControlEvent, 1)
	r.Register("node-resp-err", func(ev *services.ControlEvent) error {
		sent <- ev
		return nil
	}, func() {})
	go func() {
		ev := <-sent
		resp := NewControlResponse(ev.GetCorrelationId(), false, "daemon rejected", nil)
		r.HandleDaemonEvent("node-resp-err", controlResponseEvent(resp))
	}()
	resFail := r.Request(context.Background(), "node-resp-err", func(string) *services.ControlEvent {
		return &services.ControlEvent{}
	}, 2*time.Second)
	assert.False(t, resFail.Success)
	assert.Equal(t, "daemon rejected", resFail.Error)
}
