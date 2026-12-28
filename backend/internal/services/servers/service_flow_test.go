package servers

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func scanSvcFlowStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type svcFlowRow struct{ scan func(...any) error }

func (r svcFlowRow) Scan(dest ...any) error { return r.scan(dest...) }

type svcFlowRows struct {
	items []any
	idx   int
}

func (r *svcFlowRows) Close()                                       {}
func (r *svcFlowRows) Err() error                                   { return nil }
func (r *svcFlowRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *svcFlowRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *svcFlowRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *svcFlowRows) Scan(dest ...any) error {
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(r.items[r.idx-1]))
		return nil
	}
	return scanSvcFlowStruct(r.items[r.idx-1], dest)
}
func (r *svcFlowRows) Values() ([]any, error) { return nil, nil }
func (r *svcFlowRows) RawValues() [][]byte    { return nil }
func (r *svcFlowRows) Conn() *pgx.Conn        { return nil }

type svcFlowStubDB struct {
	servers      map[string]db.Server
	withGroup    map[string]db.GetServerByIDWithGroupRow
	nodeWithRes  map[string]db.GetNodeWithResourcesByIDRow
	nodeListRes  []db.NodeResource
	templates    map[string]db.GetTemplateDefaultsByIDRow
	settingsRows []db.SystemSetting
	members      []db.ListServerMembersWithUserRow
	proxyLinks   []db.ListParentsOfServerRow
	nameConflict bool
	portConflict bool
	failMembers  bool
	failList     bool
	failDelete   bool
	deletedIDs   []string
}

func (d *svcFlowStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "DeleteServer") {
		if d.failDelete {
			return pgconn.CommandTag{}, errors.New("delete err")
		}
		id := args[0].(string)
		d.deletedIDs = append(d.deletedIDs, id)
		delete(d.servers, id)
	}
	return pgconn.CommandTag{}, nil
}

func (d *svcFlowStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListServers"):
		if d.failList {
			return nil, errors.New("list err")
		}
		var items []any
		for _, s := range d.servers {
			items = append(items, s)
		}
		return &svcFlowRows{items: items}, nil
	case strings.Contains(sql, "ListSettingsByCategory"):
		items := make([]any, len(d.settingsRows))
		for i, r := range d.settingsRows {
			items[i] = r
		}
		return &svcFlowRows{items: items}, nil
	case strings.Contains(sql, "ListNodesWithResourcesByIDs"):
		items := make([]any, len(d.nodeListRes))
		for i, r := range d.nodeListRes {
			items[i] = r
		}
		return &svcFlowRows{items: items}, nil
	case strings.Contains(sql, "ListParentsOfServer"):
		var items []any
		for _, l := range d.proxyLinks {
			if _, ok := d.servers[l.ChildID]; ok && l.ChildID == args[0] {
				items = append(items, l)
			}
		}
		return &svcFlowRows{items: items}, nil
	case strings.Contains(sql, "ListServerMembersWithUser"):
		if d.failMembers {
			return nil, errors.New("members err")
		}
		items := make([]any, len(d.members))
		for i, m := range d.members {
			items[i] = m
		}
		return &svcFlowRows{items: items}, nil
	default:
		return &svcFlowRows{}, nil
	}
}

