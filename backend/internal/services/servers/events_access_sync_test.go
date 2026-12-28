package servers

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type bigSrvDB struct {
	mu           sync.Mutex
	serversByID  map[string]db.Server
	withGroup    map[string]db.GetServerByIDWithGroupRow
	onNode       map[string]bool
	desiredRows  []db.ListServersForDesiredSyncRow
	parents      []db.ListParentsOfServerRow
	userPerms    map[string]db.GetUserRoleAndPermissionsRow
	serverAccess map[string]db.GetServerAccessContextRow
	groupAccess  map[string]db.GetGroupAccessContextRow
	accessSrvs   []string
	accessGrps   []string
	execCalls    []string
}

func (d *bigSrvDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execCalls = append(d.execCalls, sql)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *bigSrvDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListServersForDesiredSync"):
		return &srvRows{items: toAny(d.desiredRows)}, nil
	case strings.Contains(sql, "ListParentsOfServer"):
		return &srvRows{items: toAny(d.parents)}, nil
	case strings.Contains(sql, "ListAccessibleServerIDs"):
		return &strRows{items: d.accessSrvs}, nil
	case strings.Contains(sql, "ListAccessibleGroupIDs"):
		return &strRows{items: d.accessGrps}, nil
	default:
		return &srvRows{}, nil
	}
}

type strRows struct {
	items []string
	idx   int
}

func (r *strRows) Close()                                       {}
func (r *strRows) Err() error                                   { return nil }
func (r *strRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *strRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *strRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *strRows) Scan(dest ...any) error { *dest[0].(*string) = r.items[r.idx-1]; return nil }
func (r *strRows) Values() ([]any, error) { return nil, nil }
func (r *strRows) RawValues() [][]byte    { return nil }
func (r *strRows) Conn() *pgx.Conn        { return nil }

func (d *bigSrvDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "FindServerIDOnNode"):
		key := args[0].(string) + ":" + args[1].(string)
		if !d.onNode[key] {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { *dest[0].(*string) = args[0].(string); return nil }}
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		row, ok := d.withGroup[strArg]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.serversByID[strArg]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(srv, dest) }}
	case strings.Contains(sql, "UpdateServerVersionRecord"):
		srv := d.serversByID[strArg]
		srv.Version = args[1].(string)
		if jar, ok := args[2].(*string); ok && jar != nil {
			srv.CustomJarUrl = jar
		}
		d.serversByID[strArg] = srv
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(srv, dest) }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		row, ok := d.userPerms[strArg]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(row, dest) }}
	case strings.Contains(sql, "GetServerAccessContext"):
		key := args[0].(string) + ":" + args[1].(string)
		row, ok := d.serverAccess[key]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(row, dest) }}
	case strings.Contains(sql, "GetGroupAccessContext"):
		key := args[0].(string) + ":" + args[1].(string)
		row, ok := d.groupAccess[key]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(row, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return srvRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 0
			*dest[1].(*int64) = 0
			*dest[2].(*float64) = 0
			return nil
		}}
	default:
		return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type spyEventHooks struct {
	syncProxyCalls   int
	syncChildCalls   int
	tplSyncCalls     int
	scalerGroupCalls int
	scalerConnect    int
	cancelPurge      int
	schedPurge       int
	purgeOffline     int
	reconcileTpl     int
	installPlugins   int
	sftpSync         int
	ensureForward    int
	fleetCalls       int
	mu               sync.Mutex
}

