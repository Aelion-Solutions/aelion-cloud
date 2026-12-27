package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/middleware/ratelimit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/backups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/clienthealth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	filessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/health"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/sftp"
	tagssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/tags"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	topologysvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

const testJWTSecret = "test-jwt-secret-minimum-length-32-chars"

// extractQueryName parses sqlc's leading `-- name: <QueryName> :kind` header.
func extractQueryName(sql string) string {
	line := sql
	if i := strings.IndexByte(sql, '\n'); i >= 0 {
		line = sql[:i]
	}
	line = strings.TrimSpace(line)
	const prefix = "-- name: "
	if !strings.HasPrefix(line, prefix) {
		return line
	}
	rest := strings.TrimPrefix(line, prefix)
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		return rest[:i]
	}
	return rest
}

func assignValue(dest any, src reflect.Value) error {
	dv := reflect.ValueOf(dest)
	if dv.Kind() != reflect.Ptr || dv.IsNil() {
		return fmt.Errorf("mockDB scan destination must be non-nil pointer, got %T", dest)
	}
	target := dv.Elem()
	if !src.IsValid() {
		target.Set(reflect.Zero(target.Type()))
		return nil
	}
	if src.Type().AssignableTo(target.Type()) {
		target.Set(src)
		return nil
	}
	if src.Type().ConvertibleTo(target.Type()) {
		target.Set(src.Convert(target.Type()))
		return nil
	}
	return fmt.Errorf("mockDB cannot assign %s to %s", src.Type(), target.Type())
}

func scanIntoDest(val any, dest []any) error {
	if val == nil {
		for _, d := range dest {
			if err := assignValue(d, reflect.Value{}); err != nil {
				return err
			}
		}
		return nil
	}
	if slice, ok := val.([]any); ok {
		for i := 0; i < len(dest) && i < len(slice); i++ {
			if err := assignValue(dest[i], reflect.ValueOf(slice[i])); err != nil {
				return err
			}
		}
		return nil
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return pgx.ErrNoRows
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.Struct && len(dest) > 1 {
		for i := 0; i < rv.NumField() && i < len(dest); i++ {
			if err := assignValue(dest[i], rv.Field(i)); err != nil {
				return err
			}
		}
		return nil
	}
	if len(dest) > 0 {
		return assignValue(dest[0], rv)
	}
	return nil
}

type mockRow struct {
	val any
	err error
}

func (r mockRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return scanIntoDest(r.val, dest)
}

type mockRows struct {
	items []any
	idx   int
	err   error
}

func newMockRows(slice any) pgx.Rows {
	if slice == nil {
		return &mockRows{idx: -1}
	}
	rv := reflect.ValueOf(slice)
	if rv.Kind() != reflect.Slice {
		return &mockRows{items: []any{slice}, idx: -1}
	}
	items := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		items[i] = rv.Index(i).Interface()
	}
	return &mockRows{items: items, idx: -1}
}

