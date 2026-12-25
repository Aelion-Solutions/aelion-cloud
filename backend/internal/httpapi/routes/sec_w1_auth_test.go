package routes

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func seedTestAPIKey(env *routeTestEnv, userID, roleID, roleSlug string, keyPerms []byte) string {
	rawKey, prefix := auth.GenerateAPIKey()
	env.db.onRow("GetActiveAPIKeyByHash", db.ApiKey{
		ID:          "k-" + prefix,
		Name:        "test-key",
		KeyPrefix:   prefix,
		KeyHash:     auth.HashAPIKey(rawKey),
		UserID:      userID,
		Permissions: keyPerms,
		IsActive:    true,
	}, nil)
	env.db.onRow("GetUserWithRoleByID", db.GetUserWithRoleByIDRow{
		ID:          userID,
		Username:    userID,
		Email:       userID + "@example.com",
		RoleID:      &roleID,
		RoleSlug:    &roleSlug,
		Permissions: []byte(`["*"]`),
		IsActive:    true,
	}, nil)
	env.db.onExec("TouchAPIKey", 1, nil)
	return "aelion_" + rawKey
}

// TestSecW1Auth_P02_APIKeyPrivilegeEscalationAndOutranks verifies P0-2:
// - Empty and legacy non-dotted permissions are rejected at creation time.
// - Stored empty/legacy API keys receive ZERO permissions (never inherit owner's '*').
// - Explicit wildcard ['*'] admin keys and scoped keys continue working.
// - Cross-user POST/DELETE /api/users/api-keys enforces checkOutranksUser.
func TestSecW1Auth_P02_APIKeyPrivilegeEscalationAndOutranks(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterUsers(api)
		env.deps.RegisterAuth(api)
	})

	adminRoleID := "r-admin"
	devRoleID := "r-dev"
	opRoleID := "r-op"
	now := time.Now().UTC()

	t.Run("rejects empty and legacy permissions on self and admin API key creation", func(t *testing.T) {
		adminTok := env.adminToken()
		badBodies := []map[string]any{
			{"name": "empty-arr", "permissions": []string{}},
			{"name": "omitted-perms"},
			{"name": "legacy-perms", "permissions": []string{"read", "write"}},
			{"name": "wildcard-resource", "permissions": []string{"servers.*"}},
		}
		for _, body := range badBodies {
			recSelf := doReq(r, http.MethodPost, "/api/users/me/api-keys", adminTok, body)
			assert.Equal(t, http.StatusBadRequest, recSelf.Code, "self create body=%v", body)
			recAdmin := doReq(r, http.MethodPost, "/api/users/api-keys", adminTok, body)
			assert.Equal(t, http.StatusBadRequest, recAdmin.Code, "admin create body=%v", body)
		}
	})

	t.Run("scoped API key with api_keys.create cannot escalate via empty perms or wildcard", func(t *testing.T) {
		scopedKey := seedTestAPIKey(env, "admin-1", adminRoleID, "admin", []byte(`["api_keys.create","servers.read"]`))

		recEmpty := doReq(r, http.MethodPost, "/api/users/me/api-keys", "", map[string]any{
			"name": "esc-empty", "permissions": []string{},
		}, [2]string{"X-API-Key", scopedKey})
		assert.Equal(t, http.StatusBadRequest, recEmpty.Code)

		recStar := doReq(r, http.MethodPost, "/api/users/me/api-keys", "", map[string]any{
			"name": "esc-star", "permissions": []string{"*"},
		}, [2]string{"X-API-Key", scopedKey})
		assert.Equal(t, http.StatusBadRequest, recStar.Code)

		// Legitimate sub-scoped creation still succeeds.
		env.db.onRow("CreateAPIKey", db.ApiKey{
			ID: "k-sub", Name: "sub", KeyPrefix: "12345678",
			Permissions: []byte(`["servers.read"]`), UserID: "admin-1", CreatedAt: now,
		}, nil)
		recOK := doReq(r, http.MethodPost, "/api/users/me/api-keys", "", map[string]any{
			"name": "sub", "permissions": []string{"servers.read"},
		}, [2]string{"X-API-Key", scopedKey})
		assert.Equal(t, http.StatusCreated, recOK.Code)
	})

	t.Run("stored empty or legacy API key owned by admin gets zero permissions while explicit ['*'] works", func(t *testing.T) {
		emptyKey := seedTestAPIKey(env, "admin-1", adminRoleID, "admin", []byte(`[]`))
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/users", "", nil, [2]string{"X-API-Key", emptyKey}).Code)

		legacyKey := seedTestAPIKey(env, "admin-1", adminRoleID, "admin", []byte(`["read","write"]`))
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/users", "", nil, [2]string{"X-API-Key", legacyKey}).Code)

		// Explicit wildcard admin key continues working 100%.
		starKey := seedTestAPIKey(env, "admin-1", adminRoleID, "admin", []byte(`["*"]`))
		env.db.onRows("ListUsersWithRole", []db.ListUsersWithRoleRow{}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users", "", nil, [2]string{"X-API-Key", starKey}).Code)
	})

	t.Run("non-admin with api_keys.manage_all cannot create or delete admin/peer keys (checkOutranksUser)", func(t *testing.T) {
		devTok := env.sign("dev-1", "developer", devRoleID, "api_keys.manage_all", "users.read")

		env.db.onRowFn("GetUserByID", func(args ...any) (any, error) {
			switch args[0] {
			case "admin-1":
				return db.User{ID: "admin-1", Username: "admin", RoleID: &adminRoleID, IsActive: true}, nil
			case "dev-2":
				return db.User{ID: "dev-2", Username: "dev2", RoleID: &devRoleID, IsActive: true}, nil
			case "op-1":
				return db.User{ID: "op-1", Username: "op1", RoleID: &opRoleID, IsActive: true}, nil
			default:
				return nil, pgx.ErrNoRows
			}
		})

		// Cannot mint API key for administrator or peer developer.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/users/api-keys", devTok, map[string]any{
			"name": "takeover", "userId": "admin-1", "permissions": []string{"users.read"},
		}).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/users/api-keys", devTok, map[string]any{
			"name": "peer-key", "userId": "dev-2", "permissions": []string{"users.read"},
		}).Code)

		// Can mint API key for lower-ranked operator.
		env.db.onRow("CreateAPIKey", db.ApiKey{
			ID: "k-op", Name: "op-key", KeyPrefix: "abcd1234",
			Permissions: []byte(`["users.read"]`), UserID: "op-1", CreatedAt: now,
		}, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/users/api-keys", devTok, map[string]any{
			"name": "op-key", "userId": "op-1", "permissions": []string{"users.read"},
		}).Code)

		// Cannot delete administrator's or peer developer's API key.
		env.db.onRow("GetAPIKeyByID", db.ApiKey{ID: "k-adm", Name: "AdminKey", UserID: "admin-1"}, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/users/api-keys/k-adm", devTok, nil).Code)

		env.db.onRow("GetAPIKeyByID", db.ApiKey{ID: "k-peer", Name: "PeerKey", UserID: "dev-2"}, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/users/api-keys/k-peer", devTok, nil).Code)

		// Can delete lower-ranked operator's API key.
		env.db.onRow("GetAPIKeyByID", db.ApiKey{ID: "k-op", Name: "op-key", UserID: "op-1"}, nil)
		env.db.onExec("DeleteAPIKey", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/users/api-keys/k-op", devTok, nil).Code)
	})
}

