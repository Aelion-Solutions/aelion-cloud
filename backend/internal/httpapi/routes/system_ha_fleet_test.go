package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
)

type stubHABackend struct{}

func (stubHABackend) SetNX(context.Context, string, string, time.Duration) (bool, error) {
	return true, nil
}
func (stubHABackend) Eval(context.Context, string, []string, ...any) (any, error) {
	return int64(1), nil
}

func TestSystemHealthExposesHAStatus(t *testing.T) {
	applog.InitTest()
	secret := "test-jwt-secret-minimum-length-32-chars"
	cfg := &config.Config{
		JWT: config.JWT{Secret: secret, ExpiresIn: "15m"},
	}
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"servers.read"}, Hierarchy: 100},
	)
	authMW := auth.NewMiddleware(cfg, &store.Store{}, rolesSvc, nil)

	leader := ha.NewManagerWithBackend(stubHABackend{}, ha.Options{InstanceID: "panel-ha-1"})
	defer func() { _ = leader.ReleaseAll(context.Background()) }()
	if !leader.AcquireOrHold(context.Background(), ha.LockAutoScaler, time.Second) {
		t.Fatal("failed to acquire test lock")
	}

	deps := &Deps{
		Cfg:    cfg,
		Auth:   authMW,
		Leader: leader,
	}
	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		deps.RegisterSystem(api)
	})

	// Unauthenticated -> 401
	rec401 := httptest.NewRecorder()
	r.ServeHTTP(rec401, httptest.NewRequest(http.MethodGet, "/api/system/health", nil))
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec401.Code)
	}

	// Missing settings.read -> 403
	viewerTok := issueTestToken(t, secret, "viewer", []string{"servers.read"})
	req403 := httptest.NewRequest(http.MethodGet, "/api/system/health", nil)
	req403.Header.Set("Authorization", "Bearer "+viewerTok)
	rec403 := httptest.NewRecorder()
	r.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec403.Code)
	}

	// Admin -> 200 with ha status
	adminTok := issueTestToken(t, secret, "admin", []string{"*"})
	req200 := httptest.NewRequest(http.MethodGet, "/api/system/health", nil)
	req200.Header.Set("Authorization", "Bearer "+adminTok)
	rec200 := httptest.NewRecorder()
	r.ServeHTTP(rec200, req200)
	if rec200.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", rec200.Code, rec200.Body.String())
	}

	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Status string    `json:"status"`
			HA     ha.Status `json:"ha"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec200.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !env.Success || env.Data.Status != "healthy" ||
		!env.Data.HA.Enabled || env.Data.HA.InstanceID != "panel-ha-1" ||
		len(env.Data.HA.ActiveLocks) != 1 || env.Data.HA.ActiveLocks[0] != ha.LockAutoScaler {
		t.Fatalf("unexpected /api/system/health payload: %+v", env.Data)
	}
}

func TestIsMetricsResourcePathIncludesFleet(t *testing.T) {
	if !isMetricsResourcePath("/metrics/fleet") {
		t.Fatal("expected /metrics/fleet to match")
	}
	if !isMetricsResourcePath("/servers/s1/metrics") || !isMetricsResourcePath("/nodes/n1/metrics") {
		t.Fatal("expected server/node metrics paths to match")
	}
	if isMetricsResourcePath("/metrics/unknown") || isMetricsResourcePath("/groups/g1/metrics") {
		t.Fatal("expected unrelated paths not to match")
	}
}

func TestDecodeAeroSelfStatusBody_ExtendedFields(t *testing.T) {
	raw := `{"motd":"Arena 1","currentPlayers":12,"maxPlayers":16,"tps":19.9,"mspt":13.5,"customState":"INGAME","localJoinable":false}`
	req := httptest.NewRequest(http.MethodPost, "/api/aero/v1/self/status", strings.NewReader(raw))
	body := decodeAeroSelfStatusBody(req)

	if body.Motd == nil || *body.Motd != "Arena 1" {
		t.Fatalf("motd = %v", body.Motd)
	}
	if body.CurrentPlayers == nil || *body.CurrentPlayers != 12 {
		t.Fatalf("currentPlayers = %v", body.CurrentPlayers)
	}
	if body.MaxPlayers == nil || *body.MaxPlayers != 16 {
		t.Fatalf("maxPlayers = %v", body.MaxPlayers)
	}
	if body.Tps == nil || *body.Tps != 19.9 {
		t.Fatalf("tps = %v", body.Tps)
	}
	if body.Mspt == nil || *body.Mspt != 13.5 {
		t.Fatalf("mspt = %v", body.Mspt)
	}
	if body.CustomState == nil || *body.CustomState != "INGAME" {
		t.Fatalf("customState = %v", body.CustomState)
	}
	if body.LocalJoinable == nil || *body.LocalJoinable != false {
		t.Fatalf("localJoinable = %v", body.LocalJoinable)
	}

	// Wrong JSON types are safely ignored rather than failing decode.
	badReq := httptest.NewRequest(http.MethodPost, "/api/aero/v1/self/status", strings.NewReader(`{"tps":"fast","customState":123,"localJoinable":"no"}`))
	badBody := decodeAeroSelfStatusBody(badReq)
	if badBody.Tps != nil || badBody.CustomState != nil || badBody.LocalJoinable != nil {
		t.Fatalf("expected wrong-typed fields ignored, got %+v", badBody)
	}
}
