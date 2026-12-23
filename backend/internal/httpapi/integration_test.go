//go:build integration

package httpapi_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
)

func TestHTTP_SetupLoginRBACServersSettingsAPIKey(t *testing.T) {
	h := testutil.NewHarness(t)

	resp, env := h.Do(http.MethodGet, "/api/setup/status", nil, nil)
	var status struct {
		SetupRequired bool `json:"setupRequired"`
	}
	testutil.MustSuccess(t, resp, env, &status)
	if !status.SetupRequired {
		t.Fatalf("expected setupRequired true on fresh database")
	}

	adminPassword := h.CompleteSetup()
	adminClient := h.LoginSession("admin", adminPassword)

	resp, env = h.DoWithClient(adminClient, http.MethodGet, "/api/users/me", nil, nil)
	var me struct {
		Username string `json:"username"`
	}
	testutil.MustSuccess(t, resp, env, &me)
	if me.Username != "admin" {
		t.Fatalf("expected admin user, got %+v", me)
	}

	resp, env = h.DoWithClient(adminClient, http.MethodPost, "/api/users", map[string]any{
		"username": "viewer1",
		"email":    "viewer@test.local",
		"password": "ViewerPass123!",
		"role":     "viewer",
	}, nil)
	testutil.MustSuccess(t, resp, env, nil)

	viewerClient := h.LoginSession("viewer1", "ViewerPass123!")
	resp, env = h.DoWithClient(viewerClient, http.MethodGet, "/api/settings", nil, nil)
	testutil.MustError(t, resp, env, http.StatusForbidden, "FORBIDDEN")

	resp, env = h.DoWithClient(adminClient, http.MethodGet, "/api/settings", nil, nil)
	var settings map[string]any
	testutil.MustSuccess(t, resp, env, &settings)
	if len(settings) == 0 {
		t.Fatalf("expected settings payload")
	}

	serverBody := map[string]any{
		"name":     "integration-srv",
		"software": "paper",
		"memory":   1024,
	}
	resp, env = h.DoWithClient(adminClient, http.MethodPost, "/api/servers", serverBody, nil)
	testutil.MustError(t, resp, env, http.StatusBadRequest, "NODE_OFFLINE")

	resp, env = h.DoWithClient(adminClient, http.MethodPost, "/api/users/me/api-keys", map[string]any{
		"name":        "integration",
		"permissions": []string{"users.read"},
	}, nil)
	var keyResp struct {
		Key string `json:"key"`
	}
	testutil.MustSuccess(t, resp, env, &keyResp)
	if keyResp.Key == "" {
		t.Fatalf("expected api key in response")
	}

	resp, env = h.DoAPIKey(http.MethodGet, "/api/users/me", keyResp.Key, nil)
	testutil.MustSuccess(t, resp, env, &me)
}

func TestHTTP_EnvelopeShape(t *testing.T) {
	h := testutil.NewHarness(t)
	_, env := h.Do(http.MethodGet, "/api/setup/status", nil, nil)
	raw, _ := json.Marshal(env)
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := decoded["success"]; !ok {
		t.Fatalf("missing success field: %s", string(raw))
	}
	if _, ok := decoded["data"]; !ok {
		t.Fatalf("missing data field: %s", string(raw))
	}
}

func TestHTTP_SetupVerifyToken(t *testing.T) {
	h := testutil.NewHarness(t)

	tokenBytes, err := os.ReadFile(filepath.Join(h.DataDir, "setup.token"))
	if err != nil {
		t.Fatalf("read setup token: %v", err)
	}
	token := strings.TrimSpace(string(tokenBytes))

	resp, env := h.Do(http.MethodGet, "/api/setup/verify-token", nil, nil)
	var invalid struct {
		Valid bool `json:"valid"`
	}
	testutil.MustSuccess(t, resp, env, &invalid)
	if invalid.Valid {
		t.Fatal("expected valid=false without token")
	}

	badHeaders := http.Header{}
	badHeaders.Set("X-Setup-Token", token+"x")
	resp, env = h.Do(http.MethodGet, "/api/setup/verify-token", nil, badHeaders)
	testutil.MustSuccess(t, resp, env, &invalid)
	if invalid.Valid {
		t.Fatal("expected valid=false for wrong token")
	}

	goodHeaders := http.Header{}
	goodHeaders.Set("X-Setup-Token", token)
	resp, env = h.Do(http.MethodGet, "/api/setup/verify-token", nil, goodHeaders)
	var valid struct {
		Valid bool `json:"valid"`
	}
	testutil.MustSuccess(t, resp, env, &valid)
	if !valid.Valid {
		t.Fatal("expected valid=true for correct token")
	}

	_ = h.CompleteSetup()

	resp, env = h.Do(http.MethodGet, "/api/setup/verify-token", nil, goodHeaders)
	testutil.MustError(t, resp, env, http.StatusForbidden, "FORBIDDEN")
}