// TestSecW1Auth_P03_BackupExportRestoreRequiresWildcardAndValidatesRoles verifies P0-3:
// - Non-admin with settings.update is rejected with 403 on GET /api/backup/full and POST /api/backup/restore.
// - Scoped API key with only settings.update is rejected with 403.
// - Admin attempting to restore malicious role (wildcard '*', reserved slug, hierarchy >= 1000) gets 400 INVALID_BACKUP.
// - Legitimate admin export & restore still succeed.
func TestSecW1Auth_P03_BackupExportRestoreRequiresWildcardAndValidatesRoles(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterBackup(api) })

	devTok := env.devToken() // holds settings.update, lacks '*'
	adminTok := env.adminToken()

	backupPayload := map[string]any{
		"backup": map[string]any{
			"version":    "2.0",
			"exportedAt": time.Now().UTC().Format(time.RFC3339),
			"roles": []any{
				map[string]any{
					"id": "r-pwn", "name": "Pwn", "slug": "pwn",
					"permissions": []string{"*"}, "hierarchy": 999,
				},
			},
		},
		"options": map[string]any{"restoreRoles": true},
	}

	// Non-admin with settings.update blocked from both full export and restore.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/backup/full", devTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/backup/restore", devTok, backupPayload).Code)

	// Scoped API key owned by admin with only settings.update also blocked.
	scopedKey := seedTestAPIKey(env, "admin-1", "r-admin", "admin", []byte(`["settings.update"]`))
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/backup/full", "", nil, [2]string{"X-API-Key", scopedKey}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/backup/restore", "", backupPayload, [2]string{"X-API-Key", scopedKey}).Code)

	// Even full admin cannot inject wildcard '*' role via backup restore -> 400 INVALID_BACKUP.
	recInj := doReq(r, http.MethodPost, "/api/backup/restore", adminTok, backupPayload)
	assert.Equal(t, http.StatusBadRequest, recInj.Code)
	assert.Contains(t, recInj.Body.String(), "INVALID_BACKUP")

	// Legitimate admin full export and safe custom role restore succeed.
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/backup/full", adminTok, nil).Code)
	safePayload := map[string]any{
		"backup": map[string]any{
			"version":    "2.0",
			"exportedAt": time.Now().UTC().Format(time.RFC3339),
			"roles": []any{
				map[string]any{
					"id": "r-support", "name": "Support", "slug": "support",
					"permissions": []string{"servers.read"}, "hierarchy": 120,
				},
			},
		},
		"options": map[string]any{"restoreRoles": true},
	}
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/backup/restore", adminTok, safePayload).Code)
}

