package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type scopeStubRow struct{ scan func(...any) error }

func (r scopeStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type scopeStubRows struct {
	items []any
	idx   int
}

func (r *scopeStubRows) Close()                                       {}
func (r *scopeStubRows) Err() error                                   { return nil }
func (r *scopeStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *scopeStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *scopeStubRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *scopeStubRows) Scan(dest ...any) error {
	item := r.items[r.idx-1]
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(item))
		return nil
	}
	rv := reflect.ValueOf(item)
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}
func (r *scopeStubRows) Values() ([]any, error) { return nil, nil }
func (r *scopeStubRows) RawValues() [][]byte    { return nil }
func (r *scopeStubRows) Conn() *pgx.Conn        { return nil }

type scopeStubDB struct {
	mu           sync.Mutex
	settings     map[string]db.SystemSetting
	servers      map[string]db.Server
	groups       map[string]db.GetServerGroupByIDRow
	groupServers map[string][]string
	serverTags   map[string][]db.Tag
	groupTags    map[string][]db.Tag
}

func (d *scopeStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if strings.Contains(sql, "UpsertSetting") && len(args) >= 4 {
		key, _ := args[1].(string)
		val, _ := args[2].(string)
		d.settings[key] = db.SystemSetting{Key: key, Value: val, Type: "json"}
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *scopeStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	arg0 := ""
	if len(args) > 0 {
		switch v := args[0].(type) {
		case string:
			arg0 = v
		case *string:
			if v != nil {
				arg0 = *v
			}
		}
	}
	switch {
	case strings.Contains(sql, "ListServerIDsInGroup"):
		ids := d.groupServers[arg0]
		items := make([]any, len(ids))
		for i, id := range ids {
			items[i] = id
		}
		return &scopeStubRows{items: items}, nil
	case strings.Contains(sql, "ListTagsForServer"):
		tags := d.serverTags[arg0]
		items := make([]any, len(tags))
		for i, tg := range tags {
			items[i] = tg
		}
		return &scopeStubRows{items: items}, nil
	case strings.Contains(sql, "ListTagsForGroup"):
		tags := d.groupTags[arg0]
		items := make([]any, len(tags))
		for i, tg := range tags {
			items[i] = tg
		}
		return &scopeStubRows{items: items}, nil
	default:
		return &scopeStubRows{}, nil
	}
}

func (d *scopeStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	arg0 := ""
	if len(args) > 0 {
		arg0, _ = args[0].(string)
	}
	scanVal := func(v any) pgx.Row {
		return scopeStubRow{scan: func(dest ...any) error {
			rv := reflect.ValueOf(v)
			for i := 0; i < rv.NumField() && i < len(dest); i++ {
				reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
			}
			return nil
		}}
	}
	switch {
	case strings.Contains(sql, "GetSetting"):
		if row, ok := d.settings[arg0]; ok {
			return scanVal(row)
		}
	case strings.Contains(sql, "GetServerByID"):
		if srv, ok := d.servers[arg0]; ok {
			return scanVal(srv)
		}
	case strings.Contains(sql, "GetServerGroupByID"):
		if grp, ok := d.groups[arg0]; ok {
			return scanVal(grp)
		}
	}
	return scopeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func TestR3PluginScopeMatchingDefaultsAndValidation(t *testing.T) {
	t.Parallel()

	// Default scopes: aero=global, signs=scoped(LOBBY).
	aeroScope := DefaultPackageScope(PackageAero)
	if aeroScope.Mode != ScopeModeGlobal {
		t.Fatalf("aero default scope = %+v, want global", aeroScope)
	}
	signsScope := DefaultPackageScope(PackageSigns)
	if signsScope.Mode != ScopeModeScoped || len(signsScope.GroupTypes) != 1 || signsScope.GroupTypes[0] != "LOBBY" {
		t.Fatalf("signs default scope = %+v, want scoped LOBBY", signsScope)
	}

	// MatchesScope matrix.
	lobbyTarget := ScopeTarget{ServerID: "s-lobby", GroupID: "g-lobby", GroupType: "LOBBY", Tags: []string{"hub", "eu"}}
	gameTarget := ScopeTarget{ServerID: "s-game", GroupID: "g-game", GroupType: "GAME", Tags: []string{"minigame"}}

	if !MatchesScope(signsScope, lobbyTarget) {
		t.Fatal("signs default scope should match LOBBY server")
	}
	if MatchesScope(signsScope, gameTarget) {
		t.Fatal("signs default scope must NOT match GAME server")
	}
	if MatchesScope(PluginScope{Mode: ScopeModeManual}, lobbyTarget) {
		t.Fatal("manual scope must never auto-match")
	}
	if MatchesScope(PluginScope{Mode: ScopeModeGlobal, ExcludeGroupIDs: []string{"g-lobby"}}, lobbyTarget) {
		t.Fatal("excludeGroupIds must exclude matching group")
	}
	if MatchesScope(PluginScope{Mode: ScopeModeGlobal, ExcludeTags: []string{"EU"}}, lobbyTarget) {
		t.Fatal("excludeTags must exclude case-insensitively")
	}
	if !MatchesScope(PluginScope{Mode: ScopeModeScoped, Tags: []string{"MINIGAME"}}, gameTarget) {
		t.Fatal("scoped tags must match case-insensitively")
	}
	if !MatchesScope(PluginScope{Mode: ScopeModeScoped, ServerIDs: []string{"s-game"}}, gameTarget) {
		t.Fatal("scoped serverIds must match")
	}
	if !MatchesScope(PluginScope{Mode: ScopeModeScoped, GroupIDs: []string{"g-game"}}, gameTarget) {
		t.Fatal("scoped groupIds must match")
	}

	// Legacy CustomSource AutoInstall backwards compatibility.
	if sc := EffectiveCustomScope(CustomSource{AutoInstall: true}); sc.Mode != ScopeModeGlobal {
		t.Fatalf("legacy AutoInstall=true -> %+v, want global", sc)
	}
	if sc := EffectiveCustomScope(CustomSource{AutoInstall: false}); sc.Mode != ScopeModeManual {
		t.Fatalf("legacy AutoInstall=false -> %+v, want manual", sc)
	}
	if err := ValidatePluginScope(PluginScope{Mode: "bogus"}); err == nil {
		t.Fatal("expected error for invalid scope mode")
	}
}

func TestR3MetadataTTLCacheOfflineFallbackAndAtomicWrites(t *testing.T) {
	applog.InitTest()
	dataDir := t.TempDir()
	now := time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC)

	stub := &scopeStubDB{settings: map[string]db.SystemSetting{}}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	setSvc := settings.NewService(st, &config.Config{})
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, setSvc, "", dataDir)
	curTime := now
	svc.nowFn = func() time.Time { return curTime }

	// Seed a valid cached JAR on disk for signs + compat matrix.
	signsDir := filepath.Join(dataDir, "aero-plugins", "signs", "1.2.0")
	if err := writeFileAtomic(signsDir, filepath.Join(signsDir, "aelion-signs-1.2.0.jar"), []byte("cached-signs-jar-bytes")); err != nil {
		t.Fatalf("writeFileAtomic: %v", err)
	}
	// Verify no .tmp-plugin-* files left behind.
	entries, _ := os.ReadDir(signsDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-plugin-") {
			t.Fatalf("temp file leaked: %s", e.Name())
		}
	}

	// 1. GitHub release metadata TTL cache (15m): 1 HTTP call within 15m, re-fetches after 15m01s!
	ghCalls := 0
	ghFail := false
	svc.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			ghCalls++
			if ghFail {
				return &http.Response{
					StatusCode: http.StatusForbidden,
					Body:       io.NopCloser(strings.NewReader(`{"message":"API rate limit exceeded"}`)),
					Header:     http.Header{},
				}, nil
			}
			rel := ghRelease{
				TagName: "v1.2.0",
				Assets: []ghAsset{
					{Name: "aelion-signs-1.2.0.jar", Size: int64(len("cached-signs-jar-bytes")), BrowserDownloadURL: "https://github.com/Aelion-Solutions/aelion-cloud-plugins/releases/download/v1.2.0/aelion-signs-1.2.0.jar"},
				},
			}
			raw, _ := json.Marshal(rel)
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(raw)),
				Header:     http.Header{},
			}, nil
		}),
	}

	ctx := context.Background()
	if _, err := svc.fetchRelease(ctx, "Aelion-Solutions/aelion-cloud-plugins", ""); err != nil {
		t.Fatalf("first fetchRelease: %+v", err)
	}
	if _, err := svc.fetchRelease(ctx, "Aelion-Solutions/aelion-cloud-plugins", ""); err != nil {
		t.Fatalf("second fetchRelease (cached): %+v", err)
	}
	if ghCalls != 1 {
		t.Fatalf("expected 1 GitHub HTTP call due to 15m TTL cache, got %d", ghCalls)
	}

	// Advance past 15m TTL -> triggers fresh upstream request; simulate 403 rate limit!
	curTime = now.Add(16 * time.Minute)
	ghFail = true
	art, svcErr := svc.ResolveCachedArtifact(ctx, string(PackageSigns), "PAPER", "1.21.4")
	if svcErr != nil || art == nil {
		t.Fatalf("expected offline disk fallback to succeed on 403, got art=%+v err=%+v", art, svcErr)
	}
	if !art.DegradedCacheFallback || art.Version != "1.2.0" || art.Filename != "aelion-signs-1.2.0.jar" {
		t.Fatalf("unexpected offline fallback artifact: %+v", art)
	}

	// 2. Forgejo & Maven metadata cache + offline disk fallback!
	fjDir := filepath.Join(dataDir, "aero-plugins", "custom-fj-plug", "2.0.0")
	if err := writeFileAtomic(fjDir, filepath.Join(fjDir, "fj-plug-2.0.0.jar"), []byte("fj-jar")); err != nil {
		t.Fatalf("writeFileAtomic fj: %v", err)
	}
	mvDir := filepath.Join(dataDir, "aero-plugins", "custom-mv-plug", "3.1.0")
	if err := writeFileAtomic(mvDir, filepath.Join(mvDir, "my-plugin-3.1.0.jar"), []byte("mv-jar")); err != nil {
		t.Fatalf("writeFileAtomic mv: %v", err)
	}

	customCalls := 0
	customFail := false
	svc.customClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			customCalls++
			if customFail {
				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Body:       io.NopCloser(strings.NewReader("upstream down")),
					Header:     http.Header{},
				}, nil
			}
			if strings.Contains(req.URL.Path, "maven-metadata.xml") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`<metadata><versioning><release>3.1.0</release></versioning></metadata>`)),
					Header:     http.Header{},
				}, nil
			}
			rel := ghRelease{TagName: "v2.0.0", Assets: []ghAsset{{Name: "fj-plug-2.0.0.jar", Size: int64(len("fj-jar"))}}}
			raw, _ := json.Marshal(rel)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw)), Header: http.Header{}}, nil
		}),
	}

	fjSrc := CustomSource{
		ID: "fj-plug", DisplayName: "FJ", Provider: ProviderForgejo,
		BaseURL: "https://git.example.com", Repo: "org/fj-plug",
		AssetPrefixes: map[string]string{"PAPER": "fj-plug-"}, Enabled: true,
	}
	mvSrc := CustomSource{
		ID: "mv-plug", DisplayName: "MV", Provider: ProviderMaven,
		MavenRepoURL: "https://maven.example.com/releases", GroupID: "com.example",
		Artifacts: map[string]string{"PAPER": "my-plugin"}, Enabled: true,
	}

	// Hit Forgejo & Maven twice within 15m -> each hits upstream only once!
	if _, _, err := svc.ResolveCustomArtifact(ctx, fjSrc, "PAPER"); err != nil {
		t.Fatalf("fj resolve 1: %+v", err)
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, fjSrc, "PAPER"); err != nil {
		t.Fatalf("fj resolve 2: %+v", err)
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, mvSrc, "PAPER"); err != nil {
		t.Fatalf("mv resolve 1: %+v", err)
	}
	if _, _, err := svc.ResolveCustomArtifact(ctx, mvSrc, "PAPER"); err != nil {
		t.Fatalf("mv resolve 2: %+v", err)
	}
	if customCalls != 2 {
		t.Fatalf("expected 2 total custom metadata HTTP calls (1 Forgejo + 1 Maven), got %d", customCalls)
	}

	// Expire cache + simulate 503 outage -> both Forgejo and Maven serve offline cached JAR!
	curTime = curTime.Add(16 * time.Minute)
	customFail = true
	fjOff, _, fjErr := svc.ResolveCustomArtifact(ctx, fjSrc, "PAPER")
	if fjErr != nil || fjOff == nil || !fjOff.DegradedCacheFallback {
		t.Fatalf("expected Forgejo offline fallback, got %+v err=%+v", fjOff, fjErr)
	}
	mvOff, _, mvErr := svc.ResolveCustomArtifact(ctx, mvSrc, "PAPER")
	if mvErr != nil || mvOff == nil || !mvOff.DegradedCacheFallback {
		t.Fatalf("expected Maven offline fallback, got %+v err=%+v", mvOff, mvErr)
	}
}

