package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeAeroSelfStatusBody_ReadinessFields(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/aero/v1/self/status", strings.NewReader(`{
		"motd": "Lobby",
		"readinessState": "pending",
		"readinessReason": "waiting for PluginA",
		"localJoinable": true
	}`))
	body := decodeAeroSelfStatusBody(req)
	if body.ReadinessState == nil || *body.ReadinessState != "pending" {
		t.Fatalf("ReadinessState = %v, want pending", body.ReadinessState)
	}
	if body.ReadinessReason == nil || *body.ReadinessReason != "waiting for PluginA" {
		t.Fatalf("ReadinessReason = %v, want 'waiting for PluginA'", body.ReadinessReason)
	}
	if body.LocalJoinable == nil || !*body.LocalJoinable {
		t.Fatalf("LocalJoinable = %v, want true", body.LocalJoinable)
	}

	// Wrong JSON types are ignored cleanly (non-400 Aero self-status contract).
	badReq := httptest.NewRequest(http.MethodPost, "/api/aero/v1/self/status", strings.NewReader(`{
		"readinessState": 123,
		"readinessReason": ["nope"]
	}`))
	badBody := decodeAeroSelfStatusBody(badReq)
	if badBody.ReadinessState != nil || badBody.ReadinessReason != nil {
		t.Fatalf("expected non-string readiness fields ignored, got state=%v reason=%v", badBody.ReadinessState, badBody.ReadinessReason)
	}
}

func TestDecodeAeroSelfStatusBody_TpsArrayAndGameMetadata(t *testing.T) {
	// Aero sends tps as [1m, 5m, 15m] array plus optional gameGroup/mapName.
	req := httptest.NewRequest(http.MethodPost, "/api/aero/v1/self/status", strings.NewReader(`{
		"tps": [19.95, 19.9, 19.8],
		"gameGroup": "bedwars-4v4",
		"mapName": "Airshow"
	}`))
	body := decodeAeroSelfStatusBody(req)
	if body.Tps == nil || *body.Tps != 19.95 {
		t.Fatalf("Tps = %v, want 19.95", body.Tps)
	}
	if body.GameGroup == nil || *body.GameGroup != "bedwars-4v4" {
		t.Fatalf("GameGroup = %v, want bedwars-4v4", body.GameGroup)
	}
	if body.MapName == nil || *body.MapName != "Airshow" {
		t.Fatalf("MapName = %v, want Airshow", body.MapName)
	}

	// Scalar tps still works cleanly.
	scalarReq := httptest.NewRequest(http.MethodPost, "/api/aero/v1/self/status", strings.NewReader(`{"tps": 20.0}`))
	scalarBody := decodeAeroSelfStatusBody(scalarReq)
	if scalarBody.Tps == nil || *scalarBody.Tps != 20.0 {
		t.Fatalf("scalar Tps = %v, want 20.0", scalarBody.Tps)
	}

	// Invalid / out-of-range tps and wrong-typed metadata are ignored cleanly.
	for _, raw := range []string{
		`{"tps": []}`,
		`{"tps": ["20.0"]}`,
		`{"tps": [-1.0, 20.0, 20.0]}`,
		`{"tps": [101.0, 20.0, 20.0]}`,
		`{"tps": -0.5}`,
		`{"tps": 150.0}`,
		`{"tps": "fast", "gameGroup": 42, "mapName": true}`,
	} {
		bad := decodeAeroSelfStatusBody(httptest.NewRequest(http.MethodPost, "/api/aero/v1/self/status", strings.NewReader(raw)))
		if bad.Tps != nil || bad.GameGroup != nil || bad.MapName != nil {
			t.Fatalf("for %s: expected nil tps/gameGroup/mapName, got %+v", raw, bad)
		}
	}
}
