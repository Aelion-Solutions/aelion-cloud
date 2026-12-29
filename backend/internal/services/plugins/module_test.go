package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const signsCompat = `product: aelion-signs
schemaVersion: 1
backends:
  - artifact: aelion-signs-paper
    software: [PAPER, SPIGOT]
    mcMin: "1.20"
    mcMax: "1.21.99"
proxies: []
`

const ownSource = `[{"id":"own","displayName":"Own","provider":"github","repo":"a/b","enabled":true,"autoInstall":true,"softwares":["PAPER"],"assetPrefixes":{"PAPER":"own-"},"scope":{"mode":"global"}}]`

type moduleStubDB struct {
	*scopeStubDB
	sources map[string]db.GetServerModuleSourcesRow
}

func (d *moduleStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "SetServerModuleState") {
		d.mu.Lock()
		defer d.mu.Unlock()
		row := d.sources[args[1].(string)]
		row.ModuleState, _ = args[0].([]byte)
		d.sources[row.ID] = row
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return d.scopeStubDB.Exec(ctx, sql, args...)
}

func (d *moduleStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "UpsertSetting") {
		_, _ = d.scopeStubDB.Exec(ctx, sql, args...)
		return scopeStubRow{scan: func(...any) error { return nil }}
	}
	if !strings.Contains(sql, "GetServerModuleSources") {
		return d.scopeStubDB.QueryRow(ctx, sql, args...)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	row, ok := d.sources[args[0].(string)]
	return scopeStubRow{scan: func(dest ...any) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ok {
			return pgx.ErrNoRows
		}
		v := reflect.ValueOf(row)
		for i := range dest {
			reflect.ValueOf(dest[i]).Elem().Set(v.Field(i))
		}
		return nil
	}}
}

// fakeNode answers like AEmon and records what it was sent.
type fakeNode struct {
	mu          sync.Mutex
	oldDaemon   bool
	refuseJARs  bool
	aeroVersion string
	jars        map[string][]byte
	parts       map[string][]byte
	sets        []*types.SyncServerModulesRequest
	writes      []string
	events      int
}

func (n *fakeNode) handle(ev *servicespb.ControlEvent) (ok bool, msg string, data any) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events++
	if ev.GetScanServerPlugins() != nil {
		return true, "", map[string]any{"plugins": []map[string]any{{"filename": "aero.jar", "name": "AelionAero", "version": n.aeroVersion}}}
	}
	if wf := ev.GetWriteFile(); wf != nil {
		n.writes = append(n.writes, wf.GetPath())
		return true, "", nil
	}
	set, chunk := ev.GetSyncServerModules(), ev.GetPutModuleChunk()
	if n.oldDaemon && (set != nil || chunk != nil) {
		return false, "unsupported control event", nil
	}
	if chunk != nil {
		if n.refuseJARs {
			return false, "disk full", nil
		}
		part := n.parts[chunk.GetUploadId()]
		if int64(len(part)) != chunk.GetOffset() {
			return false, "unexpected chunk offset", nil
		}
		part = append(part, chunk.GetContent()...)
		n.parts[chunk.GetUploadId()] = part
		if chunk.GetFinal() {
			sum := sha256.Sum256(part)
			if hex.EncodeToString(sum[:]) != chunk.GetSha256() {
				return false, "wrong hash", nil
			}
			n.jars[chunk.GetSha256()] = part
		}
		return true, "", nil
	}
	if set != nil {
		missing := []string{}
		for _, f := range set.GetFiles() {
			if n.jars[f.GetSha256()] == nil {
				missing = append(missing, f.GetSha256())
			}
		}
		if len(missing) == 0 {
			n.sets = append(n.sets, set)
		}
		return true, "", map[string]any{"missing": missing}
	}
	return true, "", nil
}

func (n *fakeNode) lastSet(t *testing.T) *types.SyncServerModulesRequest {
	t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.sets) == 0 {
		t.Fatal("the node got no module list")
	}
	return n.sets[len(n.sets)-1]
}

type moduleEnv struct {
	svc  *Service
	db   *moduleStubDB
	node *fakeNode
	dir  string
}

