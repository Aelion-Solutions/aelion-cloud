package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// BackupCodeTxBeginner abstracts pgxpool.Pool.Begin for atomic backup-code consumption.
type BackupCodeTxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

var (
	backupCodeLocksMu sync.Mutex
	backupCodeLocks   = map[string]*sync.Mutex{}
)

func userBackupCodeMutex(userID string) *sync.Mutex {
	backupCodeLocksMu.Lock()
	defer backupCodeLocksMu.Unlock()
	mu, ok := backupCodeLocks[userID]
	if !ok {
		mu = &sync.Mutex{}
		backupCodeLocks[userID] = mu
	}
	return mu
}

const (
	// pending2FAKeyPrefix stores pending 2FA login tokens in Redis with TTL
	// (debt fix: the TS backend kept these in an in-process Map).
	pending2FAKeyPrefix    = "2fa:pending:"
	pending2FATTL          = 5 * time.Minute
	setup2FATTL            = 10 * time.Minute
	loginFailuresKeyPrefix = "auth:login_failures:"
	loginLockoutKeyPrefix  = "auth:login_lockout:"
)

var recordLoginFailureScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local ttlMs = tonumber(ARGV[1])
local maxAttempts = tonumber(ARGV[2])
if count == 1 or redis.call('PTTL', KEYS[1]) < 0 then
	redis.call('PEXPIRE', KEYS[1], ttlMs)
end
if count >= maxAttempts then
	redis.call('SET', KEYS[2], '1', 'PX', ttlMs)
