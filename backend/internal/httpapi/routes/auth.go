package routes

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
)

type loginRequest struct {
	Username       string `json:"username"`
	Password       string `json:"password"`
	TOTPCode       string `json:"totpCode"`
	TwoFactorToken string `json:"twoFactorToken"`
	RememberMe     bool   `json:"rememberMe"`
}

// loginSuccessBody mirrors the browser login envelope: refreshToken cleared
// (cookie only) and recoveryKey included (non-null only on the first admin
// login that generates the master secret).
type loginSuccessBody struct {
	users.LoginSuccess
	RecoveryKey *string `json:"recoveryKey"`
}

// RegisterAuth mounts /api/auth (ports routes/auth.ts).
func (d *Deps) RegisterAuth(r chi.Router) {
	log := applog.With("api")
	d.Auth.AttachRedis(d.Redis)

	r.Route("/auth", func(r chi.Router) {
		// GET /api/auth/csrf-token
		r.With(d.Cookies.RequireSecureCookieRequest).
			Get("/csrf-token", d.CSRF.TokenHandler)

		// POST /api/auth/cli/login
		r.With(d.Cookies.RequireSecureCredentialRequest, d.RateLimit.Auth()).
			Post("/cli/login", func(w http.ResponseWriter, r *http.Request) {
				var body loginRequest
				if !decodeJSON(w, r, &body) {
					return
				}
				body.Username = strings.TrimSpace(body.Username)
				if body.TOTPCode != "" && (len(body.TOTPCode) < 6 || len(body.TOTPCode) > 10) {
					validationFailed(w)
					return
				}

				userAgent := r.UserAgent()
				ipAddress := auth.ClientIP(r)

				if body.TOTPCode != "" && body.TwoFactorToken != "" {
					verified, svcErr := d.Users.Verify2FA(r.Context(), body.TwoFactorToken, body.TOTPCode, userAgent, ipAddress, false)
					if svcErr != nil {
						write2FAVerifyError(w, svcErr)
						return
					}
					d.Audit.Log(audit.Entry{
						UserID:    verified.User.ID,
						Username:  verified.User.Username,
						Action:    "login",
						Resource:  "auth",
						Details:   map[string]any{"viaCli": true, "viaTwoFactor": true},
						IPAddress: ipAddress,
						UserAgent: userAgent,
					})
					recoveryKey := d.maybeInitSecrets(verified.User.Role)
					log.Info("User logged in via CLI with 2FA: "+verified.User.Username, "userId", verified.User.ID, "role", verified.User.Role)
					respond.Success(w, loginSuccessBody{LoginSuccess: *verified, RecoveryKey: recoveryKey})
					return
				}

				if body.Username == "" || body.Password == "" {
					validationFailed(w)
					return
				}

				result, svcErr := d.Users.Login(r.Context(), body.Username, body.Password, userAgent, ipAddress, false)
				if svcErr != nil {
					writeLoginError(w, svcErr)
					return
				}
				if result.Challenge != nil {
					respond.Success(w, result.Challenge)
					return
				}

				full := result.Success
				d.Audit.Log(audit.Entry{
					UserID:    full.User.ID,
					Username:  full.User.Username,
					Action:    "login",
					Resource:  "auth",
					IPAddress: ipAddress,
					UserAgent: userAgent,
				})
				recoveryKey := d.maybeInitSecrets(full.User.Role)
				log.Info("User logged in via CLI: "+full.User.Username, "userId", full.User.ID, "role", full.User.Role)

				respond.Success(w, loginSuccessBody{LoginSuccess: *full, RecoveryKey: recoveryKey})
			})

		// POST /api/auth/cli/logout
		r.With(d.Cookies.RequireSecureCredentialRequest, d.Auth.Authenticate, d.Auth.RequireInteractiveSession).
			Post("/cli/logout", func(w http.ResponseWriter, r *http.Request) {
				p := principal(r)

				var body struct {
					RefreshToken string `json:"refreshToken"`
				}
				if r.Body != nil {
					_ = decodeOptionalJSON(r, &body)
				}
				if tok := strings.TrimSpace(body.RefreshToken); tok != "" {
					_ = d.Users.RevokeTokenForUser(r.Context(), p.UserID, tok)
				}
				if p.TokenID != "" {
					_ = auth.RevokeJWTByJTI(r.Context(), d.Redis, p.TokenID, p.TokenExpiresAt)
				}

				d.Audit.Log(audit.Entry{
					UserID:    p.UserID,
					Username:  p.Username,
					Action:    "logout",
					Resource:  "auth",
					Details:   map[string]any{"viaCli": true},
					IPAddress: auth.ClientIP(r),
					UserAgent: r.UserAgent(),
				})
				respond.Success(w, nil)
			})

		// POST /api/auth/login
		r.With(d.Cookies.RequireSecureCookieRequest, d.CSRF.Require, d.RateLimit.Auth()).
			Post("/login", func(w http.ResponseWriter, r *http.Request) {
				var body loginRequest
				if !decodeJSON(w, r, &body) {
					return
				}
				body.Username = strings.TrimSpace(body.Username)
				if body.TOTPCode != "" && (len(body.TOTPCode) < 6 || len(body.TOTPCode) > 10) {
					validationFailed(w)
					return
				}

				userAgent := r.UserAgent()
				ipAddress := auth.ClientIP(r)

				if body.TOTPCode != "" && body.TwoFactorToken != "" {
					verified, svcErr := d.Users.Verify2FA(r.Context(), body.TwoFactorToken, body.TOTPCode, userAgent, ipAddress, body.RememberMe)
					if svcErr != nil {
						write2FAVerifyError(w, svcErr)
						return
					}

					d.setRefreshCookie(w, r, verified.RefreshToken, verified.RefreshExpiresAt, body.RememberMe)
					d.Audit.Log(audit.Entry{
						UserID:    verified.User.ID,
						Username:  verified.User.Username,
						Action:    "login",
						Resource:  "auth",
						Details:   map[string]any{"viaTwoFactor": true},
						IPAddress: ipAddress,
						UserAgent: userAgent,
					})
					recoveryKey := d.maybeInitSecrets(verified.User.Role)
					log.Info("User logged in with 2FA: "+verified.User.Username, "userId", verified.User.ID, "role", verified.User.Role)

					out := loginSuccessBody{LoginSuccess: *verified, RecoveryKey: recoveryKey}
					out.RefreshToken = ""
					respond.Success(w, out)
					return
				}

				if body.Username == "" || body.Password == "" {
					validationFailed(w)
					return
				}

				result, svcErr := d.Users.Login(r.Context(), body.Username, body.Password, userAgent, ipAddress, body.RememberMe)
				if svcErr != nil {
					writeLoginError(w, svcErr)
					return
				}
				if result.Challenge != nil {
					respond.Success(w, result.Challenge)
					return
				}

				full := result.Success
				d.setRefreshCookie(w, r, full.RefreshToken, full.RefreshExpiresAt, body.RememberMe)
				d.Audit.Log(audit.Entry{
					UserID:    full.User.ID,
					Username:  full.User.Username,
					Action:    "login",
					Resource:  "auth",
					IPAddress: ipAddress,
					UserAgent: userAgent,
				})
				recoveryKey := d.maybeInitSecrets(full.User.Role)
				log.Info("User logged in: "+full.User.Username, "userId", full.User.ID, "role", full.User.Role)

				out := loginSuccessBody{LoginSuccess: *full, RecoveryKey: recoveryKey}
				out.RefreshToken = "" // stored in the httpOnly cookie
				respond.Success(w, out)
			})

		// POST /api/auth/refresh
		r.With(d.Cookies.RequireSecureCookieRequest, d.CSRF.Require, d.RateLimit.Refresh()).
			Post("/refresh", func(w http.ResponseWriter, r *http.Request) {
				cookie, err := r.Cookie(auth.RefreshTokenCookie)
				if err != nil || cookie.Value == "" {
					respond.Error(w, http.StatusBadRequest, "MISSING_TOKEN", "Refresh token required")
					return
				}

				result, svcErr := d.Users.RefreshAccessToken(r.Context(), cookie.Value)
				if svcErr != nil {
					switch svcErr.Code {
					case "INVALID_REFRESH_TOKEN", "TOKEN_EXPIRED", "TOKEN_REVOKED", "TOKEN_REPLAY_DETECTED", "ACCOUNT_DISABLED", "USER_INACTIVE":
						d.Cookies.ClearRefreshToken(w, r)
						respond.Error(w, http.StatusUnauthorized, svcErr.Code, svcErr.Message)
					default:
						// The session may still be valid, so the browser keeps the cookie
						respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
					}
					return
				}

				var cookieExpiry *time.Time
				if result.RememberMe {
					expiry := result.RefreshTokenExpiry
					cookieExpiry = &expiry
				}
				d.Cookies.SetRefreshToken(w, r, result.RefreshToken, cookieExpiry)

				lifetime := 15 * time.Minute
				if d.Auth != nil && d.Auth.AccessTokenLifetime > 0 {
					lifetime = d.Auth.AccessTokenLifetime
				}
				respond.Success(w, map[string]any{
					"accessToken":      result.AccessToken,
					"expiresAt":        common.ISO(time.Now().Add(lifetime)),
					"refreshExpiresAt": common.ISO(result.RefreshTokenExpiry),
				})
			})

		// POST /api/auth/logout
		//
		// Logout is gated by the secure-cookie and CSRF checks, not by a valid
		// access token: a session must still be revocable when its short-lived
		// access token has already expired. The refresh cookie identifies the
		// session to revoke; the access token, if still parseable, lets us also
		// revoke its JTI and attribute the audit entry.
		r.With(d.Cookies.RequireSecureCookieRequest, d.CSRF.Require).
			Post("/logout", func(w http.ResponseWriter, r *http.Request) {
				var userID, username, tokenID string
				var tokenExpiresAt time.Time
				if claims := d.Auth.LenientClaims(r.Header.Get("Authorization")); claims != nil {
					userID, username, tokenID = claims.UserID, claims.Username, claims.ID
					if claims.ExpiresAt != nil {
						tokenExpiresAt = claims.ExpiresAt.Time
					}
				}

				if cookie, err := r.Cookie(auth.RefreshTokenCookie); err == nil && cookie.Value != "" {
					if userID == "" {
						// No usable access token: attribute the audit entry from
						// the refresh token being revoked.
						userID, username = d.Users.RefreshTokenOwner(r.Context(), cookie.Value)
					}
					_ = d.Users.RevokeToken(r.Context(), cookie.Value)
				}
				if tokenID != "" {
					_ = auth.RevokeJWTByJTI(r.Context(), d.Redis, tokenID, tokenExpiresAt)
				}

				d.Cookies.ClearRefreshToken(w, r)
				d.Cookies.ClearCSRF(w, r)

				d.Audit.Log(audit.Entry{
					UserID:    userID,
					Username:  username,
					Action:    "logout",
					Resource:  "auth",
					IPAddress: auth.ClientIP(r),
					UserAgent: r.UserAgent(),
				})
				respond.Success(w, nil)
			})

		// GET /api/auth/me
		r.With(d.Auth.Authenticate).Get("/me", func(w http.ResponseWriter, r *http.Request) {
			p := principal(r)
			ctx := r.Context()

			user, err := d.q().GetUserByID(ctx, p.UserID)
			if err != nil {
				respond.NotFound(w, "User")
				return
			}

			userPermissions := common.StringsFromJSON(user.Permissions)
			var effectivePermissions []string
			if p.Method == auth.MethodAPIKey {
				effectivePermissions = p.Permissions
				if effectivePermissions == nil {
					effectivePermissions = []string{}
				}
			} else {
				roleRef := ""
				if user.RoleID != nil {
					roleRef = *user.RoleID
				}
				effectivePermissions, err = d.Roles.EffectivePermissions(ctx, roleRef, userPermissions)
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch user")
					return
				}
			}

			var roleDetails any
			roleSlug := ""
			if user.RoleID != nil {
				role, err := d.Roles.ByID(ctx, *user.RoleID)
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch user")
					return
				}
				if role != nil {
					roleSlug = role.Slug
					roleDetails = map[string]any{
						"id":        role.ID,
						"slug":      role.Slug,
						"name":      role.Name,
						"color":     role.Color,
						"hierarchy": role.Hierarchy,
					}
				}
			}

			respond.Success(w, map[string]any{
				"id":               user.ID,
				"username":         user.Username,
				"email":            user.Email,
				"firstName":        user.FirstName,
				"lastName":         user.LastName,
				"avatarUrl":        user.AvatarUrl,
				"role":             roleSlug,
				"roleDetails":      roleDetails,
				"permissions":      effectivePermissions,
				"isActive":         user.IsActive,
				"createdAt":        common.ISO(user.CreatedAt),
				"updatedAt":        common.ISO(user.UpdatedAt),
				"lastLogin":        common.ISOPtr(user.LastLogin),
				"twoFactorEnabled": user.TwoFactorEnabled,
			})
		})
	})
}

