package servers

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type statusRecorder struct {
	events.NopPublisher
	mu       sync.Mutex
	statuses []types.ServerStatus
}

func (r *statusRecorder) PublishServerStatusChanged(_ string, status types.ServerStatus, _ string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statuses = append(r.statuses, status)
}

func (r *statusRecorder) list() []types.ServerStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.statuses)
}

func TestReconnectStartKeepsStartingWhenTheNodeDisconnects(t *testing.T) {
	const starting, failed = types.ServerStatus_SERVER_STATUS_STARTING, types.ServerStatus_SERVER_STATUS_ERROR
	cases := []struct {
		name   string
		onSend func(reg sessionregistry.Registry, ev *servicespb.ControlEvent)
		want   []types.ServerStatus
	}{
		{"session lost", func(reg sessionregistry.Registry, _ *servicespb.ControlEvent) {
			reg.Unregister("n1", nil)
		}, []types.ServerStatus{starting}},
		{"session replaced", func(reg sessionregistry.Registry, _ *servicespb.ControlEvent) {
			reg.Register("n1", func(*servicespb.ControlEvent) error { return nil }, func() {})
		}, []types.ServerStatus{starting}},
		{"start refused", func(reg sessionregistry.Registry, ev *servicespb.ControlEvent) {
			reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: sessionregistry.NewControlResponse(ev.GetCorrelationId(), false, "no such jar", nil),
			}})
		}, []types.ServerStatus{starting, failed}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := db.New(&lifecycleRevertStubDB{servers: map[string]db.Server{"s1": {ID: "s1"}}})
			reg := sessionregistry.New()
			handled := make(chan struct{})
			reg.Register("n1", func(ev *servicespb.ControlEvent) error {
				go func() {
					tc.onSend(reg, ev)
					close(handled)
				}()
				return nil
			}, func() {})
			mgr := nodes.NewManager(reg, q, nil, 2*time.Second)
			mgr.RegisterNode("n1")
			pub := &statusRecorder{}
			svc := NewDesiredSync(q, mgr, nil, pub)
			svc.ensureDesiredServersRunning("n1", []DesiredSyncServer{{ID: "s1", Status: db.ServerStatusRUNNING}}, nil, &DesiredSyncResult{})

			select {
			case <-handled:
			case <-time.After(2 * time.Second):
				t.Fatal("start was never sent")
			}
			time.Sleep(100 * time.Millisecond)
			if got := pub.list(); !slices.Equal(got, tc.want) {
				t.Fatalf("statuses = %v, want %v", got, tc.want)
			}
		})
	}
}