// TestSecW1Auth_P04_InteractiveSessionRequiredForAccountAndSFTP verifies P0-4:
//   - Scoped or even wildcard API keys cannot access /users/me/sftp*, PUT /users/me,
//     PUT /users/me/password, /users/me/sessions*, /users/me/avatar*, or /2fa/*.
//   - GET /api/auth/me (used by aecli whoami / auth status / doctor) and GET /api/users/me
//     continue working for API keys with properly scoped permissions.
func TestSecW1Auth_P04_InteractiveSessionRequiredForAccountAndSFTP(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterAuth(api)
		env.deps.RegisterUsers(api)
		env.deps.RegisterTwoFactor(api)
	})

	adminRoleID := "r-admin"
	env.db.onRow("GetUserByID", db.User{
		ID: "admin-1", Username: "admin", Email: "admin@example.com",
		RoleID: &adminRoleID, Permissions: []byte(`["*"]`), IsActive: true,
	}, nil)

	// Read-only API key owned by an admin.
	roKey := seedTestAPIKey(env, "admin-1", adminRoleID, "admin", []byte(`["servers.read"]`))
	keyHdr := [2]string{"X-API-Key", roKey}

	blockedRoutes := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/users/me/sftp", nil},
		{http.MethodPost, "/api/users/me/sftp", nil},
		{http.MethodPost, "/api/users/me/sftp/rotate", nil},
		{http.MethodDelete, "/api/users/me/sftp", nil},
		{http.MethodPut, "/api/users/me", map[string]any{"email": "pwned@example.com"}},
		{http.MethodPut, "/api/users/me/password", map[string]any{"currentPassword": "OldPassword123!", "newPassword": "NewPassword123!"}},
		{http.MethodGet, "/api/users/me/sessions", nil},
		{http.MethodDelete, "/api/users/me/sessions/s1", nil},
		{http.MethodDelete, "/api/users/me/sessions", nil},
		{http.MethodPost, "/api/users/me/avatar", "x"},
		{http.MethodDelete, "/api/users/me/avatar", nil},
		{http.MethodGet, "/api/2fa/status", nil},
		{http.MethodPost, "/api/2fa/setup", nil},
		{http.MethodPost, "/api/2fa/verify", map[string]any{"code": "123456"}},
		{http.MethodPost, "/api/2fa/disable", map[string]any{"password": "OldPassword123!", "code": "123456"}},
		{http.MethodPost, "/api/2fa/regenerate-backup", map[string]any{"code": "123456"}},
	}

	for _, tc := range blockedRoutes {
		rec := doReq(r, tc.method, tc.path, "", tc.body, keyHdr)
		assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s must reject API key with 403", tc.method, tc.path)
	}

	// GET /api/auth/me (aecli whoami / auth status / doctor) MUST keep working for API keys.
	recAuthMe := doReq(r, http.MethodGet, "/api/auth/me", "", nil, keyHdr)
	assert.Equal(t, http.StatusOK, recAuthMe.Code)
	assert.Contains(t, recAuthMe.Body.String(), `"servers.read"`)

	// GET /api/users/me (read-only profile) also keeps working and scopes returned permissions to key scope.
	recUsersMe := doReq(r, http.MethodGet, "/api/users/me", "", nil, keyHdr)
	assert.Equal(t, http.StatusOK, recUsersMe.Code)
	assert.Contains(t, recUsersMe.Body.String(), `"servers.read"`)
	assert.NotContains(t, recUsersMe.Body.String(), `"*"`)

	// Interactive JWT session continues working on SFTP and 2FA status.
	adminTok := env.adminToken()
	env.db.onRow("GetSftpCredentials", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/me/sftp", adminTok, nil).Code)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/2fa/status", adminTok, nil).Code)
}

