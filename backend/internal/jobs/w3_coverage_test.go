package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type w3JobPgResult struct {
	fields []pgproto3.FieldDescription
	rows   [][][]byte
	tag    string
	errMsg string
}

func w3JobStructToPgResult(v any) w3JobPgResult {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	rt := rv.Type()
	fields := make([]pgproto3.FieldDescription, rt.NumField())
	row := make([][]byte, rt.NumField())
	timeType := reflect.TypeOf(time.Time{})

	for i := 0; i < rt.NumField(); i++ {
		f := rv.Field(i)
		ft := rt.Field(i).Type
		oid := uint32(25)
		var val []byte
		isPtr := ft.Kind() == reflect.Ptr
		elemType := ft
		if isPtr {
			elemType = ft.Elem()
		}
		switch {
		case elemType == timeType:
			oid = 1184
		case elemType.Kind() == reflect.Bool:
			oid = 16
		case elemType.Kind() == reflect.Int32:
			oid = 23
		case elemType.Kind() == reflect.Int64:
			oid = 20
		}
		if !isPtr || !f.IsNil() {
			fv := f
			if isPtr {
				fv = f.Elem()
			}
			switch {
			case elemType == timeType:
				t := fv.Interface().(time.Time)
				if t.IsZero() {
					t = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				}
				val = []byte(t.UTC().Format("2006-01-02 15:04:05.999999Z07:00"))
			case elemType.Kind() == reflect.Bool:
				if fv.Bool() {
					val = []byte("t")
				} else {
					val = []byte("f")
				}
			case elemType.Kind() == reflect.Int32 || elemType.Kind() == reflect.Int64:
				val = []byte(strconv.FormatInt(fv.Int(), 10))
			case elemType.Kind() == reflect.Slice && elemType.Elem().Kind() == reflect.Uint8:
				val = fv.Bytes()
			default:
				val = []byte(fmt.Sprint(fv.Interface()))
			}
		}
		fields[i] = pgproto3.FieldDescription{
			Name:        []byte(strings.ToLower(rt.Field(i).Name)),
			DataTypeOID: oid,
			Format:      0,
		}
		row[i] = val
	}
	return w3JobPgResult{fields: fields, rows: [][][]byte{row}, tag: "SELECT 1"}
}

func w3RiverJobPgResult(id int64, state string, withUniqueSkipped bool) w3JobPgResult {
	ts := []byte("2026-01-01 00:00:00Z")
	fields := []pgproto3.FieldDescription{
		{Name: []byte("id"), DataTypeOID: 20},
		{Name: []byte("args"), DataTypeOID: 25},
		{Name: []byte("attempt"), DataTypeOID: 21},
		{Name: []byte("attempted_at"), DataTypeOID: 1184},
		{Name: []byte("attempted_by"), DataTypeOID: 1009},
		{Name: []byte("created_at"), DataTypeOID: 1184},
		{Name: []byte("errors"), DataTypeOID: 3807},
		{Name: []byte("finalized_at"), DataTypeOID: 1184},
		{Name: []byte("kind"), DataTypeOID: 25},
		{Name: []byte("max_attempts"), DataTypeOID: 21},
		{Name: []byte("metadata"), DataTypeOID: 25},
		{Name: []byte("priority"), DataTypeOID: 21},
		{Name: []byte("queue"), DataTypeOID: 25},
		{Name: []byte("state"), DataTypeOID: 25},
		{Name: []byte("scheduled_at"), DataTypeOID: 1184},
		{Name: []byte("tags"), DataTypeOID: 1009},
		{Name: []byte("unique_key"), DataTypeOID: 17},
		{Name: []byte("unique_states"), DataTypeOID: 1560},
	}
	row := [][]byte{
		[]byte(strconv.FormatInt(id, 10)),
		[]byte(`{}`),
		[]byte("0"),
		nil,
		[]byte("{}"),
		ts,
		[]byte("{}"),
		nil,
		[]byte("server.start"),
		[]byte("3"),
		[]byte(`{}`),
		[]byte("2"),
		[]byte("default"),
		[]byte(state),
		ts,
		[]byte("{}"),
		nil,
		nil,
	}
	if withUniqueSkipped {
		fields = append(fields, pgproto3.FieldDescription{Name: []byte("unique_skipped_as_duplicate"), DataTypeOID: 16})
		row = append(row, []byte("f"))
	}
	return w3JobPgResult{fields: fields, rows: [][][]byte{row}, tag: "INSERT 0 1"}
}

