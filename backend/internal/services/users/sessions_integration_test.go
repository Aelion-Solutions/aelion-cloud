//go:build integration

package users_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
)

func TestRenewedSessionExpiryAndRevocation(t *testing.T) {
	testutil.SkipIfUnavailable(t)
	applog.InitTest()
	ctx := context.Background()
	dbURL, drop := testutil.CreateIsolatedDatabase(t, testutil.DatabaseAdminURL())
	defer drop()
	st, err := store.Connect(ctx, dbURL)
	require.NoError(t, err)
	defer st.Close()
	require.NoError(t, st.Migrate(ctx))
	_, err = st.Pool.Exec(ctx, `INSERT INTO users (id, username, email, password_hash) VALUES
		('u1', 'alice', 'alice@example.com', 'x'), ('u2', 'bob', 'bob@example.com', 'x')`)
	require.NoError(t, err)

	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	defer func() { _ = rdb.Close() }()
	cfg := &config.Config{}
	cfg.JWT.Secret = "unit-test-jwt-secret-32-chars-min"
	cfg.JWT.ExpiresIn = "15m"
	svc := users.NewService(st, rdb, cfg, roles.NewService(st), settings.NewService(st, cfg), nil)

	// loginAndRenew returns the session ID listed before the renewal, and the
	// token before and after it.
	loginAndRenew := func(t *testing.T) (listedID, oldToken, newToken string) {
		t.Helper()
		_, err := st.Pool.Exec(ctx, `DELETE FROM refresh_tokens`)
		require.NoError(t, err)
		sess, svcErr := svc.CreateSession(ctx, "u1", "ua", "127.0.0.1", false)
		require.Nil(t, svcErr)
		listed, svcErr := svc.Sessions(ctx, "u1")
		require.Nil(t, svcErr)
		require.Len(t, listed, 1)
		_, err = st.Pool.Exec(ctx, `UPDATE refresh_tokens SET expires_at = now() + interval '1 minute'`)
		require.NoError(t, err)

		res, svcErr := svc.RefreshAccessToken(ctx, sess.RefreshToken)
		require.Nil(t, svcErr)
		return listed[0].ID, sess.RefreshToken, res.RefreshToken
	}

	t.Run("renewal stores the new end", func(t *testing.T) {
		loginAndRenew(t)
		var expiresAt time.Time
		require.NoError(t, st.Pool.QueryRow(ctx, `SELECT expires_at FROM refresh_tokens WHERE NOT is_revoked`).Scan(&expiresAt))
		assert.WithinDuration(t, time.Now().Add(20*time.Minute), expiresAt, 10*time.Second)
	})

	t.Run("revoking an outdated session ID ends the renewed session", func(t *testing.T) {
		listedID, _, newToken := loginAndRenew(t)
		require.NotNil(t, svc.RevokeSession(ctx, listedID, "u2"), "other users must not revoke it")
		require.Nil(t, svc.RevokeSession(ctx, listedID, "u1"))
		_, svcErr := svc.RefreshAccessToken(ctx, newToken)
		require.NotNil(t, svcErr)
	})

	t.Run("logging out with a replaced token ends the renewed session", func(t *testing.T) {
		_, oldToken, newToken := loginAndRenew(t)
		require.Nil(t, svc.RevokeToken(ctx, oldToken))
		_, svcErr := svc.RefreshAccessToken(ctx, newToken)
		require.NotNil(t, svcErr)
	})
}

// TestInvalidateUserAuthSerializesWithRotation guards the per-user lock on
// InvalidateUserAuth: a rotation racing an invalidate must not leave a live
// refresh token behind. Without the shared lock the rotation can create its
// next token just after the invalidate revokes everything, leaving the account
// renewable after a password change / role change / 2FA disable.
func TestInvalidateUserAuthSerializesWithRotation(t *testing.T) {
	testutil.SkipIfUnavailable(t)
	applog.InitTest()
	ctx := context.Background()
	dbURL, drop := testutil.CreateIsolatedDatabase(t, testutil.DatabaseAdminURL())
	defer drop()
	st, err := store.Connect(ctx, dbURL)
	require.NoError(t, err)
	defer st.Close()
	require.NoError(t, st.Migrate(ctx))
	_, err = st.Pool.Exec(ctx, `INSERT INTO users (id, username, email, password_hash) VALUES
		('u1', 'alice', 'alice@example.com', 'x')`)
	require.NoError(t, err)

	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	defer func() { _ = rdb.Close() }()
	cfg := &config.Config{}
	cfg.JWT.Secret = "unit-test-jwt-secret-32-chars-min"
	cfg.JWT.ExpiresIn = "15m"
	svc := users.NewService(st, rdb, cfg, roles.NewService(st), settings.NewService(st, cfg), nil)

	liveTokenCount := func(t *testing.T) int {
		t.Helper()
		var live int
		require.NoError(t, st.Pool.QueryRow(ctx,
			`SELECT count(*) FROM refresh_tokens WHERE user_id = 'u1' AND NOT is_revoked`).Scan(&live))
		return live
	}

	// Deterministic baseline: invalidate revokes the current live token.
	_, err = st.Pool.Exec(ctx, `DELETE FROM refresh_tokens`)
	require.NoError(t, err)
	sess, svcErr := svc.CreateSession(ctx, "u1", "ua", "127.0.0.1", false)
	require.Nil(t, svcErr)
	require.Equal(t, 1, liveTokenCount(t))
	svc.InvalidateUserAuth(ctx, "u1")
	assert.Zero(t, liveTokenCount(t), "invalidate should revoke the live refresh token")
	_, svcErr = svc.RefreshAccessToken(ctx, sess.RefreshToken)
	require.NotNil(t, svcErr, "a revoked token must not refresh")

	// Race the rotation against the invalidate many times; the lock must leave
	// no live token behind regardless of interleaving.
	for i := 0; i < 100; i++ {
		_, err = st.Pool.Exec(ctx, `DELETE FROM refresh_tokens`)
		require.NoError(t, err)
		sess, svcErr = svc.CreateSession(ctx, "u1", "ua", "127.0.0.1", false)
		require.Nil(t, svcErr)
		_, err = st.Pool.Exec(ctx, `UPDATE refresh_tokens SET expires_at = now() + interval '1 minute'`)
		require.NoError(t, err)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = svc.RefreshAccessToken(ctx, sess.RefreshToken) }()
		go func() { defer wg.Done(); svc.InvalidateUserAuth(ctx, "u1") }()
		wg.Wait()

		require.Zerof(t, liveTokenCount(t),
			"iteration %d: a rotation left a live token after InvalidateUserAuth", i)
	}
}
