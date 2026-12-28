package routes

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"
	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// generateBackupCodes ports generateBackupCodes: XXXX-XXXX hex codes.
func generateBackupCodes(count int) []string {
	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		buf := make([]byte, 4)
		_, _ = rand.Read(buf)
		code := strings.ToUpper(hex.EncodeToString(buf))
		codes = append(codes, code[:4]+"-"+code[4:])
	}
	return codes
}

// hashBackupCodes ports hashBackupCodes (bcrypt over the dash-less code).
func hashBackupCodes(codes []string) ([]string, error) {
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		hashed, err := bcrypt.GenerateFromPassword([]byte(strings.Replace(code, "-", "", 1)), 10)
		if err != nil {
			return nil, err
		}
		out = append(out, string(hashed))
	}
	return out, nil
}

func (d *Deps) is2FAEnforced(r *http.Request) bool {
	setting, err := d.q().GetSetting(r.Context(), "security.twoFactorEnabled")
	if err != nil {
		return false
	}
	return setting.Value == "true"
}

// verifyTOTPCode checks a 6-digit code (window 0, like the TS otplib default)
// and returns the validated 30-second RFC 6238 timestep.
func verifyTOTPCode(code, secret string) (bool, int64) {
	now := time.Now().UTC()
	ok, err := totp.ValidateCustom(code, secret, now, totp.ValidateOpts{
		Period: 30,
		Skew:   0,
		Digits: 6,
	})
	if err != nil || !ok {
		return false, 0
	}
	return true, auth.TOTPStep(now)
}

func (d *Deps) loadTwoFactorUser(w http.ResponseWriter, r *http.Request, userID, errCode, errMsg string) (db.User, bool) {
	user, err := d.q().GetUserByID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			respond.NotFound(w, "User")
			return db.User{}, false
		}
		respond.Error(w, http.StatusInternalServerError, errCode, errMsg)
		return db.User{}, false
	}
	return user, true
}

func (d *Deps) loadEnabledTwoFactorUser(w http.ResponseWriter, r *http.Request, userID, notEnabledCode, notEnabledMsg, errCode, errMsg string) (db.User, bool) {
	user, err := d.q().GetUserByID(r.Context(), userID)
	if err != nil || !user.TwoFactorEnabled || user.TwoFactorSecret == nil {
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			respond.Error(w, http.StatusInternalServerError, errCode, errMsg)
			return db.User{}, false
		}
		respond.Error(w, http.StatusBadRequest, notEnabledCode, notEnabledMsg)
		return db.User{}, false
	}
	return user, true
}

func (d *Deps) decryptAndVerifyTOTP(w http.ResponseWriter, r *http.Request, userID, secretCiphertext, code, errCode, errMsg string) bool {
	secret, err := d.Cipher.Decrypt(secretCiphertext)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, errCode, errMsg)
		return false
	}
	valid, step := verifyTOTPCode(code, secret)
	if !valid || !auth.ClaimTOTPStep(r.Context(), d.Redis, userID, step) {
		respond.Error(w, http.StatusBadRequest, "INVALID_CODE", "Invalid verification code")
		return false
	}
	return true
}

func decodeTwoFactorCodeBody(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		Code string `json:"code"`
	}
	if !decodeJSON(w, r, &body) {
		return "", false
	}
	if len(body.Code) < 6 || len(body.Code) > 8 {
		validationFailed(w)
		return "", false
	}
	return body.Code, true
}

func (d *Deps) handleTwoFactorStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := d.loadTwoFactorUser(w, r, principal(r).UserID, "2FA_STATUS_ERROR", "Failed to get 2FA status")
	if !ok {
		return
	}
	respond.Success(w, map[string]any{
		"enabled":    user.TwoFactorEnabled,
		"verifiedAt": common.ISOPtr(user.TwoFactorVerifiedAt),
		"enforced":   d.is2FAEnforced(r),
	})
}

func (d *Deps) handleTwoFactorSetup(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := d.loadTwoFactorUser(w, r, principal(r).UserID, "2FA_SETUP_ERROR", "Failed to setup 2FA")
		if !ok {
			return
		}
		if user.TwoFactorEnabled {
			respond.Error(w, http.StatusBadRequest, "2FA_ALREADY_ENABLED", "2FA is already enabled")
			return
		}
		key, err := totp.Generate(totp.GenerateOpts{
			Issuer:      settings.ProductNameShort,
			AccountName: user.Email,
		})
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_SETUP_ERROR", "Failed to setup 2FA")
			return
		}
		secret := key.Secret()
		png, err := qrcode.Encode(key.URL(), qrcode.Medium, 256)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_SETUP_ERROR", "Failed to setup 2FA")
			return
		}
		backupCodes := generateBackupCodes(10)
		hashedCodes, err := hashBackupCodes(backupCodes)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_SETUP_ERROR", "Failed to setup 2FA")
			return
		}
		encryptedSecret, err := d.Cipher.Encrypt(secret)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_SETUP_ERROR", "Failed to setup 2FA")
			return
		}
		if err := d.q().SetTwoFactorPending(r.Context(), db.SetTwoFactorPendingParams{
			ID:                   user.ID,
			TwoFactorSecret:      &encryptedSecret,
			TwoFactorBackupCodes: common.StringsToJSON(hashedCodes),
		}); err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_SETUP_ERROR", "Failed to setup 2FA")
			return
		}
		log.Info(fmt.Sprintf("2FA setup initiated for user %s", user.Username))
		respond.Success(w, map[string]any{
			"secret":      secret,
			"qrCodeUrl":   "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
			"backupCodes": backupCodes,
		})
	}
}