func newModuleEnv(t *testing.T) *moduleEnv {
	t.Helper()
	env := &moduleEnv{
		dir:  t.TempDir(),
		node: &fakeNode{aeroVersion: "0.7.0", jars: map[string][]byte{}, parts: map[string][]byte{}},
		db: &moduleStubDB{
			scopeStubDB: &scopeStubDB{settings: map[string]db.SystemSetting{}, servers: map[string]db.Server{}, groups: map[string]db.GetServerGroupByIDRow{}},
			sources:     map[string]db.GetServerModuleSourcesRow{},
		},
	}
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		ok, msg, data := env.node.handle(ev)
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{Event: &servicespb.DaemonEvent_ControlResponse{
			ControlResponse: sessionregistry.NewControlResponse(ev.GetCorrelationId(), ok, msg, data),
		}})
		return nil
	}, func() {})
	q := db.New(env.db)
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("n1")
	env.svc = NewService(q, mgr, settings.NewService(&store.Store{Queries: q}, &config.Config{}), "", env.dir)
	env.svc.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			return newHTTPResp(http.StatusOK, `{"tag_name":"v1.0.0","assets":[{"name":"aelion-signs-paper-1.0.0.jar"}]}`, nil), nil
		}
		return newHTTPResp(http.StatusServiceUnavailable, "offline", nil), nil
	})}
	return env
}

func (e *moduleEnv) server(id string, row db.GetServerModuleSourcesRow) {
	row.ID, row.Name, row.NodeID, row.Software, row.Version = id, id, "n1", db.ServerSoftwarePAPER, "1.21.4"
	e.db.sources[id] = row
	e.db.servers[id] = db.Server{ID: id, NodeID: "n1", GroupID: row.GroupID, Software: row.Software, Version: row.Version}
}

// signs puts a Signs release in the panel cache and returns the hash of its JAR.
func (e *moduleEnv) signs(t *testing.T, version string, files map[string]string) string {
	t.Helper()
	sum := e.release(t, "signs", "aelion-signs-paper-", version, files)
	if err := os.WriteFile(filepath.Join(e.dir, "aero-plugins", "signs", version, "signs-compat.yml"), []byte(signsCompat), 0o644); err != nil {
		t.Fatal(err)
	}
	return sum
}

// release puts a JAR in the panel cache and returns its hash.
func (e *moduleEnv) release(t *testing.T, id, prefix, version string, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, content)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.dir, "aero-plugins", id, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, prefix+version+".jar"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:])
}

func (e *moduleEnv) state(t *testing.T, id string) ModuleState {
	t.Helper()
	st := decodeModuleState(e.db.sources[id].ModuleState)
	if st == nil {
		t.Fatal("no module state stored")
	}
	return *st
}

func (e *moduleEnv) setList(id, list string) {
	row := e.db.sources[id]
	row.Modules = []byte(list)
	e.db.sources[id] = row
}

// wantKept checks that Signs could not be delivered and nothing of it is removed.
func (e *moduleEnv) wantKept(t *testing.T, id, reason string) {
	t.Helper()
	set := e.node.lastSet(t)
	if len(set.GetFiles()) != 0 || len(set.GetCleanupPrefixes()) != 0 || !set.GetLoaderEnabled() || !reflect.DeepEqual(set.GetKeepIds(), []string{"signs"}) {
		t.Fatalf("set = %v", set)
	}
	if m := e.state(t, id).Modules[0]; m.Target != "" || !strings.Contains(m.Reason, reason) {
		t.Fatalf("module = %+v", m)
	}
}

func signsModule(version string) map[string]string {
	return map[string]string{
		"aero-module.json": `{"id":"signs","version":"` + version + `","moduleApi":1,"minAero":"0.7.0","main":{"bukkit":"x.Signs"}}`,
	}
}

