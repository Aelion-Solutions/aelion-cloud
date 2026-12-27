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