// setRefreshCookie applies the rememberMe expiry rule: persistent cookie only
// when rememberMe is set, session cookie otherwise.
func (d *Deps) setRefreshCookie(w http.ResponseWriter, r *http.Request, token, refreshExpiresAt string, rememberMe bool) {
	var expires *time.Time
	if rememberMe && refreshExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, refreshExpiresAt); err == nil {
			expires = &t
		}
	}
	d.Cookies.SetRefreshToken(w, r, token, expires)
}

func writeLoginError(w http.ResponseWriter, svcErr *common.ServiceError) {
	switch svcErr.Code {
	case "INVALID_CREDENTIALS", "ACCOUNT_DISABLED":
		respond.Error(w, http.StatusUnauthorized, svcErr.Code, svcErr.Message)
	case "ACCOUNT_LOCKED":
		respond.Error(w, http.StatusTooManyRequests, svcErr.Code, svcErr.Message)
	default:
		respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
	}
}

func write2FAVerifyError(w http.ResponseWriter, svcErr *common.ServiceError) {
	switch svcErr.Code {
	case "INVALID_2FA_TOKEN":
		respond.Error(w, http.StatusUnauthorized, "2FA_TOKEN_EXPIRED", "Two-factor verification expired. Please sign in again.")
	case "ACCOUNT_DISABLED":
		respond.Error(w, http.StatusUnauthorized, svcErr.Code, svcErr.Message)
	case "ACCOUNT_LOCKED":
		respond.Error(w, http.StatusTooManyRequests, svcErr.Code, svcErr.Message)
	case "INVALID_2FA_CODE", "2FA_NOT_CONFIGURED":
		respond.Error(w, http.StatusBadRequest, svcErr.Code, svcErr.Message)
	default:
		respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
	}
}

func decodeOptionalJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	return json.NewDecoder(r.Body).Decode(dst)
}
