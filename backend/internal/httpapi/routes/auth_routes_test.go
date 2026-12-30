package routes

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/setuptoken"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func bcryptHash(t *testing.T, pw string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	require.NoError(t, err)
	return string(h)
}

func TestAuthRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterAuth(api) })

	now := time.Now().UTC()
	pwHash := bcryptHash(t, "CorrectPass123!")
	roleID := "r-admin"
	roleSlug := "admin"
	roleName := "Admin"
	roleHier := int32(1000)

	activeLoginRow := db.GetUserWithRoleByLoginRow{
		ID: "admin-1", Username: "admin", Email: "admin@example.com",
		PasswordHash: pwHash, RoleID: &roleID, Permissions: []byte(`["*"]`),
		IsActive: true, CreatedAt: now, UpdatedAt: now,
		RoleSlug: &roleSlug, RoleName: &roleName, RoleHierarchy: &roleHier,
	}
	activeByIDRow := db.GetUserWithRoleByIDRow{
		ID: "admin-1", Username: "admin", Email: "admin@example.com",
		PasswordHash: pwHash, RoleID: &roleID, Permissions: []byte(`["*"]`),
		IsActive: true, CreatedAt: now, UpdatedAt: now,
		RoleSlug: &roleSlug, RoleName: &roleName, RoleHierarchy: &roleHier,
	}
	env.db.onRow("GetUserWithRoleByID", activeByIDRow, nil)
	env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", Email: "admin@example.com", RoleID: &roleID, Permissions: []byte(`["*"]`), IsActive: true, CreatedAt: now, UpdatedAt: now}, nil)

	t.Run("GET /api/auth/csrf-token issues token", func(t *testing.T) {
		rec := doReq(r, http.MethodGet, "/api/auth/csrf-token", "", nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "csrfToken")
	})

	t.Run("writeLoginError status mapping", func(t *testing.T) {
		for code, want := range map[string]int{
			"INVALID_CREDENTIALS": http.StatusUnauthorized,
			"ACCOUNT_DISABLED":    http.StatusUnauthorized,
			"OTHER":               http.StatusInternalServerError,
		} {
			rec := httptest.NewRecorder()
			writeLoginError(rec, common.Err("msg", code))
			assert.Equal(t, want, rec.Code)
		}
	})

	t.Run("POST /api/auth/cli/login validation, failure, and success", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/auth/cli/login", "", "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/auth/cli/login", "", map[string]any{"username": "admin"}).Code)

		// Wrong user -> 401.
		env.db.onRow("GetUserWithRoleByLogin", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodPost, "/api/auth/cli/login", "", map[string]any{
			"username": "nobody", "password": "secret",
		}).Code)

		// Disabled account -> 401.
		disabled := activeLoginRow
		disabled.IsActive = false
		env.db.onRow("GetUserWithRoleByLogin", disabled, nil)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodPost, "/api/auth/cli/login", "", map[string]any{
			"username": "admin", "password": "CorrectPass123!",
		}).Code)

		// Success with recoveryKey on first admin login.
		env.db.onRow("GetUserWithRoleByLogin", activeLoginRow, nil)
		env.db.onRow("CreateRefreshToken", db.RefreshToken{ID: "rt-1", UserID: "admin-1", Token: "tok-1", ExpiresAt: now.Add(time.Hour)}, nil)
		rec := doReq(r, http.MethodPost, "/api/auth/cli/login", "", map[string]any{
			"username": "admin", "password": "CorrectPass123!",
		})
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "accessToken")
		assert.Contains(t, rec.Body.String(), "recoveryKey")

		// 2FA challenge returned when user has 2FA enabled.
		with2FA := activeLoginRow
		with2FA.TwoFactorEnabled = true
		env.db.onRow("GetUserWithRoleByLogin", with2FA, nil)
		rec2FA := doReq(r, http.MethodPost, "/api/auth/cli/login", "", map[string]any{
			"username": "admin", "password": "CorrectPass123!",
		})
		assert.Equal(t, http.StatusOK, rec2FA.Code)
		assert.Contains(t, rec2FA.Body.String(), "twoFactorToken")
	})

	t.Run("POST /api/auth/login browser flow with CSRF, rememberMe, and 2FA verify", func(t *testing.T) {
		// Missing CSRF rejected.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/auth/login", "", map[string]any{"username": "a", "password": "b"}).Code)
		assert.Equal(t, http.StatusBadRequest, env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{"totpCode": "123"}).Code)
		assert.Equal(t, http.StatusBadRequest, env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{"username": "admin"}).Code)

		// Standard login sets refresh cookie and strips refreshToken from body.
		env.db.onRow("GetUserWithRoleByLogin", activeLoginRow, nil)
		rec := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
			"username": "admin", "password": "CorrectPass123!", "rememberMe": true,
		})
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NotEmpty(t, rec.Result().Cookies())

		// 2FA challenge path.
		with2FA := activeLoginRow
		with2FA.TwoFactorEnabled = true
		env.db.onRow("GetUserWithRoleByLogin", with2FA, nil)
		recChall := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
			"username": "admin", "password": "CorrectPass123!",
		})
		assert.Equal(t, http.StatusOK, recChall.Code)
		envChall := parseEnvelope(t, recChall)
		assert.Contains(t, string(envChall.Data), "twoFactorToken")

		// Verify 2FA with expired/unknown challenge token -> 401 2FA_TOKEN_EXPIRED.
		recExp := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
			"twoFactorToken": "bogus-token", "totpCode": "123456",
		})
		assert.Equal(t, http.StatusUnauthorized, recExp.Code)
		assert.Contains(t, recExp.Body.String(), "2FA_TOKEN_EXPIRED")

		// Verify 2FA with valid challenge token: wrong code -> 400, valid TOTP -> 200.
		key, err := totp.Generate(totp.GenerateOpts{Issuer: "Aelion", AccountName: "admin@example.com"})
		require.NoError(t, err)
		encSecret, err := env.deps.Cipher.Encrypt(key.Secret())
		require.NoError(t, err)
		require.NoError(t, env.mr.Set("2fa:pending:valid-2fa-tok", "admin-1"))

		env.db.onRow("GetUserWithRoleByID", db.GetUserWithRoleByIDRow{
			ID: "admin-1", Username: "admin", Email: "admin@example.com",
			RoleID: &roleID, Permissions: []byte(`["*"]`), IsActive: true,
			TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
			RoleSlug: &roleSlug, RoleName: &roleName, RoleHierarchy: &roleHier,
		}, nil)
		env.db.onRow("GetUserByID", db.User{
			ID: "admin-1", Username: "admin", Email: "admin@example.com",
			RoleID: &roleID, Permissions: []byte(`["*"]`), IsActive: true,
			TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
		}, nil)

		recWrong := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
			"twoFactorToken": "valid-2fa-tok", "totpCode": "000000",
		})
		assert.Equal(t, http.StatusBadRequest, recWrong.Code)

		require.NoError(t, env.mr.Set("2fa:pending:valid-2fa-tok-2", "admin-1"))
		code, err := totp.GenerateCode(key.Secret(), time.Now())
		require.NoError(t, err)
		recOK := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
			"twoFactorToken": "valid-2fa-tok-2", "totpCode": code, "rememberMe": false,
		})
		assert.Equal(t, http.StatusOK, recOK.Code)
		assert.Contains(t, recOK.Body.String(), "accessToken")
	})

	t.Run("POST /api/auth/refresh and /logout", func(t *testing.T) {
		env.mr.FlushAll()
		// Missing refresh cookie -> 400 MISSING_TOKEN.
		recMiss := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil)
		assert.Equal(t, http.StatusBadRequest, recMiss.Code)
		assert.Contains(t, recMiss.Body.String(), "MISSING_TOKEN")

		// Unknown refresh token -> 401 and clears cookie.
		env.db.onRow("GetRefreshTokenByToken", nil, pgx.ErrNoRows)
		recInv := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil,
			&http.Cookie{Name: auth.RefreshTokenCookie, Value: "bad-refresh"})
		assert.Equal(t, http.StatusUnauthorized, recInv.Code)
		assert.Contains(t, recInv.Header().Get("Set-Cookie"), auth.RefreshTokenCookie+"=;")

		// Expired refresh token -> 401 TOKEN_EXPIRED.
		env.db.onRow("GetRefreshTokenByToken", db.RefreshToken{
			ID: "rt-exp", UserID: "admin-1", Token: "exp-refresh", FamilyID: "fam-1",
			ExpiresAt: time.Now().Add(-time.Hour), IsRevoked: false,
		}, nil)
		recExp := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil,
			&http.Cookie{Name: auth.RefreshTokenCookie, Value: "exp-refresh"})
		assert.Equal(t, http.StatusUnauthorized, recExp.Code)

		// Valid refresh token rotation hits offline pool tx -> 500 REFRESH_TOKEN_ERROR cleanly.
		future := time.Now().Add(time.Hour)
		env.db.onRow("GetRefreshTokenByToken", db.RefreshToken{
			ID: "rt-1", UserID: "admin-1", Token: "good-refresh", FamilyID: "fam-1",
			ExpiresAt: future, IsRevoked: false,
		}, nil)
		recRef := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil,
			&http.Cookie{Name: auth.RefreshTokenCookie, Value: "good-refresh"})
		assert.Equal(t, http.StatusInternalServerError, recRef.Code)
		// The session may still be valid, so the browser keeps its cookie.
		assert.Empty(t, recRef.Header().Values("Set-Cookie"))

		// Logout revokes token and clears cookies.
		recOut := env.doWithCSRF(r, http.MethodPost, "/api/auth/logout", env.adminToken(), nil,
			&http.Cookie{Name: auth.RefreshTokenCookie, Value: "good-refresh"})
		assert.Equal(t, http.StatusOK, recOut.Code)

		// Logout still succeeds when the access token has expired, so the
		// session is revoked rather than left alive.
		expiredToken, errSign := auth.SignAccessToken(testJWTSecret, auth.Claims{
			UserID: "admin-1", Username: "admin", Role: "admin", RoleID: "r-admin",
		}, -time.Hour)
		require.NoError(t, errSign)
		recExpOut := env.doWithCSRF(r, http.MethodPost, "/api/auth/logout", expiredToken, nil,
			&http.Cookie{Name: auth.RefreshTokenCookie, Value: "good-refresh"})
		assert.Equal(t, http.StatusOK, recExpOut.Code)
		assert.Contains(t, recExpOut.Header().Get("Set-Cookie"), auth.RefreshTokenCookie+"=;")
	})

	t.Run("GET /api/auth/me handles missing user, JWT user, and API key principal", func(t *testing.T) {
		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/auth/me", env.adminToken(), nil).Code)

		env.db.onRow("GetUserByID", db.User{
			ID: "admin-1", Username: "admin", Email: "admin@example.com",
			RoleID: &roleID, Permissions: []byte(`[]`), IsActive: true,
			CreatedAt: now, UpdatedAt: now,
		}, nil)
		recMe := doReq(r, http.MethodGet, "/api/auth/me", env.adminToken(), nil)
		assert.Equal(t, http.StatusOK, recMe.Code)
		assert.Contains(t, recMe.Body.String(), `"roleDetails"`)

		// API key auth preserves scoped key permissions.
		rawKey, prefix := auth.GenerateAPIKey()
		env.db.onRow("GetActiveAPIKeyByHash", db.ApiKey{
			ID: "k1", KeyPrefix: prefix, KeyHash: auth.HashAPIKey(rawKey),
			UserID: "admin-1", Permissions: []byte(`["servers.read"]`), IsActive: true,
		}, nil)
		env.db.onRow("GetUserWithRoleByID", db.GetUserWithRoleByIDRow{
			ID: "admin-1", Username: "admin", Email: "admin@example.com",
			RoleID: &roleID, IsActive: true, RoleSlug: &roleSlug,
		}, nil)
		recKey := doReq(r, http.MethodGet, "/api/auth/me", "", nil, [2]string{"X-API-Key", "aelion_" + rawKey})
		assert.Equal(t, http.StatusOK, recKey.Code)
		assert.Contains(t, recKey.Body.String(), `"servers.read"`)
	})
}

func TestTwoFactorRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterTwoFactor(api) })
	tok := env.adminToken()

	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Aelion", AccountName: "admin@example.com"})
	require.NoError(t, err)
	encSecret, err := env.deps.Cipher.Encrypt(key.Secret())
	require.NoError(t, err)
	pwHash := bcryptHash(t, "SecretPass123!")
	now := time.Now().UTC()

	t.Run("GET /api/2fa/status", func(t *testing.T) {
		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/2fa/status", tok, nil).Code)

		env.db.onRow("GetUserByID", nil, errors.New("db fail"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/2fa/status", tok, nil).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorEnabled: true, TwoFactorVerifiedAt: &now}, nil)
		env.db.onRow("GetSetting", db.SystemSetting{Key: "security.twoFactorEnabled", Value: "true"}, nil)
		rec := doReq(r, http.MethodGet, "/api/2fa/status", tok, nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"enforced":true`)
	})

	t.Run("POST /api/2fa/setup", func(t *testing.T) {
		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/2fa/setup", tok, nil).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorEnabled: true}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/setup", tok, nil).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", Email: "admin@example.com"}, nil)
		env.db.onExec("SetTwoFactorPending", 0, errors.New("write err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/setup", tok, nil).Code)

		env.db.onExec("SetTwoFactorPending", 1, nil)
		rec := doReq(r, http.MethodPost, "/api/2fa/setup", tok, nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"qrCodeUrl"`)
		assert.Contains(t, rec.Body.String(), `"backupCodes"`)
	})

	t.Run("POST /api/2fa/verify", func(t *testing.T) {
		auth.ResetTOTPStepForTest("admin-1")
		env.mr.FlushAll()
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/verify", tok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/verify", tok, map[string]any{"code": "12"}).Code)

		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/2fa/verify", tok, map[string]any{"code": "123456"}).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1"}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/verify", tok, map[string]any{"code": "123456"}).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", TwoFactorSecret: &encSecret}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/verify", tok, map[string]any{"code": "000000"}).Code)

		validCode, err := totp.GenerateCode(key.Secret(), time.Now())
		require.NoError(t, err)
		env.db.onExec("EnableTwoFactor", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/2fa/verify", tok, map[string]any{"code": validCode}).Code)
	})

	t.Run("POST /api/2fa/disable", func(t *testing.T) {
		auth.ResetTOTPStepForTest("admin-1")
		env.mr.FlushAll()
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/disable", tok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/disable", tok, map[string]any{"password": "", "code": "12"}).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", PasswordHash: pwHash}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/disable", tok, map[string]any{"password": "wrong", "code": "123456"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/disable", tok, map[string]any{"password": "SecretPass123!", "code": "123456"}).Code)

		// Enforced by admin -> 403.
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", PasswordHash: pwHash, TwoFactorEnabled: true, TwoFactorSecret: &encSecret}, nil)
		env.db.onRow("GetSetting", db.SystemSetting{Key: "security.twoFactorEnabled", Value: "true"}, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/2fa/disable", tok, map[string]any{"password": "SecretPass123!", "code": "123456"}).Code)

		// Not enforced: bad code -> 400, valid code -> 200.
		env.db.onRow("GetSetting", db.SystemSetting{Key: "security.twoFactorEnabled", Value: "false"}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/disable", tok, map[string]any{"password": "SecretPass123!", "code": "000000"}).Code)

		validCode, err := totp.GenerateCode(key.Secret(), time.Now())
		require.NoError(t, err)
		env.db.onExec("DisableTwoFactor", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/2fa/disable", tok, map[string]any{"password": "SecretPass123!", "code": validCode}).Code)

		// Disabling 2FA must immediately revoke existing JWTs (P0-10).
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/2fa/status", tok, nil).Code)

		// Mint a fresh token at the bumped auth version for subsequent subtests.
		ver := auth.UserAuthVersion(t.Context(), env.rdb, "admin-1")
		tok, err = auth.SignAccessToken(testJWTSecret, auth.Claims{
			UserID: "admin-1", Username: "admin-1", Role: "admin", RoleID: "r-admin",
			Permissions: []string{"*"}, AuthVersion: ver,
		}, time.Hour)
		require.NoError(t, err)
	})

	t.Run("POST /api/2fa/regenerate-backup", func(t *testing.T) {
		auth.ResetTOTPStepForTest("admin-1")
		for _, k := range env.mr.Keys() {
			if strings.HasPrefix(k, "2fa:totp_step:") {
				env.mr.Del(k)
			}
		}
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", tok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", tok, map[string]any{"code": "1"}).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorEnabled: false}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", tok, map[string]any{"code": "123456"}).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", TwoFactorEnabled: true, TwoFactorSecret: &encSecret}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", tok, map[string]any{"code": "000000"}).Code)

		validCode, err := totp.GenerateCode(key.Secret(), time.Now())
		require.NoError(t, err)
		env.db.onExec("UpdateTwoFactorBackupCodes", 1, nil)
		rec := doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", tok, map[string]any{"code": validCode})
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"backupCodes"`)
	})

	t.Run("POST /api/2fa/validate with TOTP and backup code", func(t *testing.T) {
		auth.ResetTOTPStepForTest("admin-1")
		for _, k := range env.mr.Keys() {
			if strings.HasPrefix(k, "2fa:totp_step:") {
				env.mr.Del(k)
			}
		}
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/validate", "", "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": "123"}).Code)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": "123456", "twoFactorToken": "missing"}).Code)

		require.NoError(t, env.mr.Set("2fa:pending:tok-v", "admin-1"))
		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": "123456", "twoFactorToken": "tok-v"}).Code)

		backupCodes := []string{"ABCD-1234"}
		hashed, err := hashBackupCodes(backupCodes)
		require.NoError(t, err)
		env.db.onRow("GetUserByID", db.User{
			ID: "admin-1", Username: "admin", TwoFactorEnabled: true,
			TwoFactorSecret: &encSecret, TwoFactorBackupCodes: common.StringsToJSON(hashed),
		}, nil)

		// Invalid code -> 400 (re-seed pending token since Validate2FAToken consumes it).
		require.NoError(t, env.mr.Set("2fa:pending:tok-v", "admin-1"))
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": "000000", "twoFactorToken": "tok-v"}).Code)

		// Valid backup code succeeds and consumes code.
		require.NoError(t, env.mr.Set("2fa:pending:tok-v", "admin-1"))
		recBackup := doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": "ABCD-1234", "twoFactorToken": "tok-v"})
		assert.Equal(t, http.StatusOK, recBackup.Code)
		assert.Contains(t, recBackup.Body.String(), `"valid":true`)

		// Valid TOTP succeeds.
		require.NoError(t, env.mr.Set("2fa:pending:tok-v", "admin-1"))
		validCode, err := totp.GenerateCode(key.Secret(), time.Now())
		require.NoError(t, err)
		recTOTP := doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": validCode, "twoFactorToken": "tok-v"})
		assert.Equal(t, http.StatusOK, recTOTP.Code)
	})
}

func TestSetupRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterSetup(api) })

	token, err := setuptoken.EnsureToken(env.deps.SecretsDataDir)
	require.NoError(t, err)
	tokenHdr := [2]string{"X-Setup-Token", token}

	t.Run("helpers isUniqueViolation and generateSecurePassword", func(t *testing.T) {
		assert.True(t, isUniqueViolation(&pgconn.PgError{Code: "23505"}))
		assert.False(t, isUniqueViolation(&pgconn.PgError{Code: "23503"}))
		assert.False(t, isUniqueViolation(errors.New("plain")))
		assert.Len(t, generateSecurePassword(20), 20)
	})

	t.Run("GET /api/setup/status and /public-settings", func(t *testing.T) {
		env.db.onRow("GetSetupState", nil, pgx.ErrNoRows)
		env.db.onRow("AdminUserExists", false, nil)
		rec := doReq(r, http.MethodGet, "/api/setup/status", "", nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"setupRequired":true`)

		env.db.onRow("GetSetupState", nil, errors.New("db fail"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/setup/status", "", nil).Code)

		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/setup/public-settings", "", nil).Code)
	})

	t.Run("GET /api/setup/verify-token", func(t *testing.T) {
		env.db.onRow("GetSetupState", db.SetupState{IsCompleted: true}, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/setup/verify-token", "", nil, tokenHdr).Code)

		env.db.onRow("GetSetupState", db.SetupState{IsCompleted: false}, nil)
		recBad := doReq(r, http.MethodGet, "/api/setup/verify-token", "", nil, [2]string{"X-Setup-Token", "wrong"})
		assert.Equal(t, http.StatusOK, recBad.Code)
		assert.Contains(t, recBad.Body.String(), `"valid":false`)

		recGood := doReq(r, http.MethodGet, "/api/setup/verify-token", "", nil, tokenHdr)
		assert.Equal(t, http.StatusOK, recGood.Code)
		assert.Contains(t, recGood.Body.String(), `"valid":true`)
	})

	t.Run("GET /api/setup/initial-password", func(t *testing.T) {
		env.db.onRow("GetSetupState", db.SetupState{IsCompleted: true}, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil, tokenHdr).Code)

		env.db.onRow("GetSetupState", db.SetupState{IsCompleted: false}, nil)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil).Code)

		// Existing admin returns password=nil.
		env.db.onRow("GetAdminUser", db.User{ID: "admin-1", Username: "admin"}, nil)
		recExist := doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil, tokenHdr)
		assert.Equal(t, http.StatusOK, recExist.Code)
		assert.Contains(t, recExist.Body.String(), `"password":null`)

		// Fresh admin creation succeeds; unique violation also handled cleanly.
		env.db.onRow("GetAdminUser", nil, pgx.ErrNoRows)
		env.db.onRow("GetRoleBySlug", db.Role{ID: "r-admin", Slug: "admin"}, nil)
		env.db.onRow("CreateUser", nil, &pgconn.PgError{Code: "23505"})
		recRace := doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil, tokenHdr)
		assert.Equal(t, http.StatusOK, recRace.Code)

		env.db.onRow("CreateUser", db.User{ID: "admin-1", Username: "admin"}, nil)
		recNew := doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil, tokenHdr)
		assert.Equal(t, http.StatusOK, recNew.Code)
		assert.Contains(t, recNew.Body.String(), "This password will only be shown once")
	})

	t.Run("POST /api/setup/complete", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/setup/complete", "", "{bad", tokenHdr).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{"adminEmail": "bad"}, tokenHdr).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{"adminEmail": "a@example.com", "adminPassword": "short"}, tokenHdr).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{"adminEmail": "a@example.com", "maxLoginAttempts": 50}, tokenHdr).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{"adminEmail": "a@example.com", "sessionTimeout": 0}, tokenHdr).Code)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{"adminEmail": "a@example.com"}).Code)

		// Existing admin without matching currentPassword -> 403.
		env.db.onRow("GetSetupState", db.SetupState{IsCompleted: false}, nil)
		existingHash := bcryptHash(t, "OldBootstrapPass!")
		env.db.onRow("GetAdminUser", db.User{ID: "admin-1", Username: "admin", PasswordHash: existingHash}, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{
			"adminEmail": "admin@example.com", "currentPassword": "wrong",
		}, tokenHdr).Code)

		// Existing admin with matching currentPassword succeeds.
		env.db.onRow("UpdateSetupAdminUser", db.User{ID: "admin-1", Username: "rootadmin", Email: "admin@example.com"}, nil)
		saved := map[string]string{}
		env.db.onRowFn("UpsertSetting", func(args ...any) (any, error) {
			for i, arg := range args[:len(args)-1] {
				if key, ok := arg.(string); ok && strings.HasPrefix(key, "security.") {
					saved[key] = fmt.Sprint(args[i+1])
				}
			}
			return db.SystemSetting{ID: "s1", Key: "k", Value: "v"}, nil
		})
		env.db.onExec("CompleteSetup", 1, nil)
		recUpd := doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{
			"adminUsername": "rootadmin", "adminEmail": "admin@example.com",
			"currentPassword": "OldBootstrapPass!", "siteName": "Aelion Test",
			"siteDescription": "Desc", "frontendUrl": "https://panel.example.com", "backendUrl": "https://api.example.com",
			"maxLoginAttempts": 8, "sessionTimeout": 45,
		}, tokenHdr)
		assert.Equal(t, http.StatusOK, recUpd.Code)
		assert.Equal(t, "45", saved["security.sessionTimeout"])
		assert.Contains(t, recUpd.Body.String(), `"redirectTo":"/login"`)

		// Fresh admin flow (re-create token since previous call cleared it).
		token2, err := setuptoken.EnsureToken(env.deps.SecretsDataDir)
		require.NoError(t, err)
		env.db.onRow("GetAdminUser", nil, pgx.ErrNoRows)
		env.db.onRow("CreateUser", db.User{ID: "admin-2", Username: "admin", Email: "fresh@example.com"}, nil)
		recFresh := doReq(r, http.MethodPost, "/api/setup/complete", "", map[string]any{
			"adminEmail": "fresh@example.com",
		}, [2]string{"X-Setup-Token", token2})
		assert.Equal(t, http.StatusOK, recFresh.Code)
	})
}
