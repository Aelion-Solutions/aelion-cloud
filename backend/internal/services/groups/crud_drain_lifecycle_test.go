package groups

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type grpRows struct {
	items []any
	idx   int
}

func (r *grpRows) Close()                                       {}
func (r *grpRows) Err() error                                   { return nil }
func (r *grpRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *grpRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *grpRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *grpRows) Scan(dest ...any) error {
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(r.items[r.idx-1]))
		return nil
	}
	return scanGroupStruct(r.items[r.idx-1], dest)
}
func (r *grpRows) Values() ([]any, error) { return nil, nil }
func (r *grpRows) RawValues() [][]byte    { return nil }
func (r *grpRows) Conn() *pgx.Conn        { return nil }

type grpCrudDB struct {
	groupsByID   map[string]db.GetServerGroupByIDRow
	listGroups   []db.ListServerGroupsRow
	summaries    []db.ListGroupServerSummariesRow
	templates    map[string]db.Template
	nameConflict bool
	serverCount  int64
	staticCount  int64
	serverIDs    []string
	scalerRows   []db.ListGroupServersForScalerRow
}

func (d *grpCrudDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "UpdateServerGroupScaling") && len(args) >= 2 {
		id := args[0].(string)
		if g, ok := d.groupsByID[id]; ok {
			g.Scaling = args[1].([]byte)
			d.groupsByID[id] = g
		}
	}
	if strings.Contains(sql, "DeleteServerGroup") && len(args) >= 1 {
		delete(d.groupsByID, args[0].(string))
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *grpCrudDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListServerGroups"):
		return &grpRows{items: toAny(d.listGroups)}, nil
	case strings.Contains(sql, "ListGroupServerSummaries"):
		return &grpRows{items: toAny(d.summaries)}, nil
	case strings.Contains(sql, "ListServerIDsInGroup"):
		return &grpRows{items: toAny(d.serverIDs)}, nil
	case strings.Contains(sql, "ListGroupServersForScaler"):
		return &grpRows{items: toAny(d.scalerRows)}, nil
	default:
		return &grpRows{}, nil
	}
}