func (d *svcFlowStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		row, ok := d.withGroup[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.servers[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(s, dest) }}
	case strings.Contains(sql, "GetTemplateDefaultsByID"):
		row, ok := d.templates[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(row, dest) }}
	case strings.Contains(sql, "FindServerIDByName"):
		if d.nameConflict {
			return svcFlowRow{scan: func(dest ...any) error { *dest[0].(*string) = "dup"; return nil }}
		}
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetNodeWithResourcesByID"):
		row, ok := d.nodeWithRes[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(row, dest) }}
	case strings.Contains(sql, "FindServerPortConflictOnNode"):
		if d.portConflict {
			return svcFlowRow{scan: func(dest ...any) error { *dest[0].(*string) = "other"; return nil }}
		}
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "UpdateServerRow"):
		id := args[0].(string)
		s := d.servers[id]
		s.Name = args[1].(string)
		s.ProxyMode = args[3].(bool)
		s.Memory = args[4].(int32)
		s.MaxPlayers = args[7].(int32)
		d.servers[id] = s
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(s, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return svcFlowRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 0
			*dest[1].(*int64) = 0
			*dest[2].(*float64) = 0
			return nil
		}}
	default:
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestComputeNodeCapacityAndPureHelpers(t *testing.T) {
	maxMem := int32(4096)
	maxDisk := int64(20000)
	maxCores := 4.0
	cap1 := computeNodeCapacity(db.GetNodeWithResourcesByIDRow{
		TotalMemoryMb: 8192, ReservedMemoryMb: 1024, AllocatedMemoryMb: 1024, MaxAllocatableMemoryMb: &maxMem,
		TotalDiskMb: 50000, ReservedDiskMb: 5000, AllocatedDiskMb: 5000, MaxAllocatableDiskMb: &maxDisk,
		TotalCpuCores: 8, ReservedCpuCores: 1, AllocatedCpuCores: 1.5, MaxAllocatableCpuCores: &maxCores,
	})
	if cap1.availableMemory != 3072 || cap1.availableDisk != 15000 || cap1.availableCores != 2.5 {
		t.Fatalf("cap1 = %+v", cap1)
	}
	capOver := computeNodeCapacity(db.GetNodeWithResourcesByIDRow{
		TotalMemoryMb: 1024, AllocatedMemoryMb: 2048, AllowMemoryOverallocation: true,
		TotalDiskMb: 1000, AllocatedDiskMb: 5000,
		TotalCpuCores: 2, AllocatedCpuCores: 4, AllowCpuOverallocation: true,
	})
	if !math.IsInf(capOver.availableMemory, 1) || !math.IsInf(capOver.availableCores, 1) || capOver.availableDisk != 0 {
		t.Fatalf("capOver = %+v", capOver)
	}

	if got := softwareDbListForType(types.ServerType_SERVER_TYPE_PROXY); len(got) != 2 {
		t.Fatalf("proxy list = %v", got)
	}
	if got := softwareDbListForType(types.ServerType_SERVER_TYPE_JAVA); len(got) != 6 {
		t.Fatalf("java list = %v", got)
	}
	if got := softwareDbListForType(types.ServerType_SERVER_TYPE_LOBBY); len(got) != 0 {
		t.Fatalf("lobby list = %v", got)
	}

	tplID := "tpl-1"
	rev := int32(3)
	if id, r := persistTemplateAssignment(db.ServerManagementTypeSTANDALONE, &tplID, &rev); id != nil || r != nil {
		t.Fatal("standalone should clear template assignment")
	}
	if id, r := persistTemplateAssignment(db.ServerManagementTypeGROUP, &tplID, &rev); id == nil || *r != 3 {
		t.Fatal("group should keep template assignment")
	}
}