func TestResolveModuleList(t *testing.T) {
	group := "g1"
	scoped := func() ([]ModuleEntry, error) { return []ModuleEntry{{ID: "signs"}}, nil }
	cases := []struct {
		name    string
		row     db.GetServerModuleSourcesRow
		managed bool
		want    []string
	}{
		{"nothing set in a group", db.GetServerModuleSourcesRow{GroupID: &group}, false, nil},
		{"nothing set on a standalone server", db.GetServerModuleSourcesRow{}, false, nil},
		{"json null is not a list", db.GetServerModuleSourcesRow{Modules: []byte("null")}, false, nil},
		{"standalone ignores its old template", db.GetServerModuleSourcesRow{TemplateModules: []byte(`[{"id":"signs"}]`)}, false, nil},
		{"empty list is a list", db.GetServerModuleSourcesRow{Modules: []byte("[]")}, true, []string{}},
		{"group ignores the server's own list", db.GetServerModuleSourcesRow{GroupID: &group, Modules: []byte(`[{"id":"nick"}]`)}, false, nil},
		{"template", db.GetServerModuleSourcesRow{GroupID: &group, TemplateModules: []byte(`[{"id":"signs"},{"id":"nick"}]`)}, true, []string{"signs@ template", "nick@ template"}},
		{
			"group differences", db.GetServerModuleSourcesRow{
				GroupID: &group, TemplateModules: []byte(`[{"id":"signs"},{"id":"nick"}]`),
				ModuleOverrides: []byte(`{"add":[{"id":"signs","version":"2.0.0"},{"id":"argus"}],"remove":["nick"]}`),
			}, true, []string{"signs@2.0.0 group", "argus@ group"},
		},
		{"group differences without a template list start from the scopes", db.GetServerModuleSourcesRow{
			GroupID: &group, ModuleOverrides: []byte(`{"add":[{"id":"nick"}],"remove":[]}`),
		}, true, []string{"signs@ scope", "nick@ group"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			list, managed, err := resolveModuleList(tc.row, scoped)
			if err != nil || managed != tc.managed {
				t.Fatalf("managed = %v, err = %v", managed, err)
			}
			var got []string
			if managed {
				got = []string{}
			}
			for _, m := range list {
				got = append(got, m.ID+"@"+m.Version+" "+m.Origin)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNormalizeModules(t *testing.T) {
	for name, list := range map[string][]ModuleEntry{
		"aero":    {{ID: "aero"}},
		"twice":   {{ID: "signs"}, {ID: " signs"}},
		"bad id":  {{ID: "../x"}},
		"version": {{ID: "signs", Version: "../1"}},
	} {
		if _, err := NormalizeModuleEntries(list); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if list, err := NormalizeModuleEntries(nil); err != nil || list == nil {
		t.Fatalf("an empty list must stay a list: %v %v", list, err)
	}
	if _, err := NormalizeModuleOverrides(ModuleOverrides{Add: []ModuleEntry{{ID: "signs"}}, Remove: []string{"signs"}}); err == nil {
		t.Fatal("added and removed at once: want an error")
	}
}

func TestSyncLeavesServersWithoutListAlone(t *testing.T) {
	env := newModuleEnv(t)
	group := "g1"
	env.server("s1", db.GetServerModuleSourcesRow{GroupID: &group})
	if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
		t.Fatal(err)
	}
	if env.node.events != 0 || env.db.sources["s1"].ModuleState != nil {
		t.Fatalf("events = %d, state = %s", env.node.events, env.db.sources["s1"].ModuleState)
	}
}

func TestSyncDeliversModuleOnce(t *testing.T) {
	env := newModuleEnv(t)
	files := signsModule("1.0.0")
	files["padding"] = strings.Repeat("0123456789", 250_000) // more than two chunks once stored
	sum := env.signs(t, "1.0.0", files)
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs","required":true}]`)})
	for range 2 {
		if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
			t.Fatal(err)
		}
	}
	set := env.node.lastSet(t)
	if !set.GetLoaderEnabled() || len(set.GetFiles()) != 1 {
		t.Fatalf("set = %v", set)
	}
	if f := set.GetFiles()[0]; f.GetTarget() != "module" || !f.GetRequired() || f.GetSha256() != sum || f.GetVersion() != "1.0.0" {
		t.Fatalf("file = %v", f)
	}
	if !reflect.DeepEqual(set.GetCleanupPrefixes(), []string{"aelion-signs-"}) {
		t.Fatalf("cleanup = %v", set.GetCleanupPrefixes())
	}
	if len(env.node.parts) != 1 {
		t.Fatalf("uploads = %d, want 1", len(env.node.parts))
	}
	st := env.state(t, "s1")
	if st.Error != "" || st.AeroVersion != "0.7.0" || st.Modules[0].Target != "module" {
		t.Fatalf("state = %+v", st)
	}
	// The first use approved the newest release for everyone.
	if v := env.svc.approvedModuleVersions(context.Background())["signs"]; v != "1.0.0" {
		t.Fatalf("approved = %q", v)
	}
}

func TestSyncFinishesAfterCallerHangsUp(t *testing.T) {
	env := newModuleEnv(t)
	env.signs(t, "1.0.0", signsModule("1.0.0"))
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs"}]`)})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := env.svc.SyncBeforeStart(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if f := env.node.lastSet(t).GetFiles(); len(f) != 1 || f[0].GetVersion() != "1.0.0" {
		t.Fatalf("files = %v", f)
	}
}

func TestSyncWithOlderAero(t *testing.T) {
	both := signsModule("1.0.0")
	both["plugin.yml"] = "name: AelionSigns"
	for name, tc := range map[string]struct {
		files  map[string]string
		target string
	}{
		"also a plugin": {both, "plugin"},
		"only a module": {signsModule("1.0.0"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			env := newModuleEnv(t)
			env.node.aeroVersion = "0.6.93"
			env.signs(t, "1.0.0", tc.files)
			env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs"}]`)})
			if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
				t.Fatal(err)
			}
			set, got := env.node.lastSet(t), env.state(t, "s1").Modules[0]
			if set.GetLoaderEnabled() != (tc.target == "") || got.Target != tc.target {
				t.Fatalf("loader = %v, module = %+v", set.GetLoaderEnabled(), got)
			}
			if tc.target == "" && (!strings.Contains(got.Reason, "Needs Aero 0.7.0") || len(set.GetCleanupPrefixes()) != 0) {
				t.Fatalf("module = %+v, cleanup = %v", got, set.GetCleanupPrefixes())
			}
		})
	}
}

func TestSyncFailuresKeepWhatTheServerHas(t *testing.T) {
	env := newModuleEnv(t)
	env.signs(t, "1.0.0", signsModule("1.0.0"))
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs"}]`)})
	ctx := context.Background()
	if err := env.svc.SyncBeforeStart(ctx, "s1"); err != nil {
		t.Fatal(err)
	}

	// GitHub is down and the wanted version isn't cached.
	row := env.db.sources["s1"]
	row.Modules = []byte(`[{"id":"signs","version":"2.0.0"}]`)
	env.db.sources["s1"] = row
	if err := env.svc.SyncBeforeStart(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if f := env.node.lastSet(t).GetFiles(); len(f) != 1 || f[0].GetVersion() != "1.0.0" {
		t.Fatalf("files = %v", f)
	}
	if m := env.state(t, "s1").Modules[0]; m.Release != "1.0.0" || !strings.Contains(m.Reason, "2.0.0") {
		t.Fatalf("module = %+v", m)
	}

	// The whole sync fails: the stored state still says what the server has.
	env.node.oldDaemon = true
	if err := env.svc.SyncBeforeStart(ctx, "s1"); err == nil {
		t.Fatal("want an error from an old AEmon")
	}
	if st := env.state(t, "s1"); st.Error == "" || len(st.Modules) != 1 {
		t.Fatalf("state = %+v", st)
	}
}

func TestSyncKeepsPluginWhenNewVersionCannotBeUploaded(t *testing.T) {
	plugin := func(v string) map[string]string { return map[string]string{"plugin.yml": "version: " + v} }

	t.Run("nothing delivered before", func(t *testing.T) {
		env := newModuleEnv(t)
		env.node.refuseJARs = true
		env.signs(t, "1.0.0", plugin("1.0.0"))
		env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs"}]`)})
		if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
			t.Fatal(err)
		}
		env.wantKept(t, "s1", "disk full")
	})

	t.Run("update", func(t *testing.T) {
		env := newModuleEnv(t)
		env.signs(t, "1.0.0", plugin("1.0.0"))
		env.signs(t, "2.0.0", plugin("2.0.0"))
		env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs","version":"1.0.0"}]`)})
		if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
			t.Fatal(err)
		}
		env.node.refuseJARs = true
		env.setList("s1", `[{"id":"signs","version":"2.0.0"}]`)
		for range 2 { // the fallback must survive the second failure too
			if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
				t.Fatal(err)
			}
			if f := env.node.lastSet(t).GetFiles(); len(f) != 1 || f[0].GetVersion() != "1.0.0" {
				t.Fatalf("files = %v", f)
			}
			if m := env.state(t, "s1").Modules[0]; m.Version != "1.0.0" || m.Failed != "2.0.0" || !strings.Contains(m.Reason, "disk full") {
				t.Fatalf("module = %+v", m)
			}
		}
		env.node.refuseJARs = false
		if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
			t.Fatal(err)
		}
		if m := env.state(t, "s1").Modules[0]; m.Version != "2.0.0" || m.Failed != "" || m.Reason != "" {
			t.Fatalf("module = %+v", m)
		}
	})
}