func startW3JobsFakePgPool(t *testing.T, handler func(sql string) w3JobPgResult) *pgxpool.Pool {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				b := pgproto3.NewBackend(c, c)
				for {
					msg, err := b.ReceiveStartupMessage()
					if err != nil {
						return
					}
					if _, ok := msg.(*pgproto3.SSLRequest); ok {
						_, _ = c.Write([]byte{'N'})
						continue
					}
					break
				}
				b.Send(&pgproto3.AuthenticationOk{})
				b.Send(&pgproto3.ParameterStatus{Name: "server_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
				b.Send(&pgproto3.ParameterStatus{Name: "DateStyle", Value: "ISO, MDY"})
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if err := b.Flush(); err != nil {
					return
				}
				txStatus := byte('I')
				for {
					msg, err := b.Receive()
					if err != nil {
						return
					}
					switch m := msg.(type) {
					case *pgproto3.Terminate:
						return
					case *pgproto3.Query:
						upper := strings.ToUpper(strings.TrimSpace(m.String))
						switch {
						case strings.HasPrefix(upper, "BEGIN"):
							txStatus = 'T'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("BEGIN")})
						case strings.HasPrefix(upper, "COMMIT"):
							txStatus = 'I'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("COMMIT")})
						case strings.HasPrefix(upper, "ROLLBACK"):
							txStatus = 'I'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("ROLLBACK")})
						default:
							res := handler(m.String)
							if res.errMsg != "" {
								b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "P0001", Message: res.errMsg})
							} else {
								if len(res.fields) > 0 {
									b.Send(&pgproto3.RowDescription{Fields: res.fields})
									for _, r := range res.rows {
										b.Send(&pgproto3.DataRow{Values: r})
									}
								}
								tag := res.tag
								if tag == "" {
									tag = "OK"
								}
								b.Send(&pgproto3.CommandComplete{CommandTag: []byte(tag)})
							}
						}
						b.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
						if err := b.Flush(); err != nil {
							return
						}
					}
				}
			}(conn)
		}
	}()

	cfg, err := pgxpool.ParseConfig("postgres://test@" + ln.Addr().String() + "/test?sslmode=disable")
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_ = ln.Close()
		<-done
	})
	return pool
}

type w3JobStubDB struct {
	jobStubDB
	errBySQL map[string]error
}

func (d *w3JobStubDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			return err
		}
	}
	return nil
}