func TestServerServiceListDefaultsResolveCreateUpdateDelete(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	stub := &svcFlowStubDB{
		servers: map[string]db.Server{
			"s1": {ID: "s1", Name: "Lobby-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusSTOPPED, Memory: 2048, MaxPlayers: 20},
			"s2": {ID: "s2", Name: "Game-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, Memory: 2048, MaxPlayers: 20},
		},
		withGroup: map[string]db.GetServerByIDWithGroupRow{
			"s1": {ID: "s1", Name: "Lobby-1", NodeID: "n1"},
		},
		nodeWithRes: map[string]db.GetNodeWithResourcesByIDRow{
			"n1": {
				ID: "r1", NodeID: "n1",
				TotalCpuCores: 4, TotalMemoryMb: 4096, TotalDiskMb: 20000,
				PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte(`[25570]`),
			},
			"n-drain": {ID: "r2", NodeID: "n-drain", IsDraining: true},
		},
		templates: map[string]db.GetTemplateDefaultsByIDRow{
			"tpl-1": {Revision: 4, DefaultRam: 2048, DefaultDisk: 8192, DefaultCores: 2},
		},
		settingsRows: []db.SystemSetting{
			{Key: "servers.maxMemory", Value: "8192", Type: "number", Category: "servers"},
			{Key: "servers.defaultJavaPath", Value: "/usr/bin/java", Type: "string", Category: "servers"},
			{Key: "servers.softwareStartingResources", Value: `{"paper":{"memory":2048,"disk":10240,"cores":2}}`, Type: "json", Category: "servers"},
		},
		members: []db.ListServerMembersWithUserRow{
			{ID: "m1", ServerID: "s1", UserID: "u1", Level: db.ServerAccessLevelOPERATOR, Username: "alice", Email: "alice@example.com", CreatedAt: now, UpdatedAt: now},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	setSvc := settings.NewService(st, &config.Config{})
	svc := NewService(st, mgr, setSvc, nil, nil, events.NopPublisher{})
	svc.SetTemplateSyncer(nil)
	resyncedNode := ""
	svc.SetSftpResync(func(_ context.Context, nodeID string) { resyncedNode = nodeID })
	svc.PublishCreated("s1")
	_ = svc.StartProvision(context.Background(), "s1")

	ctx := context.Background()

	// List with filters + error
	gID, nID, stFilter, typFilter := "g1", "n1", "stopped", "java"
	list, err := svc.List(ctx, ListFilter{GroupID: &gID, NodeID: &nID, Status: &stFilter, Type: &typFilter}, []string{"s1"}, false)
	if err != nil || len(list) != 2 {
		t.Fatalf("List: %+v err=%v", list, err)
	}
	stub.failList = true
	if _, err := svc.List(ctx, ListFilter{}, nil, true); err == nil {
		t.Fatal("expected list error")
	}
	stub.failList = false

	// GetByIDWithGroup
	if got, svcErr := svc.GetByIDWithGroup(ctx, "s1"); svcErr != nil || got.ID != "s1" {
		t.Fatalf("GetByIDWithGroup: %+v err=%+v", got, svcErr)
	}
	if _, svcErr := svc.GetByIDWithGroup(ctx, "missing"); svcErr == nil || svcErr.Code != "NOT_FOUND" {
		t.Fatalf("GetByIDWithGroup missing: %+v", svcErr)
	}

	// Defaults
	defs, err := svc.Defaults(ctx)
	if err != nil || defs["softwareStartingResources"] == nil {
		t.Fatalf("Defaults: %+v err=%v", defs, err)
	}

	// resolveCreateInput branches
	strPtr := func(s string) *string { return &s }
	int32Ptr := func(v int32) *int32 { return &v }
	int64Ptr := func(v int64) *int64 { return &v }
	f64Ptr := func(v float64) *float64 { return &v }
	boolPtr := func(v bool) *bool { return &v }

	if _, err := svc.resolveCreateInput(ctx, CreateInput{Name: "x", TemplateID: strPtr("missing")}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing template: %+v", err)
	}
	if _, err := svc.resolveCreateInput(ctx, CreateInput{Name: "x", Memory: int32Ptr(256)}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("low memory: %+v", err)
	}
	if _, err := svc.resolveCreateInput(ctx, CreateInput{Name: "x", Memory: int32Ptr(32768)}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("high memory: %+v", err)
	}
	if _, err := svc.resolveCreateInput(ctx, CreateInput{Name: "x", Software: strPtr("custom")}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("custom missing url: %+v", err)
	}
	if _, err := svc.resolveCreateInput(ctx, CreateInput{Name: "x", Software: strPtr("custom"), CustomJarURL: strPtr("ftp://example.com/a.jar")}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("custom bad scheme: %+v", err)
	}
	if _, err := svc.resolveCreateInput(ctx, CreateInput{Name: "x", Software: strPtr("custom"), CustomJarURL: strPtr("http://127.0.0.1/a.jar")}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("custom private ip: %+v", err)
	}
	if _, err := svc.resolveCreateInput(ctx, CreateInput{Name: "x", Software: strPtr("paper"), CustomJarURL: strPtr("http://127.0.0.1/a.jar")}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("non-custom private ip: %+v", err)
	}
	resOK, svcErr := svc.resolveCreateInput(ctx, CreateInput{
		Name: "  Proxy-1 ", Type: strPtr("proxy"), TemplateID: strPtr("tpl-1"),
		ManagementType: strPtr("GROUP"), ProxyMode: boolPtr(true),
		Memory: int32Ptr(1024), Disk: int64Ptr(4096), Cores: f64Ptr(1),
		MaxPlayers: int32Ptr(100), AutoStart: boolPtr(true), AutoStartOnBoot: boolPtr(true),
		RestartOnCrash: boolPtr(true), MaxRestarts: int32Ptr(5), JavaPath: strPtr("/opt/java"),
	})
	if svcErr != nil || resOK.name != "Proxy-1" || resOK.javaPath != "/opt/java" || *resOK.templateRev != 4 {
		t.Fatalf("resolveCreateInput happy: %+v err=%+v", resOK, svcErr)
	}

	// Create pre-tx validation & node/port selection paths
	if _, err := svc.Create(ctx, CreateInput{Name: "  "}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty name: %+v", err)
	}
	stub.nameConflict = true
	if _, err := svc.Create(ctx, CreateInput{Name: "Dup"}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("name conflict: %+v", err)
	}
	stub.nameConflict = false
	if _, err := svc.Create(ctx, CreateInput{Name: "AutoNoNodes"}); err == nil || err.Code != "NODE_OFFLINE" {
		t.Fatalf("auto no nodes: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "MissingNode", NodeID: strPtr("nope")}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing node: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "OfflineNode", NodeID: strPtr("n1")}); err == nil || err.Code != "NODE_OFFLINE" {
		t.Fatalf("offline node: %+v", err)
	}
	reg.Register("n-drain", func(*servicespb.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("n-drain")
	if _, err := svc.Create(ctx, CreateInput{Name: "DrainNode", NodeID: strPtr("n-drain")}); err == nil || err.Code != "NODE_DRAINING" {
		t.Fatalf("draining node: %+v", err)
	}

	var deleteRespOK bool
	registerN1 := func() {
		reg.Register("n1", func(ev *servicespb.ControlEvent) error {
			errMsg := "disk busy"
			resp := &servicespb.ControlResponse{
				CorrelationId: ev.GetCorrelationId(),
				Success:       deleteRespOK,
			}
			if !deleteRespOK {
				resp.Error = &errMsg
			}
			go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
				Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
			})
			return nil
		}, func() {})
	}
	registerN1()
	mgr.RegisterNode("n1")
	snap := &heartbeats.Snapshot{Timestamp: now, RunningServers: []string{"s2"}}
	mgr.UpdateHeartbeat("n1", snap)
	mgr.UpdateHeartbeat("n1", snap)
	if _, err := svc.Create(ctx, CreateInput{Name: "TooBigMem", NodeID: strPtr("n1"), Memory: int32Ptr(8192)}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("insufficient mem: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "TooBigDisk", NodeID: strPtr("n1"), Memory: int32Ptr(1024), Disk: int64Ptr(999999)}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("insufficient disk: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "TooBigCores", NodeID: strPtr("n1"), Memory: int32Ptr(1024), Cores: f64Ptr(16)}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("insufficient cores: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "BadPortRange", NodeID: strPtr("n1"), Memory: int32Ptr(1024), Port: int32Ptr(30000)}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("port range: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "ReservedPort", NodeID: strPtr("n1"), Memory: int32Ptr(1024), Port: int32Ptr(25570)}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("reserved port: %+v", err)
	}
	stub.portConflict = true
	if _, err := svc.Create(ctx, CreateInput{Name: "ConflictPort", NodeID: strPtr("n1"), Memory: int32Ptr(1024), Port: int32Ptr(25565)}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("conflict port: %+v", err)
	}
	stub.portConflict = false

	// Update: not found, group assign removed, no updates, full update with name change -> resyncSftp
	if _, err := svc.Update(ctx, "missing", UpdateInput{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Update missing: %+v", err)
	}
	if _, err := svc.Update(ctx, "s1", UpdateInput{GroupIDSet: true}); err == nil || err.Code != "GROUP_ASSIGN_REMOVED" {
		t.Fatalf("Update group assign: %+v", err)
	}
	if _, err := svc.Update(ctx, "s1", UpdateInput{}); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("Update no updates: %+v", err)
	}
	upd, svcErr := svc.Update(ctx, "s1", UpdateInput{
		Name: strPtr("Lobby-Renamed"), ProxyMode: boolPtr(true), Memory: int32Ptr(3072),
		Disk: int64Ptr(12000), Cores: f64Ptr(2), MaxPlayers: int32Ptr(50),
		AutoStart: boolPtr(true), AutoStartOnBoot: boolPtr(true), RestartOnCrash: boolPtr(true),
		MaxRestarts: int32Ptr(4), JvmArgs: []string{"-XX:+UseG1GC"}, ServerArgs: []string{"nogui"},
		Environment: map[string]string{"A": "B"},
	})
	if svcErr != nil || upd.Name != "Lobby-Renamed" || resyncedNode != "n1" {
		t.Fatalf("Update happy: %+v err=%+v resync=%q", upd, svcErr, resyncedNode)
	}

	// Delete: missing, running without force, unreachable node, daemon error, daemon ok, force delete running
	if err := svc.Delete(ctx, "missing", false); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Delete missing: %+v", err)
	}
	if err := svc.Delete(ctx, "s2", false); err == nil || err.Code != "SERVER_RUNNING" {
		t.Fatalf("Delete running: %+v", err)
	}
	// s1 is stopped, node n1 disconnected from RPC registry -> DELETE_NODE_UNAVAILABLE
	reg.Unregister("n1", nil)
	if err := svc.Delete(ctx, "s1", false); err == nil || err.Code != "DELETE_NODE_UNAVAILABLE" {
		t.Fatalf("Delete unreachable: %+v", err)
	}
	// Re-register daemon responder: first error, then success
	registerN1()
	if err := svc.Delete(ctx, "s1", false); err == nil || err.Code != "DELETE_NODE_ERROR" {
		t.Fatalf("Delete daemon error: %+v", err)
	}
	deleteRespOK = true
	resyncedNode = ""
	if err := svc.Delete(ctx, "s1", false); err != nil || resyncedNode != "n1" {
		t.Fatalf("Delete happy: err=%+v resync=%q", err, resyncedNode)
	}
	// Force delete running server s2
	if err := svc.Delete(ctx, "s2", true); err != nil {
		t.Fatalf("Force delete s2: %+v", err)
	}

	// ListMembers happy & error
	members, err := svc.ListMembers(ctx, "s1")
	if err != nil || len(members) != 1 || members[0].Username != "alice" {
		t.Fatalf("ListMembers: %+v err=%v", members, err)
	}
	stub.failMembers = true
	if _, err := svc.ListMembers(ctx, "s1"); err == nil {
		t.Fatal("expected ListMembers error")
	}
}
