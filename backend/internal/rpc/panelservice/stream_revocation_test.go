package panelservice

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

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
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type streamRevokeDB struct {
	mu           sync.RWMutex
	active       bool
	apiKeyActive bool
	apiKeyExists bool
	hasConsole   bool
	hasLogs      bool
	hasServerACL bool
	revokedID    string
	keyHash      string
}

func (d *streamRevokeDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *streamRevokeDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if bytes.Contains([]byte(sql), []byte("ListRoles")) {
		return &panelRows{items: []any{
			db.Role{ID: "r-op", Name: "Operator", Slug: "operator", Permissions: []byte(`[]`), Hierarchy: 200},
		}}, nil
	}
	return &panelRows{}, nil
}

func (d *streamRevokeDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.RLock()
	defer d.mu.RUnlock()

	opSlug := "operator"
	opRoleID := "r-op"
	owner := "u-stream"

	switch {
	case bytes.Contains([]byte(sql), []byte("GetUserAuthStatus")):
		act := d.active
		return panelRow{scan: func(dest ...any) error { *dest[0].(*bool) = act; return nil }}
	case bytes.Contains([]byte(sql), []byte("GetActiveAPIKeyByHash")):
		if !d.apiKeyExists || !d.apiKeyActive {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		rec := db.ApiKey{ID: "k-stream", UserID: "u-stream", KeyHash: d.keyHash, Permissions: []byte(`["servers.read","logs.read"]`), IsActive: true}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(rec, dest) }}
	case bytes.Contains([]byte(sql), []byte("GetAPIKeyByID")):
		if !d.apiKeyExists {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		rec := db.ApiKey{ID: "k-stream", UserID: "u-stream", KeyHash: d.keyHash, Permissions: []byte(`["servers.read","logs.read"]`), IsActive: d.apiKeyActive}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(rec, dest) }}
	case bytes.Contains([]byte(sql), []byte("GetUserWithRoleByID")):
		u := db.GetUserWithRoleByIDRow{ID: "u-stream", Username: "op", IsActive: d.active, RoleID: &opRoleID, RoleSlug: &opSlug}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(u, dest) }}
	case bytes.Contains([]byte(sql), []byte("GetUserRoleAndPermissions")):
		perms := []byte(`[]`)
		if d.hasConsole && d.hasLogs {
			perms = []byte(`["servers.console","servers.read","logs.read"]`)
		} else if d.hasConsole {
			perms = []byte(`["servers.console","servers.read"]`)
		} else if d.hasLogs {
			perms = []byte(`["logs.read"]`)
		}
		row := db.GetUserRoleAndPermissionsRow{RoleSlug: &opSlug, Permissions: perms}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	case bytes.Contains([]byte(sql), []byte("GetServerByID")):
		srv := db.Server{ID: "srv-1", Name: "Lobby", NodeID: "n1"}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(srv, dest) }}
	case bytes.Contains([]byte(sql), []byte("GetServerAccessContext")):
		if !d.hasServerACL || slices.Contains(args, any(d.revokedID)) {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		row := db.GetServerAccessContextRow{ServerOwnerID: &owner}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	default:
		return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func newStreamRevokeTestHarness(t *testing.T) (*Service, *JWTAuthInterceptor, *streamRevokeDB, string) {
	t.Helper()
	applog.InitTest()
	auth.ResetUserAuthVersionForTest("u-stream")
	t.Cleanup(func() { auth.ResetUserAuthVersionForTest("u-stream") })

	rawKey := "aelion_streamkey1234567890abcdef"
	stub := &streamRevokeDB{
		active:       true,
		apiKeyActive: true,
		apiKeyExists: true,
		hasConsole:   true,
		hasLogs:      true,
		hasServerACL: true,
		keyHash:      auth.HashAPIKey(auth.StripAPIKeyPrefix(rawKey)),
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	roleSvc := roles.NewService(st)
	accSvc := servers.NewAccessService(st, roleSvc)
	conSvc := console.New(q)
	stats := servers.NewStatsCache()
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	bus := eventbus.NewBus()
	svc := New(q, roleSvc, accSvc, conSvc, stats, mgr, bus, nil, audit.New(st))
	svc.SetReauthInterval(15 * time.Millisecond)
	svc.SetAuthBackend(nil, true)

	const secret = "stream-revocation-test-secret-32!"
	ic := NewJWTAuthInterceptor(secret).WithAuthBackend(q, nil, true)
	return svc, ic, stub, rawKey
}

func TestStreamVerifyAuthChecksExpiryRevocationInactiveAndAPIKey(t *testing.T) {
	svc, ic, stub, rawKey := newStreamRevokeTestHarness(t)
	ctx := context.Background()

	// Expired JWT fails with CodeUnauthenticated.
	expiredClaims := &auth.Claims{
		UserID: "u-stream",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Second)),
		},
	}
	if err := svc.verifyStreamAuth(ctx, expiredClaims); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("expired JWT code = %v, want Unauthenticated", connect.CodeOf(err))
	}

	// Revoked JWT auth version fails with CodeUnauthenticated.
	validClaims := &auth.Claims{
		UserID:      "u-stream",
		AuthVersion: 0,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	if err := svc.verifyStreamAuth(ctx, validClaims); err != nil {
		t.Fatalf("valid JWT unexpectedly failed: %v", err)
	}
	auth.RevokeUserAuth(ctx, nil, "u-stream")
	if err := svc.verifyStreamAuth(ctx, validClaims); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("revoked JWT code = %v, want Unauthenticated", connect.CodeOf(err))
	}
	auth.ResetUserAuthVersionForTest("u-stream")

	// Deactivated user fails with CodeUnauthenticated.
	stub.mu.Lock()
	stub.active = false
	stub.mu.Unlock()
	if err := svc.verifyStreamAuth(ctx, validClaims); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("inactive user code = %v, want Unauthenticated", connect.CodeOf(err))
	}
	stub.mu.Lock()
	stub.active = true
	stub.mu.Unlock()

	// Revoked/deleted API key fails with CodeUnauthenticated.
	apiCtx, err := ic.authenticate(ctx, http.Header{"X-Api-Key": []string{rawKey}})
	if err != nil {
		t.Fatalf("authenticate api key: %v", err)
	}
	apiUser, _ := UserFromContext(apiCtx)
	if err := svc.verifyStreamAuth(apiCtx, apiUser); err != nil {
		t.Fatalf("active API key failed verifyStreamAuth: %v", err)
	}
	stub.mu.Lock()
	stub.apiKeyExists = false
	stub.mu.Unlock()
	if err := svc.verifyStreamAuth(apiCtx, apiUser); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("deleted API key code = %v, want Unauthenticated", connect.CodeOf(err))
	}
}

