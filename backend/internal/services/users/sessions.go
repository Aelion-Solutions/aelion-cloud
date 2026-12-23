package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// SessionData mirrors the TS SessionData (createSession result).
type SessionData struct {
	AccessToken        string
	RefreshToken       string
	RefreshTokenExpiry time.Time
	RememberMe         bool
	UserID             string
	Username           string
	Email              string
	RoleID             *string
	TwoFactorEnabled   bool
}

// SessionInfo mirrors the TS SessionInfo REST shape.
type SessionInfo struct {
	ID         string  `json:"id"`
	DeviceName *string `json:"deviceName"`
	IPAddress  *string `json:"ipAddress"`
	LastUsedAt string  `json:"lastUsedAt"`
	CreatedAt  string  `json:"createdAt"`
	ExpiresAt  string  `json:"expiresAt"`
}

// RefreshResult mirrors RefreshAccessTokenResult.
type RefreshResult struct {
	AccessToken        string
	RefreshToken       string
	RefreshTokenExpiry time.Time
}

func generateRefreshToken() string {
	buf := make([]byte, 40)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// hashRefreshToken hashes a raw refresh token for storage/lookup (SHA-256,
// same rationale as auth.HashAPIKey: the token is 320 bits of random data,
// not user-chosen, so an unsalted hash is enough to keep it from being
// usable directly out of a DB dump or backup).
func hashRefreshToken(rawToken string) string {
	return auth.HashAPIKey(rawToken)
}

// refreshTokenExpiry ports getRefreshTokenExpiryMs: days when rememberMe,
// session-timeout minutes otherwise.
func (s *Service) refreshTokenExpiry(ctx context.Context, rememberMe bool) time.Duration {
	if rememberMe {
		days := s.settings.GetNumber(ctx, "security.refreshTokenDays", settings.DefaultSecurity.RefreshTokenDays)
		return time.Duration(days) * 24 * time.Hour
	}
	minutes := s.settings.GetNumber(ctx, "security.sessionTimeout", settings.DefaultSecurity.SessionTimeout)
	return time.Duration(minutes) * time.Minute
}

// signAccessTokenFor builds the JWT claims like createSession does.
func (s *Service) signAccessTokenFor(ctx context.Context, user db.User, roleSlug string) (string, error) {
	roleRef := ""
	if user.RoleID != nil {
		roleRef = *user.RoleID
	}
	permissions, err := s.roles.EffectivePermissions(ctx, roleRef, []string{})
	if err != nil {
		return "", err
	}
	claims := auth.Claims{
		UserID:      user.ID,
		Username:    user.Username,
		Role:        roleSlug,
		Permissions: permissions,
	}
	if user.RoleID != nil {
		claims.RoleID = *user.RoleID
	}
	return auth.SignAccessToken(s.cfg.JWT.Secret, claims, s.accessTokenLifetime)
}

// CreateSession ports createSession: new refresh token family + access token.
func (s *Service) CreateSession(ctx context.Context, userID, userAgent, ipAddress string, rememberMe bool) (*SessionData, *common.ServiceError) {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("User not found", "USER_NOT_FOUND")
		}
		s.log.Error("Create session error", "error", err)
		return nil, common.Err("Failed to create session", "CREATE_SESSION_ERROR")
	}

	role, err := s.roleForUser(ctx, user.RoleID)
	if err != nil {
		s.log.Error("Create session error", "error", err)
		return nil, common.Err("Failed to create session", "CREATE_SESSION_ERROR")
	}
	roleSlug := ""
	if role != nil {
		roleSlug = role.Slug
	}

	accessToken, err := s.signAccessTokenFor(ctx, user, roleSlug)
	if err != nil {
		s.log.Error("Create session error", "error", err)
		return nil, common.Err("Failed to create session", "CREATE_SESSION_ERROR")
	}

	refreshToken := generateRefreshToken()
	familyID := uuid.NewString()
	now := time.Now()
	expiry := now.Add(s.refreshTokenExpiry(ctx, rememberMe))

	var deviceName, uaPtr, ipPtr *string
	if userAgent != "" {
		name := common.DeviceDisplayName(userAgent)
		deviceName = &name
		uaPtr = &userAgent
	}
	if ipAddress != "" {
		ipPtr = &ipAddress
	}

	if _, err := s.q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		ID:         store.NewID(),
		Token:      hashRefreshToken(refreshToken),
		UserID:     user.ID,
		FamilyID:   familyID,
		ExpiresAt:  expiry,
		IpAddress:  ipPtr,
		UserAgent:  uaPtr,
		DeviceName: deviceName,
		LastUsedAt: now,
	}); err != nil {
		s.log.Error("Create session error", "error", err)
		return nil, common.Err("Failed to create session", "CREATE_SESSION_ERROR")
	}

	if err := s.q.UpdateUserLastLogin(ctx, db.UpdateUserLastLoginParams{ID: user.ID, LastLogin: &now}); err != nil {
		s.log.Error("Create session error", "error", err)
		return nil, common.Err("Failed to create session", "CREATE_SESSION_ERROR")
	}

	return &SessionData{
		AccessToken:        accessToken,
		RefreshToken:       refreshToken,
		RefreshTokenExpiry: expiry,
		RememberMe:         rememberMe,
		UserID:             user.ID,
		Username:           user.Username,
		Email:              user.Email,
		RoleID:             user.RoleID,
		TwoFactorEnabled:   user.TwoFactorEnabled,
	}, nil
}

