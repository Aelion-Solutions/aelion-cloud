package jobs

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func scanJobStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type jobStubRow struct{ scan func(...any) error }

func (r jobStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type jobStubRows struct {
	items []any
	idx   int
}

func (r *jobStubRows) Close()                                       {}
func (r *jobStubRows) Err() error                                   { return nil }
func (r *jobStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *jobStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *jobStubRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *jobStubRows) Scan(dest ...any) error { return scanJobStruct(r.items[r.idx-1], dest) }
func (r *jobStubRows) Values() ([]any, error) { return nil, nil }
func (r *jobStubRows) RawValues() [][]byte    { return nil }
func (r *jobStubRows) Conn() *pgx.Conn        { return nil }

type jobStubDB struct {
	mu           sync.Mutex
	jobsByID     map[string]db.Job
	listJobs     []db.Job
	staleJobs    []db.Job
	statusCounts []db.JobStatusCountsRow
	typeCounts   []db.JobTypeCountsRow
	serversByID  map[string]db.Server
	execCalls    []string
	execErr      error
}

func (d *jobStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execCalls = append(d.execCalls, sql)
	if d.execErr != nil {
		return pgconn.CommandTag{}, d.execErr
	}
	return pgconn.NewCommandTag("DELETE 2"), nil
}

func (d *jobStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListJobs"):
		return &jobStubRows{items: toAny(d.listJobs)}, nil
	case strings.Contains(sql, "ListStaleTrackingOnlyJobs"):
		return &jobStubRows{items: toAny(d.staleJobs)}, nil
	case strings.Contains(sql, "JobStatusCounts"):
		return &jobStubRows{items: toAny(d.statusCounts)}, nil
	case strings.Contains(sql, "JobTypeCounts"):
		return &jobStubRows{items: toAny(d.typeCounts)}, nil
	default:
		return &jobStubRows{}, nil
	}
}

