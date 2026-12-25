package panelservice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type aclLeakDBTX struct {
	panelStubDB
	mu          sync.RWMutex
	initialSrvs []string
	initialGrps []string
	grpAccess   map[string]db.GetGroupAccessContextRow
}

func (d *aclLeakDBTX) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if containsSQL(sql, "ListAccessibleServerIDs") {
		items := make([]any, len(d.initialSrvs))
		for i, id := range d.initialSrvs {
			items[i] = id
		}
		return &panelRows{items: items}, nil
	}
	if containsSQL(sql, "ListAccessibleGroupIDs") {
		items := make([]any, len(d.initialGrps))
		for i, id := range d.initialGrps {
			items[i] = id
		}
		return &panelRows{items: items}, nil
	}
	return d.panelStubDB.Query(ctx, sql, args...)
}

func (d *aclLeakDBTX) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if containsSQL(sql, "GetServerAccessContext") && len(args) >= 2 {
		key := args[0].(string) + ":" + args[1].(string)
		row, ok := d.srvAccess[key]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	}
	if containsSQL(sql, "GetGroupAccessContext") && len(args) >= 2 {
		key := args[0].(string) + ":" + args[1].(string)
		row, ok := d.grpAccess[key]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	}
	return d.panelStubDB.QueryRow(ctx, sql, args...)
}

