package aero

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type drainCacheStubDB struct {
	mu                 sync.Mutex
	actorByID          map[string]db.GetAeroActorByIDRow
	ownerServers       []db.ListServersByOwnerForAeroRow
	ownerGroups        []db.ListServerGroupsByOwnerForAeroRow
	fullGroups         []db.ListServerGroupsRow
	groupSummaries     map[string][]db.ListGroupServerSummariesRow
	nodesList          []db.Node
	serverWithGroup    map[string]db.GetServerByIDWithGroupRow
	serversByID        map[string]db.Server
	groupByID          map[string]db.GetServerGroupByIDRow
	tokenLookup        map[string]db.FindServerByAeroTokenHashRow
	listServersQueries atomic.Int32
	listGroupsQueries  atomic.Int32
	tokenQueries       atomic.Int32
}

func (d *drainCacheStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *drainCacheStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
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
	case strings.Contains(sql, "ListServersByOwnerForAero"):
		d.listServersQueries.Add(1)
		return &aeroRows{items: toAny(d.ownerServers)}, nil
	case strings.Contains(sql, "ListServerGroupsByOwnerForAero"):
		d.listGroupsQueries.Add(1)
		return &aeroRows{items: toAny(d.ownerGroups)}, nil
	case strings.Contains(sql, "ListServerGroups"):
		return &aeroRows{items: toAny(d.fullGroups)}, nil
	case strings.Contains(sql, "ListGroupServerSummaries"):
		var gid string
		if len(args) > 0 {
			if p, ok := args[0].(*string); ok && p != nil {
				gid = *p
			}
		}
		return &aeroRows{items: toAny(d.groupSummaries[gid])}, nil
	case strings.Contains(sql, "ListNodes"):
		return &aeroRows{items: toAny(d.nodesList)}, nil
	default:
		return &aeroRows{}, nil
	}
}

