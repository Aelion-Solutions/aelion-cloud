package panelservice

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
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

type apiKeyStubDB struct {
	keys      map[string]db.ApiKey
	users     map[string]db.GetUserWithRoleByIDRow
	userPerms map[string]db.GetUserRoleAndPermissionsRow
	servers   map[string]db.Server
	logs      []db.ConsoleLog
	srvAccess map[string]db.GetServerAccessContextRow
	touchErr  error
	keyErr    error
}

func (d *apiKeyStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "TouchAPIKey") && d.touchErr != nil {
		return pgconn.CommandTag{}, d.touchErr
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *apiKeyStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListLatestConsoleMessages") {
		items := make([]any, len(d.logs))
		for i, l := range d.logs {
			items[i] = l
		}
		return &panelRows{items: items}, nil
	}
	return &panelRows{}, nil
}

func (d *apiKeyStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		strArg, _ = args[0].(string)
	}
	switch {
	case strings.Contains(sql, "GetActiveAPIKeyByHash"):
		if d.keyErr != nil {
			return panelRow{scan: func(...any) error { return d.keyErr }}
		}
		row, ok := d.keys[strArg]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	case strings.Contains(sql, "GetUserWithRoleByID"):
		row, ok := d.users[strArg]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		row, ok := d.userPerms[strArg]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.servers[strArg]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(srv, dest) }}
	case strings.Contains(sql, "GetServerAccessContext"):
		key := args[0].(string) + ":" + args[1].(string)
		row, ok := d.srvAccess[key]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	case strings.Contains(sql, "GetMaxConsoleLogID"):
		return panelRow{scan: func(dest ...any) error { *dest[0].(*int64) = 1; return nil }}
	default:
		return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func encodeConnectJSONFrame(t *testing.T, payload any) []byte {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	var buf bytes.Buffer
	buf.WriteByte(0x00) // uncompressed data frame
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(raw)))
	buf.Write(lenBuf[:])
	buf.Write(raw)
	return buf.Bytes()
}

