package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	metricssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/metrics"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestMetricsFleetRoute(t *testing.T) {
	applog.InitTest()

	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	mdb := newMockDB()
	mdb.onRows("ListFleetMetricsSamples", []db.ListFleetMetricsSamplesRow{
		{
			BucketTs:                 now.Add(-2 * time.Minute),
			TotalPlayers:             12,
			RunningServers:           3,
			TotalCpuPercent:          45.5,
			AvgCpuPercent:            15.17,
			TotalMemoryBytes:         3 * 1024 * 1024 * 1024,
			TotalMemoryCapacityBytes: 16 * 1024 * 1024 * 1024,
			AvgTps:                   19.85,
			AvgMspt:                  12.4,
		},
	}, nil)
	mdb.onRows("ListFleetMetricsHourly", []db.ListFleetMetricsHourlyRow{
		{
			BucketTs:                 now.Add(-2 * time.Hour),
			TotalPlayers:             24,
			RunningServers:           5,
			TotalCpuPercent:          90.0,
			AvgCpuPercent:            18.0,
			TotalMemoryBytes:         6 * 1024 * 1024 * 1024,
			TotalMemoryCapacityBytes: 32 * 1024 * 1024 * 1024,
			AvgTps:                   19.9,
			AvgMspt:                  11.0,
		},
	}, nil)

	st := &store.Store{Queries: db.New(mdb)}
	cfg := &config.Config{
		Server: config.Server{Env: config.EnvTest},
		JWT:    config.JWT{Secret: testJWTSecret, ExpiresIn: "15m"},
	}
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"servers.read"}, Hierarchy: 100},
		roles.Role{ID: "r-limited", Slug: "limited", Permissions: []string{"nodes.read"}, Hierarchy: 50},
	)
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, nil)
	metricsSvc := metricssvc.NewService(st.Queries, serverssvc.NewStatsCache(), nil, nil)
	metricsSvc.SetNow(func() time.Time { return now })

	deps := &Deps{
		Cfg:     cfg,
		Store:   st,
		Auth:    authMW,
		Roles:   rolesSvc,
		Metrics: metricsSvc,
	}

	// Mirror production chi layout: r.Route("/api", ...) + api.Group(...) + sibling subrouters.
	root := chi.NewRouter()
	root.Route("/api", func(api chi.Router) {
		api.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			respond.Error(w, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
			respond.Error(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
		})
		api.Group(func(r chi.Router) {
			deps.RegisterMetrics(r)
			r.Route("/servers", func(sr chi.Router) {
				sr.Get("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			})
			r.Route("/nodes", func(nr chi.Router) {
				nr.Get("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			})
		})
	})

	// 1. Unauthenticated -> 401 (never 404).
	rec401 := httptest.NewRecorder()
	root.ServeHTTP(rec401, httptest.NewRequest(http.MethodGet, "/api/metrics/fleet?range=1h", nil))
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/metrics/fleet?range=1h status = %d, want 401 body=%s", rec401.Code, rec401.Body.String())
	}

	// 2. Authenticated without servers.read -> 403.
	limitedTok := issueTestToken(t, testJWTSecret, "limited", []string{"nodes.read"})
	req403 := httptest.NewRequest(http.MethodGet, "/api/metrics/fleet?range=1h", nil)
	req403.Header.Set("Authorization", "Bearer "+limitedTok)
	rec403 := httptest.NewRecorder()
	root.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("forbidden GET /api/metrics/fleet?range=1h status = %d, want 403 body=%s", rec403.Code, rec403.Body.String())
	}

	// 3. Authenticated with servers.read -> 200 OK with expected 1m fleet metrics payload.
	viewerTok := issueTestToken(t, testJWTSecret, "viewer", []string{"servers.read"})
	req200 := httptest.NewRequest(http.MethodGet, "/api/metrics/fleet?range=1h", nil)
	req200.Header.Set("Authorization", "Bearer "+viewerTok)
	rec200 := httptest.NewRecorder()
	root.ServeHTTP(rec200, req200)
	if rec200.Code != http.StatusOK {
		t.Fatalf("authenticated GET /api/metrics/fleet?range=1h status = %d, want 200 body=%s", rec200.Code, rec200.Body.String())
	}

	var env struct {
		Success bool                            `json:"success"`
		Data    metricssvc.FleetMetricsResponse `json:"data"`
	}
	if err := json.Unmarshal(rec200.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode 1h response: %v body=%s", err, rec200.Body.String())
	}
	if !env.Success || env.Data.Range != "1h" || env.Data.Resolution != "1m" || len(env.Data.Points) != 1 {
		t.Fatalf("unexpected 1h fleet metrics payload: %+v", env)
	}
	pt := env.Data.Points[0]
	if pt.TotalPlayers != 12 || pt.RunningServers != 3 || pt.AvgTPS == nil || *pt.AvgTPS != 19.85 || pt.AvgMSPT == nil || *pt.AvgMSPT != 12.4 {
		t.Fatalf("unexpected 1h fleet metric point: %+v", pt)
	}

	// 4. 7d hourly rollup range -> 200 OK.
	req7d := httptest.NewRequest(http.MethodGet, "/api/metrics/fleet?range=7d", nil)
	req7d.Header.Set("Authorization", "Bearer "+viewerTok)
	rec7d := httptest.NewRecorder()
	root.ServeHTTP(rec7d, req7d)
	if rec7d.Code != http.StatusOK {
		t.Fatalf("authenticated GET /api/metrics/fleet?range=7d status = %d, want 200 body=%s", rec7d.Code, rec7d.Body.String())
	}
	var env7d struct {
		Success bool                            `json:"success"`
		Data    metricssvc.FleetMetricsResponse `json:"data"`
	}
	if err := json.Unmarshal(rec7d.Body.Bytes(), &env7d); err != nil {
		t.Fatalf("decode 7d response: %v", err)
	}
	if !env7d.Success || env7d.Data.Range != "7d" || env7d.Data.Resolution != "1h" || len(env7d.Data.Points) != 1 || env7d.Data.Points[0].TotalPlayers != 24 {
		t.Fatalf("unexpected 7d fleet metrics payload: %+v", env7d)
	}

	// 5. Invalid range -> 400 Bad Request; POST -> 405 Method Not Allowed.
	reqBad := httptest.NewRequest(http.MethodGet, "/api/metrics/fleet?range=99y", nil)
	reqBad.Header.Set("Authorization", "Bearer "+viewerTok)
	recBad := httptest.NewRecorder()
	root.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("invalid range status = %d, want 400 body=%s", recBad.Code, recBad.Body.String())
	}

	reqPost := httptest.NewRequest(http.MethodPost, "/api/metrics/fleet", nil)
	reqPost.Header.Set("Authorization", "Bearer "+viewerTok)
	recPost := httptest.NewRecorder()
	root.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/metrics/fleet status = %d, want 405 body=%s", recPost.Code, recPost.Body.String())
	}
}
