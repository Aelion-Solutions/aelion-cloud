package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestCatalogHelpersAndCacheManagementAPI(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()

	// Catalog listing helpers.
	all := ListPackages()
	if len(all) != 3 {
		t.Fatalf("ListPackages len = %d, want 3", len(all))
	}
	installable := ListInstallablePackages()
	if len(installable) != 2 {
		t.Fatalf("ListInstallablePackages len = %d, want 2", len(installable))
	}
	if GetPackage("unknown") != nil || GetPackage("aero") == nil {
		t.Fatal("GetPackage mismatch")
	}

	// Default dataDir fallback in NewService.
	defSvc := NewService(nil, nil, nil, " tok ", "")
	if defSvc.dataDir != filepath.Join("data") || defSvc.token != "tok" {
		t.Fatalf("NewService defaults = (%q, %q)", defSvc.dataDir, defSvc.token)
	}

	tmp := t.TempDir()
	fakeDB := &pluginStubDB{
		settings: map[string]db.SystemSetting{
			"aero.plugins.enabled": {ID: "s1", Key: "aero.plugins.enabled", Value: "true", Type: "boolean", Category: "aero"},
			"aero.githubRepo":      {ID: "s2", Key: "aero.githubRepo", Value: "https://github.com/acme/aero.git", Type: "string", Category: "aero"},
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	settingsSvc := settings.NewService(st, nil)
	svc := NewService(st.Queries, nil, settingsSvc, "test-tok", tmp)

	// Seed cached versions and a non-dir entry + non-jar file.
	aeroRoot := filepath.Join(svc.cacheRoot(), string(PackageAero))
	for _, v := range []string{"0.6.10", "0.6.20"} {
		d := filepath.Join(aeroRoot, v)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "aero-paper-"+v+".jar"), []byte("jar-bytes"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "README.txt"), []byte("ignore"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(aeroRoot, "stray-file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// GetCacheStatus unknown package.
	if _, err := svc.GetCacheStatus(ctx, "unknown"); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN, got %+v", err)
	}

	// GetCacheStatus for available package with remote release success.
	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(200, `{"tag_name":"v0.6.30","assets":[]}`, nil), nil
		}),
	}
	stOK, svcErr := svc.GetCacheStatus(ctx, PackageAero)
	if svcErr != nil {
		t.Fatalf("GetCacheStatus(aero): %+v", svcErr)
	}
	if !stOK.Enabled || stOK.Tracking != "latest" || stOK.SelectedVersion != "0.6.30" ||
		stOK.LatestRemoteVersion == nil || *stOK.LatestRemoteVersion != "0.6.30" ||
		stOK.GithubRepo != "acme/aero" || !stOK.TokenConfigured || len(stOK.CachedVersions) != 2 {
		t.Fatalf("unexpected GetCacheStatus result: %+v", stOK)
	}

	// GetCacheStatus with pinned version and remote fetch error.
	fakeDB.settings["aero.pluginVersion"] = db.SystemSetting{
		ID: "s3", Key: "aero.pluginVersion", Value: "v0.6.10", Type: "string", Category: "aero",
	}
	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(500, "err", nil), nil
		}),
	}
	stPinned, svcErr := svc.GetCacheStatus(ctx, PackageAero)
	if svcErr != nil {
		t.Fatalf("GetCacheStatus pinned: %+v", svcErr)
	}
	if stPinned.Tracking != "pinned" || stPinned.PinnedVersion != "0.6.10" || stPinned.RemoteError == nil {
		t.Fatalf("unexpected pinned status: %+v", stPinned)
	}

	// GetCacheStatus for coming_soon package with empty cache verifies emptyStringSlice/emptyMapSlice.
	stNPC, svcErr := svc.GetCacheStatus(ctx, PackageNPCs)
	if svcErr != nil || stNPC.CachedVersions == nil || len(stNPC.CachedVersions) != 0 || stNPC.CachedFiles == nil {
		t.Fatalf("unexpected NPCs status: %+v err=%+v", stNPC, svcErr)
	}

	// DeleteCachedVersion validation and execution.
	if _, err := svc.DeleteCachedVersion("unknown", "1.0.0"); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN, got %+v", err)
	}
	for _, badVer := range []string{"", "..", "../escape", `a\b`, "a/b"} {
		if _, err := svc.DeleteCachedVersion(PackageAero, badVer); err == nil || err.Code != "PLUGIN_CACHE_VERSION_INVALID" {
			t.Fatalf("expected PLUGIN_CACHE_VERSION_INVALID for %q, got %+v", badVer, err)
		}
	}
	if _, err := svc.DeleteCachedVersion(PackageAero, "9.9.9"); err == nil || err.Code != "PLUGIN_CACHE_NOT_FOUND" {
		t.Fatalf("expected PLUGIN_CACHE_NOT_FOUND, got %+v", err)
	}
	delRes, svcErr := svc.DeleteCachedVersion(PackageAero, "0.6.10")
	if svcErr != nil || delRes["version"] != "0.6.10" {
		t.Fatalf("DeleteCachedVersion = (%+v, %+v)", delRes, svcErr)
	}

	// ClearCache validation and unused/all modes.
	if _, err := svc.ClearCache(ctx, "unknown", "unused"); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN, got %+v", err)
	}
	if _, err := svc.ClearCache(ctx, PackageAero, "invalid-mode"); err == nil || err.Code != "PLUGIN_CACHE_MODE_INVALID" {
		t.Fatalf("expected PLUGIN_CACHE_MODE_INVALID, got %+v", err)
	}

	// Re-add 0.6.10 and unpin so 0.6.20 is kept in unused mode.
	delete(fakeDB.settings, "aero.pluginVersion")
	if err := os.MkdirAll(filepath.Join(aeroRoot, "0.6.10"), 0o755); err != nil {
		t.Fatal(err)
	}
	clearUnused, svcErr := svc.ClearCache(ctx, PackageAero, "unused")
	if svcErr != nil || clearUnused["keptVersion"] != "0.6.20" {
		t.Fatalf("ClearCache(unused) = (%+v, %+v)", clearUnused, svcErr)
	}
	deleted := clearUnused["deletedVersions"].([]string)
	if len(deleted) != 1 || deleted[0] != "0.6.10" {
		t.Fatalf("expected [0.6.10] deleted, got %v", deleted)
	}

	clearAll, svcErr := svc.ClearCache(ctx, PackageAero, "all")
	if svcErr != nil {
		t.Fatalf("ClearCache(all): %+v", svcErr)
	}
	if len(clearAll["deletedVersions"].([]string)) != 1 {
		t.Fatalf("expected 0.6.20 deleted in all mode, got %+v", clearAll)
	}
}

