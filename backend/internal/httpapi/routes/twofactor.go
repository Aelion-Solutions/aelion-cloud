package routes

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"
	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/crypto/bcrypt"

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

// verifyTOTPCode checks a 6-digit code (window 0, like the TS otplib default).
func verifyTOTPCode(code, secret string) bool {
	ok, err := totp.ValidateCustom(code, secret, time.Now(), totp.ValidateOpts{
		Period: 30,
		Skew:   0,
		Digits: 6,
	})
	return err == nil && ok
}

// RegisterTwoFactor mounts /api/2fa (ports routes/two-factor.ts).
func (d *Deps) RegisterTwoFactor(r chi.Router) {
	log := applog.With("api")

	r.Route("/2fa", func(r chi.Router) {
		// GET /api/2fa/status
		r.With(d.Auth.Authenticate).Get("/status", func(w http.ResponseWriter, r *http.Request) {
			user, err := d.q().GetUserByID(r.Context(), principal(r).UserID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.NotFound(w, "User")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "2FA_STATUS_ERROR", "Failed to get 2FA status")
				return
			}
			respond.Success(w, map[string]any{
				"enabled":    user.TwoFactorEnabled,
				"verifiedAt": common.ISOPtr(user.TwoFactorVerifiedAt),
				"enforced":   d.is2FAEnforced(r),
			})
		})

		// POST /api/2fa/setup
		r.With(d.Auth.Authenticate).Post("/setup", func(w http.ResponseWriter, r *http.Request) {
			user, err := d.q().GetUserByID(r.Context(), principal(r).UserID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.NotFound(w, "User")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "2FA_SETUP_ERROR", "Failed to setup 2FA")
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
			qrCodeURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)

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
				"qrCodeUrl":   qrCodeURL,
				"backupCodes": backupCodes,
			})
		})

		// POST /api/2fa/verify
		r.With(d.Auth.Authenticate).Post("/verify", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Code string `json:"code"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if len(body.Code) < 6 || len(body.Code) > 8 {
				validationFailed(w)
				return
			}

			user, err := d.q().GetUserByID(r.Context(), principal(r).UserID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.NotFound(w, "User")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "2FA_VERIFY_ERROR", "Failed to verify 2FA code")
				return
			}
			if user.TwoFactorSecret == nil {
				respond.Error(w, http.StatusBadRequest, "2FA_NOT_SETUP", "Please initiate 2FA setup first")
				return
			}

			secret, err := d.Cipher.Decrypt(*user.TwoFactorSecret)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "2FA_VERIFY_ERROR", "Failed to verify 2FA code")
				return
			}
			if !verifyTOTPCode(body.Code, secret) {
				respond.Error(w, http.StatusBadRequest, "INVALID_CODE", "Invalid verification code")
				return
			}

			if err := d.q().EnableTwoFactor(r.Context(), user.ID); err != nil {
				respond.Error(w, http.StatusInternalServerError, "2FA_VERIFY_ERROR", "Failed to verify 2FA code")
				return
			}
			log.Info(fmt.Sprintf("2FA enabled for user %s", user.Username))
			respond.OK(w, "2FA has been enabled successfully")
		})

		// POST /api/2fa/disable
		r.With(d.Auth.Authenticate).Post("/disable", func(w http.ResponseWriter, r *http.Request) {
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

			user, err := d.q().GetUserByID(r.Context(), principal(r).UserID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.NotFound(w, "User")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "2FA_DISABLE_ERROR", "Failed to disable 2FA")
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

			secret, err := d.Cipher.Decrypt(*user.TwoFactorSecret)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "2FA_DISABLE_ERROR", "Failed to disable 2FA")
				return
			}
			if !verifyTOTPCode(body.Code, secret) {
				respond.Error(w, http.StatusBadRequest, "INVALID_CODE", "Invalid verification code")
				return
			}

			if err := d.q().DisableTwoFactor(r.Context(), user.ID); err != nil {
				respond.Error(w, http.StatusInternalServerError, "2FA_DISABLE_ERROR", "Failed to disable 2FA")
				return
			}
			log.Info(fmt.Sprintf("2FA disabled for user %s", user.Username))
			respond.OK(w, "2FA has been disabled")
		})

		// POST /api/2fa/regenerate-backup
		r.With(d.Auth.Authenticate).Post("/regenerate-backup", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Code string `json:"code"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if len(body.Code) < 6 || len(body.Code) > 8 {
				validationFailed(w)
				return
			}

			user, err := d.q().GetUserByID(r.Context(), principal(r).UserID)
			if err != nil || !user.TwoFactorEnabled || user.TwoFactorSecret == nil {
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					respond.Error(w, http.StatusInternalServerError, "BACKUP_REGEN_ERROR", "Failed to regenerate backup codes")
					return
				}
				respond.Error(w, http.StatusBadRequest, "2FA_NOT_ENABLED", "2FA is not enabled")
				return
			}

			secret, err := d.Cipher.Decrypt(*user.TwoFactorSecret)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "BACKUP_REGEN_ERROR", "Failed to regenerate backup codes")
				return
			}
			if !verifyTOTPCode(body.Code, secret) {
				respond.Error(w, http.StatusBadRequest, "INVALID_CODE", "Invalid verification code")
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
		})

		// POST /api/2fa/validate (unauthenticated challenge validation)
		r.With(d.RateLimit.Auth()).Post("/validate", func(w http.ResponseWriter, r *http.Request) {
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

			user, err := d.q().GetUserByID(r.Context(), userID)
			if err != nil || !user.TwoFactorEnabled || user.TwoFactorSecret == nil {
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					respond.Error(w, http.StatusInternalServerError, "2FA_VALIDATE_ERROR", "Failed to validate code")
					return
				}
				respond.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request")
				return
			}

			secret, err := d.Cipher.Decrypt(*user.TwoFactorSecret)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "2FA_VALIDATE_ERROR", "Failed to validate code")
				return
			}

			strippedCode := strings.Replace(body.Code, "-", "", 1)
			isValid := verifyTOTPCode(strippedCode, secret)

			if !isValid && user.TwoFactorBackupCodes != nil {
				normalizedCode := strings.ToUpper(strippedCode)
				backupCodes := common.StringsFromJSON(user.TwoFactorBackupCodes)
				for i, hashed := range backupCodes {
					if bcrypt.CompareHashAndPassword([]byte(hashed), []byte(normalizedCode)) != nil {
						continue
					}
					isValid = true
					remaining := append(append([]string{}, backupCodes[:i]...), backupCodes[i+1:]...)
					if err := d.q().UpdateTwoFactorBackupCodes(r.Context(), db.UpdateTwoFactorBackupCodesParams{
						ID:                   user.ID,
						TwoFactorBackupCodes: common.StringsToJSON(remaining),
					}); err != nil {
						respond.Error(w, http.StatusInternalServerError, "2FA_VALIDATE_ERROR", "Failed to validate code")
						return
					}
					log.Info(fmt.Sprintf("Backup code used for user %s", user.Username))
					break
				}
			}

			if !isValid {
				respond.Error(w, http.StatusBadRequest, "INVALID_CODE", "Invalid verification code")
				return
			}
			respond.Success(w, map[string]any{"valid": true})
		})
	})
}
