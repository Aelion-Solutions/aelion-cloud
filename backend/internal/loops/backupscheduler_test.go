package loops

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestSnapshotScheduleDue(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)

	if !snapshotScheduleDue(now, time.Time{}, 60) {
		t.Fatal("never-run schedule should be due")
	}

	lastRun := now.Add(-30 * time.Minute)
	if snapshotScheduleDue(now, lastRun, 60) {
		t.Fatal("30m since last run with 60m interval should not be due")
	}

	lastRun = now.Add(-61 * time.Minute)
	if !snapshotScheduleDue(now, lastRun, 60) {
		t.Fatal("61m since last run with 60m interval should be due")
	}
}

func TestBackupSchedulerBoundedConcurrentFanout(t *testing.T) {
	applog.InitTest()
	sixtyMin := int32(60)
	rows := make([]db.ListServersWithSnapshotScheduleEnabledRow, 6)
	for i := range rows {
		rows[i] = db.ListServersWithSnapshotScheduleEnabledRow{
			ID:                              fmt.Sprintf("srv-%d", i),
			Name:                            fmt.Sprintf("Server %d", i),
			NodeID:                          "node-1",
			SnapshotScheduleIntervalMinutes: &sixtyMin,
		}
	}

	stub := &loopsStubDB{scheduleRows: rows}
	reg := sessionregistry.New()

	var active atomic.Int32
	var maxActive atomic.Int32
	var completed atomic.Int32

	reg.Register("node-1", func(ev *services.ControlEvent) error {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		go func(cid, srvID string) {
			time.Sleep(25 * time.Millisecond)
			active.Add(-1)
			completed.Add(1)
			reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
				Event: &services.DaemonEvent_ControlResponse{
					ControlResponse: sessionregistry.NewControlResponse(cid, true, "", map[string]any{
						"id": "snap-" + srvID,
					}),
				},
			})
		}(ev.GetCorrelationId(), ev.GetCreateSnapshot().GetServerId())
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, db.New(stub), nil, 2*time.Second)
	sched := NewBackupScheduler(db.New(stub), mgr, nil)
	sched.tick(context.Background())

	if got := completed.Load(); got != 6 {
		t.Fatalf("expected all 6 scheduled snapshots executed, got %d", got)
	}
	if peak := maxActive.Load(); peak < 2 || peak > maxConcurrentScheduledSnapshots {
		t.Fatalf("expected bounded concurrent fan-out in [2,%d], got peak=%d", maxConcurrentScheduledSnapshots, peak)
	}
}

func TestBackupSchedulerTickStopsOnContextCancel(t *testing.T) {
	applog.InitTest()
	sixtyMin := int32(60)
	stub := &loopsStubDB{
		scheduleRows: []db.ListServersWithSnapshotScheduleEnabledRow{
			{ID: "srv-1", Name: "S1", NodeID: "node-1", SnapshotScheduleIntervalMinutes: &sixtyMin},
			{ID: "srv-2", Name: "S2", NodeID: "node-1", SnapshotScheduleIntervalMinutes: &sixtyMin},
		},
	}
	reg := sessionregistry.New()
	var calls atomic.Int32
	reg.Register("node-1", func(ev *services.ControlEvent) error {
		calls.Add(1)
		go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", map[string]any{}),
			},
		})
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, db.New(stub), nil, time.Second)
	sched := NewBackupScheduler(db.New(stub), mgr, nil)
	sched.maxConcurrency = 1

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sched.tick(ctx)
	if calls.Load() != 0 {
		t.Fatalf("expected 0 snapshot calls on cancelled ctx, got %d", calls.Load())
	}
}