func TestPanelServiceAPIKeyAuthAndScopedPermissions(t *testing.T) {
	applog.InitTest()
	const jwtSecret = "panel-apikey-test-secret-32chars!!"

	adminSlug := "admin"
	adminRoleID := "r-admin"
	rawReadKey := "aelion_readkey1234567890abcdef"
	rawExecKey := "aelion_execkey1234567890abcdef"
	rawLogsKey := "aelion_logskey1234567890abcdef"
	rawInactiveKey := "aelion_deadkey1234567890abcdef"

	readHash := auth.HashAPIKey(auth.StripAPIKeyPrefix(rawReadKey))
	execHash := auth.HashAPIKey(auth.StripAPIKeyPrefix(rawExecKey))
	logsHash := auth.HashAPIKey(auth.StripAPIKeyPrefix(rawLogsKey))
	inactiveHash := auth.HashAPIKey(auth.StripAPIKeyPrefix(rawInactiveKey))

	stub := &apiKeyStubDB{
		keys: map[string]db.ApiKey{
			readHash:     {ID: "k-read", UserID: "u-admin", Permissions: []byte(`["servers.read"]`), IsActive: true},
			execHash:     {ID: "k-exec", UserID: "u-admin", Permissions: []byte(`["servers.execute"]`), IsActive: true},
			logsHash:     {ID: "k-logs", UserID: "u-admin", Permissions: []byte(`["logs.audit"]`), IsActive: true},
			inactiveHash: {ID: "k-dead", UserID: "u-disabled", Permissions: []byte(`["*"]`), IsActive: true},
		},
		users: map[string]db.GetUserWithRoleByIDRow{
			"u-admin":    {ID: "u-admin", Username: "admin", IsActive: true, RoleID: &adminRoleID, RoleSlug: &adminSlug},
			"u-disabled": {ID: "u-disabled", Username: "disabled", IsActive: false, RoleID: &adminRoleID, RoleSlug: &adminSlug},
		},
		userPerms: map[string]db.GetUserRoleAndPermissionsRow{
			"u-admin": {RoleSlug: &adminSlug, Permissions: []byte(`["*"]`)},
		},
		servers: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "Lobby", NodeID: "n1"},
		},
		logs: []db.ConsoleLog{
			{ID: 1, ServerID: "srv-1", Type: "STDOUT", Content: "Ready!", Timestamp: time.Now().UTC()},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	roleSvc := roles.NewService(st)
	accSvc := servers.NewAccessService(st, roleSvc)
	conSvc := console.New(q)
	stats := servers.NewStatsCache()
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	bus := eventbus.NewBus()
	auditLog := audit.New(st)

	svc := New(q, roleSvc, accSvc, conSvc, stats, mgr, bus, nil, auditLog)
	ic := NewJWTAuthInterceptor(jwtSecret).WithAuthBackend(q, nil, true)
	panelProc := "/" + cloudv2connect.PanelServiceName + "/SendConsoleCommand"

	t.Run("interceptor validates X-API-Key and rejects invalid/inactive/db-error", func(t *testing.T) {
		unary := ic.WrapUnary(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			p := PrincipalFromContext(ctx)
			if p == nil || p.Method != auth.MethodAPIKey {
				t.Fatalf("expected MethodAPIKey principal, got %+v", p)
			}
			if len(p.Permissions) != 1 || p.Permissions[0] != "servers.read" {
				t.Fatalf("expected exact scoped permissions [servers.read], got %v", p.Permissions)
			}
			return nil, nil
		})
		if _, err := unary(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: http.Header{"X-Api-Key": []string{rawReadKey}},
		}); err != nil {
			t.Fatalf("valid API key failed: %v", err)
		}

		// Invalid key -> Unauthenticated.
		if _, err := unary(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: http.Header{"X-Api-Key": []string{"aelion_bogus"}},
		}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("bogus key code = %v, want Unauthenticated", connect.CodeOf(err))
		}

		// Inactive user -> Unauthenticated.
		if _, err := unary(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: http.Header{"X-Api-Key": []string{rawInactiveKey}},
		}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("inactive user code = %v, want Unauthenticated", connect.CodeOf(err))
		}

		// DB failure -> Internal.
		stub.keyErr = errors.New("db down")
		if _, err := unary(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: http.Header{"X-Api-Key": []string{rawReadKey}},
		}); connect.CodeOf(err) != connect.CodeInternal {
			t.Fatalf("db err code = %v, want Internal", connect.CodeOf(err))
		}
		stub.keyErr = nil
	})

	t.Run("scoped API key does NOT inherit admin role permissions on Subscribe, SendConsoleCommand, SubscribeLogs", func(t *testing.T) {
		readCtx, err := ic.authenticate(context.Background(), http.Header{"X-Api-Key": []string{rawReadKey}})
		if err != nil {
			t.Fatalf("authenticate readKey: %v", err)
		}
		execCtx, err := ic.authenticate(context.Background(), http.Header{"X-Api-Key": []string{rawExecKey}})
		if err != nil {
			t.Fatalf("authenticate execKey: %v", err)
		}
		logsCtx, err := ic.authenticate(context.Background(), http.Header{"X-Api-Key": []string{rawLogsKey}})
		if err != nil {
			t.Fatalf("authenticate logsKey: %v", err)
		}

		// Read-only key owned by admin: Subscribe ACL must ONLY allow servers, NOT nodes/groups/jobs!
		user, _ := UserFromContext(readCtx)
		acl, err := svc.resolvePanelSubscribeAcl(readCtx, user, &services.PanelSubscribeRequest{})
		if err != nil {
			t.Fatalf("resolvePanelSubscribeAcl: %v", err)
		}
		if !acl.canReadServers || acl.canReadNodes || acl.canReadGroups || acl.includeJobs || acl.includeAllJobs {
			t.Fatalf("scoped read key leaked extra permissions: %+v", acl)
		}
		// Requesting includeJobs with servers.read-only key -> PermissionDenied!
		if _, err := svc.resolvePanelSubscribeAcl(readCtx, user, &services.PanelSubscribeRequest{IncludeJobs: true}); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Fatalf("expected PermissionDenied for jobs on read-only key, got %v", err)
		}

		// Read-only key can open console (viewer access + servers.read) but CANNOT send console commands!
		accOpen, err := svc.getConsoleAccessContext(readCtx, user, "srv-1", http.Header{}, true)
		if err != nil || !accOpen.allowed {
			t.Fatalf("expected OpenConsole allowed for servers.read key, got %+v err=%v", accOpen, err)
		}
		accCmdDenied, err := svc.getConsoleAccessContext(readCtx, user, "srv-1", http.Header{}, false)
		if err != nil || accCmdDenied.allowed {
			t.Fatalf("expected SendConsoleCommand denied for servers.read key, got %+v err=%v", accCmdDenied, err)
		}

		// servers.execute key CAN send console command (with operator access) and CANNOT open read-only console!
		execUser, _ := UserFromContext(execCtx)
		accCmdOK, err := svc.getConsoleAccessContext(execCtx, execUser, "srv-1", http.Header{}, false)
		if err != nil || !accCmdOK.allowed {
			t.Fatalf("expected SendConsoleCommand allowed for servers.execute key, got %+v err=%v", accCmdOK, err)
		}
		accOpenDenied, err := svc.getConsoleAccessContext(execCtx, execUser, "srv-1", http.Header{}, true)
		if err != nil || accOpenDenied.allowed {
			t.Fatalf("expected OpenConsole denied for execute-only key, got %+v err=%v", accOpenDenied, err)
		}

		// logs.audit key passes SubscribeLogs permission check; servers.read key fails it.
		logsUser, _ := UserFromContext(logsCtx)
		okLogs, err := svc.hasAnyCallerPermission(logsCtx, logsUser, "logs.read", "logs.audit")
		if err != nil || !okLogs {
			t.Fatalf("expected logs.audit key allowed for SubscribeLogs")
		}
		okNoLogs, err := svc.hasAnyCallerPermission(readCtx, user, "logs.read", "logs.audit")
		if err != nil || okNoLogs {
			t.Fatalf("expected servers.read key denied for SubscribeLogs")
		}
	})

	t.Run("Connect-RPC application/connect+json streaming works natively with X-API-Key (socket-free)", func(t *testing.T) {
		mux := http.NewServeMux()
		path, handler := cloudv2connect.NewPanelServiceHandler(svc, connect.WithInterceptors(ic))
		mux.Handle(path, handler)

		// OpenConsole with servers.read API key using application/connect+json framing!
		// Cancel context right after history frame is written using a custom cancelling ResponseWriter.
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		frame := encodeConnectJSONFrame(t, map[string]any{"serverId": "srv-1"})
		req := httptest.NewRequest(http.MethodPost, "/"+cloudv2connect.PanelServiceName+"/OpenConsole", bytes.NewReader(frame)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/connect+json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("X-API-Key", rawReadKey)

		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			mux.ServeHTTP(rec, req)
		}()

		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if bytes.Contains(rec.Body.Bytes(), []byte("Ready!")) {
				cancel()
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
		<-done

		if rec.Code != http.StatusOK {
			t.Fatalf("OpenConsole status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/connect+json") {
			t.Fatalf("Content-Type = %q, want application/connect+json", ct)
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte("Ready!")) {
			t.Fatalf("expected history frame containing 'Ready!', got %q", rec.Body.String())
		}
	})
}