func (d *jobStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	strArg := ""
	if len(args) > 0 {
		switch v := args[0].(type) {
		case string:
			strArg = v
		case *string:
			if v != nil {
				strArg = *v
			}
		}
	}
	switch {
	case strings.Contains(sql, "GetJobByID"), strings.Contains(sql, "GetJobByMessageID"):
		j, ok := d.jobsByID[strArg]
		if !ok {
			return jobStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return jobStubRow{scan: func(dest ...any) error { return scanJobStruct(j, dest) }}
	case strings.Contains(sql, "CreateJob"):
		row := db.Job{ID: args[0].(string), Type: args[1].(db.JobType), Status: db.JobStatusPENDING, Payload: args[3].([]byte)}
		if d.jobsByID == nil {
			d.jobsByID = map[string]db.Job{}
		}
		d.jobsByID[row.ID] = row
		return jobStubRow{scan: func(dest ...any) error { return scanJobStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.serversByID[strArg]
		if !ok {
			return jobStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return jobStubRow{scan: func(dest ...any) error { return scanJobStruct(srv, dest) }}
	default:
		return jobStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type spyJobPub struct {
	events.NopPublisher
	mu        sync.Mutex
	published []*types.Job
}

func (s *spyJobPub) PublishJobUpdated(job *types.Job, _ *string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.published = append(s.published, job)
}

func TestArgsProtoAndRegisterWorkers(t *testing.T) {
	// Exercise every JobArgs Kind() and InsertOpts() + Tracked.setTrackingID
	var tr Tracked
	tr.setTrackingID("trk-1")
	if tr.TrackingID != "trk-1" {
		t.Fatal("setTrackingID failed")
	}
	allArgs := []interface {
		Kind() string
		InsertOpts() river.InsertOpts
	}{
		ServerStartArgs{}, ServerStopArgs{}, ServerRestartArgs{}, ServerBackupArgs{},
		SystemCleanupArgs{}, TemplateSyncArgs{}, TemplateDeployArgs{}, GroupTemplateRolloutArgs{},
		PluginPrefetchArgs{}, OffsiteBackupUploadArgs{}, LogRetentionCleanupArgs{}, EmailRetryArgs{},
	}
	for _, a := range allArgs {
		if a.Kind() == "" || a.InsertOpts().Queue == "" {
			t.Fatalf("empty kind/queue for %T", a)
		}
	}

	now := time.Now().UTC()
	errMsg := "boom"
	resType := "server"
	resID := "srv-1"
	by := "usr-1"
	row := db.Job{
		ID: "job-1", Type: db.JobTypeSERVERSTART, Status: db.JobStatusFAILED,
		Priority: 5, Progress: 75, Attempts: 2, MaxAttempts: 3,
		Payload: []byte(`{"serverId":"srv-1"}`), Result: []byte(`{"reason":"TIMEOUT"}`),
		Error: &errMsg, ResourceType: &resType, ResourceID: &resID, CreatedBy: &by,
		StartedAt: &now, CompletedAt: &now, CancelRequestedAt: &now, CancelRequestedBy: &by,
		CreatedAt: now,
	}
	proto := JobToProto(row)
	if proto.GetId() != "job-1" || proto.GetError() != "boom" || proto.GetResult() == "" || proto.GetCancelRequestedBy() != "usr-1" {
		t.Fatalf("JobToProto mismatch: %+v", proto)
	}
	rest := jobToRest(row)
	if rest["type"] != "server.start" || rest["status"] != "failed" || rest["error"] != "boom" || rest["cancelRequestedBy"] != "usr-1" {
		t.Fatalf("jobToRest mismatch: %+v", rest)
	}

	workers := RegisterWorkers(WorkerDeps{})
	if workers == nil {
		t.Fatal("RegisterWorkers returned nil")
	}
}

func TestDispatcherAPIAndTrackingHooks(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	resType := "server"
	srvOK := "srv-ok"
	srvProv := "srv-prov"
	srvErr := "srv-err"
	srvGone := "srv-gone"
	userID := "usr-1"

	stub := &jobStubDB{
		jobsByID: map[string]db.Job{
			"j1":      {ID: "j1", Type: db.JobTypeSERVERDEPLOY, Status: db.JobStatusPENDING, Payload: []byte(`{}`), CreatedBy: &userID, CreatedAt: now},
			"j-proc":  {ID: "j-proc", Type: db.JobTypeSERVERDEPLOY, Status: db.JobStatusPROCESSING, Payload: []byte(`{}`), CreatedBy: &userID, CreatedAt: now},
			"j-done":  {ID: "j-done", Type: db.JobTypeSERVERDEPLOY, Status: db.JobStatusCOMPLETED, Payload: []byte(`{}`), CreatedAt: now},
			"msg-123": {ID: "j1", Type: db.JobTypeSERVERDEPLOY, Status: db.JobStatusPENDING, Payload: []byte(`{}`), CreatedAt: now},
		},
		listJobs: []db.Job{
			{ID: "j1", Type: db.JobTypeSERVERSTART, Status: db.JobStatusPENDING, Payload: []byte(`{}`), CreatedAt: now},
		},
		statusCounts: []db.JobStatusCountsRow{
			{Status: db.JobStatusCOMPLETED, Count: 4},
			{Status: db.JobStatusFAILED, Count: 1},
		},
		typeCounts: []db.JobTypeCountsRow{
			{Type: db.JobTypeSERVERSTART, Count: 5},
		},
		staleJobs: []db.Job{
			{ID: "s1", ResourceType: &resType, ResourceID: &srvOK},
			{ID: "s2", ResourceType: &resType, ResourceID: &srvProv},
			{ID: "s3", ResourceType: &resType, ResourceID: &srvErr},
			{ID: "s4", ResourceType: &resType, ResourceID: &srvGone},
			{ID: "s5", Progress: 100},
			{ID: "s6", Progress: 40},
		},
		serversByID: map[string]db.Server{
			srvOK:   {ID: srvOK, Status: db.ServerStatusRUNNING},
			srvProv: {ID: srvProv, Status: db.ServerStatusPROVISIONING},
			srvErr:  {ID: srvErr, Status: db.ServerStatusERROR},
		},
	}

	st := &store.Store{Queries: db.New(stub)}
	pub := &spyJobPub{}
	d := NewDispatcher(st, nil)
	d.SetPublisher(nil)
	d.SetPublisher(pub)

	ctx := context.Background()

	list, err := d.List(ctx, JobFilter{Type: []string{"server.start"}, Status: []string{"pending"}, Limit: 200})
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %+v err=%v", list, err)
	}
	if _, err := d.Get(ctx, "j1"); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if _, err := d.GetByMessageID(ctx, "msg-123", userID); err != nil {
		t.Fatalf("GetByMessageID: %v", err)
	}
	stats, err := d.Stats(ctx)
	if err != nil || stats["total"] != 5 || stats["completed"] != 4 {
		t.Fatalf("Stats: %+v err=%v", stats, err)
	}
	if _, err := d.Cleanup(ctx, 0); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := d.ClearTerminal(ctx); err != nil {
		t.Fatalf("ClearTerminal: %v", err)
	}
	if _, err := d.ClearTracking(ctx, true); err != nil {
		t.Fatalf("ClearTracking: %v", err)
	}

	recovered, err := d.RecoverStaleTracking(ctx, 0)
	if err != nil || recovered != 6 {
		t.Fatalf("RecoverStaleTracking = %d err=%v, want 6", recovered, err)
	}

	// CreateTrackingOnly (with and without MessageID) + CreateFromREST default tracking-only
	msgKey := "idem-1"
	if row, err := d.CreateTrackingOnly(ctx, db.JobTypeSERVERDEPLOY, map[string]any{"x": 1}, DispatchOptions{MessageID: &msgKey}); err != nil || row.ID == "" {
		t.Fatalf("CreateTrackingOnly idempotent: %+v err=%v", row, err)
	}
	if row, err := d.CreateFromREST(ctx, db.JobTypeSERVERDEPLOY, map[string]any{"stage": "init"}, DispatchOptions{}); err != nil || row.ID == "" {
		t.Fatalf("CreateFromREST known tracking: %+v err=%v", row, err)
	}
	if _, err := d.CreateFromREST(ctx, db.JobType("CUSTOM_ARBITRARY_TRACKING"), map[string]any{"stage": "init"}, DispatchOptions{}); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("CreateFromREST unknown tracking type err=%v, want ErrInvalidPayload", err)
	}
	if (DispatchOptions{}).ResourceIDOrEmpty() != "" || (DispatchOptions{ResourceID: &srvOK}).ResourceIDOrEmpty() != srvOK {
		t.Fatal("ResourceIDOrEmpty mismatch")
	}

	// Cancel pending, processing, terminal
	if wasProc, err := d.Cancel(ctx, "j1", &userID); err != nil || wasProc {
		t.Fatalf("Cancel pending: wasProc=%v err=%v", wasProc, err)
	}
	if wasProc, err := d.Cancel(ctx, "j-proc", &userID); err != nil || !wasProc {
		t.Fatalf("Cancel processing: wasProc=%v err=%v", wasProc, err)
	}
	if _, err := d.Cancel(ctx, "j-done", &userID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Cancel terminal should return ErrNoRows, got %v", err)
	}
	if err := d.CancelJob(ctx, "j-done", &userID); err != nil {
		t.Fatalf("CancelJob terminal should no-op, got %v", err)
	}

	// TrackingHooks + ErrorHandler + unwrapTypedNil
	hooks := TrackingHooks(st.Queries, pub, slog.Default())
	begin := hooks[0].(rivertype.HookWorkBegin)
	end := hooks[1].(rivertype.HookWorkEnd)

	// No trackingId -> no-op
	_ = begin.WorkBegin(ctx, &rivertype.JobRow{ID: 1, EncodedArgs: []byte(`{}`)})
	_ = end.WorkEnd(ctx, &rivertype.JobRow{ID: 1, EncodedArgs: []byte(`{}`)}, nil)

	jobRow := &rivertype.JobRow{ID: 42, Attempt: 1, MaxAttempts: 3, EncodedArgs: []byte(`{"trackingId":"j1"}`)}
	_ = begin.WorkBegin(ctx, jobRow)
	// Success
	_ = end.WorkEnd(ctx, jobRow, nil)
	// Cancelled
	_ = end.WorkEnd(ctx, jobRow, context.Canceled)
	// Retryable failure (attempt 1 < max 3)
	_ = end.WorkEnd(ctx, jobRow, errors.New("temporary timeout"))
	// Permanent failure (attempt 3 == max 3)
	jobRow.Attempt = 3
	_ = end.WorkEnd(ctx, jobRow, errors.New("fatal error"))

	var typedNil *common.ServiceError
	if unwrapTypedNil(typedNil) != nil {
		t.Fatal("unwrapTypedNil failed for typed nil *common.ServiceError")
	}

	eh := &ErrorHandler{Log: slog.Default()}
	eh.HandleError(ctx, jobRow, nil)
	eh.HandleError(ctx, jobRow, errors.New("timeout"))
	eh.HandlePanic(ctx, jobRow, "kaboom", "stack")
}

type fakeTemplateDomain struct{ called []string }

func (f *fakeTemplateDomain) SyncTemplate(context.Context, TemplateSyncArgs) error {
	f.called = append(f.called, "sync")
	return nil
}
func (f *fakeTemplateDomain) DeployTemplate(context.Context, TemplateDeployArgs) error {
	f.called = append(f.called, "deploy")
	return nil
}
func (f *fakeTemplateDomain) RolloutGroupTemplate(context.Context, GroupTemplateRolloutArgs) error {
	f.called = append(f.called, "rollout")
	return nil
}

type fakePluginDomain struct{ called bool }

func (f *fakePluginDomain) PrefetchPlugin(context.Context, PluginPrefetchArgs) error {
	f.called = true
	return nil
}

type fakeEmailSender struct{ called bool }

func (f *fakeEmailSender) SendEmail(context.Context, EmailRetryArgs) error {
	f.called = true
	return nil
}

type fakeUploader struct{ called bool }

func (f *fakeUploader) Upload(context.Context, servers.OffsiteUploadRequest) servers.OffsiteUploadResult {
	f.called = true
	key := "srv-1/snap-1"
	return servers.OffsiteUploadResult{Success: true, Status: "UPLOADED", Key: &key}
}

func TestWorkersExecution(t *testing.T) {
	applog.InitTest()
	stub := &jobStubDB{
		serversByID: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "lobby", NodeID: "n1", Software: db.ServerSoftwarePAPER, SnapshotOffsiteEnabled: true},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	ctx := context.Background()

	modules := &recordingModuleSyncer{}
	deps := ServerActionDeps{Queries: q, Nodes: mgr, Modules: modules, Pub: events.NopPublisher{}, Log: slog.Default()}
	startW := &ServerStartWorker{Deps: deps}
	stopW := &ServerStopWorker{Deps: deps}
	restartW := &ServerRestartWorker{Deps: deps}
	backupW := &ServerBackupWorker{Deps: deps}

	// Node offline -> error
	if err := startW.Work(ctx, &river.Job[ServerStartArgs]{Args: ServerStartArgs{ServerActionArgs: ServerActionArgs{ServerID: "srv-1"}}}); err == nil {
		t.Fatal("expected error when node offline")
	}
	if err := backupW.Work(ctx, &river.Job[ServerBackupArgs]{Args: ServerBackupArgs{ServerID: "srv-1"}}); err == nil {
		t.Fatal("expected backup error when node offline")
	}

	// Connect daemon returning success
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})

	if err := startW.Work(ctx, &river.Job[ServerStartArgs]{Args: ServerStartArgs{ServerActionArgs: ServerActionArgs{Tracked: Tracked{TrackingID: "t1"}, ServerID: "srv-1"}}}); err != nil {
		t.Fatalf("ServerStartWorker: %v", err)
	}
	if err := stopW.Work(ctx, &river.Job[ServerStopArgs]{Args: ServerStopArgs{ServerActionArgs: ServerActionArgs{Tracked: Tracked{TrackingID: "t1"}, ServerID: "srv-1"}}}); err != nil {
		t.Fatalf("ServerStopWorker: %v", err)
	}
	if err := restartW.Work(ctx, &river.Job[ServerRestartArgs]{Args: ServerRestartArgs{ServerActionArgs: ServerActionArgs{Tracked: Tracked{TrackingID: "t1"}, ServerID: "srv-1"}}}); err != nil {
		t.Fatalf("ServerRestartWorker: %v", err)
	}
	// One failed start, one start and one restart, but not the stop.
	if modules.calls != 3 {
		t.Fatalf("module syncs = %d, want 3", modules.calls)
	}
	if err := backupW.Work(ctx, &river.Job[ServerBackupArgs]{Args: ServerBackupArgs{Tracked: Tracked{TrackingID: "t1"}, ServerID: "srv-1", Compress: true}}); err != nil {
		t.Fatalf("ServerBackupWorker: %v", err)
	}

	// Cleanup & log retention workers
	scw := &SystemCleanupWorker{Queries: q, Pub: events.NopPublisher{}, Log: slog.Default()}
	if err := scw.Work(ctx, &river.Job[SystemCleanupArgs]{Args: SystemCleanupArgs{Tracked: Tracked{TrackingID: "t1"}, OlderThanDays: 14}}); err != nil {
		t.Fatalf("SystemCleanupWorker: %v", err)
	}
	lrw := &LogRetentionCleanupWorker{Queries: q, Log: slog.Default()}
	if err := lrw.Work(ctx, &river.Job[LogRetentionCleanupArgs]{Args: LogRetentionCleanupArgs{OlderThanDays: 7}}); err != nil {
		t.Fatalf("LogRetentionCleanupWorker: %v", err)
	}

	// Offsite upload worker (disabled offsite on server -> no-op success; missing server -> error)
	stub.serversByID["srv-off"] = db.Server{ID: "srv-off", SnapshotOffsiteEnabled: false}
	up := &fakeUploader{}
	ow := &OffsiteBackupUploadWorker{Queries: q, Uploader: up, Log: slog.Default()}
	if err := ow.Work(ctx, &river.Job[OffsiteBackupUploadArgs]{Args: OffsiteBackupUploadArgs{ServerID: "srv-off", SnapshotID: "snap-1"}}); err != nil {
		t.Fatalf("OffsiteBackupUploadWorker disabled: %v", err)
	}
	if err := ow.Work(ctx, &river.Job[OffsiteBackupUploadArgs]{Args: OffsiteBackupUploadArgs{ServerID: "missing", SnapshotID: "snap-1"}}); err == nil {
		t.Fatal("expected missing server error")
	}

	// Shell workers: nil domain errors + happy path delegation
	if err := (&TemplateSyncWorker{}).Work(ctx, &river.Job[TemplateSyncArgs]{}); err == nil {
		t.Fatal("expected nil domain error")
	}
	if err := (&TemplateDeployWorker{}).Work(ctx, &river.Job[TemplateDeployArgs]{}); err == nil {
		t.Fatal("expected nil domain error")
	}
	if err := (&GroupTemplateRolloutWorker{}).Work(ctx, &river.Job[GroupTemplateRolloutArgs]{}); err == nil {
		t.Fatal("expected nil domain error")
	}
	if err := (&PluginPrefetchWorker{}).Work(ctx, &river.Job[PluginPrefetchArgs]{}); err == nil {
		t.Fatal("expected nil domain error")
	}
	if err := (&EmailRetryWorker{}).Work(ctx, &river.Job[EmailRetryArgs]{}); err == nil {
		t.Fatal("expected nil sender error")
	}

	td := &fakeTemplateDomain{}
	pd := &fakePluginDomain{}
	es := &fakeEmailSender{}
	_ = (&TemplateSyncWorker{Domain: td}).Work(ctx, &river.Job[TemplateSyncArgs]{})
	_ = (&TemplateDeployWorker{Domain: td}).Work(ctx, &river.Job[TemplateDeployArgs]{})
	_ = (&GroupTemplateRolloutWorker{Domain: td}).Work(ctx, &river.Job[GroupTemplateRolloutArgs]{JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 3}})
	_ = (&PluginPrefetchWorker{Domain: pd}).Work(ctx, &river.Job[PluginPrefetchArgs]{})
	_ = (&EmailRetryWorker{Sender: es}).Work(ctx, &river.Job[EmailRetryArgs]{})
	if len(td.called) != 3 || !pd.called || !es.called {
		t.Fatalf("shell workers did not delegate: td=%v pd=%v es=%v", td.called, pd.called, es.called)
	}
}

type recordingModuleSyncer struct{ calls int }

func (r *recordingModuleSyncer) SyncBeforeStart(context.Context, string) error {
	r.calls++
	return errors.New("sync failed")
}
