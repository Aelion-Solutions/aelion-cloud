package sftp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type w3SftpDB struct {
	sfStubDB
	errBySQL     map[string]error
	accessBySrv  map[string]db.GetServerAccessContextRow
	accessErrSrv map[string]error
	deletedAccts []string
	failNthQuery map[string]int
	queryCounts  map[string]int
}

func (d *w3SftpDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			if d.failNthQuery != nil {
				if want, ok := d.failNthQuery[sub]; ok {
					if d.queryCounts == nil {
						d.queryCounts = map[string]int{}
					}
					d.queryCounts[sub]++
					if d.queryCounts[sub] != want {
						continue
					}
				}
			}
			return err
		}
	}
	return nil
}

func (d *w3SftpDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := d.matchErr(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	if strings.Contains(sql, "DeleteSftpNodeAccount") && !strings.Contains(sql, "ByUserID") && len(args) > 0 {
		id := args[0].(string)
		d.mu.Lock()
		d.deletedAccts = append(d.deletedAccts, id)
		for k, v := range d.accts {
			if v.ID == id {
				delete(d.accts, k)
			}
		}
		d.mu.Unlock()
	}
	return d.sfStubDB.Exec(ctx, sql, args...)
}

func (d *w3SftpDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := d.matchErr(sql); err != nil {
		return nil, err
	}
	return d.sfStubDB.Query(ctx, sql, args...)
}

func (d *w3SftpDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := d.matchErr(sql); err != nil {
		return sfRow{scan: func(...any) error { return err }}
	}
	if strings.Contains(sql, "GetUserRoleAndPermissions") {
		slug := d.userRoleSlug
		perms := []byte(`[]`)
		if slug == "admin" {
			perms = []byte(`["*"]`)
		}
		row := db.GetUserRoleAndPermissionsRow{RoleSlug: &slug, Permissions: perms}
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(row, dest) }}
	}
	if strings.Contains(sql, "GetServerAccessContext") {
		uid, _ := args[0].(string)
		srvID := ""
		if len(args) >= 2 {
			srvID, _ = args[1].(string)
		}
		if err := d.accessErrSrv[srvID]; err != nil {
			return sfRow{scan: func(...any) error { return err }}
		}
		if uid == "u-empty" {
			return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		row, ok := d.accessBySrv[srvID]
		if !ok {
			return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(row, dest) }}
	}
	return d.sfStubDB.QueryRow(ctx, sql, args...)
}

func TestW3FoldersEdgeCases(t *testing.T) {
	if got := sanitizeUsername("!!!@@@###"); got != "user" {
		t.Fatalf("sanitizeUsername symbols = %q, want user", got)
	}
	if got := sanitizeUsername("a!!!b"); got != "a-b" {
		t.Fatalf("sanitizeUsername consecutive = %q, want a-b", got)
	}
	longName := strings.Repeat("a", 40)
	if got := sanitizeUsername(longName); len(got) != 24 {
		t.Fatalf("sanitizeUsername truncated len = %d, want 24", len(got))
	}

	if got := sanitizeFolder(".."); got != "server" {
		t.Fatalf("sanitizeFolder dots = %q, want server", got)
	}
	if got := sanitizeFolder("a///b"); got != "a-b" {
		t.Fatalf("sanitizeFolder consecutive seps = %q, want a-b", got)
	}
	if got := sanitizeFolder(strings.Repeat("x", 80)); len(got) != 64 {
		t.Fatalf("sanitizeFolder >64 len = %d, want 64", len(got))
	}
	if got := sanitizeFolder(strings.Repeat(" ", 64) + "a"); got != "a" {
		t.Fatalf("sanitizeFolder leading spaces = %q, want a", got)
	}

	// assignFolders collision where two servers share both name and shortID -> appends "-x".
	assigned := assignFolders([]namedServer{
		{ID: "sameid123456-aaaa", Name: "Lobby", Writable: true},
		{ID: "sameid123456-bbbb", Name: "Lobby", Writable: false},
	})
	if len(assigned) != 2 || assigned[0].Folder == assigned[1].Folder || !strings.HasSuffix(assigned[1].Folder, "-x") {
		t.Fatalf("assignFolders collision: %+v", assigned)
	}

	if got := firstNonEmpty("", "   ", "chosen", "later"); got != "chosen" {
		t.Fatalf("firstNonEmpty = %q, want chosen", got)
	}
	if got := firstNonEmpty("", "  "); got != "" {
		t.Fatalf("firstNonEmpty empty = %q, want empty", got)
	}
}

