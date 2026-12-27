package auth

import (
	"context"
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

// AuthenticateAPIKey validates a high-entropy (256-bit random) X-API-Key
// header's SHA-256 lookup digest, expiry, and owner active status, updates
// last_used_at, and returns a Principal with ONLY the key's explicit scoped
// permissions (never inheriting the owner's role permissions).
func AuthenticateAPIKey(ctx context.Context, q *db.Queries, rawHeader string) (*Principal, error) {
	trimmed := strings.TrimSpace(rawHeader)
	if q == nil || trimmed == "" {
		return nil, ErrInvalidAPIKey
	}
	normalized := strings.TrimPrefix(trimmed, "aelion_")
	sum := sha256.Sum256([]byte(normalized))
	lookupDigest := hex.EncodeToString(sum[:])

	keyRecord, err := q.GetActiveAPIKeyByHash(ctx, lookupDigest)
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
		APIKeyID:    keyRecord.ID,
	}, nil
}
