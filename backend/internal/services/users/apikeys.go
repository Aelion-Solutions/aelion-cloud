package users

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

var apiKeyPermPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// ValidateAPIKeyPermissions enforces explicit, non-empty dotted permissions
// (or explicit '*' wildcard, which routes still gate via checkGrantable).
// Empty arrays and legacy non-dotted strings (e.g. "read", "write") are rejected.
func ValidateAPIKeyPermissions(permissions []string) ([]string, *common.ServiceError) {
	if len(permissions) == 0 {
		return nil, common.Err("At least one explicit permission is required for an API key", "VALIDATION_ERROR")
	}
	out := make([]string, 0, len(permissions))
	seen := make(map[string]struct{}, len(permissions))
	for _, raw := range permissions {
		perm := strings.TrimSpace(raw)
		if perm == "" || (perm != "*" && !apiKeyPermPattern.MatchString(perm)) {
			return nil, common.Err("Invalid API key permission: "+raw, "VALIDATION_ERROR")
		}
		if _, dup := seen[perm]; dup {
			continue
		}
		seen[perm] = struct{}{}
		out = append(out, perm)
	}
	return out, nil
}

// APIKeyData mirrors the TS ApiKeyData REST shape.
type APIKeyData struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Key         string   `json:"key,omitempty"` // only set on creation
	KeyPrefix   string   `json:"keyPrefix"`
	Permissions []string `json:"permissions"`
	ExpiresAt   *string  `json:"expiresAt"`
	LastUsedAt  *string  `json:"lastUsedAt"`
	CreatedAt   string   `json:"createdAt"`
}

// APIKeys ports getApiKeys.
func (s *Service) APIKeys(ctx context.Context, userID string) ([]APIKeyData, *common.ServiceError) {
	rows, err := s.q.ListAPIKeysByUser(ctx, userID)
	if err != nil {
		s.log.Error("getApiKeys error", "error", err)
		return nil, common.Err("Failed to fetch API keys", "FETCH_ERROR")
	}
	out := make([]APIKeyData, 0, len(rows))
	for _, row := range rows {
		out = append(out, APIKeyData{
			ID:          row.ID,
			Name:        row.Name,
			KeyPrefix:   row.KeyPrefix,
			Permissions: common.StringsFromJSON(row.Permissions),
			ExpiresAt:   common.ISOPtr(row.ExpiresAt),
			LastUsedAt:  common.ISOPtr(row.LastUsedAt),
			CreatedAt:   common.ISO(row.CreatedAt),
		})
	}
	return out, nil
}

// CreateAPIKey ports createApiKey; the raw key is only returned once.
func (s *Service) CreateAPIKey(ctx context.Context, userID, name string, permissions []string, expiresAt *time.Time) (*APIKeyData, *common.ServiceError) {
	validated, svcErr := ValidateAPIKeyPermissions(permissions)
	if svcErr != nil {
		return nil, svcErr
	}
	rawKey, prefix := auth.GenerateAPIKey()

	row, err := s.q.CreateAPIKey(ctx, db.CreateAPIKeyParams{
		ID:          store.NewID(),
		Name:        name,
		KeyPrefix:   prefix,
		KeyHash:     auth.HashAPIKey(rawKey),
		Permissions: common.StringsToJSON(validated),
		UserID:      userID,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		s.log.Error("createApiKey error", "error", err)
		return nil, common.Err("Failed to create API key", "CREATE_ERROR")
	}

	return &APIKeyData{
		ID:          row.ID,
		Name:        row.Name,
		Key:         "aelion_" + rawKey,
		KeyPrefix:   prefix,
		Permissions: common.StringsFromJSON(row.Permissions),
		ExpiresAt:   common.ISOPtr(row.ExpiresAt),
		LastUsedAt:  nil,
		CreatedAt:   common.ISO(row.CreatedAt),
	}, nil
}

// DeleteAPIKey ports deleteApiKey (scoped to the owning user).
func (s *Service) DeleteAPIKey(ctx context.Context, userID, keyID string) (string, *common.ServiceError) {
	key, err := s.q.GetAPIKeyByIDAndUser(ctx, db.GetAPIKeyByIDAndUserParams{ID: keyID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", common.Err("API key not found", "NOT_FOUND")
		}
		s.log.Error("deleteApiKey error", "error", err)
		return "", common.Err("Failed to delete API key", "DELETE_ERROR")
	}
	if _, err := s.q.DeleteAPIKey(ctx, keyID); err != nil {
		s.log.Error("deleteApiKey error", "error", err)
		return "", common.Err("Failed to delete API key", "DELETE_ERROR")
	}
	return key.Name, nil
}
