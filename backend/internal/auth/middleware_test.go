package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type stubRow struct {
	val any
	err error
}

func (r stubRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	rv := reflect.ValueOf(r.val)
	if rv.Kind() != reflect.Struct {
		reflect.ValueOf(dest[0]).Elem().Set(rv)
		return nil
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type authStubDB struct {
	apiKey       *db.ApiKey
	apiKeyErr    error
	touchErr     error
	user         *db.GetUserWithRoleByIDRow
	userErr      error
	activeStatus *bool
	activeErr    error
	roleErr      error
	auditLogged  chan struct{}
}

func (s *authStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "TouchAPIKey") {
		return pgconn.NewCommandTag("UPDATE 1"), s.touchErr
	}
	if strings.Contains(sql, "InsertAuditLog") && s.auditLogged != nil {
		select {
		case s.auditLogged <- struct{}{}:
		default:
		}
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (s *authStubDB) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	if s.roleErr != nil {
		return nil, s.roleErr
	}
	return nil, pgx.ErrNoRows
}

func (s *authStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetActiveAPIKeyByHash"):
		if s.apiKeyErr != nil {
			return stubRow{err: s.apiKeyErr}
		}
		if s.apiKey == nil {
			return stubRow{err: pgx.ErrNoRows}
		}
		return stubRow{val: *s.apiKey}
	case strings.Contains(sql, "GetUserWithRoleByID"):
		if s.userErr != nil {
			return stubRow{err: s.userErr}
		}
		if s.user == nil {
			return stubRow{err: pgx.ErrNoRows}
		}
		return stubRow{val: *s.user}
	case strings.Contains(sql, "GetUserAuthStatus"):
		if s.activeErr != nil {
			return stubRow{err: s.activeErr}
		}
		if s.activeStatus == nil {
			return stubRow{err: pgx.ErrNoRows}
		}
		return stubRow{val: *s.activeStatus}
	default:
		if s.roleErr != nil {
			return stubRow{err: s.roleErr}
		}
		return stubRow{err: pgx.ErrNoRows}
	}
}

func strPtr(s string) *string { return &s }

func decodeErrCode(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	var env struct {
		Success bool `json:"success"`
		Error   struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"requestId"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	assert.False(t, env.Success)
	return env.Error.Code, env.Error.RequestID
}

func newTestMiddleware(t *testing.T, stub *authStubDB, rolesSvc *roles.Service) (*Middleware, string) {
	t.Helper()
	secret := "test-jwt-secret-minimum-length-32-chars"
	cfg := &config.Config{JWT: config.JWT{Secret: secret, ExpiresIn: "20m"}}
	st := &store.Store{Queries: db.New(stub)}
	mw := NewMiddleware(cfg, st, rolesSvc, audit.New(st))
	assert.Equal(t, 20*time.Minute, mw.AccessTokenLifetime)
	return mw, secret
}

func TestAuthenticateJWT(t *testing.T) {
	rolesSvc := roles.NewStaticService()
	mw, secret := newTestMiddleware(t, &authStubDB{}, rolesSvc)

	var got *Principal
	handler := mw.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("missing or non-bearer header", func(t *testing.T) {
		for _, hdr := range []string{"", "Basic abc"} {
			req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
			if hdr != "" {
				req.Header.Set("Authorization", hdr)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			code, _ := decodeErrCode(t, rec)
			assert.Equal(t, "UNAUTHORIZED", code)
		}
	})

	t.Run("expired token returns TOKEN_EXPIRED", func(t *testing.T) {
		tok, err := SignAccessToken(secret, Claims{UserID: "u1", Username: "alice", Role: "viewer"}, -time.Minute)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "TOKEN_EXPIRED", code)
	})

	t.Run("invalid token returns INVALID_TOKEN", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
		req.Header.Set("Authorization", "Bearer not-a-jwt")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "INVALID_TOKEN", code)
	})

	t.Run("valid token attaches Principal", func(t *testing.T) {
		tok, err := SignAccessToken(secret, Claims{
			UserID: "u1", Username: "alice", Role: "operator", RoleID: "r-op", Permissions: []string{"servers.read"},
		}, time.Hour)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, got)
		assert.Equal(t, "u1", got.UserID)
		assert.Equal(t, "alice", got.Username)
		assert.Equal(t, "operator", got.Role)
		assert.Equal(t, "r-op", got.RoleID)
		assert.Equal(t, MethodJWT, got.Method)
		assert.Equal(t, []string{"servers.read"}, got.Permissions)
	})
}