func TestSyncKeepsPluginWhenAeroIsTooOldForNewVersion(t *testing.T) {
	env := newModuleEnv(t)
	env.node.aeroVersion = "0.6.93"
	env.signs(t, "1.0.0", map[string]string{"plugin.yml": "name: AelionSigns"})
	env.signs(t, "2.0.0", signsModule("2.0.0"))
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs","version":"1.0.0"}]`)})
	for _, version := range []string{"1.0.0", "2.0.0"} {
		env.setList("s1", `[{"id":"signs","version":"`+version+`"}]`)
		if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
			t.Fatal(err)
		}
	}
	if f := env.node.lastSet(t).GetFiles(); len(f) != 1 || f[0].GetVersion() != "1.0.0" {
		t.Fatalf("files = %v", f)
	}
	view, svcErr := env.svc.GetServerModules(context.Background(), "s1", nil)
	if svcErr != nil {
		t.Fatal(svcErr)
	}
	if m := view.Modules[0]; m.Status != ModuleStatusKept || m.Version != "2.0.0" || m.RunningVersion != "1.0.0" || !strings.Contains(m.Reason, "Needs Aero") {
		t.Fatalf("module = %+v", m)
	}
}

func TestSyncDoesNotWaitForSlowDownloads(t *testing.T) {
	env := newModuleEnv(t)
	release := make(chan struct{})
	var requests atomic.Int32
	env.svc.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests.Add(1)
		<-release
		return newHTTPResp(http.StatusServiceUnavailable, "offline", nil), nil
	})}
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs","version":"1.0.0"}]`)})
	begin := time.Now()
	for range 2 {
		if _, err := env.svc.syncModules(context.Background(), "s1", 200*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(begin); took > 2*time.Second {
		t.Fatalf("two starts waited %v", took)
	}
	env.wantKept(t, "s1", errModuleTimeout.Error())
	if n := requests.Load(); n != 1 {
		t.Fatalf("requests = %d, want one shared download", n)
	}
	close(release)
}

func TestSlowDownloadDoesNotHoldUpCachedModules(t *testing.T) {
	env := newModuleEnv(t)
	release := make(chan struct{})
	defer close(release)
	env.svc.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		<-release
		return nil, io.EOF
	})}
	env.db.settings["plugins.customSources"] = db.SystemSetting{Type: "json", Value: ownSource}
	env.signs(t, "1.0.0", signsModule("1.0.0"))
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"own"},{"id":"signs","version":"1.0.0"}]`)})
	if _, err := env.svc.syncModules(context.Background(), "s1", time.Second); err != nil {
		t.Fatal(err)
	}
	set := env.node.lastSet(t)
	if f := set.GetFiles(); len(f) != 1 || f[0].GetId() != "signs" || !reflect.DeepEqual(set.GetKeepIds(), []string{"own"}) {
		t.Fatalf("set = %v", set)
	}
}

func TestInBackgroundSurvivesPanic(t *testing.T) {
	var jobs moduleJobs
	_, err := inBackground(context.Background(), &jobs, "k", 0, func(context.Context) (int, error) { panic("boom") })
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}

func TestInBackgroundRemembersErrors(t *testing.T) {
	var jobs moduleJobs
	calls := 0
	run := func(remember time.Duration) {
		_, _ = inBackground(context.Background(), &jobs, "k", remember, func(context.Context) (int, error) {
			calls++
			return 0, io.EOF
		})
	}
	run(0)
	run(time.Hour)
	run(time.Hour)
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestFailedFirstSyncDoesNotClaimAnEmptyList(t *testing.T) {
	env := newModuleEnv(t)
	env.node.oldDaemon = true
	env.signs(t, "1.0.0", signsModule("1.0.0"))
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"signs"}]`)})
	if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err == nil {
		t.Fatal("want an error from an old AEmon")
	}
	if st := env.state(t, "s1"); st.Modules != nil || st.SyncedAt != "" {
		t.Fatalf("state = %+v", st)
	}
}

