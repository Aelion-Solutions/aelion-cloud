package servers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type lifecycleRevertStubDB struct {
	mu            sync.Mutex
	servers       map[string]db.Server
	statusHistory []db.ServerStatus
	syncCalled    int
	nodeRes       map[string]db.GetNodeWithResourcesByIDRow
}

func (d *lifecycleRevertStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "UpdateServerStatusStarting"):
		id := args[0].(string)
		if s, ok := d.servers[id]; ok {
			s.Status = db.ServerStatusSTARTING
			d.servers[id] = s
			d.statusHistory = append(d.statusHistory, db.ServerStatusSTARTING)
		}
	case strings.Contains(sql, "UpdateServerStatusOnly"):
		id := args[0].(string)
		st := args[1].(db.ServerStatus)
		if s, ok := d.servers[id]; ok {
			s.Status = st
			d.servers[id] = s
			d.statusHistory = append(d.statusHistory, st)
		}
	case strings.Contains(sql, "UpdateNodeAllocatedResources"):
		d.syncCalled++
	case strings.Contains(sql, "DeleteServer"):
		id := args[0].(string)
		delete(d.servers, id)
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *lifecycleRevertStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &svcFlowRows{}, nil
}

func (d *lifecycleRevertStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	arg0 := ""
	if len(args) > 0 {
		arg0, _ = args[0].(string)
	}
	switch {
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.servers[arg0]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(s, dest) }}
	case strings.Contains(sql, "GetNodeWithResourcesByID"):
		r, ok := d.nodeRes[arg0]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(r, dest) }}
	case strings.Contains(sql, "UpdateServerRow"):
		id := args[0].(string)
		s := d.servers[id]
		s.Memory = args[4].(int32)
		s.Disk = args[5].(*int64)
		s.Cores = args[6].(*float64)
		d.servers[id] = s
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(s, dest) }}
	case strings.Contains(sql, "UpdateServerVersionRecord"):
		id := args[0].(string)
		s := d.servers[id]
		s.Version = args[1].(string)
		d.servers[id] = s
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(s, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return svcFlowRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 3072
			*dest[1].(*int64) = 12000
			*dest[2].(*float64) = 2
			return nil
		}}
	default:
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type recordingAeroInjector struct {
	mu    sync.Mutex
	calls []string
	err   error
}

func (r *recordingAeroInjector) EnsureRuntimeConfig(_ context.Context, serverID string) error {
	r.mu.Lock()
	r.calls = append(r.calls, serverID)
	err := r.err
	r.mu.Unlock()
	return err
}

func (r *recordingAeroInjector) ProvisionEnvironment(context.Context, string) map[string]string {
	return nil
}