func TestAuthenticateAPIKey(t *testing.T) {
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-op", Slug: "operator", Permissions: []string{"servers.read", "servers.execute"}},
	)
	rawKey, prefix := GenerateAPIKey()
	keyHash := HashAPIKey(rawKey)

	run := func(t *testing.T, stub *authStubDB, rSvc *roles.Service, header string) (*httptest.ResponseRecorder, *Principal) {
		t.Helper()
		mw, _ := newTestMiddleware(t, stub, rSvc)
		var captured *Principal
		h := mw.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			captured = FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		req.Header.Set("X-API-Key", header)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec, captured
	}

	t.Run("unknown key returns INVALID_API_KEY", func(t *testing.T) {
		rec, _ := run(t, &authStubDB{}, rolesSvc, "aelion_invalidlongkeyvalue")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "INVALID_API_KEY", code)
	})

	t.Run("key lookup DB error returns AUTH_ERROR", func(t *testing.T) {
		rec, _ := run(t, &authStubDB{apiKeyErr: errors.New("db down")}, rolesSvc, rawKey)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "AUTH_ERROR", code)
	})

	t.Run("touch error returns AUTH_ERROR", func(t *testing.T) {
		stub := &authStubDB{
			apiKey:   &db.ApiKey{ID: "k1", KeyPrefix: prefix, KeyHash: keyHash, UserID: "u1", IsActive: true},
			touchErr: errors.New("write failed"),
		}
		rec, _ := run(t, stub, rolesSvc, "aelion_"+rawKey)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "AUTH_ERROR", code)
	})

	t.Run("inactive or missing user returns USER_INACTIVE", func(t *testing.T) {
		stub := &authStubDB{
			apiKey: &db.ApiKey{ID: "k1", UserID: "u1", IsActive: true},
			user:   &db.GetUserWithRoleByIDRow{ID: "u1", Username: "bob", IsActive: false},
		}
		rec, _ := run(t, stub, rolesSvc, rawKey)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "USER_INACTIVE", code)

		recMissing, _ := run(t, &authStubDB{apiKey: stub.apiKey}, rolesSvc, rawKey)
		assert.Equal(t, http.StatusUnauthorized, recMissing.Code)
	})

	t.Run("user lookup DB error returns AUTH_ERROR", func(t *testing.T) {
		stub := &authStubDB{
			apiKey:  &db.ApiKey{ID: "k1", UserID: "u1", IsActive: true},
			userErr: errors.New("db err"),
		}
		rec, _ := run(t, stub, rolesSvc, rawKey)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "AUTH_ERROR", code)
	})

	t.Run("scoped key keeps explicit permissions", func(t *testing.T) {
		stub := &authStubDB{
			apiKey: &db.ApiKey{ID: "k1", UserID: "u1", Permissions: []byte(`["nodes.read"]`), IsActive: true},
			user: &db.GetUserWithRoleByIDRow{
				ID: "u1", Username: "bob", IsActive: true, RoleID: strPtr("r-op"), RoleSlug: strPtr("operator"),
			},
		}
		rec, p := run(t, stub, rolesSvc, "aelion_"+rawKey)
		assert.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, p)
		assert.Equal(t, MethodAPIKey, p.Method)
		assert.Equal(t, []string{"nodes.read"}, p.Permissions)
	})

	t.Run("empty or legacy key fails closed to zero permissions (P0-2)", func(t *testing.T) {
		for _, rawPerms := range []string{`[]`, `["read","write"]`, `["read",""]`} {
			stub := &authStubDB{
				apiKey: &db.ApiKey{ID: "k1", UserID: "u1", Permissions: []byte(rawPerms), IsActive: true},
				user: &db.GetUserWithRoleByIDRow{
					ID: "u1", Username: "bob", IsActive: true, RoleSlug: strPtr("operator"),
					Permissions: []byte(`["*"]`),
				},
			}
			rec, p := run(t, stub, rolesSvc, rawKey)
			assert.Equal(t, http.StatusOK, rec.Code)
			require.NotNil(t, p)
			assert.Empty(t, p.Permissions, "rawPerms=%s must grant zero permissions", rawPerms)
		}
	})

	t.Run("explicit wildcard admin API key preserves wildcard", func(t *testing.T) {
		stub := &authStubDB{
			apiKey: &db.ApiKey{ID: "k1", UserID: "u1", Permissions: []byte(`["*"]`), IsActive: true},
			user: &db.GetUserWithRoleByIDRow{
				ID: "u1", Username: "admin", IsActive: true, RoleSlug: strPtr("admin"),
			},
		}
		rec, p := run(t, stub, rolesSvc, "aelion_"+rawKey)
		assert.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, p)
		assert.Equal(t, []string{"*"}, p.Permissions)
	})
}

