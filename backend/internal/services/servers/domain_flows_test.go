package servers

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanSrvStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type srvRow struct{ scan func(...any) error }

func (r srvRow) Scan(dest ...any) error { return r.scan(dest...) }

type srvRows struct {
	items []any
	idx   int
}

func (r *srvRows) Close()                                       {}
func (r *srvRows) Err() error                                   { return nil }
func (r *srvRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *srvRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *srvRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *srvRows) Scan(dest ...any) error { return scanSrvStruct(r.items[r.idx-1], dest) }
func (r *srvRows) Values() ([]any, error) { return nil, nil }
func (r *srvRows) RawValues() [][]byte    { return nil }
func (r *srvRows) Conn() *pgx.Conn        { return nil }

type srvStubDB struct {
	mu           sync.Mutex
	serversByID  map[string]db.Server
	tplApplyByID map[string]db.GetTemplateForApplyByIDRow
	childCount   int64
	staleRows    []db.ListStaleProvisioningServersRow
	markNodeID   string
	markErr      error
	execErr      error
	execSQLs     []string
}

func (d *srvStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execSQLs = append(d.execSQLs, sql)
	return pgconn.NewCommandTag("UPDATE 1"), d.execErr
}

func (d *srvStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if strings.Contains(sql, "ListStaleProvisioningServers") {
		items := make([]any, len(d.staleRows))
		for i, r := range d.staleRows {
			items[i] = r
		}
		return &srvRows{items: items}, nil
	}
	return &srvRows{}, nil
}

func (d *srvStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "CountServerRelationsForChild"):
		return srvRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = d.childCount
			return nil
		}}
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.serversByID[strArg]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(srv, dest) }}
	case strings.Contains(sql, "GetTemplateForApplyByID"):
		tpl, ok := d.tplApplyByID[strArg]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(tpl, dest) }}
	case strings.Contains(sql, "MarkServerErrorIfProvisioning"):
		if d.markErr != nil {
			return srvRow{scan: func(...any) error { return d.markErr }}
		}
		return srvRow{scan: func(dest ...any) error {
			*dest[0].(*string) = d.markNodeID
			return nil
		}}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return srvRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = 0
			*dest[1].(*int64) = 0
			*dest[2].(*float64) = 0
			return nil
		}}
	default:
		return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type spyServerPub struct {
	events.NopPublisher
	mu       sync.Mutex
	statuses []types.ServerStatus
}

func (s *spyServerPub) PublishServerStatusChanged(_ string, st types.ServerStatus, _ string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statuses = append(s.statuses, st)
}

type spyAeroInj struct {
	err   error
	calls int
}

func (a *spyAeroInj) ProvisionEnvironment(context.Context, string) map[string]string { return nil }
func (a *spyAeroInj) EnsureRuntimeConfig(context.Context, string) error {
	a.calls++
	return a.err
}

type fakeApplier struct {
	jobID string
	err   error
}

func (f fakeApplier) ApplyTemplate(context.Context, string, string, TemplateApplyOptions) (string, error) {
	return f.jobID, f.err
}

