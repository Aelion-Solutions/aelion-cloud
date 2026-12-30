package app

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type appStubRow struct {
	scan func(dest ...any) error
}

func (r appStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type appEmptyRows struct{}

func (appEmptyRows) Close()                                       {}
func (appEmptyRows) Err() error                                   { return nil }
func (appEmptyRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (appEmptyRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (appEmptyRows) Next() bool                                   { return false }
func (appEmptyRows) Scan(...any) error                            { return nil }
func (appEmptyRows) Values() ([]any, error)                       { return nil, nil }
func (appEmptyRows) RawValues() [][]byte                          { return nil }
func (appEmptyRows) Conn() *pgx.Conn                              { return nil }

type appStubDB struct {
	settings       map[string]db.SystemSetting
	defaultSetting bool
	servers        map[string]db.Server
	setupState     *db.SetupState
	setupErr       error
	rolesExist     bool
	queryErr       error
	execErrBySQL   map[string]error
	queryRowErrSQL map[string]error
}

func (d *appStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	for substr, err := range d.execErrBySQL {
		if strings.Contains(sql, substr) {
			return pgconn.CommandTag{}, err
		}
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *appStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	return appEmptyRows{}, nil
}

func (d *appStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	for substr, err := range d.queryRowErrSQL {
		if strings.Contains(sql, substr) {
			return appStubRow{scan: func(...any) error { return err }}
		}
	}
	if strings.Contains(sql, "FROM setup_state") {
		if d.setupErr != nil {
			return appStubRow{scan: func(...any) error { return d.setupErr }}
		}
		if d.setupState != nil {
			st := *d.setupState
			return appStubRow{scan: func(dest ...any) error {
				*(dest[0].(*string)) = st.ID
				*(dest[1].(*bool)) = st.IsCompleted
				return nil
			}}
		}
	}
	if strings.Contains(sql, "FROM system_settings") && len(args) > 0 {
		key, _ := args[0].(string)
		if row, ok := d.settings[key]; ok {
			return appStubRow{scan: func(dest ...any) error {
				*(dest[0].(*string)) = row.ID
				*(dest[1].(*string)) = row.Key
				*(dest[2].(*string)) = row.Value
				*(dest[3].(*string)) = row.Type
				*(dest[4].(*string)) = row.Category
				return nil
			}}
		}
		if d.defaultSetting {
			return appStubRow{scan: func(dest ...any) error {
				*(dest[0].(*string)) = "s-def"
				*(dest[1].(*string)) = key
				*(dest[2].(*string)) = "true"
				*(dest[3].(*string)) = "string"
				*(dest[4].(*string)) = "general"
				return nil
			}}
		}
	}
	if strings.Contains(sql, "FROM roles") && d.rolesExist && len(args) > 0 {
		slug, _ := args[0].(string)
		return appStubRow{scan: func(dest ...any) error {
			*(dest[0].(*string)) = "role-" + slug
			*(dest[1].(*string)) = slug
			*(dest[2].(*string)) = slug
			*(dest[7].(*bool)) = false // IsSystem=false avoids extra update query
			return nil
		}}
	}
	if strings.Contains(sql, "FROM servers") && !strings.Contains(sql, "GetServerModuleSources") && len(args) > 0 {
		id, _ := args[0].(string)
		if srv, ok := d.servers[id]; ok {
			return appStubRow{scan: func(dest ...any) error {
				*(dest[0].(*string)) = srv.ID
				*(dest[1].(*string)) = srv.Name
				*(dest[3].(*string)) = srv.NodeID
				*(dest[4].(*db.ServerSoftware)) = srv.Software
				*(dest[5].(*string)) = srv.Version
				return nil
			}}
		}
	}
	return appStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func TestAdapters(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()

	// pluginInstallerAdapter: disabled plugins -> nil error; missing server -> error.
	stub := &appStubDB{
		settings: map[string]db.SystemSetting{
			"aero.plugins.enabled": {ID: "1", Key: "aero.plugins.enabled", Value: "false", Type: "boolean", Category: "aero"},
		},
		servers: map[string]db.Server{
			"srv-ok": {ID: "srv-ok", Name: "Vanilla", NodeID: "n-1", Software: db.ServerSoftwareVANILLA, Version: "1.21.4"},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	settingsSvc := settings.NewService(st, nil)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	pluginSvc := plugins.NewService(q, mgr, settingsSvc, "", t.TempDir())

	adapter := pluginInstallerAdapter{svc: pluginSvc}
	// Missing server returns error from InstallJarOnDaemon -> converted to Go error.
	if err := adapter.InstallAllOnDaemon(ctx, "missing-srv"); err == nil {
		t.Fatal("expected error when server not found")
	}
	// Existing server with plugins disabled returns nil cleanly.
	if err := adapter.InstallAllOnDaemon(ctx, "srv-ok"); err != nil {
		t.Fatalf("expected nil for disabled plugins on existing server, got %v", err)
	}

	// offlinePurgerAdapter: empty offline nodes -> nil; DB error -> error.
	grpSvc := groups.NewService(q, mgr, nil, nil, nil, nil, nil, nil, nil, nil)
	purger := offlinePurgerAdapter{svc: grpSvc, life: groups.NewNodeLifecycle(grpSvc)}
	if err := purger.PurgeOfflineEphemeral(ctx, []string{"n-1"}); err != nil {
		t.Fatalf("PurgeOfflineEphemeral ok path: %v", err)
	}
	stub.queryErr = errors.New("db failed")
	if err := purger.PurgeOfflineEphemeral(ctx, []string{"n-1"}); err == nil {
		t.Fatal("expected PurgeOfflineEphemeral error")
	}
}

func TestCLIHelpersPanelProgramAndHelpSubcommands(t *testing.T) {
	if errorsIsCanceled(nil) {
		t.Fatal("nil is not canceled")
	}
	if !errorsIsCanceled(context.Canceled) {
		t.Fatal("context.Canceled should match")
	}
	if !errorsIsCanceled(errors.New("wrapped: context canceled")) {
		t.Fatal("wrapped context canceled should match")
	}
	if errorsIsCanceled(errors.New("other error")) {
		t.Fatal("unrelated error should not match")
	}

	// panelProgram.Stop variations without launching real Run.
	var emptyProg panelProgram
	if err := emptyProg.Stop(nil); err != nil {
		t.Fatalf("empty Stop: %v", err)
	}

	canceled := false
	progCanceled := &panelProgram{
		cancel: func() { canceled = true },
		done:   make(chan error, 1),
	}
	progCanceled.done <- context.Canceled
	if err := progCanceled.Stop(nil); err != nil || !canceled {
		t.Fatalf("Stop(canceled) = (%v, canceled=%v)", err, canceled)
	}

	boom := errors.New("fatal startup")
	progErr := &panelProgram{done: make(chan error, 1)}
	progErr.done <- boom
	if err := progErr.Stop(nil); !errors.Is(err, boom) {
		t.Fatalf("Stop(boom) = %v, want %v", err, boom)
	}

	progOK := &panelProgram{done: make(chan error, 1)}
	progOK.done <- nil
	if err := progOK.Stop(nil); err != nil {
		t.Fatalf("Stop(nil) = %v", err)
	}

	// panelProgram.Start runs Run in background and Stop surfaces fast config failure.
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	t.Setenv("AELION_ENV", "production")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("JWT_REFRESH_SECRET", "")
	var liveProg panelProgram
	if err := liveProg.Start(nil); err != nil {
		t.Fatalf("panelProgram.Start: %v", err)
	}
	if err := liveProg.Stop(nil); err == nil {
		t.Fatal("expected panelProgram.Stop to return config validation error from Run")
	}

	// Without a stop request the failure has to reach the caller, otherwise the
	// service hangs in "activating" with an empty log.
	failed := make(chan error, 1)
	failingProg := panelProgram{failed: func(err error) { failed <- err }}
	if err := failingProg.Start(nil); err != nil {
		t.Fatalf("panelProgram.Start: %v", err)
	}
	select {
	case err := <-failed:
		if !strings.Contains(err.Error(), "JWT_SECRET") {
			t.Fatalf("failed(%v), want the config error", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("startup failure was not reported")
	}

	// Capture stdout for Main("--no-ui", "--help") and Main("upgrade", "--help").
	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })
	t.Setenv("SERVE_UI", "true")

	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	os.Args = []string{"aelion-panel", "--no-ui", "--help"}
	Main("aelion-panel")
	_ = w.Close()
	os.Stdout = origStdout

	out, _ := io.ReadAll(r)
	_ = r.Close()
	if !strings.Contains(string(out), "Aelion Cloud Panel") {
		t.Fatalf("expected help output, got %q", string(out))
	}
	if os.Getenv("SERVE_UI") != "false" {
		t.Fatalf("expected SERVE_UI=false from --no-ui, got %q", os.Getenv("SERVE_UI"))
	}

	// upgrade --help exits cleanly without fatal.
	os.Args = []string{"aelion-panel", "upgrade", "--help"}
	Main("aelion-panel")
}

func TestHTTPSRedirectAndAvatarStatic(t *testing.T) {
	t.Parallel()

	// httpsRedirect on 443 omits port; custom port preserves it, and ignores untrusted Host headers.
	rec443 := httptest.NewRecorder()
	req443 := httptest.NewRequest(http.MethodGet, "http://evil.example.com:8080/servers?page=2", nil)
	req443.Host = "evil.example.com:8080"
	httpsRedirect(443, "panel.example.com").ServeHTTP(rec443, req443)
	if rec443.Code != http.StatusMovedPermanently || rec443.Header().Get("Location") != "https://panel.example.com/servers?page=2" {
		t.Fatalf("redirect 443 = (%d, %q)", rec443.Code, rec443.Header().Get("Location"))
	}

	rec8443 := httptest.NewRecorder()
	req8443 := httptest.NewRequest(http.MethodGet, "http://evil.example.com/api/health", nil)
	req8443.Host = "evil.example.com"
	httpsRedirect(8443, "panel.example.com").ServeHTTP(rec8443, req8443)
	if rec8443.Code != http.StatusMovedPermanently || rec8443.Header().Get("Location") != "https://panel.example.com:8443/api/health" {
		t.Fatalf("redirect 8443 = (%d, %q)", rec8443.Code, rec8443.Header().Get("Location"))
	}

	// avatarStatic guards and static serving.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "u1.png"), []byte("png-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := avatarStatic(dir)

	for _, badPath := range []string{"/uploads/avatars/", "/uploads/avatars", "/uploads/avatars/.hidden", "/uploads/avatars/../secret"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, badPath, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("avatarStatic(%q) = %d, want 404", badPath, rec.Code)
		}
	}

	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/uploads/avatars/u1.png", nil))
	if recOK.Code != http.StatusOK || recOK.Body.String() != "png-data" {
		t.Fatalf("avatarStatic ok = (%d, %q)", recOK.Code, recOK.Body.String())
	}
	if !strings.Contains(recOK.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("missing immutable Cache-Control: %q", recOK.Header().Get("Cache-Control"))
	}
}

func TestRunStartupFailurePaths(t *testing.T) {
	t.Cleanup(applog.InitTest)

	// 1. appdir.Ensure failure when AELION_DATA_DIR is a regular file.
	filePath := filepath.Join(t.TempDir(), "file-not-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_DATA_DIR", filePath)
	if err := Run(context.Background()); err == nil || !strings.Contains(err.Error(), "app dir:") {
		t.Fatalf("expected app dir error, got %v", err)
	}

	// 2. config.Load validation error in production without JWT secrets.
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	t.Setenv("AELION_ENV", "production")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("JWT_REFRESH_SECRET", "")
	if err := Run(context.Background()); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected config validation error, got %v", err)
	}

	// 3. Valid dev config with unreachable Postgres fails at store.Connect after init & deprecated warning.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	t.Setenv("AELION_ENV", "development")
	t.Setenv("LOG_FILE", "false")
	t.Setenv("PARITY_DATABASE_URL", "postgres://test:test@"+closedAddr+"/test?sslmode=disable&connect_timeout=1")
	t.Setenv("PARITY_DAEMON_RPC_PORT", "50051")
	if err := Run(context.Background()); err == nil {
		t.Fatal("expected Run to fail connecting to unreachable Postgres")
	}
}

func TestRegisterModulesBranches(t *testing.T) {
	applog.InitTest()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	stub := &appStubDB{}
	q := db.New(stub)
	bus := eventbus.NewBus()
	pub := eventbus.NewPublisher(bus, q)

	// 1. Production without TWO_FACTOR_ENCRYPTION_KEY fails at TOTP cipher.
	t.Setenv("TWO_FACTOR_ENCRYPTION_KEY", "")
	prodDeps := &httpapi.Deps{
		Config: &config.Config{Server: config.Server{Env: config.EnvProduction}},
		Mounts: map[string]http.Handler{},
	}
	if _, err := RegisterModules(context.Background(), Options{DataDir: t.TempDir(), InstallPath: t.TempDir()}, prodDeps, &store.Store{Queries: q}, rdb, bus, pub); err == nil || !strings.Contains(err.Error(), "totp cipher") {
		t.Fatalf("expected totp cipher error, got %v", err)
	}

	// 2. Password-protected secrets.enc fails unlock.
	pwDataDir := t.TempDir()
	pwInstall := filepath.Join(pwDataDir, "install")
	if _, _, err := secrets.Initialize(pwDataDir, pwInstall, "unlock-pw"); err != nil {
		t.Fatal(err)
	}
	devDeps := &httpapi.Deps{
		Config: &config.Config{
			Server: config.Server{Env: config.EnvDevelopment},
			JWT:    config.JWT{Secret: "dev-test-secret", RefreshSecret: "dev-test-refresh"},
		},
		Mounts: map[string]http.Handler{},
	}
	if _, err := RegisterModules(context.Background(), Options{DataDir: pwDataDir, InstallPath: pwInstall}, devDeps, &store.Store{Queries: q}, rdb, bus, pub); err == nil || !strings.Contains(err.Error(), "unlock secrets") {
		t.Fatalf("expected unlock secrets error, got %v", err)
	}

	// 3. Valid secrets + moved installPath (RequiresMigration) + no secrets: exercise full module wiring up to River start.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()
	poolCfg, err := pgxpool.ParseConfig("postgres://test:test@" + closedAddr + "/test?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	unlockedDir := t.TempDir()
	unlockedInstall := filepath.Join(unlockedDir, "install")
	if _, _, err := secrets.Initialize(unlockedDir, unlockedInstall, ""); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		opts Options
	}{
		{"unlocked secrets", Options{DataDir: unlockedDir, InstallPath: unlockedInstall}},
		{"requires migration", Options{DataDir: unlockedDir, InstallPath: filepath.Join(unlockedDir, "moved")}},
		{"no secrets file", Options{DataDir: t.TempDir(), InstallPath: t.TempDir()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel() // fail riverClient.Start immediately and stop all background loops cleanly
			deps := &httpapi.Deps{
				Config: &config.Config{
					Server: config.Server{Env: config.EnvDevelopment},
					JWT:    config.JWT{Secret: "dev-test-secret", RefreshSecret: "dev-test-refresh"},
				},
				Mounts: map[string]http.Handler{},
			}
			_, err := RegisterModules(ctx, tc.opts, deps, &store.Store{Pool: pool, Queries: q}, rdb, bus, pub)
			if err == nil || !strings.Contains(err.Error(), "river client") {
				t.Fatalf("expected river client start error after module wiring, got %v", err)
			}
		})
	}

	// 4. Full RegisterModules completion (both setup completed and pending setup token)
	// plus startup DB error branches using an in-process fake PG wire server for River's initial connect check.
	pgAddr := startFakePGForApp(t)
	livePoolCfg, err := pgxpool.ParseConfig("postgres://test:test@" + pgAddr + "/test?sslmode=disable&connect_timeout=1&default_query_exec_mode=simple_protocol")
	if err != nil {
		t.Fatal(err)
	}
	livePool, err := pgxpool.NewWithConfig(context.Background(), livePoolCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(livePool.Close)

	runFull := func(t *testing.T, stDB *appStubDB, dataDir string, rateLimit bool) (*Modules, *httpapi.Deps, error) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		qq := db.New(stDB)
		b := eventbus.NewBus()
		p := eventbus.NewPublisher(b, qq)
		deps := &httpapi.Deps{
			Config: &config.Config{
				Server:    config.Server{Env: config.EnvDevelopment},
				JWT:       config.JWT{Secret: "dev-test-secret", RefreshSecret: "dev-test-refresh"},
				RateLimit: config.RateLimit{Enabled: rateLimit, WindowMs: 60000, MaxRequests: 100},
			},
			Mounts: map[string]http.Handler{},
		}
		mods, err := RegisterModules(ctx, Options{DataDir: dataDir, InstallPath: dataDir}, deps, &store.Store{Pool: livePool, Queries: qq}, rdb, b, p)
		if mods != nil && mods.StopJobs != nil {
			t.Cleanup(func() {
				cancel()
				stopCtx, stopCancel := context.WithCancel(context.Background())
				stopCancel()
				_ = mods.StopJobs(stopCtx)
			})
		}
		return mods, deps, err
	}

	t.Run("full wiring setup incomplete and router build", func(t *testing.T) {
		dir := t.TempDir()
		mods, deps, err := runFull(t, &appStubDB{
			defaultSetting: true,
			rolesExist:     true,
			setupState:     &db.SetupState{ID: "setup", IsCompleted: false},
		}, dir, true)
		if err != nil {
			t.Fatalf("RegisterModules failed: %v", err)
		}
		if mods.RouteDeps == nil || mods.DaemonMux == nil || mods.NodeManager == nil || mods.Dispatcher == nil {
			t.Fatalf("incomplete Modules returned: %+v", mods)
		}
		// Build the Chi router to exercise all APIRoutes registrations and rate limit middleware.
		router := httpapi.NewRouter(deps)
		if router == nil {
			t.Fatal("expected non-nil router")
		}
		if _, err := os.Stat(filepath.Join(dir, "setup.token")); err != nil {
			t.Fatalf("expected setup.token created when setup incomplete: %v", err)
		}
	})

	t.Run("full wiring setup completed clears token", func(t *testing.T) {
		dir := t.TempDir()
		tokenPath := filepath.Join(dir, "setup.token")
		if err := os.WriteFile(tokenPath, []byte("stale-token"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := runFull(t, &appStubDB{
			defaultSetting: true,
			rolesExist:     true,
			setupState:     &db.SetupState{ID: "setup", IsCompleted: true},
		}, dir, false)
		if err != nil {
			t.Fatalf("RegisterModules completed failed: %v", err)
		}
		if _, err := os.Stat(tokenPath); !os.IsNotExist(err) {
			t.Fatalf("expected setup.token removed when setup completed, stat err=%v", err)
		}
	})

	t.Run("startup DB errors propagate", func(t *testing.T) {
		errCases := []struct {
			name     string
			stub     *appStubDB
			wantText string
		}{
			{
				name:     "ensure setup state",
				stub:     &appStubDB{execErrBySQL: map[string]error{"setup_state": errors.New("ensure boom")}},
				wantText: "ensure setup state",
			},
			{
				name:     "get setup state",
				stub:     &appStubDB{setupErr: errors.New("get setup boom")},
				wantText: "get setup state",
			},
			{
				name: "initialize settings",
				stub: &appStubDB{
					setupState:     &db.SetupState{ID: "setup", IsCompleted: true},
					queryRowErrSQL: map[string]error{"system_settings": errors.New("settings boom")},
				},
				wantText: "initialize settings",
			},
			{
				name: "seed permissions",
				stub: &appStubDB{
					defaultSetting: true,
					setupState:     &db.SetupState{ID: "setup", IsCompleted: true},
					execErrBySQL:   map[string]error{"permission_categories": errors.New("perm boom")},
				},
				wantText: "seed permissions",
			},
			{
				name: "initialize roles",
				stub: &appStubDB{
					defaultSetting: true,
					setupState:     &db.SetupState{ID: "setup", IsCompleted: true},
					queryRowErrSQL: map[string]error{"FROM roles": errors.New("roles boom")},
				},
				wantText: "initialize roles",
			},
		}
		for _, tc := range errCases {
			t.Run(tc.name, func(t *testing.T) {
				_, _, err := runFull(t, tc.stub, t.TempDir(), false)
				if err == nil || !strings.Contains(err.Error(), tc.wantText) {
					t.Fatalf("expected %q error, got %v", tc.wantText, err)
				}
			})
		}
	})
}

func startFakePGForApp(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake pg: %v", err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		mu.Unlock()
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
			go serveFakePGConn(conn)
		}
	}()
	return ln.Addr().String()
}

func sendPGFrame(w io.Writer, msgType byte, payload []byte) error {
	hdr := make([]byte, 5)
	hdr[0] = msgType
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)+4))
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	if len(payload) > 0 {
		_, err := w.Write(payload)
		return err
	}
	return nil
}

func serveFakePGConn(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	for {
		var lenBuf [4]byte
		if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(lenBuf[:])
		if n < 4 || n > 65536 {
			return
		}
		body := make([]byte, n-4)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		if len(body) >= 4 && binary.BigEndian.Uint32(body[:4]) == 80877103 {
			_, _ = conn.Write([]byte{'N'})
			continue
		}
		if err := sendPGFrame(conn, 'R', []byte{0, 0, 0, 0}); err != nil {
			return
		}
		if err := sendPGFrame(conn, 'S', []byte("standard_conforming_strings\x00on\x00")); err != nil {
			return
		}
		if err := sendPGFrame(conn, 'S', []byte("client_encoding\x00UTF8\x00")); err != nil {
			return
		}
		if err := sendPGFrame(conn, 'Z', []byte{'I'}); err != nil {
			return
		}
		break
	}
	for {
		var hdr [5]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(hdr[1:])
		if n < 4 || n > 65536 {
			return
		}
		if n > 4 {
			payload := make([]byte, n-4)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}
			if hdr[0] == 'Q' {
				sqlText := string(payload)
				switch {
				case strings.Contains(sqlText, "current_schema"):
					sendPGRow(conn,
						[]pgCol{{name: "coalesce", oid: 25}},
						[][]byte{[]byte("public")},
					)
				case strings.Contains(sqlText, "river_queue") && strings.Contains(sqlText, "INSERT INTO"):
					ts := []byte("2026-01-01 00:00:00+00")
					sendPGRow(conn,
						[]pgCol{
							{name: "name", oid: 25},
							{name: "created_at", oid: 1184},
							{name: "metadata", oid: 3802},
							{name: "paused_at", oid: 1184},
							{name: "updated_at", oid: 1184},
						},
						[][]byte{[]byte("default"), ts, []byte("{}"), nil, ts},
					)
				default:
					_ = sendPGFrame(conn, 'C', []byte("OK\x00"))
				}
				_ = sendPGFrame(conn, 'Z', []byte{'I'})
				continue
			}
		}
		switch hdr[0] {
		case 'Q':
			_ = sendPGFrame(conn, 'I', nil)
			_ = sendPGFrame(conn, 'Z', []byte{'I'})
		case 'P':
			_ = sendPGFrame(conn, '1', nil)
		case 'B':
			_ = sendPGFrame(conn, '2', nil)
		case 'D':
			_ = sendPGFrame(conn, 'n', nil)
		case 'E':
			_ = sendPGFrame(conn, 'C', []byte{0})
		case 'S':
			_ = sendPGFrame(conn, 'Z', []byte{'I'})
		case 'X':
			return
		}
	}
}

type pgCol struct {
	name string
	oid  uint32
}

func sendPGRow(w io.Writer, cols []pgCol, vals [][]byte) {
	var rowDesc []byte
	rowDesc = binary.BigEndian.AppendUint16(rowDesc, uint16(len(cols)))
	for _, c := range cols {
		rowDesc = append(rowDesc, c.name...)
		rowDesc = append(rowDesc, 0)
		rowDesc = binary.BigEndian.AppendUint32(rowDesc, 0)
		rowDesc = binary.BigEndian.AppendUint16(rowDesc, 0)
		rowDesc = binary.BigEndian.AppendUint32(rowDesc, c.oid)
		rowDesc = binary.BigEndian.AppendUint16(rowDesc, 0xffff)
		rowDesc = binary.BigEndian.AppendUint32(rowDesc, 0xffffffff)
		rowDesc = binary.BigEndian.AppendUint16(rowDesc, 0)
	}
	_ = sendPGFrame(w, 'T', rowDesc)

	var dataRow []byte
	dataRow = binary.BigEndian.AppendUint16(dataRow, uint16(len(vals)))
	for _, v := range vals {
		if v == nil {
			dataRow = binary.BigEndian.AppendUint32(dataRow, 0xffffffff)
		} else {
			dataRow = binary.BigEndian.AppendUint32(dataRow, uint32(len(v)))
			dataRow = append(dataRow, v...)
		}
	}
	_ = sendPGFrame(w, 'D', dataRow)
	_ = sendPGFrame(w, 'C', []byte("SELECT 1\x00"))
}
