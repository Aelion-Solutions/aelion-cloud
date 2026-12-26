package mcp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
)

// authenticateRequest enforces strict header-only authentication for /mcp.
// Browser cookies are intentionally ignored and rejected to prevent CSRF.
func (h *Handler) authenticateRequest(r *http.Request) (*auth.Principal, int, string) {
	ctx := r.Context()

	if rawHeader := strings.TrimSpace(r.Header.Get("X-API-Key")); rawHeader != "" {
		principal, err := auth.AuthenticateAPIKey(ctx, h.deps.Queries, rawHeader)
		if err != nil {
			switch {
			case errors.Is(err, auth.ErrInvalidAPIKey):
				return nil, http.StatusUnauthorized, "Invalid or expired API key"
			case errors.Is(err, auth.ErrUserInactive):
				return nil, http.StatusUnauthorized, "User account is inactive"
			default:
				return nil, http.StatusInternalServerError, "Authentication failed"
			}
		}
		return principal, http.StatusOK, ""
	}

	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return nil, http.StatusUnauthorized, "Header authentication required (X-API-Key or Authorization: Bearer)"
	}
	token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if token == "" {
		return nil, http.StatusUnauthorized, "Missing bearer token"
	}
	claims, err := auth.VerifyAccessToken(h.deps.JWTSecret, token)
	if err != nil {
		if errors.Is(err, auth.ErrTokenExpired) {
			return nil, http.StatusUnauthorized, "Access token has expired"
		}
		return nil, http.StatusUnauthorized, "Invalid access token"
	}
	if err := auth.ValidateJWTStatus(ctx, claims, h.deps.Queries, h.deps.Redis, h.deps.StrictAuth); err != nil {
		switch {
		case errors.Is(err, auth.ErrUserInactive):
			return nil, http.StatusUnauthorized, "User account is inactive"
		case errors.Is(err, auth.ErrTokenRevoked):
			return nil, http.StatusUnauthorized, "Access token has been revoked"
		default:
			return nil, http.StatusInternalServerError, "Authentication failed"
		}
	}
	return &auth.Principal{
		UserID:      claims.UserID,
		Username:    claims.Username,
		Role:        claims.Role,
		RoleID:      claims.RoleID,
		Permissions: claims.Permissions,
		Method:      auth.MethodJWT,
	}, http.StatusOK, ""
}

// hasPermission enforces RBAC for MCP tool & resource calls.
// API keys are strictly limited to their explicit scoped permissions (no role bypass).
func (h *Handler) hasPermission(ctx context.Context, p *auth.Principal, required ...string) (bool, error) {
	if p == nil {
		return false, nil
	}
	if len(required) == 0 {
		return true, nil
	}
	if p.Method == auth.MethodAPIKey {
		return auth.HasAllPermissions(required, p.Permissions), nil
	}
	if p.Role == "admin" {
		return true, nil
	}
	var rolePerms []string
	if h.deps.Roles != nil {
		roleData, err := h.deps.Roles.BySlug(ctx, p.Role)
		if err != nil {
			return false, err
		}
		if roleData != nil && containsPerm(roleData.Permissions, "*") {
			return true, nil
		}
		if p.RoleID != "" {
			rolePerms, err = h.deps.Roles.PermissionsByID(ctx, p.RoleID)
		} else {
			rolePerms, err = h.deps.Roles.PermissionsBySlug(ctx, p.Role)
		}
		if err != nil {
			return false, err
		}
	}
	combined := auth.UnionPermissions(rolePerms, p.Permissions)
	return auth.HasAllPermissions(required, combined), nil
}

func containsPerm(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
