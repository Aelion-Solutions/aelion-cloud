package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type routeStubRow struct {
	scan func(dest ...any) error
}

func (r routeStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type routeStubDB struct {
	servers  map[string]db.Server
	userRole map[string]string
	settings map[string]db.SystemSetting
}

func (s *routeStubDB) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}

func (s *routeStubDB) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, pgx.ErrNoRows
}

func (s *routeStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "FROM servers") && !strings.Contains(sql, "server_members") && !strings.Contains(sql, "GetServerModuleSources"):
		id := args[0].(string)
		srv, ok := s.servers[id]
		if !ok {
			return routeStubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
		}
		return routeStubRow{scan: func(dest ...any) error {
			*(dest[0].(*string)) = srv.ID
			*(dest[1].(*string)) = srv.Name
			*(dest[3].(*string)) = srv.NodeID
			*(dest[4].(*db.ServerSoftware)) = srv.Software
			*(dest[5].(*string)) = srv.Version
			return nil
		}}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		uid := args[0].(string)
		slug, ok := s.userRole[uid]
		if !ok {
			return routeStubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
		}
		return routeStubRow{scan: func(dest ...any) error {
			cp := slug
			*(dest[0].(**string)) = &cp
			*(dest[1].(*[]byte)) = []byte("[]")
			return nil
		}}
	case strings.Contains(sql, "FROM system_settings"):
		key := args[0].(string)
		row, ok := s.settings[key]
		if !ok {
			return routeStubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
		}
		return routeStubRow{scan: func(dest ...any) error {
			*(dest[0].(*string)) = row.ID
			*(dest[1].(*string)) = row.Key
			*(dest[2].(*string)) = row.Value
			*(dest[3].(*string)) = row.Type
			*(dest[4].(*string)) = row.Category
			return nil
		}}
	default:
		return routeStubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
	}
}

func TestTrimConsoleCommand(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
		ok   bool
	}{
		{name: "empty", raw: "", want: "", ok: false},
		{name: "whitespace", raw: "   \t\n ", want: "", ok: false},
		{name: "trimmed", raw: "  say hello world  ", want: "say hello world", ok: true},
		{name: "plain", raw: "list", want: "list", ok: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := trimConsoleCommand(tc.raw)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("trimConsoleCommand(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestRegisterServerCommandEndpoint(t *testing.T) {
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	secret := "test-jwt-secret-minimum-length-32-chars"
	cfg := &config.Config{JWT: config.JWT{Secret: secret, ExpiresIn: "15m"}}
	fakeDB := &routeStubDB{
		servers: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "Survival", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
			"srv-2": {ID: "srv-2", Name: "Offline", NodeID: "node-offline", Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
		},
		userRole: map[string]string{
			"admin-1": "admin",
			"nogrant": "operator",
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-op", Slug: "operator", Permissions: []string{"servers.console"}, Hierarchy: 200},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"servers.read"}, Hierarchy: 100},
	)
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, nil)

	reg := sessionregistry.New()
	daemonOK := true
	daemonErr := ""
	reg.Register("node-1", func(ev *services.ControlEvent) error {
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), daemonOK, daemonErr, nil)
		go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	nodeMgr := nodessvc.NewManager(reg, st.Queries, nil, 5*time.Second)
	nodeSvc := nodessvc.NewService(st, nodeMgr, nil, nil, cfg, nil, nil)
	bus := eventbus.NewBus()

	deps := &Deps{
		Cfg:               cfg,
		Store:             st,
		Auth:              authMW,
		ServersAccess:     serverssvc.NewAccessService(st, rolesSvc),
		ConsoleCmdLimiter: serverssvc.NewConsoleCommandLimiter(rdb),
		Bus:               bus,
		Nodes:             nodeSvc,
		Audit:             audit.New(&store.Store{}),
	}

	r := chi.NewRouter()
	r.Route("/api/servers", func(sr chi.Router) {
		deps.RegisterServerCommand(sr)
	})

	sign := func(uid, role string, perms []string) string {
		tok, err := auth.SignAccessToken(secret, auth.Claims{UserID: uid, Username: uid, Role: role, Permissions: perms}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	adminTok := sign("admin-1", "admin", []string{"*"})
	noGrantTok := sign("nogrant", "operator", []string{"servers.console"})
	viewerTok := sign("viewer-1", "viewer", []string{"servers.read"})

	doCmd := func(tok, serverID, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/servers/"+serverID+"/command", strings.NewReader(body))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	if rec := doCmd("", "srv-1", `{"command":"list"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", rec.Code)
	}
	if rec := doCmd(viewerTok, "srv-1", `{"command":"list"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", rec.Code)
	}
	if rec := doCmd(adminTok, "srv-1", `{bad`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json status = %d, want 400", rec.Code)
	}
	if rec := doCmd(adminTok, "srv-1", `{"command":"   "}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty command status = %d, want 400", rec.Code)
	}
	if rec := doCmd(adminTok, "missing", `{"command":"list"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("missing server status = %d, want 404", rec.Code)
	}
	if rec := doCmd(noGrantTok, "srv-1", `{"command":"list"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("no grant status = %d, want 403", rec.Code)
	}
	if rec := doCmd(adminTok, "srv-2", `{"command":"list"}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("offline node status = %d, want 503", rec.Code)
	}

	// Daemon error response -> 502.
	daemonOK = false
	daemonErr = "server stopped"
	if rec := doCmd(adminTok, "srv-1", `{"command":"list"}`); rec.Code != http.StatusBadGateway {
		t.Fatalf("daemon failure status = %d, want 502", rec.Code)
	}

	// Success -> 200.
	daemonOK = true
	daemonErr = ""
	rec := doCmd(adminTok, "srv-1", `{"command":"  say hello  "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("success status = %d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Success || env.Data["command"] != "say hello" {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}

	// Exhaust rate limit window (5 commands per 5s; already used 2 on srv-1 -> 3 more succeed, 6th returns 429).
	for i := 0; i < 3; i++ {
		if r2 := doCmd(adminTok, "srv-1", `{"command":"list"}`); r2.Code != http.StatusOK {
			t.Fatalf("command %d status = %d, want 200", i, r2.Code)
		}
	}
	if rec := doCmd(adminTok, "srv-1", `{"command":"list"}`); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limited status = %d, want 429", rec.Code)
	}
}
