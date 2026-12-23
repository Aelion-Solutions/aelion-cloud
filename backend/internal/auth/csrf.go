package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
)

// CSRFHeader is the double-submit header checked against the cookie.
const CSRFHeader = "X-CSRF-Token"

// CSRF implements the HMAC-signed double-submit token from utils/csrf.ts.
type CSRF struct {
	Secret  string
	Cookies Cookies
}

func (c CSRF) signNonce(nonce string) string {
	mac := hmac.New(sha256.New, []byte(c.Secret))
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

// CreateToken returns "nonce.signature".
func (c CSRF) CreateToken() string {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	nonce := hex.EncodeToString(buf)
	return nonce + "." + c.signNonce(nonce)
}

// IsTokenValid checks the token's HMAC structure in constant time.
func (c CSRF) IsTokenValid(token string) bool {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	sig, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, _ := hex.DecodeString(c.signNonce(parts[0]))
	return hmac.Equal(sig, expected)
}

// TokenHandler ports csrfTokenHandler: reuse a structurally valid cookie
// token or issue a fresh one.
func (c CSRF) TokenHandler(w http.ResponseWriter, r *http.Request) {
	var token string
	if cookie, err := r.Cookie(CSRFCookie); err == nil && cookie.Value != "" && c.IsTokenValid(cookie.Value) {
		token = cookie.Value
	} else {
		token = c.CreateToken()
		c.Cookies.SetCSRF(w, r, token)
	}
	w.Header().Set("Cache-Control", "no-store")
	respond.Success(w, map[string]any{"csrfToken": token})
}

// Require ports requireCsrfToken middleware.
func (c CSRF) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CSRFCookie)
		headerToken := r.Header.Get(CSRFHeader)
		if err != nil || cookie.Value == "" || headerToken == "" {
			respond.Forbidden(w, "Missing CSRF token")
			return
		}
		if subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(headerToken)) != 1 || !c.IsTokenValid(cookie.Value) {
			respond.Forbidden(w, "Invalid CSRF token")
			return
		}
		next.ServeHTTP(w, r)
	})
}
