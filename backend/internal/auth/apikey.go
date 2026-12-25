package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ErrInvalidAPIKey is returned when an API key does not match an active,
// non-expired key record.
var ErrInvalidAPIKey = errors.New("invalid or expired API key")

// APIKeyPrefixLen is how many characters of the raw key are stored as prefix.
const APIKeyPrefixLen = 8

// HashAPIKey hashes a raw API key for storage comparison (sha256 hex),
// matching the TS middleware/auth.ts hashApiKey.
func HashAPIKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

// StripAPIKeyPrefix removes the public "aelion_" prefix if present.
func StripAPIKeyPrefix(apiKey string) string {
	return strings.TrimPrefix(apiKey, "aelion_")
}

// GenerateAPIKey creates a new raw key (64 hex chars) plus its prefix,
// matching services/users/api-keys.ts (crypto.randomBytes(32).toString('hex')).
func GenerateAPIKey() (rawKey, prefix string) {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	rawKey = hex.EncodeToString(buf)
	return rawKey, rawKey[:APIKeyPrefixLen]
}

// IsLegacyAPIKeyPermissions reports whether the stored permission list uses
// the legacy non-scoped format (e.g. ["read","write"]): every entry lacks a
// '.' and none is the '*' wildcard.
func IsLegacyAPIKeyPermissions(permissions []string) bool {
	if len(permissions) == 0 {
		return false
	}
	for _, p := range permissions {
		if strings.Contains(p, ".") || p == "*" {
			return false
		}
	}
	return true
}

// AuthenticateAPIKey validates an API key's hash, expiry, and owner active
// status, updates last_used_at, and returns a Principal with ONLY the key's
// explicit scoped permissions (never inheriting the owner's role permissions).
func AuthenticateAPIKey(ctx context.Context, q *db.Queries, apiKey string) (*Principal, error) {
	if q == nil || strings.TrimSpace(apiKey) == "" {
		return nil, ErrInvalidAPIKey
	}
	hashed := HashAPIKey(StripAPIKeyPrefix(apiKey))
	keyRecord, err := q.GetActiveAPIKeyByHash(ctx, hashed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidAPIKey
	}
	if err != nil {
		return nil, err
	}

	if err := q.TouchAPIKey(ctx, keyRecord.ID); err != nil {
		return nil, err
	}

	user, err := q.GetUserWithRoleByID(ctx, keyRecord.UserID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !user.IsActive) {
		return nil, ErrUserInactive
	}
	if err != nil {
		return nil, err
	}

	roleSlug := ""
	if user.RoleSlug != nil {
		roleSlug = *user.RoleSlug
	}
	roleID := ""
	if user.RoleID != nil {
		roleID = *user.RoleID
	}

	keyPermissions := common.StringsFromJSON(keyRecord.Permissions)
	permissions := filterExplicitAPIKeyPermissions(keyPermissions)

	return &Principal{
		UserID:      user.ID,
		Username:    user.Username,
		Role:        roleSlug,
		RoleID:      roleID,
		Permissions: permissions,
		Method:      MethodAPIKey,
	}, nil
}
