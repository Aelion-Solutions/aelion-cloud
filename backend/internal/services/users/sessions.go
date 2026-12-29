package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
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

const (
	sessionRememberKeyPrefix = "session:remember:"
	// renewalGrace covers browsers that delay timers in background tabs, so a
	// tab renewing right before its access token expires is not too late.
	renewalGrace = 5 * time.Minute

	errCodeAccountDisabled = "ACCOUNT_DISABLED"
	errMsgAccountDisabled  = "Account is disabled"
)

// RefreshResult mirrors RefreshAccessTokenResult.
type RefreshResult struct {
	AccessToken        string
	RefreshToken       string
	RefreshTokenExpiry time.Time
	RememberMe         bool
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
	// Clients renew once per access token, so a shorter window would end
	// sessions that are in use.
	return max(time.Duration(minutes)*time.Minute, s.accessTokenLifetime+renewalGrace)
}

// renewedExpiry returns when a session ends after a renewal. The timeout of a
// session without rememberMe counts from its last renewal, up to
// refreshTokenDays after the login: the remember key is written once at login
// with that TTL. Without the key the login time is unknown, so the session
// keeps its current end. Remembered sessions always do.
func (s *Service) renewedExpiry(ctx context.Context, tokenRecord db.RefreshToken, now time.Time) time.Time {
	if s.rdb == nil || tokenRecord.FamilyID == "" {
		return tokenRecord.ExpiresAt
	}
	key := sessionRememberKeyPrefix + tokenRecord.FamilyID
	if val, err := s.rdb.Get(ctx, key).Result(); err != nil || val != "0" {
		return tokenRecord.ExpiresAt
	}
	remaining, err := s.rdb.PTTL(ctx, key).Result()
	if err != nil || remaining <= 0 {
		return tokenRecord.ExpiresAt
	}
	expiry := now.Add(min(s.refreshTokenExpiry(ctx, false), remaining))
	if expiry.Before(tokenRecord.ExpiresAt) {
		return tokenRecord.ExpiresAt
	}
	return expiry
}

// signAccessTokenFor builds the JWT claims like createSession does.
func (s *Service) signAccessTokenFor(ctx context.Context, user db.User, roleSlug string) (string, error) {
	roleRef := ""
	if user.RoleID != nil {
		roleRef = *user.RoleID
	}
	permissions, err := s.roles.EffectivePermissions(ctx, roleRef, common.StringsFromJSON(user.Permissions))
	if err != nil {
		return "", err
	}
	claims := auth.Claims{
		UserID:      user.ID,
		Username:    user.Username,
		Role:        roleSlug,
		Permissions: permissions,
		AuthVersion: auth.UserAuthVersion(ctx, s.rdb, user.ID),
	}
	if user.RoleID != nil {
		claims.RoleID = *user.RoleID
	}
	return auth.SignAccessToken(s.cfg.JWT.Secret, claims, s.accessTokenLifetime)
}

func (s *Service) setSessionRememberMe(ctx context.Context, familyID string, rememberMe bool, ttl time.Duration) {
	if s.rdb == nil || familyID == "" || ttl <= 0 {
		return
	}
	val := "0"
	if rememberMe {
		val = "1"
	}
	_ = s.rdb.Set(ctx, sessionRememberKeyPrefix+familyID, val, ttl).Err()
}

func (s *Service) isSessionRemembered(ctx context.Context, tokenRecord db.RefreshToken) bool {
	if s.rdb != nil && tokenRecord.FamilyID != "" {
		if val, err := s.rdb.Get(ctx, sessionRememberKeyPrefix+tokenRecord.FamilyID).Result(); err == nil {
			return val == "1"
		}
	}
	if !tokenRecord.CreatedAt.IsZero() {
		sessionWindow := s.refreshTokenExpiry(ctx, false)
		return tokenRecord.ExpiresAt.Sub(tokenRecord.CreatedAt) > sessionWindow+time.Minute
	}
	return false
}

func (s *Service) issueAccessToken(ctx context.Context, user db.User) (string, error) {
	role, err := s.roleForUser(ctx, user.RoleID)
	if err != nil {
		return "", err
	}
	roleSlug := ""
	if role != nil {
		roleSlug = role.Slug
	}
	return s.signAccessTokenFor(ctx, user, roleSlug)
}

