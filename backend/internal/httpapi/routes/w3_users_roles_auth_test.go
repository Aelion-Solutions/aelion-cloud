package routes

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/setuptoken"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func w3ReqWithJWT(t *testing.T, env *routeTestEnv, token string) *http.Request {
	t.Helper()
	var captured *http.Request
	h := env.deps.Auth.Authenticate(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		captured = r
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, captured)
	return captured
}

func w3ReqWithAPIKey(t *testing.T, env *routeTestEnv, rawKey string) *http.Request {
	t.Helper()
	var captured *http.Request
	h := env.deps.Auth.Authenticate(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		captured = r
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-API-Key", rawKey)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, captured)
	return captured
}

func w3ResetPermissionCategoryCache(t *testing.T, env *routeTestEnv, rSvc *roles.Service) {
	t.Helper()
	// SeedPermissions invalidates the package-level categoriesCache in services/roles
	// without needing access to unexported fields.
	env.db.onExec("UpsertPermissionCategory", 1, nil)
	env.db.onExec("UpsertPermissionDefinition", 1, nil)
	env.db.onRow("DeletePermissionDefinitionsNotIn", int64(0), nil)
	env.db.onRow("DeletePermissionCategoriesNotIn", int64(0), nil)
	require.NoError(t, rSvc.SeedPermissions(context.Background()))
}

func startFakeSMTPServer(t *testing.T) (host string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				w := bufio.NewWriter(c)
				r := bufio.NewScanner(c)
				writeLine := func(s string) {
					_, _ = w.WriteString(s + "\r\n")
					_ = w.Flush()
				}
				writeLine("220 localhost ESMTP test")
				inData := false
				for r.Scan() {
					line := r.Text()
					if inData {
						if line == "." {
							inData = false
							writeLine("250 2.0.0 Ok")
						}
						continue
					}
					upper := strings.ToUpper(line)
					switch {
					case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
						writeLine("250 localhost")
					case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"), strings.HasPrefix(upper, "RSET"), strings.HasPrefix(upper, "NOOP"):
						writeLine("250 Ok")
					case upper == "DATA":
						inData = true
						writeLine("354 End data with <CR><LF>.<CR><LF>")
					case upper == "QUIT":
						writeLine("221 Bye")
						return
					default:
						writeLine("250 Ok")
					}
				}
			}(conn)
		}
	}()

	h, pStr, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	p, err := strconv.Atoi(pStr)
	require.NoError(t, err)
	return h, p
}