func TestAuthenticateJWTRevocationAndInactiveUser(t *testing.T) {
	rolesSvc := roles.NewStaticService()
	okNext := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	t.Run("disabled user rejected immediately with 401 USER_INACTIVE", func(t *testing.T) {
		inactive := false
		mw, secret := newTestMiddleware(t, &authStubDB{activeStatus: &inactive}, rolesSvc)
		tok, err := SignAccessToken(secret, Claims{UserID: "u-dis", Username: "bob", Role: "viewer"}, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		mw.Authenticate(okNext).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "USER_INACTIVE", code)
	})

	t.Run("deleted user rejected in production strict mode", func(t *testing.T) {
		secret := "test-jwt-secret-minimum-length-32-chars"
		cfg := &config.Config{
			Server: config.Server{Env: config.EnvProduction},
			JWT:    config.JWT{Secret: secret, ExpiresIn: "15m"},
		}
		st := &store.Store{Queries: db.New(&authStubDB{activeErr: pgx.ErrNoRows})}
		t.Cleanup(func() {
			RegisterProcessQueries(nil)
			RegisterProcessRedis(nil)
		})
		mw := NewMiddleware(cfg, st, rolesSvc, audit.New(st))
		tok, err := SignAccessToken(secret, Claims{UserID: "u-del", Username: "ghost", Role: "viewer"}, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		mw.Authenticate(okNext).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "USER_INACTIVE", code)
	})

	t.Run("DB failure checking active status returns 500 AUTH_ERROR", func(t *testing.T) {
		mw, secret := newTestMiddleware(t, &authStubDB{activeErr: errors.New("db down")}, rolesSvc)
		tok, err := SignAccessToken(secret, Claims{UserID: "u-err", Username: "bob", Role: "viewer"}, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		mw.Authenticate(okNext).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "AUTH_ERROR", code)
	})

	t.Run("redis revocation immediately rejects old JWT and accepts fresh JWT", func(t *testing.T) {
		mr := miniredis.RunT(t)
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })

		active := true
		mw, secret := newTestMiddleware(t, &authStubDB{activeStatus: &active}, rolesSvc)
		mw.AttachRedis(rdb)

		oldTok, err := SignAccessToken(secret, Claims{UserID: "u-rot", Username: "alice", Role: "admin", AuthVersion: 0}, time.Hour)
		require.NoError(t, err)

		reqOK := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		reqOK.Header.Set("Authorization", "Bearer "+oldTok)
		recOK := httptest.NewRecorder()
		mw.Authenticate(okNext).ServeHTTP(recOK, reqOK)
		assert.Equal(t, http.StatusNoContent, recOK.Code)

		ver := RevokeUserAuth(context.Background(), rdb, "u-rot")
		require.Equal(t, int64(1), ver)

		reqRevoked := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		reqRevoked.Header.Set("Authorization", "Bearer "+oldTok)
		recRevoked := httptest.NewRecorder()
		mw.Authenticate(okNext).ServeHTTP(recRevoked, reqRevoked)
		assert.Equal(t, http.StatusUnauthorized, recRevoked.Code)
		code, _ := decodeErrCode(t, recRevoked)
		assert.Equal(t, "TOKEN_REVOKED", code)

		newTok, err := SignAccessToken(secret, Claims{UserID: "u-rot", Username: "alice", Role: "admin", AuthVersion: ver}, time.Hour)
		require.NoError(t, err)
		reqNew := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		reqNew.Header.Set("Authorization", "Bearer "+newTok)
		recNew := httptest.NewRecorder()
		mw.Authenticate(okNext).ServeHTTP(recNew, reqNew)
		assert.Equal(t, http.StatusNoContent, recNew.Code)
	})
}

func TestRequireInteractiveSession(t *testing.T) {
	rolesSvc := roles.NewStaticService()
	auditCh := make(chan struct{}, 2)
	mw, _ := newTestMiddleware(t, &authStubDB{auditLogged: auditCh}, rolesSvc)
	okNext := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	t.Run("missing principal returns 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mw.RequireInteractiveSession(okNext).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/users/me/sftp", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("API key principal rejected with 403 and audit entry", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/users/me/sftp", nil)
		req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, &Principal{
			UserID: "u1", Username: "ci", Role: "admin", Permissions: []string{"*"}, Method: MethodAPIKey,
		}))
		rec := httptest.NewRecorder()
		mw.RequireInteractiveSession(okNext).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "FORBIDDEN", code)
		select {
		case <-auditCh:
		case <-time.After(time.Second):
			t.Fatal("expected access_violation audit entry")
		}
	})

	t.Run("JWT principal allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/users/me/sftp", nil)
		req = req.WithContext(context.WithValue(req.Context(), ctxKey{}, &Principal{
			UserID: "u1", Username: "alice", Role: "viewer", Method: MethodJWT,
		}))
		rec := httptest.NewRecorder()
		mw.RequireInteractiveSession(okNext).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
	})
}

