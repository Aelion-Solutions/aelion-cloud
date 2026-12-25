package auth

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	userAuthVersionKeyPrefix = "auth:user_version:"
	userAuthVersionTTL       = 30 * 24 * time.Hour
)

var (
	// ErrUserInactive is returned when a token belongs to a disabled or deleted user.
	ErrUserInactive = errors.New("user account is inactive")
	// ErrTokenRevoked is returned when a JWT predates a user-level revocation event.
	ErrTokenRevoked = errors.New("access token has been revoked")
)

var (
	memRevocationMu       sync.RWMutex
	memRevocationVersions = map[string]int64{}

	processBackendMu      sync.RWMutex
	processBackendQueries *db.Queries
	processBackendRedis   *redis.Client
	processBackendStrict  bool
)

// RegisterProcessQueries records the production Postgres query handle so
// interceptors that do not take *store.Store directly (e.g. Connect RPC)
// still enforce DB is_active checks at runtime.
func RegisterProcessQueries(q *db.Queries) {
	processBackendMu.Lock()
	defer processBackendMu.Unlock()
	processBackendQueries = q
	processBackendStrict = q != nil
}

// RegisterProcessRedis records the production Redis client for immediate
// cross-request / cross-replica JWT revocation checks.
func RegisterProcessRedis(rdb *redis.Client) {
	processBackendMu.Lock()
	defer processBackendMu.Unlock()
	processBackendRedis = rdb
}

// ProcessAuthBackend returns the registered process-level auth verification
// backend (nil in isolated unit tests).
func ProcessAuthBackend() (*db.Queries, *redis.Client, bool) {
	processBackendMu.RLock()
	defer processBackendMu.RUnlock()
	return processBackendQueries, processBackendRedis, processBackendStrict
}

// RevokeUserAuth immediately invalidates all currently-issued JWT access tokens
// for userID by advancing their monotonic auth version. When Redis is available,
// the version is persisted in Redis; otherwise (or on Redis failure) an
// in-process fallback map is updated.
func RevokeUserAuth(ctx context.Context, rdb *redis.Client, userID string) int64 {
	if userID == "" {
		return 0
	}
	if rdb != nil {
		if ver, err := rdb.Incr(ctx, userAuthVersionKeyPrefix+userID).Result(); err == nil {
			_ = rdb.Expire(ctx, userAuthVersionKeyPrefix+userID, userAuthVersionTTL).Err()
			return ver
		}
	}
	memRevocationMu.Lock()
	defer memRevocationMu.Unlock()
	memRevocationVersions[userID]++
	return memRevocationVersions[userID]
}

// UserAuthVersion returns the current auth version for userID (0 if never
// revoked). Tokens with AuthVersion < current version are rejected.
func UserAuthVersion(ctx context.Context, rdb *redis.Client, userID string) int64 {
	if userID == "" {
		return 0
	}
	if rdb != nil {
		ver, err := rdb.Get(ctx, userAuthVersionKeyPrefix+userID).Int64()
		if err == nil {
			return ver
		}
		if errors.Is(err, redis.Nil) {
			return 0
		}
	}
	memRevocationMu.RLock()
	defer memRevocationMu.RUnlock()
	return memRevocationVersions[userID]
}

// ResetUserAuthVersionForTest clears in-memory revocation state for a user in
// unit tests that run without Redis.
func ResetUserAuthVersionForTest(userID string) {
	memRevocationMu.Lock()
	defer memRevocationMu.Unlock()
	if userID == "" {
		clear(memRevocationVersions)
		return
	}
	delete(memRevocationVersions, userID)
}

// ValidateJWTStatus verifies that the token has not been revoked and that the
// underlying user account is still active in Postgres (when q is available).
func ValidateJWTStatus(ctx context.Context, claims *Claims, q *db.Queries, rdb *redis.Client, strictMissing bool) error {
	if claims == nil {
		return ErrTokenRevoked
	}
	if currentVer := UserAuthVersion(ctx, rdb, claims.UserID); currentVer > 0 && claims.AuthVersion < currentVer {
		return ErrTokenRevoked
	}
	if q == nil {
		return nil
	}
	isActive, err := q.GetUserAuthStatus(ctx, claims.UserID)
	if err == nil {
		if !isActive {
			return ErrUserInactive
		}
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if strictMissing {
			return ErrUserInactive
		}
		return nil
	}
	return err
}