end
return count
`)

var (
	dummyHashMu     sync.Mutex
	dummyHashByCost = map[int][]byte{}
)

func dummyBcryptHash(cost int) []byte {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = bcrypt.DefaultCost
	}
	dummyHashMu.Lock()
	defer dummyHashMu.Unlock()
	if h, ok := dummyHashByCost[cost]; ok {
		return h
	}
	h, err := bcrypt.GenerateFromPassword([]byte("aelion-dummy-timing-check"), cost)
	if err != nil {
		return nil
	}
	dummyHashByCost[cost] = h
	return h
}

func (s *Service) loginLockoutParams(ctx context.Context) (int, time.Duration) {
	maxAttempts := settings.DefaultSecurity.MaxLoginAttempts
	lockoutMinutes := settings.DefaultSecurity.LockoutDuration
	if s.settings != nil {
		maxAttempts = s.settings.GetNumber(ctx, "security.maxLoginAttempts", maxAttempts)
		lockoutMinutes = s.settings.GetNumber(ctx, "security.lockoutDuration", lockoutMinutes)
	}
	if maxAttempts < 1 {
		maxAttempts = settings.DefaultSecurity.MaxLoginAttempts
	}
	if lockoutMinutes < 1 {
		lockoutMinutes = settings.DefaultSecurity.LockoutDuration
	}
	return maxAttempts, time.Duration(lockoutMinutes) * time.Minute
}

func (s *Service) isLoginLocked(ctx context.Context, loginKey string) bool {
	if s.rdb == nil || loginKey == "" {
		return false
	}
	exists, err := s.rdb.Exists(ctx, loginLockoutKeyPrefix+loginKey).Result()
	return err == nil && exists > 0
}

func (s *Service) recordFailedLogin(ctx context.Context, loginKey string) {
	if s.rdb == nil || loginKey == "" {
		return
	}
	maxAttempts, lockoutTTL := s.loginLockoutParams(ctx)
	failKey := loginFailuresKeyPrefix + loginKey
	lockKey := loginLockoutKeyPrefix + loginKey
	_, _ = recordLoginFailureScript.Run(ctx, s.rdb, []string{failKey, lockKey}, int64(lockoutTTL/time.Millisecond), maxAttempts).Result()
}

// ClearLoginLocks removes the lockouts of one user by ID, username and email.
func ClearLoginLocks(ctx context.Context, rdb *redis.Client, userID, username, email string) error {
	var keys []string
	for _, loginKey := range []string{
		"uid:" + userID,
		strings.ToLower(strings.TrimSpace(username)),
		strings.ToLower(strings.TrimSpace(email)),
	} {
		keys = append(keys, loginFailuresKeyPrefix+loginKey, loginLockoutKeyPrefix+loginKey)
	}
	return rdb.Del(ctx, keys...).Err()
}

func (s *Service) clearFailedLogins(ctx context.Context, loginKey string) {
	if s.rdb == nil || loginKey == "" {
		return
	}
	_ = s.rdb.Del(ctx, loginFailuresKeyPrefix+loginKey, loginLockoutKeyPrefix+loginKey).Err()
}

// LoginUser is the user payload inside LoginSuccess (optional fields are
// omitted like the TS `?? undefined` mapping).
type LoginUser struct {
	ID               string       `json:"id"`
	Username         string       `json:"username"`
	Email            string       `json:"email"`
	FirstName        *string      `json:"firstName,omitempty"`
	LastName         *string      `json:"lastName,omitempty"`
	AvatarURL        *string      `json:"avatarUrl,omitempty"`
	Role             string       `json:"role"`
	RoleDetails      *RoleDetails `json:"roleDetails,omitempty"`
	Permissions      []string     `json:"permissions"`
	TwoFactorEnabled bool         `json:"twoFactorEnabled"`
	IsActive         bool         `json:"isActive"`
	CreatedAt        string       `json:"createdAt"`
	UpdatedAt        string       `json:"updatedAt"`
}

// LoginSuccess mirrors the TS LoginSuccess payload.
type LoginSuccess struct {
	User             LoginUser `json:"user"`
	AccessToken      string    `json:"accessToken"`
	RefreshToken     string    `json:"refreshToken"`
	ExpiresAt        string    `json:"expiresAt"`
	RefreshExpiresAt string    `json:"refreshExpiresAt"`
}

// TwoFactorChallenge mirrors the TS TwoFactorChallenge payload.
// When global 2FA is enforced for a user who has not yet enrolled TOTP,
// RequiresTwoFactorSetup is true and SetupToken carries a short-lived token
// scoped exclusively to /api/2fa/setup and /api/2fa/verify.
type TwoFactorChallenge struct {
	RequiresTwoFactor      bool   `json:"requiresTwoFactor"`
	RequiresTwoFactorSetup bool   `json:"requiresTwoFactorSetup,omitempty"`
	TwoFactorToken         string `json:"twoFactorToken"`
	SetupToken             string `json:"setupToken,omitempty"`
}

// LoginResult is either a full login or a 2FA challenge.
type LoginResult struct {
	Success   *LoginSuccess
	Challenge *TwoFactorChallenge
}

// Generate2FAToken stores a pending login token in Redis (TTL 5 minutes).
func (s *Service) Generate2FAToken(ctx context.Context, userID string) (string, error) {
	if s.rdb == nil {
		return "", errors.New("2FA token store unavailable")
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	token := hex.EncodeToString(buf)
	if err := s.rdb.Set(ctx, pending2FAKeyPrefix+token, userID, pending2FATTL).Err(); err != nil {
		return "", err
	}
	return token, nil
}

// Validate2FAToken consumes a pending token (single use) and returns the
// user id, or "" when invalid/expired.
func (s *Service) Validate2FAToken(ctx context.Context, token string) string {
	if s.rdb == nil || token == "" {
		return ""
	}
	userID, err := s.rdb.GetDel(ctx, pending2FAKeyPrefix+token).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			s.log.Error("Failed to validate 2FA token", "error", err)
		}
		return ""
	}
	return userID
}

// is2FAEnforced ports is2FAEnforced (reads the raw setting row).
func (s *Service) is2FAEnforced(ctx context.Context) bool {
	setting, err := s.q.GetSetting(ctx, "security.twoFactorEnabled")
	if err != nil {
		return false
	}
	return setting.Value == "true"
}

func (s *Service) loginUserPayload(ctx context.Context, user db.User, role *rolePayload) (LoginUser, *common.ServiceError) {
	roleRef := ""
	if user.RoleID != nil {
		roleRef = *user.RoleID
	}
	permissions, err := s.roles.EffectivePermissions(ctx, roleRef, common.StringsFromJSON(user.Permissions))
	if err != nil {
		return LoginUser{}, common.Err("Login failed", "LOGIN_ERROR")
	}
	out := LoginUser{
		ID:               user.ID,
		Username:         user.Username,
		Email:            user.Email,
		FirstName:        user.FirstName,
		LastName:         user.LastName,
		AvatarURL:        user.AvatarUrl,
		Role:             role.slug,
		RoleDetails:      role.details,
		Permissions:      permissions,
		TwoFactorEnabled: user.TwoFactorEnabled,
		IsActive:         user.IsActive,
		CreatedAt:        common.ISO(user.CreatedAt),
		UpdatedAt:        common.ISO(user.UpdatedAt),
	}
	return out, nil
}

type rolePayload struct {
	slug    string
	details *RoleDetails
}

func (s *Service) resolveRolePayload(ctx context.Context, roleID *string) (*rolePayload, error) {
	role, err := s.roleForUser(ctx, roleID)
	if err != nil {
		return nil, err
	}
	out := &rolePayload{}
	if role != nil {
		out.slug = role.Slug
		out.details = roleDetailsFrom(role)
	}
	return out, nil
}

func (s *Service) runDummyPasswordCheck(password string) {
	if dummy := dummyBcryptHash(s.cfg.Security.BcryptRounds); len(dummy) > 0 {
		_ = bcrypt.CompareHashAndPassword(dummy, []byte(password))
	}
}

// Login ports login(): password check, 2FA challenge, session creation.
func (s *Service) Login(ctx context.Context, username, password, userAgent, ipAddress string, rememberMe bool) (*LoginResult, *common.ServiceError) {
	loginKey := strings.ToLower(strings.TrimSpace(username))
	if s.isLoginLocked(ctx, loginKey) {
		s.log.Warn("Login blocked: Account temporarily locked", "ip", ipAddress)
		return nil, common.Err("Too many failed login attempts. Please try again later.", "ACCOUNT_LOCKED")
	}

	user, err := s.q.GetUserWithRoleByLogin(ctx, username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.runDummyPasswordCheck(password)
			s.recordFailedLogin(ctx, loginKey)
			s.log.Warn("Login failed: User not found", "username", username, "ip", ipAddress)
			return nil, common.Err("Invalid credentials", "INVALID_CREDENTIALS")
		}
		s.log.Error("Login error", "error", err)
		return nil, common.Err("Login failed", "LOGIN_ERROR")
	}

	userLockKey := "uid:" + user.ID
	if s.isLoginLocked(ctx, userLockKey) {
		s.log.Warn("Login blocked: Account temporarily locked", "userId", user.ID, "ip", ipAddress)
		return nil, common.Err("Too many failed login attempts. Please try again later.", "ACCOUNT_LOCKED")
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		s.recordFailedLogin(ctx, loginKey)
		s.recordFailedLogin(ctx, userLockKey)
		s.log.Warn("Login failed: Invalid password", "username", user.Username, "ip", ipAddress)
		return nil, common.Err("Invalid credentials", "INVALID_CREDENTIALS")
	}

	if !user.IsActive {
		s.log.Warn("Login failed: Account disabled", "username", user.Username, "ip", ipAddress)
		return nil, common.Err(errMsgAccountDisabled, errCodeAccountDisabled)
	}

	if user.TwoFactorEnabled {
		token, err := s.Generate2FAToken(ctx, user.ID)
		if err != nil {
			s.log.Error("Login error", "error", err)
			return nil, common.Err("Login failed", "LOGIN_ERROR")
		}
		s.log.Info("Login requires 2FA", "userId", user.ID, "username", user.Username)
		return &LoginResult{Challenge: &TwoFactorChallenge{RequiresTwoFactor: true, TwoFactorToken: token}}, nil
	}

	if s.is2FAEnforced(ctx) {
		setupToken, err := auth.SignTwoFactorSetupToken(s.cfg.JWT.Secret, auth.Claims{
			UserID:      user.ID,
			Username:    user.Username,
			AuthVersion: auth.UserAuthVersion(ctx, s.rdb, user.ID),
		}, setup2FATTL)
		if err != nil {
			s.log.Error("Login error", "error", err)
			return nil, common.Err("Login failed", "LOGIN_ERROR")
		}
		s.log.Info("Login requires 2FA enrollment", "userId", user.ID, "username", user.Username)
		return &LoginResult{Challenge: &TwoFactorChallenge{
			RequiresTwoFactor:      true,
			RequiresTwoFactorSetup: true,
			SetupToken:             setupToken,
		}}, nil
	}

	s.clearFailedLogins(ctx, loginKey)
	success, svcErr := s.completeLogin(ctx, user.ID, userAgent, ipAddress, rememberMe)
	if svcErr != nil {
		return nil, svcErr
	}
	s.log.Info("User logged in successfully", "userId", user.ID, "username", user.Username, "ip", ipAddress)
	return &LoginResult{Success: success}, nil
}

// CompleteLogin creates a full authenticated session for userID (used after
// completing mandatory 2FA enrollment).
func (s *Service) CompleteLogin(ctx context.Context, userID, userAgent, ipAddress string, rememberMe bool) (*LoginSuccess, *common.ServiceError) {
	return s.completeLogin(ctx, userID, userAgent, ipAddress, rememberMe)
}

// completeLogin creates the session and assembles the LoginSuccess payload.
func (s *Service) completeLogin(ctx context.Context, userID, userAgent, ipAddress string, rememberMe bool) (*LoginSuccess, *common.ServiceError) {
	session, svcErr := s.CreateSession(ctx, userID, userAgent, ipAddress, rememberMe)
	if svcErr != nil {
		return nil, svcErr
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		s.log.Error("Login error", "error", err)
		return nil, common.Err("Login failed", "LOGIN_ERROR")
	}
	s.clearFailedLogins(ctx, "uid:"+user.ID)
	s.clearFailedLogins(ctx, strings.ToLower(strings.TrimSpace(user.Username)))
	s.clearFailedLogins(ctx, strings.ToLower(strings.TrimSpace(user.Email)))
	role, err := s.resolveRolePayload(ctx, user.RoleID)
	if err != nil {
		s.log.Error("Login error", "error", err)
		return nil, common.Err("Login failed", "LOGIN_ERROR")
	}
	payload, svcErr := s.loginUserPayload(ctx, user, role)
	if svcErr != nil {
		return nil, svcErr
	}

	lifetime := s.accessTokenLifetime
	if lifetime <= 0 {
		lifetime = 15 * time.Minute
	}
	return &LoginSuccess{
		User:             payload,
		AccessToken:      session.AccessToken,
		RefreshToken:     session.RefreshToken,
		ExpiresAt:        common.ISO(time.Now().Add(lifetime)),
		RefreshExpiresAt: common.ISO(session.RefreshTokenExpiry),
	}, nil
}

// verifyTOTPWithStep checks a code against the decrypted secret (window 0,
// like the TS otplib default) and returns the validated 30-second RFC 6238
// timestep.
func verifyTOTPWithStep(code, secret string) (bool, int64) {
	now := time.Now().UTC()
	ok, err := totp.ValidateCustom(code, secret, now, totp.ValidateOpts{
		Period:    30,
		Skew:      0,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil || !ok {
		return false, 0
	}
	return true, auth.TOTPStep(now)
}

// ConsumeBackupCode atomically verifies and consumes a single-use 2FA backup
// code. When a PostgreSQL pool is available in non-test environments (or an
// explicit tx beginner is supplied), the user row is locked with
// SELECT ... FOR UPDATE inside a transaction; in all modes, a per-user mutex
// serializes concurrent in-process attempts to prevent TOCTOU reuse.
func (s *Service) ConsumeBackupCode(ctx context.Context, userID string, fallbackCodes []byte, normalizedCode string) (bool, error) {
	if userID == "" || normalizedCode == "" {
		return false, nil
	}
	mu := userBackupCodeMutex(userID)
	mu.Lock()
	defer mu.Unlock()

	if txBeginner := s.backupCodeTxBeginner(); txBeginner != nil {
		return consumeBackupCodeTx(ctx, txBeginner, s.q, userID, normalizedCode)
	}

	rawCodes := fallbackCodes
	if s.q != nil {
		if freshUser, err := s.q.GetUserByID(ctx, userID); err == nil && freshUser.TwoFactorBackupCodes != nil {
			rawCodes = freshUser.TwoFactorBackupCodes
		}
	}
	if rawCodes == nil {
		return false, nil
	}
	remaining, matched := matchAndRemoveBackupCode(common.StringsFromJSON(rawCodes), normalizedCode)
	if !matched {
		return false, nil
	}
	if err := s.q.UpdateTwoFactorBackupCodes(ctx, db.UpdateTwoFactorBackupCodesParams{
		ID:                   userID,
		TwoFactorBackupCodes: common.StringsToJSON(remaining),
	}); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) backupCodeTxBeginner() BackupCodeTxBeginner {
	if s.backupTx != nil {
		return s.backupTx
	}
	if s.pool != nil && (s.cfg == nil || s.cfg.Server.Env != config.EnvTest) {
		return s.pool
	}
	return nil
}

func consumeBackupCodeTx(ctx context.Context, beginner BackupCodeTxBeginner, q *db.Queries, userID, normalizedCode string) (bool, error) {
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rawCodes []byte
	if err := tx.QueryRow(ctx, `SELECT two_factor_backup_codes FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&rawCodes); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if rawCodes == nil {
		return false, nil
	}
	remaining, matched := matchAndRemoveBackupCode(common.StringsFromJSON(rawCodes), normalizedCode)
	if !matched {
		return false, nil
	}
	if err := q.WithTx(tx).UpdateTwoFactorBackupCodes(ctx, db.UpdateTwoFactorBackupCodesParams{
		ID:                   userID,
		TwoFactorBackupCodes: common.StringsToJSON(remaining),
	}); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func matchAndRemoveBackupCode(backupCodes []string, normalizedCode string) ([]string, bool) {
	for i, hashed := range backupCodes {
		if bcrypt.CompareHashAndPassword([]byte(hashed), []byte(normalizedCode)) != nil {
			continue
		}
		remaining := make([]string, 0, len(backupCodes)-1)
		remaining = append(remaining, backupCodes[:i]...)
		remaining = append(remaining, backupCodes[i+1:]...)
		return remaining, true
	}
	return nil, false
}