func TestLongLivedStreamsTerminateOnRevocationAndACLRemoval(t *testing.T) {
	t.Run("OpenConsole terminates with permission_denied when server ACL is removed", func(t *testing.T) {
		svc, ic, stub, _ := newStreamRevokeTestHarness(t)
		mux := http.NewServeMux()
		path, handler := cloudv2connect.NewPanelServiceHandler(svc, connect.WithInterceptors(ic))
		mux.Handle(path, handler)

		tok, err := auth.SignAccessToken("stream-revocation-test-secret-32!", auth.Claims{
			UserID: "u-stream", Username: "op", Role: "operator", RoleID: "r-op",
		}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req := httptest.NewRequest(http.MethodPost, "/"+cloudv2connect.PanelServiceName+"/OpenConsole",
			bytes.NewReader(encodeConnectJSONFrame(t, map[string]any{"serverId": "srv-1"}))).WithContext(ctx)
		req.Header.Set("Content-Type", "application/connect+json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("Authorization", "Bearer "+tok)

		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			mux.ServeHTTP(rec, req)
		}()

		time.Sleep(25 * time.Millisecond)
		stub.mu.Lock()
		stub.hasServerACL = false
		stub.mu.Unlock()

		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			t.Fatal("OpenConsole did not terminate after server ACL removal")
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte("permission_denied")) {
			t.Fatalf("expected permission_denied end-stream frame, got %q", rec.Body.String())
		}
	})

	t.Run("OpenConsole drops only the server whose ACL is removed", func(t *testing.T) {
		svc, ic, stub, _ := newStreamRevokeTestHarness(t)
		mux := http.NewServeMux()
		path, handler := cloudv2connect.NewPanelServiceHandler(svc, connect.WithInterceptors(ic))
		mux.Handle(path, handler)
		srv := httptest.NewServer(mux)
		defer srv.Close()

		tok, err := auth.SignAccessToken("stream-revocation-test-secret-32!", auth.Claims{
			UserID: "u-stream", Username: "op", Role: "operator", RoleID: "r-op",
		}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req := connect.NewRequest(&types.ConsoleOpenRequest{ServerIds: []string{"srv-1", "srv-2"}})
		req.Header().Set("Authorization", "Bearer "+tok)
		stream, err := cloudv2connect.NewPanelServiceClient(srv.Client(), srv.URL).OpenConsole(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = stream.Close() }()
		for range 2 {
			if !stream.Receive() || stream.Msg().GetHistory() == nil {
				t.Fatalf("expected history, got %v err=%v", stream.Msg(), stream.Err())
			}
		}

		stub.mu.Lock()
		stub.revokedID = "srv-1"
		stub.mu.Unlock()
		if !stream.Receive() || stream.Msg().GetServerId() != "srv-1" || stream.Msg().GetError() == nil {
			t.Fatalf("expected error event for srv-1, got %v err=%v", stream.Msg(), stream.Err())
		}
		for _, id := range []string{"srv-1", "srv-2"} {
			svc.bus.PublishConsole(id, &types.ConsoleEvent{Event: &types.ConsoleEvent_Line{Line: &types.ConsoleLine{ServerId: id}}})
		}
		if !stream.Receive() || stream.Msg().GetLine().GetServerId() != "srv-2" {
			t.Fatalf("expected only the srv-2 line, got %v err=%v", stream.Msg(), stream.Err())
		}
	})

	t.Run("SubscribeLogs terminates with unauthenticated when JWT is revoked mid-stream", func(t *testing.T) {
		svc, ic, _, _ := newStreamRevokeTestHarness(t)
		mux := http.NewServeMux()
		path, handler := cloudv2connect.NewPanelServiceHandler(svc, connect.WithInterceptors(ic))
		mux.Handle(path, handler)

		tok, err := auth.SignAccessToken("stream-revocation-test-secret-32!", auth.Claims{
			UserID: "u-stream", Username: "op", Role: "operator", RoleID: "r-op", AuthVersion: 0,
		}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req := httptest.NewRequest(http.MethodPost, "/"+cloudv2connect.PanelServiceName+"/SubscribeLogs",
			bytes.NewReader(encodeConnectJSONFrame(t, map[string]any{}))).WithContext(ctx)
		req.Header.Set("Content-Type", "application/connect+json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("Authorization", "Bearer "+tok)

		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			mux.ServeHTTP(rec, req)
		}()

		time.Sleep(25 * time.Millisecond)
		auth.RevokeUserAuth(context.Background(), nil, "u-stream")

		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			t.Fatal("SubscribeLogs did not terminate after JWT revocation")
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte("unauthenticated")) {
			t.Fatalf("expected unauthenticated end-stream frame, got %q", rec.Body.String())
		}
	})

	t.Run("Subscribe terminates with unauthenticated when API key is deleted mid-stream", func(t *testing.T) {
		svc, ic, stub, rawKey := newStreamRevokeTestHarness(t)
		mux := http.NewServeMux()
		path, handler := cloudv2connect.NewPanelServiceHandler(svc, connect.WithInterceptors(ic))
		mux.Handle(path, handler)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req := httptest.NewRequest(http.MethodPost, "/"+cloudv2connect.PanelServiceName+"/Subscribe",
			bytes.NewReader(encodeConnectJSONFrame(t, map[string]any{}))).WithContext(ctx)
		req.Header.Set("Content-Type", "application/connect+json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("X-API-Key", rawKey)

		rec := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			mux.ServeHTTP(rec, req)
		}()

		time.Sleep(25 * time.Millisecond)
		stub.mu.Lock()
		stub.apiKeyExists = false
		stub.mu.Unlock()

		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			t.Fatal("Subscribe did not terminate after API key deletion")
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte("unauthenticated")) {
			t.Fatalf("expected unauthenticated end-stream frame, got %q", rec.Body.String())
		}
	})
}
