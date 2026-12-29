package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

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
	MethodJWT            Method = "jwt"
	MethodAPIKey         Method = "apikey"
	MethodTwoFactorSetup Method = "2fa_setup"
)

// Principal is the authenticated identity attached to the request context
// (the TS `req.user` + `req.authMethod`).
type Principal struct {
	UserID         string
	Username       string
	Role           string
	RoleID         string
	Permissions    []string
	Method         Method
	APIKeyID       string
	TokenID        string
	TokenExpiresAt time.Time
}

type ctxKey struct{}

// FromContext returns the authenticated principal, or nil.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// Middleware provides Authenticate / Authorize, porting middleware/auth.ts.
type Middleware struct {
	cfg           *config.Config
	q             *db.Queries
	mu            sync.RWMutex
	rdb           *redis.Client
	strictDBCheck bool
	roles         *roles.Service
	audit         *audit.Logger
	log           *slog.Logger

	// AccessTokenLifetime is derived from JWT_EXPIRES_IN.
	AccessTokenLifetime time.Duration
}

func NewMiddleware(cfg *config.Config, st *store.Store, rolesSvc *roles.Service, auditLog *audit.Logger) *Middleware {
	var q *db.Queries
	if st != nil {
		q = st.Queries
	}
	strict := cfg != nil && cfg.Server.Env != config.EnvTest && cfg.Server.Env != ""
	if strict && q != nil {
		RegisterProcessQueries(q)
	}
	return &Middleware{
		cfg:                 cfg,
		q:                   q,
		strictDBCheck:       strict,
		roles:               rolesSvc,
		audit:               auditLog,
		log:                 applog.With("auth"),
		AccessTokenLifetime: ParseLifetime(cfg.JWT.ExpiresIn, 15*time.Minute),
	}
}

// AttachRedis wires a Redis client for immediate cross-request JWT revocation
// checks without altering NewMiddleware's constructor signature.
func (m *Middleware) AttachRedis(rdb *redis.Client) {
	if m == nil || rdb == nil {
		return
	}
	m.mu.Lock()
	m.rdb = rdb
	strict := m.strictDBCheck
	m.mu.Unlock()
	if strict {
		RegisterProcessRedis(rdb)
	}
}

func (m *Middleware) redisClient() *redis.Client {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rdb
}

// StrictDBCheck reports whether missing DB users fail closed (true in non-test environments).
func (m *Middleware) StrictDBCheck() bool {
	if m == nil {
		return false
	}
	return m.strictDBCheck
}

func principalFromClaims(claims *Claims, method Method) *Principal {
	var exp time.Time
	if claims.ExpiresAt != nil {
		exp = claims.ExpiresAt.Time
	}
	return &Principal{
		UserID:         claims.UserID,
		Username:       claims.Username,
		Role:           claims.Role,
		RoleID:         claims.RoleID,
		Permissions:    claims.Permissions,
		Method:         method,
		TokenID:        claims.ID,
		TokenExpiresAt: exp,
	}
}

// Authenticate validates identity via API key (X-API-Key) or JWT bearer
// token, matching the TS error codes exactly.
// LenientClaims returns the claims of a Bearer access token whose signature is
// valid, even if the token has expired. It is for flows such as logout that
// must still proceed (and identify the caller to revoke their JWT and audit the
// action) once the short-lived access token has lapsed. It returns nil when no
// bearer token is present, or when the token is malformed or badly signed.
func (m *Middleware) LenientClaims(authHeader string) *Claims {
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		return nil
	}
	claims, err := ParseAccessTokenAllowExpired(m.cfg.JWT.Secret, strings.TrimPrefix(authHeader, "Bearer "))
	if err != nil {
		return nil
	}
	return claims
}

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
		if err := ValidateJWTStatus(r.Context(), claims, m.q, m.redisClient(), m.strictDBCheck); err != nil {
			m.writeJWTStatusError(w, r, err)
			return
		}
		principal := principalFromClaims(claims, MethodJWT)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, principal)))
	})
}

// AuthenticateTwoFactorEnrollment accepts either a regular interactive JWT
// session OR a scoped short-lived 2FA enrollment token issued during login
// when global 2FA enforcement is active. API keys are always rejected.
func (m *Middleware) AuthenticateTwoFactorEnrollment(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "" {
			respond.Error(w, http.StatusForbidden, "FORBIDDEN", "This endpoint requires an interactive session and cannot be accessed with an API key")
			return
		}
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			respond.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "No authentication provided")
			return
		}
		token := strings.TrimPrefix(authHeader, "Bearer ")
		method := MethodJWT
		claims, err := VerifyAccessToken(m.cfg.JWT.Secret, token)
		if err != nil {
			setupClaims, setupErr := VerifyTwoFactorSetupToken(m.cfg.JWT.Secret, token)
			if setupErr != nil {
				if errors.Is(err, ErrTokenExpired) || errors.Is(setupErr, ErrTokenExpired) {
					respond.Error(w, http.StatusUnauthorized, "TOKEN_EXPIRED", "Access token has expired")
					return
				}
				m.log.Warn("Invalid 2FA enrollment token attempt", "ip", ClientIP(r), "error", err.Error(), "requestId", middleware.GetReqID(r.Context()))
				respond.Error(w, http.StatusUnauthorized, "INVALID_TOKEN", "Invalid access token")
				return
			}
			claims = setupClaims
			method = MethodTwoFactorSetup
		}
		if err := ValidateJWTStatus(r.Context(), claims, m.q, m.redisClient(), m.strictDBCheck); err != nil {
			m.writeJWTStatusError(w, r, err)
			return
		}
		principal := principalFromClaims(claims, method)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, principal)))
	})
}