func (d *Deps) handleTwoFactorVerify(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code, ok := decodeTwoFactorCodeBody(w, r)
		if !ok {
			return
		}
		user, ok := d.loadTwoFactorUser(w, r, principal(r).UserID, "2FA_VERIFY_ERROR", "Failed to verify 2FA code")
		if !ok {
			return
		}
		if user.TwoFactorSecret == nil {
			respond.Error(w, http.StatusBadRequest, "2FA_NOT_SETUP", "Please initiate 2FA setup first")
			return
		}
		if !d.decryptAndVerifyTOTP(w, r, user.ID, *user.TwoFactorSecret, code, "2FA_VERIFY_ERROR", "Failed to verify 2FA code") {
			return
		}
		if err := d.q().EnableTwoFactor(r.Context(), user.ID); err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_VERIFY_ERROR", "Failed to verify 2FA code")
			return
		}
		log.Info(fmt.Sprintf("2FA enabled for user %s", user.Username))
		p := principal(r)
		if p != nil && p.Method == auth.MethodTwoFactorSetup {
			if p.TokenID != "" {
				_ = auth.RevokeJWTByJTI(r.Context(), d.Redis, p.TokenID, p.TokenExpiresAt)
			}
			if d.Users != nil {
				full, svcErr := d.Users.CompleteLogin(r.Context(), user.ID, r.UserAgent(), auth.ClientIP(r), false)
				if svcErr != nil {
					respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
					return
				}
				d.setRefreshCookie(w, r, full.RefreshToken, full.RefreshExpiresAt, false)
				recoveryKey := d.maybeInitSecrets(full.User.Role)
				out := loginSuccessBody{LoginSuccess: *full, RecoveryKey: recoveryKey}
				out.RefreshToken = ""
				respond.Success(w, out)
				return
			}
		}
		respond.OK(w, "2FA has been enabled successfully")
	}
}