// checkBackupCode compares the normalized code against hashed backup codes;
// on match the code is consumed atomically.
func (s *Service) checkBackupCode(ctx context.Context, user db.User, normalizedCode string) bool {
	matched, err := s.ConsumeBackupCode(ctx, user.ID, user.TwoFactorBackupCodes, normalizedCode)
	if err != nil {
		s.log.Error("Failed to consume backup code", "error", err)
		return false
	}
	return matched
}

// Verify2FA ports verify2FA: consumes a pending token, checks TOTP (rejecting
// same-window replays) then backup codes, and creates the session.
func (s *Service) Verify2FA(ctx context.Context, token, code, userAgent, ipAddress string, rememberMe bool) (*LoginSuccess, *common.ServiceError) {
	userID := s.Validate2FAToken(ctx, token)
	if userID == "" {
		return nil, common.Err("Invalid or expired 2FA token", "INVALID_2FA_TOKEN")
	}
	userLockKey := "uid:" + userID
	if s.isLoginLocked(ctx, userLockKey) {
		s.log.Warn("2FA verification blocked: Account temporarily locked", "userId", userID, "ip", ipAddress)
		return nil, common.Err("Too many failed login attempts. Please try again later.", "ACCOUNT_LOCKED")
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil || user.TwoFactorSecret == nil {
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			s.log.Error("2FA verification error", "error", err)
			return nil, common.Err("2FA verification failed", "2FA_ERROR")
		}
		return nil, common.Err("2FA not configured", "2FA_NOT_CONFIGURED")
	}
	if !user.IsActive {
		s.InvalidateUserAuth(ctx, user.ID)
		return nil, common.Err(errMsgAccountDisabled, errCodeAccountDisabled)
	}

	secret, err := s.cipher.Decrypt(*user.TwoFactorSecret)
	if err != nil {
		s.log.Error("2FA verification error", "error", err)
		return nil, common.Err("2FA verification failed", "2FA_ERROR")
	}

	normalizedCode := strings.ToUpper(strings.ReplaceAll(code, "-", ""))
	totpOK, totpStep := verifyTOTPWithStep(normalizedCode, secret)
	isValid := totpOK && auth.ClaimTOTPStep(ctx, s.rdb, user.ID, totpStep)

	if !isValid && s.checkBackupCode(ctx, user, normalizedCode) {
		isValid = true
		s.log.Info("Backup code used during login", "userId", userID, "username", user.Username, "ip", ipAddress)
	}

	if !isValid {
		s.recordFailedLogin(ctx, userLockKey)
		s.log.Warn("2FA verification failed", "userId", userID, "ip", ipAddress)
		return nil, common.Err("Invalid 2FA code", "INVALID_2FA_CODE")
	}

	success, svcErr := s.completeLogin(ctx, userID, userAgent, ipAddress, rememberMe)
	if svcErr != nil {
		return nil, svcErr
	}
	s.log.Info("2FA verification successful", "userId", userID, "username", user.Username, "ip", ipAddress)
	return success, nil
}
