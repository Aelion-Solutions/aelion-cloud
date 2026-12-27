package loops

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/encoding/protojson"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type sliceRows[T any] struct {
	items []T
	idx   int
}

func (r *sliceRows[T]) Close()                                       {}
func (r *sliceRows[T]) Err() error                                   { return nil }
func (r *sliceRows[T]) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *sliceRows[T]) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *sliceRows[T]) Values() ([]any, error)                       { return nil, nil }
func (r *sliceRows[T]) RawValues() [][]byte                          { return nil }
func (r *sliceRows[T]) Conn() *pgx.Conn                              { return nil }
func (r *sliceRows[T]) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *sliceRows[T]) Scan(dest ...any) error {
	item := r.items[r.idx-1]
	rv := reflect.ValueOf(item)
	if rv.Kind() == reflect.Struct {
		for i := 0; i < rv.NumField() && i < len(dest); i++ {
			reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
		}
		return nil
	}
	if len(dest) > 0 {
		reflect.ValueOf(dest[0]).Elem().Set(rv)
	}
	return nil
}

type structRow[T any] struct {
	item T
	err  error
}

func (r structRow[T]) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	rv := reflect.ValueOf(r.item)
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type loopsStubDB struct {
	mu           sync.Mutex
	scheduleRows []db.ListServersWithSnapshotScheduleEnabledRow
	scheduleErr  error
	staleJobs    []db.Job
	staleJobsErr error
	serversByID  map[string]db.Server
	serverErr    map[string]error
	offlineNodes []string
	offlineErr   error
	nodeServers  map[string][]string
	templateIDs  []string

	scalerTicked chan struct{}
	execErrBySQL map[string]error
	execCalls    []string
}

func (d *loopsStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execCalls = append(d.execCalls, sql)
	for substr, err := range d.execErrBySQL {
		if strings.Contains(sql, substr) {
			return pgconn.CommandTag{}, err
		}
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *loopsStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "snapshot_schedule_enabled"):
		if d.scheduleErr != nil {
			return nil, d.scheduleErr
		}
		return &sliceRows[db.ListServersWithSnapshotScheduleEnabledRow]{items: d.scheduleRows}, nil
	case strings.Contains(sql, "river_job_id IS NULL"):
		if d.staleJobsErr != nil {
			return nil, d.staleJobsErr
		}
		return &sliceRows[db.Job]{items: d.staleJobs}, nil
	case strings.Contains(sql, "SELECT DISTINCT node_id"):
		if d.offlineErr != nil {
			return nil, d.offlineErr
		}
		return &sliceRows[string]{items: d.offlineNodes}, nil
	case strings.Contains(sql, "management_type = 'GROUP'"):
		nodeID, _ := args[0].(string)
		return &sliceRows[string]{items: d.nodeServers[nodeID]}, nil
	case strings.Contains(sql, "SELECT id FROM templates"):
		return &sliceRows[string]{items: d.templateIDs}, nil
	case strings.Contains(sql, "FROM server_groups"):
		if d.scalerTicked != nil {
			select {
			case d.scalerTicked <- struct{}{}:
			default:
			}
		}
		return &sliceRows[db.ListServerGroupsForScalerRow]{}, nil
	default:
		return &sliceRows[string]{}, nil
	}
}

func (d *loopsStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	if strings.Contains(sql, "FROM servers WHERE id") && len(args) > 0 {
		id, _ := args[0].(string)
		if err, ok := d.serverErr[id]; ok {
			return structRow[db.Server]{err: err}
		}
		if srv, ok := d.serversByID[id]; ok {
			return structRow[db.Server]{item: srv}
		}
	}
	return structRow[db.Server]{err: pgx.ErrNoRows}
}

