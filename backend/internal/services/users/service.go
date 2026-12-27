// Package users ports backend/services/users/*: authentication (login,
// 2FA, sessions), profile/user CRUD, API keys and avatars.
package users

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Service bundles the dependencies of the users domain.
type Service struct {
	q        *db.Queries
	pool     *pgxpool.Pool
	backupTx BackupCodeTxBeginner
	rdb      *redis.Client
	cfg      *config.Config
	roles    *roles.Service
	settings *settings.Service
	cipher   *auth.TOTPCipher
	log      *slog.Logger

	accessTokenLifetime time.Duration
}

func NewService(
	st *store.Store,
	rdb *redis.Client,
	cfg *config.Config,
	rolesSvc *roles.Service,
	settingsSvc *settings.Service,
	cipher *auth.TOTPCipher,
) *Service {
	return &Service{
		q:                   st.Queries,
		pool:                st.Pool,
		rdb:                 rdb,
		cfg:                 cfg,
		roles:               rolesSvc,
		settings:            settingsSvc,
		cipher:              cipher,
		log:                 applog.With("users"),
		accessTokenLifetime: auth.ParseLifetime(cfg.JWT.ExpiresIn, 15*time.Minute),
	}
}

// RoleDetails is the nested role summary in user responses.
type RoleDetails struct {
	ID        string  `json:"id"`
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	Color     *string `json:"color"`
	Hierarchy *int32  `json:"hierarchy"`
}

// UserData mirrors the TS UserData REST shape (mapUserToResponse).
type UserData struct {
	ID          string       `json:"id"`
	Username    string       `json:"username"`
	Email       string       `json:"email"`
	FirstName   *string      `json:"firstName"`
	LastName    *string      `json:"lastName"`
	AvatarURL   *string      `json:"avatarUrl"`
	Role        string       `json:"role"`
	RoleDetails *RoleDetails `json:"roleDetails"`
	Permissions []string     `json:"permissions"`
	IsActive    bool         `json:"isActive"`
	LastLogin   *string      `json:"lastLogin"`
	CreatedAt   string       `json:"createdAt"`
	UpdatedAt   string       `json:"updatedAt"`
}

func roleDetailsFrom(role *roles.Role) *RoleDetails {
	if role == nil {
		return nil
	}
	color := role.Color
	hierarchy := role.Hierarchy
	return &RoleDetails{
		ID:        role.ID,
		Slug:      role.Slug,
		Name:      role.Name,
		Color:     &color,
		Hierarchy: &hierarchy,
	}
}

// roleForUser resolves role data via role_id (the legacy slug column is gone).
func (s *Service) roleForUser(ctx context.Context, roleID *string) (*roles.Role, error) {
	if roleID == nil || *roleID == "" {
		return nil, nil
	}
	return s.roles.ByID(ctx, *roleID)
}

// mapUser ports mapUserToResponse. The `role` field is the joined role slug
// (empty string when the user has no role).
func mapUser(u db.User, role *roles.Role) UserData {
	slug := ""
	if role != nil {
		slug = role.Slug
	}
	return UserData{
		ID:          u.ID,
		Username:    u.Username,
		Email:       u.Email,
		FirstName:   u.FirstName,
		LastName:    u.LastName,
		AvatarURL:   u.AvatarUrl,
		Role:        slug,
		RoleDetails: roleDetailsFrom(role),
		Permissions: common.StringsFromJSON(u.Permissions),
		IsActive:    u.IsActive,
		LastLogin:   common.ISOPtr(u.LastLogin),
		CreatedAt:   common.ISO(u.CreatedAt),
		UpdatedAt:   common.ISO(u.UpdatedAt),
	}
}
