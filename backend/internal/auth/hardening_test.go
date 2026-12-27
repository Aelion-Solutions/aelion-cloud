package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func offlineRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:        "offline.invalid:6379",
		MaxRetries:  0,
		DialTimeout: 10 * time.Millisecond,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("redis unavailable")
		},
	})
}

func TestJTIRevocationAndFailClosedRedis(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(func() {
		ResetUserAuthVersionForTest("")
		ResetRevokedJTIForTest("")
	})

	tok1, err := SignAccessToken("secret-key", Claims{UserID: "u-jti-1", Username: "alice", Role: "viewer"}, 15*time.Minute)
	require.NoError(t, err)
	tok2, err := SignAccessToken("secret-key", Claims{UserID: "u-jti-1", Username: "alice", Role: "viewer"}, 15*time.Minute)
	require.NoError(t, err)

	c1, err := VerifyAccessToken("secret-key", tok1)
	require.NoError(t, err)
	c2, err := VerifyAccessToken("secret-key", tok2)
	require.NoError(t, err)
	require.NotEmpty(t, c1.ID)
	require.NotEmpty(t, c2.ID)
	assert.NotEqual(t, c1.ID, c2.ID)

	require.NoError(t, ValidateJWTStatus(ctx, c1, nil, nil, false))
	require.NoError(t, ValidateJWTStatus(ctx, c2, nil, nil, false))

	require.NoError(t, RevokeJWTByJTI(ctx, nil, c1.ID, c1.ExpiresAt.Time))
	assert.ErrorIs(t, ValidateJWTStatus(ctx, c1, nil, nil, false), ErrTokenRevoked)
	assert.NoError(t, ValidateJWTStatus(ctx, c2, nil, nil, false), "sibling session must remain valid")

	// Redis transport outage must fail closed instead of allowing revoked tokens.
	rdbOffline := offlineRedisClient()
	defer func() { _ = rdbOffline.Close() }()
	assert.ErrorIs(t, ValidateJWTStatus(ctx, c2, nil, rdbOffline, true), ErrRevocationCheckFailed)
}

func TestAuthorizeDoesNotRetainStaleAdminOnNullRole(t *testing.T) {
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}},
	)
	stub := &authStubDB{
		user: &db.GetUserWithRoleByIDRow{
			ID:       "u-demoted",
			Username: "demoted",
			IsActive: true,
			RoleID:   nil,
			RoleSlug: nil,
		},
	}
	cfg := &config.Config{Server: config.Server{Env: config.EnvProduction}, JWT: config.JWT{Secret: "s"}}
	mw := NewMiddleware(cfg, &store.Store{Queries: db.New(stub)}, rolesSvc, nil)
	t.Cleanup(func() { RegisterProcessQueries(nil) })

	called := false
	req := httptest.NewRequest(http.MethodDelete, "/api/servers/s1", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, &Principal{
		UserID: "u-demoted", Username: "demoted", Role: "admin", RoleID: "r-admin", Method: MethodJWT,
	}))
	rec := httptest.NewRecorder()
	mw.Authorize("servers.delete")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.False(t, called, "null-role DB user must not retain stale JWT admin privilege")
}

func TestIsTrustedInsecureHostRejectsSpoofedPrefixes(t *testing.T) {
	for _, allowed := range []string{"localhost", "localhost:3000", "127.0.0.1", "[::1]:8080", "10.0.0.5", "192.168.1.20", "172.16.0.1", "172.31.255.1"} {
		assert.True(t, isTrustedInsecureHost(allowed), "expected %q to be trusted", allowed)
	}
	for _, blocked := range []string{"10.evil.com", "127.0.0.1.nip.io", "172.16.attacker.com", "192.168.evil.org", "172.32.0.1", "example.com"} {
		assert.False(t, isTrustedInsecureHost(blocked), "expected %q to be rejected", blocked)
	}
}

func TestTwoFactorSetupTokenIsolationAndTOTPCipherNonceLength(t *testing.T) {
	setupTok, err := SignTwoFactorSetupToken("secret-key", Claims{UserID: "u1", Username: "alice"}, 5*time.Minute)
	require.NoError(t, err)

	_, err = VerifyAccessToken("secret-key", setupTok)
	assert.Error(t, err, "2fa_setup token must not be accepted as a regular access token")

	claims, err := VerifyTwoFactorSetupToken("secret-key", setupTok)
	require.NoError(t, err)
	assert.Equal(t, "u1", claims.UserID)
	assert.Equal(t, TokenTypeTwoFactorSetup, claims.Type)

	cipher, err := NewTOTPCipher(config.EnvTest)
	require.NoError(t, err)
	_, err = cipher.Decrypt("v2:aegis256:001122:deadbeef")
	assert.Error(t, err, "truncated AEGIS nonce must return error instead of panicking")
	_, err = cipher.Decrypt("001122:00112233445566778899aabbccddeeff:deadbeef")
	assert.Error(t, err, "truncated GCM IV must return error instead of panicking")
}