func TestR3InstallAllRespectsScopeAndSyncCustomSourceToGroup(t *testing.T) {
	applog.InitTest()
	dataDir := t.TempDir()

	// Seed cached JARs for aero, signs, and a scoped custom plugin.
	aeroDir := filepath.Join(dataDir, "aero-plugins", "aero", "0.7.0")
	_ = writeFileAtomic(aeroDir, filepath.Join(aeroDir, "aero-paper-0.7.0.jar"), []byte("aero-jar"))
	signsDir := filepath.Join(dataDir, "aero-plugins", "signs", "1.0.0")
	_ = writeFileAtomic(signsDir, filepath.Join(signsDir, "aelion-signs-1.0.0.jar"), []byte("signs-jar"))
	custDir := filepath.Join(dataDir, "aero-plugins", "custom-hub-extras", "1.0.0")
	_ = writeFileAtomic(custDir, filepath.Join(custDir, "hub-extras-1.0.0.jar"), []byte("hub-jar"))

	sourcesJSON, _ := json.Marshal([]CustomSource{
		{
			ID: "hub-extras", DisplayName: "Hub Extras", Provider: ProviderGitHub,
			GithubRepo: "acme/hub-extras", AssetPrefixes: map[string]string{"PAPER": "hub-extras-"},
			Enabled: true,
			Scope:   &PluginScope{Mode: ScopeModeScoped, Tags: []string{"hub"}},
		},
	})
	lobbyGID := "g-lobby"
	gameGID := "g-game"
	stub := &scopeStubDB{
		settings: map[string]db.SystemSetting{
			"plugins.customSources": {Key: "plugins.customSources", Value: string(sourcesJSON), Type: "json"},
		},
		servers: map[string]db.Server{
			"s-lobby": {ID: "s-lobby", Name: "lobby-1", NodeID: "n1", GroupID: &lobbyGID, Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
			"s-game":  {ID: "s-game", Name: "game-1", NodeID: "n1", GroupID: &gameGID, Software: db.ServerSoftwarePAPER, Version: "1.21.4"},
			"s-proxy": {ID: "s-proxy", Name: "proxy-1", NodeID: "n1", GroupID: &lobbyGID, Software: db.ServerSoftwareVELOCITY, Version: "3.4.0"},
		},
		groups: map[string]db.GetServerGroupByIDRow{
			"g-lobby": {ID: "g-lobby", Name: "Lobbies", Type: db.ServerTypeLOBBY},
			"g-game":  {ID: "g-game", Name: "Games", Type: db.ServerTypeGAME},
		},
		groupServers: map[string][]string{
			"g-lobby": {"s-lobby", "s-proxy"},
		},
		groupTags: map[string][]db.Tag{
			"g-lobby": {{ID: "t-1", Name: "hub"}},
		},
	}

	var mu sync.Mutex
	writtenPaths := map[string][]string{}
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		if wf := ev.GetWriteFile(); wf != nil {
			mu.Lock()
			writtenPaths[wf.GetServerId()] = append(writtenPaths[wf.GetServerId()], wf.GetPath())
			mu.Unlock()
		}
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{
				ControlResponse: &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})

	q := db.New(stub)
	st := &store.Store{Queries: q}
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	setSvc := settings.NewService(st, &config.Config{})
	svc := NewService(q, mgr, setSvc, "", dataDir)
	// Force offline fallback so no real network calls occur!
	svc.client = &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("offline")), Header: http.Header{}}, nil
		}),
	}

	ctx := context.Background()
	if err := svc.InstallAllOnDaemon(ctx, "s-lobby"); err != nil {
		t.Fatalf("InstallAllOnDaemon lobby: %+v", err)
	}
	if err := svc.InstallAllOnDaemon(ctx, "s-game"); err != nil {
		t.Fatalf("InstallAllOnDaemon game: %+v", err)
	}

	// s-lobby gets aero + signs + hub-extras; s-game gets ONLY aero!
	lobbyFiles := strings.Join(writtenPaths["s-lobby"], ",")
	gameFiles := strings.Join(writtenPaths["s-game"], ",")
	if !strings.Contains(lobbyFiles, "aero-paper") || !strings.Contains(lobbyFiles, "aelion-signs") || !strings.Contains(lobbyFiles, "hub-extras") {
		t.Fatalf("lobby missing expected scoped plugins: %s", lobbyFiles)
	}
	if !strings.Contains(gameFiles, "aero-paper") || strings.Contains(gameFiles, "aelion-signs") || strings.Contains(gameFiles, "hub-extras") {
		t.Fatalf("game server should receive ONLY aero, got: %s", gameFiles)
	}

	// SyncCustomSourceToGroup installs onto compatible PAPER server and skips VELOCITY proxy.
	syncRes, svcErr := svc.SyncCustomSourceToGroup(ctx, "hub-extras", "g-lobby")
	if svcErr != nil {
		t.Fatalf("SyncCustomSourceToGroup: %+v", svcErr)
	}
	if syncRes.TotalServers != 2 || syncRes.Installed != 1 || syncRes.Skipped != 1 || syncRes.Failed != 0 {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}
	if _, err := svc.SyncCustomSourceToGroup(ctx, "missing", "g-lobby"); err == nil || err.Code != "PLUGIN_UNKNOWN" {
		t.Fatalf("expected PLUGIN_UNKNOWN, got %+v", err)
	}
	if _, err := svc.SyncCustomSourceToGroup(ctx, "hub-extras", "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", err)
	}
}