// TestSecW1Auth_P09_RoleHierarchyAndLastAdminGuard verifies P0-9:
// - Lower-hierarchy users cannot assign/remove equal-or-higher users on PUT/DELETE /roles/{id}/users.
// - Lower-hierarchy users cannot delete higher-hierarchy custom roles on DELETE /roles/{id}.
// - The last active administrator cannot be demoted, stripped, disabled, or deleted.
func TestSecW1Auth_P09_RoleHierarchyAndLastAdminGuard(t *testing.T) {
	env := newRouteTestEnv(t)
	env.deps.Roles = roles.NewService(env.store)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterRoles(api)
		env.deps.RegisterUsers(api)
	})

	now := time.Now().UTC()
	adminRole := db.Role{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []byte(`["*"]`), Hierarchy: 1000, IsSystem: true, CreatedAt: now, UpdatedAt: now}
	highCustom := db.Role{ID: "r-high", Slug: "senior", Name: "Senior", Permissions: []byte(`["servers.read"]`), Hierarchy: 500, CreatedAt: now, UpdatedAt: now}
	devRole := db.Role{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []byte(`["settings.read","settings.update","users.update","users.delete"]`), Hierarchy: 300, CreatedAt: now, UpdatedAt: now}
	lowCustom := db.Role{ID: "r-low", Slug: "helper", Name: "Helper", Permissions: []byte(`["servers.read"]`), Hierarchy: 120, CreatedAt: now, UpdatedAt: now}

	env.db.onRows("ListRoles", []db.Role{adminRole, highCustom, devRole, lowCustom}, nil)
	env.db.onRows("CountUsersByRole", []db.CountUsersByRoleRow{}, nil)
	env.db.onRowFn("GetRoleByID", func(args ...any) (any, error) {
		switch args[0] {
		case "r-admin":
			return adminRole, nil
		case "r-high":
			return highCustom, nil
		case "r-dev":
			return devRole, nil
		case "r-low":
			return lowCustom, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	adminRoleID := "r-admin"
	lowRoleID := "r-low"
	adminSlug := "admin"
	env.db.onRowFn("GetUserByID", func(args ...any) (any, error) {
		switch args[0] {
		case "admin-1":
			return db.User{ID: "admin-1", Username: "admin", RoleID: &adminRoleID, IsActive: true}, nil
		case "admin-2":
			return db.User{ID: "admin-2", Username: "admin2", RoleID: &adminRoleID, IsActive: true}, nil
		case "helper-1":
			return db.User{ID: "helper-1", Username: "helper", RoleID: &lowRoleID, IsActive: true}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	devTok := env.devToken()
	adminTok := env.adminToken()

	// Developer (300) cannot delete higher-hierarchy custom role (500).
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/roles/r-high", devTok, nil).Code)

	// Developer (300) cannot demote administrator via PUT /roles/r-low/users or strip via DELETE /roles/r-admin/users.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/roles/r-low/users", devTok, map[string]any{
		"userIds": []string{"admin-1"},
	}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/roles/r-admin/users", devTok, map[string]any{
		"userIds": []string{"admin-1"},
	}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/roles/r-low/users", devTok, map[string]any{
		"userIds": []string{"admin-1"},
	}).Code)

	// Last-active-admin guard: with only ONE active admin (admin-1), even an admin cannot strip/demote/disable/delete them.
	env.db.onRows("ListUsersWithRole", []db.ListUsersWithRoleRow{
		{ID: "admin-1", Username: "admin", RoleID: &adminRoleID, RoleSlug: &adminSlug, IsActive: true},
		{ID: "helper-1", Username: "helper", RoleID: &lowRoleID, IsActive: true},
	}, nil)

	recStrip := doReq(r, http.MethodDelete, "/api/roles/r-admin/users", adminTok, map[string]any{"userIds": []string{"admin-1"}})
	assert.Equal(t, http.StatusForbidden, recStrip.Code)
	assert.Contains(t, recStrip.Body.String(), "LAST_ADMIN_PROTECTED")

	recDemote := doReq(r, http.MethodPut, "/api/roles/r-low/users", adminTok, map[string]any{"userIds": []string{"admin-1"}})
	assert.Equal(t, http.StatusForbidden, recDemote.Code)
	assert.Contains(t, recDemote.Body.String(), "LAST_ADMIN_PROTECTED")

	recDisable := doReq(r, http.MethodPut, "/api/users/admin-1", adminTok, map[string]any{"isActive": false})
	assert.Equal(t, http.StatusForbidden, recDisable.Code)
	assert.Contains(t, recDisable.Body.String(), "LAST_ADMIN_PROTECTED")

	recRoleDown := doReq(r, http.MethodPut, "/api/users/admin-1", adminTok, map[string]any{"roleId": "r-low"})
	assert.Equal(t, http.StatusForbidden, recRoleDown.Code)
	assert.Contains(t, recRoleDown.Body.String(), "LAST_ADMIN_PROTECTED")

	recDel := doReq(r, http.MethodDelete, "/api/users/admin-1", adminTok, nil)
	assert.Equal(t, http.StatusForbidden, recDel.Code)
	assert.Contains(t, recDel.Body.String(), "LAST_ADMIN_PROTECTED")

	// When a second active admin exists, demoting one of them is allowed and revokes their JWT immediately!
	env.db.onRows("ListUsersWithRole", []db.ListUsersWithRoleRow{
		{ID: "admin-1", Username: "admin", RoleID: &adminRoleID, RoleSlug: &adminSlug, IsActive: true},
		{ID: "admin-2", Username: "admin2", RoleID: &adminRoleID, RoleSlug: &adminSlug, IsActive: true},
	}, nil)
	env.db.onExec("RemoveUsersFromRole", 1, nil)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/roles/r-admin/users", adminTok, map[string]any{"userIds": []string{"admin-2"}}).Code)
	assert.GreaterOrEqual(t, auth.UserAuthVersion(t.Context(), env.rdb, "admin-2"), int64(1))

	// Reassigning an admin to the admin role itself preserves admin count (no false positive).
	env.db.onRows("ListUsersWithRole", []db.ListUsersWithRoleRow{
		{ID: "admin-1", Username: "admin", RoleID: &adminRoleID, RoleSlug: &adminSlug, IsActive: true},
	}, nil)
	env.db.onRow("UpdateUser", db.User{ID: "admin-1", Username: "admin", RoleID: &adminRoleID, IsActive: true}, nil)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/users/admin-1", adminTok, map[string]any{"role": "admin"}).Code)

	// DB error during last-admin check fails closed with 500 instead of silently allowing strip.
	env.db.onRows("ListUsersWithRole", nil, assert.AnError)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/roles/r-admin/users", adminTok, map[string]any{"userIds": []string{"admin-1"}}).Code)
}

