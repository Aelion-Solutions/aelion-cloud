package routes

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestScopedAdminAPIKeyAndHierarchyRolePrivilegeEscalationBlocked(t *testing.T) {
	env := newRouteTestEnv(t)

	// Configure roles with distinct hierarchies and permission sets, including
	// an interactive manager role (hierarchy 500) that holds ONLY user/role
	// management permissions (NOT servers.*) and a lower-hierarchy role (400)
	// that holds servers.*.
	roleList := []db.Role{
		{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []byte(`["*"]`), Hierarchy: 1000, IsSystem: true},
		{ID: "r-mgr", Slug: "user-manager", Name: "User Manager", Permissions: []byte(`["users.read","users.create","users.update","settings.read","settings.update"]`), Hierarchy: 500},
		{ID: "r-srv", Slug: "server-power", Name: "Server Power", Permissions: []byte(`["servers.*","nodes.read"]`), Hierarchy: 400},
		{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []byte(`["servers.read","servers.delete","nodes.read"]`), Hierarchy: 300, IsSystem: true},
		{ID: "r-viewer", Slug: "viewer", Name: "Viewer", Permissions: []byte(`["servers.read"]`), Hierarchy: 100, IsSystem: true, IsDefault: true},
	}
	env.db.onRows("ListRoles", roleList, nil)
	env.db.onRows("CountUsersByRole", []db.CountUsersByRoleRow{}, nil)
	env.db.onRowFn("GetRoleByID", func(args ...any) (any, error) {
		id := args[0].(string)
		for _, r := range roleList {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, pgx.ErrNoRows
	})
	env.db.onRowFn("UpdateRole", func(args ...any) (any, error) {
		return db.Role{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []byte(`["servers.read"]`), Hierarchy: 300}, nil
	})
	env.db.onRow("CountUsersWithRoleID", int64(1), nil)
	env.db.onRows("ListUsersByRoleID", []db.ListUsersByRoleIDRow{
		{ID: "u-dev-member", Username: "devmember", Email: "devmember@example.com", CreatedAt: time.Now().UTC()},
	}, nil)

	// Rewire Roles service to DB-backed instance so PUT /api/roles/{id} updates
	// and lists role members cleanly.
	dbRoles := roles.NewService(env.store)
	env.deps.Roles = dbRoles
	env.deps.Auth = auth.NewMiddleware(env.cfg, env.store, dbRoles, env.deps.Audit)
	env.deps.Auth.AttachRedis(env.rdb)

	adminRoleID := "r-admin"
	adminSlug := "admin"
	mgrRoleID := "r-mgr"
	mgrSlug := "user-manager"
	devRoleID := "r-dev"
	srvRoleID := "r-srv"

	usersByID := map[string]db.User{
		"admin-1": {ID: "admin-1", Username: "admin", Email: "admin@example.com", RoleID: &adminRoleID, IsActive: true},
		"mgr-1":   {ID: "mgr-1", Username: "mgr", Email: "mgr@example.com", RoleID: &mgrRoleID, IsActive: true},
		"dev-1":   {ID: "dev-1", Username: "dev", Email: "dev@example.com", RoleID: &devRoleID, IsActive: true},
		"srv-1":   {ID: "srv-1", Username: "srvop", Email: "srvop@example.com", RoleID: &srvRoleID, IsActive: true},
	}
	env.db.onRowFn("GetUserByID", func(args ...any) (any, error) {
		if u, ok := usersByID[args[0].(string)]; ok {
			return u, nil
		}
		return nil, pgx.ErrNoRows
	})
	env.db.onRowFn("GetUserWithRoleByID", func(args ...any) (any, error) {
		id := args[0].(string)
		switch id {
		case "admin-1":
			return db.GetUserWithRoleByIDRow{ID: "admin-1", Username: "admin", IsActive: true, RoleID: &adminRoleID, RoleSlug: &adminSlug}, nil
		case "mgr-1":
			return db.GetUserWithRoleByIDRow{ID: "mgr-1", Username: "mgr", IsActive: true, RoleID: &mgrRoleID, RoleSlug: &mgrSlug}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	// Register scoped admin-owned API keys.
	keyCreate := "aelion_scopedcreatekey1234567890"
	keyUpdate := "aelion_scopedupdatekey1234567890"
	keySettings := "aelion_scopedsettingskey12345678"
	apiKeys := map[string]db.ApiKey{
		auth.HashAPIKey(auth.StripAPIKeyPrefix(keyCreate)):   {ID: "k1", UserID: "admin-1", Permissions: []byte(`["users.create"]`), IsActive: true},
		auth.HashAPIKey(auth.StripAPIKeyPrefix(keyUpdate)):   {ID: "k2", UserID: "admin-1", Permissions: []byte(`["users.update"]`), IsActive: true},
		auth.HashAPIKey(auth.StripAPIKeyPrefix(keySettings)): {ID: "k3", UserID: "admin-1", Permissions: []byte(`["settings.update"]`), IsActive: true},
	}
	env.db.onRowFn("GetActiveAPIKeyByHash", func(args ...any) (any, error) {
		if k, ok := apiKeys[args[0].(string)]; ok {
			return k, nil
		}
		return nil, pgx.ErrNoRows
	})

	r := env.router(func(api chi.Router) {
		env.deps.RegisterUsers(api)
		env.deps.RegisterRoles(api)
	})

	t.Run("admin API key scoped to users.create cannot create user with developer role or default viewer role", func(t *testing.T) {
		rec := doReq(r, http.MethodPost, "/api/users", "", map[string]any{
			"username": "escalated",
			"email":    "esc@example.com",
			"password": "StrongPassword123!",
			"role":     "developer",
		}, [2]string{"X-API-Key", keyCreate})
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())

		// Even omitting role (falling back to default viewer role with servers.read) is blocked.
		recDefault := doReq(r, http.MethodPost, "/api/users", "", map[string]any{
			"username": "escalated2",
			"email":    "esc2@example.com",
			"password": "StrongPassword123!",
		}, [2]string{"X-API-Key", keyCreate})
		assert.Equal(t, http.StatusForbidden, recDefault.Code, "body=%s", recDefault.Body.String())
	})

	t.Run("admin API key scoped to users.update cannot modify or reset password of developer user", func(t *testing.T) {
		rec := doReq(r, http.MethodPut, "/api/users/dev-1", "", map[string]any{
			"password": "TakenOverPassword123!",
		}, [2]string{"X-API-Key", keyUpdate})
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	})

	t.Run("admin API key scoped to settings.update cannot assign users into developer role", func(t *testing.T) {
		rec := doReq(r, http.MethodPut, "/api/roles/r-dev/users", "", map[string]any{
			"userIds": []string{"dev-1"},
		}, [2]string{"X-API-Key", keySettings})
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	})

	t.Run("interactive higher-hierarchy user lacking target permissions cannot assign/modify lower-hierarchy privileged role", func(t *testing.T) {
		mgrTok := env.sign("mgr-1", "user-manager", "r-mgr", "users.read", "users.create", "users.update", "settings.read", "settings.update")

		// Creating user with lower-hierarchy role (400 < 500) holding servers.* -> 403.
		recCreate := doReq(r, http.MethodPost, "/api/users", mgrTok, map[string]any{
			"username": "newpower",
			"email":    "newpower@example.com",
			"password": "StrongPassword123!",
			"roleId":   "r-srv",
		})
		assert.Equal(t, http.StatusForbidden, recCreate.Code, "body=%s", recCreate.Body.String())

		// Modifying user holding servers.* -> 403.
		recUpdateUser := doReq(r, http.MethodPut, "/api/users/srv-1", mgrTok, map[string]any{
			"password": "TakenOverPassword123!",
		})
		assert.Equal(t, http.StatusForbidden, recUpdateUser.Code, "body=%s", recUpdateUser.Body.String())

		// Assigning user into role holding servers.* -> 403.
		recAssign := doReq(r, http.MethodPut, "/api/roles/r-srv/users", mgrTok, map[string]any{
			"userIds": []string{"dev-1"},
		})
		assert.Equal(t, http.StatusForbidden, recAssign.Code, "body=%s", recAssign.Body.String())

		// Editing or deleting role holding servers.* -> 403.
		recEditRole := doReq(r, http.MethodPut, "/api/roles/r-srv", mgrTok, map[string]any{
			"name": "Hijacked",
		})
		assert.Equal(t, http.StatusForbidden, recEditRole.Code, "body=%s", recEditRole.Body.String())

		recDelRole := doReq(r, http.MethodDelete, "/api/roles/r-srv", mgrTok, nil)
		assert.Equal(t, http.StatusForbidden, recDelRole.Code, "body=%s", recDelRole.Body.String())
	})

	t.Run("PUT /api/roles/{id} invalidates auth versions of existing role members immediately", func(t *testing.T) {
		adminTok := env.adminToken()
		beforeVer := auth.UserAuthVersion(context.Background(), env.rdb, "u-dev-member")
		require.Equal(t, int64(0), beforeVer)

		rec := doReq(r, http.MethodPut, "/api/roles/r-dev", adminTok, map[string]any{
			"permissions": []string{"servers.read"},
		})
		assert.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

		afterVer := auth.UserAuthVersion(context.Background(), env.rdb, "u-dev-member")
		assert.Greater(t, afterVer, beforeVer, "role permission update must bump member auth version immediately")
	})
}
