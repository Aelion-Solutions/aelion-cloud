package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Method identifies how a request was authenticated.
type Method string

const (
	MethodJWT    Method = "jwt"
	MethodAPIKey Method = "apikey"
)

// Principal is the authenticated identity attached to the request context
// (the TS `req.user` + `req.authMethod`).
type Principal struct {
	UserID      string
	Username    string
	Role        string
	RoleID      string
	Permissions []string
	Method      Method
}

type ctxKey struct{}

// FromContext returns the authenticated principal, or nil.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// Middleware provides Authenticate / Authorize, porting middleware/auth.ts.
type Middleware struct {
	cfg   *config.Config
	q     *db.Queries
	roles *roles.Service
	audit *audit.Logger
	log   *slog.Logger

	// AccessTokenLifetime is derived from JWT_EXPIRES_IN.
	AccessTokenLifetime time.Duration
}

func NewMiddleware(cfg *config.Config, st *store.Store, rolesSvc *roles.Service, auditLog *audit.Logger) *Middleware {
	return &Middleware{
		cfg:                 cfg,
		q:                   st.Queries,
		roles:               rolesSvc,
		audit:               auditLog,
		log:                 applog.With("auth"),
		AccessTokenLifetime: ParseLifetime(cfg.JWT.ExpiresIn, 15*time.Minute),
	}
}

// Authenticate validates identity via API key (X-API-Key) or JWT bearer
// token, matching the TS error codes exactly.
func (m *Middleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
			m.authenticateWithAPIKey(w, r, next, apiKey)
			return
		}

		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			respond.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "No authentication provided")
			return
		}
		token := strings.TrimPrefix(authHeader, "Bearer ")
		claims, err := VerifyAccessToken(m.cfg.JWT.Secret, token)
		if err != nil {
			if errors.Is(err, ErrTokenExpired) {
				respond.Error(w, http.StatusUnauthorized, "TOKEN_EXPIRED", "Access token has expired")
				return
			}
			m.log.Warn("Invalid token attempt", "ip", ClientIP(r), "error", err.Error(), "requestId", middleware.GetReqID(r.Context()))
			respond.Error(w, http.StatusUnauthorized, "INVALID_TOKEN", "Invalid access token")
			return
		}
		principal := &Principal{
			UserID:      claims.UserID,
			Username:    claims.Username,
			Role:        claims.Role,
			RoleID:      claims.RoleID,
			Permissions: claims.Permissions,
			Method:      MethodJWT,
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, principal)))
	})
}

func (m *Middleware) authenticateWithAPIKey(w http.ResponseWriter, r *http.Request, next http.Handler, apiKey string) {
	ctx := r.Context()
	hashed := HashAPIKey(StripAPIKeyPrefix(apiKey))

	keyRecord, err := m.q.GetActiveAPIKeyByHash(ctx, hashed)
	if errors.Is(err, pgx.ErrNoRows) {
		prefix := apiKey
		if len(prefix) > 11 {
			prefix = prefix[:11]
		}
		m.log.Warn("Invalid API key attempt", "ip", ClientIP(r), "keyPrefix", prefix, "requestId", middleware.GetReqID(ctx))
		respond.Error(w, http.StatusUnauthorized, "INVALID_API_KEY", "Invalid or expired API key")
		return
	}
	if err != nil {
		m.log.Error("API key authentication error", "error", err, "requestId", middleware.GetReqID(ctx))
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authentication failed")
		return
	}

	if err := m.q.TouchAPIKey(ctx, keyRecord.ID); err != nil {
		m.log.Error("API key authentication error", "error", err, "requestId", middleware.GetReqID(ctx))
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authentication failed")
		return
	}

	user, err := m.q.GetUserWithRoleByID(ctx, keyRecord.UserID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !user.IsActive) {
		respond.Error(w, http.StatusUnauthorized, "USER_INACTIVE", "User account is inactive")
		return
	}
	if err != nil {
		m.log.Error("API key authentication error", "error", err, "requestId", middleware.GetReqID(ctx))
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authentication failed")
		return
	}

	keyPermissions := common.StringsFromJSON(keyRecord.Permissions)
	userPermissions := common.StringsFromJSON(user.Permissions)
	roleSlug := ""
	if user.RoleSlug != nil {
		roleSlug = *user.RoleSlug
	}
	roleID := ""
	if user.RoleID != nil {
		roleID = *user.RoleID
	}

	permissions := keyPermissions
	if len(keyPermissions) == 0 || IsLegacyAPIKeyPermissions(keyPermissions) {
		roleRef := roleID
		if roleRef == "" {
			roleRef = roleSlug
		}
		permissions, err = m.roles.EffectivePermissions(ctx, roleRef, userPermissions)
		if err != nil {
			m.log.Error("API key authentication error", "error", err, "requestId", middleware.GetReqID(ctx))
			respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authentication failed")
			return
		}
	}

	principal := &Principal{
		UserID:      user.ID,
		Username:    user.Username,
		Role:        roleSlug,
		RoleID:      roleID,
		Permissions: permissions,
		Method:      MethodAPIKey,
	}
	next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, ctxKey{}, principal)))
}