func (m *Middleware) writeJWTStatusError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrUserInactive):
		respond.Error(w, http.StatusUnauthorized, "USER_INACTIVE", "User account is inactive")
	case errors.Is(err, ErrTokenRevoked):
		respond.Error(w, http.StatusUnauthorized, "TOKEN_REVOKED", "Access token has been revoked")
	case errors.Is(err, ErrRevocationCheckFailed):
		m.log.Error("JWT revocation store unavailable", "error", err, "requestId", middleware.GetReqID(r.Context()))
		respond.Error(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Authentication service temporarily unavailable")
	default:
		m.log.Error("JWT status verification error", "error", err, "requestId", middleware.GetReqID(r.Context()))
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authentication failed")
	}
}

// RequireInteractiveSession rejects non-JWT authentication (such as API keys)
// on sensitive self-service endpoints like SFTP credential management, 2FA
// configuration, password/email/avatar updates, and session management.
func (m *Middleware) RequireInteractiveSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal := FromContext(r.Context())
		if principal == nil {
			respond.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}
		if principal.Method != MethodJWT {
			if m.audit != nil {
				m.audit.Log(audit.Entry{
					UserID:   principal.UserID,
					Username: principal.Username,
					Action:   "access_violation",
					Resource: resourceFromPath(r.URL.Path),
					Details: map[string]any{
						"method":     r.Method,
						"path":       auditRequestPath(r),
						"authMethod": string(principal.Method),
						"reason":     "interactive session required",
					},
					IPAddress: ClientIP(r),
					UserAgent: r.UserAgent(),
				})
			}
			safePath := strings.ReplaceAll(strings.ReplaceAll(r.URL.Path, "\r", ""), "\n", "")
			m.log.Warn("Interactive session required; API key rejected",
				"userId", principal.UserID,
				"username", principal.Username,
				"path", safePath,
				"method", r.Method,
				"requestId", middleware.GetReqID(r.Context()),
			)
			respond.Error(w, http.StatusForbidden, "FORBIDDEN", "This endpoint requires an interactive session and cannot be accessed with an API key")
			return
		}
		next.ServeHTTP(w, r)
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
	roleSlug := ""
	if user.RoleSlug != nil {
		roleSlug = *user.RoleSlug
	}
	roleID := ""
	if user.RoleID != nil {
		roleID = *user.RoleID
	}

	// Fail closed: an API key with empty or legacy non-dotted permissions
	// receives ZERO permissions instead of inheriting the owner's role.
	permissions := filterExplicitAPIKeyPermissions(keyPermissions)

	principal := &Principal{
		UserID:      user.ID,
		Username:    user.Username,
		Role:        roleSlug,
		RoleID:      roleID,
		Permissions: permissions,
		Method:      MethodAPIKey,
		APIKeyID:    keyRecord.ID,
	}
	next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, ctxKey{}, principal)))
}

func filterExplicitAPIKeyPermissions(perms []string) []string {
	out := make([]string, 0, len(perms))
	for _, perm := range perms {
		p := strings.TrimSpace(perm)
		if p == "*" || strings.Contains(p, ".") {
			out = append(out, p)
		}
	}
	return out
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

			// Resolve live DB role and custom user permissions instead of trusting
			// stale JWT claims.Permissions so role/permission revocations take
			// effect immediately.
			liveRoleID := principal.RoleID
			liveRoleSlug := principal.Role
			var dbUserPermissions []string
			if m.q != nil && principal.UserID != "" {
				userRow, uErr := m.q.GetUserWithRoleByID(ctx, principal.UserID)
				if uErr == nil && userRow.ID == principal.UserID {
					if !userRow.IsActive {
						respond.Error(w, http.StatusUnauthorized, "USER_INACTIVE", "User account is inactive")
						return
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
					dbUserPermissions = common.StringsFromJSON(userRow.Permissions)
				} else if errors.Is(uErr, pgx.ErrNoRows) {
					if m.strictDBCheck {
						respond.Error(w, http.StatusUnauthorized, "USER_INACTIVE", "User account is inactive")
						return
					}
				} else if uErr != nil {
					respond.Internal(w, "AUTH_ERROR", "Authorization failed")
					return
				}
			}

			var roleData *roles.Role
			var err error
			if liveRoleID != "" {
				roleData, err = m.roles.ByID(ctx, liveRoleID)
			}
			if err == nil && roleData == nil && liveRoleSlug != "" {
				roleData, err = m.roles.BySlug(ctx, liveRoleSlug)
			}
			if err != nil {
				respond.Internal(w, "AUTH_ERROR", "Authorization failed")
				return
			}

			rolePermissions := []string{}
			if roleData != nil {
				rolePermissions = roleData.Permissions
			}
			isLiveAdmin := liveRoleSlug == "admin" || contains(rolePermissions, "*") || contains(dbUserPermissions, "*")

			isAPIKey := principal.Method == MethodAPIKey
			if !isAPIKey && isLiveAdmin {
				next.ServeHTTP(w, r)
				return
			}

			normalized := NormalizeRequiredPermissions(requiredPermissions)

			var allPermissions []string
			var userPermissions []string
			if isAPIKey {
				userPermissions = principal.Permissions
				if userPermissions == nil {
					userPermissions = []string{}
				}
				ownerEffective := UnionPermissions(rolePermissions, dbUserPermissions)
				if isLiveAdmin {
					ownerEffective = []string{"*"}
				}
				allPermissions = IntersectPermissions(userPermissions, ownerEffective)
			} else {
				userPermissions = dbUserPermissions
				if userPermissions == nil {
					userPermissions = []string{}
				}
				allPermissions = UnionPermissions(rolePermissions, userPermissions)
			}

			if !HasAllPermissions(normalized, allPermissions) {
				if m.audit != nil {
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
				}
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