func newRefreshTokenParams(rawToken, userID, familyID string, expiresAt time.Time, ipAddr, userAgent, deviceName *string, now time.Time) db.CreateRefreshTokenParams {
	return db.CreateRefreshTokenParams{
		ID:         store.NewID(),
		Token:      hashRefreshToken(rawToken),
		UserID:     userID,
		FamilyID:   familyID,
		ExpiresAt:  expiresAt,
		IpAddress:  ipAddr,
		UserAgent:  userAgent,
		DeviceName: deviceName,
		LastUsedAt: now,
	}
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
	if !user.IsActive {
		return nil, common.Err(errMsgAccountDisabled, errCodeAccountDisabled)
	}

	accessToken, err := s.issueAccessToken(ctx, user)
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

	if _, err := s.q.CreateRefreshToken(ctx, newRefreshTokenParams(
		refreshToken, user.ID, familyID, expiry, ipPtr, uaPtr, deviceName, now,
	)); err != nil {
		s.log.Error("Create session error", "error", err)
		return nil, common.Err("Failed to create session", "CREATE_SESSION_ERROR")
	}
	// Kept for the longest the session can last, see renewedExpiry.
	s.setSessionRememberMe(ctx, familyID, rememberMe, max(expiry.Sub(now), s.refreshTokenExpiry(ctx, true)))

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
		if errors.Is(err, pgx.ErrNoRows) {
			s.InvalidateUserAuth(ctx, tokenRecord.UserID)
			return nil, common.Err(errMsgAccountDisabled, errCodeAccountDisabled)
		}
		s.log.Error("Refresh token error", "error", err)
		return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
	}
	if !user.IsActive {
		s.InvalidateUserAuth(ctx, user.ID)
		s.log.Warn("Refresh token rejected for disabled account", "userId", user.ID)
		return nil, common.Err(errMsgAccountDisabled, errCodeAccountDisabled)
	}
	accessToken, err := s.issueAccessToken(ctx, user)
	if err != nil {
		s.log.Error("Refresh token error", "error", err)
		return nil, common.Err("Failed to refresh token", "REFRESH_TOKEN_ERROR")
	}

	nextRefreshToken := generateRefreshToken()
	now := time.Now()
	expiresAt := s.renewedExpiry(ctx, tokenRecord, now)
	rotated, err := s.rotateRefreshTokenAtomic(ctx, tokenRecord, nextRefreshToken, expiresAt, now)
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
		RefreshTokenExpiry: expiresAt,
		RememberMe:         s.isSessionRemembered(ctx, tokenRecord),
	}, nil
}

// rotateRefreshTokenAtomic ports rotateRefreshTokenAtomic: claim the current
// token; if already claimed, revoke the family and report failure.
func (s *Service) rotateRefreshTokenAtomic(ctx context.Context, tokenRecord db.RefreshToken, nextRefreshToken string, expiresAt, now time.Time) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Serialize this rotation against concurrent revoke/logout/revoke-all for the
	// same user, so a token created mid-rotation cannot slip past a revoke that
	// started at the same moment.
	if _, err := tx.Exec(ctx, refreshUserLockSQL, tokenRecord.UserID); err != nil {
		return false, err
	}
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

	if _, err := qtx.CreateRefreshToken(ctx, newRefreshTokenParams(
		nextRefreshToken, tokenRecord.UserID, tokenRecord.FamilyID, expiresAt,
		tokenRecord.IpAddress, tokenRecord.UserAgent, tokenRecord.DeviceName, now,
	)); err != nil {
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
// refreshUserLockSQL takes a transaction-scoped Postgres advisory lock keyed on
// the user id, so refresh-token rotation and revocation for one user are
// serialized (see rotateRefreshTokenAtomic, RevokeToken, RevokeAllSessions).
const refreshUserLockSQL = "SELECT pg_advisory_xact_lock(hashtext($1))"

// withUserRefreshLock runs fn inside a transaction that holds the per-user
// refresh lock. With no pool (tests) fn runs directly without a lock.
func (s *Service) withUserRefreshLock(ctx context.Context, userID string, fn func(q *db.Queries) error) error {
	if s.pool == nil {
		return fn(s.q)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, refreshUserLockSQL, userID); err != nil {
		return err
	}
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) RevokeToken(ctx context.Context, token string) *common.ServiceError {
	hashed := hashRefreshToken(token)
	if s.pool == nil {
		count, err := s.q.RevokeRefreshTokenByToken(ctx, hashed)
		if err != nil {
			s.log.Error("Revoke token error", "error", err)
			return common.Err("Failed to revoke token", "REVOKE_TOKEN_ERROR")
		}
		if count == 0 {
			return common.Err("Token not found", "TOKEN_NOT_FOUND")
		}
		return nil
	}

	// Look the token up for its family and user, then revoke the whole family
	// under the per-user lock so a concurrent rotation can't outrun the revoke.
	record, err := s.q.GetRefreshTokenByToken(ctx, hashed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return common.Err("Token not found", "TOKEN_NOT_FOUND")
		}
		s.log.Error("Revoke token error", "error", err)
		return common.Err("Failed to revoke token", "REVOKE_TOKEN_ERROR")
	}
	if err := s.withUserRefreshLock(ctx, record.UserID, func(q *db.Queries) error {
		_, e := q.RevokeTokenFamily(ctx, record.FamilyID)
		return e
	}); err != nil {
		s.log.Error("Revoke token error", "error", err)
		return common.Err("Failed to revoke token", "REVOKE_TOKEN_ERROR")
	}
	return nil
}