// RefreshAccessToken ports refreshAccessToken with atomic rotation and
// replay-revokes-family semantics.
func (s *Service) RefreshAccessToken(ctx context.Context, refreshToken string) (*RefreshResult, *common.ServiceError) {
	tokenRecord, err := s.q.GetRefreshTokenByToken(ctx, hashRefreshToken(refreshToken))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Invalid refresh token", "INVALID_REFRESH_TOKEN")
		}
		s.log.Error("Refresh token error", "error", err)
		return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
	}

	if tokenRecord.IsRevoked {
		if _, err := s.q.RevokeTokenFamily(ctx, tokenRecord.FamilyID); err != nil {
			s.log.Error("Refresh token error", "error", err)
			return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
		}
		s.log.Warn("Refresh token replay detected; revoked token family",
			"userId", tokenRecord.UserID, "familyId", tokenRecord.FamilyID)
		return nil, common.Err("Token reuse detected", "TOKEN_REPLAY_DETECTED")
	}
	if tokenRecord.ExpiresAt.Before(time.Now()) {
		return nil, common.Err("Refresh token expired", "TOKEN_EXPIRED")
	}

	user, err := s.q.GetUserByID(ctx, tokenRecord.UserID)
	if err != nil {
		s.log.Error("Refresh token error", "error", err)
		return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
	}
	role, err := s.roleForUser(ctx, user.RoleID)
	if err != nil {
		s.log.Error("Refresh token error", "error", err)
		return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
	}
	roleSlug := ""
	if role != nil {
		roleSlug = role.Slug
	}
	accessToken, err := s.signAccessTokenFor(ctx, user, roleSlug)
	if err != nil {
		s.log.Error("Refresh token error", "error", err)
		return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
	}

	nextRefreshToken := generateRefreshToken()
	rotated, err := s.rotateRefreshTokenAtomic(ctx, tokenRecord, nextRefreshToken, time.Now())
	if err != nil {
		s.log.Error("Refresh token error", "error", err)
		return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
	}
	if !rotated {
		s.log.Warn("Refresh token race or replay; revoked token family",
			"userId", tokenRecord.UserID, "familyId", tokenRecord.FamilyID)
		return nil, common.Err("Token reuse detected", "TOKEN_REPLAY_DETECTED")
	}

	return &RefreshResult{
		AccessToken:        accessToken,
		RefreshToken:       nextRefreshToken,
		RefreshTokenExpiry: tokenRecord.ExpiresAt,
	}, nil
}