// TestSecW1Auth_P010_DisabledUserRevocationAndP2CookiePreservation verifies P0-10 & P2-27 & CLI logout:
// - Disabling a user via PUT /api/users/{id} immediately revokes their active JWT.
// - Disabled user's refresh token returns 401 ACCOUNT_DISABLED and clears the cookie.
// - POST /api/auth/cli/logout revokes CLI refresh tokens without requiring CSRF cookie.
func TestSecW1Auth_P010_DisabledUserRevocationAndCLILogout(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterAuth(api)
		env.deps.RegisterUsers(api)
	})

	opRoleID := "r-op"
	opTok := env.opToken()
	adminTok := env.adminToken()

	// Operator JWT initially succeeds on /api/auth/me.
	env.db.onRow("GetUserByID", db.User{
		ID: "op-1", Username: "op-1", Email: "op@example.com",
		RoleID: &opRoleID, Permissions: []byte(`[]`), IsActive: true,
	}, nil)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/auth/me", opTok, nil).Code)

	// Admin disables op-1 via PUT /api/users/op-1.
	env.db.onRow("UpdateUser", db.User{
		ID: "op-1", Username: "op-1", Email: "op@example.com",
		RoleID: &opRoleID, Permissions: []byte(`[]`), IsActive: false,
	}, nil)
	recDisable := doReq(r, http.MethodPut, "/api/users/op-1", adminTok, map[string]any{"isActive": false})
	assert.Equal(t, http.StatusOK, recDisable.Code)

	// Operator's existing JWT is IMMEDIATELY rejected with 401 TOKEN_REVOKED.
	recAfter := doReq(r, http.MethodGet, "/api/auth/me", opTok, nil)
	assert.Equal(t, http.StatusUnauthorized, recAfter.Code)
	assert.Contains(t, recAfter.Body.String(), "TOKEN_REVOKED")

	// Disabled user attempting to refresh gets 401 ACCOUNT_DISABLED and cleared cookie.
	env.db.onRow("GetRefreshTokenByToken", db.RefreshToken{
		ID: "rt-op", UserID: "op-1", FamilyID: "fam-op",
		ExpiresAt: time.Now().Add(time.Hour), IsRevoked: false,
	}, nil)
	env.db.onRow("GetUserByID", db.User{
		ID: "op-1", Username: "op-1", RoleID: &opRoleID, IsActive: false,
	}, nil)
	recRef := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil,
		&http.Cookie{Name: auth.RefreshTokenCookie, Value: "op-refresh"})
	assert.Equal(t, http.StatusUnauthorized, recRef.Code)
	assert.Contains(t, recRef.Body.String(), "ACCOUNT_DISABLED")

	// CLI logout works with Bearer JWT (no CSRF required), rejects API key with 403.
	env.db.onRow("GetRefreshTokenByToken", db.RefreshToken{
		ID: "rt-adm", UserID: "admin-1", FamilyID: "fam-adm", ExpiresAt: time.Now().Add(time.Hour),
	}, nil)
	env.db.onExec("RevokeRefreshTokenByToken", 1, nil)
	recCLILogout := doReq(r, http.MethodPost, "/api/auth/cli/logout", adminTok, map[string]any{
		"refreshToken": "cli-refresh-tok",
	})
	assert.Equal(t, http.StatusOK, recCLILogout.Code)

	apiKey := seedTestAPIKey(env, "admin-1", "r-admin", "admin", []byte(`["*"]`))
	recCLIKey := doReq(r, http.MethodPost, "/api/auth/cli/logout", "", nil, [2]string{"X-API-Key", apiKey})
	assert.Equal(t, http.StatusForbidden, recCLIKey.Code)

	// ACCOUNT_LOCKED maps to 429 Too Many Requests.
	recLock := httptest.NewRecorder()
	writeLoginError(recLock, common.Err("locked", "ACCOUNT_LOCKED"))
	assert.Equal(t, http.StatusTooManyRequests, recLock.Code)

	// Verify2FA returns 401 ACCOUNT_DISABLED when account disabled mid-challenge.
	totpKey, err := totp.Generate(totp.GenerateOpts{Issuer: "Aelion", AccountName: "off@example.com"})
	require.NoError(t, err)
	encSecret, err := env.deps.Cipher.Encrypt(totpKey.Secret())
	require.NoError(t, err)
	require.NoError(t, env.mr.Set("2fa:pending:tok-disabled", "op-1"))
	env.db.onRow("GetUserByID", db.User{
		ID: "op-1", Username: "op-1", RoleID: &opRoleID, IsActive: false,
		TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
	}, nil)
	validCode, err := totp.GenerateCode(totpKey.Secret(), time.Now())
	require.NoError(t, err)
	rec2FADis := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
		"twoFactorToken": "tok-disabled", "totpCode": validCode,
	})
	assert.Equal(t, http.StatusUnauthorized, rec2FADis.Code)
	assert.Contains(t, rec2FADis.Body.String(), "ACCOUNT_DISABLED")
}

