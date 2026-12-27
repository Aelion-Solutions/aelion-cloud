package routes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
)

// fetchError mirrors respond.fetchError(res, resource).
func fetchError(w http.ResponseWriter, resource string) {
	respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch "+resource)
}

// updateError mirrors respond.updateError(res, resource).
func updateError(w http.ResponseWriter, resource string) {
	respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to update "+resource)
}

func (d *Deps) checkRoleHierarchy(w http.ResponseWriter, r *http.Request, hierarchy int32) bool {
	grantable, err := d.grantablePermissions(r)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
		return false
	}
	if _, ok := grantable["*"]; ok {
		return true
	}
	if hierarchy >= d.callerHierarchy(r.Context(), principal(r)) {
		respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Cannot set a role hierarchy at or above your own")
		return false
	}
	return true
}

func validateRoleHierarchyRange(w http.ResponseWriter, hierarchy *int32) bool {
	if hierarchy != nil && (*hierarchy < 1 || *hierarchy > 999) {
		respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Hierarchy must be a number between 1 and 999")
		return false
	}
	return true
}

func (d *Deps) loadRoleByIDOrRespond(w http.ResponseWriter, r *http.Request, log *slog.Logger, id string) (*roles.Role, bool) {
	role, err := d.Roles.ByID(r.Context(), id)
	if err != nil {
		log.Error("Failed to get role", "error", err)
		fetchError(w, "role")
		return nil, false
	}
	if role == nil {
		respond.NotFound(w, "Role")
		return nil, false
	}
	return role, true
}

func (d *Deps) authorizeRoleUsersMutation(w http.ResponseWriter, r *http.Request, log *slog.Logger, id string, userIDs []string, assign bool) (*roles.Role, bool) {
	role, ok := d.loadRoleByIDOrRespond(w, r, log, id)
	if !ok || !d.checkRoleHierarchy(w, r, role.Hierarchy) {
		return nil, false
	}
	if !d.checkAssignablePermissions(w, r, role.Permissions, "Cannot manage membership of a role with permissions you do not hold") {
		return nil, false
	}
	seen := make(map[string]struct{}, len(userIDs))
	for _, uid := range userIDs {
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		if !d.checkOutranksUser(w, r, uid) {
			return nil, false
		}
	}
	if assign != isAdminRole(role) && !d.checkNotRemovingLastActiveAdmin(w, r, userIDs) {
		return nil, false
	}
	return role, true
}

func (d *Deps) invalidateRoleMutationUsers(ctx context.Context, userIDs []string) {
	if d.Users == nil {
		return
	}
	seen := make(map[string]struct{}, len(userIDs))
	for _, uid := range userIDs {
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		d.Users.InvalidateUserAuth(ctx, uid)
	}
}

