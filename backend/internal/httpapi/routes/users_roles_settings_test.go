package routes

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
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

func buildAvatarMultipart(t *testing.T, fieldName, filename, contentType string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if fieldName != "" {
		hdr := make(textproto.MIMEHeader)
		hdr.Set("Content-Disposition", `form-data; name="`+fieldName+`"; filename="`+filename+`"`)
		hdr.Set("Content-Type", contentType)
		part, err := mw.CreatePart(hdr)
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, mw.Close())
	return &buf, mw.FormDataContentType()
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	return buf.Bytes()
}

func TestUsersRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	// Use DB-backed roles.Service so PermissionCategoriesWithPermissions can query mockDB.
	env.deps.Roles = roles.NewService(env.store)
	r := env.router(func(api chi.Router) { env.deps.RegisterUsers(api) })
	adminTok := env.adminToken()
	devTok := env.devToken()

	now := time.Now().UTC()
	roleID := "r-admin"
	roleSlug := "admin"
	roleName := "Admin"
	roleHier := int32(1000)
	opRoleID := "r-op"
	opSlug := "operator"
	opHier := int32(200)
	pwHash := bcryptHash(t, "OldPassword123!")

	adminRole := db.Role{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []byte(`["*"]`), Hierarchy: 1000, IsSystem: true}
	devRole := db.Role{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []byte(`["users.read","users.create","users.update","users.delete","api_keys.read","api_keys.create","api_keys.delete","api_keys.manage_all","servers.read"]`), Hierarchy: 300}
	opRole := db.Role{ID: "r-op", Slug: "operator", Name: "Operator", Permissions: []byte(`["servers.read"]`), Hierarchy: 200}
	env.db.onRows("ListRoles", []db.Role{adminRole, devRole, opRole}, nil)
	env.db.onRow("UpdateUserAvatar", db.User{ID: "admin-1", Username: "admin"}, nil)
	env.db.onRow("UpsertSftpCredentials", db.UserSftpCredential{UserID: "admin-1", Enabled: true}, nil)
	env.db.onRowFn("GetRoleByID", func(args ...any) (any, error) {
		switch args[0] {
		case "r-admin":
			return adminRole, nil
		case "r-dev":
			return devRole, nil
		case "r-op":
			return opRole, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRowFn("GetRoleBySlug", func(args ...any) (any, error) {
		switch args[0] {
		case "admin":
			return adminRole, nil
		case "developer":
			return devRole, nil
		case "operator":
			return opRole, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	adminRow := db.GetUserWithRoleByIDRow{
		ID: "admin-1", Username: "admin", Email: "admin@example.com", PasswordHash: pwHash,
		RoleID: &roleID, Permissions: []byte(`["*"]`), IsActive: true, CreatedAt: now, UpdatedAt: now,
		RoleSlug: &roleSlug, RoleName: &roleName, RoleHierarchy: &roleHier,
	}

	t.Run("self profile, email, password, sessions, and avatar", func(t *testing.T) {
		env.db.onRow("GetUserWithRoleByID", adminRow, nil)
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", Email: "admin@example.com", PasswordHash: pwHash, RoleID: &roleID, IsActive: true}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/me", adminTok, nil).Code)

		// Email update validation & success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/me", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/me", adminTok, map[string]any{"email": "bad"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/me", adminTok, map[string]any{}).Code)
		env.db.onRow("EmailInUseByOther", false, nil)
		env.db.onExec("UpdateUserEmail", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/users/me", adminTok, map[string]any{"email": "new@example.com"}).Code)

		// Password change immediately revokes pre-change JWTs (P0-10); re-sign with bumped AuthVersion.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/me/password", adminTok, map[string]any{"currentPassword": "x", "newPassword": "short"}).Code)
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", PasswordHash: pwHash, IsActive: true}, nil)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodPut, "/api/users/me/password", adminTok, map[string]any{"currentPassword": "wrong", "newPassword": "NewPassword123!"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/users/me/password", adminTok, map[string]any{"currentPassword": "OldPassword123!", "newPassword": "NewPassword123!"}).Code)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/users/me/sessions", adminTok, nil).Code)

		refreshAdminTok := func() string {
			ver := auth.UserAuthVersion(t.Context(), env.rdb, "admin-1")
			tok, err := auth.SignAccessToken(testJWTSecret, auth.Claims{
				UserID: "admin-1", Username: "admin-1", Role: "admin", RoleID: "r-admin",
				Permissions: []string{"*"}, AuthVersion: ver,
			}, time.Hour)
			require.NoError(t, err)
			return tok
		}
		adminTok = refreshAdminTok()

		// Sessions list and single-session revoke (404 & 200).
		env.db.onRows("ListUserSessions", []db.RefreshToken{{ID: "s1", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/me/sessions", adminTok, nil).Code)
		env.db.onExec("RevokeSessionByIDAndUser", 0, nil)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/users/me/sessions/missing", adminTok, nil).Code)
		env.db.onExec("RevokeSessionByIDAndUser", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/users/me/sessions/s1", adminTok, nil).Code)
		// Revoke-all now runs under the per-user refresh advisory lock, so it
		// needs a transaction and fails cleanly under the offline test pool, like
		// refresh-token rotation above. Its success path is covered by the
		// users-service tests; the auth-version bump -> 401 is covered by the
		// password-change case above.
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/me/sessions", adminTok, nil).Code)
		adminTok = refreshAdminTok()

		// Avatar upload validation (non-multipart, missing file, invalid bytes) + delete.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/me/avatar", adminTok, "not-multipart").Code)

		emptyBuf, emptyCT := buildAvatarMultipart(t, "", "", "", nil)
		reqNoFile := httptest.NewRequest(http.MethodPost, "/api/users/me/avatar", emptyBuf)
		reqNoFile.Header.Set("Content-Type", emptyCT)
		reqNoFile.Header.Set("Authorization", "Bearer "+adminTok)
		recNoFile := httptest.NewRecorder()
		r.ServeHTTP(recNoFile, reqNoFile)
		assert.Equal(t, http.StatusBadRequest, recNoFile.Code)

		badBuf, badCT := buildAvatarMultipart(t, "avatar", "bad.png", "image/png", []byte("not-a-png"))
		reqBad := httptest.NewRequest(http.MethodPost, "/api/users/me/avatar", badBuf)
		reqBad.Header.Set("Content-Type", badCT)
		reqBad.Header.Set("Authorization", "Bearer "+adminTok)
		recBad := httptest.NewRecorder()
		r.ServeHTTP(recBad, reqBad)
		assert.Equal(t, http.StatusBadRequest, recBad.Code)

		pngBuf, pngCT := buildAvatarMultipart(t, "avatar", "pic.png", "image/png", tinyPNG(t))
		reqPNG := httptest.NewRequest(http.MethodPost, "/api/users/me/avatar", pngBuf)
		reqPNG.Header.Set("Content-Type", pngCT)
		reqPNG.Header.Set("Authorization", "Bearer "+adminTok)
		recPNG := httptest.NewRecorder()
		r.ServeHTTP(recPNG, reqPNG)
		assert.Equal(t, http.StatusOK, recPNG.Code)

		avatarPath := "/uploads/avatars/old.png"
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", AvatarUrl: &avatarPath, RoleID: &roleID, IsActive: true}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/users/me/avatar", adminTok, nil).Code)
	})

	t.Run("API keys self & admin endpoints", func(t *testing.T) {
		env.db.onRows("ListAPIKeysByUser", []db.ApiKey{{ID: "k1", Name: "CI", KeyPrefix: "abcd1234", Permissions: []byte(`["servers.read"]`), CreatedAt: now}}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/me/api-keys", adminTok, nil).Code)

		env.db.onRows("ListPermissionCategories", []db.PermissionCategory{{ID: "c1", Slug: "users", Name: "Users", SortOrder: 1}}, nil)
		env.db.onRows("ListPermissionsByCategorySort", []db.Permission{{ID: "p1", Category: "users", Key: "users.read", Label: "Read"}, {ID: "p2", Category: "users", Key: "servers.delete", Label: "Del"}}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/me/api-key-permissions", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/me/api-key-permissions", devTok, nil).Code)

		// Validation & ungrantable permission check on create.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/me/api-keys", adminTok, map[string]any{"name": ""}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/me/api-keys", adminTok, map[string]any{"name": "k", "expiresAt": "not-a-date"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/me/api-keys", devTok, map[string]any{"name": "k", "permissions": []string{"*"}}).Code)

		env.db.onRow("CreateAPIKey", db.ApiKey{ID: "k1", Name: "Deploy", KeyPrefix: "abcd1234", Permissions: []byte(`["users.read"]`), CreatedAt: now}, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/users/me/api-keys", adminTok, map[string]any{
			"name": "Deploy", "permissions": []string{"users.read"}, "expiresAt": "2028-01-01",
		}).Code)

		env.db.onRow("GetAPIKeyByIDAndUser", db.ApiKey{ID: "k1", Name: "Deploy", UserID: "admin-1"}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/users/me/api-keys/k1", adminTok, nil).Code)

		// Admin API key management.
		env.db.onRows("ListAllAPIKeysWithUser", []db.ListAllAPIKeysWithUserRow{
			{ID: "k1", Name: "Deploy", KeyPrefix: "abcd1234", Permissions: []byte(`["*"]`), UserID: "admin-1", UserUsername: "admin", UserEmail: "admin@example.com", IsActive: true, CreatedAt: now},
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/api-keys", adminTok, nil).Code)

		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/users/api-keys", adminTok, map[string]any{"name": "k", "userId": "missing", "permissions": []string{"servers.read"}}).Code)
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", Email: "admin@example.com"}, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/users/api-keys", adminTok, map[string]any{"name": "AdminKey", "permissions": []string{"*"}, "expiresAt": "2028-01-01T00:00:00Z"}).Code)

		env.db.onRow("GetAPIKeyByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/users/api-keys/missing", adminTok, nil).Code)
		env.db.onRow("GetAPIKeyByID", db.ApiKey{ID: "k1", Name: "AdminKey", UserID: "admin-1"}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/users/api-keys/k1", adminTok, nil).Code)
	})

	t.Run("SFTP self endpoints with nil guard and service wired", func(t *testing.T) {
		origSFTP := env.deps.SFTP
		env.deps.SFTP = nil
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/me/sftp", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/users/me/sftp", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/users/me/sftp/rotate", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/me/sftp", adminTok, nil).Code)
		env.deps.SFTP = origSFTP

		env.db.onRow("GetSftpCredentials", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/me/sftp", adminTok, nil).Code)
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", IsActive: true}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/users/me/sftp", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/users/me/sftp", adminTok, nil).Code)
	})

	t.Run("Users CRUD, parseUpdateUserBody validation, and hierarchy guards", func(t *testing.T) {
		env.db.onRows("ListUsersWithRole", []db.ListUsersWithRoleRow{
			{ID: "admin-1", Username: "admin", Email: "admin@example.com", RoleID: &roleID, RoleSlug: &roleSlug, IsActive: true, CreatedAt: now, UpdatedAt: now},
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users", adminTok, nil).Code)
		env.db.onRow("GetUserWithRoleByID", adminRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/users/admin-1", adminTok, nil).Code)

		// Create validation + hierarchy guard + success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users", adminTok, map[string]any{"username": "ab", "email": "bad", "password": "123"}).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/users", devTok, map[string]any{
			"username": "newadmin", "email": "na@example.com", "password": "Password123!", "role": "admin",
		}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users", devTok, map[string]any{
			"username": "newbad", "email": "nb@example.com", "password": "Password123!", "role": "nonexistent",
		}).Code)

		env.db.onRow("UsernameOrEmailExists", false, nil)
		env.db.onRow("CreateUser", db.User{ID: "u-new", Username: "newop", Email: "op@example.com", RoleID: &opRoleID, IsActive: true, CreatedAt: now, UpdatedAt: now}, nil)
		env.db.onRow("GetUserWithRoleByID", db.GetUserWithRoleByIDRow{
			ID: "u-new", Username: "newop", Email: "op@example.com", RoleID: &opRoleID,
			RoleSlug: &opSlug, RoleHierarchy: &opHier, IsActive: true, CreatedAt: now, UpdatedAt: now,
		}, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/users", devTok, map[string]any{
			"username": "newop", "email": "op@example.com", "password": "Password123!", "roleId": "r-op",
		}).Code)

		// Update validation branches via parseUpdateUserBody.
		badUpdates := []map[string]any{
			{"username": "a"},
			{"email": "bad"},
			{"password": "short"},
			{"firstName": strings.Repeat("x", 101)},
			{"lastName": strings.Repeat("y", 101)},
			{"permissions": "not-array"},
			{"isActive": "not-bool"},
		}
		for _, body := range badUpdates {
			assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/u-new", adminTok, body).Code)
		}

		// Developer cannot modify admin (outrank check -> 403), can update operator (200).
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", RoleID: &roleID}, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/users/admin-1", devTok, map[string]any{"firstName": "A"}).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/users/admin-1", devTok, nil).Code)

		env.db.onRow("GetUserByID", db.User{ID: "u-new", Username: "newop", RoleID: &opRoleID}, nil)
		env.db.onRow("UsernameInUseByOther", false, nil)
		env.db.onRow("EmailInUseByOther", false, nil)
		env.db.onRow("UpdateUser", db.User{ID: "u-new", Username: "newop2", Email: "op2@example.com", RoleID: &opRoleID, IsActive: true}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/users/u-new", devTok, map[string]any{
			"username": "newop2", "email": "op2@example.com", "password": "NewPassword123!",
			"firstName": "First", "lastName": "Last", "roleId": "r-op", "permissions": []string{"users.read"}, "isActive": true,
		}).Code)

		// User deletion now reassigns owned resources and deletes the account in
		// one transaction, so it fails cleanly under the offline test pool; the
		// reassign-then-delete success path is covered by the users-service tests.
		env.db.onExec("DeleteUser", 1, nil)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/u-new", devTok, nil).Code)
	})
}

func TestRolesRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	// Use DB-backed roles.Service so Create/Update/Delete/Users/AssignUsers/RemoveUsers exercise full routes.
	env.deps.Roles = roles.NewService(env.store)
	r := env.router(func(api chi.Router) { env.deps.RegisterRoles(api) })
	adminTok := env.adminToken()
	devTok := env.devToken()
	now := time.Now().UTC()

	adminRole := db.Role{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []byte(`["*"]`), Hierarchy: 1000, IsSystem: true, CreatedAt: now, UpdatedAt: now}
	devRole := db.Role{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []byte(`["settings.read","settings.update"]`), Hierarchy: 300, CreatedAt: now, UpdatedAt: now}
	customRole := db.Role{ID: "r-custom", Slug: "custom", Name: "Custom", Permissions: []byte(`["settings.read"]`), Hierarchy: 150, CreatedAt: now, UpdatedAt: now}

	env.db.onRowFn("GetRoleByID", func(args ...any) (any, error) {
		switch args[0] {
		case "r-admin":
			return adminRole, nil
		case "r-dev":
			return devRole, nil
		case "r-custom":
			return customRole, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRowFn("GetRoleBySlug", func(args ...any) (any, error) {
		switch args[0] {
		case "admin":
			return adminRole, nil
		case "developer":
			return devRole, nil
		case "custom":
			return customRole, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})

	t.Run("GET list, permissions, categories, and by id/slug", func(t *testing.T) {
		env.db.onRows("ListRoles", []db.Role{adminRole, devRole, customRole}, nil)
		env.db.onRows("CountUsersByRole", []db.CountUsersByRoleRow{}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/roles", adminTok, nil).Code)

		env.db.onRows("ListPermissionsBySort", []db.Permission{{ID: "p1", Key: "settings.read", Label: "Read"}}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/roles/permissions", adminTok, nil).Code)

		env.db.onRows("ListPermissionCategories", []db.PermissionCategory{{ID: "c1", Slug: "general", Name: "General"}}, nil)
		env.db.onRows("ListPermissionsByCategorySort", []db.Permission{{ID: "p1", Category: "general", Key: "settings.read"}}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/roles/permission-categories", adminTok, nil).Code)

		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/roles/r-custom", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/roles/custom", adminTok, nil).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/roles/missing", adminTok, nil).Code)
	})

	t.Run("POST, PUT, DELETE /api/roles and hierarchy/grantable guards", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/roles", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/roles", adminTok, map[string]any{"name": ""}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/roles", adminTok, map[string]any{"name": "Hi", "hierarchy": 1000}).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/roles", devTok, map[string]any{"name": "Peer", "hierarchy": 300}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/roles", devTok, map[string]any{"name": "Esc", "hierarchy": 100, "permissions": []string{"*"}}).Code)

		env.db.onRow("CountUsersWithRoleID", int64(0), nil)
		env.db.onRow("CreateRole", customRole, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/roles", devTok, map[string]any{
			"name": "Helper", "slug": "helper", "hierarchy": 150, "permissions": []string{"settings.read"},
		}).Code)

		// Update validation, not found, hierarchy guard, and success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/roles/r-custom", adminTok, map[string]any{"hierarchy": 0}).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/roles/missing", adminTok, map[string]any{"name": "X"}).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/roles/r-admin", devTok, map[string]any{"name": "X"}).Code)
		env.db.onRow("UpdateRole", customRole, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/roles/r-custom", devTok, map[string]any{"name": "Custom2", "hierarchy": 160}).Code)

		// Delete not found, system role rejected, custom role deleted.
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/roles/missing", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/roles/r-admin", adminTok, nil).Code)
		env.db.onRow("CountUsersWithRoleID", int64(0), nil)
		env.db.onExec("DeleteRole", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/roles/r-custom", adminTok, nil).Code)
	})

	t.Run("role users GET, PUT, DELETE", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/roles/missing/users", adminTok, nil).Code)
		env.db.onRows("ListUsersByRoleID", []db.ListUsersByRoleIDRow{{ID: "u1", Username: "bob", Email: "b@example.com"}}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/roles/r-custom/users", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/roles/r-custom/users", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/roles/missing/users", adminTok, map[string]any{"userIds": []string{"u1"}}).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/roles/r-admin/users", devTok, map[string]any{"userIds": []string{"u1"}}).Code)
		customRoleID := "r-custom"
		env.db.onRowFn("GetUserByID", func(args ...any) (any, error) {
			if len(args) > 0 && (args[0] == "u1" || args[0] == "u2") {
				return db.User{ID: args[0].(string), Username: args[0].(string), RoleID: &customRoleID, IsActive: true}, nil
			}
			return nil, pgx.ErrNoRows
		})
		env.db.onExec("AssignUsersToRole", 2, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/roles/r-custom/users", devTok, map[string]any{"userIds": []string{"u1", "u2"}}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/roles/r-custom/users", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/roles/missing/users", adminTok, map[string]any{"userIds": []string{"u1"}}).Code)
		env.db.onExec("RemoveUsersFromRole", 1, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/roles/r-custom/users", adminTok, map[string]any{"userIds": []string{"u1"}}).Code)
	})
}

func TestSettingsRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterSettings(api) })
	adminTok := env.adminToken()

	t.Run("isSettingValue helper", func(t *testing.T) {
		assert.True(t, isSettingValue("s"))
		assert.True(t, isSettingValue(float64(1)))
		assert.True(t, isSettingValue(true))
		assert.True(t, isSettingValue(map[string]any{}))
		assert.True(t, isSettingValue([]any{}))
		assert.False(t, isSettingValue(nil))
	})

	t.Run("public, all, history, and category read endpoints", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/settings/public", "", nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/settings", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/settings/history?key=ui.theme&category=ui&limit=25", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodGet, "/api/settings/category/invalid", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/settings/category/ui", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/settings/roles", adminTok, nil).Code)

		env.db.onRows("ListSettings", nil, errors.New("db fail"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/settings", adminTok, nil).Code)
		env.db.onRows("ListSettings", []db.SystemSetting{}, nil)
	})

	t.Run("PUT /api/settings/roles, category, and single key", func(t *testing.T) {
		env.db.onRow("UpsertSetting", db.SystemSetting{ID: "s1", Key: "k", Value: "v"}, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/roles", adminTok, map[string]any{"badKey": []string{}}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/roles", adminTok, map[string]any{"viewerPermissions": "not-array"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/settings/roles", adminTok, map[string]any{"viewerPermissions": []string{"servers.read"}}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/category/invalid", adminTok, map[string]any{"settings": map[string]any{}}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/category/ui", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/category/ui", adminTok, map[string]any{"settings": map[string]any{"theme": nil}}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/settings/category/ui", adminTok, map[string]any{"settings": map[string]any{"theme": "dark"}}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/ui.theme", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/settings/ui.theme", adminTok, map[string]any{"value": "dark"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/settings/plugins.customSources", adminTok, map[string]any{"value": []any{}}).Code)
	})

	t.Run("POST /api/settings/test-email validation and config guards", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/settings/test-email", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/settings/test-email", adminTok, map[string]any{"email": "bad"}).Code)

		// Mail disabled by default.
		recDis := doReq(r, http.MethodPost, "/api/settings/test-email", adminTok, map[string]any{"to": "ops@example.com"})
		assert.Equal(t, http.StatusBadRequest, recDis.Code)
		assert.Contains(t, recDis.Body.String(), "MAIL_DISABLED")

		// Mail enabled but host/user empty -> MAIL_NOT_CONFIGURED.
		env.db.onRows("ListSettingsByCategory", []db.SystemSetting{
			{Key: "mail.enabled", Value: "true", Type: "boolean", Category: "mail"},
		}, nil)
		recCfg := doReq(r, http.MethodPost, "/api/settings/test-email", adminTok, map[string]any{"email": "ops@example.com"})
		assert.Equal(t, http.StatusBadRequest, recCfg.Code)
		assert.Contains(t, recCfg.Body.String(), "MAIL_NOT_CONFIGURED")
	})

	t.Run("GET /api/settings/database/info detects URL types and handles errors", func(t *testing.T) {
		for _, tc := range []struct {
			url, want string
		}{
			{"postgresql://u:p@localhost/db", "postgresql"},
			{"mysql://u:p@localhost/db", "mysql"},
			{"mongodb://u:p@localhost/db", "mongodb"},
			{"file:local.db", "sqlite"},
		} {
			env.cfg.Database.URL = tc.url
			env.db.onRow("CountUsers", int64(2), nil)
			env.db.onRow("CountServers", int64(3), nil)
			env.db.onRow("CountNodes", int64(1), nil)
			env.db.onRow("CountTemplates", int64(4), nil)
			env.db.onRow("CountServerGroups", int64(1), nil)
			rec := doReq(r, http.MethodGet, "/api/settings/database/info", adminTok, nil)
			assert.Equal(t, http.StatusOK, rec.Code)
			var out struct {
				Data struct {
					Type string `json:"type"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
			assert.Equal(t, tc.want, out.Data.Type)
		}

		env.db.onRow("CountUsers", nil, errors.New("db err"))
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/settings/database/info", adminTok, nil).Code)
	})
}
