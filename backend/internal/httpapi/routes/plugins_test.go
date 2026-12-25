package routes

import (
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
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestRegisterPluginsCustomEndpoints(t *testing.T) {
	applog.InitTest()
	secret := "test-jwt-secret-minimum-length-32-chars"
	cfg := &config.Config{JWT: config.JWT{Secret: secret, ExpiresIn: "15m"}}

	sourcesJSON, _ := json.Marshal([]plugins.CustomSource{
		{
			ID:            "priv-src",
			DisplayName:   "Priv Source",
			GithubRepo:    "acme/priv",
			Token:         "secret_pat",
			Softwares:     []string{"PAPER"},
			AssetPrefixes: map[string]string{"PAPER": "priv-paper-"},
			Enabled:       true,
		},
		{
			ID:            "off-src",
			DisplayName:   "Off Source",
			GithubRepo:    "acme/off",
			AssetPrefixes: map[string]string{"PAPER": "off-"},
			Enabled:       false,
		},
	})

	fakeDB := &routeStubDB{
		settings: map[string]db.SystemSetting{
			"plugins.customSources": {
				ID: "s1", Key: "plugins.customSources", Value: string(sourcesJSON), Type: "json", Category: "aero",
			},
		},
		servers: map[string]db.Server{
			"srv-vel": {ID: "srv-vel", Name: "Proxy", NodeID: "node-1", Software: db.ServerSoftwareVELOCITY, Version: "4.4.1"},
		},
		userRole: map[string]string{
			"user-1": "admin",
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	settingsSvc := settings.NewService(st, cfg)
	nodeMgr := nodessvc.NewManager(sessionregistry.New(), st.Queries, nil, 5*time.Second)
	pluginsSvc := plugins.NewService(st.Queries, nodeMgr, settingsSvc, "", t.TempDir())

	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"servers.read"}, Hierarchy: 100},
	)
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, nil)

	deps := &Deps{
		Cfg:           cfg,
		Store:         st,
		Auth:          authMW,
		ServersAccess: serverssvc.NewAccessService(st, rolesSvc),
		Plugins:       pluginsSvc,
		Audit:         audit.New(&store.Store{}),
	}

	// Nil plugins guard does not panic.
	nilDeps := &Deps{}
	nilDeps.RegisterPlugins(chi.NewRouter())

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		deps.RegisterPlugins(api)
	})

	adminTok := issueTestToken(t, secret, "admin", []string{"*"})
	viewerTok := issueTestToken(t, secret, "viewer", []string{"servers.read"})

	// GET /api/plugins/custom
	req := httptest.NewRequest(http.MethodGet, "/api/plugins/custom", nil)
	req.Header.Set("Authorization", "Bearer "+viewerTok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer GET /custom status = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/plugins/custom", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin GET /custom status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() == "" || json.Valid(rec.Body.Bytes()) == false {
		t.Fatalf("invalid json response: %s", rec.Body.String())
	}

	// POST /api/plugins/custom/{sourceId}/prefetch -> 404 unknown, 409 disabled.
	for _, tc := range []struct {
		id     string
		status int
	}{
		{"does-not-exist", http.StatusNotFound},
		{"off-src", http.StatusConflict},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/plugins/custom/"+tc.id+"/prefetch", nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("prefetch %s status = %d, want %d", tc.id, rec.Code, tc.status)
		}
	}

	// POST /api/plugins/custom/{sourceId}/install/{serverId} -> 404 unknown source, 404 missing server, 200 unmatched software.
	for _, tc := range []struct {
		url    string
		status int
	}{
		{"/api/plugins/custom/missing/install/srv-vel", http.StatusNotFound},
		{"/api/plugins/custom/priv-src/install/missing-srv", http.StatusNotFound},
		{"/api/plugins/custom/priv-src/install/srv-vel", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.url, nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("POST %s status = %d, want %d body=%s", tc.url, rec.Code, tc.status, rec.Body.String())
		}
	}
}