func containsSQL(sql, needle string) bool {
	return len(sql) >= len(needle) && (sql == needle || indexOf(sql, needle) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestPanelSubscribeBlocksCrossTenantLiveEventLeak(t *testing.T) {
	applog.InitTest()
	const jwtSecret = "panel-acl-leak-test-secret-32chars"
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	viewerSlug := "viewer"
	viewerID := "u-tenant-a"
	otherID := "u-tenant-b"
	stub := &aclLeakDBTX{
		panelStubDB: panelStubDB{
			userPerms: map[string]db.GetUserRoleAndPermissionsRow{
				viewerID: {RoleSlug: &viewerSlug, Permissions: []byte(`["servers.read","server_groups.read"]`)},
			},
			srvAccess: map[string]db.GetServerAccessContextRow{
				viewerID + ":srv-a1":    {ServerOwnerID: &viewerID},
				viewerID + ":srv-a-new": {ServerOwnerID: &viewerID},
				viewerID + ":srv-b-new": {ServerOwnerID: &otherID},
			},
		},
		initialSrvs: []string{"srv-a1"},
		initialGrps: []string{"grp-a1"},
		grpAccess: map[string]db.GetGroupAccessContextRow{
			viewerID + ":grp-a-new": {OwnerID: &viewerID},
			viewerID + ":grp-b-new": {OwnerID: &otherID},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	roleSvc := roles.NewService(st)
	accSvc := servers.NewAccessService(st, roleSvc)
	conSvc := console.New(q)
	stats := servers.NewStatsCache()
	stats.Remember(&types.ServerStats{ServerId: "srv-a1", Players: 1})
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	bus := eventbus.NewBus()
	limiter := servers.NewConsoleCommandLimiter(rdb)
	auditLog := audit.New(st)

	svc := New(q, roleSvc, accSvc, conSvc, stats, mgr, bus, limiter, auditLog)

	mux := http.NewServeMux()
	path, handler := cloudv2connect.NewPanelServiceHandler(svc, connect.WithInterceptors(NewJWTAuthInterceptor(jwtSecret)))
	mux.Handle(path, handler)
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = protocols
	srv.Start()
	defer srv.Close()

	viewerTok, err := auth.SignAccessToken(jwtSecret, auth.Claims{
		UserID: viewerID, Username: "tenant-a", Role: "viewer",
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	client := cloudv2connect.NewPanelServiceClient(srv.Client(), srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	req := connect.NewRequest(&services.PanelSubscribeRequest{})
	req.Header().Set("Authorization", "Bearer "+viewerTok)
	stream, err := client.Subscribe(ctx, req)
	if err != nil {
		t.Fatalf("Subscribe open: %v", err)
	}
	defer func() { _ = stream.Close() }()

	// Receiving the replayed ServerStats for srv-a1 guarantees Subscribe has
	// already registered on the bus before we publish live events (no sleeps).
	if !stream.Receive() || stream.Msg().GetServerStats().GetServerId() != "srv-a1" {
		t.Fatalf("expected replayed ServerStats(srv-a1), got %+v err=%v", stream.Msg(), stream.Err())
	}

	// Publish unauthorized cross-tenant server events (MUST NOT be delivered!).
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerCreated{ServerCreated: &types.Server{Id: "srv-b-new", Name: "TenantB"}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerUpdated{ServerUpdated: &types.Server{Id: "srv-b-new", Name: "TenantB"}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerStatusChanged{ServerStatusChanged: &types.ServerStatusEvent{ServerId: "srv-b-new"}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerStats{ServerStats: &types.ServerStats{ServerId: "srv-b-new", Players: 12}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerDeleted{ServerDeleted: "srv-b-new"}})

	// Publish unauthorized cross-tenant group event (MUST NOT be delivered!).
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupCreated{GroupCreated: &types.ServerGroup{Id: "grp-b-new", Name: "TenantBGrp"}}})

	// Publish authorized events for tenant A (MUST be delivered!).
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerCreated{ServerCreated: &types.Server{Id: "srv-a-new", Name: "TenantA"}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupCreated{GroupCreated: &types.ServerGroup{Id: "grp-a-new", Name: "TenantAGrp"}}})

	// Expect ONLY srv-a-new followed by grp-a-new.
	if !stream.Receive() {
		t.Fatalf("expected srv-a-new event, err=%v", stream.Err())
	}
	if got := stream.Msg().GetServerCreated().GetId(); got != "srv-a-new" {
		t.Fatalf("cross-tenant leak or wrong event! got %+v, want ServerCreated(srv-a-new)", stream.Msg())
	}

	if !stream.Receive() {
		t.Fatalf("expected grp-a-new event, err=%v", stream.Err())
	}
	if got := stream.Msg().GetGroupCreated().GetId(); got != "grp-a-new" {
		t.Fatalf("cross-tenant leak or wrong group event! got %+v, want GroupCreated(grp-a-new)", stream.Msg())
	}

	// Revoke tenant-a's access to srv-a1 and grant access to srv-a2 mid-stream:
	// ServerUpdated must evict srv-a1 and admit srv-a2.
	stub.mu.Lock()
	delete(stub.srvAccess, viewerID+":srv-a1")
	stub.srvAccess[viewerID+":srv-a2"] = db.GetServerAccessContextRow{ServerOwnerID: &viewerID}
	stub.mu.Unlock()
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerUpdated{ServerUpdated: &types.Server{Id: "srv-a1", Name: "Revoked"}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerStats{ServerStats: &types.ServerStats{ServerId: "srv-a1", Players: 9}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerUpdated{ServerUpdated: &types.Server{Id: "srv-a2", Name: "NewlyGranted"}}})

	if !stream.Receive() {
		t.Fatalf("expected ServerUpdated(srv-a2), err=%v", stream.Err())
	}
	if got := stream.Msg().GetServerUpdated().GetId(); got != "srv-a2" {
		t.Fatalf("expected ServerUpdated(srv-a2) after revocation/grant, got %+v", stream.Msg())
	}

	// GroupUpdated: unauthorized grp-b-new dropped; newly granted grp-a2 delivered; revoked grp-a1 dropped.
	stub.mu.Lock()
	stub.grpAccess[viewerID+":grp-a2"] = db.GetGroupAccessContextRow{OwnerID: &viewerID}
	stub.mu.Unlock()
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{Id: "grp-b-new", Name: "TenantB"}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{Id: "grp-a1", Name: "RevokedGrp"}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{Id: "grp-a2", Name: "GrantedGrp"}}})

	if !stream.Receive() {
		t.Fatalf("expected GroupUpdated(grp-a2), err=%v", stream.Err())
	}
	if got := stream.Msg().GetGroupUpdated().GetId(); got != "grp-a2" {
		t.Fatalf("expected GroupUpdated(grp-a2), got %+v", stream.Msg())
	}

	// Sentinel ServerDeleted(srv-a-new) + GroupDeleted(grp-a-new) prune ACL sets cleanly.
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerDeleted{ServerDeleted: "srv-a-new"}})
	if !stream.Receive() {
		t.Fatalf("expected sentinel ServerDeleted(srv-a-new), err=%v", stream.Err())
	}
	if got := stream.Msg().GetServerDeleted(); got != "srv-a-new" {
		t.Fatalf("expected ServerDeleted(srv-a-new), got %+v", stream.Msg())
	}

	// Subsequent stats for deleted srv-a-new are pruned and dropped.
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerStats{ServerStats: &types.ServerStats{ServerId: "srv-a-new", Players: 1}}})
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupDeleted{GroupDeleted: "grp-a-new"}})
	if !stream.Receive() {
		t.Fatalf("expected sentinel GroupDeleted(grp-a-new), err=%v", stream.Err())
	}
	if got := stream.Msg().GetGroupDeleted(); got != "grp-a-new" {
		t.Fatalf("expected GroupDeleted(grp-a-new), got %+v", stream.Msg())
	}
	cancel()
}

func TestReconcileLivePanelAclGuards(t *testing.T) {
	svc := &Service{}
	acl := &panelAcl{
		canReadServers:   false,
		canReadGroups:    false,
		allowedServerIDs: map[string]struct{}{},
		allowedGroupIDs:  map[string]struct{}{},
	}
	// Early-return branches when subscriber lacks read permission or has allServers/allGroups.
	for _, ev := range []*services.PanelEvent{
		{Event: &services.PanelEvent_ServerCreated{ServerCreated: &types.Server{Id: "s1"}}},
		{Event: &services.PanelEvent_ServerUpdated{ServerUpdated: &types.Server{Id: "s1"}}},
		{Event: &services.PanelEvent_GroupCreated{GroupCreated: &types.ServerGroup{Id: "g1"}}},
		{Event: &services.PanelEvent_GroupUpdated{GroupUpdated: &types.ServerGroup{Id: "g1"}}},
	} {
		svc.reconcileLivePanelAcl(context.Background(), "u1", ev, acl)
	}
	if len(acl.allowedServerIDs) != 0 || len(acl.allowedGroupIDs) != 0 {
		t.Fatal("expected no ACL mutations when read permissions are false")
	}
}
