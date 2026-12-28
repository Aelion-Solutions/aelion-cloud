package users

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestSessionsSecurityInactiveRememberMeAndRevocation(t *testing.T) {
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	pwHash, err := bcrypt.GenerateFromPassword([]byte("StrongPass123!"), bcrypt.MinCost)
	require.NoError(t, err)

	cipher, err := auth.NewTOTPCipher("test-totp-secret-key-at-least-32-chars")
	require.NoError(t, err)
	totpKey, err := totp.Generate(totp.GenerateOpts{Issuer: "Aelion", AccountName: "off@example.com"})
	require.NoError(t, err)
	encSecret, err := cipher.Encrypt(totpKey.Secret())
	require.NoError(t, err)

	roleID := "r-viewer"
	now := time.Now().UTC()
	activeUser := db.User{
		ID: "u-act", Username: "alice", Email: "alice@example.com",
		PasswordHash: string(pwHash), RoleID: &roleID, Permissions: []byte(`[]`),
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	disabledUser := db.User{
		ID: "u-dis", Username: "off", Email: "off@example.com",
		PasswordHash: string(pwHash), RoleID: &roleID, Permissions: []byte(`[]`),
		IsActive: false, TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
		CreatedAt: now, UpdatedAt: now,
	}

	stub := &w3UserStubDB{
		uStubDB: uStubDB{
			usersByID: map[string]db.User{
				"u-act": activeUser,
				"u-dis": disabledUser,
			},
			loginByName: map[string]db.GetUserWithRoleByLoginRow{
				"alice": {ID: "u-act", Username: "alice", Email: "alice@example.com", PasswordHash: string(pwHash), IsActive: true, RoleID: &roleID},
			},
			tokensByHash: map[string]db.RefreshToken{
				hashRefreshToken("disabled-refresh"): {
					ID: "rt-dis", Token: hashRefreshToken("disabled-refresh"), UserID: "u-dis",
					FamilyID: "fam-dis", ExpiresAt: now.Add(time.Hour), CreatedAt: now,
				},
				hashRefreshToken("missing-refresh"): {
					ID: "rt-miss", Token: hashRefreshToken("missing-refresh"), UserID: "u-gone",
					FamilyID: "fam-miss", ExpiresAt: now.Add(time.Hour), CreatedAt: now,
				},
				hashRefreshToken("other-user-tok"): {
					ID: "rt-other", Token: hashRefreshToken("other-user-tok"), UserID: "u-dis",
					FamilyID: "fam-other", ExpiresAt: now.Add(time.Hour), CreatedAt: now,
				},
				hashRefreshToken("own-user-tok"): {
					ID: "rt-own", Token: hashRefreshToken("own-user-tok"), UserID: "u-act",
					FamilyID: "fam-own", ExpiresAt: now.Add(time.Hour), CreatedAt: now,
				},
			},
			revokeCount: 1,
		},
	}

	var insertedToken atomic.Value
	pool := startW3UserFakePgPool(t, func(sql string) w3UserPgResult {
		if strings.Contains(sql, "CreateRefreshToken") {
			insertedToken.Store(sql)
		}
		switch {
		case sql != "" && len(sql) > 0:
			return w3UserStructToPgResult(db.RefreshToken{
				ID: "rt-next", Token: "next", UserID: "u-act", FamilyID: "fam-act",
				ExpiresAt: now.Add(15 * time.Minute), LastUsedAt: now, CreatedAt: now,
			})
		}
		return w3UserPgResult{tag: "UPDATE 1"}
	})
	st := &store.Store{Pool: pool, Queries: db.New(stub)}
	roleSvc := roles.NewStaticService(roles.Role{
		ID: roleID, Slug: "viewer", Name: "Viewer", Hierarchy: 100, Permissions: []string{"servers.read"},
	})
	cfg := &config.Config{}
	cfg.JWT.Secret = "unit-test-jwt-secret-32-chars-min"
	cfg.JWT.ExpiresIn = "15m"
	cfg.Security.BcryptRounds = bcrypt.MinCost
	svc := NewService(st, rdb, cfg, roleSvc, settings.NewService(st, cfg), cipher)
	ctx := context.Background()

	t.Run("CreateSession rejects disabled user", func(t *testing.T) {
		_, svcErr := svc.CreateSession(ctx, "u-dis", "ua", "127.0.0.1", false)
		require.NotNil(t, svcErr)
		assert.Equal(t, "ACCOUNT_DISABLED", svcErr.Code)
	})

	t.Run("RefreshAccessToken rejects disabled and deleted users and bumps revocation version", func(t *testing.T) {
		_, svcErr := svc.RefreshAccessToken(ctx, "disabled-refresh")
		require.NotNil(t, svcErr)
		assert.Equal(t, "ACCOUNT_DISABLED", svcErr.Code)
		assert.GreaterOrEqual(t, auth.UserAuthVersion(ctx, rdb, "u-dis"), int64(1))

		_, svcErr = svc.RefreshAccessToken(ctx, "missing-refresh")
		require.NotNil(t, svcErr)
		assert.Equal(t, "ACCOUNT_DISABLED", svcErr.Code)
		assert.GreaterOrEqual(t, auth.UserAuthVersion(ctx, rdb, "u-gone"), int64(1))
	})

	t.Run("Verify2FA rejects user disabled after challenge issued", func(t *testing.T) {
		tok, err := svc.Generate2FAToken(ctx, "u-dis")
		require.NoError(t, err)
		code, err := totp.GenerateCode(totpKey.Secret(), time.Now())
		require.NoError(t, err)
		_, svcErr := svc.Verify2FA(ctx, tok, code, "ua", "127.0.0.1", false)
		require.NotNil(t, svcErr)
		assert.Equal(t, "ACCOUNT_DISABLED", svcErr.Code)
	})

	t.Run("rememberMe flag preserved across session creation and refresh without upgrading session cookie", func(t *testing.T) {
		sessNoRem, svcErr := svc.CreateSession(ctx, "u-act", "ua", "127.0.0.1", false)
		require.Nil(t, svcErr)
		assert.False(t, sessNoRem.RememberMe)
		tokRec := stub.tokensByHash[hashRefreshToken(sessNoRem.RefreshToken)]
		assert.False(t, svc.isSessionRemembered(ctx, tokRec))

		sessRem, svcErr := svc.CreateSession(ctx, "u-act", "ua", "127.0.0.1", true)
		require.Nil(t, svcErr)
		assert.True(t, sessRem.RememberMe)
		tokRemRec := stub.tokensByHash[hashRefreshToken(sessRem.RefreshToken)]
		assert.True(t, svc.isSessionRemembered(ctx, tokRemRec))

		// Fallback without Redis uses token lifetime window cleanly.
		svcNoRedis := NewService(st, nil, cfg, roleSvc, settings.NewService(st, cfg), cipher)
		assert.False(t, svcNoRedis.isSessionRemembered(ctx, db.RefreshToken{
			CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute),
		}))
		assert.True(t, svcNoRedis.isSessionRemembered(ctx, db.RefreshToken{
			CreatedAt: now, ExpiresAt: now.Add(7 * 24 * time.Hour),
		}))
		assert.False(t, svcNoRedis.isSessionRemembered(ctx, db.RefreshToken{}))
	})

	t.Run("renewal extends sessions without rememberMe up to refreshTokenDays after login", func(t *testing.T) {
		const window = 20 * time.Minute // 15 minute access token plus renewalGrace
		renew := func(raw string) time.Time {
			t.Helper()
			res, svcErr := svc.RefreshAccessToken(ctx, raw)
			require.Nil(t, svcErr)
			stored := res.RefreshTokenExpiry.Truncate(time.Microsecond).Format("2006-01-02 15:04:05.999999")
			assert.Contains(t, insertedToken.Load(), stored, "the new token row must carry the returned end")
			return res.RefreshTokenExpiry
		}
		// login creates a session and moves its end to one minute from now.
		login := func(rememberMe bool) (raw, key string, end time.Time) {
			t.Helper()
			sess, svcErr := svc.CreateSession(ctx, "u-act", "ua", "127.0.0.1", rememberMe)
			require.Nil(t, svcErr)
			rec := stub.tokensByHash[hashRefreshToken(sess.RefreshToken)]
			rec.ExpiresAt = time.Now().Add(time.Minute)
			stub.tokensByHash[rec.Token] = rec
			return sess.RefreshToken, sessionRememberKeyPrefix + rec.FamilyID, rec.ExpiresAt
		}

		raw, key, end := login(false)
		assert.Equal(t, 7*24*time.Hour, mr.TTL(key))
		assert.WithinDuration(t, time.Now().Add(window), renew(raw), 5*time.Second)

		// Close to the cap only the remaining time is granted, then nothing.
		mr.SetTTL(key, 5*time.Minute)
		assert.WithinDuration(t, time.Now().Add(5*time.Minute), renew(raw), 5*time.Second)
		mr.Del(key)
		assert.Equal(t, end, renew(raw))

		raw, _, end = login(true)
		assert.Equal(t, end, renew(raw), "remembered sessions keep their fixed end")
	})

	t.Run("RevokeTokenForUser blocks cross-user token revocation", func(t *testing.T) {
		assert.Nil(t, svc.RevokeTokenForUser(ctx, "u-act", ""))
		svcErr := svc.RevokeTokenForUser(ctx, "u-act", "other-user-tok")
		require.NotNil(t, svcErr)
		assert.Equal(t, "TOKEN_NOT_FOUND", svcErr.Code)

		svcErr = svc.RevokeTokenForUser(ctx, "u-act", "unknown-tok")
		require.NotNil(t, svcErr)
		assert.Equal(t, "TOKEN_NOT_FOUND", svcErr.Code)

		assert.Nil(t, svc.RevokeTokenForUser(ctx, "u-act", "own-user-tok"))
	})

	t.Run("Login lockout after maxLoginAttempts and clear on success", func(t *testing.T) {
		mr.FlushAll()
		for i := 0; i < 5; i++ {
			_, svcErr := svc.Login(ctx, "alice", "wrong-pass", "ua", "127.0.0.1", false)
			require.NotNil(t, svcErr)
			assert.Equal(t, "INVALID_CREDENTIALS", svcErr.Code)
		}
		// 6th attempt must be blocked even with the right password!
		_, lockedErr := svc.Login(ctx, "alice", "StrongPass123!", "ua", "127.0.0.1", false)
		require.NotNil(t, lockedErr)
		assert.Equal(t, "ACCOUNT_LOCKED", lockedErr.Code)

		// Flushing lockout allows login and clears failures.
		mr.FlushAll()
		res, okErr := svc.Login(ctx, "alice", "StrongPass123!", "ua", "127.0.0.1", false)
		require.Nil(t, okErr)
		require.NotNil(t, res.Success)
	})

	t.Run("Update triggers immediate revocation on disable, password reset, role or permission change", func(t *testing.T) {
		mr.FlushAll()
		isActiveFalse := false
		_, svcErr := svc.Update(ctx, "u-act", UpdateInput{IsActive: &isActiveFalse})
		require.Nil(t, svcErr)
		assert.Equal(t, int64(1), auth.UserAuthVersion(ctx, rdb, "u-act"))

		_, svcErr = svc.Update(ctx, "u-act", UpdateInput{Permissions: []string{"servers.read"}})
		require.Nil(t, svcErr)
		assert.Equal(t, int64(2), auth.UserAuthVersion(ctx, rdb, "u-act"))

		_, svcErr = svc.Update(ctx, "u-act", UpdateInput{Password: "BrandNewPass123!"})
		require.Nil(t, svcErr)
		assert.Equal(t, int64(3), auth.UserAuthVersion(ctx, rdb, "u-act"))

		// No-op email update should not bump auth version.
		_, svcErr = svc.Update(ctx, "u-act", UpdateInput{Email: "alice2@example.com"})
		require.Nil(t, svcErr)
		assert.Equal(t, int64(3), auth.UserAuthVersion(ctx, rdb, "u-act"))
	})
}
