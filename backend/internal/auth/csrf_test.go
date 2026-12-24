package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
)

func newTestCSRF() CSRF {
	return CSRF{Secret: "test-secret", Cookies: Cookies{Env: config.EnvTest}}
}

func TestCSRFTokenValid(t *testing.T) {
	c := newTestCSRF()
	token := c.CreateToken()
	assert.True(t, c.IsTokenValid(token))
}

func TestCSRFTokenTampered(t *testing.T) {
	c := newTestCSRF()
	token := c.CreateToken()

	assert.False(t, c.IsTokenValid(token+"00"))
	assert.False(t, c.IsTokenValid("deadbeef."+token))
	assert.False(t, c.IsTokenValid("no-dot-token"))
	assert.False(t, c.IsTokenValid(""))
	assert.False(t, c.IsTokenValid("."))
	// Token signed with a different secret is rejected.
	other := CSRF{Secret: "other-secret", Cookies: Cookies{Env: config.EnvTest}}
	assert.False(t, c.IsTokenValid(other.CreateToken()))
}

func TestCSRFTokenHandler(t *testing.T) {
	c := newTestCSRF()

	// Fresh request issues a new token and sets the CSRF cookie.
	rec := httptest.NewRecorder()
	c.TokenHandler(rec, httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	var env struct {
		Success bool `json:"success"`
		Data    struct {
			CSRFToken string `json:"csrfToken"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	assert.True(t, env.Success)
	assert.True(t, c.IsTokenValid(env.Data.CSRFToken))
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	assert.Equal(t, env.Data.CSRFToken, cookies[0].Value)

	// Valid existing cookie is reused without emitting a new Set-Cookie.
	reqReuse := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
	reqReuse.AddCookie(&http.Cookie{Name: CSRFCookie, Value: env.Data.CSRFToken})
	recReuse := httptest.NewRecorder()
	c.TokenHandler(recReuse, reqReuse)
	assert.Equal(t, http.StatusOK, recReuse.Code)
	assert.Empty(t, recReuse.Result().Cookies())
	var envReuse struct {
		Data struct {
			CSRFToken string `json:"csrfToken"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recReuse.Body.Bytes(), &envReuse))
	assert.Equal(t, env.Data.CSRFToken, envReuse.Data.CSRFToken)

	// Invalid existing cookie rotates to a fresh token.
	reqBad := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
	reqBad.AddCookie(&http.Cookie{Name: CSRFCookie, Value: "tampered.token"})
	recBad := httptest.NewRecorder()
	c.TokenHandler(recBad, reqBad)
	assert.Equal(t, http.StatusOK, recBad.Code)
	require.Len(t, recBad.Result().Cookies(), 1)
	assert.True(t, c.IsTokenValid(recBad.Result().Cookies()[0].Value))
}

func TestCSRFRequireMiddleware(t *testing.T) {
	c := newTestCSRF()
	token := c.CreateToken()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := c.Require(next)

	// Missing everything -> 403.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Cookie without header -> 403.
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.AddCookie(&http.Cookie{Name: CSRFCookie, Value: token})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Mismatched header -> 403.
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.AddCookie(&http.Cookie{Name: CSRFCookie, Value: token})
	req.Header.Set(CSRFHeader, c.CreateToken())
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// Matching double-submit -> pass through.
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.AddCookie(&http.Cookie{Name: CSRFCookie, Value: token})
	req.Header.Set(CSRFHeader, token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code)
}
