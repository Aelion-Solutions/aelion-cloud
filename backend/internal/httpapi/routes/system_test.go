package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

func setupSystemTestRouter(t *testing.T, checker *updater.StatusChecker) (chi.Router, string) {
	t.Helper()
	applog.InitTest()
	secret := "test-jwt-secret-minimum-length-32-chars"
	cfg := &config.Config{
		JWT: config.JWT{
			Secret:    secret,
			ExpiresIn: "15m",
		},
	}
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-settings", Slug: "auditor", Permissions: []string{"settings.read"}, Hierarchy: 200},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"servers.read"}, Hierarchy: 100},
	)
	authMW := auth.NewMiddleware(cfg, &store.Store{}, rolesSvc, nil)

	deps := &Deps{
		Cfg:           cfg,
		Auth:          authMW,
		UpdateChecker: checker,
	}

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		deps.RegisterSystem(api)
	})
	return r, secret
}

func issueTestToken(t *testing.T, secret, role string, perms []string) string {
	t.Helper()
	tok, err := auth.SignAccessToken(secret, auth.Claims{
		UserID:      "user-1",
		Username:    "tester",
		Role:        role,
		Permissions: perms,
	}, 15*time.Minute)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return tok
}

func TestSystemUpdateStatusAuthAndCaching(t *testing.T) {
	var hits atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_ = json.NewEncoder(w).Encode([]updater.Release{
			{
				TagName:    "v0.9.0",
				HTMLURL:    "https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/v0.9.0",
				Prerelease: false,
			},
			{
				TagName:    "v0.9.1-rc.1",
				HTMLURL:    "https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/v0.9.1-rc.1",
				Prerelease: true,
			},
			{
				TagName:    "v0.9.2-nightly.4",
				HTMLURL:    "https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/v0.9.2-nightly.4",
				Prerelease: true,
			},
		})
	}))
	defer gh.Close()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	checker := updater.NewStatusChecker(updater.StatusCheckerConfig{
		CurrentVersion: "0.8.0",
		DefaultChannel: updater.ChannelStable,
		APIBaseURL:     gh.URL,
		CacheTTL:       time.Hour,
		HTTPClient:     gh.Client(),
		Now:            func() time.Time { return now },
	})

	router, secret := setupSystemTestRouter(t, checker)

	t.Run("unauthenticated rejected with 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/update-status", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("viewer without settings.read rejected with 403", func(t *testing.T) {
		tok := issueTestToken(t, secret, "viewer", []string{"servers.read"})
		req := httptest.NewRequest(http.MethodGet, "/api/system/update-status", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("authorized user gets update status and 1h cache prevents repeat upstream calls", func(t *testing.T) {
		tok := issueTestToken(t, secret, "auditor", []string{"settings.read"})

		req1 := httptest.NewRequest(http.MethodGet, "/api/system/update-status", nil)
		req1.Header.Set("Authorization", "Bearer "+tok)
		rec1 := httptest.NewRecorder()
		router.ServeHTTP(rec1, req1)
		if rec1.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 body=%s", rec1.Code, rec1.Body.String())
		}

		var env struct {
			Success bool                 `json:"success"`
			Data    updater.UpdateStatus `json:"data"`
		}
		if err := json.Unmarshal(rec1.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !env.Success {
			t.Fatalf("expected success=true")
		}
		if env.Data.CurrentVersion != "0.8.0" ||
			env.Data.LatestVersion != "v0.9.0" ||
			env.Data.Channel != "stable" ||
			!env.Data.UpdateAvailable ||
			env.Data.ReleaseURL == "" ||
			env.Data.CheckedAt == "" {
			t.Fatalf("unexpected update status payload: %+v", env.Data)
		}

		// Second call 30 minutes later hits cache (no additional GitHub request).
		now = now.Add(30 * time.Minute)
		req2 := httptest.NewRequest(http.MethodGet, "/api/system/update-status", nil)
		req2.Header.Set("Authorization", "Bearer "+tok)
		rec2 := httptest.NewRecorder()
		router.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("cached call status = %d", rec2.Code)
		}
		if hits.Load() != 1 {
			t.Fatalf("upstream hits = %d, want 1 (cached)", hits.Load())
		}

		// Advancing past 1h expires cache and queries GitHub again.
		now = now.Add(31 * time.Minute)
		req3 := httptest.NewRequest(http.MethodGet, "/api/system/update-status", nil)
		req3.Header.Set("Authorization", "Bearer "+tok)
		rec3 := httptest.NewRecorder()
		router.ServeHTTP(rec3, req3)
		if rec3.Code != http.StatusOK {
			t.Fatalf("refreshed call status = %d", rec3.Code)
		}
		if hits.Load() != 2 {
			t.Fatalf("upstream hits after expiry = %d, want 2", hits.Load())
		}
	})

	t.Run("channel query param selects rc or nightly and rejects invalid values", func(t *testing.T) {
		tok := issueTestToken(t, secret, "admin", []string{"*"})

		reqRC := httptest.NewRequest(http.MethodGet, "/api/system/update-status?channel=rc", nil)
		reqRC.Header.Set("Authorization", "Bearer "+tok)
		recRC := httptest.NewRecorder()
		router.ServeHTTP(recRC, reqRC)
		if recRC.Code != http.StatusOK {
			t.Fatalf("rc status = %d", recRC.Code)
		}
		var envRC struct {
			Data updater.UpdateStatus `json:"data"`
		}
		_ = json.Unmarshal(recRC.Body.Bytes(), &envRC)
		if envRC.Data.LatestVersion != "v0.9.1-rc.1" || envRC.Data.Channel != "rc" {
			t.Fatalf("unexpected rc data: %+v", envRC.Data)
		}

		reqBad := httptest.NewRequest(http.MethodGet, "/api/system/update-status?channel=canary", nil)
		reqBad.Header.Set("Authorization", "Bearer "+tok)
		recBad := httptest.NewRecorder()
		router.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("invalid channel status = %d, want 400", recBad.Code)
		}
	})
}

func TestSystemUpdateStatusOfflineDegradation(t *testing.T) {
	offline := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer offline.Close()

	checker := updater.NewStatusChecker(updater.StatusCheckerConfig{
		CurrentVersion: "0.8.0",
		DefaultChannel: updater.ChannelStable,
		APIBaseURL:     offline.URL,
		HTTPClient:     offline.Client(),
	})

	router, secret := setupSystemTestRouter(t, checker)
	tok := issueTestToken(t, secret, "admin", []string{"*"})

	req := httptest.NewRequest(http.MethodGet, "/api/system/update-status", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected graceful HTTP 200 offline degradation, got %d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool                 `json:"success"`
		Data    updater.UpdateStatus `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode offline response: %v", err)
	}
	if !env.Success || env.Data.UpdateAvailable || env.Data.CurrentVersion != "0.8.0" || env.Data.CheckedAt == "" {
		t.Fatalf("unexpected offline payload: %+v", env)
	}
}

func TestRegisterSystemNilCheckerFallback(t *testing.T) {
	router, _ := setupSystemTestRouter(t, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/system/update-status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}