func (s *spyEventHooks) SyncProxyBackends(context.Context, string) {
	s.mu.Lock()
	s.syncProxyCalls++
	s.mu.Unlock()
}
func (s *spyEventHooks) SyncProxiesForChild(context.Context, string) {
	s.mu.Lock()
	s.syncChildCalls++
	s.mu.Unlock()
}
func (s *spyEventHooks) HandleTemplateSyncProgress(context.Context, string, string, string, *string) {
	s.mu.Lock()
	s.tplSyncCalls++
	s.mu.Unlock()
}
func (s *spyEventHooks) TriggerOnNodeConnect() { s.mu.Lock(); s.scalerConnect++; s.mu.Unlock() }
func (s *spyEventHooks) TriggerForGroup(string, string) {
	s.mu.Lock()
	s.scalerGroupCalls++
	s.mu.Unlock()
}
func (s *spyEventHooks) ScheduleEphemeralPurge(string) { s.mu.Lock(); s.schedPurge++; s.mu.Unlock() }
func (s *spyEventHooks) CancelEphemeralPurge(string)   { s.mu.Lock(); s.cancelPurge++; s.mu.Unlock() }
func (s *spyEventHooks) PurgeOfflineEphemeral(context.Context, []string) error {
	s.mu.Lock()
	s.purgeOffline++
	s.mu.Unlock()
	return nil
}
func (s *spyEventHooks) ReconcileNodeTemplates(context.Context, string) {
	s.mu.Lock()
	s.reconcileTpl++
	s.mu.Unlock()
}
func (s *spyEventHooks) InstallAllOnDaemon(context.Context, string) error {
	s.mu.Lock()
	s.installPlugins++
	s.mu.Unlock()
	return nil
}
func (s *spyEventHooks) SyncNode(context.Context, string) { s.mu.Lock(); s.sftpSync++; s.mu.Unlock() }
func (s *spyEventHooks) EnsureChildForwarding(context.Context, string) error {
	s.mu.Lock()
	s.ensureForward++
	s.mu.Unlock()
	return nil
}
func (s *spyEventHooks) PushFleetNotify(context.Context, FleetNotifyEvent) {
	s.mu.Lock()
	s.fleetCalls++
	s.mu.Unlock()
}