// rotateRefreshTokenAtomic ports rotateRefreshTokenAtomic: claim the current
// token; if already claimed, revoke the family and report failure.
func (s *Service) rotateRefreshTokenAtomic(ctx context.Context, tokenRecord db.RefreshToken, nextRefreshToken string, now time.Time) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	claimed, err := qtx.ClaimRefreshToken(ctx, db.ClaimRefreshTokenParams{ID: tokenRecord.ID, LastUsedAt: now})
	if err != nil {
		return false, err
	}
	if claimed == 0 {
		if _, err := qtx.RevokeTokenFamily(ctx, tokenRecord.FamilyID); err != nil {
			return false, err
		}
		return false, tx.Commit(ctx)
	}

	if _, err := qtx.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		ID:         store.NewID(),
		Token:      hashRefreshToken(nextRefreshToken),
		UserID:     tokenRecord.UserID,
		FamilyID:   tokenRecord.FamilyID,
		ExpiresAt:  tokenRecord.ExpiresAt,
		IpAddress:  tokenRecord.IpAddress,
		UserAgent:  tokenRecord.UserAgent,
		DeviceName: tokenRecord.DeviceName,
		LastUsedAt: now,
	}); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// Sessions ports getUserSessions.
func (s *Service) Sessions(ctx context.Context, userID string) ([]SessionInfo, *common.ServiceError) {
	rows, err := s.q.ListUserSessions(ctx, userID)
	if err != nil {
		s.log.Error("Get user sessions error", "error", err)
		return nil, common.Err("Failed to fetch sessions", "FETCH_SESSIONS_ERROR")
	}
	out := make([]SessionInfo, 0, len(rows))
	for _, row := range rows {
		out = append(out, SessionInfo{
			ID:         row.ID,
			DeviceName: row.DeviceName,
			IPAddress:  row.IpAddress,
			LastUsedAt: common.ISO(row.LastUsedAt),
			CreatedAt:  common.ISO(row.CreatedAt),
			ExpiresAt:  common.ISO(row.ExpiresAt),
		})
	}
	return out, nil
}

// RevokeToken ports revokeToken (by raw token string).
func (s *Service) RevokeToken(ctx context.Context, token string) *common.ServiceError {
	count, err := s.q.RevokeRefreshTokenByToken(ctx, hashRefreshToken(token))
	if err != nil {
		s.log.Error("Revoke token error", "error", err)
		return common.Err("Failed to revoke token", "REVOKE_TOKEN_ERROR")
	}
	if count == 0 {
		return common.Err("Token not found", "TOKEN_NOT_FOUND")
	}
	return nil
}

// RevokeSession ports revokeSession (by session id, scoped to the user).
func (s *Service) RevokeSession(ctx context.Context, sessionID, userID string) *common.ServiceError {
	count, err := s.q.RevokeSessionByIDAndUser(ctx, db.RevokeSessionByIDAndUserParams{ID: sessionID, UserID: userID})
	if err != nil {
		s.log.Error("Revoke session error", "error", err)
		return common.Err("Failed to revoke session", "REVOKE_SESSION_ERROR")
	}
	if count == 0 {
		return common.Err("Session not found", "SESSION_NOT_FOUND")
	}
	return nil
}

// RevokeAllSessions ports revokeAllSessions.
func (s *Service) RevokeAllSessions(ctx context.Context, userID string) *common.ServiceError {
	if err := s.q.RevokeAllUserTokens(ctx, userID); err != nil {
		s.log.Error("Revoke all sessions error", "error", err)
		return common.Err("Failed to revoke all sessions", "REVOKE_ALL_SESSIONS_ERROR")
	}
	return nil
}
