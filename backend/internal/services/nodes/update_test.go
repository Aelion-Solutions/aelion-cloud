package nodes

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type updateStubDB struct {
	mu       sync.Mutex
	nodes    map[string]db.Node
	hardware map[string]db.NodeHardware
	servers  map[string]db.Server
}

func (d *updateStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *updateStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "ListNodes"):
		items := make([]any, 0, len(d.nodes))
		for _, n := range d.nodes {
			items = append(items, n)
		}
		return &drainStubRows{items: items}, nil
	case strings.Contains(sql, "ListNodeHardware"):
		items := make([]any, 0, len(d.hardware))
		for _, h := range d.hardware {
			items = append(items, h)
		}
		return &drainStubRows{items: items}, nil
	case strings.Contains(sql, "ListServers"):
		items := make([]any, 0, len(d.servers))
		for _, s := range d.servers {
			items = append(items, s)
		}
		return &drainStubRows{items: items}, nil
	default:
		return &drainStubRows{}, nil
	}
}

func (d *updateStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	scanVal := func(v any) pgx.Row {
		return drainStubRow{scan: func(dest ...any) error {
			rv := reflect.ValueOf(v)
			for i := 0; i < rv.NumField() && i < len(dest); i++ {
				reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
			}
			return nil
		}}
	}
	switch {
	case strings.Contains(sql, "GetNodeByID"):
		n, ok := d.nodes[args[0].(string)]
		if !ok {
			return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return scanVal(n)
	case strings.Contains(sql, "GetNodeHardwareByNodeID"):
		h, ok := d.hardware[args[0].(string)]
		if !ok {
			return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return scanVal(h)
	case strings.Contains(sql, "UpdateNodeDrain"):
		id := args[0].(string)
		n, ok := d.nodes[id]
		if !ok {
			return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		n.Status = args[1].(*db.PersistedNodeStatus)
		n.IsDraining = args[2].(bool)
		n.DrainStartedAt = args[3].(*time.Time)
		n.DrainReason = args[4].(*string)
		d.nodes[id] = n
		return scanVal(n)
	default:
		return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestFleetUpdateStatusesAndTriggerDaemonUpdateWithAutoUndrain(t *testing.T) {
	applog.InitTest()
	hwVer := "0.7.5"
	stub := &updateStubDB{
		nodes: map[string]db.Node{
			"n1": {ID: "n1", Name: "node-alpha"},
			"n2": {ID: "n2", Name: "node-beta"},
		},
		hardware: map[string]db.NodeHardware{
			"n1": {NodeID: "n1", DaemonVersion: &hwVer},
			"n2": {NodeID: "n2", DaemonVersion: &hwVer},
		},
		servers: map[string]db.Server{},
	}

	reg := sessionregistry.New()
	st := &store.Store{Queries: db.New(stub)}
	mgr := NewManager(reg, st.Queries, events.Nop{}, 5*time.Second)
	svc := NewService(st, mgr, nil, nil, &config.Config{}, events.Nop{}, nil)

	// Connect n1 with live version 0.8.0 (newer than hardware row 0.7.5).
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		payload, _ := json.Marshal(daemonUpdateRPCPayload{
			CurrentVersion:    "0.8.0",
			TargetVersion:     "v0.9.0",
			Channel:           "stable",
			UpdateAvailable:   true,
			VerifiedSignature: true,
			VerifiedChecksum:  true,
			DryRun:            ev.GetTriggerDaemonUpdate().GetDryRun(),
			Applied:           !ev.GetTriggerDaemonUpdate().GetDryRun(),
			RestartScheduled:  !ev.GetTriggerDaemonUpdate().GetDryRun(),
			Status:            "restarting",
		})
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", json.RawMessage(payload))
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	mgr.SetDaemonVersion("n1", "0.8.0")

	// 1. FleetUpdateStatuses reports both online live version and offline persisted hardware version.
	statuses, err := svc.FleetUpdateStatuses(context.Background(), "v0.9.0")
	if err != nil || len(statuses) != 2 {
		t.Fatalf("FleetUpdateStatuses = (%+v, %v)", statuses, err)
	}
	byID := map[string]struct {
		ver    string
		status string
		avail  bool
	}{}
	for _, st := range statuses {
		byID[st.NodeID] = struct {
			ver    string
			status string
			avail  bool
		}{st.CurrentVersion, st.Status, st.UpdateAvailable}
	}
	if byID["n1"].ver != "0.8.0" || byID["n1"].status != "online" || !byID["n1"].avail {
		t.Fatalf("unexpected n1 fleet status: %+v", byID["n1"])
	}
	if byID["n2"].ver != "0.7.5" || byID["n2"].status != "offline" || !byID["n2"].avail {
		t.Fatalf("unexpected n2 fleet status: %+v", byID["n2"])
	}

	// 2. Offline node n2 returns NOT_CONNECTED.
	if _, svcErr := svc.TriggerDaemonUpdate(context.Background(), "n2", TriggerNodeUpdateInput{Channel: "stable"}, nil); svcErr == nil || svcErr.Code != "NOT_CONNECTED" {
		t.Fatalf("expected NOT_CONNECTED for offline node, got %+v", svcErr)
	}

	// 3. Invalid channel rejected.
	if _, svcErr := svc.TriggerDaemonUpdate(context.Background(), "n1", TriggerNodeUpdateInput{Channel: "canary"}, nil); svcErr == nil || svcErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected VALIDATION_ERROR for bad channel, got %+v", svcErr)
	}

	// 4. drainFirst: true drains node, triggers update, then auto-undrains once daemon reconnects on v0.9.0.
	res, svcErr := svc.TriggerDaemonUpdate(context.Background(), "n1", TriggerNodeUpdateInput{
		Channel:          "stable",
		DrainFirst:       true,
		ReconnectTimeout: 2 * time.Second,
		PollInterval:     10 * time.Millisecond,
	}, nil)
	if svcErr != nil {
		t.Fatalf("TriggerDaemonUpdate drainFirst failed: %+v", svcErr)
	}
	if !res.DrainedFirst || !res.AutoUndrainPending || !res.Applied {
		t.Fatalf("unexpected drainFirst update result: %+v", res)
	}
	stub.mu.Lock()
	drainingNow := stub.nodes["n1"].IsDraining
	stub.mu.Unlock()
	if !drainingNow {
		t.Fatal("expected node n1 to be draining while daemon restarts")
	}

	// Simulate daemon disconnecting and reconnecting on new version 0.9.0.
	mgr.UnregisterNode("n1", nil)
	time.Sleep(25 * time.Millisecond)
	mgr.RegisterNode("n1")
	mgr.SetDaemonVersion("n1", "0.9.0")

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		stub.mu.Lock()
		stillDraining := stub.nodes["n1"].IsDraining
		stub.mu.Unlock()
		if !stillDraining {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected node n1 to auto-undrain after reconnecting on upgraded version")
}