func (d *grpCrudDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		switch v := args[0].(type) {
		case string:
			strArg = v
		case *string:
			if v != nil {
				strArg = *v
			}
		}
	}
	switch {
	case strings.Contains(sql, "GetServerGroupByID"):
		g, ok := d.groupsByID[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(g, dest) }}
	case strings.Contains(sql, "GetServerGroupForDrain"):
		g, ok := d.groupsByID[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		row := db.GetServerGroupForDrainRow{
			ID: g.ID, Name: g.Name, Status: g.Status, Scaling: g.Scaling, TemplateDeploy: g.TemplateDeploy,
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
	case strings.Contains(sql, "GetServerGroupScaling"):
		g, ok := d.groupsByID[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { *dest[0].(*[]byte) = g.Scaling; return nil }}
	case strings.Contains(sql, "FindServerGroupIDByName"):
		if !d.nameConflict {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { *dest[0].(*string) = "dup-id"; return nil }}
	case strings.Contains(sql, "GetTemplateByID"):
		t, ok := d.templates[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(t, dest) }}
	case strings.Contains(sql, "InsertServerGroup"):
		row := db.ServerGroup{
			ID: args[0].(string), Name: args[1].(string), Description: args[2].(*string),
			Type: args[3].(db.ServerType), TemplateID: args[4].(string), TemplateDeploy: args[5].([]byte),
			Scaling: args[6].([]byte), ServerConfig: args[7].([]byte), NodeSelector: args[8].([]byte),
			PlayerDistribution: args[9].(db.PlayerDistributionStrategy), StaticTemplatePolicy: args[10].(db.StaticTemplatePolicy),
			Status: args[11].(db.GroupStatus), CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		d.groupsByID[row.ID] = db.GetServerGroupByIDRow{
			ID: row.ID, Name: row.Name, Description: row.Description, Type: row.Type,
			TemplateID: row.TemplateID, TemplateDeploy: row.TemplateDeploy, Scaling: row.Scaling,
			ServerConfig: row.ServerConfig, NodeSelector: row.NodeSelector,
			PlayerDistribution: row.PlayerDistribution, StaticTemplatePolicy: row.StaticTemplatePolicy,
			Status: row.Status, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
	case strings.Contains(sql, "UpdateServerGroupFields"):
		var id string
		for _, a := range args {
			if s, ok := a.(string); ok {
				if _, exists := d.groupsByID[s]; exists {
					id = s
					break
				}
			}
		}
		g := d.groupsByID[id]
		row := db.ServerGroup{ID: g.ID, Name: g.Name, Type: g.Type, TemplateID: g.TemplateID, Scaling: g.Scaling, ServerConfig: g.ServerConfig, Status: g.Status}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
	case strings.Contains(sql, "CountServersInGroup"):
		return provStubRow{scan: func(dest ...any) error { *dest[0].(*int64) = d.serverCount; return nil }}
	case strings.Contains(sql, "CountStaticGroupMembers"):
		return provStubRow{scan: func(dest ...any) error { *dest[0].(*int64) = d.staticCount; return nil }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		slug := "admin"
		row := db.GetUserRoleAndPermissionsRow{RoleSlug: &slug, Permissions: []byte(`["*"]`)}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
	default:
		return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestGroupsCRUDCapacityDrainMembershipAndLifecycle(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	stub := &grpCrudDB{
		groupsByID: map[string]db.GetServerGroupByIDRow{},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "Lobby", Revision: 2},
		},
		listGroups: []db.ListServerGroupsRow{
			{ID: "g-list", Name: "ListG", Type: db.ServerTypeLOBBY, TemplateID: "tpl-1", Scaling: []byte(`{"enabled":false}`), ServerConfig: []byte(`{}`), PlayerDistribution: db.PlayerDistributionStrategyBALANCE, StaticTemplatePolicy: db.StaticTemplatePolicyNONE, Status: db.GroupStatusPAUSED, CreatedAt: now, UpdatedAt: now},
		},
		serverIDs: []string{"srv-1", "srv-2"},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	acc := servers.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "admin", Permissions: []string{"*"}}))
	topo := topology.NewService(q, mgr, nil)

	svc := NewService(q, mgr, nil, acc, nil, nil, topo, nil, events.NopPublisher{}, nil)
	svc.SetJobs(nil)
	scaler := svc.Scaler()
	scaler.lastScaleActionAt = map[string]time.Time{}
	scaler.lastEvacuateAt = map[string]time.Time{}
	scaler.lastEvaluatedAt = map[string]time.Time{}
	scaler.groupsInProgress = map[string]struct{}{}
	scaler.consecutiveCreateFailures = map[string]int{}
	scaler.pendingTerminalTriggers = map[string]*time.Timer{}
	scaler.pendingRetryAfterInProgress = map[string]struct{}{}
	defer scaler.Stop()
	svc.SetScaler(scaler)
	ctx := context.Background()

	// Create validation errors & happy path
	stub.nameConflict = true
	if _, err := svc.Create(ctx, CreateInput{Name: "Dup", TemplateID: "tpl-1"}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("dup name: %+v", err)
	}
	stub.nameConflict = false
	if _, err := svc.Create(ctx, CreateInput{Name: "BadTpl", TemplateID: "missing"}); err == nil || err.Code != "INVALID_TEMPLATE" {
		t.Fatalf("missing tpl: %+v", err)
	}
	created, svcErr := svc.Create(ctx, CreateInput{
		Name: "Lobbies", Type: "lobby", TemplateID: "tpl-1",
		Scaling:            ScalingConfig{Enabled: false, MinInstances: 0, MaxInstances: 3},
		ServerConfig:       ServerConfig{"memory": 2048},
		PlayerDistribution: "balance", CreatorUserID: "u-admin",
	})
	if svcErr != nil || created.Name != "Lobbies" || created.Status != "paused" {
		t.Fatalf("Create failed: %+v err=%+v", created, svcErr)
	}
	if DataToRestGroup(created).ID != created.ID {
		t.Fatal("DataToRestGroup mismatch")
	}

	// FindAll & FindByID
	if list, err := svc.FindAll(ctx, "u-admin"); err != nil || len(list) != 1 {
		t.Fatalf("FindAll: %+v err=%+v", list, err)
	}
	if got, err := svc.FindByID(ctx, created.ID, "u-admin"); err != nil || got.ID != created.ID {
		t.Fatalf("FindByID: %+v err=%+v", got, err)
	}
	if _, err := svc.FindByID(ctx, "missing", ""); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("FindByID missing: %+v", err)
	}

	// Update errors & full update
	if _, err := svc.Update(ctx, created.ID, UpdateInput{}); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("empty update: %+v", err)
	}
	if _, err := svc.Update(ctx, created.ID, UpdateInput{Scaling: &ScalingConfig{CapacityDrain: &CapacityDrainState{StartedAt: "now"}}}); err == nil || err.Code != "CAPACITY_DRAIN_VIA_UPDATE" {
		t.Fatalf("drain via update should fail: %+v", err)
	}
	stub.staticCount = 1
	if _, err := svc.Update(ctx, created.ID, UpdateInput{Scaling: &ScalingConfig{Enabled: true, MinInstances: 1, MaxInstances: 4}}); err == nil || err.Code != "GROUP_STATIC_MEMBERS_BLOCK_AUTOSCALE" {
		t.Fatalf("static members block autoscale: %+v", err)
	}
	stub.staticCount = 0

	newName := "Lobbies V2"
	newDesc := "desc"
	newType := "lobby"
	newTpl := "tpl-1"
	newDist := "fill_first"
	newSt := "paused"
	if _, err := svc.Update(ctx, created.ID, UpdateInput{
		Name: &newName, Description: &newDesc, Type: &newType, TemplateID: &newTpl,
		PlayerDistribution: &newDist, ServerConfig: ServerConfig{"memory": 4096},
		NodeSelector: &NodeSelector{Tags: []string{"eu"}},
		Scaling:      &ScalingConfig{Enabled: false, MinInstances: 0, MaxInstances: 5, ScalingMetric: "utilization", ScaleUpThreshold: 80, ScaleDownThreshold: 20, EvaluationPeriod: 30, CooldownPeriod: 60, ScaleUpIncrement: 1, ScaleDownIncrement: 1},
		Status:       &newSt,
	}); err != nil {
		t.Fatalf("Update full: %+v", err)
	}

	// Capacity Drain start / idempotent / IsCapacityDrainStillActive / ClearCapacityDrain / CancelCapacityDrain
	kick := "Server restarting"
	drained, svcErr := svc.StartCapacityDrain(ctx, created.ID, &kick)
	if svcErr != nil || drained.Scaling.CapacityDrain == nil {
		t.Fatalf("StartCapacityDrain: %+v err=%+v", drained, svcErr)
	}
	startedAt := drained.Scaling.CapacityDrain.StartedAt
	if !svc.IsCapacityDrainStillActive(ctx, created.ID, startedAt) {
		t.Fatal("expected IsCapacityDrainStillActive true")
	}
	// Starting again is idempotent
	if _, err := svc.StartCapacityDrain(ctx, created.ID, nil); err != nil {
		t.Fatalf("idempotent StartCapacityDrain: %+v", err)
	}
	// Trying to resume ACTIVE status while draining is blocked
	activeSt := "active"
	if _, err := svc.Update(ctx, created.ID, UpdateInput{Status: &activeSt}); err == nil || err.Code != "CAPACITY_DRAIN_IN_PROGRESS" {
		t.Fatalf("resume while draining: %+v", err)
	}
	// Cancel drain
	if cancelled, err := svc.CancelCapacityDrain(ctx, created.ID); err != nil || cancelled.Scaling.CapacityDrain != nil {
		t.Fatalf("CancelCapacityDrain: %+v err=%+v", cancelled, err)
	}
	// ClearCapacityDrain on re-started drain
	d2, _ := svc.StartCapacityDrain(ctx, created.ID, nil)
	if !svc.ClearCapacityDrain(ctx, created.ID, d2.Scaling.CapacityDrain.StartedAt, GroupScaleEvent{At: now.Format(time.RFC3339), Action: "hold", Message: "done"}) {
		t.Fatal("expected ClearCapacityDrain true")
	}
	if svc.ClearCapacityDrain(ctx, created.ID, "wrong-ts", GroupScaleEvent{}) {
		t.Fatal("expected ClearCapacityDrain false on mismatched startedAt")
	}

	// StartCapacityDrain guards: non-paused status and active rollout
	g := stub.groupsByID[created.ID]
	g.Status = db.GroupStatusACTIVE
	stub.groupsByID[created.ID] = g
	if _, err := svc.StartCapacityDrain(ctx, created.ID, nil); err == nil || err.Code != "GROUP_NOT_PAUSED" {
		t.Fatalf("drain non-paused: %+v", err)
	}
	g.Status = db.GroupStatusPAUSED
	g.TemplateDeploy, _ = json.Marshal(GroupTemplateDeploy{Rollout: &GroupTemplateRolloutActive{Mode: "rolling"}})
	stub.groupsByID[created.ID] = g
	if _, err := svc.StartCapacityDrain(ctx, created.ID, nil); err == nil || err.Code != "ROLLOUT_IN_PROGRESS" {
		t.Fatalf("drain during rollout: %+v", err)
	}

	// Membership helpers
	if _, err := svc.QueueTemplateApply(ctx, "srv-1", "tpl-1", "n1", "u1"); err == nil || err.Code != "JOB_CREATE_FAILED" {
		t.Fatalf("QueueTemplateApply nil jobs: %+v", err)
	}
	if err := svc.ValidateGroupAssignment(ctx, created.ID, "u1", "STANDALONE", nil, false); err == nil || err.Code != "GROUP_ASSIGN_REMOVED" {
		t.Fatalf("ValidateGroupAssignment: %+v", err)
	}
	if cnt, err := svc.CountStaticGroupMembers(ctx, created.ID); err != nil || cnt != 0 {
		t.Fatalf("CountStaticGroupMembers: %d %v", cnt, err)
	}

	// ReleaseServers & DeleteGroup
	if released, err := svc.ReleaseServers(ctx, created.ID); err != nil || released != 2 {
		t.Fatalf("ReleaseServers: %d err=%+v", released, err)
	}
	stub.serverCount = 1
	if _, err := svc.DeleteGroup(ctx, created.ID); err == nil || err.Code != "GROUP_NOT_EMPTY" {
		t.Fatalf("DeleteGroup non-empty: %+v", err)
	}
	stub.serverCount = 0
	if name, err := svc.DeleteGroup(ctx, created.ID); err != nil || name != "Lobbies" {
		t.Fatalf("DeleteGroup valid: name=%q err=%+v", name, err)
	}

	// Reclaim helpers & NodeLifecycle timers
	rows := []db.ListGroupServersForScalerRow{
		{ID: "s-grp-stopped", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusSTOPPED, CurrentPlayers: 0},
		{ID: "s-standalone", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE, Status: db.ServerStatusSTOPPED, CurrentPlayers: 0},
	}
	if len(filterGroupManagedMembers(rows)) != 1 {
		t.Fatal("filterGroupManagedMembers mismatch")
	}
	if cnt := countReclaimableStaleMembers(rows, livestatus.RuntimeMap{}); cnt != 0 {
		t.Fatalf("countReclaimableStaleMembers (offline node) = %d, want 0", cnt)
	}
	connectedRT := livestatus.RuntimeMap{"n1": {NodeConnected: true, HeartbeatCount: 2}}
	if cnt := countReclaimableStaleMembers(rows, connectedRT); cnt != 2 {
		t.Fatalf("countReclaimableStaleMembers (connected node) = %d, want 2", cnt)
	}

	nl := NewNodeLifecycle(svc)
	nl.ScheduleEphemeralPurge("n1")
	if !nl.HasPendingPurge("n1") {
		t.Fatal("expected pending purge timer")
	}
	nl.CancelEphemeralPurge("n1")
	if nl.HasPendingPurge("n1") {
		t.Fatal("expected purge timer cancelled")
	}
	logPurgeResult(slog.Default(), "ok", PurgeResult{Purged: 1})
	logPurgeResult(slog.Default(), "partial", PurgeResult{Purged: 1, Failed: 1, FailedServerIDs: []string{"s1"}})
}
