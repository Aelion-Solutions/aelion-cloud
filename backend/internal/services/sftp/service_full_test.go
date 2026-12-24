package sftp

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanSftpStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type sfRow struct{ scan func(...any) error }

func (r sfRow) Scan(dest ...any) error { return r.scan(dest...) }

type sfRows struct {
	items []any
	idx   int
}

func (r *sfRows) Close()                                       {}
func (r *sfRows) Err() error                                   { return nil }
func (r *sfRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *sfRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *sfRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *sfRows) Scan(dest ...any) error { return scanSftpStruct(r.items[r.idx-1], dest) }
func (r *sfRows) Values() ([]any, error) { return nil, nil }
func (r *sfRows) RawValues() [][]byte    { return nil }
func (r *sfRows) Conn() *pgx.Conn        { return nil }

type sfStubDB struct {
	creds          map[string]db.UserSftpCredential
	accts          map[string]db.UserSftpNodeAccount
	nodes          []db.Node
	eligibleByNode map[string][]db.ListSftpEligibleServersByNodeIDRow
	serversByID    map[string]db.Server
	usersByID      map[string]db.User
	userRoleSlug   string
	touchCount     int
}

func (d *sfStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "TouchSftpCredentialsLastUsed") {
		d.touchCount++
	}
	if strings.Contains(sql, "DeleteSftpCredentials") && len(args) > 0 {
		delete(d.creds, args[0].(string))
	}
	if strings.Contains(sql, "DeleteSftpNodeAccountsByUserID") {
		d.accts = map[string]db.UserSftpNodeAccount{}
	}
	return pgconn.CommandTag{}, nil
}

func (d *sfStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListNodes"):
		return &sfRows{items: toAny(d.nodes)}, nil
	case strings.Contains(sql, "ListSftpEligibleServersByNodeID"):
		return &sfRows{items: toAny(d.eligibleByNode[args[0].(string)])}, nil
	case strings.Contains(sql, "ListSftpNodeAccountsByUserID"):
		items := make([]any, 0, len(d.accts))
		for _, a := range d.accts {
			items = append(items, a)
		}
		return &sfRows{items: items}, nil
	case strings.Contains(sql, "ListEnabledSftpCredentials"):
		items := make([]any, 0, len(d.creds))
		for _, c := range d.creds {
			if c.Enabled {
				items = append(items, c)
			}
		}
		return &sfRows{items: items}, nil
	case strings.Contains(sql, "ListEnabledSftpNodeAccountsByNodeID"):
		items := make([]any, 0, len(d.accts))
		for _, a := range d.accts {
			items = append(items, db.ListEnabledSftpNodeAccountsByNodeIDRow{ID: a.ID, UserID: a.UserID, Username: a.Username})
		}
		return &sfRows{items: items}, nil
	default:
		return &sfRows{}, nil
	}
}

