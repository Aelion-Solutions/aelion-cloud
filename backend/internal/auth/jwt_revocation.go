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
	revokedJTIKeyPrefix      = "auth:revoked_jti:"
	userAuthVersionTTL       = 30 * 24 * time.Hour
	defaultRevokedJTITTL     = 24 * time.Hour
	memRevokedJTIPruneLimit  = 4096
)

var (
	// ErrUserInactive is returned when a token belongs to a disabled or deleted user.
	ErrUserInactive = errors.New("user account is inactive")
	// ErrTokenRevoked is returned when a JWT predates a user-level revocation event
	// or its jti is explicitly denylisted.
	ErrTokenRevoked = errors.New("access token has been revoked")
	// ErrRevocationCheckFailed is returned when Redis revocation verification fails
	// so callers fail closed instead of accepting potentially revoked tokens.
	ErrRevocationCheckFailed = errors.New("token revocation check unavailable")
)

var (
	memRevocationMu       sync.RWMutex
	memRevocationVersions = map[*redis.Client]map[string]int64{}
	memRevokedJTIs        = map[string]time.Time{}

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
// for userID by advancing their monotonic auth version. Both Redis and the
// in-process mirror (scoped to rdb so isolated test clients do not leak state)
// are updated so transient Redis blips never roll back a revocation version.
func RevokeUserAuth(ctx context.Context, rdb *redis.Client, userID string) int64 {
	if userID == "" {
		return 0
	}
	if rdb != nil {
		if ver, err := rdb.Incr(ctx, userAuthVersionKeyPrefix+userID).Result(); err == nil {
			_ = rdb.Expire(ctx, userAuthVersionKeyPrefix+userID, userAuthVersionTTL).Err()
			memRevocationMu.Lock()
			bucket := memRevocationVersions[rdb]
			if bucket == nil {
				bucket = map[string]int64{}
				memRevocationVersions[rdb] = bucket
			}
			if ver > bucket[userID] {
				bucket[userID] = ver
			}
			local := bucket[userID]
			memRevocationMu.Unlock()
			return local
		}
	}
	memRevocationMu.Lock()
	defer memRevocationMu.Unlock()
	bucket := memRevocationVersions[rdb]
	if bucket == nil {
		bucket = map[string]int64{}
		memRevocationVersions[rdb] = bucket
	}
	bucket[userID]++
	return bucket[userID]
}

func localUserAuthVersion(rdb *redis.Client, userID string) int64 {
	memRevocationMu.RLock()
	defer memRevocationMu.RUnlock()
	if bucket := memRevocationVersions[rdb]; bucket != nil {
		return bucket[userID]
	}
	return 0
}

// UserAuthVersion returns the current auth version for userID (0 if never
// revoked). Tokens with AuthVersion < current version are rejected.
func UserAuthVersion(ctx context.Context, rdb *redis.Client, userID string) int64 {
	if userID == "" {
		return 0
	}
	local := localUserAuthVersion(rdb, userID)
	if rdb != nil {
		ver, err := rdb.Get(ctx, userAuthVersionKeyPrefix+userID).Int64()
		if err == nil {
			if ver > local {
				return ver
			}
			return local
		}
		if errors.Is(err, redis.Nil) {
			return local
		}
	}
	return local
}

func userAuthVersionChecked(ctx context.Context, rdb *redis.Client, userID string) (int64, error) {
	if userID == "" {
		return 0, nil
	}
	local := localUserAuthVersion(rdb, userID)
	if rdb == nil {
		return local, nil
	}
	ver, err := rdb.Get(ctx, userAuthVersionKeyPrefix+userID).Int64()
	if err == nil {
		if ver > local {
			return ver, nil
		}
		return local, nil
	}
	if errors.Is(err, redis.Nil) {
		return local, nil
	}
	return local, ErrRevocationCheckFailed
}

// RevokeJWTByJTI denylists a single access JWT by its jti claim until exp
// (at least 1 second) in both the local process and Redis.
func RevokeJWTByJTI(ctx context.Context, rdb *redis.Client, jti string, exp time.Time) error {
	if jti == "" {
		return nil
	}
	ttl := defaultRevokedJTITTL
	if !exp.IsZero() {
		ttl = time.Until(exp)
		if ttl < time.Second {
			ttl = time.Second
		}
	}
	now := time.Now()
	memRevocationMu.Lock()
	if len(memRevokedJTIs) >= memRevokedJTIPruneLimit {
		for k, expiresAt := range memRevokedJTIs {
			if !now.Before(expiresAt) {
				delete(memRevokedJTIs, k)
			}
		}
	}
	memRevokedJTIs[jti] = now.Add(ttl)
	memRevocationMu.Unlock()

	if rdb == nil {
		return nil
	}
	return rdb.Set(ctx, revokedJTIKeyPrefix+jti, "1", ttl).Err()
}

// IsJWTRevokedByJTI checks whether jti has been explicitly revoked. Redis
// transport errors are returned so callers fail closed.
func IsJWTRevokedByJTI(ctx context.Context, rdb *redis.Client, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}
	now := time.Now()
	memRevocationMu.RLock()
	exp, found := memRevokedJTIs[jti]
	memRevocationMu.RUnlock()
	if found && now.Before(exp) {
		return true, nil
	}
	if rdb == nil {
		return false, nil
	}
	n, err := rdb.Exists(ctx, revokedJTIKeyPrefix+jti).Result()
	if err != nil {
		return false, ErrRevocationCheckFailed
	}
	return n > 0, nil
}

// ResetUserAuthVersionForTest clears in-memory revocation state for a user in
// unit tests that run without Redis.
func ResetUserAuthVersionForTest(userID string) {
	memRevocationMu.Lock()
	defer memRevocationMu.Unlock()
	if userID == "" {
		clear(memRevocationVersions)
		clear(memRevokedJTIs)
		return
	}
	for _, bucket := range memRevocationVersions {
		delete(bucket, userID)
	}
}

// ResetRevokedJTIForTest clears in-memory JTI revocation state for unit tests.
func ResetRevokedJTIForTest(jti string) {
	memRevocationMu.Lock()
	defer memRevocationMu.Unlock()
	if jti == "" {
		clear(memRevokedJTIs)
		return
	}
	delete(memRevokedJTIs, jti)
}

// ValidateJWTStatus verifies that the token has not been revoked (neither by
// per-JTI denylist nor user-level auth version) and that the underlying user
// account is still active in Postgres (when q is available). Redis transport
// errors fail closed.
func ValidateJWTStatus(ctx context.Context, claims *Claims, q *db.Queries, rdb *redis.Client, strictMissing bool) error {
	if claims == nil {
		return ErrTokenRevoked
	}
	if claims.ID != "" {
		revoked, err := IsJWTRevokedByJTI(ctx, rdb, claims.ID)
		if err != nil {
			return err
		}
		if revoked {
			return ErrTokenRevoked
		}
	}
	currentVer, err := userAuthVersionChecked(ctx, rdb, claims.UserID)
	if err != nil {
		return err
	}
	if currentVer > 0 && claims.AuthVersion < currentVer {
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
