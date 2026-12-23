package auth

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
)

// Cookie names and flags mirror backend/utils/auth-cookies.ts.
const (
	RefreshTokenCookie = "aelion_refresh_token"
	CSRFCookie         = "aelion_csrf_token"
	authCookiePath     = "/api/auth"
)

// Cookies bundles the request-sensitive cookie policy.
type Cookies struct {
	Env config.Environment
}

func forwardedProto(r *http.Request) string {
	v := r.Header.Get("X-Forwarded-Proto")
	if v == "" {
		return ""
	}
	return strings.TrimSpace(strings.Split(v, ",")[0])
}

func requestHost(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-Host"); strings.TrimSpace(v) != "" {
		return strings.TrimSpace(strings.Split(v, ",")[0])
	}
	if r.Host != "" {
		return strings.TrimSpace(r.Host)
	}
	return ""
}

func normalizeHostName(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if strings.HasPrefix(host, "[") {
		if end := strings.Index(host, "]"); end >= 0 {
			return strings.ToLower(host[1:end])
		}
		return strings.ToLower(host)
	}
	return strings.ToLower(strings.Split(host, ":")[0])
}

func isTrustedInsecureHost(host string) bool {
	h := normalizeHostName(host)
	if h == "" {
		return false
	}
	if h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	if strings.HasPrefix(h, "10.") || strings.HasPrefix(h, "192.168.") || strings.HasPrefix(h, "127.") {
		return true
	}
	if strings.HasPrefix(h, "172.") {
		parts := strings.Split(h, ".")
		if len(parts) > 1 {
			if n, err := strconv.Atoi(parts[1]); err == nil {
				return n >= 16 && n <= 31
			}
		}
	}
	return false
}

// IsSecureRequest mirrors isSecureCookieRequest.
func (c Cookies) IsSecureRequest(r *http.Request) bool {
	if c.Env == config.EnvTest {
		return true
	}
	return r.TLS != nil || forwardedProto(r) == "https"
}

func (c Cookies) canUseAuthCookies(r *http.Request) bool {
	return c.Env == config.EnvTest || c.IsSecureRequest(r) || isTrustedInsecureHost(requestHost(r))
}

// RequireSecureCookieRequest ports requireSecureCookieRequest middleware.
func (c Cookies) RequireSecureCookieRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.canUseAuthCookies(r) {
			respond.Forbidden(w, "Cookie-authenticated routes require HTTPS unless you are connecting to localhost or a private-network host.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireSecureCredentialRequest ports requireSecureCredentialRequest.
func (c Cookies) RequireSecureCredentialRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !c.canUseAuthCookies(r) {
			respond.Forbidden(w, "Credential login requires HTTPS unless you are connecting to localhost or a private-network host.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (c Cookies) newAuthCookie(r *http.Request, name, value string, expires *time.Time) *http.Cookie {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     authCookiePath,
		HttpOnly: true,
		Secure:   c.IsSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
	}
	if expires != nil {
		cookie.Expires = expires.UTC()
	}
	return cookie
}

// SetRefreshToken writes the httpOnly refresh cookie. A nil expiry produces a
// session cookie (rememberMe = false).
func (c Cookies) SetRefreshToken(w http.ResponseWriter, r *http.Request, token string, expires *time.Time) {
	http.SetCookie(w, c.newAuthCookie(r, RefreshTokenCookie, token, expires))
}

// ClearRefreshToken removes the refresh cookie.
func (c Cookies) ClearRefreshToken(w http.ResponseWriter, r *http.Request) {
	cookie := c.newAuthCookie(r, RefreshTokenCookie, "", nil)
	cookie.MaxAge = -1
	cookie.Expires = time.Unix(0, 0)
	http.SetCookie(w, cookie)
}

// SetCSRF writes the CSRF cookie (double-submit pattern; readable path-scoped).
func (c Cookies) SetCSRF(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, c.newAuthCookie(r, CSRFCookie, token, nil))
}

// ClearCSRF removes the CSRF cookie.
func (c Cookies) ClearCSRF(w http.ResponseWriter, r *http.Request) {
	cookie := c.newAuthCookie(r, CSRFCookie, "", nil)
	cookie.MaxAge = -1
	cookie.Expires = time.Unix(0, 0)
	http.SetCookie(w, cookie)
}

// ClientIP extracts the request IP (chi's RealIP middleware already rewrites
// RemoteAddr when TRUST_PROXY is enabled).
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