func TestBuiltInResolvePrefetchAndInstallFlows(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()

	aeroCompatYAML := `
product: aelion-aero
schemaVersion: 1
backends:
  - artifact: aero-paper
    software: [paper, spigot]
    mcMin: "1.8"
    mcMax: "26.99"
proxies:
  - artifact: aero-velocity
    software: [velocity]
    apiMin: "3.0.0"
  - artifact: aero-bungee
    software: [bungeecord]
    apiMin: "1.0"
`
	signsCompatYAML := `
product: aelion-signs
schemaVersion: 1
backends:
  - artifact: aelion-signs-paper
    software: [paper, spigot]
    mcMin: "1.8"
    mcMax: "26.99"
proxies: []
`
	jarData := []byte("PK-built-in-jar")

	fakeDB := &pluginStubDB{
		settings: map[string]db.SystemSetting{
			"aero.plugins.enabled": {ID: "s1", Key: "aero.plugins.enabled", Value: "true", Type: "boolean", Category: "aero"},
		},
		servers: map[string]db.Server{
			"srv-paper": {ID: "srv-paper", Name: "Lobby", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
			"srv-forge": {ID: "srv-forge", Name: "Modded", NodeID: "node-1", Software: db.ServerSoftwareFORGE, Version: "1.21.4"},
		},
	}
	st := &store.Store{Queries: db.New(fakeDB)}
	settingsSvc := settings.NewService(st, nil)

	reg := sessionregistry.New()
	deleteFail := false
	writeFail := false
	reg.Register("node-1", func(ev *services.ControlEvent) error {
		cid := ev.GetCorrelationId()
		var resp *services.ControlResponse
		switch ev.GetEvent().(type) {
		case *services.ControlEvent_WriteFile:
			if writeFail {
				resp = sessionregistry.NewControlResponse(cid, false, "io error", nil)
			} else {
				resp = sessionregistry.NewControlResponse(cid, true, "", nil)
			}
		case *services.ControlEvent_ListFiles:
			resp = sessionregistry.NewControlResponse(cid, true, "", []map[string]string{
				{"name": "aero-paper-0.5.0.jar", "type": "file"},
				{"name": "aero-paper-0.6.5.jar", "type": "file"},
			})
		case *services.ControlEvent_DeleteFile:
			if deleteFail {
				resp = sessionregistry.NewControlResponse(cid, false, "locked", nil)
			} else {
				resp = sessionregistry.NewControlResponse(cid, true, "", nil)
			}
		default:
			resp = sessionregistry.NewControlResponse(cid, true, "", nil)
		}
		go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, st.Queries, nil, 2*time.Second)
	svc := NewService(st.Queries, mgr, settingsSvc, "", t.TempDir())

	signsFail := false
	svc.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://api.github.com/repos/Aelion-Solutions/aelion-aero/releases/latest":
				body, _ := json.Marshal(ghRelease{
					TagName: "v0.6.5",
					Assets: []ghAsset{
						{Name: "aero-compat.yml", Size: int64(len(aeroCompatYAML)), URL: "https://api.github.com/dl/aero-compat.yml"},
						{Name: "aero-paper-0.6.5.jar", Size: int64(len(jarData)), URL: "https://api.github.com/dl/aero-paper.jar"},
						{Name: "aero-velocity-0.6.5.jar", Size: int64(len(jarData)), URL: "https://api.github.com/dl/aero-velocity.jar"},
						{Name: "aero-bungee-0.6.5.jar", Size: int64(len(jarData)), URL: "https://api.github.com/dl/aero-bungee.jar"},
					},
				})
				return newHTTPResp(200, string(body), nil), nil
			case "https://api.github.com/repos/Aelion-Solutions/aelion-cloud-plugins/releases/latest":
				if signsFail {
					return newHTTPResp(502, "upstream fail", nil), nil
				}
				body, _ := json.Marshal(ghRelease{
					TagName: "v0.2.1",
					Assets: []ghAsset{
						{Name: "signs-compat.yml", Size: int64(len(signsCompatYAML)), URL: "https://api.github.com/dl/signs-compat.yml"},
						{Name: "aelion-signs-paper-0.2.1.jar", Size: int64(len(jarData)), URL: "https://api.github.com/dl/signs-paper.jar"},
					},
				})
				return newHTTPResp(200, string(body), nil), nil
			case "https://api.github.com/dl/aero-compat.yml":
				return newHTTPResp(200, aeroCompatYAML, nil), nil
			case "https://api.github.com/dl/signs-compat.yml":
				return newHTTPResp(200, signsCompatYAML, nil), nil
			case "https://api.github.com/dl/aero-paper.jar",
				"https://api.github.com/dl/aero-velocity.jar",
				"https://api.github.com/dl/aero-bungee.jar",
				"https://api.github.com/dl/signs-paper.jar":
				return newHTTPResp(200, string(jarData), nil), nil
			default:
				return newHTTPResp(404, "not found", nil), nil
			}
		}),
	}

	// PrefetchPackage validation and progress callback for both Aero and Signs.
	if _, err := svc.PrefetchPackage(ctx, "npcs", nil); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN for coming_soon package, got %+v", err)
	}
	if probesForPackage(PackageNPCs) != nil {
		t.Fatal("expected nil probes for NPCs")
	}

	var progressCalls int
	rows, svcErr := svc.PrefetchPackage(ctx, string(PackageAero), func(p int, _ string) {
		if p > 0 {
			progressCalls++
		}
	})
	if svcErr != nil || len(rows) == 0 || progressCalls == 0 {
		t.Fatalf("PrefetchPackage(aero) = (%+v, %+v, progress=%d)", rows, svcErr, progressCalls)
	}

	// PrefetchPlugin job entrypoint delegates to PrefetchPackage for Signs.
	if err := svc.PrefetchPlugin(ctx, jobs.PluginPrefetchArgs{PackageID: string(PackageSigns)}); err != nil {
		t.Fatalf("PrefetchPlugin(signs): %v", err)
	}

	// Corrupt cached compat file is automatically discarded and re-fetched.
	compatPath := filepath.Join(svc.cacheRoot(), string(PackageAero), "0.6.5", "aero-compat.yml")
	if err := os.WriteFile(compatPath, []byte("not: valid: [yaml"), 0o644); err != nil {
		t.Fatal(err)
	}
	art, svcErr := svc.ResolveCachedArtifact(ctx, string(PackageAero), "PAPER", "1.21.4")
	if svcErr != nil || art == nil || art.Filename != "aero-paper-0.6.5.jar" {
		t.Fatalf("ResolveCachedArtifact after corrupt compat = (%+v, %+v)", art, svcErr)
	}

	// Unknown package, unavailable package, unsupported software.
	if _, err := svc.ResolveCachedArtifact(ctx, "unknown", "PAPER", "1.21.4"); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN, got %+v", err)
	}
	if a, err := svc.ResolveCachedArtifact(ctx, string(PackageNPCs), "PAPER", "1.21.4"); err != nil || a != nil {
		t.Fatalf("expected nil for coming_soon, got (%+v, %+v)", a, err)
	}
	if a, err := svc.ResolveCachedArtifact(ctx, string(PackageAero), "FORGE", "1.21.4"); err != nil || a != nil {
		t.Fatalf("expected nil for unsupported software, got (%+v, %+v)", a, err)
	}

	// InstallJarOnDaemon error and success flows.
	if _, _, _, err := svc.InstallJarOnDaemon(ctx, "missing", PackageAero); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", err)
	}
	if w, _, _, err := svc.InstallJarOnDaemon(ctx, "srv-forge", PackageAero); err != nil || w {
		t.Fatalf("expected no-op for forge, got (%v, %+v)", w, err)
	}
	writeFail = true
	if _, _, _, err := svc.InstallJarOnDaemon(ctx, "srv-paper", PackageAero); err == nil || err.Code != "PLUGIN_WRITE_FAILED" {
		t.Fatalf("expected PLUGIN_WRITE_FAILED, got %+v", err)
	}
	writeFail = false
	deleteFail = true
	if w, _, _, err := svc.InstallJarOnDaemon(ctx, "srv-paper", PackageAero); err != nil || !w {
		t.Fatalf("InstallJarOnDaemon should still succeed when stale delete fails: (%v, %+v)", w, err)
	}
	deleteFail = false

	// InstallAllOnDaemon tolerates optional Signs failure while succeeding when Aero succeeds.
	signsFail = true
	if err := svc.InstallAllOnDaemon(ctx, "srv-paper"); err != nil {
		t.Fatalf("InstallAllOnDaemon should tolerate optional Signs error, got %+v", err)
	}

	// InstallAllOnDaemon fails when required Aero fails.
	writeFail = true
	if err := svc.InstallAllOnDaemon(ctx, "srv-paper"); err == nil || err.Code != "PLUGIN_WRITE_FAILED" {
		t.Fatalf("expected required Aero error, got %+v", err)
	}
	writeFail = false
}

