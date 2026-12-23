package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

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