func (r *mockRows) Close()                                       {}
func (r *mockRows) Err() error                                   { return r.err }
func (r *mockRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT") }
func (r *mockRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *mockRows) Values() ([]any, error)                       { return nil, nil }
func (r *mockRows) RawValues() [][]byte                          { return nil }
func (r *mockRows) Conn() *pgx.Conn                              { return nil }

func (r *mockRows) Next() bool {
	r.idx++
	return r.idx < len(r.items)
}

func (r *mockRows) Scan(dest ...any) error {
	if r.idx < 0 || r.idx >= len(r.items) {
		return errors.New("mockRows scan out of bounds")
	}
	return scanIntoDest(r.items[r.idx], dest)
}

// mockDB dispatches sqlc queries by their `-- name: <QueryName>` header.
type mockDB struct {
	mu       sync.RWMutex
	rowFns   map[string]func(args ...any) (any, error)
	rowsFns  map[string]func(args ...any) (any, error)
	execFns  map[string]func(args ...any) (int64, error)
	execHits map[string]int
}

func newMockDB() *mockDB {
	return &mockDB{
		rowFns:   map[string]func(args ...any) (any, error){},
		rowsFns:  map[string]func(args ...any) (any, error){},
		execFns:  map[string]func(args ...any) (int64, error){},
		execHits: map[string]int{},
	}
}

func (m *mockDB) onRow(name string, val any, err error) {
	m.onRowFn(name, func(_ ...any) (any, error) { return val, err })
}

func (m *mockDB) onRowFn(name string, fn func(args ...any) (any, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rowFns[name] = fn
}

func (m *mockDB) onRows(name string, slice any, err error) {
	m.onRowsFn(name, func(_ ...any) (any, error) { return slice, err })
}

func (m *mockDB) onRowsFn(name string, fn func(args ...any) (any, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rowsFns[name] = fn
}

func (m *mockDB) onExec(name string, affected int64, err error) {
	m.onExecFn(name, func(_ ...any) (int64, error) { return affected, err })
}

func (m *mockDB) onExecFn(name string, fn func(args ...any) (int64, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.execFns[name] = fn
}

func (m *mockDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	name := extractQueryName(sql)
	m.mu.Lock()
	m.execHits[name]++
	fn := m.execFns[name]
	m.mu.Unlock()
	if fn != nil {
		n, err := fn(args...)
		return pgconn.NewCommandTag(fmt.Sprintf("OK %d", n)), err
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (m *mockDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	name := extractQueryName(sql)
	m.mu.RLock()
	fn := m.rowsFns[name]
	m.mu.RUnlock()
	if fn != nil {
		slice, err := fn(args...)
		if err != nil {
			return nil, err
		}
		return newMockRows(slice), nil
	}
	return newMockRows(nil), nil
}

func (m *mockDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	name := extractQueryName(sql)
	m.mu.RLock()
	fn := m.rowFns[name]
	m.mu.RUnlock()
	if fn != nil {
		val, err := fn(args...)
		return mockRow{val: val, err: err}
	}
	return mockRow{err: pgx.ErrNoRows}
}

// newOfflinePool returns a *pgxpool.Pool whose DialFunc fails immediately
// without touching the network, suitable for testing Pool.Ping failure paths.
func newOfflinePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://user:pass@localhost:1/testdb")
	require.NoError(t, err)
	cfg.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("offline test pool")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

// routeTestEnv bundles all constructed services and helpers for route handler tests.
type routeTestEnv struct {
	t        *testing.T
	db       *mockDB
	mr       *miniredis.Miniredis
	rdb      *redis.Client
	reg      sessionregistry.Registry
	hb       *heartbeats.Cache
	cfg      *config.Config
	store    *store.Store
	rolesSvc *roles.Service
	deps     *Deps
}

func newRouteTestEnv(t *testing.T) *routeTestEnv {
	t.Helper()
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	mdb := newMockDB()
	pool := newOfflinePool(t)
	st := &store.Store{Pool: pool, Queries: db.New(mdb)}
	cfg := &config.Config{
		Server:   config.Server{Port: 3001, Env: config.EnvTest},
		Database: config.Database{URL: "postgresql://user:pass@localhost:5432/aelion"},
		JWT:      config.JWT{Secret: testJWTSecret, ExpiresIn: "15m", RefreshExpiresIn: "7d"},
	}

	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-dev", Slug: "developer", Name: "Developer", Permissions: []string{
			"users.read", "users.create", "users.update", "users.delete",
			"settings.read", "settings.update",
			"api_keys.read", "api_keys.create", "api_keys.delete", "api_keys.manage_all",
			"servers.read", "servers.update", "servers.execute", "servers.console",
			"nodes.read", "jobs.read", "jobs.create", "tags.read", "tags.update",
		}, Hierarchy: 300},
		roles.Role{ID: "r-op", Slug: "operator", Name: "Operator", Permissions: []string{"servers.read", "servers.update", "servers.execute", "servers.console", "nodes.read", "jobs.read", "jobs.create", "tags.read", "tags.update"}, Hierarchy: 200},
		roles.Role{ID: "r-viewer", Slug: "viewer", Name: "Viewer", Permissions: []string{"servers.read", "nodes.read", "logs.read"}, Hierarchy: 100},
	)
	cookies := auth.Cookies{Env: config.EnvTest}
	csrf := auth.CSRF{Secret: "test-csrf-secret", Cookies: cookies}
	cipher, err := auth.NewTOTPCipher(config.EnvTest)
	require.NoError(t, err)

	auditLog := audit.New(&store.Store{})
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, auditLog)
	settingsSvc := settings.NewService(st, cfg)
	usersSvc := users.NewService(st, rdb, cfg, rolesSvc, settingsSvc, cipher)

	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	nodeMgr := nodessvc.NewManager(reg, st.Queries, nil, 5*time.Second)
	secretsMgr := secrets.NewManager()
	nodeSvc := nodessvc.NewService(st, nodeMgr, settingsSvc, secretsMgr, cfg, nil, nil)
	accessSvc := serverssvc.NewAccessService(st, rolesSvc)
	serversSvc := serverssvc.NewService(st, nodeMgr, settingsSvc, nil, nil, nil)
	statsCache := serverssvc.NewStatsCache()
	aeroSvc := aerosvc.NewService(st.Queries, nodeMgr, settingsSvc, secretsMgr, statsCache, rdb)
	topoSvc := topologysvc.NewService(st.Queries, nodeMgr, nil)
	tplSvc := templatessvc.NewService(st.Queries, nodeMgr, t.TempDir())
	jobsDisp := jobs.NewDispatcher(st, nil)
	groupsSvc := groupssvc.NewService(st.Queries, nodeMgr, serversSvc, accessSvc, settingsSvc, tplSvc, topoSvc, aeroSvc, nil, jobsDisp)
	aeroCreator := aerosvc.NewCreator(st.Queries, serversSvc, nil, accessSvc, topoSvc, auditLog)
	sftpSvc := sftpsvc.New(st, nodeSvc, hb)
	sftpSvc.SetAccess(accessSvc)
	tagsSvc := tagssvc.NewService(st)
	pluginsSvc := plugins.NewService(st.Queries, nodeMgr, settingsSvc, "", t.TempDir())
	filesSvc := filessvc.NewService(nodeMgr, st.Queries)
	logsSvc := logs.New(st.Queries)
	consoleSvc := console.New(st.Queries)
	clientHealthSvc := clienthealth.New(st.Queries)
	backupSvc := &backups.PanelService{Q: st.Queries, Settings: settingsSvc, Roles: rolesSvc}
	healthChecker := health.New(pool, st.Queries, rdb, nodeMgr)

	deps := &Deps{
		Cfg:                cfg,
		Store:              st,
		Redis:              rdb,
		Auth:               authMW,
		Cookies:            cookies,
		CSRF:               csrf,
		Users:              usersSvc,
		Roles:              rolesSvc,
		Settings:           settingsSvc,
		Audit:              auditLog,
		RateLimit:          ratelimit.NewWithOptions(rdb, ratelimit.Options{}),
		Cipher:             cipher,
		Nodes:              nodeSvc,
		Servers:            serversSvc,
		ServersAccess:      accessSvc,
		Aero:               aeroSvc,
		AeroCreator:        aeroCreator,
		SFTP:               sftpSvc,
		Console:            consoleSvc,
		ConsoleCmdLimiter:  serverssvc.NewConsoleCommandLimiter(rdb),
		Bus:                eventbus.NewBus(),
		Lifecycle:          serverssvc.NewLifecycleService(st.Queries, nodeMgr, nil, nil),
		ChangeVersion:      serverssvc.NewChangeVersionService(st.Queries, nodeMgr, nil, nil),
		DesiredSync:        serverssvc.NewDesiredSync(st.Queries, nodeMgr, nil, nil),
		ActionThrottle:     serverssvc.NewActionThrottler(rdb),
		Idempotency:        serverssvc.NewIdempotencyCache(rdb),
		Topology:           topoSvc,
		Templates:          tplSvc,
		Groups:             groupsSvc,
		Tags:               tagsSvc,
		Plugins:            pluginsSvc,
		Files:              filesSvc,
		Logs:               logsSvc,
		Health:             healthChecker,
		ClientHealth:       clientHealthSvc,
		Backup:             backupSvc,
		Jobs:               jobsDisp,
		Secrets:            secretsMgr,
		SecretsDataDir:     t.TempDir(),
		SecretsInstallPath: t.TempDir(),
	}

	// Default AccessService query: map admin-1 -> admin role so admin requests pass ACL checks.
	mdb.onRow("GetUserAuthStatus", true, nil)
	mdb.onRow("CountServerRelationsForChild", int64(0), nil)
	mdb.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "admin-1" {
			slug := "admin"
			return []any{&slug, []byte(`["*"]`)}, nil
		}
		if len(args) > 0 && args[0] == "op-1" {
			slug := "operator"
			return []any{&slug, []byte(`[]`)}, nil
		}
		if len(args) > 0 && args[0] == "viewer-1" {
			slug := "viewer"
			return []any{&slug, []byte(`[]`)}, nil
		}
		return nil, pgx.ErrNoRows
	})

	return &routeTestEnv{
		t: t, db: mdb, mr: mr, rdb: rdb, reg: reg, hb: hb,
		cfg: cfg, store: st, rolesSvc: rolesSvc, deps: deps,
	}
}