func TestAuthorizeRBACAndHelpers(t *testing.T) {
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}},
		roles.Role{ID: "r-star", Slug: "super", Permissions: []string{"*"}},
		roles.Role{ID: "r-op", Slug: "operator", Permissions: []string{"servers.read", "servers.execute"}},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"servers.read"}},
	)
	auditCh := make(chan struct{}, 4)
	stub := &authStubDB{auditLogged: auditCh}
	mw, _ := newTestMiddleware(t, stub, rolesSvc)

	okNext := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	withPrincipal := func(req *http.Request, p *Principal) *http.Request {
		if p == nil {
			return req
		}
		return req.WithContext(context.WithValue(req.Context(), ctxKey{}, p))
	}

	t.Run("missing principal returns 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mw.Authorize("servers.read")(okNext).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/servers", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("admin and wildcard JWT roles bypass explicit checks", func(t *testing.T) {
		for _, slug := range []string{"admin", "super"} {
			req := withPrincipal(httptest.NewRequest(http.MethodDelete, "/api/servers/1", nil), &Principal{
				UserID: "u1", Username: slug, Role: slug, Method: MethodJWT,
			})
			rec := httptest.NewRecorder()
			mw.Authorize("servers.delete")(okNext).ServeHTTP(rec, req)
			assert.Equal(t, http.StatusNoContent, rec.Code)
		}
	})

	t.Run("role permissions by ID and by slug allow matching requests", func(t *testing.T) {
		reqByID := withPrincipal(httptest.NewRequest(http.MethodGet, "/api/servers", nil), &Principal{
			UserID: "u2", Username: "op", Role: "operator", RoleID: "r-op", Method: MethodJWT,
		})
		rec := httptest.NewRecorder()
		mw.Authorize("servers", "execute")(okNext).ServeHTTP(rec, reqByID)
		assert.Equal(t, http.StatusNoContent, rec.Code)

		reqBySlug := withPrincipal(httptest.NewRequest(http.MethodGet, "/api/servers", nil), &Principal{
			UserID: "u3", Username: "v", Role: "viewer", Method: MethodJWT,
		})
		rec = httptest.NewRecorder()
		mw.Authorize("servers.read")(okNext).ServeHTTP(rec, reqBySlug)
		assert.Equal(t, http.StatusNoContent, rec.Code)
	})

	t.Run("scoped API key for admin does not bypass and writes audit plus requestId", func(t *testing.T) {
		h := middleware.RequestID(mw.Authorize("servers.delete")(okNext))
		req := withPrincipal(httptest.NewRequest(http.MethodDelete, "/api/servers/s1", nil), &Principal{
			UserID: "u1", Username: "admin", Role: "admin", Method: MethodAPIKey, Permissions: nil,
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		code, reqID := decodeErrCode(t, rec)
		assert.Equal(t, "FORBIDDEN", code)
		assert.NotEmpty(t, reqID)

		select {
		case <-auditCh:
		case <-time.After(time.Second):
			t.Fatal("expected access_violation audit entry")
		}
	})

	t.Run("role lookup errors return 500 AUTH_ERROR", func(t *testing.T) {
		errStub := &authStubDB{roleErr: errors.New("db fail")}
		errMW, _ := newTestMiddleware(t, errStub, roles.NewService(&store.Store{Queries: db.New(errStub)}))
		req := withPrincipal(httptest.NewRequest(http.MethodGet, "/api/servers", nil), &Principal{
			UserID: "u1", Username: "op", Role: "operator", Method: MethodJWT,
		})
		rec := httptest.NewRecorder()
		errMW.Authorize("servers.read")(okNext).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		code, _ := decodeErrCode(t, rec)
		assert.Equal(t, "AUTH_ERROR", code)
	})

	t.Run("path helpers", func(t *testing.T) {
		assert.Equal(t, "servers", resourceFromPath("/api/servers/123"))
		assert.Equal(t, "users", resourceFromPath("/api/users"))
		assert.Equal(t, "unknown", resourceFromPath("/health"))
		assert.Equal(t, "unknown", resourceFromPath("/api/"))

		assert.Equal(t, "/", auditRequestPath(httptest.NewRequest(http.MethodGet, "/api/users", nil)))
		assert.Equal(t, "/123/keys", auditRequestPath(httptest.NewRequest(http.MethodGet, "/api/users/123/keys", nil)))
	})
}