func (d *w3JobStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := d.matchErr(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	return d.jobStubDB.Exec(ctx, sql, args...)
}

func (d *w3JobStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := d.matchErr(sql); err != nil {
		return nil, err
	}
	return d.jobStubDB.Query(ctx, sql, args...)
}

func (d *w3JobStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := d.matchErr(sql); err != nil {
		return jobStubRow{scan: func(...any) error { return err }}
	}
	if strings.Contains(sql, "GetTemplateForApplyByID") {
		return jobStubRow{scan: func(dest ...any) error {
			*dest[0].(*string) = "tpl-1"
			*dest[1].(*string) = "Default"
			*dest[2].(*[]byte) = []byte("[]")
			return nil
		}}
	}
	return d.jobStubDB.QueryRow(ctx, sql, args...)
}

func TestW3JobsClientEnqueueCreateFromRESTAndCancel(t *testing.T) {
	applog.InitTest()

	var mu sync.Mutex
	var nextRiverID int64 = 100
	replayExistingID := ""
	failCreateJob := false
	failInsertRiver := false
	failSetRiverID := false
	cancelRiverState := "cancelled"
	failCancelRiver := false

	pool := startW3JobsFakePgPool(t, func(sql string) w3JobPgResult {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.Contains(sql, "CreateJobIdempotent"):
			if failCreateJob {
				return w3JobPgResult{errMsg: "create job failed"}
			}
			id := "job-created"
			if replayExistingID != "" {
				id = replayExistingID
			}
			return w3JobStructToPgResult(db.Job{
				ID: id, Type: db.JobTypeSERVERSTART, Status: db.JobStatusPENDING,
				Payload: []byte(`{}`), MaxAttempts: 3, CreatedAt: time.Now(),
			})
		case strings.Contains(sql, "river_job") && strings.Contains(sql, "INSERT"):
			if failInsertRiver {
				return w3JobPgResult{errMsg: "river insert failed"}
			}
			nextRiverID++
			return w3RiverJobPgResult(nextRiverID, "available", strings.Contains(sql, "unique_skipped_as_duplicate"))
		case strings.Contains(sql, "SetJobRiverID"):
			if failSetRiverID {
				return w3JobPgResult{errMsg: "set river id failed"}
			}
			return w3JobPgResult{tag: "UPDATE 1"}
		case strings.Contains(sql, "river_job") && strings.Contains(sql, "locked_job"):
			if failCancelRiver {
				return w3JobPgResult{errMsg: "river cancel failed"}
			}
			return w3RiverJobPgResult(77, cancelRiverState, false)
		default:
			return w3JobPgResult{tag: "OK"}
		}
	})

	workers := RegisterWorkers(WorkerDeps{Log: slog.Default()})
	rc, err := NewClient(pool, workers, nil, &ErrorHandler{Log: slog.Default()})
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	// MigrateRiver exercises migration setup against the stub pool without real Postgres DDL.
	_ = MigrateRiver(context.Background(), pool)

	stub := &w3JobStubDB{
		jobStubDB: jobStubDB{
			jobsByID: map[string]db.Job{},
		},
	}
	st := &store.Store{Pool: pool, Queries: db.New(stub)}
	d := NewDispatcher(st, rc)
	d.SetPublisher(nil)
	pub := &spyJobPub{}
	d.SetPublisher(pub)

	ctx := context.Background()
	resID := "srv-1"
	msgID := "idem-1"
	createdBy := "usr-1"

	// Exercise Enqueue with ScheduledAt + happy path.
	row, err := Enqueue(ctx, d, db.JobTypeSERVERSTART, ServerStartArgs{
		ServerActionArgs: ServerActionArgs{ServerID: resID},
	}, DispatchOptions{
		Priority:    5,
		ResourceID:  &resID,
		CreatedBy:   &createdBy,
		ScheduledAt: time.Now().Add(time.Minute),
	})
	if err != nil || row.RiverJobID == nil || *row.RiverJobID <= 100 {
		t.Fatalf("Enqueue happy path failed: row=%+v err=%v", row, err)
	}

	// Exercise idempotency replay path (row.ID != trackingID -> rolls back, skips river insert).
	mu.Lock()
	replayExistingID = "existing-job-id"
	mu.Unlock()
	replayed, err := Enqueue(ctx, d, db.JobTypeSERVERSTART, ServerStartArgs{}, DispatchOptions{
		MessageID: &msgID,
	})
	if err != nil || replayed.ID != "existing-job-id" {
		t.Fatalf("Enqueue replay failed: %+v err=%v", replayed, err)
	}
	mu.Lock()
	replayExistingID = ""
	mu.Unlock()

	// Enqueue error paths: CreateJobIdempotent fail, river InsertTx fail, SetJobRiverID fail.
	mu.Lock()
	failCreateJob = true
	mu.Unlock()
	if _, err := Enqueue(ctx, d, db.JobTypeSERVERSTART, ServerStartArgs{}, DispatchOptions{}); err == nil {
		t.Fatal("expected CreateJobIdempotent error")
	}
	mu.Lock()
	failCreateJob = false
	failInsertRiver = true
	mu.Unlock()
	if _, err := Enqueue(ctx, d, db.JobTypeSERVERSTART, ServerStartArgs{}, DispatchOptions{}); err == nil {
		t.Fatal("expected river InsertTx error")
	}
	mu.Lock()
	failInsertRiver = false
	failSetRiverID = true
	mu.Unlock()
	if _, err := Enqueue(ctx, d, db.JobTypeSERVERSTART, ServerStartArgs{}, DispatchOptions{}); err == nil {
		t.Fatal("expected SetJobRiverID error")
	}
	mu.Lock()
	failSetRiverID = false
	mu.Unlock()

	// Exercise EVERY executable CreateFromREST switch branch!
	restTypes := []struct {
		jt      db.JobType
		payload map[string]any
	}{
		{db.JobTypeSERVERSTART, map[string]any{}},
		{db.JobTypeSERVERSTOP, map[string]any{}},
		{db.JobTypeSERVERRESTART, map[string]any{}},
		{db.JobTypeSERVERBACKUP, map[string]any{}},
		{db.JobTypeSYSTEMCLEANUP, map[string]any{}},
		{db.JobTypeTEMPLATESYNC, map[string]any{}},
		{db.JobTypeTEMPLATEDEPLOY, map[string]any{"templateId": "tpl-1"}},
		{db.JobTypeGROUPTEMPLATEROLLOUT, map[string]any{}},
		{db.JobTypePLUGINPREFETCH, map[string]any{}},
		{db.JobTypeOFFSITEBACKUPUPLOAD, map[string]any{}},
		{db.JobTypeLOGRETENTIONCLEANUP, map[string]any{}},
		{db.JobTypeEMAILRETRY, map[string]any{}},
		{db.JobTypeSERVERDEPLOY, map[string]any{}},
	}
	for _, tc := range restTypes {
		if _, err := d.CreateFromREST(ctx, tc.jt, tc.payload, DispatchOptions{ResourceID: &resID}); err != nil {
			t.Fatalf("CreateFromREST(%s) failed: %v", tc.jt, err)
		}
	}
	if _, err := d.CreateFromREST(ctx, db.JobType("UNKNOWN_CUSTOM_TYPE"), map[string]any{}, DispatchOptions{ResourceID: &resID}); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("CreateFromREST(UNKNOWN_CUSTOM_TYPE) = %v, want ErrInvalidPayload", err)
	}

	// CreateFromREST invalid payload unmarshal errors for each JSON-unmarshaled type.
	badPayloads := []struct {
		jt      db.JobType
		payload map[string]any
	}{
		{db.JobTypeSERVERBACKUP, map[string]any{"compress": "not-a-bool"}},
		{db.JobTypeTEMPLATESYNC, map[string]any{"nodeIds": "not-a-slice"}},
		{db.JobTypeTEMPLATEDEPLOY, map[string]any{"overwriteFiles": "not-a-bool"}},
		{db.JobTypeGROUPTEMPLATEROLLOUT, map[string]any{"groupId": 12345}},
		{db.JobTypePLUGINPREFETCH, map[string]any{"packageId": 12345}},
		{db.JobTypeOFFSITEBACKUPUPLOAD, map[string]any{"sizeBytes": "not-a-num"}},
		{db.JobTypeEMAILRETRY, map[string]any{"to": 12345}},
	}
	for _, tc := range badPayloads {
		if _, err := d.CreateFromREST(ctx, tc.jt, tc.payload, DispatchOptions{ResourceID: &resID}); err == nil {
			t.Fatalf("CreateFromREST(%s) expected unmarshal error", tc.jt)
		}
	}
	// Unmarshalable payload in CreateFromREST & CreateTrackingOnly.
	if _, err := d.CreateFromREST(ctx, db.JobTypeSERVERSTART, map[string]any{"bad": make(chan int)}, DispatchOptions{}); err == nil {
		t.Fatal("expected marshal error in CreateFromREST")
	}
	if _, err := d.CreateTrackingOnly(ctx, db.JobTypeSERVERDEPLOY, make(chan int), DispatchOptions{}); err == nil {
		t.Fatal("expected marshal error in CreateTrackingOnly")
	}

	// CancelJob with RiverJobID (cancelled state, running state, river error) + API Cancel error branches.
	riverID := int64(77)
	stub.jobsByID["j-river-pending"] = db.Job{ID: "j-river-pending", Status: db.JobStatusPENDING, RiverJobID: &riverID}
	if err := d.CancelJob(ctx, "j-river-pending", &createdBy); err != nil {
		t.Fatalf("CancelJob river cancelled: %v", err)
	}
	mu.Lock()
	cancelRiverState = "running"
	mu.Unlock()
	if err := d.CancelJob(ctx, "j-river-pending", &createdBy); err != nil {
		t.Fatalf("CancelJob river running: %v", err)
	}
	mu.Lock()
	failCancelRiver = true
	mu.Unlock()
	if err := d.CancelJob(ctx, "j-river-pending", &createdBy); err == nil {
		t.Fatal("expected river JobCancel error")
	}
	if _, err := d.Cancel(ctx, "j-river-pending", &createdBy); err == nil {
		t.Fatal("expected Cancel error when CancelJob fails")
	}
	if _, err := d.Cancel(ctx, "missing", &createdBy); err == nil {
		t.Fatal("expected Cancel error on missing job")
	}
}

