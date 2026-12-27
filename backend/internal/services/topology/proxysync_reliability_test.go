package topology

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestSyncProxyBackendsSerializesCoalescesAndCleansSlots(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	stub := &topoStubDB{
		serversByID: map[string]db.Server{
			"proxy-vel": {ID: "proxy-vel", Name: "Velocity", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING},
		},
		children: []db.ListChildrenOfProxyRow{
			{
				ID: "rel-1", ParentID: "proxy-vel", ChildID: "child-1", Role: db.ProxyRelationRoleLOBBY,
				CreatedAt: now, ParentName: "Velocity", ChildName: "Lobby 1", ChildStatus: db.ServerStatusRUNNING,
				ChildPort: 25566, ChildHostname: "127.0.0.1", ChildMaxPlayers: 20, ChildCurrentPlayers: 0,
			},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()

	var inFlightUpdate atomic.Int32
	var maxInFlight atomic.Int32
	var updateCalls atomic.Int32
	pass1Entered := make(chan struct{}, 1)
	releasePass1 := make(chan struct{})

	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := []byte(`{"aeroApplied":true}`)
		switch e := ev.GetEvent().(type) {
		case *services.ControlEvent_ReadFile:
			payload = []byte(`{"content":"[servers]\ntry = []\n","encoding":"utf-8"}`)
		case *services.ControlEvent_UpdateProxyBackends:
			cur := inFlightUpdate.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			callNum := updateCalls.Add(1)
			go func(cid string, n int32) {
				defer inFlightUpdate.Add(-1)
				if n == 1 {
					select {
					case pass1Entered <- struct{}{}:
					default:
					}
					<-releasePass1
				}
				reg.HandleDaemonEvent("n1", &services.DaemonEvent{
					Event: &services.DaemonEvent_ControlResponse{
						ControlResponse: &services.ControlResponse{CorrelationId: cid, Success: true, PayloadJson: payload},
					},
				})
			}(ev.GetCorrelationId(), callNum)
			return nil
		case *services.ControlEvent_WriteFile:
			_ = e
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: payload},
			},
		})
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(q, mgr, nil)

	var wg sync.WaitGroup
	// Caller 1 starts pass 1.
	wg.Add(1)
	go func() {
		defer wg.Done()
		if res, err := svc.syncProxyBackends(context.Background(), "proxy-vel"); err != nil || res.Count != 1 {
			t.Errorf("pass 1 failed: res=%+v err=%+v", res, err)
		}
	}()

	select {
	case <-pass1Entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pass 1 to enter UpdateProxyBackends")
	}

	// Launch 5 concurrent callers while pass 1 is active: all 5 must coalesce into ONE pass 2.
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res, err := svc.syncProxyBackends(context.Background(), "proxy-vel"); err != nil || res.Count != 1 {
				t.Errorf("coalesced caller failed: res=%+v err=%+v", res, err)
			}
		}()
	}

	// Also launch 1 waiter whose context cancels before pass 1 releases.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancelledCh := make(chan string, 1)
	go func() {
		_, err := svc.syncProxyBackends(cancelCtx, "proxy-vel")
		code := ""
		if err != nil {
			code = err.Code
		}
		cancelledCh <- code
	}()

	// Allow waiters to register on the slot before cancelling and releasing.
	time.Sleep(25 * time.Millisecond)
	cancel()
	if code := <-cancelledCh; code != "SYNC_CANCELLED" {
		t.Fatalf("expected SYNC_CANCELLED for cancelled waiter, got %q", code)
	}

	close(releasePass1)
	wg.Wait()

	if peak := maxInFlight.Load(); peak != 1 {
		t.Fatalf("expected strictly serialized UpdateProxyBackends (maxInFlight=1), got %d", peak)
	}
	if total := updateCalls.Load(); total != 2 {
		t.Fatalf("expected 2 total passes (1 initial + 1 coalesced dirty rerun), got %d", total)
	}

	svc.syncMu.Lock()
	remainingSlots := len(svc.syncSlots)
	svc.syncMu.Unlock()
	if remainingSlots != 0 {
		t.Fatalf("expected syncSlots cleaned up to 0, got %d", remainingSlots)
	}
}

func TestWithBoundedTimeoutAppliesCap(t *testing.T) {
	ctx, cancel := withBoundedTimeout(context.Background(), proxySyncTimeout)
	defer cancel()
	dl, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected deadline on unbounded context")
	}
	if rem := time.Until(dl); rem <= 0 || rem > proxySyncTimeout+time.Second {
		t.Fatalf("unexpected remaining deadline: %v", rem)
	}

	shortCtx, shortCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer shortCancel()
	bounded, boundedCancel := withBoundedTimeout(shortCtx, proxySyncTimeout)
	defer boundedCancel()
	shortDL, _ := shortCtx.Deadline()
	boundedDL, _ := bounded.Deadline()
	if !boundedDL.Equal(shortDL) {
		t.Fatalf("expected shorter caller deadline preserved: got %v want %v", boundedDL, shortDL)
	}
}

func TestSyncProxyBackendsRetriesTransientAeroStartupError(t *testing.T) {
	applog.InitTest()
	origDelays := proxySyncRetryDelays
	proxySyncRetryDelays = []time.Duration{5 * time.Millisecond, 5 * time.Millisecond}
	t.Cleanup(func() { proxySyncRetryDelays = origDelays })

	now := time.Now().UTC()
	stub := &topoStubDB{
		serversByID: map[string]db.Server{
			"proxy-vel": {ID: "proxy-vel", Name: "Velocity", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusSTARTING},
		},
		children: []db.ListChildrenOfProxyRow{
			{
				ID: "rel-1", ParentID: "proxy-vel", ChildID: "child-1", Role: db.ProxyRelationRoleLOBBY,
				CreatedAt: now, ParentName: "Velocity", ChildName: "Lobby 1", ChildStatus: db.ServerStatusRUNNING,
				ChildPort: 25566, ChildHostname: "10.0.0.5", ChildMaxPlayers: 20, ChildCurrentPlayers: 0,
			},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	var attempts atomic.Int32
	reg.Register("n1", func(ev *services.ControlEvent) error {
		n := attempts.Add(1)
		var resp *services.ControlResponse
		if n == 1 {
			errMsg := "failed to apply backends to running proxy"
			resp = &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: false, Error: &errMsg}
		} else {
			resp = &services.ControlResponse{
				CorrelationId: ev.GetCorrelationId(),
				Success:       true,
				PayloadJson:   []byte(`{"count":1,"diskSynced":true,"aeroApplied":true}`),
			}
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(q, mgr, nil)

	res, svcErr := svc.syncProxyBackends(context.Background(), "proxy-vel")
	if svcErr != nil {
		t.Fatalf("expected transient retry to succeed, got %+v", svcErr)
	}
	if res.Count != 1 || attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts and count=1, got attempts=%d res=%+v", attempts.Load(), res)
	}
	if !isTransientProxyApplyError("dial tcp 127.0.0.1:25580: connect: connection refused") {
		t.Fatal("expected connection refused to be classified transient")
	}
	if isTransientProxyApplyError("server is not proxy software") {
		t.Fatal("non-transient error should not be classified transient")
	}
}
