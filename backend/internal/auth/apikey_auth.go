package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ErrInvalidAPIKey is returned when an API key does not match an active,
// non-expired key record.
var ErrInvalidAPIKey = errors.New("invalid or expired API key")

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