func TestW3JobsAPIWorkersAndTrackingErrors(t *testing.T) {
	applog.InitTest()
	stub := &w3JobStubDB{
		jobStubDB: jobStubDB{
			jobsByID:    map[string]db.Job{},
			serversByID: map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n1", Name: "alpha"}},
		},
	}
	st := &store.Store{Queries: db.New(stub)}
	d := NewDispatcher(st, nil)
	ctx := context.Background()
	dbErr := errors.New("db fail")

	// API error branches & limit clamping.
	stub.errBySQL = map[string]error{"ListJobs": dbErr}
	if _, err := d.List(ctx, JobFilter{Limit: 500, Type: []string{"server.start"}, Status: []string{"pending"}}); err == nil {
		t.Fatal("expected List error")
	}
	stub.errBySQL = map[string]error{"GetJobByID": dbErr}
	if _, err := d.Get(ctx, "j1"); err == nil {
		t.Fatal("expected Get error")
	}
	stub.errBySQL = map[string]error{"GetJobByMessageID": dbErr}
	if _, err := d.GetByMessageID(ctx, "m1", "u1"); err == nil {
		t.Fatal("expected GetByMessageID error")
	}
	stub.errBySQL = map[string]error{"JobStatusCounts": dbErr}
	if _, err := d.Stats(ctx); err == nil {
		t.Fatal("expected Stats status err")
	}
	stub.errBySQL = map[string]error{"JobTypeCounts": dbErr}
	if _, err := d.Stats(ctx); err == nil {
		t.Fatal("expected Stats type err")
	}
	stub.errBySQL = map[string]error{"ListStaleTrackingOnlyJobs": dbErr}
	if _, err := d.RecoverStaleTracking(ctx, 0); err == nil {
		t.Fatal("expected RecoverStaleTracking err")
	}
	// resolveStaleTrackingJob non-ErrNoRows server DB error returns false.
	srvType := "server"
	srvID := "srv-1"
	stub.errBySQL = map[string]error{"GetServerByID": dbErr}
	if d.resolveStaleTrackingJob(ctx, db.Job{ID: "j1", ResourceType: &srvType, ResourceID: &srvID}, 5) {
		t.Fatal("expected false on non-ErrNoRows GetServerByID error")
	}
	stub.errBySQL = map[string]error{"CreateJob": dbErr}
	if _, err := d.CreateTrackingOnly(ctx, db.JobTypeSERVERDEPLOY, map[string]any{}, DispatchOptions{}); err == nil {
		t.Fatal("expected CreateTrackingOnly DB err")
	}
	stub.errBySQL = nil

	// UpdateJobProgress error path & emitJobUpdated nil publisher.
	stub.errBySQL = map[string]error{"UpdateJobProgress": dbErr}
	if err := UpdateJobProgress(ctx, st.Queries, nil, db.UpdateJobProgressParams{ID: "j1", Progress: 10}); err == nil {
		t.Fatal("expected UpdateJobProgress error")
	}
	stub.errBySQL = nil
	EmitJobUpdated(ctx, st.Queries, nil, "j1")

	// TrackingHooks DB error warning paths + nil publisher default.
	hooks := TrackingHooks(st.Queries, nil, slog.Default())
	beginHook := hooks[0].(rivertype.HookWorkBegin)
	endHook := hooks[1].(rivertype.HookWorkEnd)
	stub.errBySQL = map[string]error{
		"MarkJobProcessing":     dbErr,
		"CompleteJobRow":        dbErr,
		"CancelJobRow":          dbErr,
		"RetryJobRow":           dbErr,
		"FailJobRowPermanently": dbErr,
	}
	jobRow := &rivertype.JobRow{ID: 1, Attempt: 1, MaxAttempts: 3, EncodedArgs: []byte(`{"trackingId":"t1"}`)}
	_ = beginHook.WorkBegin(ctx, jobRow)
	_ = endHook.WorkEnd(ctx, jobRow, nil)
	_ = endHook.WorkEnd(ctx, jobRow, context.Canceled)
	_ = endHook.WorkEnd(ctx, jobRow, errors.New("transient"))
	jobRow.Attempt = 3
	_ = endHook.WorkEnd(ctx, jobRow, errors.New("permanent"))
	stub.errBySQL = nil

	// OffsiteBackupUploadWorker error paths.
	offW := &OffsiteBackupUploadWorker{Queries: st.Queries, Uploader: servers.FailClosedOffsiteUploader{}, Log: slog.Default()}
	if err := offW.Work(ctx, &river.Job[OffsiteBackupUploadArgs]{Args: OffsiteBackupUploadArgs{ServerID: "missing"}}); err == nil {
		t.Fatal("expected offsite worker missing server error")
	}
	badCfg := []byte(`{"bucket":""}`)
	s3Target := "s3"
	stub.serversByID["srv-s3"] = db.Server{
		ID: "srv-s3", NodeID: "n1", SnapshotOffsiteEnabled: true,
		SnapshotOffsiteTarget: &s3Target, SnapshotOffsiteConfig: badCfg,
	}
	stub.errBySQL = map[string]error{"SetSnapshotOffsiteStatus": dbErr}
	if err := offW.Work(ctx, &river.Job[OffsiteBackupUploadArgs]{Args: OffsiteBackupUploadArgs{ServerID: "srv-s3", SnapshotID: "sn1"}}); err == nil {
		t.Fatal("expected offsite worker sync error")
	}
	stub.errBySQL = nil

	// ServerAction & ServerBackup worker error paths (daemon rejected with/without msg, status update DB error, progress error).
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, st.Queries, nil, 0)
	deps := ServerActionDeps{Queries: st.Queries, Nodes: mgr, Log: slog.Default()}

	// Missing server error in ServerBackupWorker
	bakW := &ServerBackupWorker{Deps: deps}
	if err := bakW.Work(ctx, &river.Job[ServerBackupArgs]{Args: ServerBackupArgs{ServerID: "missing"}}); err == nil {
		t.Fatal("expected backup missing server error")
	}
	// Node unavailable in ServerBackupWorker
	if err := bakW.Work(ctx, &river.Job[ServerBackupArgs]{Args: ServerBackupArgs{Tracked: Tracked{TrackingID: "t1"}, ServerID: "srv-1"}}); err == nil {
		t.Fatal("expected backup node unavailable error")
	}

	// Register daemon returning Success=false with empty error msg, then explicit error msg, then Success=true with DB status error.
	var daemonErr *string
	daemonSuccess := false
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       daemonSuccess,
					Error:         daemonErr,
				},
			},
		})
		return nil
	}, func() {})

	startW := &ServerStartWorker{Deps: deps}
	stopW := &ServerStopWorker{Deps: deps}
	stub.errBySQL = map[string]error{"UpdateJobProgress": dbErr}
	if err := startW.Work(ctx, &river.Job[ServerStartArgs]{Args: ServerStartArgs{ServerActionArgs: ServerActionArgs{Tracked: Tracked{TrackingID: "t1"}, ServerID: "srv-1"}}}); err == nil {
		t.Fatal("expected start rejected error")
	}
	if err := bakW.Work(ctx, &river.Job[ServerBackupArgs]{Args: ServerBackupArgs{Tracked: Tracked{TrackingID: "t1"}, ServerID: "srv-1"}}); err == nil {
		t.Fatal("expected backup rejected error (empty msg)")
	}
	msg := "boom from daemon"
	daemonErr = &msg
	if err := startW.Work(ctx, &river.Job[ServerStartArgs]{Args: ServerStartArgs{ServerActionArgs: ServerActionArgs{ServerID: "srv-1"}}}); err == nil || err.Error() != msg {
		t.Fatalf("expected explicit start error, got %v", err)
	}
	if err := bakW.Work(ctx, &river.Job[ServerBackupArgs]{Args: ServerBackupArgs{ServerID: "srv-1"}}); err == nil || err.Error() != msg {
		t.Fatalf("expected explicit backup error, got %v", err)
	}

	daemonSuccess = true
	daemonErr = nil
	stub.errBySQL = map[string]error{"UpdateServerStatusStarting": dbErr, "UpdateServerStatusOnly": dbErr}
	if err := startW.Work(ctx, &river.Job[ServerStartArgs]{Args: ServerStartArgs{ServerActionArgs: ServerActionArgs{ServerID: "srv-1"}}}); err == nil {
		t.Fatal("expected UpdateServerStatusStarting DB error")
	}
	if err := stopW.Work(ctx, &river.Job[ServerStopArgs]{Args: ServerStopArgs{ServerActionArgs: ServerActionArgs{ServerID: "srv-1"}}}); err == nil {
		t.Fatal("expected UpdateServerStatusOnly DB error")
	}

	// SystemCleanupWorker & LogRetentionCleanupWorker error paths.
	sysW := &SystemCleanupWorker{Queries: st.Queries, Log: slog.Default()}
	stub.errBySQL = map[string]error{"UpdateJobProgress": dbErr, "CleanupOldJobs": dbErr}
	if err := sysW.Work(ctx, &river.Job[SystemCleanupArgs]{Args: SystemCleanupArgs{Tracked: Tracked{TrackingID: "t1"}}}); err == nil {
		t.Fatal("expected SystemCleanupWorker CleanupOldJobs error")
	}
	logW := &LogRetentionCleanupWorker{Queries: st.Queries, Log: slog.Default()}
	stub.errBySQL = map[string]error{"DeleteSystemLogsBefore": dbErr}
	if err := logW.Work(ctx, &river.Job[LogRetentionCleanupArgs]{Args: LogRetentionCleanupArgs{}}); err == nil {
		t.Fatal("expected DeleteSystemLogsBefore error")
	}
	stub.errBySQL = map[string]error{"DeleteConsoleLogsBefore": dbErr}
	if err := logW.Work(ctx, &river.Job[LogRetentionCleanupArgs]{Args: LogRetentionCleanupArgs{}}); err == nil {
		t.Fatal("expected DeleteConsoleLogsBefore error")
	}
}