func TestCompatErrorsAndPathSafetyPanics(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()
	svc := NewService(nil, nil, nil, "", t.TempDir())

	// ensureCachedCompat error branches.
	if _, err := svc.ensureCachedCompat(ctx, &Package{ID: PackageNPCs}, ghRelease{TagName: "v1.0"}, "org/repo"); err == nil || err.Code != "COMPAT_MATRIX_UNAVAILABLE" {
		t.Fatalf("expected nil compat metadata error, got %+v", err)
	}
	pkgAero := GetPackage("aero")
	if _, err := svc.ensureCachedCompat(ctx, pkgAero, ghRelease{TagName: "v1.0"}, "org/repo"); err == nil || err.Code != "COMPAT_MATRIX_UNAVAILABLE" {
		t.Fatalf("expected missing compat asset error, got %+v", err)
	}

	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return nil, errors.New("network error")
		}),
	}
	relWithCompat := ghRelease{
		TagName: "v1.0",
		Assets:  []ghAsset{{Name: "aero-compat.yml", BrowserDownloadURL: "https://github.com/org/repo/aero-compat.yml"}},
	}
	if _, err := svc.ensureCachedCompat(ctx, pkgAero, relWithCompat, "org/repo"); err == nil || err.Code != "COMPAT_MATRIX_UNAVAILABLE" {
		t.Fatalf("expected compat fetch error, got %+v", err)
	}

	svc.client = &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return newHTTPResp(200, "product: wrong\nschemaVersion: 99\n", nil), nil
		}),
	}
	if _, err := svc.ensureCachedCompat(ctx, pkgAero, relWithCompat, "org/repo"); err == nil || err.Code != "COMPAT_MATRIX_INVALID" {
		t.Fatalf("expected COMPAT_MATRIX_INVALID, got %+v", err)
	}

	// Path-traversal guards return errors (never panic) on bad input.
	if _, err := safeSegment("..", "ver"); err == nil {
		t.Fatal("safeSegment dotdot: expected error")
	}
	if _, err := safeSegment("a\x00b", "ver"); err == nil {
		t.Fatal("safeSegment nul: expected error")
	}
	if _, err := safeSegment("a/b", "ver"); err == nil {
		t.Fatal("safeSegment slash: expected error")
	}
	if _, err := containedUnder(t.TempDir(), "..", "outside"); err == nil {
		t.Fatal("containedUnder escape: expected error")
	}

	// min helper both branches.
	if min(2, 5) != 2 || min(9, 3) != 3 {
		t.Fatal("min helper mismatch")
	}

	// Custom source disabled / missing software prefix branches.
	if a, _, err := svc.ResolveCustomArtifact(ctx, CustomSource{Enabled: false}, "PAPER"); a != nil || err != nil {
		t.Fatalf("disabled custom source should be no-op: (%+v, %+v)", a, err)
	}
	p, cp := svc.customAssetPrefix(CustomSource{
		Softwares:     []string{"PAPER"},
		AssetPrefixes: map[string]string{"PAPER": "p-"},
	}, "VELOCITY")
	if p != "" || cp != "" {
		t.Fatalf("unmatched software should return empty prefix, got (%q, %q)", p, cp)
	}
	p2, cp2 := svc.customAssetPrefix(CustomSource{
		AssetPrefixes: map[string]string{"PAPER": "p-"},
	}, "VELOCITY")
	if p2 != "" || cp2 != "" {
		t.Fatalf("missing AssetPrefixes entry should return empty, got (%q, %q)", p2, cp2)
	}
	if !strings.HasPrefix(JarCleanupPrefix(PackageSigns), "aelion-signs-") {
		t.Fatal("JarCleanupPrefix mismatch")
	}
}