func (d *loopsStubDB) hasExec(substr string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, s := range d.execCalls {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}

type fakeUploader struct {
	mu    sync.Mutex
	calls []servers.OffsiteUploadRequest
	res   servers.OffsiteUploadResult
}

func (u *fakeUploader) Upload(_ context.Context, req servers.OffsiteUploadRequest) servers.OffsiteUploadResult {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.calls = append(u.calls, req)
	return u.res
}

func TestStartAndRecoverPanic(t *testing.T) {
	applog.InitTest()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var count atomic.Int32
	reachedTwo := make(chan struct{}, 1)
	Start(ctx, 5*time.Millisecond, func(context.Context) {
		if count.Add(1) == 2 {
			select {
			case reachedTwo <- struct{}{}:
			default:
			}
		}
	})

	select {
	case <-reachedTwo:
		cancel()
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatalf("expected immediate + ticked execution, got count=%d", count.Load())
	}

	// recoverPanic swallows panic and does nothing when no panic occurred.
	func() {
		defer recoverPanic(applog.With("test"), "noop-loop")
	}()
	func() {
		defer recoverPanic(applog.With("test"), "panicking-loop")
		panic("boom")
	}()
}

func TestDecodeJSONObjectAndDueBoundary(t *testing.T) {
	t.Parallel()

	if len(decodeJSONObject(nil)) != 0 {
		t.Fatal("expected empty map for nil")
	}
	if len(decodeJSONObject(json.RawMessage(`{invalid`))) != 0 {
		t.Fatal("expected empty map for invalid json")
	}
	obj := decodeJSONObject(json.RawMessage(`{"id":"snap-1"}`))
	if obj["id"] != "snap-1" {
		t.Fatalf("unexpected decoded map: %+v", obj)
	}

	now := time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)
	if !snapshotScheduleDue(now, now.Add(-60*time.Minute), 60) {
		t.Fatal("exact boundary should be due")
	}
}

