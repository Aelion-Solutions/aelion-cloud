package routes

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/setuptoken"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const passwordCharset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"

// setupAdminMu serializes initial admin creation within a process so concurrent
// GET /api/setup/initial-password callers cannot both observe "no admin".
var setupAdminMu sync.Mutex

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// generateSecurePassword ports generateSecurePassword (charset-modulo draw).
func generateSecurePassword(length int) string {
	buf := make([]byte, length)
	_, _ = rand.Read(buf)
	out := make([]byte, length)
	for i, b := range buf {
		out[i] = passwordCharset[int(b)%len(passwordCharset)]
	}
	return string(out)
}

// isSetupRequired ports isSetupRequired (missing row counts as required).
func (d *Deps) isSetupRequired(r *http.Request) (bool, error) {
	state, err := d.q().GetSetupState(r.Context())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, nil
		}
		return false, err
	}
	return !state.IsCompleted, nil
}

func (d *Deps) checkBootstrapToken(w http.ResponseWriter, r *http.Request) bool {
	if !setuptoken.Verify(d.SecretsDataDir, r.Header.Get("X-Setup-Token")) {
		respond.Unauthorized(w, "Missing or invalid setup token")
		return false
	}
	return true
}

func (d *Deps) adminRoleID(r *http.Request) *string {
	role, err := d.q().GetRoleBySlug(r.Context(), "admin")
	if err != nil {
		return nil
	}
	return &role.ID
}

