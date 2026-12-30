package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil/redistest"
)

func TestMain(m *testing.M) {
	applog.InitTest()
	m.Run()
}

func TestJWTRoundTrip(t *testing.T) {
	claims := Claims{
		UserID:      "user_1",
		Username:    "alice",
		Role:        "admin",
		RoleID:      "role_1",
		Permissions: []string{"*"},
		SessionID:   "session_1",
	}

	token, err := SignAccessToken("secret", claims, 15*time.Minute)
	require.NoError(t, err)

	parsed, err := VerifyAccessToken("secret", token)
	require.NoError(t, err)
	assert.Equal(t, "user_1", parsed.UserID)
	assert.Equal(t, "alice", parsed.Username)
	assert.Equal(t, "admin", parsed.Role)
	assert.Equal(t, "role_1", parsed.RoleID)
	assert.Equal(t, []string{"*"}, parsed.Permissions)
	assert.Equal(t, "session_1", parsed.SessionID)
}

func TestJWTWrongSecret(t *testing.T) {
	token, err := SignAccessToken("secret", Claims{UserID: "u"}, time.Minute)
	require.NoError(t, err)

	_, err = VerifyAccessToken("other-secret", token)
	assert.Error(t, err)
}

func TestJWTExpired(t *testing.T) {
	token, err := SignAccessToken("secret", Claims{UserID: "u"}, -time.Minute)
	require.NoError(t, err)

	_, err = VerifyAccessToken("secret", token)
	assert.ErrorIs(t, err, ErrTokenExpired)
}

func TestParseAccessTokenAllowExpired(t *testing.T) {
	// Expired but validly signed: claims are returned, no error.
	expired, err := SignAccessToken("secret", Claims{UserID: "u", Username: "name"}, -time.Minute)
	require.NoError(t, err)
	claims, err := ParseAccessTokenAllowExpired("secret", expired)
	require.NoError(t, err)
	assert.Equal(t, "u", claims.UserID)
	assert.Equal(t, "name", claims.Username)

	// Valid, unexpired token also parses.
	fresh, err := SignAccessToken("secret", Claims{UserID: "u"}, time.Minute)
	require.NoError(t, err)
	_, err = ParseAccessTokenAllowExpired("secret", fresh)
	require.NoError(t, err)

	// Wrong signature is rejected even when expiry would be tolerated.
	_, err = ParseAccessTokenAllowExpired("other-secret", expired)
	assert.Error(t, err)

	// Wrong token type is rejected.
	setup, err := SignAccessToken("secret", Claims{UserID: "u", Type: TokenTypeTwoFactorSetup}, -time.Minute)
	require.NoError(t, err)
	_, err = ParseAccessTokenAllowExpired("secret", setup)
	assert.Error(t, err)
}

func TestJWTRejectsNonHMACAlgorithm(t *testing.T) {
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{UserID: "u"})
	signed, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	_, err = VerifyAccessToken("secret", signed)
	assert.Error(t, err)
}

func TestParseLifetime(t *testing.T) {
	assert.Equal(t, 15*time.Minute, ParseLifetime("15m", time.Hour))
	assert.Equal(t, 12*time.Hour, ParseLifetime("12h", time.Hour))
	assert.Equal(t, 7*24*time.Hour, ParseLifetime("7d", time.Hour))
	assert.Equal(t, 30*time.Second, ParseLifetime("30", time.Hour))
	assert.Equal(t, time.Hour, ParseLifetime("", time.Hour))
	assert.Equal(t, time.Hour, ParseLifetime("bogus", time.Hour))
	assert.Equal(t, time.Hour, ParseLifetime("xd", time.Hour))
}

func TestJWTRejectsEmptyUserIDAndNodeRegistrationType(t *testing.T) {
	secret := "test-jwt-secret-minimum-length-32-chars"

	// Node registration token signed with the same secret must never pass VerifyAccessToken.
	nodeTok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"type":     "node_registration",
		"nodeId":   "node-1",
		"nodeName": "eu-1",
		"exp":      time.Now().Add(time.Hour).Unix(),
	})
	signedNodeTok, err := nodeTok.SignedString([]byte(secret))
	require.NoError(t, err)
	_, err = VerifyAccessToken(secret, signedNodeTok)
	assert.Error(t, err)

	// Token with userId but non-access type must also be rejected.
	wrongTypeTok := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: "u1",
		Type:   "node_registration",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	})
	signedWrongType, err := wrongTypeTok.SignedString([]byte(secret))
	require.NoError(t, err)
	_, err = VerifyAccessToken(secret, signedWrongType)
	assert.Error(t, err)

	// Whitespace-only userId rejected.
	blankUserTok, err := SignAccessToken(secret, Claims{UserID: "   "}, time.Minute)
	require.NoError(t, err)
	_, err = VerifyAccessToken(secret, blankUserTok)
	assert.Error(t, err)
}

