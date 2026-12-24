//go:build integration

package testutil

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/app"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/redisx"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
)

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func defaultTestDatabaseURL() string {
	u := &url.URL{
		Scheme: "postgresql",
		User:   url.UserPassword(envOrDefault("TEST_DB_USER", "aelion"), envOrDefault("TEST_DB_PASSWORD", "aelion_dev")),
		Host:   envOrDefault("TEST_DB_HOST", "localhost:5432"),
		Path:   "/" + envOrDefault("TEST_DB_NAME", "aelion_dev"),
	}
	return u.String()
}

func defaultTestRedisURL() string {
	u := &url.URL{
		Scheme: "redis",
		User:   url.UserPassword("", envOrDefault("TEST_REDIS_PASSWORD", "aelion_redis_dev")),
		Host:   envOrDefault("TEST_REDIS_HOST", "localhost:6380"),
		Path:   "/0",
	}
	return u.String()
}

func SkipIfUnavailable(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pingPostgres(ctx, DatabaseAdminURL()); err != nil {
		t.Skipf("postgres not available: %v", err)
	}
	if err := pingRedis(ctx, RedisURL()); err != nil {
		t.Skipf("redis not available: %v", err)
	}
}

func DatabaseAdminURL() string {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	return defaultTestDatabaseURL()
}

func RedisURL() string {
	if v := os.Getenv("TEST_REDIS_URL"); v != "" {
		return v
	}
	return defaultTestRedisURL()
}

type Harness struct {
	T           *testing.T
	Ctx         context.Context
	Cancel      context.CancelFunc
	Store       *store.Store
	Redis       *redis.Client
	Config      *config.Config
	Router      http.Handler
	DaemonMux   http.Handler
	Modules     *app.Modules
	Bus         *eventbus.Bus
	Publisher   *eventbus.Publisher
	Dispatcher  *jobs.Dispatcher
	PanelServer *httptest.Server
	DaemonSrv   *httptest.Server
	DataDir     string
}

func NewHarness(t *testing.T) *Harness {
	t.Helper()
	SkipIfUnavailable(t)
	applog.InitTest()

	ctx, cancel := context.WithCancel(context.Background())
	dbURL, dropDB := CreateIsolatedDatabase(t, DatabaseAdminURL())
	t.Cleanup(dropDB)

	st, err := store.Connect(ctx, dbURL)
	if err != nil {
		cancel()
		t.Fatalf("connect postgres: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		st.Close()
		cancel()
		t.Fatalf("migrate postgres: %v", err)
	}
	if err := jobs.MigrateRiver(ctx, st.Pool); err != nil {
		st.Close()
		cancel()
		t.Fatalf("migrate river: %v", err)
	}

	rdb, err := redisx.Connect(ctx, RedisURL())
	if err != nil {
		st.Close()
		cancel()
		t.Fatalf("connect redis: %v", err)
	}
	_ = rdb.FlushDB(ctx).Err()

	cfg := testConfig(dbURL, RedisURL())
	bus := eventbus.NewBus()
	publisher := eventbus.NewPublisher(bus, st.Queries)
	_ = store.NewLogSink(st, publisher)

	dataDir := t.TempDir()
	deps := &httpapi.Deps{
		Config: cfg,
		Mounts: map[string]http.Handler{},
	}
	mods, err := app.RegisterModules(ctx, app.Options{DataDir: dataDir, InstallPath: dataDir}, deps, st, rdb, bus, publisher)
	if err != nil {
		st.Close()
		rdb.Close()
		cancel()
		t.Fatalf("register modules: %v", err)
	}

	router := httpapi.NewRouter(deps)
	h2s := &http2.Server{}
	panelSrv := httptest.NewUnstartedServer(h2c.NewHandler(router, h2s))
	panelSrv.EnableHTTP2 = true
	panelSrv.Start()

	h := &Harness{
		T:           t,
		Ctx:         ctx,
		Cancel:      cancel,
		Store:       st,
		Redis:       rdb,
		Config:      cfg,
		Router:      router,
		DaemonMux:   mods.DaemonMux,
		Modules:     mods,
		Bus:         bus,
		Publisher:   publisher,
		Dispatcher:  mods.Dispatcher,
		PanelServer: panelSrv,
		DaemonSrv:   panelSrv,
		DataDir:     dataDir,
	}
	t.Cleanup(h.Close)
	return h
}

func (h *Harness) Close() {
	if h.PanelServer != nil {
		h.PanelServer.Close()
	}
	if h.DaemonSrv != nil && h.DaemonSrv != h.PanelServer {
		h.DaemonSrv.Close()
	}
	if h.Modules != nil && h.Modules.StopJobs != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = h.Modules.StopJobs(stopCtx)
		cancel()
	}
	if h.Cancel != nil {
		h.Cancel()
	}
	if h.Redis != nil {
		_ = h.Redis.Close()
	}
	if h.Store != nil {
		h.Store.Close()
	}
}