// RegisterSetup mounts /api/setup (ports routes/setup.ts).
func (d *Deps) RegisterSetup(r chi.Router) {
	log := applog.With("api")

	r.Route("/setup", func(r chi.Router) {
		// GET /api/setup/status
		r.Get("/status", func(w http.ResponseWriter, r *http.Request) {
			setupRequired, err := d.isSetupRequired(r)
			if err != nil {
				log.Error("Setup status check error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to check setup status")
				return
			}
			adminExists, err := d.q().AdminUserExists(r.Context())
			if err != nil {
				log.Error("Setup status check error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to check setup status")
				return
			}
			respond.Success(w, map[string]any{
				"setupRequired": setupRequired,
				"adminExists":   adminExists,
			})
		})

		// GET /api/setup/verify-token
		r.With(d.withAuthRateLimit()).Get("/verify-token", func(w http.ResponseWriter, r *http.Request) {
			setupRequired, err := d.isSetupRequired(r)
			if err != nil {
				log.Error("Setup token verify error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to verify setup token")
				return
			}
			if !setupRequired {
				respond.Forbidden(w, "Setup has already been completed")
				return
			}
			valid := setuptoken.Verify(d.SecretsDataDir, r.Header.Get("X-Setup-Token"))
			respond.Success(w, map[string]any{
				"valid": valid,
			})
		})

		// GET /api/setup/initial-password
		r.With(d.withAuthRateLimit()).Get("/initial-password", func(w http.ResponseWriter, r *http.Request) {
			setupRequired, err := d.isSetupRequired(r)
			if err != nil {
				log.Error("Initial password generation error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to generate initial password")
				return
			}
			if !setupRequired {
				respond.Forbidden(w, "Setup has already been completed")
				return
			}
			if !d.checkBootstrapToken(w, r) {
				return
			}

			setupAdminMu.Lock()
			defer setupAdminMu.Unlock()

			_, err = d.q().GetAdminUser(r.Context())
			if err == nil {
				respond.Success(w, map[string]any{
					"username": "admin",
					"password": nil,
					"message":  "Admin account already exists. Use the password shown during initial creation.",
				})
				return
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				log.Error("Initial password generation error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to generate initial password")
				return
			}

			password := generateSecurePassword(20)
			passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
			if err != nil {
				log.Error("Initial password generation error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to generate initial password")
				return
			}
			email := "admin@localhost"
			if _, err := d.q().CreateUser(r.Context(), db.CreateUserParams{
				ID:           store.NewID(),
				Username:     "admin",
				Email:        email,
				PasswordHash: string(passwordHash),
				RoleID:       d.adminRoleID(r),
				Permissions:  common.StringsToJSON([]string{"*"}),
				IsActive:     true,
			}); err != nil {
				if isUniqueViolation(err) {
					respond.Success(w, map[string]any{
						"username": "admin",
						"password": nil,
						"message":  "Admin account already exists. Use the password shown during initial creation.",
					})
					return
				}
				log.Error("Initial password generation error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to generate initial password")
				return
			}

			log.Info("Initial admin account created")
			respond.Success(w, map[string]any{
				"username": "admin",
				"password": password,
				"message":  "This password will only be shown once. Please save it securely!",
			})
		})

		// POST /api/setup/complete
		r.With(d.withAuthRateLimit()).Post("/complete", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				AdminUsername            string  `json:"adminUsername"`
				AdminPassword            string  `json:"adminPassword"`
				AdminEmail               string  `json:"adminEmail"`
				CurrentPassword          string  `json:"currentPassword"`
				SiteName                 string  `json:"siteName"`
				SiteDescription          *string `json:"siteDescription"`
				FrontendURL              string  `json:"frontendUrl"`
				BackendURL               string  `json:"backendUrl"`
				AllowRegistration        *bool   `json:"allowRegistration"`
				RequireEmailVerification *bool   `json:"requireEmailVerification"`
				TwoFactorEnabled         *bool   `json:"twoFactorEnabled"`
				MaxLoginAttempts         *int    `json:"maxLoginAttempts"`
				SessionTimeout           *int    `json:"sessionTimeout"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if !isValidEmail(body.AdminEmail) {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Enter a valid email address for the admin account")
				return
			}
			if body.AdminPassword != "" && len(body.AdminPassword) < 8 {
				validationFailed(w)
				return
			}
			if body.MaxLoginAttempts != nil && (*body.MaxLoginAttempts < 1 || *body.MaxLoginAttempts > 20) {
				validationFailed(w)
				return
			}
			if body.SessionTimeout != nil && (*body.SessionTimeout < 1 || *body.SessionTimeout > 525600) {
				validationFailed(w)
				return
			}
			if !d.checkBootstrapToken(w, r) {
				return
			}

			setupAdminMu.Lock()
			defer setupAdminMu.Unlock()

			setupRequired, err := d.isSetupRequired(r)
			if err != nil {
				log.Error("Setup completion error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to complete setup")
				return
			}
			if !setupRequired {
				respond.Forbidden(w, "Setup has already been completed")
				return
			}

			adminUsername := strings.TrimSpace(body.AdminUsername)
			if adminUsername == "" {
				adminUsername = "admin"
			}
			siteName := strings.TrimSpace(body.SiteName)
			if siteName == "" {
				siteName = settings.ProductNameShort
			}
			siteDescription := settings.ProductTagline
			if body.SiteDescription != nil {
				siteDescription = strings.TrimSpace(*body.SiteDescription)
			}
			allowRegistration := body.AllowRegistration != nil && *body.AllowRegistration
			requireEmailVerification := body.RequireEmailVerification != nil && *body.RequireEmailVerification
			twoFactorEnabled := body.TwoFactorEnabled != nil && *body.TwoFactorEnabled
			maxLoginAttempts := 5
			if body.MaxLoginAttempts != nil {
				maxLoginAttempts = *body.MaxLoginAttempts
			}

			finalPassword := body.AdminPassword
			if finalPassword == "" {
				finalPassword = generateSecurePassword(20)
			}
			passwordHash, err := bcrypt.GenerateFromPassword([]byte(finalPassword), 12)
			if err != nil {
				log.Error("Setup completion error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to complete setup")
				return
			}
			adminRoleID := d.adminRoleID(r)

			var admin db.User
			existing, err := d.q().GetAdminUser(r.Context())
			switch {
			case err == nil:
				if body.CurrentPassword == "" ||
					bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(body.CurrentPassword)) != nil {
					respond.Error(w, http.StatusForbidden, "FORBIDDEN", "An admin account already exists; provide its current password to complete setup")
					return
				}
				admin, err = d.q().UpdateSetupAdminUser(r.Context(), db.UpdateSetupAdminUserParams{
					ID:           existing.ID,
					Username:     adminUsername,
					Email:        body.AdminEmail,
					PasswordHash: string(passwordHash),
					RoleID:       adminRoleID,
				})
			case errors.Is(err, pgx.ErrNoRows):
				admin, err = d.q().CreateUser(r.Context(), db.CreateUserParams{
					ID:           store.NewID(),
					Username:     adminUsername,
					Email:        body.AdminEmail,
					PasswordHash: string(passwordHash),
					RoleID:       adminRoleID,
					Permissions:  common.StringsToJSON([]string{"*"}),
					IsActive:     true,
				})
			}
			if err != nil {
				log.Error("Setup completion error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to complete setup")
				return
			}

			if err := d.Settings.Initialize(r.Context()); err != nil {
				log.Error("Setup completion error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to complete setup")
				return
			}

			settingsToUpdate := map[string]any{
				"branding.siteName":                 siteName,
				"branding.siteDescription":          siteDescription,
				"security.allowRegistration":        strconv.FormatBool(allowRegistration),
				"security.requireEmailVerification": strconv.FormatBool(requireEmailVerification),
				"security.twoFactorEnabled":         strconv.FormatBool(twoFactorEnabled),
				"security.maxLoginAttempts":         strconv.Itoa(maxLoginAttempts),
			}
			if body.SessionTimeout != nil {
				settingsToUpdate["security.sessionTimeout"] = strconv.Itoa(*body.SessionTimeout)
			}
			if body.FrontendURL != "" {
				settingsToUpdate["urls.frontendUrl"] = body.FrontendURL
			}
			if body.BackendURL != "" {
				settingsToUpdate["urls.backendUrl"] = body.BackendURL
			}
			if err := d.Settings.SetMany(r.Context(), settingsToUpdate, ""); err != nil {
				log.Error("Setup completion error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to complete setup")
				return
			}

			if err := d.q().CompleteSetup(r.Context(), &admin.ID); err != nil {
				log.Error("Setup completion error", "error", err)
				respond.Error(w, http.StatusInternalServerError, "SETUP_ERROR", "Failed to complete setup")
				return
			}
			if err := setuptoken.Clear(d.SecretsDataDir); err != nil {
				log.Error("Failed to clear setup token", "error", err)
			}

			d.Audit.Log(audit.Entry{
				UserID:   admin.ID,
				Username: admin.Username,
				Action:   "setup_complete",
				Resource: "system",
				Details: map[string]any{
					"siteName": siteName, "frontendUrl": body.FrontendURL, "backendUrl": body.BackendURL,
				},
				IPAddress: audit.ClientIP(r),
				UserAgent: r.UserAgent(),
			})
			log.Info("System setup completed successfully")

			respond.Success(w, map[string]any{
				"message": "Setup completed successfully",
				"admin": map[string]any{
					"username": admin.Username,
					"email":    admin.Email,
					"password": finalPassword,
				},
				"redirectTo": "/login",
			})
		})

		// GET /api/setup/public-settings
		r.Get("/public-settings", func(w http.ResponseWriter, r *http.Request) {
			respond.Success(w, d.Settings.Public(r.Context()))
		})
	})
}
