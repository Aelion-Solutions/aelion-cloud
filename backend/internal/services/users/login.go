package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	// pending2FAKeyPrefix stores pending 2FA login tokens in Redis with TTL
	// (debt fix: the TS backend kept these in an in-process Map).
	pending2FAKeyPrefix = "2fa:pending:"
	pending2FATTL       = 5 * time.Minute
)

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
type TwoFactorChallenge struct {
	RequiresTwoFactor bool   `json:"requiresTwoFactor"`
	TwoFactorToken    string `json:"twoFactorToken"`
}

// LoginResult is either a full login or a 2FA challenge.
type LoginResult struct {
	Success   *LoginSuccess
	Challenge *TwoFactorChallenge
}

// Generate2FAToken stores a pending login token in Redis (TTL 5 minutes).
func (s *Service) Generate2FAToken(ctx context.Context, userID string) (string, error) {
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
	permissions, err := s.roles.EffectivePermissions(ctx, roleRef, []string{})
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

// Login ports login(): password check, 2FA challenge, session creation.
func (s *Service) Login(ctx context.Context, username, password, userAgent, ipAddress string, rememberMe bool) (*LoginResult, *common.ServiceError) {
	user, err := s.q.GetUserWithRoleByLogin(ctx, username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.log.Warn("Login failed: User not found", "username", username, "ip", ipAddress)
			return nil, common.Err("Invalid credentials", "INVALID_CREDENTIALS")
		}
		s.log.Error("Login error", "error", err)
		return nil, common.Err("Login failed", "LOGIN_ERROR")
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		s.log.Warn("Login failed: Invalid password", "username", user.Username, "ip", ipAddress)
		return nil, common.Err("Invalid credentials", "INVALID_CREDENTIALS")
	}

	if !user.IsActive {
		s.log.Warn("Login failed: Account disabled", "username", user.Username, "ip", ipAddress)
		return nil, common.Err("Account is disabled", "ACCOUNT_DISABLED")
	}

	if user.TwoFactorEnabled || s.is2FAEnforced(ctx) {
		token, err := s.Generate2FAToken(ctx, user.ID)
		if err != nil {
			s.log.Error("Login error", "error", err)
			return nil, common.Err("Login failed", "LOGIN_ERROR")
		}
		s.log.Info("Login requires 2FA", "userId", user.ID, "username", user.Username)
		return &LoginResult{Challenge: &TwoFactorChallenge{RequiresTwoFactor: true, TwoFactorToken: token}}, nil
	}

	success, svcErr := s.completeLogin(ctx, user.ID, userAgent, ipAddress, rememberMe)
	if svcErr != nil {
		return nil, svcErr
	}
	s.log.Info("User logged in successfully", "userId", user.ID, "username", user.Username, "ip", ipAddress)
	return &LoginResult{Success: success}, nil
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
	role, err := s.resolveRolePayload(ctx, user.RoleID)
	if err != nil {
		s.log.Error("Login error", "error", err)
		return nil, common.Err("Login failed", "LOGIN_ERROR")
	}
	payload, svcErr := s.loginUserPayload(ctx, user, role)
	if svcErr != nil {
		return nil, svcErr
	}

	return &LoginSuccess{
		User:             payload,
		AccessToken:      session.AccessToken,
		RefreshToken:     session.RefreshToken,
		ExpiresAt:        common.ISO(time.Now().Add(15 * time.Minute)),
		RefreshExpiresAt: common.ISO(session.RefreshTokenExpiry),
	}, nil
}

// verifyTOTP checks a code against the decrypted secret (window 0, like the
// TS otplib default).
func verifyTOTP(code, secret string) bool {
	ok, err := totp.ValidateCustom(code, secret, time.Now(), totp.ValidateOpts{
		Period:    30,
		Skew:      0,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && ok
}

// checkBackupCode compares the normalized code against hashed backup codes;
// on match the code is consumed (removed and persisted).
func (s *Service) checkBackupCode(ctx context.Context, user db.User, normalizedCode string) bool {
	if user.TwoFactorBackupCodes == nil {
		return false
	}
	backupCodes := common.StringsFromJSON(user.TwoFactorBackupCodes)
	for i, hashed := range backupCodes {
		if bcrypt.CompareHashAndPassword([]byte(hashed), []byte(normalizedCode)) != nil {
			continue
		}
		remaining := append(append([]string{}, backupCodes[:i]...), backupCodes[i+1:]...)
		if err := s.q.UpdateTwoFactorBackupCodes(ctx, db.UpdateTwoFactorBackupCodesParams{
			ID:                   user.ID,
			TwoFactorBackupCodes: common.StringsToJSON(remaining),
		}); err != nil {
			s.log.Error("Failed to consume backup code", "error", err)
			return false
		}
		return true
	}
	return false
}

// Verify2FA ports verify2FA: consumes a pending token, checks TOTP then
// backup codes, and creates the session.
func (s *Service) Verify2FA(ctx context.Context, token, code, userAgent, ipAddress string, rememberMe bool) (*LoginSuccess, *common.ServiceError) {
	userID := s.Validate2FAToken(ctx, token)
	if userID == "" {
		return nil, common.Err("Invalid or expired 2FA token", "INVALID_2FA_TOKEN")
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil || user.TwoFactorSecret == nil {
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			s.log.Error("2FA verification error", "error", err)
			return nil, common.Err("2FA verification failed", "2FA_ERROR")
		}
		return nil, common.Err("2FA not configured", "2FA_NOT_CONFIGURED")
	}

	secret, err := s.cipher.Decrypt(*user.TwoFactorSecret)
	if err != nil {
		s.log.Error("2FA verification error", "error", err)
		return nil, common.Err("2FA verification failed", "2FA_ERROR")
	}

	normalizedCode := strings.ToUpper(strings.ReplaceAll(code, "-", ""))
	isValid := verifyTOTP(normalizedCode, secret)

	if !isValid && s.checkBackupCode(ctx, user, normalizedCode) {
		isValid = true
		s.log.Info("Backup code used during login", "userId", userID, "username", user.Username, "ip", ipAddress)
	}

	if !isValid {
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