func testConfig(dbURL, redisURL string) *config.Config {
	return &config.Config{
		Server:   config.Server{Port: 0, Env: config.EnvTest, TrustProxy: false},
		Database: config.Database{URL: dbURL},
		Redis:    config.Redis{URL: redisURL},
		JWT: config.JWT{
			Secret:           "integration-test-jwt-secret",
			RefreshSecret:    "integration-test-refresh-secret",
			ExpiresIn:        "15m",
			RefreshExpiresIn: "7d",
		},
		CORS:      config.CORS{Origins: []string{"http://127.0.0.1"}, Credentials: true},
		RateLimit: config.RateLimit{Enabled: false},
		Uploads:   config.Uploads{Path: os.TempDir()},
		Security:  config.Security{BcryptRounds: 4, MinPasswordLength: 8},
	}
}

func CreateIsolatedDatabase(t *testing.T, adminURL string) (string, func()) {
	t.Helper()
	ctx := context.Background()
	var b [8]byte
	_, _ = rand.Read(b[:])
	name := "aelion_test_" + hex.EncodeToString(b[:])

	admin, err := store.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}
	defer admin.Close()

	if _, err := admin.Pool.Exec(ctx, "CREATE DATABASE "+quoteIdent(name)); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse database url: %v", err)
	}
	u.Path = "/" + name

	drop := func() {
		admin2, err := store.Connect(context.Background(), adminURL)
		if err != nil {
			return
		}
		defer admin2.Close()
		_, _ = admin2.Pool.Exec(context.Background(), "DROP DATABASE IF EXISTS "+quoteIdent(name)+" WITH (FORCE)")
	}
	return u.String(), drop
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func pingPostgres(ctx context.Context, dbURL string) error {
	st, err := store.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer st.Close()
	return nil
}

func pingRedis(ctx context.Context, redisURL string) error {
	rdb, err := redisx.Connect(ctx, redisURL)
	if err != nil {
		return err
	}
	defer rdb.Close()
	return rdb.Ping(ctx).Err()
}

type Envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Message *string         `json:"message,omitempty"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (h *Harness) Do(method, path string, body any, headers http.Header) (*http.Response, Envelope) {
	h.T.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			h.T.Fatalf("marshal body: %v", err)
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(h.Ctx, method, h.PanelServer.URL+path, reader)
	if err != nil {
		h.T.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.T.Fatalf("do request: %v", err)
	}
	var env Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		resp.Body.Close()
		h.T.Fatalf("decode envelope from %s %s: %v", method, path, err)
	}
	resp.Body.Close()
	return resp, env
}

func MustSuccess(t *testing.T, resp *http.Response, env Envelope, dst any) {
	t.Helper()
	if resp != nil && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		t.Fatalf("expected 2xx, got %d: %+v", resp.StatusCode, env)
	}
	if !env.Success {
		t.Fatalf("expected success envelope, got %+v", env)
	}
	if dst != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, dst); err != nil {
			t.Fatalf("decode data: %v", err)
		}
	}
}

func MustError(t *testing.T, resp *http.Response, env Envelope, status int, code string) {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("expected status %d, got %d: %+v", status, resp.StatusCode, env)
	}
	if env.Success || env.Error == nil {
		t.Fatalf("expected error envelope, got %+v", env)
	}
	if code != "" && env.Error.Code != code {
		t.Fatalf("expected error code %s, got %s", code, env.Error.Code)
	}
}

func (h *Harness) CompleteSetup() string {
	h.T.Helper()
	_, env := h.Do(http.MethodGet, "/api/setup/status", nil, nil)
	MustSuccess(h.T, nil, env, nil)

	token, err := os.ReadFile(filepath.Join(h.DataDir, "setup.token"))
	if err != nil {
		h.T.Fatalf("read setup token: %v", err)
	}

	body := map[string]any{
		"adminUsername": "admin",
		"adminPassword": "AdminPass123!",
		"adminEmail":    "admin@test.local",
		"siteName":      "Integration Test",
		"frontendUrl":   h.PanelServer.URL,
		"backendUrl":    h.PanelServer.URL,
	}
	headers := http.Header{}
	headers.Set("X-Setup-Token", strings.TrimSpace(string(token)))
	resp, env := h.Do(http.MethodPost, "/api/setup/complete", body, headers)
	var out struct {
		Admin struct {
			Password string `json:"password"`
		} `json:"admin"`
	}
	MustSuccess(h.T, resp, env, &out)
	return out.Admin.Password
}

func WaitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", timeout)
}

func FormatDaemonChallenge(nodeID, privateKeyPEM string) (challenge, signature string, timestamp int64, err error) {
	buf := make([]byte, 16)
	if _, err = rand.Read(buf); err != nil {
		return "", "", 0, err
	}
	timestamp = time.Now().UnixMilli()
	challenge = fmt.Sprintf("%s:%d:%x", nodeID, timestamp, buf)
	sig, err := signDaemonChallenge(challenge, privateKeyPEM)
	return challenge, sig, timestamp, err
}