func TestLifecycleValidateAndPerformAction(t *testing.T) {
	applog.InitTest()
	// ValidateAction matrix
	for _, st := range []types.ServerStatus{
		types.ServerStatus_SERVER_STATUS_RUNNING,
		types.ServerStatus_SERVER_STATUS_STARTING,
		types.ServerStatus_SERVER_STATUS_RESTARTING,
	} {
		if err := ValidateAction(ActionStart, st); err == nil || err.Code != "INVALID_ACTION" {
			t.Errorf("start while %v should fail, got %+v", st, err)
		}
	}
	if err := ValidateAction(ActionStart, types.ServerStatus_SERVER_STATUS_STOPPED); err != nil {
		t.Fatalf("start while stopped failed: %+v", err)
	}
	for _, act := range []LifecycleAction{ActionStop, ActionRestart, ActionKill} {
		for _, st := range []types.ServerStatus{types.ServerStatus_SERVER_STATUS_STOPPED, types.ServerStatus_SERVER_STATUS_STOPPING} {
			if err := ValidateAction(act, st); err == nil || err.Code != "INVALID_ACTION" {
				t.Errorf("%s while %v should fail, got %+v", act, st, err)
			}
		}
		if err := ValidateAction(act, types.ServerStatus_SERVER_STATUS_RUNNING); err != nil {
			t.Errorf("%s while running failed: %+v", act, err)
		}
	}
	if lifecycleControl("unknown", db.Server{}) != nil {
		t.Fatal("unknown action control should be nil")
	}

	stub := &srvStubDB{}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	aeroInj := &spyAeroInj{}
	pub := &spyServerPub{}
	svc := NewLifecycleService(q, mgr, aeroInj, pub)
	_ = NewLifecycleService(q, mgr, nil, nil)

	srv := db.Server{ID: "srv-1", Name: "Lobby", NodeID: "n1", Port: 25565, Memory: 2048}

	// Node offline -> ACTION_NODE_UNAVAILABLE
	if _, _, err := svc.PerformAction(context.Background(), srv, ActionStart); err == nil || err.Code != "ACTION_NODE_UNAVAILABLE" {
		t.Fatalf("offline node: %+v", err)
	}

	// Connect daemon succeeding
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"srv-1"}})

	aeroInj.err = errors.New("soft aero fail")
	for _, tc := range []struct {
		act  LifecycleAction
		want types.ServerStatus
	}{
		{ActionStart, types.ServerStatus_SERVER_STATUS_STARTING},
		{ActionRestart, types.ServerStatus_SERVER_STATUS_RESTARTING},
		{ActionStop, types.ServerStatus_SERVER_STATUS_STOPPING},
		{ActionKill, types.ServerStatus_SERVER_STATUS_STOPPED},
	} {
		msg, st, err := svc.PerformAction(context.Background(), srv, tc.act)
		if err != nil || st != tc.want || msg == "" {
			t.Fatalf("PerformAction(%s): msg=%q st=%v err=%+v", tc.act, msg, st, err)
		}
	}

	// Daemon rejects action
	reg.Register("n1", func(ev *services.ControlEvent) error {
		errMsg := "already dead"
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: false, Error: &errMsg},
			},
		})
		return nil
	}, func() {})
	if _, _, err := svc.PerformAction(context.Background(), srv, ActionStop); err == nil || err.Code != "ACTION_FAILED" {
		t.Fatalf("daemon reject: %+v", err)
	}

	// DB error updating status
	stub.execErr = errors.New("db fail")
	if _, _, err := svc.PerformAction(context.Background(), srv, ActionStart); err == nil || err.Code != "ACTION_ERROR" {
		t.Fatalf("db err: %+v", err)
	}
}