// startSecW1FakePgPool serves simple-protocol BEGIN/COMMIT + ClaimRefreshToken/CreateRefreshToken
// so POST /api/auth/refresh can exercise full rotation and Set-Cookie flags end-to-end.
func startSecW1FakePgPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				b := pgproto3.NewBackend(c, c)
				for {
					msg, rerr := b.ReceiveStartupMessage()
					if rerr != nil {
						return
					}
					if _, ok := msg.(*pgproto3.SSLRequest); ok {
						_, _ = c.Write([]byte{'N'})
						continue
					}
					break
				}
				b.Send(&pgproto3.AuthenticationOk{})
				b.Send(&pgproto3.ParameterStatus{Name: "server_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
				b.Send(&pgproto3.ParameterStatus{Name: "DateStyle", Value: "ISO, MDY"})
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if b.Flush() != nil {
					return
				}
				txStatus := byte('I')
				for {
					msg, rerr := b.Receive()
					if rerr != nil {
						return
					}
					switch m := msg.(type) {
					case *pgproto3.Terminate:
						return
					case *pgproto3.Query:
						q := strings.TrimSpace(m.String)
						upper := strings.ToUpper(q)
						switch {
						case strings.HasPrefix(upper, "BEGIN"):
							txStatus = 'T'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("BEGIN")})
						case strings.HasPrefix(upper, "COMMIT"):
							txStatus = 'I'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("COMMIT")})
						case strings.HasPrefix(upper, "ROLLBACK"):
							txStatus = 'I'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("ROLLBACK")})
						case strings.Contains(q, "CreateRefreshToken"):
							ts := []byte("2026-01-01 00:00:00Z")
							b.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{
								{Name: []byte("id"), DataTypeOID: 25},
								{Name: []byte("token"), DataTypeOID: 25},
								{Name: []byte("user_id"), DataTypeOID: 25},
								{Name: []byte("family_id"), DataTypeOID: 25},
								{Name: []byte("expires_at"), DataTypeOID: 1184},
								{Name: []byte("ip_address"), DataTypeOID: 25},
								{Name: []byte("user_agent"), DataTypeOID: 25},
								{Name: []byte("device_name"), DataTypeOID: 25},
								{Name: []byte("last_used_at"), DataTypeOID: 1184},
								{Name: []byte("is_revoked"), DataTypeOID: 16},
								{Name: []byte("created_at"), DataTypeOID: 1184},
							}})
							b.Send(&pgproto3.DataRow{Values: [][]byte{
								[]byte("rt-next"), []byte("h-next"), []byte("admin-1"), []byte("fam-1"),
								ts, nil, nil, nil, ts, []byte("f"), ts,
							}})
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
						default:
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("UPDATE 1")})
						}
						b.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
						if b.Flush() != nil {
							return
						}
					}
				}
			}(conn)
		}
	}()

	cfg, err := pgxpool.ParseConfig("postgres://test@" + ln.Addr().String() + "/test?sslmode=disable")
	require.NoError(t, err)
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		pool.Close()
		_ = ln.Close()
		<-done
	})
	return pool
}