func TestW3SFTPServiceErrorAndAccessPaths(t *testing.T) {
	applog.InitTest()
	opLevel := db.ServerAccessLevelOPERATOR
	viewerLevel := db.ServerAccessLevelVIEWER

	makeSvc := func(stub *w3SftpDB, roleSlug string, daemonRespond func(ev *services.ControlEvent) *services.ControlResponse) (*Service, *heartbeats.Cache) {
		stub.userRoleSlug = roleSlug
		q := db.New(stub)
		st := &store.Store{Queries: q}
		reg := sessionregistry.New()
		mgr := nodessvc.NewManager(reg, q, nil, 0)
		nodeSvc := nodessvc.NewService(st, mgr, nil, nil, nil, nil, nil)
		hb := heartbeats.NewCache()
		svc := New(st, nodeSvc, hb)
		svc.syncDebounce = 5 * time.Millisecond
		svc.SetAccess(serverssvc.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: roleSlug})))
		if daemonRespond != nil {
			reg.Register("n1", func(ev *services.ControlEvent) error {
				resp := daemonRespond(ev)
				resp.CorrelationId = ev.GetCorrelationId()
				go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
					Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
				})
				return nil
			}, func() {})
		}
		return svc, hb
	}

	ctx := context.Background()

	// 1. Non-admin access filtering: operator (writable), viewer (ro), denied (excluded).
	stub := &w3SftpDB{
		sfStubDB: sfStubDB{
			creds: map[string]db.UserSftpCredential{
				"u1": {UserID: "u1", PasswordHash: "h1", Enabled: true},
			},
			accts: map[string]db.UserSftpNodeAccount{
				"u1:n-stale": {ID: "acct-stale", UserID: "u1", NodeID: "n-stale", Username: "bob-stale"},
			},
			nodes: []db.Node{
				{ID: "n1", Name: "Node 1", Hostname: "localhost"},
				{ID: "n2", Name: "Empty Node", Hostname: "empty.example.com"},
			},
			eligibleByNode: map[string][]db.ListSftpEligibleServersByNodeIDRow{
				"n1": {
					{ID: "srv-op", Name: "OpSrv"},
					{ID: "srv-vw", Name: "ViewSrv"},
					{ID: "srv-no", Name: "NoAccess"},
				},
			},
			serversByID: map[string]db.Server{
				"srv-op": {ID: "srv-op", Name: "OpSrv", NodeID: "n1"},
				"srv-no": {ID: "srv-no", Name: "NoAccess", NodeID: "n1"},
			},
			usersByID: map[string]db.User{"u1": {ID: "u1", Username: "bob", IsActive: true}},
		},
		accessBySrv: map[string]db.GetServerAccessContextRow{
			"srv-op": {ServerMemberLevel: &opLevel},
			"srv-vw": {ServerMemberLevel: &viewerLevel},
		},
	}

	// Daemon unavailable -> ignoreUnavailable allows GetAccount & GetForServer to succeed gracefully!
	svc, _ := makeSvc(stub, "member", nil)
	acct, svcErr := svc.GetAccount(ctx, "u1")
	if svcErr != nil || !acct.Enabled || len(acct.Nodes) != 1 {
		t.Fatalf("GetAccount non-admin: %+v err=%+v", acct, svcErr)
	}
	if len(acct.Nodes[0].Servers) != 2 || !acct.Nodes[0].Servers[0].Writable || acct.Nodes[0].Servers[1].Writable {
		t.Fatalf("unexpected non-admin jails: %+v", acct.Nodes[0].Servers)
	}
	// Stale account on n-stale should have been deleted.
	if len(stub.deletedAccts) != 1 || stub.deletedAccts[0] != "acct-stale" {
		t.Fatalf("expected stale account deleted, got %v", stub.deletedAccts)
	}
	// Hostname "localhost" resolves to 127.0.0.1.
	if acct.Nodes[0].Host != "127.0.0.1" {
		t.Fatalf("expected localhost fallback 127.0.0.1, got %q", acct.Nodes[0].Host)
	}

	// GetForServer when user lacks access to that specific server -> Enabled=false, no error.
	noAccessInfo, svcErr := svc.GetForServer(ctx, "u1", "srv-no")
	if svcErr != nil || noAccessInfo.Enabled {
		t.Fatalf("GetForServer no access: %+v err=%+v", noAccessInfo, svcErr)
	}

	// Disabled credential -> GetAccount returns Enabled=false.
	stub.creds["u1"] = db.UserSftpCredential{UserID: "u1", PasswordHash: "h1", Enabled: false}
	disabledAcct, svcErr := svc.GetAccount(ctx, "u1")
	if svcErr != nil || disabledAcct.Enabled {
		t.Fatalf("GetAccount disabled: %+v err=%+v", disabledAcct, svcErr)
	}
	stub.creds["u1"] = db.UserSftpCredential{UserID: "u1", PasswordHash: "h1", Enabled: true}

	// Non-admin with nil access service returns zero jails.
	svc.SetAccess(nil)
	jails, svcErr := svc.jailsForUserOnNode(ctx, "u1", "n1")
	if svcErr != nil || len(jails) != 0 {
		t.Fatalf("nil access jails: %+v err=%+v", jails, svcErr)
	}
	svc.SetAccess(serverssvc.NewAccessService(&store.Store{Queries: db.New(stub)}, roles.NewStaticService(roles.Role{ID: "r1", Slug: "member"})))

	// 2. Daemon returning Success=false produces INTERNAL_ERROR (not ignored by ignoreUnavailable).
	diskFull := "disk full"
	errSvc, _ := makeSvc(stub, "member", func(*services.ControlEvent) *services.ControlResponse {
		return &services.ControlResponse{Success: false, Error: &diskFull}
	})
	if _, err := errSvc.GetForServer(ctx, "u1", "srv-op"); err == nil || err.Code != "INTERNAL_ERROR" || err.Message != "disk full" {
		t.Fatalf("expected daemon failure error, got %+v", err)
	}
	if _, err := errSvc.GetAccount(ctx, "u1"); err == nil || err.Code != "INTERNAL_ERROR" {
		t.Fatalf("expected syncUserAccounts daemon error, got %+v", err)
	}

	// 3. SyncNode edge cases: nil nodes / empty nodeID, stale existing cleanup, cred with 0 jails cleanup, DB errors.
	nilNodeSvc := New(&store.Store{Queries: db.New(stub)}, nil, nil)
	nilNodeSvc.SyncNode(ctx, "n1")
	nilNodeSvc.pushRevoke(ctx, "n1", "u")
	if err := nilNodeSvc.pushUpsert(ctx, "n1", "h", "u", nil); err == nil || err.Code != "FILE_NODE_UNAVAILABLE" {
		t.Fatalf("nil nodes pushUpsert = %+v", err)
	}
	// nodeConnectionWithNode when name is empty & jails == nil
	nc := nilNodeSvc.nodeConnectionWithNode(ctx, db.Node{ID: "missing-node"}, "usr", nil)
	if nc.NodeName != "missing-node" || nc.Host != "127.0.0.1" || nc.Servers == nil {
		t.Fatalf("nodeConnectionWithNode fallback: %+v", nc)
	}

	stub.creds["u-empty"] = db.UserSftpCredential{UserID: "u-empty", PasswordHash: "h2", Enabled: true}
	stub.accts["u-empty:n1"] = db.UserSftpNodeAccount{ID: "acct-empty", UserID: "u-empty", NodeID: "n1", Username: "empty-u"}
	stub.accts["u-ghost:n1"] = db.UserSftpNodeAccount{ID: "acct-ghost", UserID: "u-ghost", NodeID: "n1", Username: "ghost-u"}
	stub.deletedAccts = nil
	okSvc, _ := makeSvc(stub, "member", func(*services.ControlEvent) *services.ControlResponse {
		return &services.ControlResponse{Success: true}
	})
	okSvc.SyncNode(ctx, "")
	okSvc.SyncNode(ctx, "n1")
	okSvc.waitSync()
	if len(stub.deletedAccts) < 2 {
		t.Fatalf("expected stale & empty-jail accounts deleted in SyncNode, got %v", stub.deletedAccts)
	}

	// TouchLastUsed when account does not exist.
	okSvc.TouchLastUsed(ctx, "n1", "nonexistent-user")

	// 4. DB error injection across service methods.
	dbErr := errors.New("boom")
	errCases := []struct {
		name string
		sql  string
		fn   func() *common.ServiceError
	}{
		{"GetAccount_GetCred", "GetSftpCredentials", func() *common.ServiceError { _, e := okSvc.GetAccount(ctx, "u1"); return e }},
		{"Enable_Upsert", "UpsertSftpCredentials", func() *common.ServiceError { _, e := okSvc.Enable(ctx, "u1"); return e }},
		{"Enable_Sync", "ListNodes", func() *common.ServiceError { _, e := okSvc.Enable(ctx, "u1"); return e }},
		{"Rotate_GetCred", "GetSftpCredentials", func() *common.ServiceError { _, e := okSvc.Rotate(ctx, "u1"); return e }},
		{"Rotate_Upsert", "UpsertSftpCredentials", func() *common.ServiceError { _, e := okSvc.Rotate(ctx, "u1"); return e }},
		{"Rotate_Sync", "ListNodes", func() *common.ServiceError { _, e := okSvc.Rotate(ctx, "u1"); return e }},
		{"Revoke_List", "ListSftpNodeAccountsByUserID", func() *common.ServiceError { return okSvc.Revoke(ctx, "u1") }},
		{"Revoke_DelAccts", "DeleteSftpNodeAccountsByUserID", func() *common.ServiceError { return okSvc.Revoke(ctx, "u1") }},
		{"Revoke_DelCred", "DeleteSftpCredentials", func() *common.ServiceError { return okSvc.Revoke(ctx, "u1") }},
		{"GetForServer_Srv", "GetServerByID", func() *common.ServiceError { _, e := okSvc.GetForServer(ctx, "u1", "srv-op"); return e }},
		{"GetForServer_Cred", "GetSftpCredentials", func() *common.ServiceError { _, e := okSvc.GetForServer(ctx, "u1", "srv-op"); return e }},
		{"GetForServer_Jails", "ListSftpEligibleServersByNodeID", func() *common.ServiceError { _, e := okSvc.GetForServer(ctx, "u1", "srv-op"); return e }},
		{"GetForServer_Ensure", "GetSftpNodeAccount", func() *common.ServiceError { _, e := okSvc.GetForServer(ctx, "u1", "srv-op"); return e }},
		{"SyncUser_ListAccts", "ListSftpNodeAccountsByUserID", func() *common.ServiceError { _, e := okSvc.GetAccount(ctx, "u1"); return e }},
		{"Jails_IsAdmin", "GetUserRoleAndPermissions", func() *common.ServiceError { _, e := okSvc.jailsForUserOnNode(ctx, "u1", "n1"); return e }},
		{"Ensure_GetUser", "GetUserByID", func() *common.ServiceError { _, e := okSvc.ensureNodeAccount(ctx, "u-new", "n1"); return e }},
		{"Ensure_Create", "CreateSftpNodeAccount", func() *common.ServiceError {
			stub.usersByID["u-new"] = db.User{ID: "u-new", Username: "newbie"}
			_, e := okSvc.ensureNodeAccount(ctx, "u-new", "n1")
			return e
		}},
	}
	for _, tc := range errCases {
		stub.errBySQL = map[string]error{tc.sql: dbErr}
		if e := tc.fn(); e == nil || e.Code != "INTERNAL_ERROR" {
			t.Fatalf("%s: expected INTERNAL_ERROR, got %+v", tc.name, e)
		}
	}
	// EffectiveLevel error branch inside jailsForUserOnNode (single query per server).
	stub.errBySQL = nil
	stub.accessErrSrv = map[string]error{"srv-op": dbErr}
	if _, e := okSvc.jailsForUserOnNode(ctx, "u1", "n1"); e == nil || e.Code != "INTERNAL_ERROR" {
		t.Fatalf("EffectiveLevel err: %+v", e)
	}
	stub.accessErrSrv = nil

	// SyncNode DB error early returns (syncNodeOnce runs directly under bounded context).
	stub.errBySQL = map[string]error{"ListEnabledSftpCredentials": dbErr}
	okSvc.syncNodeOnce(ctx, "n1")
	stub.errBySQL = map[string]error{"ListEnabledSftpNodeAccountsByNodeID": dbErr}
	okSvc.syncNodeOnce(ctx, "n1")
	stub.errBySQL = map[string]error{"ListSftpEligibleServersByNodeID": dbErr}
	okSvc.syncNodeOnce(ctx, "n1")
	stub.errBySQL = map[string]error{"GetSftpNodeAccount": dbErr}
	okSvc.syncNodeOnce(ctx, "n1")
}