func TestRevocationAndValidateJWTStatus(t *testing.T) {
	ctx := context.Background()

	t.Run("redis backed revocation and fresh token acceptance", func(t *testing.T) {
		mr := miniredis.RunT(t)
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })

		assert.Equal(t, int64(0), UserAuthVersion(ctx, rdb, ""))
		assert.Equal(t, int64(0), RevokeUserAuth(ctx, rdb, ""))
		assert.Equal(t, int64(0), UserAuthVersion(ctx, rdb, "u-rev-1"))

		oldClaims := &Claims{UserID: "u-rev-1", AuthVersion: 0}
		require.NoError(t, ValidateJWTStatus(ctx, oldClaims, nil, rdb, false))

		ver := RevokeUserAuth(ctx, rdb, "u-rev-1")
		assert.Equal(t, int64(1), ver)
		assert.Equal(t, int64(1), UserAuthVersion(ctx, rdb, "u-rev-1"))

		assert.ErrorIs(t, ValidateJWTStatus(ctx, oldClaims, nil, rdb, false), ErrTokenRevoked)
		assert.ErrorIs(t, ValidateJWTStatus(ctx, nil, nil, rdb, false), ErrTokenRevoked)

		freshClaims := &Claims{UserID: "u-rev-1", AuthVersion: ver}
		require.NoError(t, ValidateJWTStatus(ctx, freshClaims, nil, rdb, false))

		// Redis failure falls back cleanly to in-memory map.
		redistest.TakeDown(t, mr)
		t.Cleanup(func() { ResetUserAuthVersionForTest("u-rev-fallback") })
		memVer := RevokeUserAuth(ctx, rdb, "u-rev-fallback")
		assert.Equal(t, int64(1), memVer)
		assert.Equal(t, int64(1), UserAuthVersion(ctx, rdb, "u-rev-fallback"))
	})

	t.Run("in-memory fallback without redis", func(t *testing.T) {
		uid := "u-mem-only-test"
		t.Cleanup(func() { ResetUserAuthVersionForTest(uid) })
		assert.Equal(t, int64(0), UserAuthVersion(ctx, nil, uid))
		v1 := RevokeUserAuth(ctx, nil, uid)
		assert.Equal(t, int64(1), v1)
		assert.ErrorIs(t, ValidateJWTStatus(ctx, &Claims{UserID: uid, AuthVersion: 0}, nil, nil, false), ErrTokenRevoked)
		require.NoError(t, ValidateJWTStatus(ctx, &Claims{UserID: uid, AuthVersion: 1}, nil, nil, false))
		ResetUserAuthVersionForTest("")
		assert.Equal(t, int64(0), UserAuthVersion(ctx, nil, uid))
	})

	t.Run("DB active status check and process backend registration", func(t *testing.T) {
		inactive := false
		active := true
		claims := &Claims{UserID: "u-db-1"}

		qInactive := db.New(&authStubDB{activeStatus: &inactive})
		assert.ErrorIs(t, ValidateJWTStatus(ctx, claims, qInactive, nil, false), ErrUserInactive)

		qActive := db.New(&authStubDB{activeStatus: &active})
		require.NoError(t, ValidateJWTStatus(ctx, claims, qActive, nil, true))

		qMissing := db.New(&authStubDB{activeErr: pgx.ErrNoRows})
		require.NoError(t, ValidateJWTStatus(ctx, claims, qMissing, nil, false))
		assert.ErrorIs(t, ValidateJWTStatus(ctx, claims, qMissing, nil, true), ErrUserInactive)

		dbErr := errors.New("db offline")
		qErr := db.New(&authStubDB{activeErr: dbErr})
		assert.ErrorIs(t, ValidateJWTStatus(ctx, claims, qErr, nil, true), dbErr)

		// Process backend registration helper round-trip (restored in cleanup).
		t.Cleanup(func() {
			RegisterProcessQueries(nil)
			RegisterProcessRedis(nil)
		})
		RegisterProcessQueries(qActive)
		gotQ, gotRDB, gotStrict := ProcessAuthBackend()
		assert.Equal(t, qActive, gotQ)
		assert.Nil(t, gotRDB)
		assert.True(t, gotStrict)
	})
}
