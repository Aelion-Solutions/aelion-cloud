package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type r1r2StubDB struct {
	mu                    sync.Mutex
	groups                map[string]db.GetServerGroupByIDRow
	scalerSrvs            map[string][]db.ListGroupServersForScalerRow
	summaries             map[string][]db.ListGroupServerSummariesRow
	serversByID           map[string]db.Server
	groupServerIDsOnNode  map[string][]string
	offlineGroupNodeIDs   []string
	templates             map[string]db.Template
	nodesBasic            []db.ListNodesBasicRow
	syncRowsByTpl         map[string][]db.ListTemplateNodeSyncRowsRow
	failDeleteServerID    string
	deletedServerIDs      []string
	onBeforeDelete        func(serverID string)
	statusUpdates         []db.UpdateServerStatusOnlyParams
	groupStatusHistory    []db.GroupStatus
	scalingUpdateCount    int
	templateDeployUpdates [][]byte
	nodeHeartbeats        map[string]time.Time
	nodeLookupErr         error
	evacuatingNodeIDs     []string
}

func (d *r1r2StubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	switch {
	case strings.Contains(sql, "ReleaseServersFromGroup"):
		id := *args[0].(*string)
		n := len(d.scalerSrvs[id])
		delete(d.scalerSrvs, id)
		d.mu.Unlock()
		return pgconn.NewCommandTag(fmt.Sprintf("UPDATE %d", n)), nil
	case strings.Contains(sql, "DeleteServer") && !strings.Contains(sql, "Group"):
		id := args[0].(string)
		hook := d.onBeforeDelete
		fail := d.failDeleteServerID == id
		d.mu.Unlock()
		if hook != nil {
			hook(id)
		}
		if fail {
			return pgconn.CommandTag{}, errors.New("simulated delete error")
		}
		d.mu.Lock()
		d.deletedServerIDs = append(d.deletedServerIDs, id)
		delete(d.serversByID, id)
		d.mu.Unlock()
		return pgconn.NewCommandTag("DELETE 1"), nil
	case strings.Contains(sql, "UpdateServerStatusOnly"):
		p := db.UpdateServerStatusOnlyParams{ID: args[0].(string), Status: args[1].(db.ServerStatus)}
		d.statusUpdates = append(d.statusUpdates, p)
		if s, ok := d.serversByID[p.ID]; ok {
			s.Status = p.Status
			d.serversByID[p.ID] = s
		}
	case strings.Contains(sql, "UpdateServerGroupStatus"):
		id := args[0].(string)
		st := args[1].(db.GroupStatus)
		if strings.Contains(sql, "UnlessPaused") && d.groups[id].Status == db.GroupStatusPAUSED {
			break
		}
		d.groupStatusHistory = append(d.groupStatusHistory, st)
		if g, ok := d.groups[id]; ok {
			g.Status = st
			d.groups[id] = g
		}
	case strings.Contains(sql, "UpdateServerGroupScaling"):
		id := args[0].(string)
		raw := append([]byte(nil), args[1].([]byte)...)
		d.scalingUpdateCount++
		if g, ok := d.groups[id]; ok {
			g.Scaling = raw
			d.groups[id] = g
		}
	case strings.Contains(sql, "UpdateServerGroupTemplateDeploy"):
		id := args[0].(string)
		raw := append([]byte(nil), args[1].([]byte)...)
		d.templateDeployUpdates = append(d.templateDeployUpdates, raw)
		if g, ok := d.groups[id]; ok {
			g.TemplateDeploy = raw
			d.groups[id] = g
		}
	}
	d.mu.Unlock()
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *r1r2StubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "ListServerIDsInGroup"):
		var items []any
		for _, srv := range d.scalerSrvs[*args[0].(*string)] {
			items = append(items, srv.ID)
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListGroupManagedServerIDsOnNode"):
		nid, _ := args[0].(string)
		ids := d.groupServerIDsOnNode[nid]
		items := make([]any, len(ids))
		for i, id := range ids {
			items[i] = id
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListDistinctOfflineGroupNodeIDs"):
		items := make([]any, len(d.offlineGroupNodeIDs))
		for i, id := range d.offlineGroupNodeIDs {
			items[i] = id
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListEvacuatingNodeIDs"):
		items := make([]any, len(d.evacuatingNodeIDs))
		for i, id := range d.evacuatingNodeIDs {
			items[i] = id
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListGroupServersForScaler"):
		gid := ""
		if len(args) > 0 {
			if p, ok := args[0].(*string); ok && p != nil {
				gid = *p
			}
		}
		rows := d.scalerSrvs[gid]
		items := make([]any, len(rows))
		for i, r := range rows {
			items[i] = r
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListGroupServerSummaries"):
		gid := ""
		if len(args) > 0 {
			if p, ok := args[0].(*string); ok && p != nil {
				gid = *p
			}
		}
		rows := d.summaries[gid]
		items := make([]any, len(rows))
		for i, r := range rows {
			items[i] = r
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListNodesBasic"):
		items := make([]any, len(d.nodesBasic))
		for i, n := range d.nodesBasic {
			items[i] = n
		}
		return &grpRows{items: items}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncRows"):
		tplID, _ := args[0].(string)
		rows := d.syncRowsByTpl[tplID]
		items := make([]any, len(rows))
		for i, r := range rows {
			items[i] = r
		}
		return &grpRows{items: items}, nil
	default:
		return &grpRows{}, nil
	}
}

func (d *r1r2StubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	arg0 := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			arg0 = s
		}
	}
	switch {
	case strings.Contains(sql, "GetServerGroupByID"):
		g, ok := d.groups[arg0]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(g, dest) }}
	case strings.Contains(sql, "GetServerGroupScaling"):
		g, ok := d.groups[arg0]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		raw := append([]byte(nil), g.Scaling...)
		return roRow{scan: func(dest ...any) error { *dest[0].(*[]byte) = raw; return nil }}
	case strings.Contains(sql, "UpdateServerGroupFields"):
		idArg, _ := args[len(args)-1].(string)
		g, ok := d.groups[idArg]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		for _, a := range args {
			switch v := a.(type) {
			case []byte:
				if len(v) > 0 && strings.Contains(string(v), "minInstances") {
					g.Scaling = append([]byte(nil), v...)
				}
			case *db.GroupStatus:
				if v != nil {
					g.Status = *v
				}
			}
		}
		d.groups[idArg] = g
		sg := db.ServerGroup{
			ID: g.ID, Name: g.Name, Type: g.Type, TemplateID: g.TemplateID,
			TemplateDeploy: g.TemplateDeploy, Scaling: g.Scaling, ServerConfig: g.ServerConfig,
			Status: g.Status,
		}
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(sg, dest) }}
	case strings.Contains(sql, "CountStaticGroupMembers"):
		return roRow{scan: func(dest ...any) error { *dest[0].(*int64) = 0; return nil }}
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.serversByID[arg0]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(s, dest) }}
	case strings.Contains(sql, "GetTemplateByID"):
		tpl, ok := d.templates[arg0]
		if !ok {
			return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roRow{scan: func(dest ...any) error { return scanGroupStruct(tpl, dest) }}
	case strings.Contains(sql, "GetNodeByID"):
		at, ok := d.nodeHeartbeats[arg0]
		if d.nodeLookupErr != nil || !ok {
			err := d.nodeLookupErr
			if err == nil {
				err = pgx.ErrNoRows
			}
			return roRow{scan: func(...any) error { return err }}
		}
		return roRow{scan: func(dest ...any) error {
			return scanGroupStruct(db.Node{ID: arg0, LastHeartbeat: &at}, dest)
		}}
	case strings.Contains(sql, "IsNodeRecentlyActive"):
		return roRow{scan: func(dest ...any) error { *dest[0].(*bool) = false; return nil }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return roRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 0
			*dest[1].(*int64) = 0
			*dest[2].(*float64) = 0
			return nil
		}}
	default:
		return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestOfflinePurgeGuardSkipsOccupiedChecksReconnectAndRespectsBootGrace(t *testing.T) {
	applog.InitTest()
	stub := &r1r2StubDB{
		groupServerIDsOnNode: map[string][]string{
			"n-off": {"srv-occupied", "srv-empty-1", "srv-empty-2"},
		},
		offlineGroupNodeIDs: []string{"n-off"},
		serversByID: map[string]db.Server{
			"srv-occupied": {ID: "srv-occupied", NodeID: "n-off", CurrentPlayers: 5, ManagementType: db.ServerManagementTypeGROUP},
			"srv-empty-1":  {ID: "srv-empty-1", NodeID: "n-off", CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
			"srv-empty-2":  {ID: "srv-empty-2", NodeID: "n-off", CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	svc := NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)

	// 1. During boot grace window, PurgeEphemeralGroupServersOnOfflineNodes MUST NOT purge!
	now := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)
	nl := NewNodeLifecycle(svc)
	nl.startedAt = now
	nl.bootGrace = 90 * time.Second
	nl.purgeGrace = 10 * time.Minute
	nl.nowFn = func() time.Time { return now.Add(5 * time.Second) }

	resBoot, err := svc.PurgeEphemeralGroupServersOnOfflineNodes(context.Background(), nil, nl)
	if err != nil || resBoot.Purged != 0 {
		t.Fatalf("expected 0 purged during boot grace, got %+v err=%v", resBoot, err)
	}
	if !nl.HasPendingPurge("n-off") {
		t.Fatal("expected boot grace to arm timer for offline node")
	}
	nl.CancelEphemeralPurge("n-off")

	// 2. After boot grace, first sighting still arms grace timer instead of immediate wipe.
	nl.nowFn = func() time.Time { return now.Add(2 * time.Minute) }
	resFirst, err := svc.PurgeEphemeralGroupServersOnOfflineNodes(context.Background(), nil, nl)
	if err != nil || resFirst.Purged != 0 || !nl.HasPendingPurge("n-off") {
		t.Fatalf("expected first offline sighting to arm grace timer, got %+v pending=%v err=%v", resFirst, nl.HasPendingPurge("n-off"), err)
	}
	nl.CancelEphemeralPurge("n-off")

	// 3. Direct purge skips occupied servers AND aborts mid-loop if node reconnects!
	stub.onBeforeDelete = func(id string) {
		if id == "srv-empty-1" {
			// Simulate node reconnecting while srv-empty-1 is being deleted!
			reg.Register("n-off", func(*servicespb.ControlEvent) error { return nil }, func() {})
		}
	}
	resNode, err := svc.PurgeEphemeralGroupServersOnNode(context.Background(), "n-off")
	if err != nil {
		t.Fatalf("PurgeEphemeralGroupServersOnNode: %v", err)
	}
	if resNode.SkippedOccupied != 1 || resNode.Purged != 1 {
		t.Fatalf("expected SkippedOccupied=1 Purged=1 (aborted before srv-empty-2 on reconnect), got %+v", resNode)
	}
	if _, ok := stub.serversByID["srv-occupied"]; !ok {
		t.Fatal("occupied server must NOT be purged without Force")
	}
	if _, ok := stub.serversByID["srv-empty-2"]; !ok {
		t.Fatal("srv-empty-2 must NOT be purged after node reconnected mid-loop")
	}

	// 4. Explicit Force=true purges occupied server when node is offline.
	stub.onBeforeDelete = nil
	reg.Unregister("n-off", nil)
	resForce, err := svc.PurgeEphemeralGroupServersOnNodeWithOptions(context.Background(), "n-off", PurgeOptions{Force: true})
	if err != nil || resForce.Purged != 2 {
		t.Fatalf("expected Force purge of remaining 2 servers, got %+v err=%v", resForce, err)
	}
}

func TestReclaimStaleMembersSkipsOfflineNodes(t *testing.T) {
	applog.InitTest()
	stub := &r1r2StubDB{
		serversByID: map[string]db.Server{
			"s-offline": {ID: "s-offline", NodeID: "n-off", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			"s-online":  {ID: "s-online", NodeID: "n-on", Status: db.ServerStatusSTOPPED, ManagementType: db.ServerManagementTypeGROUP},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	reg.Register("n-on", func(ev *servicespb.ControlEvent) error {
		go reg.HandleDaemonEvent("n-on", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n-on")
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	svc := NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)

	members := []db.ListGroupServersForScalerRow{
		{ID: "s-offline", NodeID: "n-off", Status: db.ServerStatusRUNNING, CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-online", NodeID: "n-on", Status: db.ServerStatusSTOPPED, CurrentPlayers: 0, ManagementType: db.ServerManagementTypeGROUP},
	}
	rt := livestatus.RuntimeMap{
		"n-on": {NodeConnected: true, HeartbeatCount: 3},
	}
	if cnt := countReclaimableStaleMembers(members, rt); cnt != 1 {
		t.Fatalf("expected only 1 reclaimable (online node), got %d", cnt)
	}
	cleaned, failed := svc.reclaimStaleMembers(context.Background(), "g1", members, rt)
	if cleaned != 1 || failed != 0 {
		t.Fatalf("expected cleaned=1 failed=0, got cleaned=%d failed=%d", cleaned, failed)
	}
	if _, ok := stub.serversByID["s-offline"]; !ok {
		t.Fatal("reclaimStaleMembers MUST NOT delete servers on offline nodes")
	}
}

func TestR1HealCircuitBreakerTripsAndResets(t *testing.T) {
	applog.InitTest()
	now := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)
	stub := &r1r2StubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {
				ID: "g1", Name: "Games", Type: db.ServerTypeGAME, Status: db.GroupStatusACTIVE,
				TemplateID: "tpl-1",
				Scaling:    []byte(`{"enabled":true,"minInstances":1,"maxInstances":3,"cooldownPeriod":60,"scaleUpThreshold":75,"scaleDownThreshold":25,"healCircuitMaxHeals":3,"healCircuitWindowSec":600}`),
			},
		},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "GameTpl", Revision: 1, DefaultRam: 1024, DefaultDisk: 4096, DefaultCores: 1},
		},
		serversByID: map[string]db.Server{
			"s-c1": {ID: "s-c1", NodeID: "n1", Status: db.ServerStatusCRASHED, ManagementType: db.ServerManagementTypeGROUP},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	setSvc := settings.NewService(st, &config.Config{})
	svc := NewService(q, mgr, srvSvc, nil, setSvc, nil, nil, nil, events.NopPublisher{}, nil)
	scaler := svc.Scaler()
	svc.SetScaler(scaler)
	curTime := now
	scaler.nowFn = func() time.Time { return curTime }

	scaling := parseScalingJSON(stub.groups["g1"].Scaling)
	grpRow := db.ListServerGroupsForScalerRow{
		ID: "g1", Name: "Games", Type: db.ServerTypeGAME, Status: db.GroupStatusACTIVE,
		TemplateID: "tpl-1", Scaling: stub.groups["g1"].Scaling, ServerConfig: []byte(`{}`),
	}
	unhealthy := db.ListGroupServersForScalerRow{ID: "s-c1", NodeID: "n1", Status: db.ServerStatusCRASHED, ManagementType: db.ServerManagementTypeGROUP}

	// First 3 heals within 10m are allowed (record attempts); 4th trips circuit breaker!
	for i := 0; i < 3; i++ {
		curTime = now.Add(time.Duration(i) * time.Minute)
		scaler.healUnhealthyMember(context.Background(), grpRow, scaling, nil, unhealthy, 0, 1)
		if scaler.IsHealCircuitOpen("g1") {
			t.Fatalf("circuit should not open on heal #%d", i+1)
		}
	}
	curTime = now.Add(4 * time.Minute)
	scaler.healUnhealthyMember(context.Background(), grpRow, scaling, nil, unhealthy, 0, 1)
	if !scaler.IsHealCircuitOpen("g1") {
		t.Fatal("expected heal circuit breaker to open on 4th heal within 10m")
	}
	afterTrip := parseScalingJSON(stub.groups["g1"].Scaling)
	if !afterTrip.HealCircuitOpen || afterTrip.LastScaleEvent == nil || !strings.Contains(afterTrip.LastScaleEvent.Message, "Heal circuit breaker tripped") {
		t.Fatalf("expected persisted HealCircuitOpen & message, got %+v", afterTrip)
	}
	if stub.groups["g1"].Status != db.GroupStatusERROR {
		t.Fatalf("expected group status ERROR after circuit trip, got %s", stub.groups["g1"].Status)
	}

	// Manual reset closes circuit and restores ACTIVE.
	resetData, svcErr := svc.ResetHealCircuit(context.Background(), "g1")
	if svcErr != nil {
		t.Fatalf("ResetHealCircuit: %+v", svcErr)
	}
	if scaler.IsHealCircuitOpen("g1") || resetData.Scaling.HealCircuitOpen {
		t.Fatalf("expected circuit closed after reset, got %+v", resetData.Scaling)
	}
	if stub.groups["g1"].Status != db.GroupStatusACTIVE {
		t.Fatalf("expected status ACTIVE after reset, got %s", stub.groups["g1"].Status)
	}

	// Validation rejects negative heal circuit config.
	badCfg := scaling
	badCfg.HealCircuitMaxHeals = -1
	if err := ValidateScalingConfig(badCfg); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected validation error for negative HealCircuitMaxHeals, got %+v", err)
	}
	badCfg.HealCircuitMaxHeals = 0
	badCfg.HealCircuitWindowSec = -5
	if err := ValidateScalingConfig(badCfg); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected validation error for negative HealCircuitWindowSec, got %+v", err)
	}
}

func TestR2GradualRolloutDrainReplaceCompleteAndCancel(t *testing.T) {
	applog.InitTest()
	now := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC)
	rev1 := int32(1)
	rev2 := int32(2)
	tplID := "tpl-1"
	stub := &r1r2StubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {
				ID: "g1", Name: "Lobbies", Type: db.ServerTypeLOBBY, Status: db.GroupStatusSCALING,
				TemplateID: tplID, TemplateRevision: &rev2,
				TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"gradual","targetTemplateId":"tpl-1","targetRevision":2,"startedAt":"2026-12-26T04:55:00Z","maxSurge":1,"drainStrategy":"passive","drainTimeoutSeconds":60,"surgeServerId":"s-fresh"}}`),
				Scaling:        []byte(`{"enabled":true,"minInstances":1,"maxInstances":3,"cooldownPeriod":60,"scaleUpThreshold":75,"scaleDownThreshold":25}`),
				ServerConfig:   []byte(`{"memory":1024}`),
			},
		},
		serversByID: map[string]db.Server{
			"s-stale": {ID: "s-stale", Name: "lobby-old", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
			"s-fresh": {ID: "s-fresh", Name: "lobby-new", NodeID: "n1", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
		},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "Lobby", Revision: 2},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	snap := &heartbeats.Snapshot{NodeID: "n1", Timestamp: now, RunningServers: []string{"s-stale", "s-fresh"}}
	mgr.UpdateHeartbeat("n1", snap)
	mgr.UpdateHeartbeat("n1", snap)

	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	svc := NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)
	scaler := svc.Scaler()
	curTime := now
	scaler.nowFn = func() time.Time { return curTime }

	grpRow := db.ListServerGroupsForScalerRow{
		ID: "g1", Name: "Lobbies", Type: db.ServerTypeLOBBY, Status: db.GroupStatusSCALING,
		TemplateID: tplID, TemplateDeploy: stub.groups["g1"].TemplateDeploy,
		Scaling: stub.groups["g1"].Scaling, ServerConfig: stub.groups["g1"].ServerConfig,
	}
	scaling := parseScalingJSON(grpRow.Scaling)
	rt := livestatus.RuntimeMap{"n1": {NodeConnected: true, HeartbeatCount: 3, RunningServerIDs: []string{"s-stale", "s-fresh"}}}

	// Pass 1: fresh surge server is RUNNING -> transitions stale occupied server into DrainingServerID and waits (passive).
	autoscale := []db.ListGroupServersForScalerRow{
		{ID: "s-stale", Name: "lobby-old", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 3, TemplateID: &tplID, TemplateRevision: &rev1, ManagementType: db.ServerManagementTypeGROUP},
		{ID: "s-fresh", Name: "lobby-new", NodeID: "n1", Status: db.ServerStatusRUNNING, CurrentPlayers: 0, TemplateID: &tplID, TemplateRevision: &rev2, ManagementType: db.ServerManagementTypeGROUP},
	}
	deploy := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy)
	scaler.handleGradualRollout(context.Background(), grpRow, scaling, *deploy.Rollout, autoscale, rt)

	deployAfter1 := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy)
	if deployAfter1.Rollout == nil || deployAfter1.Rollout.DrainingServerID != "s-stale" || deployAfter1.Rollout.SurgeServerID != "" {
		t.Fatalf("expected s-stale draining after surge became RUNNING, got %+v", deployAfter1.Rollout)
	}
	if _, stillExists := stub.serversByID["s-stale"]; !stillExists {
		t.Fatal("occupied stale server must not be deleted before drain timeout")
	}

	// Pass 2: drain timeout expires (65s > 60s) -> the server is asked to stop, not cut off.
	curTime = now.Add(65 * time.Second)
	scaler.handleGradualRollout(context.Background(), grpRow, scaling, *deployAfter1.Rollout, autoscale, rt)
	if got := stub.serversByID["s-stale"].Status; got != db.ServerStatusSTOPPING {
		t.Fatalf("expected the stale server to be stopped after the drain timeout, got %q", got)
	}

	// It ignores the stop -> deleted a minute later and DrainingServerID cleared.
	autoscale[0].Status = db.ServerStatusSTOPPING
	curTime = now.Add(125 * time.Second)
	scaler.handleGradualRollout(context.Background(), grpRow, scaling, *deployAfter1.Rollout, autoscale, rt)
	if _, stillExists := stub.serversByID["s-stale"]; stillExists {
		t.Fatal("expected stale server deleted once the time to stop ran out")
	}

	// Pass 3: no stale servers remain -> CompleteRollout called and status returned to ACTIVE!
	deployAfter2 := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy)
	autoscaleFreshOnly := []db.ListGroupServersForScalerRow{
		{ID: "s-fresh", Name: "lobby-new", NodeID: "n1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev2, ManagementType: db.ServerManagementTypeGROUP},
	}
	scaler.handleGradualRollout(context.Background(), grpRow, scaling, *deployAfter2.Rollout, autoscaleFreshOnly, rt)
	deployFinal := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy)
	if deployFinal.Rollout != nil || deployFinal.Revision != 2 {
		t.Fatalf("expected rollout completed at rev 2, got %+v", deployFinal)
	}
	if stub.groups["g1"].Status != db.GroupStatusACTIVE {
		t.Fatalf("expected ACTIVE status after gradual rollout completion, got %s", stub.groups["g1"].Status)
	}

	// CancelRollout on idle group returns NO_ACTIVE_ROLLOUT; on active rollout clears it cleanly.
	if _, err := svc.CancelRollout(context.Background(), "g1"); err == nil || err.Code != "NO_ACTIVE_ROLLOUT" {
		t.Fatalf("expected NO_ACTIVE_ROLLOUT, got %+v", err)
	}
	g := stub.groups["g1"]
	g.Status = db.GroupStatusSCALING
	g.TemplateDeploy = []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"gradual","targetTemplateId":"tpl-1","targetRevision":2}}`)
	stub.groups["g1"] = g
	cancelled, err := svc.CancelRollout(context.Background(), "g1")
	if err != nil || cancelled.TemplateDeploy.Rollout != nil || stub.groups["g1"].Status != db.GroupStatusACTIVE {
		t.Fatalf("CancelRollout failed: data=%+v status=%s err=%+v", cancelled, stub.groups["g1"].Status, err)
	}
}

