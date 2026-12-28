package mcp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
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
		case errors.Is(err, auth.ErrRevocationCheckFailed):
			return nil, http.StatusServiceUnavailable, "Authentication service temporarily unavailable"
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
// For JWT callers, live DB role + user permissions are authoritative (stale
// JWT claims.Permissions are never unioned). For API keys, the key's explicit
// scoped permissions are intersected with the owner's live DB permissions.
func (h *Handler) hasPermission(ctx context.Context, p *auth.Principal, required ...string) (bool, error) {
	if p == nil {
		return false, nil
	}
	if len(required) == 0 {
		return true, nil
	}

	liveRoleID := p.RoleID
	liveRoleSlug := p.Role
	var dbUserPerms []string
	if h.deps.Queries != nil && p.UserID != "" {
		if userRow, err := h.deps.Queries.GetUserWithRoleByID(ctx, p.UserID); err == nil && userRow.ID == p.UserID {
			if !userRow.IsActive {
				return false, nil
			}
			// Always clear stale JWT role claims once the DB row is loaded,
			// even when role_id is NULL (role cleared/removed).
			liveRoleID = ""
			liveRoleSlug = ""
			if userRow.RoleID != nil && *userRow.RoleID != "" {
				liveRoleID = *userRow.RoleID
			}
			if userRow.RoleSlug != nil && *userRow.RoleSlug != "" {
				liveRoleSlug = *userRow.RoleSlug
			}
			dbUserPerms = common.StringsFromJSON(userRow.Permissions)
		} else if errors.Is(err, pgx.ErrNoRows) {
			if h.deps.StrictAuth {
				return false, nil
			}
		} else if err != nil {
			return false, err
		}
	}

	var rolePerms []string
	if h.deps.Roles != nil {
		var roleData *struct{ perms []string }
		if liveRoleID != "" {
			if r, err := h.deps.Roles.ByID(ctx, liveRoleID); err != nil {
				return false, err
			} else if r != nil {
				roleData = &struct{ perms []string }{perms: r.Permissions}
				if r.Slug != "" {
					liveRoleSlug = r.Slug
				}
			}
		}
		if roleData == nil && liveRoleSlug != "" {
			if r, err := h.deps.Roles.BySlug(ctx, liveRoleSlug); err != nil {
				return false, err
			} else if r != nil {
				roleData = &struct{ perms []string }{perms: r.Permissions}
			}
		}
		if roleData != nil {
			rolePerms = roleData.perms
		}
	}

	isLiveAdmin := liveRoleSlug == "admin" || containsPerm(rolePerms, "*") || containsPerm(dbUserPerms, "*")
	ownerEffective := auth.UnionPermissions(rolePerms, dbUserPerms)
	if isLiveAdmin {
		ownerEffective = []string{"*"}
	}

	if p.Method == auth.MethodAPIKey {
		if h.deps.Roles == nil && len(ownerEffective) == 0 && liveRoleSlug == "" {
			return auth.HasAllPermissions(required, p.Permissions), nil
		}
		scoped := auth.IntersectPermissions(p.Permissions, ownerEffective)
		return auth.HasAllPermissions(required, scoped), nil
	}

	if isLiveAdmin {
		return true, nil
	}
	return auth.HasAllPermissions(required, ownerEffective), nil
}

func containsPerm(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