func TestBackupSchedulerTickAndRunScheduledSnapshot(t *testing.T) {
	applog.InitTest()

	t.Run("tick query error is handled", func(t *testing.T) {
		stub := &loopsStubDB{scheduleErr: errors.New("db down")}
		reg := sessionregistry.New()
		mgr := nodes.NewManager(reg, db.New(stub), nil, time.Second)
		sched := NewBackupScheduler(db.New(stub), mgr, nil)
		sched.tick(context.Background())
	})

	t.Run("tick filters intervals and executes due snapshots", func(t *testing.T) {
		now := time.Now().UTC()
		recent := now.Add(-10 * time.Minute)
		stale := now.Add(-2 * time.Hour)
		zeroMin := int32(0)
		sixtyMin := int32(60)
		target := "s3"

		stub := &loopsStubDB{
			scheduleRows: []db.ListServersWithSnapshotScheduleEnabledRow{
				{ID: "srv-nil-interval", Name: "NilInt", NodeID: "node-1"},
				{ID: "srv-zero-interval", Name: "ZeroInt", NodeID: "node-1", SnapshotScheduleIntervalMinutes: &zeroMin},
				{ID: "srv-not-due", Name: "NotDue", NodeID: "node-1", SnapshotScheduleIntervalMinutes: &sixtyMin, SnapshotScheduleLastRunAt: &recent},
				{ID: "srv-offline", Name: "Offline", NodeID: "node-missing", SnapshotScheduleIntervalMinutes: &sixtyMin},
				{ID: "srv-daemon-fail", Name: "DaemonFail", NodeID: "node-1", SnapshotScheduleIntervalMinutes: &sixtyMin},
				{ID: "srv-no-id", Name: "NoID", NodeID: "node-1", SnapshotScheduleIntervalMinutes: &sixtyMin},
				{
					ID:                              "srv-ok",
					Name:                            "Survival",
					NodeID:                          "node-1",
					SnapshotScheduleIntervalMinutes: &sixtyMin,
					SnapshotScheduleLastRunAt:       &stale,
					SnapshotScheduleIncludeWorlds:   true,
					SnapshotOffsiteEnabled:          true,
					SnapshotOffsiteTarget:           &target,
					SnapshotOffsiteConfig:           []byte(`{"bucket":"b1"}`),
				},
			},
		}

		reg := sessionregistry.New()
		reg.Register("node-1", func(ev *services.ControlEvent) error {
			cid := ev.GetCorrelationId()
			req := ev.GetCreateSnapshot()
			var resp *services.ControlResponse
			switch req.GetServerId() {
			case "srv-daemon-fail":
				resp = sessionregistry.NewControlResponse(cid, false, "disk full", nil)
			case "srv-no-id":
				resp = sessionregistry.NewControlResponse(cid, true, "", map[string]any{"size": 10})
			default:
				resp = sessionregistry.NewControlResponse(cid, true, "", map[string]any{
					"id":         "snap-42",
					"size":       4096,
					"path":       "/backups/snap-42.tar.gz",
					"serverName": "Survival-Override",
					"compressed": true,
					"timestamp":  now.Format(time.RFC3339),
				})
			}
			go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
				Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
			})
			return nil
		}, func() {})

		key := "s3/snap-42.tar.gz"
		uploader := &fakeUploader{
			res: servers.OffsiteUploadResult{Success: true, Status: "UPLOADED", Key: &key},
		}
		mgr := nodes.NewManager(reg, db.New(stub), nil, 2*time.Second)
		sched := NewBackupScheduler(db.New(stub), mgr, uploader)

		// Pre-mark an already active run to verify deduplication.
		sched.activeRuns["srv-active"] = true
		sched.runScheduledSnapshot(context.Background(), db.ListServersWithSnapshotScheduleEnabledRow{ID: "srv-active", NodeID: "node-1"})
		delete(sched.activeRuns, "srv-active")

		sched.tick(context.Background())

		if !stub.hasExec("snapshot_schedule_last_run_at") {
			t.Fatal("expected SetSnapshotScheduleLastRunAt exec")
		}
		if !stub.hasExec("INSERT INTO server_snapshots") {
			t.Fatal("expected UpsertServerSnapshot exec")
		}
		if !stub.hasExec("offsite_status") {
			t.Fatal("expected SetSnapshotOffsiteStatus exec")
		}
		if len(uploader.calls) != 1 || uploader.calls[0].SnapshotID != "snap-42" {
			t.Fatalf("expected 1 offsite upload for snap-42, got %+v", uploader.calls)
		}

		// Also cover error paths on DB writes during runScheduledSnapshot.
		stub.execErrBySQL = map[string]error{
			"snapshot_schedule_last_run_at": errors.New("last-run fail"),
			"INSERT INTO server_snapshots":  errors.New("upsert fail"),
		}
		sched.runScheduledSnapshot(context.Background(), stub.scheduleRows[6])

		stub.execErrBySQL = map[string]error{
			"offsite_status": errors.New("offsite db fail"),
		}
		sched.runScheduledSnapshot(context.Background(), stub.scheduleRows[6])

		// StartLoop launches and cleanly cancels.
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		sched.StartLoop(ctx)
	})
}