func (d *Deps) handleTwoFactorDisable(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Password string `json:"password"`
			Code     string `json:"code"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Password == "" || len(body.Code) < 6 || len(body.Code) > 8 {
			validationFailed(w)
			return
		}
		user, ok := d.loadTwoFactorUser(w, r, principal(r).UserID, "2FA_DISABLE_ERROR", "Failed to disable 2FA")
		if !ok {
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(body.Password)) != nil {
			respond.Error(w, http.StatusBadRequest, "INVALID_PASSWORD", "Invalid password")
			return
		}
		if !user.TwoFactorEnabled || user.TwoFactorSecret == nil {
			respond.Error(w, http.StatusBadRequest, "2FA_NOT_ENABLED", "2FA is not enabled")
			return
		}
		if d.is2FAEnforced(r) {
			respond.Forbidden(w, "2FA is enforced by administrator and cannot be disabled")
			return
		}
		if !d.decryptAndVerifyTOTP(w, r, user.ID, *user.TwoFactorSecret, body.Code, "2FA_DISABLE_ERROR", "Failed to disable 2FA") {
			return
		}
		if err := d.q().DisableTwoFactor(r.Context(), user.ID); err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_DISABLE_ERROR", "Failed to disable 2FA")
			return
		}
		if d.Users != nil {
			d.Users.InvalidateUserAuth(r.Context(), user.ID)
		}
		log.Info(fmt.Sprintf("2FA disabled for user %s", user.Username))
		respond.OK(w, "2FA has been disabled")
	}
}

func (d *Deps) handleTwoFactorRegenerateBackup(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code, ok := decodeTwoFactorCodeBody(w, r)
		if !ok {
			return
		}
		user, ok := d.loadEnabledTwoFactorUser(w, r, principal(r).UserID, "2FA_NOT_ENABLED", "2FA is not enabled", "BACKUP_REGEN_ERROR", "Failed to regenerate backup codes")
		if !ok {
			return
		}
		if !d.decryptAndVerifyTOTP(w, r, user.ID, *user.TwoFactorSecret, code, "BACKUP_REGEN_ERROR", "Failed to regenerate backup codes") {
			return
		}
		backupCodes := generateBackupCodes(10)
		hashedCodes, err := hashBackupCodes(backupCodes)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_REGEN_ERROR", "Failed to regenerate backup codes")
			return
		}
		if err := d.q().UpdateTwoFactorBackupCodes(r.Context(), db.UpdateTwoFactorBackupCodesParams{
			ID:                   user.ID,
			TwoFactorBackupCodes: common.StringsToJSON(hashedCodes),
		}); err != nil {
			respond.Error(w, http.StatusInternalServerError, "BACKUP_REGEN_ERROR", "Failed to regenerate backup codes")
			return
		}
		log.Info(fmt.Sprintf("2FA backup codes regenerated for user %s", user.Username))
		respond.Success(w, map[string]any{"backupCodes": backupCodes})
	}
}

func (d *Deps) handleTwoFactorValidate(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Code           string `json:"code"`
			TwoFactorToken string `json:"twoFactorToken"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if len(body.Code) < 6 || len(body.Code) > 10 || body.TwoFactorToken == "" {
			validationFailed(w)
			return
		}
		userID := d.Users.Validate2FAToken(r.Context(), body.TwoFactorToken)
		if userID == "" {
			respond.Error(w, http.StatusUnauthorized, "INVALID_2FA_TOKEN", "Invalid or expired 2FA challenge token")
			return
		}
		user, ok := d.loadEnabledTwoFactorUser(w, r, userID, "INVALID_REQUEST", "Invalid request", "2FA_VALIDATE_ERROR", "Failed to validate code")
		if !ok {
			return
		}
		secret, err := d.Cipher.Decrypt(*user.TwoFactorSecret)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "2FA_VALIDATE_ERROR", "Failed to validate code")
			return
		}
		strippedCode := strings.Replace(body.Code, "-", "", 1)
		totpOK, totpStep := verifyTOTPCode(strippedCode, secret)
		isValid := totpOK && auth.ClaimTOTPStep(r.Context(), d.Redis, user.ID, totpStep)
		if !isValid && user.TwoFactorBackupCodes != nil {
			matched, dbErr := d.consumeTwoFactorBackupCode(r, user, strings.ToUpper(strippedCode), log)
			if dbErr != nil {
				respond.Error(w, http.StatusInternalServerError, "2FA_VALIDATE_ERROR", "Failed to validate code")
				return
			}
			isValid = matched
		}
		if !isValid {
			respond.Error(w, http.StatusBadRequest, "INVALID_CODE", "Invalid verification code")
			return
		}
		respond.Success(w, map[string]any{"valid": true})
	}
}

func (d *Deps) consumeTwoFactorBackupCode(r *http.Request, user db.User, normalizedCode string, log *slog.Logger) (bool, error) {
	if d.Users != nil {
		matched, err := d.Users.ConsumeBackupCode(r.Context(), user.ID, user.TwoFactorBackupCodes, normalizedCode)
		if err != nil {
			return false, err
		}
		if matched {
			log.Info(fmt.Sprintf("Backup code used for user %s", user.Username))
		}
		return matched, nil
	}
	backupCodes := common.StringsFromJSON(user.TwoFactorBackupCodes)
	for i, hashed := range backupCodes {
		if bcrypt.CompareHashAndPassword([]byte(hashed), []byte(normalizedCode)) != nil {
			continue
		}
		remaining := append(append([]string{}, backupCodes[:i]...), backupCodes[i+1:]...)
		if err := d.q().UpdateTwoFactorBackupCodes(r.Context(), db.UpdateTwoFactorBackupCodesParams{
			ID:                   user.ID,
			TwoFactorBackupCodes: common.StringsToJSON(remaining),
		}); err != nil {
			return false, err
		}
		log.Info(fmt.Sprintf("Backup code used for user %s", user.Username))
		return true, nil
	}
	return false, nil
}

// RegisterTwoFactor mounts /api/2fa (ports routes/two-factor.ts).
func (d *Deps) RegisterTwoFactor(r chi.Router) {
	log := applog.With("api")
	d.Auth.AttachRedis(d.Redis)

	r.Route("/2fa", func(r chi.Router) {
		r.With(d.Auth.Authenticate, d.Auth.RequireInteractiveSession).Get("/status", d.handleTwoFactorStatus)
		r.With(d.withAuthRateLimit(), d.Auth.AuthenticateTwoFactorEnrollment).Post("/setup", d.handleTwoFactorSetup(log))
		r.With(d.withAuthRateLimit(), d.Auth.AuthenticateTwoFactorEnrollment).Post("/verify", d.handleTwoFactorVerify(log))
		r.With(d.withAuthRateLimit(), d.Auth.Authenticate, d.Auth.RequireInteractiveSession).Post("/disable", d.handleTwoFactorDisable(log))
		r.With(d.withAuthRateLimit(), d.Auth.Authenticate, d.Auth.RequireInteractiveSession).Post("/regenerate-backup", d.handleTwoFactorRegenerateBackup(log))
		r.With(d.withAuthRateLimit()).Post("/validate", d.handleTwoFactorValidate(log))
	})
}
