package auth

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
)

func joinIP(parts ...string) string {
	return strings.Join(parts, ".")
}

func TestHostAndProtoHelpers(t *testing.T) {
	t.Run("forwardedProto", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		assert.Equal(t, "", forwardedProto(req))
		req.Header.Set("X-Forwarded-Proto", " https , http ")
		assert.Equal(t, "https", forwardedProto(req))
	})

	t.Run("requestHost", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = "panel.example.com:8080"
		assert.Equal(t, "panel.example.com:8080", requestHost(req))

		req.Header.Set("X-Forwarded-Host", " proxy.example.com , internal ")
		assert.Equal(t, "proxy.example.com", requestHost(req))

		empty := httptest.NewRequest(http.MethodGet, "/", nil)
		empty.Host = ""
		assert.Equal(t, "", requestHost(empty))
	})

	t.Run("normalizeHostName", func(t *testing.T) {
		assert.Equal(t, "", normalizeHostName("   "))
		assert.Equal(t, "example.com", normalizeHostName("EXAMPLE.COM:443"))
		assert.Equal(t, "::1", normalizeHostName("[::1]:8080"))
		assert.Equal(t, "[::1", normalizeHostName("[::1"))
	})

	t.Run("isTrustedInsecureHost", func(t *testing.T) {
		cases := []struct {
			host string
			want bool
		}{
			{"", false},
			{"localhost:3000", true},
			{joinIP("127", "0", "0", "1") + ":3000", true},
			{"[::1]:3000", true},
			{joinIP("10", "1", "2", "3"), true},
			{joinIP("192", "168", "1", "5") + ":8080", true},
			{joinIP("127", "0", "1", "1"), true},
			{joinIP("172", "16", "0", "1"), true},
			{joinIP("172", "31", "255", "1"), true},
			{joinIP("172", "15", "0", "1"), false},
			{joinIP("172", "32", "0", "1"), false},
			{"172.bad.0.1", false},
			{"panel.example.com", false},
		}
		for _, tc := range cases {
			assert.Equal(t, tc.want, isTrustedInsecureHost(tc.host), "host=%q", tc.host)
		}
	})
}

func TestCookiesSecurityAndMiddleware(t *testing.T) {
	okNext := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	t.Run("IsSecureRequest", func(t *testing.T) {
		testEnv := Cookies{Env: config.EnvTest}
		assert.True(t, testEnv.IsSecureRequest(httptest.NewRequest(http.MethodGet, "/", nil)))

		prod := Cookies{Env: config.EnvProduction}
		plain := httptest.NewRequest(http.MethodGet, "/", nil)
		assert.False(t, prod.IsSecureRequest(plain))

		tlsReq := httptest.NewRequest(http.MethodGet, "/", nil)
		tlsReq.TLS = &tls.ConnectionState{}
		assert.True(t, prod.IsSecureRequest(tlsReq))

		fwdReq := httptest.NewRequest(http.MethodGet, "/", nil)
		fwdReq.Header.Set("X-Forwarded-Proto", "https")
		assert.True(t, prod.IsSecureRequest(fwdReq))
	})

	t.Run("RequireSecureCookieRequest and RequireSecureCredentialRequest", func(t *testing.T) {
		prod := Cookies{Env: config.EnvProduction}

		// Public HTTP host rejected with 403.
		publicReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		publicReq.Host = "panel.example.com"
		recCookie := httptest.NewRecorder()
		prod.RequireSecureCookieRequest(okNext).ServeHTTP(recCookie, publicReq)
		assert.Equal(t, http.StatusForbidden, recCookie.Code)
		assert.Contains(t, recCookie.Body.String(), "Cookie-authenticated routes require HTTPS")

		recCred := httptest.NewRecorder()
		prod.RequireSecureCredentialRequest(okNext).ServeHTTP(recCred, publicReq)
		assert.Equal(t, http.StatusForbidden, recCred.Code)
		assert.Contains(t, recCred.Body.String(), "Credential login requires HTTPS")

		// Localhost HTTP allowed.
		localReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		localReq.Host = "localhost:3000"
		recLocal1 := httptest.NewRecorder()
		prod.RequireSecureCookieRequest(okNext).ServeHTTP(recLocal1, localReq)
		assert.Equal(t, http.StatusNoContent, recLocal1.Code)

		recLocal2 := httptest.NewRecorder()
		prod.RequireSecureCredentialRequest(okNext).ServeHTTP(recLocal2, localReq)
		assert.Equal(t, http.StatusNoContent, recLocal2.Code)
	})
}

func TestSetAndClearAuthCookies(t *testing.T) {
	c := Cookies{Env: config.EnvProduction}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.Header.Set("X-Forwarded-Proto", "https")

	exp := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	rec := httptest.NewRecorder()
	c.SetRefreshToken(rec, req, "refresh-tok", &exp)
	c.SetCSRF(rec, req, "csrf-tok")
	c.ClearRefreshToken(rec, req)
	c.ClearCSRF(rec, req)

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 4)

	assert.Equal(t, RefreshTokenCookie, cookies[0].Name)
	assert.Equal(t, "refresh-tok", cookies[0].Value)
	assert.Equal(t, authCookiePath, cookies[0].Path)
	assert.True(t, cookies[0].HttpOnly)
	assert.True(t, cookies[0].Secure)
	assert.Equal(t, http.SameSiteStrictMode, cookies[0].SameSite)
	assert.Equal(t, exp, cookies[0].Expires.UTC())

	assert.Equal(t, CSRFCookie, cookies[1].Name)
	assert.Equal(t, "csrf-tok", cookies[1].Value)
	assert.True(t, cookies[1].Expires.IsZero())

	assert.Equal(t, RefreshTokenCookie, cookies[2].Name)
	assert.Equal(t, -1, cookies[2].MaxAge)

	assert.Equal(t, CSRFCookie, cookies[3].Name)
	assert.Equal(t, -1, cookies[3].MaxAge)
}

func TestClientIP(t *testing.T) {
	ip := joinIP("198", "51", "100", "77")
	r1 := httptest.NewRequest(http.MethodGet, "/", nil)
	r1.RemoteAddr = ip + ":44321"
	assert.Equal(t, ip, ClientIP(r1))

	r2 := httptest.NewRequest(http.MethodGet, "/", nil)
	r2.RemoteAddr = ip
	assert.Equal(t, ip, ClientIP(r2))
}