func (d *drainCacheStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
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
	case strings.Contains(sql, "GetAeroActorByID"):
		row, ok := d.actorByID[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "FindServerByAeroTokenHash"):
		d.tokenQueries.Add(1)
		row, ok := d.tokenLookup[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		row, ok := d.serverWithGroup[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		row, ok := d.serversByID[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetNodeByID"):
		for _, n := range d.nodesList {
			if n.ID == strArg {
				node := n
				return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(node, dest) }}
			}
		}
		return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetServerGroupByID"):
		row, ok := d.groupByID[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	default:
		return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestAeroFleetDrainAwareJoinableAndCaching(t *testing.T) {
	applog.InitTest()
	owner := "owner-1"
	grpDrain := "grp-drain"
	grpRollout := "grp-rollout"
	grpHealthy := "grp-healthy"
	tplID := "tpl-1"
	rev1 := int32(1)
	rev2 := int32(2)
	maint := db.PersistedNodeStatusMAINTENANCE

	stub := &drainCacheStubDB{
		actorByID: map[string]db.GetAeroActorByIDRow{
			"actor-1": {ID: "actor-1", OwnerID: &owner},
		},
		nodesList: []db.Node{
			{ID: "node-ok", IsDraining: false},
			{ID: "node-draining", IsDraining: true},
			{ID: "node-maint", Status: &maint},
		},
		ownerGroups: []db.ListServerGroupsByOwnerForAeroRow{
			{ID: grpDrain, Name: "DrainLobby", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE},
			{ID: grpRollout, Name: "RolloutGame", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE},
			{ID: grpHealthy, Name: "HealthyLobby", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE},
		},
		fullGroups: []db.ListServerGroupsRow{
			{ID: grpDrain, Name: "DrainLobby", Scaling: []byte(`{"capacityDrain":{"startedAt":"2026-12-26T00:00:00Z"}}`)},
			{ID: grpRollout, Name: "RolloutGame", TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"gradual","targetTemplateId":"tpl-1","targetRevision":2}}`)},
			{ID: grpHealthy, Name: "HealthyLobby", Scaling: []byte(`{}`)},
		},
		groupSummaries: map[string][]db.ListGroupServerSummariesRow{
			grpRollout: {
				{ID: "srv-stale", TemplateID: &tplID, TemplateRevision: &rev1},
				{ID: "srv-fresh", TemplateID: &tplID, TemplateRevision: &rev2},
			},
		},
		ownerServers: []db.ListServersByOwnerForAeroRow{
			{ID: "srv-ok", Name: "ok-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-ok", MaxPlayers: 20, GroupID: &grpHealthy},
			{ID: "srv-cap-drain", Name: "drain-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-ok", MaxPlayers: 20, GroupID: &grpDrain},
			{ID: "srv-stale", Name: "stale-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-ok", MaxPlayers: 20, GroupID: &grpRollout},
			{ID: "srv-fresh", Name: "fresh-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-ok", MaxPlayers: 20, GroupID: &grpRollout},
			{ID: "srv-node-drain", Name: "nd-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-draining", MaxPlayers: 20, GroupID: &grpHealthy},
			{ID: "srv-node-maint", Name: "nm-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-maint", MaxPlayers: 20, GroupID: &grpHealthy},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	for _, nid := range []string{"node-ok", "node-draining", "node-maint"} {
		reg.Register(nid, func(*services.ControlEvent) error { return nil }, func() {})
		mgr.RegisterNode(nid)
		mgr.UpdateHeartbeat(nid, &heartbeats.Snapshot{
			NodeID:         nid,
			Timestamp:      time.Now(),
			RunningServers: []string{"srv-ok", "srv-cap-drain", "srv-stale", "srv-fresh", "srv-node-drain", "srv-node-maint"},
		})
	}
	svc := NewService(q, mgr, nil, secrets.NewManager(), servers.NewStatsCache(), nil)

	ctx := context.Background()
	list, svcErr := svc.ListAeroServersForActor(ctx, "actor-1")
	if svcErr != nil {
		t.Fatalf("ListAeroServersForActor: %+v", svcErr)
	}
	byID := map[string]AeroServerInfoPayload{}
	for _, item := range list {
		byID[item.ID] = item
	}

	assertState := func(id string, wantJoinable, wantDraining bool) {
		t.Helper()
		item, ok := byID[id]
		if !ok {
			t.Fatalf("missing server %s", id)
		}
		if item.Joinable != wantJoinable || item.Draining != wantDraining {
			t.Errorf("%s: got joinable=%v draining=%v, want joinable=%v draining=%v",
				id, item.Joinable, item.Draining, wantJoinable, wantDraining)
		}
	}

	assertState("srv-ok", true, false)
	assertState("srv-fresh", true, false)
	assertState("srv-cap-drain", false, true)
	assertState("srv-stale", false, true)
	assertState("srv-node-drain", false, true)
	assertState("srv-node-maint", false, true)

	// Second call hits the 1.5s in-memory cache without re-querying Postgres.
	if _, svcErr := svc.ListAeroServersForActor(ctx, "actor-1"); svcErr != nil {
		t.Fatalf("cached ListAeroServersForActor: %+v", svcErr)
	}
	if got := stub.listServersQueries.Load(); got != 1 {
		t.Fatalf("expected 1 Postgres ListServersByOwnerForAero query (cached), got %d", got)
	}

	// Groups endpoint also caches and reflects draining/joinable on members.
	groups, svcErr := svc.ListAeroGroupsForActor(ctx, "actor-1")
	if svcErr != nil || len(groups) != 3 {
		t.Fatalf("ListAeroGroupsForActor: len=%d err=%+v", len(groups), svcErr)
	}
	if _, svcErr := svc.ListAeroGroupsForActor(ctx, "actor-1"); svcErr != nil {
		t.Fatalf("cached ListAeroGroupsForActor: %+v", svcErr)
	}
	if got := stub.listGroupsQueries.Load(); got != 1 {
		t.Fatalf("expected 1 Postgres ListServerGroupsByOwnerForAero query (cached), got %d", got)
	}

	// InvalidateFleetCache forces refresh on next call.
	svc.InvalidateFleetCache(owner)
	if _, svcErr := svc.ListAeroGroupsForActor(ctx, "actor-1"); svcErr != nil {
		t.Fatalf("post-invalidate ListAeroGroupsForActor: %+v", svcErr)
	}
	if got := stub.listGroupsQueries.Load(); got != 2 {
		t.Fatalf("expected 2 queries after invalidation, got %d", got)
	}

	// Single-server GetAeroServerInfo reflects node drain + gradual rollout staleness.
	stub.serverWithGroup = map[string]db.GetServerByIDWithGroupRow{
		"srv-stale": {ID: "srv-stale", Name: "stale-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-ok", MaxPlayers: 20, GroupID: &grpRollout},
	}
	stub.groupByID = map[string]db.GetServerGroupByIDRow{
		grpRollout: {ID: grpRollout, TemplateDeploy: []byte(`{"rollout":{"mode":"gradual","targetTemplateId":"tpl-1","targetRevision":2}}`)},
	}
	stub.serversByID = map[string]db.Server{
		"srv-stale": {ID: "srv-stale", TemplateID: &tplID, TemplateRevision: &rev1},
	}
	single, svcErr := svc.GetAeroServerInfo(ctx, "srv-stale")
	if svcErr != nil || single == nil || single.Joinable || !single.Draining {
		t.Fatalf("GetAeroServerInfo stale rollout: single=%+v err=%+v", single, svcErr)
	}

	// Token lookup is cached briefly and evicted by InvalidateAllFleetCache.
	rawTok := "aero_test_token_123"
	hash := HashAeroToken(rawTok)
	stub.tokenLookup = map[string]db.FindServerByAeroTokenHashRow{
		hash: {ID: "actor-1", Name: "Proxy", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING},
	}
	for i := 0; i < 3; i++ {
		ref, err := svc.FindServerByAeroToken(ctx, rawTok)
		if err != nil || ref == nil || ref.ID != "actor-1" {
			t.Fatalf("FindServerByAeroToken %d: ref=%+v err=%v", i, ref, err)
		}
	}
	if got := stub.tokenQueries.Load(); got != 1 {
		t.Fatalf("expected 1 Postgres token lookup (cached), got %d", got)
	}
	svc.InvalidateAllFleetCache()
	if _, err := svc.FindServerByAeroToken(ctx, rawTok); err != nil {
		t.Fatalf("post-invalidate FindServerByAeroToken: %v", err)
	}
	if got := stub.tokenQueries.Load(); got != 2 {
		t.Fatalf("expected 2 token lookups after invalidate, got %d", got)
	}

	// Nil Redis safety for batch MGET helpers.
	if got := svc.GetAeroSelfMotds(ctx, []string{"srv-ok"}); len(got) != 0 {
		t.Fatalf("expected empty MOTD map with nil Redis, got %+v", got)
	}

	// Single-server draining branches: draining node, capacityDrain group, healthy group.
	stub.serverWithGroup["srv-node-drain"] = db.GetServerByIDWithGroupRow{
		ID: "srv-node-drain", Name: "nd-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-draining", MaxPlayers: 20,
	}
	if info, err := svc.GetAeroServerInfo(ctx, "srv-node-drain"); err != nil || info == nil || !info.Draining || info.Joinable {
		t.Fatalf("GetAeroServerInfo draining node: %+v %+v", info, err)
	}
	stub.serverWithGroup["srv-cap-drain"] = db.GetServerByIDWithGroupRow{
		ID: "srv-cap-drain", Name: "cd-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-ok", MaxPlayers: 20, GroupID: &grpDrain,
	}
	stub.groupByID[grpDrain] = db.GetServerGroupByIDRow{
		ID: grpDrain, Scaling: []byte(`{"capacityDrain":{"startedAt":"2026-12-26T00:00:00Z"}}`),
	}
	if info, err := svc.GetAeroServerInfo(ctx, "srv-cap-drain"); err != nil || info == nil || !info.Draining || info.Joinable {
		t.Fatalf("GetAeroServerInfo capacityDrain group: %+v %+v", info, err)
	}

	// Drain probe edge cases + cache helper edge cases.
	if hasActiveCapacityDrainJSON(nil) || hasActiveCapacityDrainJSON([]byte(`{invalid`)) || hasActiveCapacityDrainJSON([]byte(`{"capacityDrain":{"startedAt":""}}`)) {
		t.Fatal("expected false for empty/invalid capacityDrain JSON")
	}
	if _, ok := parseActiveGradualRollout(nil); ok {
		t.Fatal("expected false for nil deploy JSON")
	}
	if _, ok := parseActiveGradualRollout([]byte(`{"rollout":{"mode":"full"}}`)); ok {
		t.Fatal("expected false for non-gradual rollout")
	}
	if !isRolloutServerStale(nil, nil, gradualRolloutTarget{TemplateID: "t1", Revision: 2}) {
		t.Fatal("nil templateID must be stale")
	}
	if !isRolloutServerStale(&tplID, nil, gradualRolloutTarget{TemplateID: tplID, Revision: 2}) {
		t.Fatal("nil templateRevision must be stale")
	}

	// Cache TTL=0 and empty owner invalidation + nil service receiver safety.
	svc.SetFleetCacheTTL(0)
	svc.InvalidateFleetCache("")
	var nilSvc *Service
	nilSvc.SetFleetCacheTTL(time.Second)
	nilSvc.InvalidateFleetCache("x")
	nilSvc.InvalidateAllFleetCache()
}