func TestCleanupSparesKeptModules(t *testing.T) {
	plan := modulePlan{
		modules:  []DeliveredModule{{ID: "signs"}, {ID: "own", Target: moduleTargetPlugin, File: "aelion-x.jar"}},
		prefixes: map[string]string{"own": "aelion-"},
	}
	if req := plan.request("s1"); len(req.GetCleanupPrefixes()) != 0 || !reflect.DeepEqual(req.GetKeepIds(), []string{"signs"}) {
		t.Fatalf("request = %v", req)
	}
}

func TestRemovedListKeepsWhatTheRulesInstall(t *testing.T) {
	state := []byte(`{"syncedAt":"x","modules":[{"id":"signs","target":"plugin"},{"id":"own","target":"plugin"}]}`)

	t.Run("custom source in scope", func(t *testing.T) {
		env := newModuleEnv(t)
		env.db.settings["plugins.customSources"] = db.SystemSetting{Type: "json", Value: ownSource}
		env.server("s1", db.GetServerModuleSourcesRow{ModuleState: state})
		if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
			t.Fatal(err)
		}
		if set := env.node.lastSet(t); !set.GetRelease() || !reflect.DeepEqual(set.GetKeepIds(), []string{"own"}) {
			t.Fatalf("set = %v", set)
		}
	})

	t.Run("plugins turned off", func(t *testing.T) {
		env := newModuleEnv(t)
		env.db.settings["aero.plugins.enabled"] = db.SystemSetting{Type: "boolean", Value: "false"}
		env.server("s1", db.GetServerModuleSourcesRow{ModuleState: state})
		if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err == nil {
			t.Fatal("the release has to wait")
		}
		if env.node.events != 0 || len(env.state(t, "s1").Modules) != 2 {
			t.Fatalf("events = %d, state = %+v", env.node.events, env.state(t, "s1"))
		}
	})
}

