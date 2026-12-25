// Package auth ports the TypeScript backend's authentication surface:
// JWT access tokens, API keys, RBAC authorization middleware, auth cookies,
// CSRF double-submit tokens and TOTP secret encryption.
package auth

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims mirrors backend/types/jwt.ts (JwtClaims).
type Claims struct {
	UserID      string   `json:"userId"`
	Username    string   `json:"username"`
	Role        string   `json:"role"`
	RoleID      string   `json:"roleId,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	SessionID   string   `json:"sessionId,omitempty"`
	Type        string   `json:"type,omitempty"`
	AuthVersion int64    `json:"av,omitempty"`
	jwt.RegisteredClaims
}

var ErrTokenExpired = errors.New("token expired")

// SignAccessToken issues an HS256 JWT with the given lifetime.
func SignAccessToken(secret string, claims Claims, lifetime time.Duration) (string, error) {
	now := time.Now()
	if claims.Type == "" {
		claims.Type = "access"
	}
	claims.IssuedAt = jwt.NewNumericDate(now)
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(lifetime))
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// VerifyAccessToken parses and validates a JWT. Expired tokens return
// ErrTokenExpired so callers can emit the TOKEN_EXPIRED error code.
func VerifyAccessToken(secret, tokenString string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, err
	}
	if strings.TrimSpace(claims.UserID) == "" {
		return nil, errors.New("token missing userId")
	}
	if claims.Type != "" && claims.Type != "access" {
		return nil, fmt.Errorf("unexpected token type %q", claims.Type)
	}
	return claims, nil
}

// ParseLifetime parses JWT lifetime strings like the TS `expiresIn` values
// ("15m", "12h", "7d", "30s", or bare seconds).
func ParseLifetime(v string, fallback time.Duration) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback
	}
	if n, err := strconv.Atoi(v); err == nil {
		return time.Duration(n) * time.Second
	}
	if strings.HasSuffix(v, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(v, "d")); err == nil {
			return time.Duration(n) * 24 * time.Hour
		}
		return fallback
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	return fallback
}