func TestW3UsersRoutesErrorsAndEdgeCases(t *testing.T) {
	dbErr := errors.New("db boom")

	t.Run("self endpoints service errors and bad json", func(t *testing.T) {
		env := newRouteTestEnv(t)
		r := env.router(func(api chi.Router) { env.deps.RegisterUsers(api) })
		adminTok := env.adminToken()

		env.db.onRow("GetUserByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/me", adminTok, nil).Code)

		env.db.onRow("GetUserByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/me/avatar", adminTok, nil).Code)

		env.db.onRow("EmailInUseByOther", false, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/users/me", adminTok, map[string]any{"email": "a@example.com"}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/me/password", adminTok, "{bad").Code)

		env.db.onRows("ListUserSessions", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/me/sessions", adminTok, nil).Code)

		env.db.onExec("RevokeSessionByIDAndUser", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/me/sessions/s1", adminTok, nil).Code)

		env.db.onExec("RevokeAllUserTokens", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/me/sessions", adminTok, nil).Code)

		env.db.onRows("ListAPIKeysByUser", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/me/api-keys", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/me/api-keys", adminTok, "{bad").Code)
		env.db.onRow("CreateAPIKey", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/users/me/api-keys", adminTok, map[string]any{"name": "k1", "permissions": []string{"servers.read"}}).Code)

		env.db.onRow("GetAPIKeyByIDAndUser", db.ApiKey{ID: "k1", Name: "key", UserID: "admin-1"}, nil)
		env.db.onExec("DeleteAPIKey", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/me/api-keys/k1", adminTok, nil).Code)
	})

	t.Run("api-key-permissions filtering for wildcard, restricted, and error cases", func(t *testing.T) {
		env := newRouteTestEnv(t)
		dbRoles := roles.NewService(env.store)
		env.deps.Roles = dbRoles
		r := env.router(func(api chi.Router) { env.deps.RegisterUsers(api) })
		adminTok := env.adminToken()
		devTok := env.devToken()

		adminRole := db.Role{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []byte(`["*"]`), Hierarchy: 1000}
		devRole := db.Role{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []byte(`["api_keys.read","servers.read"]`), Hierarchy: 300}
		env.db.onRows("ListRoles", []db.Role{adminRole, devRole}, nil)

		// Category fetch error when cache is invalidated.
		w3ResetPermissionCategoryCache(t, env, dbRoles)
		env.db.onRows("ListPermissionCategories", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/me/api-key-permissions", adminTok, nil).Code)

		// Populate real categories & permissions so loop branches execute.
		w3ResetPermissionCategoryCache(t, env, dbRoles)
		env.db.onRows("ListPermissionCategories", []db.PermissionCategory{
			{Slug: "servers", Name: "Servers", SortOrder: 1},
			{Slug: "admin", Name: "Admin", SortOrder: 2},
		}, nil)
		env.db.onRows("ListPermissionsBySort", []db.Permission{
			{Key: "servers.read", Label: "Read", Category: "servers"},
			{Key: "admin.nuke", Label: "Nuke", Category: "admin"},
		}, nil)

		// Wildcard caller gets both categories.
		recAdmin := doReq(r, http.MethodGet, "/api/users/me/api-key-permissions", adminTok, nil)
		assert.Equal(t, http.StatusOK, recAdmin.Code)
		assert.Contains(t, recAdmin.Body.String(), "admin.nuke")

		// Non-wildcard caller gets only grantable permissions & categories with >=1 match.
		recDev := doReq(r, http.MethodGet, "/api/users/me/api-key-permissions", devTok, nil)
		assert.Equal(t, http.StatusOK, recDev.Code)
		assert.Contains(t, recDev.Body.String(), "servers.read")
		assert.NotContains(t, recDev.Body.String(), "admin.nuke")

		// Role lookup error in grantablePermissions.
		dbRoles.Invalidate()
		env.db.onRows("ListRoles", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/me/api-key-permissions", adminTok, nil).Code)
	})

	t.Run("sftp rotate happy path and sftp service error branches", func(t *testing.T) {
		env := newRouteTestEnv(t)
		r := env.router(func(api chi.Router) { env.deps.RegisterUsers(api) })
		adminTok := env.adminToken()

		// Rotate happy path.
		env.db.onRow("GetSftpCredentials", db.UserSftpCredential{UserID: "admin-1", Enabled: true}, nil)
		env.db.onRow("UpsertSftpCredentials", db.UserSftpCredential{UserID: "admin-1", Enabled: true}, nil)
		env.db.onRows("ListServers", []db.Server{}, nil)
		env.db.onRows("ListSftpNodeAccountsByUserID", []db.UserSftpNodeAccount{}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/users/me/sftp/rotate", adminTok, nil).Code)

		// Rotate when not enabled -> 400.
		env.db.onRow("GetSftpCredentials", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/me/sftp/rotate", adminTok, nil).Code)

		// GetAccount DB error -> 500.
		env.db.onRow("GetSftpCredentials", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/me/sftp", adminTok, nil).Code)

		// Enable DB error -> 500.
		env.db.onRow("UpsertSftpCredentials", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/users/me/sftp", adminTok, nil).Code)

		// Revoke DB error -> 500.
		env.db.onRows("ListSftpNodeAccountsByUserID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/me/sftp", adminTok, nil).Code)
	})

	t.Run("admin api-keys and user CRUD error paths", func(t *testing.T) {
		env := newRouteTestEnv(t)
		r := env.router(func(api chi.Router) { env.deps.RegisterUsers(api) })
		adminTok := env.adminToken()
		devTok := env.devToken()

		env.db.onRows("ListAllAPIKeysWithUser", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/api-keys", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/api-keys", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users/api-keys", devTok, map[string]any{"name": "k", "permissions": []string{"*"}}).Code)

		env.db.onRow("GetUserByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/users/api-keys", adminTok, map[string]any{"name": "k", "permissions": []string{"servers.read"}}).Code)

		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin"}, nil)
		env.db.onRow("CreateAPIKey", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/users/api-keys", adminTok, map[string]any{"name": "k", "permissions": []string{"servers.read"}}).Code)

		env.db.onRow("GetAPIKeyByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/api-keys/k1", adminTok, nil).Code)

		env.db.onRow("GetAPIKeyByID", db.ApiKey{ID: "k1", Name: "key", UserID: "u1"}, nil)
		env.db.onExec("DeleteAPIKey", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/users/api-keys/k1", adminTok, nil).Code)

		// GET /users and /users/:id errors
		env.db.onRows("ListUsersWithRole", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users", adminTok, nil).Code)

		env.db.onRow("GetUserByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/users/u1", adminTok, nil).Code)

		// POST /users invalid json, invalid username (400 not 500), ungrantable perm, service error
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users", adminTok, "{bad").Code)
		invalidUserRec := doReq(r, http.MethodPost, "/api/users", adminTok, map[string]any{
			"username": "qa-e2e-user", "email": "qa@example.com", "password": "Password123!", "role": "operator",
		})
		assert.Equal(t, http.StatusBadRequest, invalidUserRec.Code)
		assert.Contains(t, invalidUserRec.Body.String(), "INVALID_USERNAME")
		for _, code := range []string{"INVALID_USERNAME", "INVALID_EMAIL", "WEAK_PASSWORD"} {
			rec := httptest.NewRecorder()
			handleServiceErr(rec, common.Err("validation failed", code))
			assert.Equal(t, http.StatusBadRequest, rec.Code, "expected 400 for %s", code)
		}
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/users", devTok, map[string]any{
			"username": "newu", "email": "newu@example.com", "password": "Password123!", "permissions": []string{"*"},
		}).Code)
		env.db.onRow("GetUserByUsernameOrEmail", nil, pgx.ErrNoRows)
		env.db.onRow("CreateUser", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/users", adminTok, map[string]any{
			"username": "newu", "email": "newu@example.com", "password": "Password123!", "role": "operator",
		}).Code)

		// PUT /users/:id invalid json, ungrantable perm, role field, non-admin 404/500 target check, service err
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/u1", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/users/u1", devTok, map[string]any{"permissions": []string{"*"}}).Code)

		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/users/missing", devTok, map[string]any{"role": "viewer"}).Code)

		env.db.onRow("GetUserByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/users/u1", devTok, map[string]any{"role": "viewer"}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/users/u1", adminTok, map[string]any{"role": "viewer"}).Code)

		// DELETE /users/:id errors
		env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/users/missing", devTok, nil).Code)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/users/missing", adminTok, nil).Code)
	})

	t.Run("avatar upload oversized and service error", func(t *testing.T) {
		env := newRouteTestEnv(t)
		r := env.router(func(api chi.Router) { env.deps.RegisterUsers(api) })
		adminTok := env.adminToken()

		bigPayload := bytes.Repeat([]byte("a"), users.AvatarMaxBytes+10)
		bigBuf, bigCT := buildAvatarMultipart(t, "avatar", "big.png", "image/png", bigPayload)
		reqBig := httptest.NewRequest(http.MethodPost, "/api/users/me/avatar", bigBuf)
		reqBig.Header.Set("Content-Type", bigCT)
		reqBig.Header.Set("Authorization", "Bearer "+adminTok)
		recBig := httptest.NewRecorder()
		r.ServeHTTP(recBig, reqBig)
		assert.Equal(t, http.StatusBadRequest, recBig.Code)

		// UploadAvatar DB error path (use isolated temp working dir for avatar write? No: just clean up avatar path if needed, or chdir).
		t.Chdir(t.TempDir())
		env.db.onRow("GetUserByID", nil, dbErr)
		pngBuf, pngCT := buildAvatarMultipart(t, "avatar", "ok.png", "image/png", tinyPNG(t))
		reqErr := httptest.NewRequest(http.MethodPost, "/api/users/me/avatar", pngBuf)
		reqErr.Header.Set("Content-Type", pngCT)
		reqErr.Header.Set("Authorization", "Bearer "+adminTok)
		recErr := httptest.NewRecorder()
		r.ServeHTTP(recErr, reqErr)
		assert.Equal(t, http.StatusInternalServerError, recErr.Code)
	})

	t.Run("authz helper branches directly", func(t *testing.T) {
		env := newRouteTestEnv(t)
		dbRoles := roles.NewService(env.store)
		env.deps.Roles = dbRoles

		// grantablePermissions: nil principal, API key principal, RoleSlug fallback, DB error.
		reqNoPrincipal := httptest.NewRequest(http.MethodGet, "/", nil)
		gNil, err := env.deps.grantablePermissions(reqNoPrincipal)
		require.NoError(t, err)
		assert.Empty(t, gNil)

		rawKey := "aelion_test_w3_grantable"
		env.db.onRow("GetActiveAPIKeyByHash", db.ApiKey{
			ID: "ak-g1", UserID: "admin-1", KeyHash: auth.HashAPIKey(auth.StripAPIKeyPrefix(rawKey)), IsActive: true, Permissions: []byte(`["servers.read"]`),
		}, nil)
		adminSlug := "admin"
		adminRID := "r-admin"
		env.db.onRow("GetUserWithRoleByID", db.GetUserWithRoleByIDRow{
			ID: "admin-1", Username: "admin", RoleID: &adminRID, RoleSlug: &adminSlug,
			Permissions: []byte(`["*"]`), IsActive: true,
		}, nil)
		env.db.onExec("TouchAPIKey", 1, nil)
		apiKeyReq := w3ReqWithAPIKey(t, env, rawKey)
		gAPI, err := env.deps.grantablePermissions(apiKeyReq)
		require.NoError(t, err)
		assert.Contains(t, gAPI, "servers.read")

		env.db.onRows("ListRoles", []db.Role{{ID: "r-op", Slug: "operator", Permissions: []byte(`["nodes.read"]`), Hierarchy: 200}}, nil)
		slugTok := env.sign("op-slug", "operator", "", "servers.read")
		slugReq := w3ReqWithJWT(t, env, slugTok)
		gSlug, err := env.deps.grantablePermissions(slugReq)
		require.NoError(t, err)
		assert.Contains(t, gSlug, "nodes.read")

		// callerHierarchy: nil principal, unknown RoleID, RoleSlug hit, RoleSlug miss.
		assert.Equal(t, int32(0), env.deps.callerHierarchy(context.Background(), nil))
		assert.Equal(t, int32(0), env.deps.callerHierarchy(context.Background(), &auth.Principal{RoleID: "nope"}))
		assert.Equal(t, int32(200), env.deps.callerHierarchy(context.Background(), &auth.Principal{Role: "operator"}))
		assert.Equal(t, int32(0), env.deps.callerHierarchy(context.Background(), &auth.Principal{Role: "ghost"}))

		// checkAssignableUserRole: empty role passes; nil principal 401; DB err 500; wildcard passes.
		assert.True(t, env.deps.checkAssignableUserRole(httptest.NewRecorder(), reqNoPrincipal, users.UpdateInput{}))
		rec401 := httptest.NewRecorder()
		assert.False(t, env.deps.checkAssignableUserRole(rec401, reqNoPrincipal, users.UpdateInput{Role: "viewer"}))
		assert.Equal(t, http.StatusUnauthorized, rec401.Code)

		rec401Out := httptest.NewRecorder()
		assert.False(t, env.deps.checkOutranksUser(rec401Out, reqNoPrincipal, "u1"))
		assert.Equal(t, http.StatusUnauthorized, rec401Out.Code)

		// DB error in checkGrantable / checkAssignableUserRole / checkOutranksUser / checkRoleHierarchy.
		dbRoles.Invalidate()
		env.db.onRows("ListRoles", nil, dbErr)
		jwtReq := w3ReqWithJWT(t, env, env.devToken())

		recG := httptest.NewRecorder()
		assert.False(t, env.deps.checkGrantable(recG, jwtReq, []string{"servers.read"}))
		assert.Equal(t, http.StatusInternalServerError, recG.Code)

		recA := httptest.NewRecorder()
		assert.False(t, env.deps.checkAssignableUserRole(recA, jwtReq, users.UpdateInput{Role: "viewer"}))
		assert.Equal(t, http.StatusInternalServerError, recA.Code)

		recO := httptest.NewRecorder()
		assert.False(t, env.deps.checkOutranksUser(recO, jwtReq, "u1"))
		assert.Equal(t, http.StatusInternalServerError, recO.Code)

		recH := httptest.NewRecorder()
		assert.False(t, env.deps.checkRoleHierarchy(recH, jwtReq, 100))
		assert.Equal(t, http.StatusInternalServerError, recH.Code)

		// Wildcard bypass in checkRoleHierarchy & checkAssignableUserRole & checkOutranksUser.
		rawWCKey := "aelion_test_w3_wildcard"
		env.db.onRow("GetActiveAPIKeyByHash", db.ApiKey{
			ID: "ak-wc", UserID: "admin-1", KeyHash: auth.HashAPIKey(auth.StripAPIKeyPrefix(rawWCKey)), IsActive: true, Permissions: []byte(`["*"]`),
		}, nil)
		wcReq := w3ReqWithAPIKey(t, env, rawWCKey)
		assert.True(t, env.deps.checkRoleHierarchy(httptest.NewRecorder(), wcReq, 999))
		assert.True(t, env.deps.checkAssignableUserRole(httptest.NewRecorder(), wcReq, users.UpdateInput{Role: "admin"}))
		assert.True(t, env.deps.checkOutranksUser(httptest.NewRecorder(), wcReq, "u1"))
	})
}