// RefreshTokenOwner returns the user id and username that own a raw refresh
// token, so an action can be attributed (e.g. a logout audit entry) when the
// access token has already expired. Returns empty strings when the token is
// unknown.
func (s *Service) RefreshTokenOwner(ctx context.Context, token string) (userID, username string) {
	if token == "" {
		return "", ""
	}
	record, err := s.q.GetRefreshTokenByToken(ctx, hashRefreshToken(token))
	if err != nil {
		return "", ""
	}
	userID = record.UserID
	if user, err := s.q.GetUserByID(ctx, record.UserID); err == nil {
		username = user.Username
	}
	return userID, username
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

// RevokeTokenForUser revokes a raw refresh token only when it belongs to userID.
func (s *Service) RevokeTokenForUser(ctx context.Context, userID, token string) *common.ServiceError {
	if token == "" {
		return nil
	}
	record, err := s.q.GetRefreshTokenByToken(ctx, hashRefreshToken(token))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return common.Err("Token not found", "TOKEN_NOT_FOUND")
		}
		s.log.Error("Revoke token error", "error", err)
		return common.Err("Failed to revoke token", "REVOKE_TOKEN_ERROR")
	}
	if record.UserID != userID {
		return common.Err("Token not found", "TOKEN_NOT_FOUND")
	}
	return s.RevokeToken(ctx, token)
}

// RevokeAllSessions ports revokeAllSessions.
func (s *Service) RevokeAllSessions(ctx context.Context, userID string) *common.ServiceError {
	if err := s.withUserRefreshLock(ctx, userID, func(q *db.Queries) error {
		return q.RevokeAllUserTokens(ctx, userID)
	}); err != nil {
		s.log.Error("Revoke all sessions error", "error", err)
		return common.Err("Failed to revoke all sessions", "REVOKE_ALL_SESSIONS_ERROR")
	}
	auth.RevokeUserAuth(ctx, s.rdb, userID)
	return nil
}

// InvalidateUserAuth revokes all refresh tokens and immediately invalidates
// all existing JWT access tokens for userID (called on account disable,
// deletion, password change/reset, role/permission change, and 2FA disable).
//
// Like RevokeAllSessions it takes the per-user refresh lock, so a token
// rotation racing this call cannot leave behind a live refresh token: the
// rotation and the revoke are serialized on the same per-user key. Its callers
// (password change/reset, role/permission change, 2FA disable, account
// disable/delete, and refresh rejection for a missing/inactive account) do not
// hold that lock or an open transaction at the call site, so taking it here
// cannot deadlock. It also bumps the Redis revocation version via
// RevokeUserAuth, which invalidates existing access tokens at once.
//
// This serializes against rotation only, not login: CreateSession does not take
// the lock, so on a flow where the account stays usable (password or role
// change) a login completing at the same instant can still insert a fresh
// token. Revocation is also best-effort - a failure is logged, not returned, so
// the caller still reports success. Both are tracked as separate follow-ups.
func (s *Service) InvalidateUserAuth(ctx context.Context, userID string) {
	if userID == "" {
		return
	}
	if err := s.withUserRefreshLock(ctx, userID, func(q *db.Queries) error {
		return q.RevokeAllUserTokens(ctx, userID)
	}); err != nil {
		safeUserID := strings.ReplaceAll(strings.ReplaceAll(userID, "\r", ""), "\n", "")
		s.log.Error("Failed to revoke user refresh tokens", "userId", safeUserID, "error", err)
	}
	auth.RevokeUserAuth(ctx, s.rdb, userID)
}