// Authorize checks required permissions after Authenticate, mirroring the TS
// authorize(): admin/'*' bypass for JWT sessions, explicit lists for API keys.
func (m *Middleware) Authorize(requiredPermissions ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			principal := FromContext(ctx)
			if principal == nil {
				respond.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
				return
			}

			roleData, err := m.roles.BySlug(ctx, principal.Role)
			if err != nil {
				respond.Internal(w, "AUTH_ERROR", "Authorization failed")
				return
			}

			isAPIKey := principal.Method == MethodAPIKey
			if !isAPIKey && (principal.Role == "admin" || (roleData != nil && contains(roleData.Permissions, "*"))) {
				next.ServeHTTP(w, r)
				return
			}

			normalized := NormalizeRequiredPermissions(requiredPermissions)

			rolePermissions := []string{}
			if !isAPIKey {
				if principal.RoleID != "" {
					rolePermissions, err = m.roles.PermissionsByID(ctx, principal.RoleID)
				} else {
					rolePermissions, err = m.roles.PermissionsBySlug(ctx, principal.Role)
				}
				if err != nil {
					respond.Internal(w, "AUTH_ERROR", "Authorization failed")
					return
				}
			}

			userPermissions := principal.Permissions
			if userPermissions == nil {
				userPermissions = []string{}
			}
			allPermissions := UnionPermissions(rolePermissions, userPermissions)

			if !HasAllPermissions(normalized, allPermissions) {
				m.audit.Log(audit.Entry{
					UserID:   principal.UserID,
					Username: principal.Username,
					Action:   "access_violation",
					Resource: resourceFromPath(r.URL.Path),
					Details: map[string]any{
						"method":              r.Method,
						"path":                auditRequestPath(r),
						"requiredPermissions": normalized,
						"userPermissions":     userPermissions,
						"rolePermissions":     rolePermissions,
						"combinedPermissions": allPermissions,
						"userRole":            principal.Role,
					},
					IPAddress: ClientIP(r),
					UserAgent: r.UserAgent(),
				})
				m.log.Warn("Permission denied",
					"userId", principal.UserID,
					"username", principal.Username,
					"required", normalized,
					"userRole", principal.Role,
					"path", r.URL.Path,
					"method", r.Method,
					"requestId", middleware.GetReqID(ctx),
				)
				writeForbiddenWithRequestID(w, middleware.GetReqID(ctx))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// auditRequestPath mirrors Express req.path within a mounted /api/{resource} router.
func auditRequestPath(r *http.Request) string {
	resource := resourceFromPath(r.URL.Path)
	prefix := "/api/" + resource
	rel := strings.TrimPrefix(r.URL.Path, prefix)
	if rel == "" {
		return "/"
	}
	return rel
}

// resourceFromPath mimics req.baseUrl.replace('/api/',”) for audit entries.
func resourceFromPath(path string) string {
	trimmed := strings.TrimPrefix(path, "/api/")
	if trimmed == path || trimmed == "" {
		return "unknown"
	}
	if i := strings.IndexByte(trimmed, '/'); i > 0 {
		return trimmed[:i]
	}
	return trimmed
}

// writeForbiddenWithRequestID emits the TS authorize() failure body, which
// carries a requestId alongside code/message inside the error object.
func writeForbiddenWithRequestID(w http.ResponseWriter, requestID string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": false,
		"error": map[string]any{
			"code":      "FORBIDDEN",
			"message":   "Insufficient permissions for this action",
			"requestId": requestID,
		},
	})
}