func TestW3RolesRoutesErrorsAndEdgeCases(t *testing.T) {
	dbErr := errors.New("roles db error")
	env := newRouteTestEnv(t)
	dbRoles := roles.NewService(env.store)
	env.deps.Roles = dbRoles
	r := env.router(func(api chi.Router) { env.deps.RegisterRoles(api) })
	adminTok := env.adminToken()
	devTok := env.devToken()

	// List / permissions / permission-categories / get by idOrSlug DB errors.
	env.db.onRows("ListRoles", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/roles", adminTok, nil).Code)

	env.db.onRows("ListPermissionsByCategorySort", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/roles/permissions", adminTok, nil).Code)

	w3ResetPermissionCategoryCache(t, env, dbRoles)
	env.db.onRows("ListPermissionCategories", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/roles/permission-categories", adminTok, nil).Code)

	env.db.onRows("ListRoles", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/roles/r-op", adminTok, nil).Code)

	// Load roles into cache, then test ByID nil -> BySlug error by invalidating after first call.
	opRole := db.Role{ID: "r-op", Slug: "operator", Name: "Operator", Permissions: []byte(`["servers.read"]`), Hierarchy: 200}
	devRole := db.Role{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []byte(`["settings.read","settings.update","servers.read"]`), Hierarchy: 300}
	adminRole := db.Role{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []byte(`["*"]`), Hierarchy: 1000}

	listCalls := 0
	env.db.onRowsFn("ListRoles", func(_ ...any) (any, error) {
		listCalls++
		if listCalls == 1 {
			return []db.Role{adminRole, devRole, opRole}, nil
		}
		return nil, dbErr
	})
	dbRoles.Invalidate()
	// Also cover Create error (duplicate/DB error).
	env.db.onRow("GetRoleBySlug", opRole, nil)
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/roles", adminTok, map[string]any{
		"name": "Operator", "slug": "operator", "hierarchy": 150,
	}).Code)

	// PUT /roles/:id bad json, ByID error, ungrantable perm, hierarchy escalation, ErrNotFound, generic update err.
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/roles/r-op", adminTok, "{bad").Code)

	dbRoles.Invalidate()
	env.db.onRows("ListRoles", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/roles/r-op", adminTok, map[string]any{"name": "X"}).Code)

	dbRoles.Invalidate()
	env.db.onRows("ListRoles", []db.Role{adminRole, devRole, opRole}, nil)
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/roles/r-op", devTok, map[string]any{
		"permissions": []string{"*"},
	}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/roles/r-op", devTok, map[string]any{
		"hierarchy": 500,
	}).Code)

	env.db.onRow("GetRoleByID", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/roles/r-op", adminTok, map[string]any{"name": "X"}).Code)

	env.db.onRow("GetRoleByID", opRole, nil)
	env.db.onRow("UpdateRole", nil, dbErr)
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/roles/r-op", adminTok, map[string]any{"name": "X"}).Code)

	// GET /roles/:id/users DB error.
	env.db.onRow("GetRoleByID", opRole, nil)
	env.db.onRows("ListUsersByRoleID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/roles/r-op/users", adminTok, nil).Code)

	// PUT /roles/:id/users bad JSON, ByID error, ErrNotFound from AssignUsers, generic DB error from AssignUsers.
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/roles/r-op/users", adminTok, "{bad").Code)

	dbRoles.Invalidate()
	env.db.onRows("ListRoles", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/roles/r-op/users", adminTok, map[string]any{"userIds": []string{"u1"}}).Code)

	dbRoles.Invalidate()
	env.db.onRows("ListRoles", []db.Role{adminRole, devRole, opRole}, nil)
	env.db.onRow("GetRoleByID", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/roles/r-op/users", adminTok, map[string]any{"userIds": []string{"u1"}}).Code)

	env.db.onRow("GetRoleByID", opRole, nil)
	env.db.onExec("AssignUsersToRole", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/roles/r-op/users", adminTok, map[string]any{"userIds": []string{"u1"}}).Code)

	// DELETE /roles/:id/users bad JSON, generic DB error.
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/roles/r-op/users", adminTok, "{bad").Code)
	env.db.onRow("GetRoleByID", opRole, nil)
	env.db.onExec("RemoveUsersFromRole", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/roles/r-op/users", adminTok, map[string]any{"userIds": []string{"u1"}}).Code)
}

func TestW3TwoFactorRoutesErrorBranches(t *testing.T) {
	dbErr := errors.New("2fa db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterTwoFactor(api) })
	adminTok := env.adminToken()

	pwHash := bcryptHash(t, "SecretPass123!")
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Aelion", AccountName: "admin@example.com"})
	require.NoError(t, err)
	encSecret, err := env.deps.Cipher.Encrypt(key.Secret())
	require.NoError(t, err)
	// Codes expire with the 30s step, so generate one per request.
	validCode := func() string {
		code, genErr := totp.GenerateCode(key.Secret(), time.Now())
		require.NoError(t, genErr)
		return code
	}
	corruptSecret := "not-valid-ciphertext"

	// Status when GetSetting fails (is2FAEnforced returns false cleanly).
	env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin"}, nil)
	env.db.onRow("GetSetting", nil, dbErr)
	recStatus := doReq(r, http.MethodGet, "/api/2fa/status", adminTok, nil)
	assert.Equal(t, http.StatusOK, recStatus.Code)

	// Setup error branches: GetUserByID DB err, empty email (totp.Generate err), SetTwoFactorPending DB err.
	env.db.onRow("GetUserByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/setup", adminTok, nil).Code)

	env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", Email: ""}, nil)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/setup", adminTok, nil).Code)

	env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin", Email: "admin@example.com"}, nil)
	env.db.onExec("SetTwoFactorPending", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/setup", adminTok, nil).Code)
	env.db.onExec("SetTwoFactorPending", 1, nil)

	// Verify error branches: GetUserByID DB err, Decrypt err, EnableTwoFactor DB err.
	env.db.onRow("GetUserByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/verify", adminTok, map[string]any{"code": validCode()}).Code)

	env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorSecret: &corruptSecret}, nil)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/verify", adminTok, map[string]any{"code": validCode()}).Code)

	resetTOTPReplay := func() {
		auth.ResetTOTPStepForTest("admin-1")
		for _, k := range env.mr.Keys() {
			if strings.HasPrefix(k, "2fa:totp_step:") {
				env.mr.Del(k)
			}
		}
	}

	resetTOTPReplay()
	env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorSecret: &encSecret}, nil)
	env.db.onExec("EnableTwoFactor", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/verify", adminTok, map[string]any{"code": validCode()}).Code)

	// Disable error branches: 404, GetUserByID DB err, Decrypt err, DisableTwoFactor DB err.
	env.db.onRow("GetUserByID", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/2fa/disable", adminTok, map[string]any{"password": "SecretPass123!", "code": validCode()}).Code)

	env.db.onRow("GetUserByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/disable", adminTok, map[string]any{"password": "SecretPass123!", "code": validCode()}).Code)

	env.db.onRow("GetSetting", db.SystemSetting{Key: "security.twoFactorEnabled", Value: "false"}, nil)
	env.db.onRow("GetUserByID", db.User{ID: "admin-1", PasswordHash: pwHash, TwoFactorEnabled: true, TwoFactorSecret: &corruptSecret}, nil)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/disable", adminTok, map[string]any{"password": "SecretPass123!", "code": validCode()}).Code)

	resetTOTPReplay()
	env.db.onRow("GetUserByID", db.User{ID: "admin-1", PasswordHash: pwHash, TwoFactorEnabled: true, TwoFactorSecret: &encSecret}, nil)
	env.db.onExec("DisableTwoFactor", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/disable", adminTok, map[string]any{"password": "SecretPass123!", "code": validCode()}).Code)

	// Regenerate backup error branches: GetUserByID DB err, Decrypt err, UpdateTwoFactorBackupCodes DB err.
	env.db.onRow("GetUserByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", adminTok, map[string]any{"code": validCode()}).Code)

	env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorEnabled: true, TwoFactorSecret: &corruptSecret}, nil)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", adminTok, map[string]any{"code": validCode()}).Code)

	resetTOTPReplay()
	env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorEnabled: true, TwoFactorSecret: &encSecret}, nil)
	env.db.onExec("UpdateTwoFactorBackupCodes", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", adminTok, map[string]any{"code": validCode()}).Code)

	// Validate error branches: GetUserByID DB err, Decrypt err, backup code UpdateTwoFactorBackupCodes DB err.
	// Generate2FAToken produces a single-use Redis challenge token.
	new2FATok := func() string {
		tok, genErr := env.deps.Users.Generate2FAToken(context.Background(), "admin-1")
		require.NoError(t, genErr)
		return tok
	}

	env.db.onRow("GetUserByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": validCode(), "twoFactorToken": new2FATok()}).Code)

	env.db.onRow("GetUserByID", db.User{ID: "admin-1", TwoFactorEnabled: true, TwoFactorSecret: &corruptSecret}, nil)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": validCode(), "twoFactorToken": new2FATok()}).Code)

	rawBackupHash, err := bcrypt.GenerateFromPassword([]byte("ABCD1234"), bcrypt.MinCost)
	require.NoError(t, err)
	env.db.onRow("GetUserByID", db.User{
		ID: "admin-1", TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
		TwoFactorBackupCodes: []byte(fmt.Sprintf(`[%q]`, string(rawBackupHash))),
	}, nil)
	env.db.onExec("UpdateTwoFactorBackupCodes", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/2fa/validate", "", map[string]any{"code": "ABCD-1234", "twoFactorToken": new2FATok()}).Code)
}