func TestReconciliationTickAndStartLoop(t *testing.T) {
	applog.InitTest()

	t.Run("skips offline ephemeral purge during startup reconnect grace period", func(t *testing.T) {
		stub := &loopsStubDB{
			offlineNodes: []string{"offline-node"},
			nodeServers:  map[string][]string{"offline-node": {"live-srv"}},
		}
		q := db.New(stub)
		reg := sessionregistry.New()
		mgr := nodes.NewManager(reg, q, nil, time.Second)
		st := &store.Store{Queries: q}
		srvSvc := servers.NewService(st, mgr, nil, nil, nil, nil)
		grpSvc := groups.NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, nil, nil)
		grpLife := groups.NewNodeLifecycle(grpSvc)

		now := time.Now()
		rec := NewReconciliation(mgr, nil, grpSvc, grpLife)
		rec.startedAt = now
		rec.now = func() time.Time { return now.Add(10 * time.Second) }
		rec.tick(context.Background())
		if stub.hasExec("DELETE") {
			t.Fatal("reconciliation must not purge offline ephemeral servers during startup grace")
		}
	})

	t.Run("group purge error and partial failures after startup grace", func(t *testing.T) {
		stub := &loopsStubDB{offlineErr: errors.New("offline query failed")}
		q := db.New(stub)
		reg := sessionregistry.New()
		mgr := nodes.NewManager(reg, q, nil, time.Second)
		st := &store.Store{Queries: q}
		srvSvc := servers.NewService(st, mgr, nil, nil, nil, nil)
		grpSvc := groups.NewService(q, mgr, srvSvc, nil, nil, nil, nil, nil, nil, nil)
		grpLife := groups.NewNodeLifecycle(grpSvc)

		rec := NewReconciliation(mgr, nil, grpSvc, grpLife)
		rec.SetStartupGrace(0)
		rec.tick(context.Background())

		// Now return an offline node with an ephemeral server whose Delete fails (not found).
		stub.offlineErr = nil
		stub.offlineNodes = []string{"offline-node"}
		stub.nodeServers = map[string][]string{"offline-node": {"missing-srv"}}
		rec.tick(context.Background())
	})

	t.Run("reconciles templates on fresh connected nodes and skips stale ones", func(t *testing.T) {
		stub := &loopsStubDB{templateIDs: []string{"tpl-keep"}}
		q := db.New(stub)
		reg := sessionregistry.New()

		var deletedTemplates []string
		var mu sync.Mutex

		registerNode := func(nodeID string) {
			reg.Register(nodeID, func(ev *services.ControlEvent) error {
				cid := ev.GetCorrelationId()
				var resp *services.ControlResponse
				switch ev.GetEvent().(type) {
				case *services.ControlEvent_ListTemplates:
					raw, _ := protojson.Marshal(&types.ListTemplatesResponse{
						Templates: []*types.CachedTemplateEntry{
							{TemplateId: "tpl-keep"},
							{TemplateId: "tpl-orphan"},
						},
					})
					resp = &services.ControlResponse{CorrelationId: cid, Success: true, PayloadJson: raw}
				case *services.ControlEvent_DeleteTemplate:
					mu.Lock()
					deletedTemplates = append(deletedTemplates, nodeID+":"+ev.GetDeleteTemplate().GetId())
					mu.Unlock()
					resp = sessionregistry.NewControlResponse(cid, true, "", nil)
				default:
					resp = sessionregistry.NewControlResponse(cid, true, "", nil)
				}
				go reg.HandleDaemonEvent(nodeID, &services.DaemonEvent{
					Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
				})
				return nil
			}, func() {})
		}

		registerNode("node-fresh")
		registerNode("node-untracked")

		mgr := nodes.NewManager(reg, q, nil, 2*time.Second)
		mgr.RegisterNode("node-fresh")

		tplSvc := templates.NewService(q, mgr, t.TempDir())
		rec := NewReconciliation(mgr, tplSvc, nil, nil)
		rec.tick(context.Background())

		mu.Lock()
		defer mu.Unlock()
		if len(deletedTemplates) != 1 || deletedTemplates[0] != "node-fresh:tpl-orphan" {
			t.Fatalf("expected only node-fresh orphan deleted, got %v", deletedTemplates)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		rec.StartLoop(ctx)
	})
}

