package servers

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type stubGracefulBridge struct {
	mu            sync.Mutex
	notifies      []FleetNotifyEvent
	playersByPoll [][]GracefulDrainPlayer
	pollCount     int
	transfers     [][3]string // serverID, uuid, groupID
	fallbackLobby string
}

func (b *stubGracefulBridge) PushFleetNotify(_ context.Context, ev FleetNotifyEvent) {
	b.mu.Lock()
	b.notifies = append(b.notifies, ev)
	b.mu.Unlock()
}

func (b *stubGracefulBridge) ListPlayers(_ context.Context, _ string) ([]GracefulDrainPlayer, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.playersByPoll) == 0 {
		return nil, nil
	}
	idx := b.pollCount
	if idx >= len(b.playersByPoll) {
		idx = len(b.playersByPoll) - 1
	}
	b.pollCount++
	return b.playersByPoll[idx], nil
}

func (b *stubGracefulBridge) TransferPlayer(_ context.Context, serverID, uuid, groupID string) error {
	b.mu.Lock()
	b.transfers = append(b.transfers, [3]string{serverID, uuid, groupID})
	b.mu.Unlock()
	return nil
}

func (b *stubGracefulBridge) FindFallbackLobbyGroup(_ context.Context, _, _ string) (string, error) {
	return b.fallbackLobby, nil
}