func TestLifecyclePerformActionRevertsStatusOnRPCFailure(t *testing.T) {
	applog.InitTest()
	stub := &lifecycleRevertStubDB{
		servers: map[string]db.Server{
			"s1": {ID: "s1", Name: "Lobby", NodeID: "n-off", Status: db.ServerStatusSTOPPED},
			"s2": {ID: "s2", Name: "Game", NodeID: "n-fail", Status: db.ServerStatusRUNNING},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	errText := "daemon start rejected"
	reg.Register("n-fail", func(ev *servicespb.ControlEvent) error {
		go reg.HandleDaemonEvent("n-fail", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       false,
					Error:         &errText,
				},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n-fail")
	svc := NewLifecycleService(q, mgr, nil, events.NopPublisher{})

	// 1. Node offline -> PerformAction sets STARTING then MUST revert to STOPPED.
	_, _, svcErr := svc.PerformAction(context.Background(), stub.servers["s1"], ActionStart)
	if svcErr == nil || svcErr.Code != "ACTION_NODE_UNAVAILABLE" {
		t.Fatalf("expected ACTION_NODE_UNAVAILABLE, got %+v", svcErr)
	}
	if stub.servers["s1"].Status != db.ServerStatusSTOPPED {
		t.Fatalf("expected status reverted to STOPPED, got %s", stub.servers["s1"].Status)
	}

	// 2. Daemon returns Success=false -> PerformAction sets STOPPING then MUST revert to RUNNING.
	_, _, svcErr = svc.PerformAction(context.Background(), stub.servers["s2"], ActionStop)
	if svcErr == nil || svcErr.Code != "ACTION_FAILED" {
		t.Fatalf("expected ACTION_FAILED, got %+v", svcErr)
	}
	if stub.servers["s2"].Status != db.ServerStatusRUNNING {
		t.Fatalf("expected status reverted to RUNNING, got %s", stub.servers["s2"].Status)
	}
}

func TestUpdateSyncsNodeAllocatedResourcesAndValidatesCapacity(t *testing.T) {
	applog.InitTest()
	disk4 := int64(4096)
	cores1 := 1.0
	stub := &lifecycleRevertStubDB{
		servers: map[string]db.Server{
			"s1": {ID: "s1", Name: "Lobby", NodeID: "n1", Status: db.ServerStatusSTOPPED, Memory: 1024, Disk: &disk4, Cores: &cores1},
		},
		nodeRes: map[string]db.GetNodeWithResourcesByIDRow{
			"n1": {
				ID: "nr1", NodeID: "n1",
				TotalMemoryMb: 4096, AllocatedMemoryMb: 1024,
				TotalDiskMb: 20000, AllocatedDiskMb: 4096,
				TotalCpuCores: 4, AllocatedCpuCores: 1,
			},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(st, mgr, nil, nil, nil, events.NopPublisher{})

	// Exceeding memory capacity is rejected before DB mutation.
	tooBigMem := int32(8192)
	if _, err := svc.Update(context.Background(), "s1", UpdateInput{Memory: &tooBigMem}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("expected RESOURCE_VALIDATION_FAILED for mem, got %+v", err)
	}
	tooBigDisk := int64(50000)
	if _, err := svc.Update(context.Background(), "s1", UpdateInput{Disk: &tooBigDisk}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("expected RESOURCE_VALIDATION_FAILED for disk, got %+v", err)
	}
	tooBigCores := 8.0
	if _, err := svc.Update(context.Background(), "s1", UpdateInput{Cores: &tooBigCores}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("expected RESOURCE_VALIDATION_FAILED for cores, got %+v", err)
	}

	// Valid resource update calls SyncAllocatedResourcesFromServers.
	mem2048 := int32(2048)
	if _, err := svc.Update(context.Background(), "s1", UpdateInput{Memory: &mem2048}); err != nil {
		t.Fatalf("valid Update failed: %+v", err)
	}
	if stub.syncCalled != 1 {
		t.Fatalf("expected SyncAllocatedResourcesFromServers called once, got %d", stub.syncCalled)
	}

	// cleanupFailedCreate removes the row and resyncs node resources.
	svc.cleanupFailedCreate(context.Background(), "s1", "n1")
	if _, ok := stub.servers["s1"]; ok {
		t.Fatal("expected cleanupFailedCreate to delete server row")
	}
	if stub.syncCalled != 2 {
		t.Fatalf("expected cleanupFailedCreate to resync node resources, got %d", stub.syncCalled)
	}
}

func TestChangeVersionPreservesJavaPathEnvAndInjectsAero(t *testing.T) {
	applog.InitTest()
	javaPath := "/opt/jdk-21/bin/java"
	envJSON, _ := json.Marshal(map[string]string{"AERO_ENV": "prod", "CUSTOM_FLAG": "1"})
	stub := &lifecycleRevertStubDB{
		servers: map[string]db.Server{
			"s1": {
				ID: "s1", Name: "Lobby", NodeID: "n1",
				Software: db.ServerSoftwarePAPER, Version: "1.21.1",
				Status: db.ServerStatusSTOPPED, Port: 25565, Memory: 2048,
				JavaPath: &javaPath, Environment: envJSON,
				JvmArgs: []byte(`["-Xms1G"]`), ServerArgs: []byte(`["nogui"]`),
			},
		},
	}
	q := db.New(stub)
	var capturedStart *servicespb.ControlEvent_StartServer
	var startSuccess = true
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		success := true
		if st, ok := ev.GetEvent().(*servicespb.ControlEvent_StartServer); ok {
			capturedStart = st
			success = startSuccess
		}
		resp := &servicespb.ControlResponse{
			CorrelationId: ev.GetCorrelationId(),
			Success:       success,
		}
		if !success {
			msg := "start boom"
			resp.Error = &msg
		}
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	aeroInj := &recordingAeroInjector{}
	cvs := NewChangeVersionService(q, mgr, NopVersionCatalog{}, events.NopPublisher{})
	cvs.SetAero(aeroInj)

	newVer := "1.21.4"
	if _, svcErr := cvs.ChangeServerVersion(context.Background(), "s1", ChangeVersionInput{Version: &newVer, StartAfter: true}); svcErr != nil {
		t.Fatalf("ChangeServerVersion failed: %+v", svcErr)
	}
	if len(aeroInj.calls) != 1 || aeroInj.calls[0] != "s1" {
		t.Fatalf("expected EnsureRuntimeConfig called for s1, got %v", aeroInj.calls)
	}
	if capturedStart == nil || capturedStart.StartServer == nil {
		t.Fatal("expected StartServer control event")
	}
	cfg := capturedStart.StartServer
	if cfg.GetJavaPath() != javaPath {
		t.Fatalf("JavaPath = %q, want %q", cfg.GetJavaPath(), javaPath)
	}
	if cfg.GetEnvironment()["AERO_ENV"] != "prod" || cfg.GetEnvironment()["CUSTOM_FLAG"] != "1" {
		t.Fatalf("Environment dropped: %+v", cfg.GetEnvironment())
	}

	// If start fails after version change, status reverts to STOPPED instead of wedging in STARTING.
	s1 := stub.servers["s1"]
	s1.Status = db.ServerStatusSTOPPED
	stub.servers["s1"] = s1
	startSuccess = false
	aeroInj.err = errors.New("soft aero warning")
	nextVer := "1.21.5"
	if _, svcErr := cvs.ChangeServerVersion(context.Background(), "s1", ChangeVersionInput{Version: &nextVer, StartAfter: true}); svcErr == nil || svcErr.Code != "START_FAILED" {
		t.Fatalf("expected START_FAILED, got %+v", svcErr)
	}
	if stub.servers["s1"].Status != db.ServerStatusSTOPPED {
		t.Fatalf("expected status reverted to STOPPED after failed version-change start, got %s", stub.servers["s1"].Status)
	}
	_ = time.Second
}