func TestGroupScalerLoop(t *testing.T) {
	applog.InitTest()
	ticked := make(chan struct{}, 1)
	stub := &loopsStubDB{scalerTicked: ticked}
	q := db.New(stub)
	grpSvc := groups.NewService(q, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	gs := NewGroupScaler(grpSvc)
	if gs.Scaler() == nil {
		t.Fatal("expected non-nil scaler")
	}

	ctx, cancel := context.WithCancel(context.Background())
	gs.StartLoop(ctx)
	select {
	case <-ticked:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("timed out waiting for initial group scaler evaluation")
	}
	cancel()
}

func TestTrackingRecoveryAllBranches(t *testing.T) {
	applog.InitTest()

	trDefault := NewTrackingRecovery(db.New(&loopsStubDB{}), 0)
	if trDefault.staleMinutes != DefaultStaleTrackingMinutes {
		t.Fatalf("expected default staleMinutes=%d, got %d", DefaultStaleTrackingMinutes, trDefault.staleMinutes)
	}

	strPtr := func(s string) *string { return &s }

	stub := &loopsStubDB{
		serversByID: map[string]db.Server{
			"srv-prov": {ID: "srv-prov", Status: db.ServerStatusPROVISIONING},
			"srv-err":  {ID: "srv-err", Status: db.ServerStatusERROR},
			"srv-run":  {ID: "srv-run", Status: db.ServerStatusRUNNING},
		},
		serverErr: map[string]error{
			"srv-missing": pgx.ErrNoRows,
			"srv-dberr":   errors.New("connection reset"),
		},
	}
	tr := NewTrackingRecovery(db.New(stub), 10)

	// Query error in tick.
	stub.staleJobsErr = errors.New("query failed")
	tr.tick(context.Background())

	// Empty stale jobs in tick.
	stub.staleJobsErr = nil
	stub.staleJobs = nil
	tr.tick(context.Background())

	// Full batch covering all resolve branches.
	stub.staleJobs = []db.Job{
		{ID: "j-missing", ResourceType: strPtr("server"), ResourceID: strPtr("srv-missing")},
		{ID: "j-dberr", ResourceType: strPtr("server"), ResourceID: strPtr("srv-dberr")},
		{ID: "j-prov", ResourceType: strPtr("server"), ResourceID: strPtr("srv-prov")},
		{ID: "j-err", ResourceType: strPtr("server"), ResourceID: strPtr("srv-err")},
		{ID: "j-run", ResourceType: strPtr("server"), ResourceID: strPtr("srv-run")},
		{ID: "j-done-100", Progress: 100},
		{ID: "j-stuck-50", Progress: 50},
	}
	tr.tick(context.Background())

	if !stub.hasExec("CompleteJobRow") {
		t.Fatal("expected CompleteJobRow exec")
	}
	if !stub.hasExec("FailJobRowPermanently") {
		t.Fatal("expected FailJobRowPermanently exec")
	}

	// Direct ResolveStaleJob with DB exec failures on complete and fail.
	stub.execErrBySQL = map[string]error{
		"COMPLETED": errors.New("complete failed"),
		"FAILED":    errors.New("fail update failed"),
	}
	if tr.ResolveStaleJob(context.Background(), db.Job{ID: "j-c-err", Progress: 100}) {
		t.Fatal("expected false when CompleteJobRow fails")
	}
	if tr.ResolveStaleJob(context.Background(), db.Job{ID: "j-f-err", Progress: 20}) {
		t.Fatal("expected false when FailJobRowPermanently fails")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tr.StartLoop(ctx)
}

func TestConsoleLogPrunerLoop(t *testing.T) {
	applog.InitTest()
	stub := &loopsStubDB{}
	q := db.New(stub)
	conSvc := console.New(q)
	pruner := NewConsoleLogPruner(conSvc, 0, 0)
	pruner.SetRefreshTokenPruner(q, 0)
	pruner.tick(context.Background())
	if !stub.hasExec("DELETE FROM console_logs") {
		t.Fatal("expected DeleteConsoleLogsBefore exec")
	}
	if !stub.hasExec("DELETE FROM refresh_tokens") {
		t.Fatal("expected DeleteExpiredOrRevokedRefreshTokensBefore exec")
	}

	stub.execErrBySQL = map[string]error{
		"DELETE FROM console_logs":   errors.New("prune err"),
		"DELETE FROM refresh_tokens": errors.New("token prune err"),
	}
	pruner.tick(context.Background())

	var nilPruner *ConsoleLogPruner
	nilPruner.SetRefreshTokenPruner(q, 0)
	nilPruner.StartLoop(context.Background())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pruner.StartLoop(ctx)
}