func TestComputeCountdownMilestones(t *testing.T) {
	cases := []struct {
		in   int
		want []int
	}{
		{0, nil},
		{5, []int{5}},
		{10, []int{10, 5}},
		{20, []int{20, 10, 5}},
		{30, []int{30, 10, 5}},
		{60, []int{60, 30, 10, 5}},
	}
	for _, tc := range cases {
		got := computeCountdownMilestones(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("computeCountdownMilestones(%d) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestPerformGracefulActionNotifiesBroadcastsEvacuatesAndStops(t *testing.T) {
	applog.InitTest()
	ownerID := "owner-1"
	srv := db.Server{
		ID:       "srv-1",
		Name:     "game-1",
		NodeID:   "node-1",
		Software: db.ServerSoftwarePAPER,
		Status:   db.ServerStatusRUNNING,
		OwnerID:  &ownerID,
	}

	stubDB := &lifecycleRevertStubDB{
		servers: map[string]db.Server{"srv-1": srv},
	}
	reg := sessionregistry.New()
	var (
		cmdMu    sync.Mutex
		commands []string
		stopped  bool
	)
	reg.Register("node-1", func(ev *servicespb.ControlEvent) error {
		cmdMu.Lock()
		switch c := ev.Event.(type) {
		case *servicespb.ControlEvent_ConsoleCommand:
			commands = append(commands, c.ConsoleCommand.GetCommand())
		case *servicespb.ControlEvent_StopServer:
			stopped = true
		}
		cmdMu.Unlock()
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", nil)
		go reg.HandleDaemonEvent("node-1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	nodeMgr := nodes.NewManager(reg, db.New(stubDB), events.Nop{}, 5*time.Second)
	lifecycle := NewLifecycleService(db.New(stubDB), nodeMgr, NopAeroInjector{}, events.NopPublisher{})

	bridge := &stubGracefulBridge{
		fallbackLobby: "grp-lobby",
		playersByPoll: [][]GracefulDrainPlayer{
			{{UUID: "p-1", Name: "Alice"}, {UUID: "p-2", Name: "Bob"}},
			{{UUID: "p-2", Name: "Bob"}},
			{},
		},
	}
	lifecycle.SetGracefulDrainBridge(bridge)

	countdown := 30
	msg, status, svcErr := lifecycle.PerformGracefulAction(context.Background(), srv, ActionStop, GracefulDrainOptions{
		GracefulDrain:    true,
		CountdownSeconds: &countdown,
		Message:          "Scheduled maintenance",
		GraceTimeout:     5 * time.Second,
		PollInterval:     time.Millisecond,
		SleepFunc:        func(context.Context, time.Duration) error { return nil },
	})
	if svcErr != nil {
		t.Fatalf("PerformGracefulAction failed: %+v", svcErr)
	}
	if status != types.ServerStatus_SERVER_STATUS_STOPPING || msg == "" {
		t.Fatalf("unexpected result: msg=%q status=%v", msg, status)
	}
	if lifecycle.IsGracefullyDraining("srv-1") {
		t.Fatal("expected draining flag to clear after PerformGracefulAction returns")
	}

	if len(bridge.notifies) != 1 || bridge.notifies[0].Status != "draining" {
		t.Fatalf("expected draining AeroFleetNotify, got %+v", bridge.notifies)
	}
	if len(bridge.transfers) != 2 || bridge.transfers[0][2] != "grp-lobby" {
		t.Fatalf("expected 2 player transfers to fallback lobby, got %+v", bridge.transfers)
	}

	cmdMu.Lock()
	defer cmdMu.Unlock()
	if !stopped {
		t.Fatal("expected daemon StopServer control to be dispatched")
	}
	wantCmds := []string{
		"say Scheduled maintenance (30s)",
		"say Scheduled maintenance (10s)",
		"say Scheduled maintenance (5s)",
	}
	if !reflect.DeepEqual(commands, wantCmds) {
		t.Fatalf("broadcast commands = %v, want %v", commands, wantCmds)
	}
}

type stubAeroBroadcastBridge struct {
	stubGracefulBridge
	broadcastErr error
	broadcasts   [][4]string // serverID, type, msg, subtitle
}

func (b *stubAeroBroadcastBridge) BroadcastCountdown(_ context.Context, serverID, bType, msg, subtitle string) error {
	b.mu.Lock()
	b.broadcasts = append(b.broadcasts, [4]string{serverID, bType, msg, subtitle})
	b.mu.Unlock()
	return b.broadcastErr
}

func TestPerformGracefulActionPrefersAeroBroadcastWithConsoleFallback(t *testing.T) {
	applog.InitTest()
	ownerID := "owner-1"
	srv := db.Server{
		ID:       "srv-1",
		Name:     "game-1",
		NodeID:   "node-1",
		Software: db.ServerSoftwarePAPER,
		Status:   db.ServerStatusRUNNING,
		OwnerID:  &ownerID,
	}

	stubDB := &lifecycleRevertStubDB{
		servers: map[string]db.Server{"srv-1": srv},
	}
	reg := sessionregistry.New()
	var (
		cmdMu    sync.Mutex
		commands []string
	)
	reg.Register("node-1", func(ev *servicespb.ControlEvent) error {
		cmdMu.Lock()
		if c, ok := ev.Event.(*servicespb.ControlEvent_ConsoleCommand); ok {
			commands = append(commands, c.ConsoleCommand.GetCommand())
		}
		cmdMu.Unlock()
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", nil)
		go reg.HandleDaemonEvent("node-1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	nodeMgr := nodes.NewManager(reg, db.New(stubDB), events.Nop{}, 5*time.Second)
	lifecycle := NewLifecycleService(db.New(stubDB), nodeMgr, NopAeroInjector{}, events.NopPublisher{})

	// 1. Aero broadcast succeeds -> no fallback console commands sent.
	aeroBridge := &stubAeroBroadcastBridge{}
	lifecycle.SetGracefulDrainBridge(aeroBridge)
	countdown := 10
	_, _, svcErr := lifecycle.PerformGracefulAction(context.Background(), srv, ActionRestart, GracefulDrainOptions{
		GracefulDrain:    true,
		CountdownSeconds: &countdown,
		Message:          "Updating plugins",
		GraceTimeout:     time.Second,
		PollInterval:     time.Millisecond,
		SleepFunc:        func(context.Context, time.Duration) error { return nil },
	})
	if svcErr != nil {
		t.Fatalf("PerformGracefulAction failed: %+v", svcErr)
	}
	if len(aeroBridge.broadcasts) != 2 || aeroBridge.broadcasts[0][1] != "title" || aeroBridge.broadcasts[0][3] != "In 10s" {
		t.Fatalf("unexpected aero broadcasts: %+v", aeroBridge.broadcasts)
	}
	cmdMu.Lock()
	if len(commands) != 0 {
		cmdMu.Unlock()
		t.Fatalf("expected 0 console fallback commands when Aero broadcast succeeded, got %v", commands)
	}
	cmdMu.Unlock()

	// 2. Aero broadcast returns error -> falls back cleanly to daemon console say.
	aeroBridge.broadcastErr = context.DeadlineExceeded
	_, _, svcErr = lifecycle.PerformGracefulAction(context.Background(), srv, ActionStop, GracefulDrainOptions{
		GracefulDrain:    true,
		CountdownSeconds: &countdown,
		Message:          "Nightly stop",
		GraceTimeout:     time.Second,
		PollInterval:     time.Millisecond,
		SleepFunc:        func(context.Context, time.Duration) error { return nil },
	})
	if svcErr != nil {
		t.Fatalf("PerformGracefulAction fallback failed: %+v", svcErr)
	}
	cmdMu.Lock()
	defer cmdMu.Unlock()
	wantFallback := []string{"say Nightly stop (10s)", "say Nightly stop (5s)"}
	if !reflect.DeepEqual(commands, wantFallback) {
		t.Fatalf("fallback commands = %v, want %v", commands, wantFallback)
	}
}