func (e *routeTestEnv) router(register func(chi.Router)) chi.Router {
	r := chi.NewRouter()
	r.Route("/api", register)
	return r
}

func (e *routeTestEnv) sign(userID, role, roleID string, perms ...string) string {
	e.t.Helper()
	tok, err := auth.SignAccessToken(testJWTSecret, auth.Claims{
		UserID: userID, Username: userID, Role: role, RoleID: roleID, Permissions: perms,
	}, time.Hour)
	require.NoError(e.t, err)
	return tok
}

func (e *routeTestEnv) adminToken() string {
	return e.sign("admin-1", "admin", "r-admin", "*")
}

func (e *routeTestEnv) devToken() string {
	return e.sign("dev-1", "developer", "r-dev", "users.read", "users.create", "users.update", "users.delete", "settings.read", "settings.update")
}

func (e *routeTestEnv) opToken() string {
	return e.sign("op-1", "operator", "r-op", "servers.read", "servers.update", "servers.execute", "nodes.read", "jobs.read", "jobs.create", "tags.read", "tags.update")
}

func (e *routeTestEnv) viewerToken() string {
	return e.sign("viewer-1", "viewer", "r-viewer", "servers.read", "nodes.read", "logs.read")
}

func (e *routeTestEnv) registerDaemon(nodeID string, fn func(ev *services.ControlEvent) (bool, string, []byte)) {
	e.reg.Register(nodeID, func(ev *services.ControlEvent) error {
		ok, errMsg, data := fn(ev)
		var payload any
		if len(data) > 0 {
			payload = json.RawMessage(data)
		}
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), ok, errMsg, payload)
		go e.reg.HandleDaemonEvent(nodeID, &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})
}

func doReq(r http.Handler, method, target, token string, body any, headers ...[2]string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		switch b := body.(type) {
		case string:
			reader = strings.NewReader(b)
		case []byte:
			reader = bytes.NewReader(b)
		default:
			raw, _ := json.Marshal(b)
			reader = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, h := range headers {
		req.Header.Set(h[0], h[1])
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func (e *routeTestEnv) doWithCSRF(r http.Handler, method, target, token string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	csrfTok := e.deps.CSRF.CreateToken()
	var reader io.Reader
	if body != nil {
		switch b := body.(type) {
		case string:
			reader = strings.NewReader(b)
		default:
			raw, _ := json.Marshal(b)
			reader = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.AddCookie(&http.Cookie{Name: auth.CSRFCookie, Value: csrfTok})
	req.Header.Set(auth.CSRFHeader, csrfTok)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

type testEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details any    `json:"details"`
	} `json:"error"`
}

func parseEnvelope(t *testing.T, rec *httptest.ResponseRecorder) testEnvelope {
	t.Helper()
	var env testEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), "body=%s", rec.Body.String())
	return env
}