func TestProxyModeHelpersAndGuards(t *testing.T) {
	stub := &srvStubDB{childCount: 1}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	ctx := context.Background()

	// ShouldRejectOnlineModeBehindProxy
	if reject, err := ShouldRejectOnlineModeBehindProxy(ctx, q, "srv-1", false, "server.properties", "online-mode=true\n", "utf-8"); err != nil || !reject {
		t.Fatalf("expected reject behind proxy: %v %v", reject, err)
	}
	if reject, err := ShouldRejectOnlineModeBehindProxy(ctx, q, "srv-1", false, "server.properties", "online-mode=false\n", "utf-8"); err != nil || reject {
		t.Fatalf("online-mode=false should pass: %v %v", reject, err)
	}
	if reject, err := ShouldRejectOnlineModeBehindProxy(ctx, q, "srv-1", false, "other.yml", "online-mode=true", "utf-8"); err != nil || reject {
		t.Fatalf("other file should pass: %v %v", reject, err)
	}
	stub.childCount = 0
	if reject, err := ShouldRejectOnlineModeBehindProxy(ctx, q, "srv-1", true, "./server.properties", "online-mode=true", "utf-8"); err != nil || !reject {
		t.Fatalf("proxyModeFallback should reject: %v %v", reject, err)
	}

	// SyncServerProxyModeFile + configure/clearBackendForwarding + buildProxyStartConfig
	if err := SyncServerProxyModeFile(ctx, mgr, "srv-1", "n1", "VELOCITY", true); err != nil {
		t.Fatalf("proxy software should skip: %v", err)
	}
	if err := SyncServerProxyModeFile(ctx, mgr, "srv-1", "n1", "PAPER", true); !errors.Is(err, errProxyNodeOffline) {
		t.Fatalf("offline node err = %v", err)
	}

	var wroteContent string
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := []byte(`{}`)
		switch e := ev.GetEvent().(type) {
		case *services.ControlEvent_ReadFile:
			payload = []byte(`{"content":"motd=Hi\nonline-mode=true\n","encoding":"utf-8"}`)
		case *services.ControlEvent_WriteFile:
			wroteContent = e.WriteFile.GetContent()
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: payload},
			},
		})
		return nil
	}, func() {})

	if err := SyncServerProxyModeFile(ctx, mgr, "srv-1", "n1", "PAPER", true); err != nil {
		t.Fatalf("SyncServerProxyModeFile failed: %v", err)
	}
	if !strings.Contains(wroteContent, "online-mode=false") {
		t.Fatalf("expected online-mode=false written, got %q", wroteContent)
	}
	if err := SyncServerProxyModeFile(ctx, mgr, "srv-1", "n1", "PAPER", false); err != nil {
		t.Fatalf("SyncServerProxyModeFile already matching failed: %v", err)
	}

	srv := db.Server{ID: "srv-1", Name: "S1", NodeID: "n1", Port: 25565, Memory: 1024}
	if err := configureBackendForwarding(ctx, mgr, srv, ProxyForwardingOptions{ForwardingSecret: "sec"}); err != nil {
		t.Fatalf("configureBackendForwarding: %v", err)
	}
	if err := clearBackendForwarding(ctx, mgr, srv); err != nil {
		t.Fatalf("clearBackendForwarding: %v", err)
	}
	java := "/usr/bin/java21"
	srv.JavaPath = &java
	cfg := buildProxyStartConfig(srv)
	if cfg.GetJavaPath() != java || cfg.GetId() != "srv-1" {
		t.Fatalf("buildProxyStartConfig: %+v", cfg)
	}
	if !NeedsForwardingConfig(ProxyForwardingOptions{LegacyBungee: true}) || NeedsForwardingConfig(ProxyForwardingOptions{}) {
		t.Fatal("NeedsForwardingConfig mismatch")
	}
	if errProxyConfigRead("r").Error() != "r" || errProxyConfigWrite("w").Error() != "w" || errProxyForwardingConfig("f").Error() != "f" {
		t.Fatal("proxyConfigError mismatch")
	}
}