func TestExecuteFullRolloutResolvesNodeIDsAndNeverWedgesOnError(t *testing.T) {
	applog.InitTest()
	rev2 := int32(2)
	chk := "sha-abc"
	stub := &r1r2StubDB{
		groups: map[string]db.GetServerGroupByIDRow{
			"g1": {
				ID: "g1", Name: "Arena", Type: db.ServerTypeGAME, Status: db.GroupStatusSCALING,
				TemplateID: "tpl-1", TemplateRevision: &rev2, TemplateChecksum: &chk,
				TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"full","targetTemplateId":"tpl-1","targetRevision":2}}`),
				Scaling:        []byte(`{"enabled":true,"minInstances":1,"maxInstances":2}`),
			},
		},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "Arena", Revision: 2, AllowedNodeIds: []byte(`["n1"]`)},
		},
		summaries: map[string][]db.ListGroupServerSummariesRow{
			"g1": {{ID: "s-fail", ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusSTOPPED}},
		},
		serversByID: map[string]db.Server{
			"s-fail": {ID: "s-fail", NodeID: "n1", Status: db.ServerStatusSTOPPED, ManagementType: db.ServerManagementTypeGROUP},
		},
		failDeleteServerID: "s-fail",
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	srvSvc := servers.NewService(st, mgr, nil, nil, nil, events.NopPublisher{})
	svc := NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, events.NopPublisher{}, nil)

	// A failed attempt keeps the rollout, because the job runs again.
	_, svcErr := svc.ExecuteFullRollout(context.Background(), "g1")
	if svcErr == nil {
		t.Fatal("expected error from failing server delete")
	}
	if d := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy); d.Rollout == nil || d.Rollout.ServersBefore == nil || *d.Rollout.ServersBefore != 1 {
		t.Fatalf("expected the rollout to wait for the next attempt, got %+v", d.Rollout)
	}
	// After the last attempt nothing may stay wedged in SCALING.
	svc.AbandonFullRollout(context.Background(), "g1")
	if d := ParseTemplateDeploy(stub.groups["g1"].TemplateDeploy); d.Rollout != nil {
		t.Fatalf("expected Rollout cleared on mid-loop failure, got %+v", d.Rollout)
	}
	if stub.groups["g1"].Status != db.GroupStatusERROR {
		t.Fatalf("expected group status ERROR (not wedged in SCALING), got %s", stub.groups["g1"].Status)
	}

	// UpdateScalingBounds preserves concurrent LastScaleEvent & CapacityDrain.
	g := stub.groups["g1"]
	g.Scaling = []byte(`{"enabled":false,"minInstances":1,"maxInstances":3,"cooldownPeriod":60,"scaleUpThreshold":75,"scaleDownThreshold":25,"lastScaleEvent":{"at":"2026-12-26T00:00:00Z","action":"hold","message":"keep-me"}}`)
	stub.groups["g1"] = g
	minVal, maxVal := 2, 5
	upd, err := svc.UpdateScalingBounds(context.Background(), "g1", &minVal, &maxVal, nil)
	if err != nil {
		t.Fatalf("UpdateScalingBounds: %+v", err)
	}
	if upd.Scaling.MinInstances != 2 || upd.Scaling.MaxInstances != 5 {
		t.Fatalf("unexpected updated bounds: %+v", upd.Scaling)
	}
	if upd.Scaling.LastScaleEvent == nil || upd.Scaling.LastScaleEvent.Message != "keep-me" {
		t.Fatalf("UpdateScalingBounds clobbered LastScaleEvent: %+v", upd.Scaling.LastScaleEvent)
	}
	if _, err := svc.UpdateScalingBounds(context.Background(), "g1", nil, nil, nil); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("expected NO_UPDATES, got %+v", err)
	}
	_ = common.Err("", "")
	_ = json.Valid(stub.groups["g1"].Scaling)
}