// TestSecW1Auth_P227_RefreshDoesNotUpgradeSessionCookie verifies P2-27:
// - Refreshing a rememberMe=false session keeps the refresh cookie a session cookie (no Expires).
// - Refreshing a rememberMe=true session preserves the persistent cookie Expires.
func TestSecW1Auth_P227_RefreshDoesNotUpgradeSessionCookie(t *testing.T) {
	env := newRouteTestEnv(t)
	pool := startSecW1FakePgPool(t)
	st := &store.Store{Pool: pool, Queries: env.store.Queries}
	env.deps.Users = users.NewService(st, env.rdb, env.cfg, env.rolesSvc, env.deps.Settings, env.deps.Cipher)

	r := env.router(func(api chi.Router) { env.deps.RegisterAuth(api) })

	now := time.Now().UTC()
	roleID := "r-admin"
	env.db.onRow("GetUserByID", db.User{
		ID: "admin-1", Username: "admin", Email: "admin@example.com",
		RoleID: &roleID, Permissions: []byte(`["*"]`), IsActive: true,
	}, nil)

	findRefreshCookie := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == auth.RefreshTokenCookie {
				return c
			}
		}
		return nil
	}

	// Non-remembered session: Redis records remember=0 -> rotated cookie MUST NOT have Expires!
	require.NoError(t, env.mr.Set("session:remember:fam-session", "0"))
	env.db.onRow("GetRefreshTokenByToken", db.RefreshToken{
		ID: "rt-s", UserID: "admin-1", FamilyID: "fam-session",
		CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute), IsRevoked: false,
	}, nil)
	recSess := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil,
		&http.Cookie{Name: auth.RefreshTokenCookie, Value: "sess-refresh"})
	require.Equal(t, http.StatusOK, recSess.Code, recSess.Body.String())
	sessCookie := findRefreshCookie(recSess)
	require.NotNil(t, sessCookie)
	assert.True(t, sessCookie.Expires.IsZero(), "non-remembered refresh cookie must remain a session cookie without Expires")

	// Remembered session: Redis records remember=1 -> rotated cookie preserves Expires!
	require.NoError(t, env.mr.Set("session:remember:fam-persist", "1"))
	env.db.onRow("GetRefreshTokenByToken", db.RefreshToken{
		ID: "rt-p", UserID: "admin-1", FamilyID: "fam-persist",
		CreatedAt: now, ExpiresAt: now.Add(7 * 24 * time.Hour), IsRevoked: false,
	}, nil)
	recPersist := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil,
		&http.Cookie{Name: auth.RefreshTokenCookie, Value: "persist-refresh"})
	require.Equal(t, http.StatusOK, recPersist.Code, recPersist.Body.String())
	persistCookie := findRefreshCookie(recPersist)
	require.NotNil(t, persistCookie)
	assert.False(t, persistCookie.Expires.IsZero(), "remembered refresh cookie must retain persistent Expires")
}