func TestServerEventsAllHandlers(t *testing.T) {
	applog.InitTest()
	gid := "grp-1"
	stub := &bigSrvDB{
		onNode: map[string]bool{
			"srv-1:n1":   true,
			"proxy-1:n1": true,
			"prov-1:n1":  true,
			"prov-2:n1":  true,
			"rst-1:n1":   true,
		},
		withGroup: map[string]db.GetServerByIDWithGroupRow{
			"srv-1":   {ID: "srv-1", Name: "Game1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, GroupID: &gid},
			"proxy-1": {ID: "proxy-1", Name: "Proxy1", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusSTARTING},
			"prov-1":  {ID: "prov-1", Name: "Prov1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusPROVISIONING, AutoStart: true},
			"prov-2":  {ID: "prov-2", Name: "Prov2", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusPROVISIONING, AutoStart: false},
			"rst-1":   {ID: "rst-1", Name: "Rst1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRESTARTING},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	stats := NewStatsCache()
	con := console.New(q)
	des := NewDesiredSync(q, mgr, nil, nil)
	hooks := &spyEventHooks{}

	ev := NewEvents(q, mgr, stats, nil, con, des, hooks, hooks, nil, events.NopPublisher{})
	ev.SetProxyModeEnsurer(nil)
	ev.SetProxyModeEnsurer(hooks)
	ev.SetTemplateSyncHandler(hooks)
	ev.SetGroupHooks(hooks, hooks, hooks)
	ev.SetTemplateReconciler(hooks)
	ev.SetPluginInstaller(hooks)
	ev.SetSftpSyncer(hooks)

	ctx := context.Background()

	// Heartbeat & status transitions
	ev.OnHeartbeat(ctx, "n1", &types.NodeHeartbeat{NodeId: "n1", RunningServers: []string{"srv-1"}}, time.Now())
	ev.OnServerStatusChanged(ctx, "n1", &types.ServerStatusEvent{ServerId: "srv-1", Status: types.ServerStatus_SERVER_STATUS_UNSPECIFIED})
	ev.OnServerStatusChanged(ctx, "n1", &types.ServerStatusEvent{ServerId: "orphan-1", Status: types.ServerStatus_SERVER_STATUS_RUNNING})
	boot := int64(3200)
	ev.OnServerStatusChanged(ctx, "n1", &types.ServerStatusEvent{ServerId: "proxy-1", Status: types.ServerStatus_SERVER_STATUS_RUNNING, BootDurationMs: &boot})
	ev.OnServerStatusChanged(ctx, "n1", &types.ServerStatusEvent{ServerId: "prov-1", Status: types.ServerStatus_SERVER_STATUS_STOPPING}) // ignored while provisioning
	ev.OnServerStatusChanged(ctx, "n1", &types.ServerStatusEvent{ServerId: "rst-1", Status: types.ServerStatus_SERVER_STATUS_STOPPED})   // mid-restart stays RESTARTING
	reason := "oom"
	ev.OnServerStatusChanged(ctx, "n1", &types.ServerStatusEvent{ServerId: "srv-1", Status: types.ServerStatus_SERVER_STATUS_CRASHED, Reason: &reason})
	ev.OnServerStatusChanged(ctx, "n1", &types.ServerStatusEvent{ServerId: "srv-1", Status: types.ServerStatus_SERVER_STATUS_STARTING})

	// Stats & console
	ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "srv-1", Players: 12})
	ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "orphan-2", Players: 1})
	ev.OnConsoleOutput(ctx, "n1", &types.ConsoleLine{ServerId: "srv-1", Content: "line1"})
	ev.OnConsoleOutputBatch(ctx, "n1", &types.ConsoleHistory{Lines: []*types.ConsoleLine{{ServerId: "srv-1", Content: "line2"}, {ServerId: "orphan-3", Content: "bad"}}})

	// Provision progress: complete (autoStart=true), error (prov-2), orphan
	completeStage := "complete"
	errStage := "error"
	errMsg := "download failed"
	ev.OnProvisionProgress(ctx, "n1", &types.ProvisionProgress{ServerId: "prov-1", Stage: &completeStage, Progress: 120})
	ev.OnProvisionProgress(ctx, "n1", &types.ProvisionProgress{ServerId: "prov-2", Stage: &errStage, Progress: -5, Message: &errMsg})
	ev.OnProvisionProgress(ctx, "n1", &types.ProvisionProgress{ServerId: "orphan-4", Stage: &completeStage, Progress: 100})

	// Template progress, hardware, node lifecycle, connect sync
	ev.OnTemplateSyncProgress(ctx, "n1", &types.TemplateSyncProgress{TemplateId: "tpl-1", Progress: 50})
	ev.OnTemplateApplyProgress(ctx, "n1", &types.TemplateApplyProgress{ServerId: "srv-1", Progress: 75})
	ev.OnHardwareUpdate(ctx, "n1", &types.DetectedHardware{})
	ev.OnNodeConnected("n1")
	ev.OnNodeDisconnected("n1")
	ev.OnNodeUpdated(ctx, "n1")
	ev.OnNodeRegistered("n1", "alpha.example.com")
	ev.OnNodeLocked("n1", "locked", time.Now().Add(time.Minute))
	if err := ev.OnNodeConnectSync(ctx, "n1", []string{"srv-1"}); err != nil {
		t.Fatalf("OnNodeConnectSync: %v", err)
	}

	// Stop pending orphan timer cleanly so no background goroutine leaks
	ev.mu.Lock()
	for _, tm := range ev.orphanSweep {
		tm.Stop()
	}
	ev.mu.Unlock()

	hooks.mu.Lock()
	defer hooks.mu.Unlock()
	if hooks.tplSyncCalls != 1 || hooks.cancelPurge != 1 || hooks.schedPurge != 1 || hooks.installPlugins != 1 || hooks.ensureForward != 1 || hooks.sftpSync != 1 || hooks.reconcileTpl != 1 {
		t.Fatalf("missing hook calls: %+v", hooks)
	}
	if clampProgress(-10) != 0 || clampProgress(150) != 100 || clampProgress(42) != 42 {
		t.Fatal("clampProgress mismatch")
	}
}

func TestAccessServiceAndDesiredSync(t *testing.T) {
	applog.InitTest()
	adminSlug := "admin"
	devSlug := "developer"
	ownerID := "u-owner"
	opLvl := db.ServerAccessLevelOPERATOR
	viewLvl := db.ServerAccessLevelVIEWER

	stub := &bigSrvDB{
		serversByID: map[string]db.Server{
			"srv-1": {ID: "srv-1", NodeID: "n1", OwnerID: &ownerID},
		},
		userPerms: map[string]db.GetUserRoleAndPermissionsRow{
			"u-admin":  {RoleSlug: &adminSlug, Permissions: []byte(`[]`)},
			"u-wild":   {RoleSlug: &devSlug, Permissions: []byte(`["*"]`)},
			"u-member": {RoleSlug: &devSlug, Permissions: []byte(`[]`)},
		},
		serverAccess: map[string]db.GetServerAccessContextRow{
			"u-member:srv-1": {ServerMemberLevel: &opLvl},
			"u-member:srv-2": {},
		},
		groupAccess: map[string]db.GetGroupAccessContextRow{
			"u-member:grp-1": {MemberLevel: &viewLvl},
			"u-member:grp-2": {OwnerID: &ownerID},
		},
		accessSrvs: []string{"srv-1"},
		accessGrps: []string{"grp-1"},
		desiredRows: []db.ListServersForDesiredSyncRow{
			{ID: "srv-up", Name: "Up", Status: db.ServerStatusRUNNING, Port: 25565, Memory: 1024},
			{ID: "srv-stopping", Name: "Stop", Status: db.ServerStatusSTOPPING, Port: 25566, Memory: 1024},
			{ID: "srv-reconcile", Name: "Rec", Status: db.ServerStatusSTOPPED, Port: 25567, Memory: 1024},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	roleSvc := roles.NewStaticService(
		roles.Role{ID: "r1", Slug: "admin", Permissions: []string{"*"}},
		roles.Role{ID: "r2", Slug: "developer", Permissions: []string{"servers.read"}},
	)
	acc := NewAccessService(st, roleSvc)
	resynced := ""
	acc.SetSftpResync(func(_ context.Context, nodeID string) { resynced = nodeID })
	ctx := context.Background()

	// IsAdmin, EffectiveLevel, CanAccessServer, AccessibleServerIDs, AccessibleGroupIDs
	if ok, _ := acc.IsAdmin(ctx, "u-admin"); !ok {
		t.Fatal("u-admin should be admin")
	}
	if ok, _ := acc.IsAdmin(ctx, "u-wild"); !ok {
		t.Fatal("u-wild with * should be admin")
	}
	if ok, _ := acc.IsAdmin(ctx, "u-member"); ok {
		t.Fatal("u-member should not be admin")
	}
	if lvl, ok, _ := acc.EffectiveLevel(ctx, "u-admin", "srv-1"); !ok || lvl != AccessOwner {
		t.Fatalf("admin EffectiveLevel: %v %v", lvl, ok)
	}
	if lvl, ok, _ := acc.EffectiveLevel(ctx, "u-member", "srv-1"); !ok || lvl != AccessOperator {
		t.Fatalf("member EffectiveLevel: %v %v", lvl, ok)
	}
	if _, ok, _ := acc.EffectiveLevel(ctx, "u-member", "srv-2"); ok {
		t.Fatal("no-grant should return ok=false")
	}
	if ok, _ := acc.CanAccessServer(ctx, "u-member", "srv-1", AccessOperator); !ok {
		t.Fatal("operator should meet operator")
	}
	if ok, _ := acc.CanAccessServer(ctx, "u-member", "srv-1", AccessOwner); ok {
		t.Fatal("operator should not meet owner")
	}
	if all, _, _ := acc.AccessibleServerIDs(ctx, "u-admin", AccessViewer); !all {
		t.Fatal("admin AccessibleServerIDs should be all=true")
	}
	if all, ids, _ := acc.AccessibleServerIDs(ctx, "u-member", AccessViewer); all || len(ids) != 1 {
		t.Fatalf("member AccessibleServerIDs: all=%v ids=%v", all, ids)
	}
	if all, ids, _ := acc.AccessibleGroupIDs(ctx, "u-member", AccessViewer); all || len(ids) != 1 {
		t.Fatalf("member AccessibleGroupIDs: all=%v ids=%v", all, ids)
	}

	// Mutations & CanAccessGroup
	if err := acc.EnsureServerOwner(ctx, "srv-1", ownerID); err != nil {
		t.Fatalf("EnsureServerOwner: %v", err)
	}
	if err := acc.UpsertServerMember(ctx, "srv-1", "u-member", AccessOperator); err != nil || resynced != "n1" {
		t.Fatalf("UpsertServerMember: err=%v resynced=%q", err, resynced)
	}
	if err := acc.RemoveServerMember(ctx, "srv-1", ownerID); err == nil || err.Code != "OWNER_REQUIRED" {
		t.Fatalf("remove owner should fail: %+v", err)
	}
	if err := acc.RemoveServerMember(ctx, "srv-1", "u-member"); err != nil {
		t.Fatalf("RemoveServerMember: %+v", err)
	}
	if ok, _ := acc.CanAccessGroup(ctx, "u-member", "grp-1", AccessViewer); !ok {
		t.Fatal("group viewer should pass viewer")
	}
	if ok, _ := acc.CanAccessGroup(ctx, "u-member", "grp-1", AccessOperator); ok {
		t.Fatal("group viewer should fail operator")
	}
	if err := acc.EnsureGroupOwner(ctx, "grp-1", ownerID); err != nil {
		t.Fatalf("EnsureGroupOwner: %v", err)
	}
	if err := acc.UpsertGroupMember(ctx, "grp-1", "u-member", AccessOperator); err != nil {
		t.Fatalf("UpsertGroupMember: %v", err)
	}

	// DesiredSync end-to-end
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := []byte(`{"foundServerIds":["orph-1"],"removedServerIds":["orph-1"],"failed":[]}`)
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: payload},
			},
		})
		return nil
	}, func() {})

	ds := NewDesiredSync(q, mgr, nil, nil)
	syncRes, err := ds.SyncOnNodeConnect(ctx, "n1", []string{"srv-reconcile", "orph-1"})
	if err != nil || syncRes.Autostarted != 1 || syncRes.Orphaned != 1 || syncRes.OrphanDirsRemoved != 1 {
		t.Fatalf("SyncOnNodeConnect: %+v err=%v", syncRes, err)
	}
	cleanRes := ds.CleanupNodeOrphans(ctx, "n1", true)
	if !cleanRes.Success || len(cleanRes.Removed) != 1 {
		t.Fatalf("CleanupNodeOrphans: %+v", cleanRes)
	}
	if removed := ds.SweepOrphanedServers(ctx, "n1", []string{"orph-1"}); removed != 1 {
		t.Fatalf("SweepOrphanedServers = %d, want 1", removed)
	}
	ds.setError("srv-1", "failed start")
}