func (d *Deps) handleRoleUsersMutation(w http.ResponseWriter, r *http.Request, log *slog.Logger, assign bool) {
	id := chi.URLParam(r, "id")
	var body struct {
		UserIDs []string `json:"userIds"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.UserIDs == nil {
		respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "userIds must be an array")
		return
	}
	if _, ok := d.authorizeRoleUsersMutation(w, r, log, id, body.UserIDs, assign); !ok {
		return
	}

	var (
		count    int64
		roleName string
		err      error
		errLog   string
		auditAct string
		infoLog  string
		byKey    string
		msgFmt   string
	)
	if assign {
		count, roleName, err = d.Roles.AssignUsers(r.Context(), id, body.UserIDs)
		errLog = "Failed to bulk assign users to role"
		auditAct = "assign_users"
		infoLog = "Bulk assigned users to role"
		byKey = "assignedBy"
		msgFmt = "%d user(s) assigned to role %q"
	} else {
		count, roleName, err = d.Roles.RemoveUsers(r.Context(), id, body.UserIDs)
		errLog = "Failed to remove users from role"
		auditAct = "remove_users"
		infoLog = "Bulk removed users from role"
		byKey = "removedBy"
		msgFmt = "%d user(s) removed from role %q"
	}
	if err != nil {
		log.Error(errLog, "error", err)
		if errors.Is(err, roles.ErrNotFound) {
			respond.NotFound(w, "Role")
			return
		}
		updateError(w, "role users")
		return
	}
	d.invalidateRoleMutationUsers(r.Context(), body.UserIDs)

	p := principal(r)
	d.Audit.FromRequest(r, p.UserID, p.Username, auditAct, "roles", id, map[string]any{
		"roleName": roleName, "userCount": count, "userIds": body.UserIDs,
	})
	safeRoleID := strings.ReplaceAll(strings.ReplaceAll(id, "\r", ""), "\n", "")
	log.Info(infoLog, "roleId", safeRoleID, "roleName", roleName, "userCount", count, byKey, p.Username)
	respond.Success(w, map[string]any{
		"message": fmt.Sprintf(msgFmt, count, roleName),
		"count":   count,
	})
}

func respondRoleMutationErr(w http.ResponseWriter, log *slog.Logger, logMsg, errCode string, err error) {
	log.Error(logMsg, "error", err)
	if errors.Is(err, roles.ErrNotFound) {
		respond.NotFound(w, "Role")
		return
	}
	respond.Error(w, http.StatusBadRequest, errCode, err.Error())
}

// RegisterRoles mounts /api/roles (ports routes/roles.ts).
func (d *Deps) RegisterRoles(r chi.Router) {
	log := applog.With("api")
	d.Auth.AttachRedis(d.Redis)

	r.Route("/roles", func(r chi.Router) {
		r.Use(d.Auth.Authenticate)

		// GET /api/roles
		r.With(d.Auth.Authorize("settings.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			all, err := d.Roles.All(r.Context())
			if err != nil {
				log.Error("Failed to get roles", "error", err)
				fetchError(w, "roles")
				return
			}
			respond.Success(w, all)
		})

		// GET /api/roles/permissions (legacy format)
		r.With(d.Auth.Authorize("settings.read")).Get("/permissions", func(w http.ResponseWriter, r *http.Request) {
			permissions, err := d.Roles.AvailablePermissions(r.Context())
			if err != nil {
				log.Error("Failed to get available permissions", "error", err)
				fetchError(w, "permissions")
				return
			}
			respond.Success(w, permissions)
		})

		// GET /api/roles/permission-categories
		r.With(d.Auth.Authorize("settings.read")).Get("/permission-categories", func(w http.ResponseWriter, r *http.Request) {
			categories, err := d.Roles.PermissionCategoriesWithPermissions(r.Context())
			if err != nil {
				log.Error("Failed to get permission categories", "error", err)
				fetchError(w, "permission categories")
				return
			}
			respond.Success(w, categories)
		})

		// GET /api/roles/:idOrSlug
		r.With(d.Auth.Authorize("settings.read")).Get("/{idOrSlug}", func(w http.ResponseWriter, r *http.Request) {
			idOrSlug := chi.URLParam(r, "idOrSlug")
			role, err := d.Roles.ByID(r.Context(), idOrSlug)
			if err == nil && role == nil {
				role, err = d.Roles.BySlug(r.Context(), idOrSlug)
			}
			if err != nil {
				log.Error("Failed to get role", "error", err)
				fetchError(w, "role")
				return
			}
			if role == nil {
				respond.NotFound(w, "Role")
				return
			}
			respond.Success(w, role)
		})

		// POST /api/roles
		r.With(d.Auth.Authorize("settings.update")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var input roles.CreateInput
			if !decodeJSON(w, r, &input) {
				return
			}
			if len(strings.TrimSpace(input.Name)) == 0 {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Role name is required")
				return
			}
			if !validateRoleHierarchyRange(w, input.Hierarchy) {
				return
			}
			if len(input.Permissions) > 0 && !d.checkGrantable(w, r, input.Permissions) {
				return
			}
			hierarchy := roles.DefaultHierarchy
			if input.Hierarchy != nil {
				hierarchy = *input.Hierarchy
			}
			if !d.checkRoleHierarchy(w, r, hierarchy) {
				return
			}

			role, err := d.Roles.Create(r.Context(), input)
			if err != nil {
				log.Error("Failed to create role", "error", err)
				respond.Error(w, http.StatusBadRequest, "CREATE_ERROR", err.Error())
				return
			}

			p := principal(r)
			d.Audit.FromRequest(r, p.UserID, p.Username, "create", "roles", role.ID, map[string]any{
				"roleName": role.Name, "permissions": input.Permissions,
			})
			log.Info(fmt.Sprintf("Role created: %s", role.Name),
				"roleId", role.ID, "createdBy", p.Username, "userId", p.UserID)
			respond.Created(w, role)
		})

		// PUT /api/roles/:id
		r.With(d.Auth.Authorize("settings.update")).Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var input roles.UpdateInput
			if !decodeJSON(w, r, &input) || !validateRoleHierarchyRange(w, input.Hierarchy) {
				return
			}
			existing, ok := d.loadRoleByIDOrRespond(w, r, log, id)
			if !ok || !d.checkRoleHierarchy(w, r, existing.Hierarchy) {
				return
			}
			if !d.checkAssignablePermissions(w, r, existing.Permissions, "Cannot modify a role with permissions you do not hold") {
				return
			}
			if input.Permissions != nil && !d.checkGrantable(w, r, input.Permissions) {
				return
			}
			if input.Hierarchy != nil && !d.checkRoleHierarchy(w, r, *input.Hierarchy) {
				return
			}

			role, err := d.Roles.Update(r.Context(), id, input)
			if err != nil {
				respondRoleMutationErr(w, log, "Failed to update role", "UPDATE_ERROR", err)
				return
			}

			// Immediately invalidate auth sessions/JWT versions for all users
			// holding this role when permissions or hierarchy change so revoked
			// privileges take effect without waiting for JWT expiry.
			if input.Permissions != nil || input.Hierarchy != nil {
				if roleUsers, uErr := d.Roles.Users(r.Context(), id); uErr == nil && len(roleUsers) > 0 {
					uids := make([]string, 0, len(roleUsers))
					for _, u := range roleUsers {
						uids = append(uids, u.ID)
					}
					d.invalidateRoleMutationUsers(r.Context(), uids)
				} else if uErr != nil {
					safeRoleID := strings.ReplaceAll(strings.ReplaceAll(id, "\r", ""), "\n", "")
					log.Warn("Failed to list role members for auth invalidation after role update", "roleId", safeRoleID, "error", uErr)
				}
			}

			p := principal(r)
			d.Audit.FromRequest(r, p.UserID, p.Username, "update", "roles", role.ID, map[string]any{
				"roleName": role.Name, "updates": input.FieldNames(),
			})
			log.Info(fmt.Sprintf("Role updated: %s", role.Name),
				"roleId", role.ID, "updatedBy", p.Username, "userId", p.UserID)
			respond.Success(w, role)
		})

		// DELETE /api/roles/:id
		r.With(d.Auth.Authorize("settings.update")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			existing, ok := d.loadRoleByIDOrRespond(w, r, log, id)
			if !ok || !d.checkRoleHierarchy(w, r, existing.Hierarchy) {
				return
			}
			if !d.checkAssignablePermissions(w, r, existing.Permissions, "Cannot delete a role with permissions you do not hold") {
				return
			}
			if err := d.Roles.Delete(r.Context(), id); err != nil {
				respondRoleMutationErr(w, log, "Failed to delete role", "DELETE_ERROR", err)
				return
			}

			p := principal(r)
			d.Audit.FromRequest(r, p.UserID, p.Username, "delete", "roles", id, nil)
			safeRoleID := strings.ReplaceAll(strings.ReplaceAll(id, "\r", ""), "\n", "")
			log.Info("Role deleted", "roleId", safeRoleID, "deletedBy", p.Username, "userId", p.UserID)
			respond.OK(w, "Role deleted successfully")
		})

		// GET /api/roles/:id/users
		r.With(d.Auth.Authorize("settings.read")).Get("/{id}/users", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			roleUsers, err := d.Roles.Users(r.Context(), id)
			if err != nil {
				log.Error("Failed to get role users", "error", err)
				if errors.Is(err, roles.ErrNotFound) {
					respond.NotFound(w, "Role")
					return
				}
				fetchError(w, "role users")
				return
			}
			respond.Success(w, roleUsers)
		})

		// PUT /api/roles/:id/users
		r.With(d.Auth.Authorize("settings.update")).Put("/{id}/users", func(w http.ResponseWriter, r *http.Request) {
			d.handleRoleUsersMutation(w, r, log, true)
		})

		// DELETE /api/roles/:id/users
		r.With(d.Auth.Authorize("settings.update")).Delete("/{id}/users", func(w http.ResponseWriter, r *http.Request) {
			d.handleRoleUsersMutation(w, r, log, false)
		})
	})
}