func TestRemovedListHandsServerBackToScopes(t *testing.T) {
	env := newModuleEnv(t)
	group := "g1"
	env.signs(t, "1.0.0", map[string]string{"plugin.yml": "name: AelionSigns"})
	env.db.settings["plugins.signs.pluginVersion"] = db.SystemSetting{Value: "1.0.0", Type: "string"}
	env.db.groups[group] = db.GetServerGroupByIDRow{ID: group, Type: db.ServerTypeLOBBY}
	state, _ := json.Marshal(ModuleState{Modules: []DeliveredModule{{ID: "nick", Target: "plugin"}}})
	env.server("s1", db.GetServerModuleSourcesRow{GroupID: &group, ModuleState: state})
	if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil {
		t.Fatal(err)
	}
	set := env.node.lastSet(t)
	if !set.GetRelease() || set.GetLoaderEnabled() || len(set.GetFiles()) != 1 || set.GetFiles()[0].GetTarget() != "plugin" {
		t.Fatalf("set = %v", set)
	}
	if env.db.sources["s1"].ModuleState != nil {
		t.Fatal("the state must be gone")
	}
	events := env.node.events
	if err := env.svc.SyncBeforeStart(context.Background(), "s1"); err != nil || env.node.events != events {
		t.Fatalf("a released server must be left alone: %v", err)
	}
}

func TestDirectInstallRespectsModuleList(t *testing.T) {
	env := newModuleEnv(t)
	env.server("s1", db.GetServerModuleSourcesRow{Modules: []byte(`[]`)})
	if _, _, _, svcErr := env.svc.InstallJarOnDaemon(context.Background(), "s1", PackageSigns); svcErr != errManagedByList {
		t.Fatalf("err = %v", svcErr)
	}
	if len(env.node.writes) != 0 {
		t.Fatalf("writes = %v", env.node.writes)
	}
}

func TestPartyIsOnlyDeliveredAsModule(t *testing.T) {
	ctx := context.Background()
	env := newModuleEnv(t)
	sum := env.release(t, "party", "aelion-party-", "1.0.0", map[string]string{
		"aero-module.json": `{"id":"party","version":"1.0.0","moduleApi":1,"minAero":"0.7.0","main":{"velocity":"x.Party"}}`,
	})
	velocity := func(id string, row db.GetServerModuleSourcesRow) {
		env.server(id, row)
		src, srv := env.db.sources[id], env.db.servers[id]
		src.Software, src.Version = db.ServerSoftwareVELOCITY, "4.4.1"
		srv.Software, srv.Version = src.Software, src.Version
		env.db.sources[id], env.db.servers[id] = src, srv
	}

	velocity("listed", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"party","version":"1.0.0"}]`)})
	if err := env.svc.SyncBeforeStart(ctx, "listed"); err != nil {
		t.Fatal(err)
	}
	files := env.node.lastSet(t).GetFiles()
	if len(files) != 1 || files[0].GetTarget() != "module" || files[0].GetFile() != "aelion-party-1.0.0.jar" || files[0].GetSha256() != sum {
		t.Fatalf("files = %v", files)
	}

	env.server("paper", db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"party","version":"1.0.0"}]`)})
	if err := env.svc.SyncBeforeStart(ctx, "paper"); err != nil {
		t.Fatal(err)
	}
	if m := env.state(t, "paper").Modules[0]; m.Target != "" || !strings.Contains(m.Reason, "PAPER") {
		t.Fatalf("module = %+v", m)
	}

	// Even a scope that covers everything must not put the JAR into plugins/.
	velocity("unlisted", db.GetServerModuleSourcesRow{})
	if _, svcErr := env.svc.SetPackageScope(ctx, PackageParty, PluginScope{Mode: ScopeModeGlobal}, ""); svcErr == nil {
		t.Fatal("a scope must be refused")
	}
	env.db.settings["plugins.party.scope"] = db.SystemSetting{Value: `{"mode":"global"}`, Type: "string"}
	_ = env.svc.InstallAllOnDaemon(ctx, "unlisted")
	if _, _, _, svcErr := env.svc.InstallJarOnDaemon(ctx, "unlisted", PackageParty); svcErr != errModuleOnly {
		t.Fatalf("err = %v", svcErr)
	}
	for _, path := range env.node.writes {
		if strings.Contains(path, "party") {
			t.Fatalf("wrote %s", path)
		}
	}
}