func (d *sfStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetSftpCredentials"):
		c, ok := d.creds[strArg]
		if !ok {
			return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(c, dest) }}
	case strings.Contains(sql, "UpsertSftpCredentials"):
		c := db.UserSftpCredential{UserID: args[0].(string), PasswordHash: args[1].(string), Enabled: true}
		d.creds[c.UserID] = c
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(c, dest) }}
	case strings.Contains(sql, "GetSftpNodeAccountByNodeUsername"):
		for _, a := range d.accts {
			if a.NodeID == args[0].(string) && a.Username == args[1].(string) {
				return sfRow{scan: func(dest ...any) error { return scanSftpStruct(a, dest) }}
			}
		}
		return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetSftpNodeAccount"):
		a, ok := d.accts[args[0].(string)+":"+args[1].(string)]
		if !ok {
			return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(a, dest) }}
	case strings.Contains(sql, "CreateSftpNodeAccount"):
		a := db.UserSftpNodeAccount{ID: args[0].(string), UserID: args[1].(string), NodeID: args[2].(string), Username: args[3].(string)}
		d.accts[a.UserID+":"+a.NodeID] = a
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(a, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.serversByID[strArg]
		if !ok {
			return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(s, dest) }}
	case strings.Contains(sql, "GetNodeByID"):
		for _, n := range d.nodes {
			if n.ID == strArg {
				return sfRow{scan: func(dest ...any) error { return scanSftpStruct(n, dest) }}
			}
		}
		return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetUserByID"):
		u, ok := d.usersByID[strArg]
		if !ok {
			return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(u, dest) }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		slug := d.userRoleSlug
		row := db.GetUserRoleAndPermissionsRow{RoleSlug: &slug, Permissions: []byte(`["*"]`)}
		return sfRow{scan: func(dest ...any) error { return scanSftpStruct(row, dest) }}
	default:
		return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestSFTPServiceLifecycle(t *testing.T) {
	applog.InitTest()
	stub := &sfStubDB{
		creds: map[string]db.UserSftpCredential{},
		accts: map[string]db.UserSftpNodeAccount{},
		nodes: []db.Node{{ID: "n1", Name: "Alpha", Hostname: "alpha.example.com"}},
		eligibleByNode: map[string][]db.ListSftpEligibleServersByNodeIDRow{
			"n1": {{ID: "srv-1", Name: "Lobby 1"}},
		},
		serversByID:  map[string]db.Server{"srv-1": {ID: "srv-1", Name: "Lobby 1", NodeID: "n1"}},
		usersByID:    map[string]db.User{"u1": {ID: "u1", Username: "alice"}},
		userRoleSlug: "admin",
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodessvc.NewManager(reg, q, nil, 0)
	nodeSvc := nodessvc.NewService(st, mgr, nil, nil, nil, nil, nil)
	hb := heartbeats.NewCache()
	hb.Set(&heartbeats.Snapshot{NodeID: "n1", PublicIP: "203.0.113.7", SFTPPort: 2022, SFTPListening: true, SFTPFingerprint: "SHA256:fp"})
	accessSvc := serverssvc.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "admin"}))

	svc := New(st, nodeSvc, hb)
	svc.SetAccess(accessSvc)
	ctx := context.Background()

	// Not enabled initially
	acct, svcErr := svc.GetAccount(ctx, "u1")
	if svcErr != nil || acct.Enabled {
		t.Fatalf("initial GetAccount: %+v err=%+v", acct, svcErr)
	}
	if _, err := svc.Rotate(ctx, "u1"); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("Rotate before enable: %+v", err)
	}
	// GetForServer when not enabled
	connInfo, svcErr := svc.GetForServer(ctx, "u1", "srv-1")
	if svcErr != nil || connInfo.Enabled || connInfo.Port != 2022 || connInfo.Host != "203.0.113.7" {
		t.Fatalf("GetForServer disabled: %+v err=%+v", connInfo, svcErr)
	}
	if _, err := svc.GetForServer(ctx, "u1", "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("GetForServer missing: %+v", err)
	}

	// Register live daemon
	var syncCalls int
	reg.Register("n1", func(ev *services.ControlEvent) error {
		if _, ok := ev.GetEvent().(*services.ControlEvent_SyncSftpAccounts); ok {
			syncCalls++
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})

	// Enable, GetAccount, GetForServer, Rotate, SyncNode, TouchLastUsed (with debounce), Revoke
	en, svcErr := svc.Enable(ctx, "u1")
	if svcErr != nil || !en.Enabled || len(en.Password) != 48 || len(en.Nodes) != 1 {
		t.Fatalf("Enable: %+v err=%+v", en, svcErr)
	}
	acct2, svcErr := svc.GetAccount(ctx, "u1")
	if svcErr != nil || !acct2.Enabled || len(acct2.Nodes) != 1 {
		t.Fatalf("GetAccount enabled: %+v err=%+v", acct2, svcErr)
	}
	ci, svcErr := svc.GetForServer(ctx, "u1", "srv-1")
	if svcErr != nil || !ci.Enabled || !ci.Writable || ci.Username == "" {
		t.Fatalf("GetForServer enabled: %+v err=%+v", ci, svcErr)
	}
	rot, svcErr := svc.Rotate(ctx, "u1")
	if svcErr != nil || rot.Password == en.Password {
		t.Fatalf("Rotate: %+v err=%+v", rot, svcErr)
	}
	svc.SyncNode(ctx, "n1")
	if syncCalls != 1 {
		t.Fatalf("SyncNode calls = %d, want 1", syncCalls)
	}

	// TouchLastUsed debounces second call within 1 minute
	svc.TouchLastUsed(ctx, "n1", ci.Username)
	svc.TouchLastUsed(ctx, "n1", ci.Username)
	if stub.touchCount != 1 {
		t.Fatalf("touchCount = %d, want 1 (debounced)", stub.touchCount)
	}
	svc.TouchLastUsed(ctx, "", "")

	if err := svc.Revoke(ctx, "u1"); err != nil {
		t.Fatalf("Revoke: %+v", err)
	}
	if h, p, _, _ := svc.resolveHostPort(""); h != "127.0.0.1" || p != 2222 {
		t.Fatalf("empty resolveHostPort: %s:%d", h, p)
	}
}
