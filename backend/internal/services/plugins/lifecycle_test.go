package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestPinScopeRollbackUpdateCheckAndFleetInventory(t *testing.T) {
	applog.InitTest()
	dataDir := t.TempDir()

	// Seed cached JARs on disk for aero (0.7.0, 0.7.2) so rollback works offline.
	for _, ver := range []string{"0.7.0", "0.7.2"} {
		dir := filepath.Join(dataDir, "aero-plugins", "aero", ver)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir cache: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "aero-paper-"+ver+".jar"), []byte("jar-"+ver), 0o644); err != nil {
			t.Fatalf("write jar: %v", err)
		}
	}

	stub := &lifecycleStubDB{
		scopeStubDB: &scopeStubDB{
			settings: map[string]db.SystemSetting{},
			servers: map[string]db.Server{
				"srv-1": {ID: "srv-1", Name: "lobby-1", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
			},
			groups: map[string]db.GetServerGroupByIDRow{},
		},
	}
	stub.serverList = []db.Server{stub.servers["srv-1"]}
	st := &store.Store{Queries: db.New(stub)}
	settingsSvc := settings.NewService(st, &config.Config{})
	reg := sessionregistry.New()
	nodeMgr := nodes.NewManager(reg, st.Queries, nil, 5*time.Second)

	svc := NewService(st.Queries, nodeMgr, settingsSvc, "", dataDir)
	svc.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var body []byte
			if strings.Contains(r.URL.Path, "aelion-aero") {
				body, _ = json.Marshal(ghRelease{
					TagName: "v0.8.0",
					Assets:  []ghAsset{{Name: "aero-paper-0.8.0.jar", Size: 10}},
				})
			} else {
				body, _ = json.Marshal(ghRelease{
					TagName: "v1.1.0",
					Assets:  []ghAsset{{Name: "aelion-signs-1.1.0.jar", Size: 10}},
				})
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(bytes.NewReader(body)),
			}, nil
		}),
	}

	// 1. SetPackagePin pins & unpins cleanly.
	pinRes, svcErr := svc.SetPackagePin(context.Background(), PackageAero, "v0.7.2", "admin-1")
	if svcErr != nil || pinRes.PinnedVersion != "0.7.2" || pinRes.Tracking != "pinned" {
		t.Fatalf("SetPackagePin pin failed: res=%+v err=%+v", pinRes, svcErr)
	}
	if _, badErr := svc.SetPackagePin(context.Background(), PackageAero, "../bad", "admin-1"); badErr == nil {
		t.Fatal("expected validation error for bad pin version")
	}

	// 2. SetPackageScope updates and persists declarative scope.
	scopeRes, svcErr := svc.SetPackageScope(context.Background(), PackageSigns, PluginScope{
		Mode:       ScopeModeScoped,
		GroupTypes: []string{"lobby", "game"},
		Tags:       []string{"hub"},
	}, "admin-1")
	if svcErr != nil || scopeRes.Scope.Mode != ScopeModeScoped || len(scopeRes.Scope.GroupTypes) != 2 {
		t.Fatalf("SetPackageScope failed: res=%+v err=%+v", scopeRes, svcErr)
	}
	if got := svc.GetPackageScope(context.Background(), PackageSigns); got.Mode != ScopeModeScoped || len(got.Tags) != 1 {
		t.Fatalf("GetPackageScope did not reflect persisted scope: %+v", got)
	}

	// 3. CheckForUpdates records latestRemoteVersion + lastCheckedAt.
	summary := svc.CheckForUpdates(context.Background(), false)
	if summary.CheckedAt == "" || summary.UpdatesAvailable < 1 || len(summary.Packages) == 0 {
		t.Fatalf("unexpected CheckForUpdates summary: %+v", summary)
	}
	rec, ok := svc.GetUpdateCheckRecord(string(PackageAero))
	if !ok || rec.LatestRemoteVersion != "0.8.0" || !rec.UpdateAvailable || rec.LastCheckedAt == "" {
		t.Fatalf("unexpected aero update record: ok=%v rec=%+v", ok, rec)
	}

	// 4. RollbackPlugin re-pins aero from 0.7.2 back to previous cached version 0.7.0.
	rbRes, svcErr := svc.RollbackPlugin(context.Background(), "aero", RollbackInput{}, "admin-1", nil)
	if svcErr != nil || rbRes.PreviousVersion != "0.7.2" || rbRes.TargetVersion != "0.7.0" || rbRes.PinnedVersion != "0.7.0" {
		t.Fatalf("RollbackPlugin failed: res=%+v err=%+v", rbRes, svcErr)
	}
	if _, missingErr := svc.RollbackPlugin(context.Background(), "aero", RollbackInput{TargetVersion: "0.1.0"}, "admin-1", nil); missingErr == nil || missingErr.Code != "PLUGIN_CACHE_NOT_FOUND" {
		t.Fatalf("expected PLUGIN_CACHE_NOT_FOUND for uncached version, got %+v", missingErr)
	}

	// 5. GetFleetPluginInventory queries daemon and detects drift (installed 0.7.2 vs pinned 0.7.0).
	reg.Register("node-1", func(ev *servicespb.ControlEvent) error {
		payload, _ := json.Marshal(map[string]any{
			"serverId": ev.GetScanServerPlugins().GetServerId(),
			"plugins": []InventoryPluginEntry{
				{Filename: "aero-paper-0.7.2.jar", Name: "AelionAero", Version: "0.7.2", SHA256: "deadbeef", SizeBytes: 1234},
				{Filename: "custom-thirdparty.jar", Name: "WorldEdit", Version: "7.3.0", SHA256: "cafebabe", SizeBytes: 9999},
			},
		})
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", json.RawMessage(payload))
		go reg.HandleDaemonEvent("node-1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	inv, svcErr := svc.GetFleetPluginInventory(context.Background(), InventoryFilter{})
	if svcErr != nil || len(inv.Servers) != 1 || len(inv.Servers[0].Plugins) != 2 {
		t.Fatalf("GetFleetPluginInventory failed: inv=%+v err=%+v", inv, svcErr)
	}
	p0 := inv.Servers[0].Plugins[0]
	p1 := inv.Servers[0].Plugins[1]
	if p0.ExpectedVersion != "0.7.0" || !p0.Drifted {
		t.Fatalf("expected aero 0.7.2 vs pinned 0.7.0 to be marked drifted: %+v", p0)
	}
	if p1.ExpectedVersion != "" || p1.Drifted {
		t.Fatalf("expected unmanaged plugin not to be marked drifted: %+v", p1)
	}
}

type lifecycleStubDB struct {
	*scopeStubDB
	serverList []db.Server
}

func (d *lifecycleStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListServers") {
		items := make([]any, len(d.serverList))
		for i, s := range d.serverList {
			items[i] = s
		}
		return &scopeStubRows{items: items}, nil
	}
	return d.scopeStubDB.Query(ctx, sql, args...)
}

func (d *lifecycleStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "UpsertSetting") && len(args) >= 5 {
		d.mu.Lock()
		row := db.SystemSetting{
			ID:       args[0].(string),
			Key:      args[1].(string),
			Value:    args[2].(string),
			Type:     args[3].(string),
			Category: args[4].(string),
		}
		d.settings[row.Key] = row
		d.mu.Unlock()
		return scopeStubRow{scan: func(dest ...any) error {
			*dest[0].(*string) = row.ID
			*dest[1].(*string) = row.Key
			*dest[2].(*string) = row.Value
			*dest[3].(*string) = row.Type
			*dest[4].(*string) = row.Category
			return nil
		}}
	}
	return d.scopeStubDB.QueryRow(ctx, sql, args...)
}