func TestProxyModuleRunsOnBothProxies(t *testing.T) {
	ctx := context.Background()
	env := newModuleEnv(t)
	sum := env.release(t, "proxy", "aelion-proxy-", "1.0.0", map[string]string{
		"aero-module.json": `{"id":"proxy","version":"1.0.0","moduleApi":1,"minAero":"0.7.0","main":{"velocity":"x.V","bungee":"x.B"}}`,
	})
	for software, version := range map[db.ServerSoftware]string{
		db.ServerSoftwareVELOCITY: "4.4.1", db.ServerSoftwareBUNGEECORD: "1.21",
	} {
		id := string(software)
		env.server(id, db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"proxy","version":"1.0.0"}]`)})
		src, srv := env.db.sources[id], env.db.servers[id]
		src.Software, src.Version = software, version
		srv.Software, srv.Version = software, version
		env.db.sources[id], env.db.servers[id] = src, srv
		if err := env.svc.SyncBeforeStart(ctx, id); err != nil {
			t.Fatal(err)
		}
		files := env.node.lastSet(t).GetFiles()
		if len(files) != 1 || files[0].GetTarget() != "module" || files[0].GetSha256() != sum {
			t.Fatalf("%s: files = %v", software, files)
		}
	}
}

func TestLuckPermsModuleRunsEverywhere(t *testing.T) {
	ctx := context.Background()
	env := newModuleEnv(t)
	sum := env.release(t, "aelion-luckperms", "aelion-luckperms-", "1.0.0", map[string]string{
		"aero-module.json": `{"id":"aelion-luckperms","version":"1.0.0","moduleApi":1,"minAero":"0.7.0","main":{"bukkit":"x.S","velocity":"x.V","bungee":"x.B"},"needsPlugins":["LuckPerms"]}`,
	})
	for software, version := range map[db.ServerSoftware]string{
		db.ServerSoftwarePAPER: "26.4.1", db.ServerSoftwareSPIGOT: "1.8.8",
		db.ServerSoftwareVELOCITY: "4.4.1", db.ServerSoftwareBUNGEECORD: "1.21",
	} {
		id := string(software)
		env.server(id, db.GetServerModuleSourcesRow{Modules: []byte(`[{"id":"aelion-luckperms","version":"1.0.0"}]`)})
		src, srv := env.db.sources[id], env.db.servers[id]
		src.Software, src.Version = software, version
		srv.Software, srv.Version = software, version
		env.db.sources[id], env.db.servers[id] = src, srv
		if err := env.svc.SyncBeforeStart(ctx, id); err != nil {
			t.Fatal(err)
		}
		files := env.node.lastSet(t).GetFiles()
		if len(files) != 1 || files[0].GetTarget() != "module" || files[0].GetSha256() != sum {
			t.Fatalf("%s: files = %v", software, files)
		}
	}
}

func TestVersionWithoutJarIsNotApproved(t *testing.T) {
	ctx := context.Background()
	env := newModuleEnv(t)
	// The newest release only has Signs.
	if v, svcErr := env.svc.moduleVersion(ctx, "party"); svcErr == nil {
		t.Fatalf("approved %q", v)
	}
	if _, svcErr := env.svc.ApproveModuleVersion(ctx, "party", "1.0.0", ""); svcErr == nil {
		t.Fatal("want an error")
	}
	if v := env.svc.approvedModuleVersions(ctx)["party"]; v != "" {
		t.Fatalf("approved = %q", v)
	}
	if rec := env.svc.checkBuiltinPackageUpdate(ctx, catalog[PackageParty], "", false); rec.UpdateAvailable || rec.LatestRemoteVersion != "1.0.0" {
		t.Fatalf("an unused module has no update: %+v", rec)
	}

	env.svc.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return newHTTPResp(http.StatusOK, `{"tag_name":"v1.1.0","assets":[{"name":"aelion-party-1.1.0.jar"}]}`, nil), nil
	})}
	env.svc.invalidateReleaseCachePrefix("gh:")
	if v, svcErr := env.svc.moduleVersion(ctx, "party"); svcErr != nil || v != "1.1.0" {
		t.Fatalf("version = %q, err = %v", v, svcErr)
	}
}

func TestModuleOnlyJarNeverBecomesPlugin(t *testing.T) {
	env := newModuleEnv(t)
	info := jarInfo{plugins: map[string]bool{"velocity-plugin.json": true}}
	aero := func() string { return "0.7.0" }
	if target, reason := env.svc.moduleTarget(context.Background(), "party", info, "VELOCITY", aero); target != "" || reason == "" {
		t.Fatalf("target = %q", target)
	}
	info.descriptor = &moduleDescriptor{ID: "party", ModuleAPI: 1, MinAero: "9.0.0", Main: map[string]string{"velocity": "x.Party"}}
	if target, reason := env.svc.moduleTarget(context.Background(), "party", info, "VELOCITY", aero); target != "" || reason == "" {
		t.Fatalf("target = %q", target)
	}
}

func TestServerModuleStatus(t *testing.T) {
	env := newModuleEnv(t)
	env.db.settings["aero.modules.versions"] = db.SystemSetting{Type: "json", Value: `{"signs":"1.0.0"}`}
	row := func(list string, state ModuleState) db.GetServerModuleSourcesRow {
		raw, _ := json.Marshal(state)
		return db.GetServerModuleSourcesRow{ID: "s1", Modules: []byte(list), ModuleState: raw}
	}
	module := DeliveredModule{ID: "signs", Release: "1.0.0", Version: "1.0.0", Target: "module"}
	plugin := module
	plugin.Target = "plugin"
	excluded := DeliveredModule{ID: "signs", Release: "1.0.0", Reason: "Needs Aero 0.7.0"}
	report := func(state string) *aero.ModuleReport {
		return &aero.ModuleReport{Modules: []aero.ReportedModule{{ID: "signs", Version: "1.0.0", State: state, Reason: "why"}}}
	}
	for name, tc := range map[string]struct {
		row     db.GetServerModuleSourcesRow
		report  *aero.ModuleReport
		status  string
		pending bool
	}{
		"loaded":            {row(`[{"id":"signs"}]`, ModuleState{Modules: []DeliveredModule{module}}), report("loaded"), "loaded", false},
		"failed":            {row(`[{"id":"signs"}]`, ModuleState{Modules: []DeliveredModule{module}}), report("failed"), "failed", false},
		"no report":         {row(`[{"id":"signs"}]`, ModuleState{Modules: []DeliveredModule{module}}), nil, "delivered", false},
		"plugin":            {row(`[{"id":"signs"}]`, ModuleState{Modules: []DeliveredModule{plugin}}), nil, "installed", false},
		"excluded":          {row(`[{"id":"signs"}]`, ModuleState{Modules: []DeliveredModule{excluded}}), nil, "unavailable", false},
		"new version":       {row(`[{"id":"signs","version":"2.0.0"}]`, ModuleState{Modules: []DeliveredModule{module}}), report("loaded"), "pending", true},
		"now required":      {row(`[{"id":"signs","required":true}]`, ModuleState{Modules: []DeliveredModule{module}}), report("loaded"), "pending", true},
		"taken off":         {row(`[]`, ModuleState{Modules: []DeliveredModule{module}}), report("loaded"), "removing", true},
		"from local config": {row(`[]`, ModuleState{Modules: []DeliveredModule{}}), report("loaded"), "loaded", false},
	} {
		t.Run(name, func(t *testing.T) {
			view, err := env.svc.serverModulesView(context.Background(), tc.row, tc.report, env.svc.newModuleLookup(context.Background()))
			if err != nil || len(view.Modules) != 1 {
				t.Fatalf("view = %+v, err = %v", view, err)
			}
			if m := view.Modules[0]; m.Status != tc.status || view.Pending != tc.pending || m.Name != "Aelion Signs" {
				t.Fatalf("module = %+v, pending = %v", m, view.Pending)
			}
		})
	}
}
