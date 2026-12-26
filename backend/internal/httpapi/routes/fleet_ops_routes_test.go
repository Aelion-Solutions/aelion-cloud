package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

func TestFleetOpsAndGracefulDrainHTTPRoutes(t *testing.T) {
	applog.InitTest()
	secret := "test-jwt-secret-minimum-length-32-chars"
	cfg := &config.Config{JWT: config.JWT{Secret: secret, ExpiresIn: "15m"}}
	dataDir := t.TempDir()

	// Seed two cached aero versions for rollback route test.
	for _, ver := range []string{"0.7.0", "0.7.1"} {
		dir := filepath.Join(dataDir, "aero-plugins", "aero", ver)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "aero-paper-"+ver+".jar"), []byte("jar-"+ver), 0o644); err != nil {
			t.Fatalf("write jar: %v", err)
		}
	}

	mdb := newMockDB()
	storedSettings := map[string]db.SystemSetting{}
	var settingsMu sync.Mutex
	mdb.onRowFn("GetSetting", func(args ...any) (any, error) {
		settingsMu.Lock()
		defer settingsMu.Unlock()
		if len(args) > 0 {
			if row, ok := storedSettings[args[0].(string)]; ok {
				return row, nil
			}
		}
		return nil, pgx.ErrNoRows
	})
	mdb.onRowFn("UpsertSetting", func(args ...any) (any, error) {
		settingsMu.Lock()
		defer settingsMu.Unlock()
		row := db.SystemSetting{
			ID:       args[0].(string),
			Key:      args[1].(string),
			Value:    args[2].(string),
			Type:     args[3].(string),
			Category: args[4].(string),
		}
		storedSettings[row.Key] = row
		return row, nil
	})
	nodeVer := "0.8.0"
	mdb.onRows("ListNodes", []db.Node{{ID: "node-1", Name: "eu-1"}}, nil)
	mdb.onRows("ListNodeHardware", []db.NodeHardware{{NodeID: "node-1", DaemonVersion: &nodeVer}}, nil)
	mdb.onRow("GetNodeByID", db.Node{ID: "node-1", Name: "eu-1"}, nil)
	mdb.onRow("GetNodeHardwareByNodeID", db.NodeHardware{NodeID: "node-1", DaemonVersion: &nodeVer}, nil)
	mdb.onRows("ListServers", []db.Server{
		{ID: "srv-1", Name: "lobby-1", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING},
	}, nil)
	mdb.onRow("GetServerByID", db.Server{
		ID: "srv-1", Name: "lobby-1", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING,
	}, nil)
	mdb.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		slug := "admin"
		return []any{&slug, []byte(`["*"]`)}, nil
	})

	st := &store.Store{Queries: db.New(mdb)}
	settingsSvc := settings.NewService(st, cfg)
	reg := sessionregistry.New()
	var (
		rpcMu       sync.Mutex
		sawStopCtrl bool
	)
	reg.Register("node-1", func(ev *servicespb.ControlEvent) error {
		var payload []byte
		switch ev.Event.(type) {
		case *servicespb.ControlEvent_TriggerDaemonUpdate:
			payload, _ = json.Marshal(map[string]any{
				"currentVersion": "0.8.0", "targetVersion": "v0.9.0", "channel": "stable",
				"updateAvailable": true, "verifiedSignature": true, "verifiedChecksum": true,
				"dryRun": true, "status": "verified_dry_run",
			})
		case *servicespb.ControlEvent_ScanServerPlugins:
			payload, _ = json.Marshal(map[string]any{
				"serverId": "srv-1",
				"plugins": []map[string]any{
					{"filename": "aero-paper-0.7.1.jar", "name": "AelionAero", "version": "0.7.1", "sha256": "abc123", "sizeBytes": 50},
				},
			})
		case *servicespb.ControlEvent_StopServer:
			rpcMu.Lock()
			sawStopCtrl = true
			rpcMu.Unlock()
		}
		var data any
		if len(payload) > 0 {
			data = json.RawMessage(payload)
		}
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", data)
		go reg.HandleDaemonEvent("node-1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	nodeMgr := nodessvc.NewManager(reg, st.Queries, events.Nop{}, 5*time.Second)
	nodeMgr.RegisterNode("node-1")
	nodeMgr.SetDaemonVersion("node-1", "0.8.0")
	nodesSvc := nodessvc.NewService(st, nodeMgr, settingsSvc, nil, cfg, events.Nop{}, nil)

	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-updater", Slug: "updater", Permissions: []string{"system.update", "settings.read"}, Hierarchy: 500},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"settings.read", "servers.read"}, Hierarchy: 100},
	)
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, nil)
	pluginsSvc := plugins.NewService(st.Queries, nodeMgr, settingsSvc, "", dataDir)
	lifecycleSvc := serverssvc.NewLifecycleService(st.Queries, nodeMgr, serverssvc.NopAeroInjector{}, events.NopPublisher{})

	deps := &Deps{
		Cfg:            cfg,
		Store:          st,
		Auth:           authMW,
		Nodes:          nodesSvc,
		ServersAccess:  serverssvc.NewAccessService(st, rolesSvc),
		Lifecycle:      lifecycleSvc,
		ActionThrottle: serverssvc.NewActionThrottler(nil),
		Idempotency:    serverssvc.NewIdempotencyCache(nil),
		Plugins:        pluginsSvc,
		Audit:          audit.New(&store.Store{}),
		UpdateChecker: updater.NewStatusChecker(updater.StatusCheckerConfig{
			CurrentVersion: "0.8.0",
			DefaultChannel: updater.ChannelStable,
			HTTPClient: &http.Client{
				Transport: fleetRoundTripFunc(func(_ *http.Request) (*http.Response, error) {
					body, _ := json.Marshal([]updater.Release{{TagName: "v0.9.0", HTMLURL: "https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/v0.9.0"}})
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       io.NopCloser(bytes.NewReader(body)),
					}, nil
				}),
			},
		}),
		PanelUpgradeFn: func(_ context.Context, in updater.PanelUpdateInput) (*updater.PanelUpdateResult, error) {
			return &updater.PanelUpdateResult{
				CurrentVersion: "0.8.0", TargetVersion: "v0.9.0", Channel: "stable",
				UpdateAvailable: true, VerifiedSignature: true, VerifiedChecksum: true,
				DryRun: in.DryRun, Status: "verified_dry_run",
			}, nil
		},
	}

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		deps.RegisterSystem(api)
		deps.RegisterNodes(api)
		deps.RegisterPlugins(api)
		deps.RegisterServers(api)
	})

	adminTok := issueTestToken(t, secret, "admin", []string{"*"})
	updaterTok := issueTestToken(t, secret, "updater", []string{"system.update", "settings.read"})
	viewerTok := issueTestToken(t, secret, "viewer", []string{"settings.read", "servers.read"})

	call := func(method, path, tok string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// F5: GET /api/system/update-status includes nodes fleet matrix.
	recStatus := call(http.MethodGet, "/api/system/update-status", updaterTok, nil)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("GET /system/update-status = %d body=%s", recStatus.Code, recStatus.Body.String())
	}
	var statusEnv struct {
		Success bool                 `json:"success"`
		Data    updater.UpdateStatus `json:"data"`
	}
	if err := json.Unmarshal(recStatus.Body.Bytes(), &statusEnv); err != nil || !statusEnv.Success || len(statusEnv.Data.Nodes) != 1 || statusEnv.Data.Nodes[0].NodeID != "node-1" || !statusEnv.Data.Nodes[0].UpdateAvailable {
		t.Fatalf("unexpected update-status fleet payload: %s", recStatus.Body.String())
	}

	// F5: POST /api/system/update enforces system.update permission.
	if rec := call(http.MethodPost, "/api/system/update", viewerTok, map[string]any{"dryRun": true}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer POST /system/update = %d, want 403", rec.Code)
	}
	if rec := call(http.MethodPost, "/api/system/update", updaterTok, map[string]any{"channel": "stable", "dryRun": true}); rec.Code != http.StatusOK {
		t.Fatalf("updater POST /system/update = %d body=%s", rec.Code, rec.Body.String())
	}

	// F5: POST /api/nodes/{id}/update enforces system.update and forwards to daemon.
	if rec := call(http.MethodPost, "/api/nodes/node-1/update", viewerTok, map[string]any{"dryRun": true}); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer POST /nodes/node-1/update = %d, want 403", rec.Code)
	}
	if rec := call(http.MethodPost, "/api/nodes/node-1/update", adminTok, map[string]any{"channel": "stable", "dryRun": true}); rec.Code != http.StatusOK {
		t.Fatalf("admin POST /nodes/node-1/update = %d body=%s", rec.Code, rec.Body.String())
	}

	// F7: PUT pin, PUT scope, POST rollback, GET inventory.
	if rec := call(http.MethodPut, "/api/plugins/aelion/aero/pin", adminTok, map[string]any{"version": "0.7.1"}); rec.Code != http.StatusOK {
		t.Fatalf("PUT pin = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPut, "/api/plugins/aelion/signs/scope", adminTok, map[string]any{"mode": "scoped", "groupTypes": []string{"LOBBY"}}); rec.Code != http.StatusOK {
		t.Fatalf("PUT scope = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPost, "/api/plugins/aero/rollback", adminTok, map[string]any{"targetVersion": "0.7.0"}); rec.Code != http.StatusOK {
		t.Fatalf("POST rollback = %d body=%s", rec.Code, rec.Body.String())
	}
	recInv := call(http.MethodGet, "/api/plugins/inventory", adminTok, nil)
	if recInv.Code != http.StatusOK {
		t.Fatalf("GET inventory = %d body=%s", recInv.Code, recInv.Body.String())
	}
	var invEnv struct {
		Success bool                         `json:"success"`
		Data    plugins.FleetPluginInventory `json:"data"`
	}
	if err := json.Unmarshal(recInv.Body.Bytes(), &invEnv); err != nil || !invEnv.Success || len(invEnv.Data.Servers) != 1 || len(invEnv.Data.Servers[0].Plugins) != 1 {
		t.Fatalf("unexpected inventory payload: %s", recInv.Body.String())
	}

	// F8: POST /api/servers/{id}/restart with empty body stays 100% backwards-compatible.
	if rec := call(http.MethodPost, "/api/servers/srv-1/restart", adminTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("POST empty-body restart = %d body=%s", rec.Code, rec.Body.String())
	}

	// F8: POST /api/servers/{id}/stop accepts gracefulDrain JSON body.
	if rec := call(http.MethodPost, "/api/servers/srv-1/stop", adminTok, map[string]any{
		"gracefulDrain": true, "countdownSeconds": 0, "message": "Maintenance",
	}); rec.Code != http.StatusOK {
		t.Fatalf("POST graceful stop = %d body=%s", rec.Code, rec.Body.String())
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		rpcMu.Lock()
		done := sawStopCtrl
		rpcMu.Unlock()
		if done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected graceful stop goroutine to dispatch StopServer to daemon")
}

type fleetRoundTripFunc func(*http.Request) (*http.Response, error)

func (f fleetRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
