package routes

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type createUserBody struct {
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	FirstName   string   `json:"firstName"`
	LastName    string   `json:"lastName"`
	RoleID      string   `json:"roleId"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

// RegisterUsers mounts /api/users (ports routes/users.ts).
func (d *Deps) RegisterUsers(r chi.Router) {
	log := applog.With("api")
	d.Auth.AttachRedis(d.Redis)

	r.Route("/users", func(r chi.Router) {
		r.Use(d.Auth.Authenticate)

		// GET /api/users/me
		r.Get("/me", func(w http.ResponseWriter, r *http.Request) {
			p := principal(r)
			user, svcErr := d.Users.CurrentUser(r.Context(), p.UserID)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			if p.Method == auth.MethodAPIKey {
				perms := p.Permissions
				if perms == nil {
					perms = []string{}
				}
				user.Permissions = perms
			}
			respond.Success(w, user)
		})

		// POST /api/users/me/avatar
		r.With(d.Auth.RequireInteractiveSession).Post("/me/avatar", d.handleAvatarUpload(log))

		// DELETE /api/users/me/avatar
		r.With(d.Auth.RequireInteractiveSession).Delete("/me/avatar", func(w http.ResponseWriter, r *http.Request) {
			user, svcErr := d.Users.DeleteAvatar(r.Context(), principal(r).UserID)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			respond.Success(w, map[string]any{"message": "Avatar deleted", "user": user})
		})

		// PUT /api/users/me
		r.With(d.Auth.RequireInteractiveSession).Put("/me", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Email string `json:"email"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Email != "" && !isValidEmail(body.Email) {
				validationFailed(w)
				return
			}
			if body.Email == "" {
				respond.Error(w, http.StatusBadRequest, "NO_UPDATES", "No updates provided")
				return
			}
			user, svcErr := d.Users.UpdateCurrentUserEmail(r.Context(), principal(r).UserID, body.Email)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			respond.Success(w, user)
		})

		// PUT /api/users/me/password
		r.With(d.Auth.RequireInteractiveSession).Put("/me/password", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				CurrentPassword string `json:"currentPassword"`
				NewPassword     string `json:"newPassword"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.CurrentPassword == "" || len(body.NewPassword) < 8 {
				validationFailed(w)
				return
			}
			p := principal(r)
			if svcErr := d.Users.ChangePassword(r.Context(), p.UserID, body.CurrentPassword, body.NewPassword); svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "update", "users", p.UserID, map[string]any{"action": "password_changed"})
			respond.OK(w, "Password changed successfully")
		})

		// GET /api/users/me/sessions
		r.With(d.Auth.RequireInteractiveSession).Get("/me/sessions", func(w http.ResponseWriter, r *http.Request) {
			sessions, svcErr := d.Users.Sessions(r.Context(), principal(r).UserID)
			if svcErr != nil {
				respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, sessions)
		})

		// DELETE /api/users/me/sessions/:id
		r.With(d.Auth.RequireInteractiveSession).Delete("/me/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			p := principal(r)
			if svcErr := d.Users.RevokeSession(r.Context(), id, p.UserID); svcErr != nil {
				if svcErr.Code == "SESSION_NOT_FOUND" {
					respond.NotFound(w, "Session")
					return
				}
				respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "revoke_session", "sessions", id, nil)
			respond.OK(w, "Session revoked successfully")
		})

		// DELETE /api/users/me/sessions
		r.With(d.Auth.RequireInteractiveSession).Delete("/me/sessions", func(w http.ResponseWriter, r *http.Request) {
			p := principal(r)
			if svcErr := d.Users.RevokeAllSessions(r.Context(), p.UserID); svcErr != nil {
				respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "revoke_all_sessions", "sessions", "", nil)
			log.Info("All sessions revoked", "userId", p.UserID)
			respond.OK(w, "All sessions have been revoked. You will need to login again on all devices.")
		})

		// GET /api/users/me/api-keys
		r.With(d.Auth.Authorize("api_keys.read")).Get("/me/api-keys", func(w http.ResponseWriter, r *http.Request) {
			keys, svcErr := d.Users.APIKeys(r.Context(), principal(r).UserID)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			respond.Success(w, keys)
		})

		// GET /api/users/me/api-key-permissions
		r.With(d.Auth.Authorize("api_keys.read")).Get("/me/api-key-permissions", func(w http.ResponseWriter, r *http.Request) {
			grantable, err := d.grantablePermissions(r)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch API key permissions")
				return
			}
			categories, err := d.Roles.PermissionCategoriesWithPermissions(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch API key permissions")
				return
			}
			_, hasWildcard := grantable["*"]

			filtered := make([]roles.Category, 0, len(categories))
			for _, category := range categories {
				perms := make([]roles.CatalogPermission, 0, len(category.Permissions))
				for _, permission := range category.Permissions {
					if hasWildcard {
						perms = append(perms, permission)
						continue
					}
					if _, ok := grantable[permission.Key]; ok {
						perms = append(perms, permission)
					}
				}
				if len(perms) > 0 {
					category.Permissions = perms
					filtered = append(filtered, category)
				}
			}
			respond.Success(w, filtered)
		})

		// POST /api/users/me/api-keys
		r.With(d.Auth.Authorize("api_keys.create")).Post("/me/api-keys", func(w http.ResponseWriter, r *http.Request) {
			body, ok := d.decodeAPIKeyBody(w, r)
			if !ok {
				return
			}
			if !d.checkGrantable(w, r, body.Permissions) {
				return
			}
			p := principal(r)
			key, svcErr := d.Users.CreateAPIKey(r.Context(), p.UserID, body.Name, body.Permissions, body.expires)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "create", "api_keys", key.ID, map[string]any{"keyName": body.Name})
			respond.Created(w, key)
		})

		// DELETE /api/users/me/api-keys/:keyId
		r.With(d.Auth.Authorize("api_keys.delete")).Delete("/me/api-keys/{keyId}", func(w http.ResponseWriter, r *http.Request) {
			keyID := chi.URLParam(r, "keyId")
			p := principal(r)
			keyName, svcErr := d.Users.DeleteAPIKey(r.Context(), p.UserID, keyID)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "delete", "api_keys", keyID, map[string]any{"keyName": keyName})
			respond.Success(w, map[string]any{"keyName": keyName})
		})

		r.With(d.Auth.RequireInteractiveSession).Get("/me/sftp", func(w http.ResponseWriter, r *http.Request) {
			if d.SFTP == nil {
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "SFTP service unavailable")
				return
			}
			p := principal(r)
			info, svcErr := d.SFTP.GetAccount(r.Context(), p.UserID)
			if svcErr != nil {
				respond.Error(w, sftpErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, info)
		})

		r.With(d.Auth.RequireInteractiveSession).Post("/me/sftp", func(w http.ResponseWriter, r *http.Request) {
			if d.SFTP == nil {
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "SFTP service unavailable")
				return
			}
			p := principal(r)
			result, svcErr := d.SFTP.Enable(r.Context(), p.UserID)
			if svcErr != nil {
				respond.Error(w, sftpErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "sftp.create", "users", p.UserID, nil)
			respond.Success(w, result)
		})

		r.With(d.Auth.RequireInteractiveSession).Post("/me/sftp/rotate", func(w http.ResponseWriter, r *http.Request) {
			if d.SFTP == nil {
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "SFTP service unavailable")
				return
			}
			p := principal(r)
			result, svcErr := d.SFTP.Rotate(r.Context(), p.UserID)
			if svcErr != nil {
				respond.Error(w, sftpErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "sftp.rotate", "users", p.UserID, nil)
			respond.Success(w, result)
		})

		r.With(d.Auth.RequireInteractiveSession).Delete("/me/sftp", func(w http.ResponseWriter, r *http.Request) {
			if d.SFTP == nil {
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "SFTP service unavailable")
				return
			}
			p := principal(r)
			if svcErr := d.SFTP.Revoke(r.Context(), p.UserID); svcErr != nil {
				respond.Error(w, sftpErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "sftp.revoke", "users", p.UserID, nil)
			respond.OK(w, "SFTP access revoked")
		})

		// GET /api/users/api-keys (admin)
		r.With(d.Auth.Authorize("api_keys.manage_all")).Get("/api-keys", func(w http.ResponseWriter, r *http.Request) {
			rows, err := d.q().ListAllAPIKeysWithUser(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch API keys")
				return
			}
			out := make([]map[string]any, 0, len(rows))
			for _, key := range rows {
				out = append(out, map[string]any{
					"id":          key.ID,
					"name":        key.Name,
					"keyPrefix":   key.KeyPrefix,
					"permissions": common.StringsFromJSON(key.Permissions),
					"expiresAt":   common.ISOPtr(key.ExpiresAt),
					"lastUsedAt":  common.ISOPtr(key.LastUsedAt),
					"isActive":    key.IsActive,
					"createdAt":   common.ISO(key.CreatedAt),
					"userId":      key.UserID,
					"user": map[string]any{
						"id":       key.UserID,
						"username": key.UserUsername,
						"email":    key.UserEmail,
						"roleId":   key.UserRoleID,
						"role":     key.UserRoleSlug,
					},
				})
			}
			respond.Success(w, out)
		})

		// POST /api/users/api-keys (admin, optional userId)
		r.With(d.Auth.Authorize("api_keys.manage_all")).Post("/api-keys", func(w http.ResponseWriter, r *http.Request) {
			body, ok := d.decodeAPIKeyBody(w, r)
			if !ok {
				return
			}
			if !d.checkGrantable(w, r, body.Permissions) {
				return
			}
			p := principal(r)
			ownerID := body.UserID
			if ownerID == "" {
				ownerID = p.UserID
			}
			if ownerID != p.UserID && !d.checkOutranksUser(w, r, ownerID) {
				return
			}
			owner, err := d.q().GetUserByID(r.Context(), ownerID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.NotFound(w, "User")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "CREATE_ERROR", "Failed to create API key")
				return
			}

			key, svcErr := d.Users.CreateAPIKey(r.Context(), ownerID, body.Name, body.Permissions, body.expires)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "create", "api_keys", key.ID, map[string]any{
				"keyName":  body.Name,
				"keyOwner": owner.Username,
			})
			respond.Created(w, map[string]any{
				"id":          key.ID,
				"name":        key.Name,
				"key":         key.Key,
				"keyPrefix":   key.KeyPrefix,
				"permissions": key.Permissions,
				"expiresAt":   key.ExpiresAt,
				"lastUsedAt":  key.LastUsedAt,
				"createdAt":   key.CreatedAt,
				"userId":      owner.ID,
				"user": map[string]any{
					"username": owner.Username,
					"email":    owner.Email,
				},
			})
		})

		// DELETE /api/users/api-keys/:keyId (admin)
		r.With(d.Auth.Authorize("api_keys.manage_all")).Delete("/api-keys/{keyId}", func(w http.ResponseWriter, r *http.Request) {
			keyID := chi.URLParam(r, "keyId")
			key, err := d.q().GetAPIKeyByID(r.Context(), keyID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.NotFound(w, "API key")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "DELETE_ERROR", "Failed to delete API key")
				return
			}
			p := principal(r)
			if key.UserID != p.UserID && !d.checkOutranksUser(w, r, key.UserID) {
				return
			}
			if _, err := d.q().DeleteAPIKey(r.Context(), key.ID); err != nil {
				respond.Error(w, http.StatusInternalServerError, "DELETE_ERROR", "Failed to delete API key")
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "delete", "api_keys", key.ID, map[string]any{
				"keyName":    key.Name,
				"keyOwnerId": key.UserID,
			})
			respond.OK(w, "API key deleted successfully")
		})

		// GET /api/users
		r.With(d.Auth.Authorize("users.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			pq, ok := parseOptionalPagination(r.URL.Query())
			if !ok {
				respondInvalidPagination(w)
				return
			}
			list, svcErr := d.Users.FindAll(r.Context())
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			page, meta := paginateSlice(list, pq)
			respond.SuccessPaginated(w, page, meta)
		})

		// GET /api/users/:id
		r.With(d.Auth.Authorize("users.read")).Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			user, svcErr := d.Users.FindByID(r.Context(), chi.URLParam(r, "id"))
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			respond.Success(w, user)
		})

		// POST /api/users
		r.With(d.Auth.Authorize("users.create")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var body createUserBody
			if !decodeJSON(w, r, &body) {
				return
			}
			body.Username = strings.TrimSpace(body.Username)
			if len(body.Username) < 3 || len(body.Username) > 50 || !isValidEmail(body.Email) || len(body.Password) < 8 ||
				len(body.FirstName) > 100 || len(body.LastName) > 100 {
				validationFailed(w)
				return
			}
			if len(body.Permissions) > 0 && !d.checkGrantable(w, r, body.Permissions) {
				return
			}
			roleCheck := users.UpdateInput{RoleID: body.RoleID, Role: body.Role}
			if roleCheck.RoleID == "" && roleCheck.Role == "" {
				if defRole, defErr := d.Roles.Default(r.Context()); defErr == nil && defRole != nil {
					roleCheck.RoleID = defRole.ID
				}
			}
			if !d.checkAssignableUserRole(w, r, roleCheck) {
				return
			}

			p := principal(r)
			user, svcErr := d.Users.Create(r.Context(), users.CreateInput(body), p.Username)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "create", "users", user.ID, map[string]any{"createdUser": body.Username})
			respond.Created(w, user)
		})

		// PUT /api/users/:id
		r.With(d.Auth.Authorize("users.update")).Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")

			raw := map[string]any{}
			if !decodeJSON(w, r, &raw) {
				return
			}
			input, ok := parseUpdateUserBody(w, raw)
			if !ok {
				return
			}
			if input.Permissions != nil && !d.checkGrantable(w, r, input.Permissions) {
				return
			}
			if !d.checkCanModifyUser(w, r, id, input) {
				return
			}
			if !d.checkUserUpdatePreservesAdmin(w, r, id, input) {
				return
			}

			user, svcErr := d.Users.Update(r.Context(), id, input)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			if d.SFTP != nil && ((input.IsActive != nil && !*input.IsActive) || input.RoleID != "" || input.Role != "" || input.Permissions != nil) {
				if input.IsActive != nil && !*input.IsActive {
					d.SFTP.RevokeOnDaemons(r.Context(), id)
				} else if nodes, nErr := d.q().ListNodes(r.Context()); nErr == nil {
					for _, n := range nodes {
						d.SFTP.SyncNode(r.Context(), n.ID)
					}
				}
			}
			p := principal(r)
			d.Audit.FromRequest(r, p.UserID, p.Username, "update", "users", id, map[string]any{"updates": rawKeys(raw)})
			respond.Success(w, user)
		})

		// DELETE /api/users/:id
		r.With(d.Auth.Authorize("users.delete")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			if !d.checkOutranksUser(w, r, id) {
				return
			}
			if !d.checkUserDeletePreservesAdmin(w, r, id) {
				return
			}
			p := principal(r)
			if d.SFTP != nil {
				d.SFTP.RevokeOnDaemons(r.Context(), id)
			}
			deletedUser, svcErr := d.Users.Delete(r.Context(), id, p.UserID)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "delete", "users", id, map[string]any{"deletedUser": deletedUser})
			respond.Success(w, map[string]any{"deletedUser": deletedUser})
		})
	})
}

type apiKeyBody struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	ExpiresAt   *string  `json:"expiresAt"`
	UserID      string   `json:"userId"`
	expires     *time.Time
}

func (d *Deps) decodeAPIKeyBody(w http.ResponseWriter, r *http.Request) (*apiKeyBody, bool) {
	var body apiKeyBody
	if !decodeJSON(w, r, &body) {
		return nil, false
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || len(body.Name) > 100 {
		validationFailed(w)
		return nil, false
	}
	validatedPerms, svcErr := users.ValidateAPIKeyPermissions(body.Permissions)
	if svcErr != nil {
		respond.Error(w, http.StatusBadRequest, "INVALID_PERMISSIONS", svcErr.Message)
		return nil, false
	}
	body.Permissions = validatedPerms
	if body.ExpiresAt != nil && *body.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339Nano, *body.ExpiresAt)
		if err != nil {
			if t2, err2 := time.Parse("2006-01-02", *body.ExpiresAt); err2 == nil {
				t = t2
			} else {
				validationFailed(w)
				return nil, false
			}
		}
		body.expires = &t
	}
	return &body, true
}

// grantablePermissions computes the caller's live effective grantable
// permissions. For API keys, permissions are strictly bounded by the key's
// explicit scopes intersected with the owner's live DB permissions. For JWT
// sessions, permissions come from live DB role + live DB user permissions
// (never stale JWT claims).
func (d *Deps) grantablePermissions(r *http.Request) (map[string]struct{}, error) {
	p := principal(r)
	out := map[string]struct{}{}
	if p == nil {
		return out, nil
	}

	ctx := r.Context()
	liveRoleID := p.RoleID
	liveRoleSlug := p.Role
	var dbUserPerms []string
	if d.Store != nil && d.Store.Queries != nil && p.UserID != "" {
		if u, uErr := d.q().GetUserWithRoleByID(ctx, p.UserID); uErr == nil && u.ID == p.UserID {
			if !u.IsActive {
				return out, nil
			}
			liveRoleID = ""
			liveRoleSlug = ""
			if u.RoleID != nil && *u.RoleID != "" {
				liveRoleID = *u.RoleID
			}
			if u.RoleSlug != nil && *u.RoleSlug != "" {
				liveRoleSlug = *u.RoleSlug
			}
			dbUserPerms = common.StringsFromJSON(u.Permissions)
		} else if errors.Is(uErr, pgx.ErrNoRows) {
			if d.Auth != nil && d.Auth.StrictDBCheck() {
				return out, nil
			}
		} else if uErr != nil {
			return nil, uErr
		}
	}

	var ownerEffective []string
	if p.Method == auth.MethodAPIKey && (liveRoleSlug == "admin" || auth.HasPermission(dbUserPerms, "*")) {
		ownerEffective = []string{"*"}
	} else {
		var rolePermissions []string
		var err error
		if liveRoleID != "" {
			rolePermissions, err = d.Roles.PermissionsByID(ctx, liveRoleID)
		}
		if err == nil && len(rolePermissions) == 0 && liveRoleSlug != "" {
			rolePermissions, err = d.Roles.PermissionsBySlug(ctx, liveRoleSlug)
		}
		if err != nil {
			return nil, err
		}
		ownerEffective = auth.UnionPermissions(rolePermissions, dbUserPerms)
		if liveRoleSlug == "admin" {
			ownerEffective = auth.UnionPermissions(ownerEffective, []string{"*"})
		}
	}

	if p.Method == auth.MethodAPIKey {
		for _, perm := range auth.IntersectPermissions(p.Permissions, ownerEffective) {
			out[perm] = struct{}{}
		}
		return out, nil
	}

	for _, perm := range ownerEffective {
		out[perm] = struct{}{}
	}
	return out, nil
}

func grantableSlice(grantable map[string]struct{}) []string {
	out := make([]string, 0, len(grantable))
	for perm := range grantable {
		out = append(out, perm)
	}
	return out
}

// checkGrantable ports validateRequestedPermissions + the 400 response.
func (d *Deps) checkGrantable(w http.ResponseWriter, r *http.Request, requested []string) bool {
	grantable, err := d.grantablePermissions(r)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch API key permissions")
		return false
	}
	if _, ok := grantable["*"]; ok {
		return true
	}
	callerList := grantableSlice(grantable)
	disallowed := []string{}
	for _, perm := range requested {
		if !auth.HasPermission(callerList, perm) {
			disallowed = append(disallowed, perm)
		}
	}
	if len(disallowed) > 0 {
		respond.Error(w, http.StatusBadRequest, "INVALID_PERMISSIONS",
			"Cannot grant permissions you do not have: "+strings.Join(disallowed, ", "))
		return false
	}
	return true
}

func (d *Deps) callerHierarchy(ctx context.Context, p *auth.Principal) int32 {
	if p == nil {
		return 0
	}
	// Never inherit the owner's role hierarchy for scoped API keys lacking '*'.
	if p.Method == auth.MethodAPIKey && !auth.HasPermission(p.Permissions, "*") {
		return 0
	}
	liveRoleID := p.RoleID
	liveRoleSlug := p.Role
	if d.Store != nil && d.Store.Queries != nil && p.UserID != "" {
		if u, uErr := d.q().GetUserWithRoleByID(ctx, p.UserID); uErr == nil && u.ID == p.UserID {
			if !u.IsActive {
				return 0
			}
			liveRoleID = ""
			liveRoleSlug = ""
			if u.RoleID != nil && *u.RoleID != "" {
				liveRoleID = *u.RoleID
			}
			if u.RoleSlug != nil && *u.RoleSlug != "" {
				liveRoleSlug = *u.RoleSlug
			}
		} else if uErr != nil && (!errors.Is(uErr, pgx.ErrNoRows) || (d.Auth != nil && d.Auth.StrictDBCheck())) {
			return 0
		}
	}
	if liveRoleID != "" {
		if actor, err := d.Roles.ByID(ctx, liveRoleID); err == nil && actor != nil {
			return actor.Hierarchy
		}
		return 0
	}
	if liveRoleSlug != "" {
		if actor, err := d.Roles.BySlug(ctx, liveRoleSlug); err == nil && actor != nil {
			return actor.Hierarchy
		}
	}
	return 0
}

// checkAssignablePermissions ensures the caller's effective grantable
// permissions are a superset of targetPermissions.
func (d *Deps) checkAssignablePermissions(w http.ResponseWriter, r *http.Request, targetPermissions []string, forbiddenMsg string) bool {
	grantable, err := d.grantablePermissions(r)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
		return false
	}
	if _, ok := grantable["*"]; ok {
		return true
	}
	if !auth.PermissionsSubset(grantableSlice(grantable), targetPermissions) {
		respond.Error(w, http.StatusForbidden, "FORBIDDEN", forbiddenMsg)
		return false
	}
	return true
}

// checkAssignableUserRole prevents privilege escalation via roleId/role updates:
// the actor must outrank the role being assigned AND hold a superset of its
// permissions. Callers with effective "*" pass.
func (d *Deps) checkAssignableUserRole(w http.ResponseWriter, r *http.Request, input users.UpdateInput) bool {
	if input.RoleID == "" && input.Role == "" {
		return true
	}
	p := principal(r)
	if p == nil {
		respond.Unauthorized(w, "")
		return false
	}

	grantable, err := d.grantablePermissions(r)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
		return false
	}
	if _, ok := grantable["*"]; ok {
		return true
	}

	var target *roles.Role
	if input.RoleID != "" {
		target, err = d.Roles.ByID(r.Context(), input.RoleID)
	} else {
		target, err = d.Roles.BySlug(r.Context(), input.Role)
	}
	if err != nil || target == nil {
		respond.Error(w, http.StatusBadRequest, "INVALID_ROLE", "Invalid role")
		return false
	}

	if target.Hierarchy >= d.callerHierarchy(r.Context(), p) {
		respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Cannot assign a role at or above your own hierarchy")
		return false
	}
	if !auth.PermissionsSubset(grantableSlice(grantable), target.Permissions) {
		respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Cannot assign a role with permissions you do not hold")
		return false
	}
	return true
}

func (d *Deps) checkOutranksUser(w http.ResponseWriter, r *http.Request, targetUserID string) bool {
	p := principal(r)
	if p == nil {
		respond.Unauthorized(w, "")
		return false
	}

	grantable, err := d.grantablePermissions(r)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
		return false
	}
	if _, ok := grantable["*"]; ok {
		return true
	}

	target, err := d.q().GetUserByID(r.Context(), targetUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			respond.NotFound(w, "User")
			return false
		}
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
		return false
	}

	actorHierarchy := d.callerHierarchy(r.Context(), p)
	targetHierarchy := int32(0)
	var targetRolePerms []string
	if target.RoleID != nil {
		if role, rerr := d.Roles.ByID(r.Context(), *target.RoleID); rerr == nil && role != nil {
			targetHierarchy = role.Hierarchy
			targetRolePerms = role.Permissions
		}
	}
	if targetHierarchy >= actorHierarchy {
		respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Cannot modify a user at or above your own hierarchy")
		return false
	}
	targetEffective := auth.UnionPermissions(targetRolePerms, common.StringsFromJSON(target.Permissions))
	if !auth.PermissionsSubset(grantableSlice(grantable), targetEffective) {
		respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Cannot modify a user with permissions you do not hold")
		return false
	}
	return true
}

func (d *Deps) checkCanModifyUser(w http.ResponseWriter, r *http.Request, targetUserID string, input users.UpdateInput) bool {
	if !d.checkOutranksUser(w, r, targetUserID) {
		return false
	}
	return d.checkAssignableUserRole(w, r, input)
}

func isAdminRole(role *roles.Role) bool {
	if role == nil {
		return false
	}
	if role.Slug == "admin" {
		return true
	}
	for _, perm := range role.Permissions {
		if perm == "*" {
			return true
		}
	}
	return false
}

func (d *Deps) isUserCurrentlyActiveAdmin(ctx context.Context, userID string) (bool, error) {
	target, err := d.q().GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if !target.IsActive || target.RoleID == nil {
		return false, nil
	}
	role, err := d.Roles.ByID(ctx, *target.RoleID)
	if err != nil {
		return false, err
	}
	return isAdminRole(role), nil
}

func (d *Deps) isActiveAdminRow(ctx context.Context, u db.ListUsersWithRoleRow) bool {
	if !u.IsActive {
		return false
	}
	if u.RoleSlug != nil && *u.RoleSlug == "admin" {
		return true
	}
	if u.RoleID == nil {
		return false
	}
	role, err := d.Roles.ByID(ctx, *u.RoleID)
	return err == nil && isAdminRole(role)
}

func (d *Deps) checkNotRemovingLastActiveAdmin(w http.ResponseWriter, r *http.Request, affectedUserIDs []string) bool {
	if len(affectedUserIDs) == 0 {
		return true
	}
	affected := make(map[string]struct{}, len(affectedUserIDs))
	for _, uid := range affectedUserIDs {
		affected[uid] = struct{}{}
	}
	rows, err := d.q().ListUsersWithRole(r.Context())
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
		return false
	}
	var totalActiveAdmins, affectedActiveAdmins int
	for _, u := range rows {
		if !d.isActiveAdminRow(r.Context(), u) {
			continue
		}
		totalActiveAdmins++
		if _, hit := affected[u.ID]; hit {
			affectedActiveAdmins++
		}
	}
	if affectedActiveAdmins > 0 && totalActiveAdmins-affectedActiveAdmins <= 0 {
		respond.Error(w, http.StatusForbidden, "LAST_ADMIN_PROTECTED", "Cannot demote, disable, or remove the last active administrator")
		return false
	}
	return true
}

func (d *Deps) checkUserUpdatePreservesAdmin(w http.ResponseWriter, r *http.Request, targetUserID string, input users.UpdateInput) bool {
	disabling := input.IsActive != nil && !*input.IsActive
	changingRole := input.RoleID != "" || input.Role != ""
	if !disabling && !changingRole {
		return true
	}
	isActiveAdmin, err := d.isUserCurrentlyActiveAdmin(r.Context(), targetUserID)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to update user")
		return false
	}
	if !isActiveAdmin {
		return true
	}
	if disabling {
		return d.checkNotRemovingLastActiveAdmin(w, r, []string{targetUserID})
	}
	var targetRole *roles.Role
	if input.RoleID != "" {
		targetRole, err = d.Roles.ByID(r.Context(), input.RoleID)
	} else {
		targetRole, err = d.Roles.BySlug(r.Context(), input.Role)
	}
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to update user")
		return false
	}
	if isAdminRole(targetRole) {
		return true
	}
	return d.checkNotRemovingLastActiveAdmin(w, r, []string{targetUserID})
}

func (d *Deps) checkUserDeletePreservesAdmin(w http.ResponseWriter, r *http.Request, targetUserID string) bool {
	isActiveAdmin, err := d.isUserCurrentlyActiveAdmin(r.Context(), targetUserID)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "DELETE_ERROR", "Failed to delete user")
		return false
	}
	if !isActiveAdmin {
		return true
	}
	return d.checkNotRemovingLastActiveAdmin(w, r, []string{targetUserID})
}

// parseUpdateUserBody converts the raw JSON map (needed for `'field' in body`
// semantics) into an UpdateInput, applying the express-validator rules.
func parseUpdateUserBody(w http.ResponseWriter, raw map[string]any) (users.UpdateInput, bool) {
	input := users.UpdateInput{}

	getString := func(key string) (string, bool) {
		v, ok := raw[key]
		if !ok || v == nil {
			return "", false
		}
		s, ok := v.(string)
		return s, ok
	}

	if username, ok := getString("username"); ok {
		username = strings.TrimSpace(username)
		if len(username) < 3 || len(username) > 50 {
			validationFailed(w)
			return input, false
		}
		input.Username = username
	}
	if email, ok := getString("email"); ok {
		if !isValidEmail(email) {
			validationFailed(w)
			return input, false
		}
		input.Email = email
	}
	if password, ok := getString("password"); ok {
		if len(password) < 8 {
			validationFailed(w)
			return input, false
		}
		input.Password = password
	}
	if _, present := raw["firstName"]; present {
		input.HasFirstName = true
		if s, ok := getString("firstName"); ok {
			s = strings.TrimSpace(s)
			if len(s) > 100 {
				validationFailed(w)
				return input, false
			}
			if s != "" {
				input.FirstName = &s
			}
		}
	}
	if _, present := raw["lastName"]; present {
		input.HasLastName = true
		if s, ok := getString("lastName"); ok {
			s = strings.TrimSpace(s)
			if len(s) > 100 {
				validationFailed(w)
				return input, false
			}
			if s != "" {
				input.LastName = &s
			}
		}
	}
	if roleID, ok := getString("roleId"); ok {
		input.RoleID = roleID
	}
	if role, ok := getString("role"); ok {
		input.Role = role
	}
	if v, present := raw["permissions"]; present {
		list, ok := v.([]any)
		if !ok {
			validationFailed(w)
			return input, false
		}
		perms := make([]string, 0, len(list))
		for _, item := range list {
			if s, ok := item.(string); ok {
				perms = append(perms, s)
			}
		}
		input.Permissions = perms
	}
	if v, present := raw["isActive"]; present {
		b, ok := v.(bool)
		if !ok {
			validationFailed(w)
			return input, false
		}
		input.IsActive = &b
	}
	return input, true
}

func rawKeys(raw map[string]any) []string {
	out := make([]string, 0, len(raw))
	for k := range raw {
		out = append(out, k)
	}
	return out
}

// handleAvatarUpload ports avatarUpload.single('avatar') + verifyUploadedImage.
func (d *Deps) handleAvatarUpload(log interface {
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, users.AvatarMaxBytes+64*1024)
		if err := r.ParseMultipartForm(users.AvatarMaxBytes); err != nil {
			respond.Error(w, http.StatusBadRequest, "FILE_TOO_LARGE", "Image must be smaller than 2MB")
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()
		file, header, err := r.FormFile("avatar")
		if err != nil {
			respond.Error(w, http.StatusBadRequest, "NO_FILE", "No image file provided")
			return
		}
		defer func() { _ = file.Close() }()

		if header.Size > users.AvatarMaxBytes {
			respond.Error(w, http.StatusBadRequest, "FILE_TOO_LARGE", "Image must be smaller than 2MB")
			return
		}

		buf, err := io.ReadAll(io.LimitReader(file, users.AvatarMaxBytes+1))
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to upload avatar")
			return
		}

		mimeType := header.Header.Get("Content-Type")
		filename, svcErr := users.ValidateAndStoreAvatar(mimeType, header.Filename, buf)
		if svcErr != nil {
			if svcErr.Code == "INVALID_FILE" {
				log.Warn("Avatar upload rejected: " + svcErr.Message)
			}
			handleServiceErr(w, svcErr)
			return
		}

		avatarURL, user, svcErr := d.Users.UploadAvatar(r.Context(), principal(r).UserID, filename)
		if svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}
		respond.Success(w, map[string]any{"avatarUrl": avatarURL, "user": user})
	}
}