func TestW3SetupRoutesErrorBranches(t *testing.T) {
	dbErr := errors.New("setup db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterSetup(api) })

	tok, err := setuptoken.EnsureToken(env.deps.SecretsDataDir)
	require.NoError(t, err)
	tokHdr := [2]string{"X-Setup-Token", tok}

	// GET /status: AdminUserExists error.
	env.db.onRow("GetSetupState", db.SetupState{IsCompleted: false}, nil)
	env.db.onRow("AdminUserExists", false, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/setup/status", "", nil).Code)

	// GET /verify-token: GetSetupState error.
	env.db.onRow("GetSetupState", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/setup/verify-token", "", nil, tokHdr).Code)

	// GET /initial-password: GetSetupState error, GetAdminUser non-ErrNoRows error, CreateUser non-unique error.
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil, tokHdr).Code)

	env.db.onRow("GetSetupState", db.SetupState{IsCompleted: false}, nil)
	env.db.onRow("GetAdminUser", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil, tokHdr).Code)

	env.db.onRow("GetAdminUser", nil, pgx.ErrNoRows)
	env.db.onRow("GetRoleBySlug", nil, pgx.ErrNoRows) // exercises adminRoleID returning nil
	env.db.onRow("CreateUser", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/setup/initial-password", "", nil, tokHdr).Code)

	// POST /complete: GetSetupState error, already completed 403, CreateUser error, Settings.Initialize error, SetMany error, CompleteSetup error.
	validCompleteBody := map[string]any{
		"adminUsername": "admin",
		"adminEmail":    "admin@example.com",
		"adminPassword": "Password123!",
		"siteName":      "Test Cloud",
	}

	env.db.onRow("GetSetupState", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/setup/complete", "", validCompleteBody, tokHdr).Code)

	env.db.onRow("GetSetupState", db.SetupState{IsCompleted: true}, nil)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/setup/complete", "", validCompleteBody, tokHdr).Code)

	env.db.onRow("GetSetupState", db.SetupState{IsCompleted: false}, nil)
	env.db.onRow("GetAdminUser", nil, pgx.ErrNoRows)
	env.db.onRow("CreateUser", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/setup/complete", "", validCompleteBody, tokHdr).Code)

	// Settings.Initialize error (SeedSetting / InsertSettingIfNotExists).
	env.db.onRow("CreateUser", db.User{ID: "u-admin", Username: "admin", Email: "admin@example.com"}, nil)
	env.db.onExec("InsertSettingIfNotExists", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/setup/complete", "", validCompleteBody, tokHdr).Code)
	env.db.onExec("InsertSettingIfNotExists", 1, nil)

	// Settings.SetMany error (UpsertSetting).
	env.db.onRow("GetSetting", nil, pgx.ErrNoRows)
	env.db.onRow("UpsertSetting", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/setup/complete", "", validCompleteBody, tokHdr).Code)
	env.db.onRow("UpsertSetting", db.SystemSetting{Key: "k", Value: "v"}, nil)

	// CompleteSetup error.
	env.db.onExec("CompleteSetup", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/setup/complete", "", validCompleteBody, tokHdr).Code)
}

func TestW3SettingsRoutesErrorsAndTestEmail(t *testing.T) {
	dbErr := errors.New("settings db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterSettings(api) })
	adminTok := env.adminToken()

	// History (service falls back to empty slice on DB error), Category, Roles GET errors.
	env.db.onRows("ListSettingHistoryWithUser", nil, dbErr)
	assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/settings/history?limit=10", adminTok, nil).Code)

	env.db.onRows("ListSettingsByCategory", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/settings/category/branding", adminTok, nil).Code)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/settings/roles", adminTok, nil).Code)

	// PUT /roles bad JSON and SetMany DB error.
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/roles", adminTok, "{bad").Code)
	env.db.onRow("GetSetting", nil, pgx.ErrNoRows)
	env.db.onRow("UpsertSetting", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/settings/roles", adminTok, map[string]any{
		"viewerPermissions": []string{"servers.read"},
	}).Code)

	// POST /test-email: ByCategory error, EmailError (invalid From), and happy path via local fake SMTP server.
	env.db.onRows("ListSettingsByCategory", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/settings/test-email", adminTok, map[string]any{
		"to": "dest@example.com",
	}).Code)

	env.db.onRows("ListSettingsByCategory", []db.SystemSetting{
		{Key: "mail.enabled", Value: "true", Type: "boolean", Category: "mail"},
		{Key: "mail.host", Value: "localhost", Type: "string", Category: "mail"},
		{Key: "mail.port", Value: "2525", Type: "number", Category: "mail"},
		{Key: "mail.user", Value: "mailer", Type: "string", Category: "mail"},
		{Key: "mail.from", Value: "not-an-email", Type: "string", Category: "mail"},
	}, nil)
	recMailErr := doReq(r, http.MethodPost, "/api/settings/test-email", adminTok, map[string]any{
		"to": "dest@example.com",
	})
	assert.Equal(t, http.StatusInternalServerError, recMailErr.Code)
	assert.Equal(t, "EMAIL_SEND_ERROR", parseEnvelope(t, recMailErr).Error.Code)

	smtpHost, smtpPort := startFakeSMTPServer(t)
	env.db.onRows("ListSettingsByCategory", []db.SystemSetting{
		{Key: "mail.enabled", Value: "true", Type: "boolean", Category: "mail"},
		{Key: "mail.host", Value: smtpHost, Type: "string", Category: "mail"},
		{Key: "mail.port", Value: strconv.Itoa(smtpPort), Type: "number", Category: "mail"},
		{Key: "mail.secure", Value: "false", Type: "boolean", Category: "mail"},
		{Key: "mail.user", Value: "mailer@example.com", Type: "string", Category: "mail"},
		{Key: "mail.password", Value: "", Type: "string", Category: "mail"},
		{Key: "mail.from", Value: "noreply@example.com", Type: "string", Category: "mail"},
	}, nil)
	recMailOK := doReq(r, http.MethodPost, "/api/settings/test-email", adminTok, map[string]any{
		"email": "dest@example.com",
	})
	assert.Equal(t, http.StatusOK, recMailOK.Code, recMailOK.Body.String())

	// PUT /category/:category bad JSON & SetMany error.
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/category/branding", adminTok, "{bad").Code)
	env.db.onRow("UpsertSetting", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/settings/category/branding", adminTok, map[string]any{
		"settings": map[string]any{"siteName": "Aelion"},
	}).Code)

	// PUT /:key bad JSON & Set error.
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/settings/branding.siteName", adminTok, "{bad").Code)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/settings/branding.siteName", adminTok, map[string]any{
		"value": "Aelion",
	}).Code)
}

func TestW3AuthRoutesUncoveredBranches(t *testing.T) {
	dbErr := errors.New("auth db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterAuth(api) })

	// POST /login: 2FA verify default 500 error (DB error on GetUserByID).
	tok500, err := env.deps.Users.Generate2FAToken(context.Background(), "u1")
	require.NoError(t, err)
	env.db.onRow("GetUserByID", nil, dbErr)
	rec2FA500 := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
		"twoFactorToken": tok500,
		"totpCode":       "123456",
	})
	assert.Equal(t, http.StatusInternalServerError, rec2FA500.Code)

	// POST /login: regular login error (invalid credentials -> 401).
	env.db.onRow("GetUserByUsernameOrEmail", nil, pgx.ErrNoRows)
	recLogin401 := env.doWithCSRF(r, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "nobody",
		"password": "wrongpassword",
	})
	assert.Equal(t, http.StatusUnauthorized, recLogin401.Code)

	// POST /refresh: default 500 error when DB rotation transaction fails on offline pool.
	rawTok := "valid-refresh-token-value-w3"
	sum := sha256.Sum256([]byte(rawTok))
	tokHash := hex.EncodeToString(sum[:])
	roleID := "r-admin"
	env.db.onRow("GetRefreshTokenByToken", db.RefreshToken{
		ID:        "rt-1",
		Token:     tokHash,
		UserID:    "admin-1",
		FamilyID:  "fam-1",
		IsRevoked: false,
		ExpiresAt: time.Now().Add(time.Hour),
	}, nil)
	env.db.onRow("GetUserByID", db.User{
		ID: "admin-1", Username: "admin", Email: "admin@example.com", RoleID: &roleID,
		Permissions: []byte(`["*"]`), IsActive: true,
	}, nil)

	recRefresh := env.doWithCSRF(r, http.MethodPost, "/api/auth/refresh", "", nil, &http.Cookie{
		Name: auth.RefreshTokenCookie, Value: rawTok,
	})
	assert.Equal(t, http.StatusInternalServerError, recRefresh.Code, recRefresh.Body.String())

	// GET /me: API key with nil permissions -> empty slice, and DB-backed role errors.
	rawAPIKey := "aelion_test_key_w3_nil_perms"
	apiKeyHash := auth.HashAPIKey(auth.StripAPIKeyPrefix(rawAPIKey))
	adminSlug := "admin"
	env.db.onRow("GetActiveAPIKeyByHash", db.ApiKey{
		ID: "ak-1", UserID: "admin-1", KeyHash: apiKeyHash, IsActive: true, Permissions: nil,
	}, nil)
	env.db.onRow("GetUserWithRoleByID", db.GetUserWithRoleByIDRow{
		ID: "admin-1", Username: "admin", Email: "admin@example.com", RoleID: &roleID, RoleSlug: &adminSlug,
		Permissions: []byte(`["*"]`), IsActive: true,
	}, nil)
	env.db.onExec("TouchAPIKey", 1, nil)
	recMeAPI := doReq(r, http.MethodGet, "/api/auth/me", "", nil, [2]string{"X-API-Key", rawAPIKey})
	assert.Equal(t, http.StatusOK, recMeAPI.Code, recMeAPI.Body.String())

	// GET /me with DB-backed Roles returning errors on EffectivePermissions and ByID.
	dbRoles := roles.NewService(env.store)
	env.deps.Roles = dbRoles
	env.db.onRows("ListRoles", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/auth/me", env.adminToken(), nil).Code)

	// APIKey path bypasses EffectivePermissions and hits Roles.ByID error.
	env.db.onRow("GetActiveAPIKeyByHash", db.ApiKey{
		ID: "ak-2", UserID: "admin-1", KeyHash: apiKeyHash, IsActive: true, Permissions: []byte(`["servers.read"]`),
	}, nil)
	dbRoles.Invalidate()
	env.db.onRows("ListRoles", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/auth/me", "", nil, [2]string{"X-API-Key", rawAPIKey}).Code)
}