func TestMapperSnapshotsOffsiteRecoveryAndTemplateApply(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	disk := int64(20480)
	cores := 2.0

	// Mapper ToProto, ServerFromWithGroupRow, BuildRuntimeMap, ComputeLiveStatus
	row := db.GetServerByIDWithGroupRow{
		ID: "srv-1", Name: "Alpha", NodeID: "n1", Software: db.ServerSoftwarePAPER,
		Version: "1.21.4", Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeSTANDALONE,
		Port: 25565, Memory: 2048, Disk: &disk, Cores: &cores,
		StartedAt: &now, StoppedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	plain := ServerFromWithGroupRow(row)
	proto := ToProto(plain)
	if proto.GetId() != "srv-1" || proto.GetDisk() != 20480 || proto.GetStartedAt() == nil || proto.GetStoppedAt() == nil {
		t.Fatalf("ToProto: %+v", proto)
	}

	stub := &srvStubDB{
		serversByID: map[string]db.Server{
			"srv-1":     plain,
			"srv-group": {ID: "srv-group", Name: "Grp", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP},
		},
		tplApplyByID: map[string]db.GetTemplateForApplyByIDRow{
			"tpl-ok":   {ID: "tpl-ok", AllowedNodeIds: []byte(`["n1"]`)},
			"tpl-deny": {ID: "tpl-deny", AllowedNodeIds: []byte(`["n2"]`)},
		},
		staleRows:  []db.ListStaleProvisioningServersRow{{ID: "srv-stale"}},
		markNodeID: "n1",
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	reg.Register("n1", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("n1")
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: now, RunningServers: []string{"srv-1"}})

	if live := ComputeLiveStatus(plain, mgr); live != types.ServerStatus_SERVER_STATUS_RUNNING {
		t.Fatalf("ComputeLiveStatus = %v, want RUNNING", live)
	}

	// Snapshots helpers
	if ParseDaemonSnapshotTimestamp("2026-06-01T12:00:00Z") == nil || ParseDaemonSnapshotTimestamp(float64(now.UnixMilli())) == nil {
		t.Fatal("ParseDaemonSnapshotTimestamp valid inputs failed")
	}
	if ParseDaemonSnapshotTimestamp("bad") != nil || ParseDaemonSnapshotTimestamp(math.NaN()) != nil || ParseDaemonSnapshotTimestamp(123) != nil {
		t.Fatal("ParseDaemonSnapshotTimestamp invalid inputs should be nil")
	}
	if got := ParseDaemonSnapshotSize(float64(4096.9)); got == nil || *got != 4096 {
		t.Fatalf("ParseDaemonSnapshotSize valid: %v", got)
	}
	if ParseDaemonSnapshotSize(-1.0) != nil || ParseDaemonSnapshotSize(math.Inf(1)) != nil || ParseDaemonSnapshotSize("bad") != nil {
		t.Fatal("ParseDaemonSnapshotSize invalid inputs should be nil")
	}
	if len(ParseOffsiteConfig(nil)) != 0 || len(ParseOffsiteConfig([]byte("bad"))) != 0 {
		t.Fatal("ParseOffsiteConfig empty/bad")
	}
	san := SanitizeOffsiteConfigForResponse(ParseOffsiteConfig([]byte(`{"bucket":"b","secretAccessKey":"topsecret"}`)))
	if san["secretAccessKey"] != "********" || san["bucket"] != "b" {
		t.Fatalf("SanitizeOffsiteConfigForResponse: %+v", san)
	}
	compressed := true
	sz := int64(512)
	sName := "Alpha"
	sp := "/snaps/1.tar.gz"
	snapMap := MapSnapshotToResponse(db.ServerSnapshot{
		SnapshotID: "snap-1", ServerID: "srv-1", ServerName: &sName, BackupCreatedAt: &now,
		SizeBytes: &sz, Compressed: &compressed, StoragePath: &sp,
		Status: db.SnapshotStatus("READY"), OffsiteStatus: db.SnapshotOffsiteStatusPENDING,
		CreatedAt: now, UpdatedAt: now,
	})
	if snapMap["id"] != "snap-1" || snapMap["compressed"] != true || snapMap["size"] != int64(512) {
		t.Fatalf("MapSnapshotToResponse: %+v", snapMap)
	}
	if stringOrNil("x") == nil || stringOrNil(1) != nil || boolOrNil(true) == nil || boolOrNil("x") != nil {
		t.Fatal("stringOrNil/boolOrNil mismatch")
	}

	// Offsite uploaders: FailClosed, Scaffold, S3OffsiteUploader (against httptest mock S3)
	if res := (FailClosedOffsiteUploader{}).Upload(context.Background(), OffsiteUploadRequest{}); res.Success || res.Status != "FAILED" {
		t.Fatalf("FailClosedOffsiteUploader: %+v", res)
	}
	scaff := &ScaffoldOffsiteUploader{Log: slog.Default()}
	if res := scaff.Upload(context.Background(), OffsiteUploadRequest{Provider: "s3", Config: map[string]any{}}); res.Success {
		t.Fatal("expected scaffold validation error")
	}

	s3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"etag123"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer s3Srv.Close()

	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "snap.tar.gz")
	if err := os.WriteFile(tmpFile, []byte("archive-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	s3Up := &S3OffsiteUploader{
		Log:                   slog.Default(),
		AllowedRoot:           tmpDir,
		AllowPrivateEndpoints: true,
	}
	// Invalid config
	if res := s3Up.Upload(context.Background(), OffsiteUploadRequest{Provider: "minio", Config: map[string]any{"bucket": "b"}}); res.Success {
		t.Fatal("expected minio missing endpoint error")
	}
	// Missing source path -> PENDING
	validCfg := map[string]any{
		"bucket": "backups", "endpoint": s3Srv.URL,
		"accessKeyId": "ak", "secretAccessKey": "sk", "prefix": "/daily/",
	}
	if res := s3Up.Upload(context.Background(), OffsiteUploadRequest{ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio", Config: validCfg}); !res.Success || res.Status != "PENDING" {
		t.Fatalf("no sourcePath should return PENDING: %+v", res)
	}
	// Non-existent source path -> FAILED
	missingFile := filepath.Join(t.TempDir(), "nope.tar.gz")
	if res := s3Up.Upload(context.Background(), OffsiteUploadRequest{ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio", SourcePath: &missingFile, Config: validCfg}); res.Success {
		t.Fatal("missing source file should fail")
	}
	// Real PUT upload to httptest server -> UPLOADED
	upRes := s3Up.Upload(context.Background(), OffsiteUploadRequest{ServerID: "srv-1", SnapshotID: "snap-1", Provider: "minio", SourcePath: &tmpFile, Config: validCfg})
	if !upRes.Success || upRes.Status != "UPLOADED" || upRes.Key == nil || *upRes.Key != "daily/srv-1/snap-1" {
		t.Fatalf("S3OffsiteUploader upload: %+v", upRes)
	}
	// SyncOffsiteForSnapshot
	target := "minio"
	if err := SyncOffsiteForSnapshot(context.Background(), q, scaff, SyncOffsiteInput{
		ServerID: "srv-1", SnapshotID: "snap-1", OffsiteEnabled: true, OffsiteTarget: &target,
		OffsiteConfig: []byte(`{"bucket":"b","endpoint":"http://localhost:9000","accessKeyId":"a","secretAccessKey":"s"}`),
	}); err != nil {
		t.Fatalf("SyncOffsiteForSnapshot: %v", err)
	}

	// ProvisioningRecovery
	rec := NewProvisioningRecovery(q, mgr, 0)
	if n := rec.recoverStaleProvisioningServers(context.Background()); n != 1 {
		t.Fatalf("recoverStaleProvisioningServers = %d, want 1", n)
	}

	// TemplateApplyService
	if _, err := (NopTemplateApplier{}).ApplyTemplate(context.Background(), "s", "t", TemplateApplyOptions{}); err == nil {
		t.Fatal("NopTemplateApplier should error")
	}
	_ = NewTemplateApplyService(q, nil)
	tas := NewTemplateApplyService(q, fakeApplier{jobID: "job-99"})
	if _, err := tas.ApplyTemplate(context.Background(), "missing", "tpl-ok", TemplateApplyOptions{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing server: %+v", err)
	}
	if _, err := tas.ApplyTemplate(context.Background(), "srv-group", "tpl-ok", TemplateApplyOptions{}); err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("group server: %+v", err)
	}
	if _, err := tas.ApplyTemplate(context.Background(), "srv-1", "missing", TemplateApplyOptions{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing tpl: %+v", err)
	}
	if _, err := tas.ApplyTemplate(context.Background(), "srv-1", "tpl-deny", TemplateApplyOptions{}); err == nil || err.Code != "TEMPLATE_NODE_RESTRICTED" {
		t.Fatalf("restricted tpl: %+v", err)
	}
	if res, err := tas.ApplyTemplate(context.Background(), "srv-1", "tpl-ok", TemplateApplyOptions{}); err != nil || res.JobID != "job-99" {
		t.Fatalf("valid ApplyTemplate: %+v err=%+v", res, err)
	}
	tasFail := NewTemplateApplyService(q, fakeApplier{err: errors.New("queue down")})
	if _, err := tasFail.ApplyTemplate(context.Background(), "srv-1", "tpl-ok", TemplateApplyOptions{}); err == nil || err.Code != "JOB_CREATE_FAILED" {
		t.Fatalf("queue fail: %+v", err)
	}
}
