package routes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestR1R4NewHTTPRoutes(t *testing.T) {
	applog.InitTest()
	secret := "test-jwt-secret-minimum-length-32-chars"
	cfg := &config.Config{JWT: config.JWT{Secret: secret, ExpiresIn: "15m"}}

	sourcesJSON, _ := json.Marshal([]plugins.CustomSource{
		{
			ID: "hub-plug", DisplayName: "Hub", GithubRepo: "acme/hub",
			AssetPrefixes: map[string]string{"PAPER": "hub-"}, Enabled: true,
		},
		{
			ID: "off-plug", DisplayName: "Off", GithubRepo: "acme/off",
			AssetPrefixes: map[string]string{"PAPER": "off-"}, Enabled: false,
		},
	})

	fakeDB := &routeStubDB{
		settings: map[string]db.SystemSetting{
			"plugins.customSources": {ID: "s1", Key: "plugins.customSources", Value: string(sourcesJSON), Type: "json"},
		},
		servers:  map[string]db.Server{},
		userRole: map[string]string{"user-1": "admin"},
	}

	st := &store.Store{Queries: db.New(fakeDB)}
	settingsSvc := settings.NewService(st, cfg)
	nodeMgr := nodessvc.NewManager(sessionregistry.New(), st.Queries, events.Nop{}, 5*time.Second)
	nodesSvc := nodessvc.NewService(st, nodeMgr, settingsSvc, nil, cfg, events.Nop{}, nil)
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
	)
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, nil)
	serversAccess := serverssvc.NewAccessService(st, rolesSvc)
	serversSvc := serverssvc.NewService(st, nodeMgr, settingsSvc, nil, nil, events.NopPublisher{})
	groupsSvc := groupssvc.NewService(st.Queries, nodeMgr, serversSvc, serversAccess, settingsSvc, nil, nil, nil, events.NopPublisher{}, nil)
	pluginsSvc := plugins.NewService(st.Queries, nodeMgr, settingsSvc, "", t.TempDir())

	deps := &Deps{
		Cfg:           cfg,
		Store:         st,
		Auth:          authMW,
		Nodes:         nodesSvc,
		Servers:       serversSvc,
		ServersAccess: serversAccess,
		Groups:        groupsSvc,
		Plugins:       pluginsSvc,
		Audit:         audit.New(&store.Store{}),
	}

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		deps.RegisterGroups(api)
		deps.RegisterNodes(api)
		deps.RegisterPlugins(api)
	})

	adminTok := issueTestToken(t, secret, "admin", []string{"*"})
	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// 1. Groups new routes are registered and enforce validation/not-found cleanly.
	recBadStrategy := doReq(http.MethodPost, "/api/groups/g1/template-rollout", map[string]any{
		"mode": "gradual", "drainStrategy": "invalid-strategy",
	})
	if recBadStrategy.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid drainStrategy, got %d body=%s", recBadStrategy.Code, recBadStrategy.Body.String())
	}
	recCancel := doReq(http.MethodPost, "/api/groups/g-missing/template-rollout/cancel", nil)
	if recCancel.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cancel missing group, got %d body=%s", recCancel.Code, recCancel.Body.String())
	}
	recReset := doReq(http.MethodPost, "/api/groups/g-missing/heal-circuit/reset", nil)
	if recReset.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on reset heal circuit missing group, got %d body=%s", recReset.Code, recReset.Body.String())
	}

	// 2. Nodes new routes (cordon, drain, drain-status) are registered.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/nodes/n-missing/cordon"},
		{http.MethodPost, "/api/nodes/n-missing/drain"},
		{http.MethodGet, "/api/nodes/n-missing/drain-status"},
	} {
		rec := doReq(tc.method, tc.path, map[string]any{"reason": "maint"})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, want 404 (route mounted) body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 3. Plugins custom sync-group route is registered and returns proper status codes.
	recUnk := doReq(http.MethodPost, "/api/plugins/custom/missing/sync-group/g1", nil)
	if recUnk.Code != http.StatusNotFound {
		t.Fatalf("sync-group unknown source status = %d, want 404 body=%s", recUnk.Code, recUnk.Body.String())
	}
	recDis := doReq(http.MethodPost, "/api/plugins/custom/off-plug/sync-group/g1", nil)
	if recDis.Code != http.StatusConflict {
		t.Fatalf("sync-group disabled source status = %d, want 409 body=%s", recDis.Code, recDis.Body.String())
	}
	recNoGrp := doReq(http.MethodPost, "/api/plugins/custom/hub-plug/sync-group/g-missing", nil)
	if recNoGrp.Code != http.StatusNotFound {
		t.Fatalf("sync-group missing group status = %d, want 404 body=%s", recNoGrp.Code, recNoGrp.Body.String())
	}
}
