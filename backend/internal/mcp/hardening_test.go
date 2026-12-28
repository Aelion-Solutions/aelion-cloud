package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
)

func TestMCPOriginValidationAndHardening(t *testing.T) {
	h := NewHandler(Deps{
		JWTSecret:      "mcp-test-secret",
		AllowedOrigins: []string{"https://panel.example.com"},
	})

	tok, err := auth.SignAccessToken("mcp-test-secret", auth.Claims{
		UserID:   "u-viewer",
		Username: "viewer",
		Role:     "viewer",
	}, 0)
	require.NoError(t, err)

	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)

	t.Run("rejects untrusted cross-origin request with 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
		req.Host = "panel.internal:3000"
		req.Header.Set("Origin", "https://evil.attacker.test")
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Body.String(), "FORBIDDEN_ORIGIN")
	})

	t.Run("accepts explicitly allowed Origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
		req.Host = "panel.internal:3000"
		req.Header.Set("Origin", "https://panel.example.com")
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.NotEqual(t, http.StatusForbidden, rec.Code)
	})

	t.Run("health_check requires logs.read permission", func(t *testing.T) {
		p := &auth.Principal{UserID: "u-viewer", Username: "viewer", Role: "viewer", Method: auth.MethodAPIKey, Permissions: []string{"servers.read"}}
		res := h.toolHealthCheck(context.Background(), p, map[string]any{})
		assert.True(t, res.IsError)
		assert.Contains(t, res.Content[0].Text, "logs.read")
	})

	t.Run("argIntStrict rejects null, string, float, NaN, and out-of-range", func(t *testing.T) {
		for _, bad := range []any{nil, "10", true, 1.5, math.NaN(), -1, 1001} {
			_, err := argIntStrict(map[string]any{"maxInstances": bad}, "maxInstances", 1, 1000)
			assert.Error(t, err, "expected error for %#v", bad)
		}
		got, err := argIntStrict(map[string]any{"maxInstances": float64(5)}, "maxInstances", 1, 1000)
		require.NoError(t, err)
		assert.Equal(t, 5, got)
	})

	t.Run("isBlockedAelionFilePath blocks forwarding.secret, env, and private keys", func(t *testing.T) {
		for _, blocked := range []string{"forwarding.secret", "sub/forwarding.secret", ".env", ".env.production", "certs/server.pem", "tls.key", "plugins/aero.ae"} {
			assert.True(t, isBlockedAelionFilePath(blocked), "expected %q to be blocked", blocked)
		}
		assert.False(t, isBlockedAelionFilePath("server.properties"))
	})

	t.Run("sliceRange defaults to limit 50 and jsonTextResult truncates oversized payloads", func(t *testing.T) {
		items := make([]int, 120)
		page, meta := sliceRange(items, map[string]any{})
		assert.Len(t, page, 50)
		assert.Equal(t, true, meta["hasMore"])

		big := jsonTextResult(map[string]any{"blob": strings.Repeat("A", maxToolResponseBytes+1024)})
		assert.False(t, big.IsError)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal([]byte(big.Content[0].Text), &decoded))
		assert.Equal(t, true, decoded["truncated"])
	})
}
