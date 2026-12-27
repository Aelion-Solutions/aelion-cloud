package sftp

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

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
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
	mu                     sync.Mutex
	creds                  map[string]db.UserSftpCredential
	accts                  map[string]db.UserSftpNodeAccount
	nodes                  []db.Node
	eligibleByNode         map[string][]db.ListSftpEligibleServersByNodeIDRow
	serversByID            map[string]db.Server
	usersByID              map[string]db.User
	userRoleSlug           string
	touchCount             int
	eligibleServersQueries int
	getNodeByIDCtx         context.Context
	errOn                  map[string]error
}

func (d *sfStubDB) matchErr(sql string) error {
	for k, err := range d.errOn {
		if strings.Contains(sql, k) {
			return err
		}
	}
	return nil
}

func (d *sfStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.matchErr(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	if strings.Contains(sql, "TouchSftpCredentialsLastUsed") {
		d.touchCount++
	}
	if strings.Contains(sql, "DeleteSftpCredentials") && len(args) > 0 {
		delete(d.creds, args[0].(string))
	}
	if strings.Contains(sql, "DeleteSftpNodeAccountsByUserID") {
		d.accts = map[string]db.UserSftpNodeAccount{}
	} else if strings.Contains(sql, "DeleteSftpNodeAccount") && len(args) > 0 {
		id, _ := args[0].(string)
		for k, a := range d.accts {
			if a.ID == id {
				delete(d.accts, k)
			}
		}
	}
	return pgconn.CommandTag{}, nil
}

func (d *sfStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.matchErr(sql); err != nil {
		return nil, err
	}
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
		d.eligibleServersQueries++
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

func (d *sfStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.matchErr(sql); err != nil {
		return sfRow{scan: func(...any) error { return err }}
	}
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
		d.getNodeByIDCtx = ctx
		if ctx != nil && ctx.Err() != nil {
			err := ctx.Err()
			return sfRow{scan: func(...any) error { return err }}
		}
		for _, n := range d.nodes {
			if n.ID == strArg {
				node := n
				return sfRow{scan: func(dest ...any) error { return scanSftpStruct(node, dest) }}
			}
		}
		return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetUserAuthStatus"):
		u, ok := d.usersByID[strArg]
		if !ok {
			return sfRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		active := u.IsActive
		return sfRow{scan: func(dest ...any) error {
			*(dest[0].(*bool)) = active
			return nil
		}}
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
		usersByID:    map[string]db.User{"u1": {ID: "u1", Username: "alice", IsActive: true}},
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
	svc.syncDebounce = 5 * time.Millisecond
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
	var syncCalls atomic.Int32
	reg.Register("n1", func(ev *services.ControlEvent) error {
		if _, ok := ev.GetEvent().(*services.ControlEvent_SyncSftpAccounts); ok {
			syncCalls.Add(1)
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
	svc.waitSync()
	if syncCalls.Load() != 1 {
		t.Fatalf("SyncNode calls = %d, want 1", syncCalls.Load())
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
	if h, p, _, _ := svc.resolveHostPort(ctx, ""); h != "127.0.0.1" || p != 2222 {
		t.Fatalf("empty resolveHostPort: %s:%d", h, p)
	}
}

func TestSFTPSyncNodeAsyncDebouncedCoalescedAndBounded(t *testing.T) {
	applog.InitTest()
	stub := &sfStubDB{
		creds: map[string]db.UserSftpCredential{
			"u1": {UserID: "u1", PasswordHash: "h1", Enabled: true},
			"u2": {UserID: "u2", PasswordHash: "h2", Enabled: true},
			"u3": {UserID: "u3", PasswordHash: "h3", Enabled: true},
		},
		accts: map[string]db.UserSftpNodeAccount{},
		nodes: []db.Node{
			{ID: "n1", Name: "Node 1", Hostname: "n1.example.com"},
			{ID: "n2", Name: "Node 2", Hostname: "n2.example.com"},
			{ID: "n3", Name: "Node 3", Hostname: "n3.example.com"},
			{ID: "n4", Name: "Node 4", Hostname: "n4.example.com"},
			{ID: "n5", Name: "Node 5", Hostname: "n5.example.com"},
			{ID: "n6", Name: "Node 6", Hostname: "n6.example.com"},
		},
		eligibleByNode: map[string][]db.ListSftpEligibleServersByNodeIDRow{
			"n1": {{ID: "s1", Name: "Lobby"}},
			"n2": {{ID: "s2", Name: "Lobby"}},
			"n3": {{ID: "s3", Name: "Lobby"}},
			"n4": {{ID: "s4", Name: "Lobby"}},
			"n5": {{ID: "s5", Name: "Lobby"}},
			"n6": {{ID: "s6", Name: "Lobby"}},
		},
		usersByID: map[string]db.User{
			"u1": {ID: "u1", Username: "u1"},
			"u2": {ID: "u2", Username: "u2"},
			"u3": {ID: "u3", Username: "u3"},
		},
		userRoleSlug: "admin",
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodessvc.NewManager(reg, q, nil, 0)
	nodeSvc := nodessvc.NewService(st, mgr, nil, nil, nil, nil, nil)
	accessSvc := serverssvc.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "admin"}))

	var active atomic.Int32
	var maxActive atomic.Int32
	var n1Calls atomic.Int32
	firstN1Started := make(chan struct{}, 1)
	releaseFirstN1 := make(chan struct{})

	for _, n := range stub.nodes {
		nodeID := n.ID
		reg.Register(nodeID, func(ev *services.ControlEvent) error {
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			go func() {
				defer active.Add(-1)
				if nodeID == "n1" && n1Calls.Add(1) == 1 {
					select {
					case firstN1Started <- struct{}{}:
					default:
					}
					<-releaseFirstN1
				} else {
					time.Sleep(15 * time.Millisecond)
				}
				reg.HandleDaemonEvent(nodeID, &services.DaemonEvent{
					Event: &services.DaemonEvent_ControlResponse{
						ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
					},
				})
			}()
			return nil
		}, func() {})
	}

	svc := New(st, nodeSvc, nil)
	svc.syncDebounce = 10 * time.Millisecond
	svc.SetAccess(accessSvc)
	ctx := context.Background()

	// 1. Burst calls on n1 before debounce fires coalesce into 1 pass and return non-blocking.
	start := time.Now()
	svc.SyncNode(ctx, "n1")
	svc.SyncNode(ctx, "n1")
	svc.SyncNode(ctx, "n1")
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("SyncNode blocked caller for %v", elapsed)
	}

	// Wait until pass 1 is actively in-flight, then trigger 2 more SyncNode("n1") calls -> coalesced into 1 dirty rerun.
	select {
	case <-firstN1Started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first n1 sync")
	}
	svc.SyncNode(ctx, "n1")
	svc.SyncNode(ctx, "n1")
	close(releaseFirstN1)
	svc.waitSync()

	if got := n1Calls.Load(); got != 2 {
		t.Fatalf("expected 2 total passes for n1 (1 initial + 1 dirty rerun), got %d", got)
	}

	// 2. Verify ListSftpEligibleServersByNodeID was queried ONCE per pass (2 total across 3 users, not 6!).
	stub.mu.Lock()
	eligibleQueries := stub.eligibleServersQueries
	stub.mu.Unlock()
	if eligibleQueries != 2 {
		t.Fatalf("expected 2 ListSftpEligibleServersByNodeID queries (1 per pass), got %d", eligibleQueries)
	}

	// 3. Fan out across 6 nodes simultaneously and verify concurrency is bounded to <= maxConcurrentNodeSyncs (4).
	maxActive.Store(0)
	for _, n := range stub.nodes {
		svc.SyncNode(ctx, n.ID)
	}
	svc.waitSync()
	if peak := maxActive.Load(); peak > maxConcurrentNodeSyncs {
		t.Fatalf("peak concurrent node syncs = %d, want <= %d", peak, maxConcurrentNodeSyncs)
	}

	// 4. resolveHostPort forwards caller context (not context.Background()).
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	host, _, _, _ := svc.resolveHostPort(cancelledCtx, "n1")
	if host != "127.0.0.1" {
		t.Fatalf("expected fallback 127.0.0.1 when caller ctx cancelled, got %q", host)
	}
	stub.mu.Lock()
	lookupCtx := stub.getNodeByIDCtx
	stub.mu.Unlock()
	if lookupCtx == nil || lookupCtx.Err() == nil {
		t.Fatal("expected resolveHostPort to propagate caller context cancellation to GetNodeByID")
	}
}