type fakeCatalog struct {
	versions []string
	err      error
}

func (f fakeCatalog) Versions(context.Context, string) ([]string, error) { return f.versions, f.err }

func TestChangeVersionProxyModeAndProvisioner(t *testing.T) {
	applog.InitTest()
	gid := "grp-1"
	gname := "LobbyGroup"
	stub := &bigSrvDB{
		serversByID: map[string]db.Server{
			"srv-paper":  {ID: "srv-paper", Name: "Paper1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Version: "1.21.1", Status: db.ServerStatusSTOPPED, ManagementType: db.ServerManagementTypeSTANDALONE, GroupID: &gid},
			"srv-group":  {ID: "srv-group", Name: "GrpSrv", NodeID: "n1", Software: db.ServerSoftwarePAPER, Version: "1.21.1", ManagementType: db.ServerManagementTypeGROUP},
			"srv-custom": {ID: "srv-custom", Name: "Custom", NodeID: "n1", Software: db.ServerSoftwareCUSTOM, Version: "1.0", Status: db.ServerStatusSTOPPED, ManagementType: db.ServerManagementTypeSTANDALONE},
			"proxy-vel":  {ID: "proxy-vel", Name: "Vel", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING},
			"proxy-bng":  {ID: "proxy-bng", Name: "Bng", NodeID: "n1", Software: db.ServerSoftwareBUNGEECORD, Status: db.ServerStatusRUNNING},
		},
		withGroup: map[string]db.GetServerByIDWithGroupRow{
			"srv-paper": {ID: "srv-paper", GroupName: &gname},
		},
		parents: []db.ListParentsOfServerRow{{ParentID: "proxy-vel", ChildID: "srv-paper"}},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := []byte(`{}`)
		switch ev.GetEvent().(type) {
		case *services.ControlEvent_EnsureVelocityForwarding:
			payload = []byte(`{"secret":"vel-secret-123"}`)
		case *services.ControlEvent_ReadFile:
			payload = []byte(`{"content":"online-mode=true\n","encoding":"utf-8"}`)
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: payload},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now()})

	ctx := context.Background()

	// ChangeVersionService
	cvs := NewChangeVersionService(q, mgr, fakeCatalog{versions: []string{"1.21.1", "1.21.4"}}, nil)
	vSame := "1.21.1"
	vNew := "1.21.4"
	vUnknown := "1.99.9"
	vBad := "bad version!"
	privURL := "http://127.0.0.1/bad.jar"
	pubURL := "https://example.com/custom.jar"

	if _, err := cvs.ChangeServerVersion(ctx, "missing", ChangeVersionInput{Version: &vNew}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing server: %+v", err)
	}
	if _, err := cvs.ChangeServerVersion(ctx, "srv-group", ChangeVersionInput{Version: &vNew}); err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("group server: %+v", err)
	}
	if _, err := cvs.ChangeServerVersion(ctx, "srv-custom", ChangeVersionInput{CustomJarURL: &privURL}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("private URL: %+v", err)
	}
	if _, err := cvs.ChangeServerVersion(ctx, "srv-custom", ChangeVersionInput{}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("missing custom jar: %+v", err)
	}
	if _, err := cvs.ChangeServerVersion(ctx, "srv-paper", ChangeVersionInput{Version: &vBad}); err == nil || err.Code != "INVALID_VERSION" {
		t.Fatalf("bad version format: %+v", err)
	}
	if _, err := cvs.ChangeServerVersion(ctx, "srv-paper", ChangeVersionInput{Version: &vUnknown}); err == nil || err.Code != "INVALID_VERSION" {
		t.Fatalf("unknown version: %+v", err)
	}
	if _, err := cvs.ChangeServerVersion(ctx, "srv-paper", ChangeVersionInput{Version: &vSame}); err == nil || err.Code != "NO_CHANGE" {
		t.Fatalf("same version: %+v", err)
	}
	// Valid version change with StartAfter=true
	if resp, err := cvs.ChangeServerVersion(ctx, "srv-paper", ChangeVersionInput{Version: &vNew, StartAfter: true}); err != nil || resp.Version != "1.21.4" {
		t.Fatalf("ChangeServerVersion paper: %+v err=%+v", resp, err)
	}
	// Custom jar change
	if resp, err := cvs.ChangeServerVersion(ctx, "srv-custom", ChangeVersionInput{CustomJarURL: &pubURL}); err != nil || resp.Version != "1.0" {
		t.Fatalf("ChangeServerVersion custom: %+v err=%+v", resp, err)
	}
	// Soft fallback when catalog unavailable
	cvsFallback := NewChangeVersionService(q, mgr, nil, nil)
	vBogus := "0.0.0-nope"
	if _, err := cvsFallback.ChangeServerVersion(ctx, "srv-paper", ChangeVersionInput{Version: &vBogus}); err == nil || err.Code != "INVALID_VERSION" {
		t.Fatalf("fallback bogus: %+v", err)
	}

	// ProxyModeService
	pms := NewProxyModeService(q, mgr, nil)
	if opts, err := pms.ResolveProxyForwardingOptions(ctx, "proxy-bng"); err != nil || !opts.LegacyBungee {
		t.Fatalf("bungee opts: %+v err=%v", opts, err)
	}
	if opts, ok, err := pms.ResolveForChild(ctx, "srv-paper"); err != nil || !ok || opts.ForwardingSecret != "vel-secret-123" {
		t.Fatalf("ResolveForChild: %+v ok=%v err=%v", opts, ok, err)
	}
	if err := pms.EnsureChildForwarding(ctx, "srv-paper"); err != nil {
		t.Fatalf("EnsureChildForwarding: %v", err)
	}
	if err := pms.Disable(ctx, "srv-paper"); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if !isMissingProxyConfigFiles(errors.New("server.properties not found")) || isMissingProxyConfigFiles(nil) {
		t.Fatal("isMissingProxyConfigFiles mismatch")
	}

	// DaemonProvisioner + Noop types
	_ = (NoopProvisioner{}).StartProvision(ctx, "s", nil)
	_ = (NopPluginInstaller{}).InstallAllOnDaemon(ctx, "s")
	_ = (NopAeroInjector{}).ProvisionEnvironment(ctx, "s")
	_ = (NopAeroInjector{}).EnsureRuntimeConfig(ctx, "s")
	_, _, _ = (NopChildProxyForwardingResolver{}).ResolveForChild(ctx, "s")

	prov := NewDaemonProvisioner(q, mgr, nil, pms)
	seed := "tpl-seed"
	if err := prov.StartProvision(ctx, "missing", nil); err != nil {
		t.Fatalf("missing server should no-op: %v", err)
	}
	if err := prov.StartProvision(ctx, "srv-paper", &seed); err != nil {
		t.Fatalf("StartProvision accepted: %v", err)
	}
	// Daemon rejects provision -> rollback
	reg.Register("n1", func(ev *services.ControlEvent) error {
		msg := "no space"
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: false, Error: &msg},
			},
		})
		return nil
	}, func() {})
	if err := prov.StartProvision(ctx, "srv-paper", nil); err == nil {
		t.Fatalf("expected StartProvision to return error on daemon rejection")
	}
}
