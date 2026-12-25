package nodes

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type w3NodePgResult struct {
	fields []pgproto3.FieldDescription
	rows   [][][]byte
	tag    string
	errMsg string
}

func w3NodeStructToPgResult(v any) w3NodePgResult {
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
		case elemType.Kind() == reflect.Float64:
			oid = 701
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
			case elemType.Kind() == reflect.Float64:
				val = []byte(strconv.FormatFloat(fv.Float(), 'f', -1, 64))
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
	return w3NodePgResult{fields: fields, rows: [][][]byte{row}, tag: "SELECT 1"}
}

func startW3NodeFakePgPool(t *testing.T, handler func(sql string) w3NodePgResult) *pgxpool.Pool {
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

type w3NodeStubDB struct {
	mu sync.Mutex
	nodeCRUDStubDB
	errBySQL     map[string]error
	overdueRows  []db.ListOverdueNodeSecurityRow
	settingsMap  map[string]db.SystemSetting
	conflictNode bool
}

func (d *w3NodeStubDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			return err
		}
	}
	return nil
}

func (d *w3NodeStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	err := d.matchErr(sql)
	d.mu.Unlock()
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return d.nodeCRUDStubDB.Exec(ctx, sql, args...)
}

func (d *w3NodeStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	err := d.matchErr(sql)
	overdue := d.overdueRows
	d.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if strings.Contains(sql, "ListOverdueNodeSecurity") {
		items := make([]any, len(overdue))
		for i, r := range overdue {
			items[i] = r
		}
		return &nodeCRUDRows{items: items}, nil
	}
	return d.nodeCRUDStubDB.Query(ctx, sql, args...)
}

func (d *w3NodeStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	err := d.matchErr(sql)
	settingsMap := d.settingsMap
	conflict := d.conflictNode
	d.mu.Unlock()
	if err != nil {
		return nodeCRUDRow{scan: func(...any) error { return err }}
	}
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetSetting"):
		if row, ok := settingsMap[strArg]; ok {
			return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(row, dest) }}
		}
		return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "FindNodeSecurityFingerprintConflict"):
		if conflict {
			return nodeCRUDRow{scan: func(dest ...any) error { *dest[0].(*string) = "other-node"; return nil }}
		}
		return nodeCRUDRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "UpsertNodeConfig"):
		row := db.NodeConfig{ID: "cfg-1", NodeID: args[1].(string), Config: args[2].([]byte), ConfigVersion: args[3].(int32)}
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(row, dest) }}
	case strings.Contains(sql, "UpdateNodeDrain"):
		row := db.Node{ID: strArg, Name: "n1", IsDraining: true}
		return nodeCRUDRow{scan: func(dest ...any) error { return scanNodeCRUDStruct(row, dest) }}
	}
	return d.nodeCRUDStubDB.QueryRow(ctx, sql, args...)
}

func TestW3NodesCreateUpdateRevokeAndEnforcer(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	pastDue := now.Add(-14 * 24 * time.Hour)

	stub := &w3NodeStubDB{
		nodeCRUDStubDB: nodeCRUDStubDB{
			nodes: map[string]db.Node{
				"n1": {ID: "n1", Name: "alpha", Hostname: "alpha.example.com", Tags: []byte(`["eu"]`), CreatedAt: now, UpdatedAt: now},
			},
			resources: map[string]db.NodeResource{
				"n1": {
					ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000,
					PortRangeStart: 25565, PortRangeEnd: 25665, ReservedPorts: []byte("[]"),
					CpuWarningThreshold: 80, MemoryWarningThreshold: 85, DiskWarningThreshold: 90,
				},
			},
			security: map[string]db.NodeSecurity{
				"n1": {ID: "ns1", NodeID: "n1", IsRegistered: true},
			},
			hardware: map[string]db.NodeHardware{},
			configs:  map[string]db.NodeConfig{"n1": {ID: "nc1", NodeID: "n1", Config: []byte(`{"logLevel":"debug"}`), ConfigVersion: 1}},
		},
		settingsMap: map[string]db.SystemSetting{},
	}

	var txMu sync.Mutex
	failTxSQL := ""
	pool := startW3NodeFakePgPool(t, func(sql string) w3NodePgResult {
		txMu.Lock()
		failSub := failTxSQL
		txMu.Unlock()
		if failSub != "" && strings.Contains(sql, failSub) {
			return w3NodePgResult{errMsg: "tx fail " + failSub}
		}
		switch {
		case strings.Contains(sql, "CreateNode") && !strings.Contains(sql, "Resources") && !strings.Contains(sql, "Security") && !strings.Contains(sql, "Config"):
			return w3NodeStructToPgResult(db.Node{ID: "n-new", Name: "beta", Hostname: "beta.example.com", Tags: []byte("[]"), CreatedAt: now, UpdatedAt: now})
		case strings.Contains(sql, "GetNodeByID"):
			return w3NodeStructToPgResult(db.Node{ID: "n1", Name: "alpha-upd", Hostname: "alpha2.example.com", Tags: []byte(`["us"]`), CreatedAt: now, UpdatedAt: now})
		case strings.Contains(sql, "GetNodeResourcesByNodeID"):
			return w3NodeStructToPgResult(stub.resources["n1"])
		case strings.Contains(sql, "GetNodeSecurityByNodeID"):
			return w3NodeStructToPgResult(stub.security["n1"])
		case strings.Contains(sql, "GetNodeHardwareByNodeID"), strings.Contains(sql, "GetNodeConfigByNodeID"):
			return w3NodePgResult{tag: "SELECT 0"}
		default:
			return w3NodePgResult{tag: "UPDATE 1"}
		}
	})

	q := db.New(stub)
	st := &store.Store{Pool: pool, Queries: q}
	reg := sessionregistry.New()
	mgr := NewManager(reg, q, nil, 0)
	sec := secrets.NewManager()
	sec.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	cfg := &config.Config{}
	cfg.JWT.Secret = "node-test-jwt-secret-32-chars-min"
	setSvc := settings.NewService(st, cfg)
	auditLog := audit.New(st)
	svc := NewService(st, mgr, setSvc, sec, cfg, nil, auditLog)
	ctx := context.Background()

	// 1. Create happy path + tx errors + FindNodeIDByName DB error.
	mem, disk, wt := 8192.0, 50000.0, 75.0
	loc := "eu-west"
	created, svcErr := svc.Create(ctx, CreateNodeInput{
		Name: "beta", Hostname: "beta.example.com", Location: &loc, Tags: nil,
		Resources: ResourceSettings{Memory: &mem, Disk: &disk, CpuWarningThreshold: &wt, MemoryWarningThreshold: &wt, DiskWarningThreshold: &wt},
	})
	if svcErr != nil || created == nil {
		t.Fatalf("Create happy path failed: %+v err=%+v", created, svcErr)
	}
	for _, sub := range []string{"CreateNodeResources", "CreateNodeSecurity", "CreateNodeConfig", "GetNodeByID", "CreateNode"} {
		txMu.Lock()
		failTxSQL = sub
		txMu.Unlock()
		if _, err := svc.Create(ctx, CreateNodeInput{Name: "beta2", Hostname: "b2.example.com"}); err == nil || err.Code != "CREATE_ERROR" {
			t.Fatalf("Create fail on %s: %+v", sub, err)
		}
	}
	txMu.Lock()
	failTxSQL = ""
	txMu.Unlock()
	stub.errBySQL = map[string]error{"FindNodeIDByName": errors.New("db err")}
	if _, err := svc.Create(ctx, CreateNodeInput{Name: "beta3", Hostname: "b3.example.com"}); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create FindNodeIDByName err: %+v", err)
	}
	stub.errBySQL = nil

	// 2. Update covering ALL node + resource fields, status=maintenance/error/clear, isDraining true/false, invalid port range, tx errors.
	updated, svcErr := svc.Update(ctx, "n1", map[string]any{
		"name":                      "alpha-upd",
		"hostname":                  "alpha2.example.com",
		"location":                  "us-east",
		"tags":                      []any{"us", "ssd"},
		"status":                    "maintenance",
		"isDraining":                true,
		"drainReason":               "patching",
		"resources":                 map[string]any{"memory": 32768.0, "disk": 200000.0, "cpuWarningThreshold": 70.0, "memoryWarningThreshold": 75.0, "diskWarningThreshold": 80.0},
		"maxAllocatableRam":         24576.0,
		"maxAllocatableDisk":        150000.0,
		"maxAllocatableCores":       6.0,
		"reservedRam":               1024.0,
		"reservedDisk":              5000.0,
		"reservedCores":             1.0,
		"allowCpuOverallocation":    true,
		"allowMemoryOverallocation": true,
		"portRangeStart":            25565.0,
		"portRangeEnd":              25700.0,
		"reservedPorts":             []any{25566},
	})
	if svcErr != nil || updated == nil {
		t.Fatalf("Update full payload failed: %+v err=%+v", updated, svcErr)
	}
	// Update status=error, null location, null drainReason, isDraining=false.
	if _, err := svc.Update(ctx, "n1", map[string]any{"location": nil, "status": "error", "isDraining": false}); err != nil {
		t.Fatalf("Update status error & clear drain: %+v", err)
	}
	if _, err := svc.Update(ctx, "n1", map[string]any{"status": "clear", "drainReason": nil}); err != nil {
		t.Fatalf("Update status clear: %+v", err)
	}
	// Invalid port range start > end.
	if _, err := svc.Update(ctx, "n1", map[string]any{"portRangeStart": 26000.0, "portRangeEnd": 25500.0}); err == nil || err.Code != "INVALID_PORT_RANGE" {
		t.Fatalf("Update bad port range: %+v", err)
	}
	// Update tx error paths.
	for _, sub := range []string{"UpdateNodeRow", "UpdateNodeResourcesRow", "GetNodeByID"} {
		txMu.Lock()
		failTxSQL = sub
		txMu.Unlock()
		if _, err := svc.Update(ctx, "n1", map[string]any{"hostname": "h.example.com", "reservedRam": 512.0}); err == nil || err.Code != "UPDATE_ERROR" {
			t.Fatalf("Update tx fail %s: %+v", sub, err)
		}
	}
	txMu.Lock()
	failTxSQL = ""
	txMu.Unlock()

	// 3. Revoke happy path + not found + DB error + tx errors.
	if _, err := svc.Revoke(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Revoke missing: %+v", err)
	}
	if res, err := svc.Revoke(ctx, "n1"); err != nil || res["nodeName"] != "alpha" {
		t.Fatalf("Revoke happy path: %+v %+v", res, err)
	}
	for _, sub := range []string{"RevokeNodeSecurity", "UpdateNodeStatus"} {
		txMu.Lock()
		failTxSQL = sub
		txMu.Unlock()
		if _, err := svc.Revoke(ctx, "n1"); err == nil || err.Code != "REVOKE_ERROR" {
			t.Fatalf("Revoke tx fail %s: %+v", sub, err)
		}
	}
	txMu.Lock()
	failTxSQL = ""
	txMu.Unlock()
	stub.errBySQL = map[string]error{"GetNodeByID": errors.New("db err")}
	if _, err := svc.Revoke(ctx, "n1"); err == nil || err.Code != "REVOKE_ERROR" {
		t.Fatalf("Revoke get err: %+v", err)
	}
	stub.errBySQL = nil

	// 4. Enforcer: disabled, empty, DB error, connected node revoked, tx error paths, StartSecurityEnforcementLoop.
	stub.settingsMap["node.enforceKeyRotation"] = db.SystemSetting{Key: "node.enforceKeyRotation", Value: "false", Type: "boolean"}
	if n := svc.enforceKeyRotationOverdue(ctx); n != 0 {
		t.Fatalf("disabled enforcer = %d", n)
	}
	delete(stub.settingsMap, "node.enforceKeyRotation")
	stub.settingsMap["node.keyRotationGraceDays"] = db.SystemSetting{Key: "node.keyRotationGraceDays", Value: "-5", Type: "number"}
	if n := svc.enforceKeyRotationOverdue(ctx); n != 0 {
		t.Fatalf("empty overdue = %d", n)
	}
	stub.errBySQL = map[string]error{"ListOverdueNodeSecurity": errors.New("db err")}
	if n := svc.enforceKeyRotationOverdue(ctx); n != 0 {
		t.Fatalf("overdue db err = %d", n)
	}
	stub.errBySQL = nil

	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	stub.overdueRows = []db.ListOverdueNodeSecurityRow{
		{NodeID: "n1", NodeName: "alpha", KeyRotationDue: &pastDue},
	}
	if n := svc.enforceKeyRotationOverdue(ctx); n != 1 {
		t.Fatalf("expected 1 overdue node revoked, got %d", n)
	}
	for _, sub := range []string{"RevokeNodeSecurity", "UpdateNodeStatus"} {
		txMu.Lock()
		failTxSQL = sub
		txMu.Unlock()
		if n := svc.enforceKeyRotationOverdue(ctx); n != 0 {
			t.Fatalf("overdue tx fail %s = %d", sub, n)
		}
	}
	txMu.Lock()
	failTxSQL = ""
	txMu.Unlock()

	loopCtx, loopCancel := context.WithCancel(ctx)
	stub.overdueRows = nil
	svc.StartSecurityEnforcementLoop(loopCtx, 5*time.Millisecond)
	mgr.StartHeartbeatLoop(loopCtx)
	loopCancel()
}

func TestW3NodesAuthConfigLoadMapperAndManagerErrors(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	fp := "SHA256:abc"
	maint := db.PersistedNodeStatusMAINTENANCE
	errStatus := db.PersistedNodeStatusERROR
	unknownStatus := db.PersistedNodeStatus("UNKNOWN")

	stub := &w3NodeStubDB{
		nodeCRUDStubDB: nodeCRUDStubDB{
			nodes: map[string]db.Node{
				"n1": {ID: "n1", Name: "alpha", Hostname: "", Status: &maint, CreatedAt: now, UpdatedAt: now},
			},
			resources: map[string]db.NodeResource{
				"n1": {ID: "nr1", NodeID: "n1", AllocatedMemoryMb: -10},
			},
			security: map[string]db.NodeSecurity{
				"n1": {
					ID: "ns1", NodeID: "n1", IsRegistered: true, KeyFingerprint: &fp,
					KeyCreatedAt: &past, KeyRotationDue: &past, LastAuthAt: &past,
					LockedUntil: &future, TokenExpiresAt: &future,
				},
			},
			hardware: map[string]db.NodeHardware{},
			configs:  map[string]db.NodeConfig{"n1": {ID: "nc1", NodeID: "n1", Config: []byte(`{"logLevel":"warn"}`), ConfigVersion: 2}},
		},
		settingsMap: map[string]db.SystemSetting{
			"nodes.heartbeatInterval": {Key: "nodes.heartbeatInterval", Value: "15000", Type: "number"},
			"nodes.logLevel":          {Key: "nodes.logLevel", Value: "debug", Type: "string"},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := NewManager(reg, q, nil, 0)
	sec := secrets.NewManager()
	cfg := &config.Config{}
	cfg.JWT.Secret = "node-test-jwt-secret-32-chars-min"
	svc := NewService(st, mgr, settings.NewService(st, cfg), sec, cfg, nil, nil)
	ctx := context.Background()
	dbErr := errors.New("db fail")

	// Mapper helpers
	if persistedStatusToJSON(&unknownStatus) != nil {
		t.Fatal("unknown status should map to nil")
	}
	if liveStatus(&errStatus, true) != "error" {
		t.Fatal("error persisted status should win over connected")
	}
	if len(jsonArray(nil)) != 0 || len(jsonArray([]byte("null"))) != 0 {
		t.Fatal("jsonArray fallback failed")
	}
	if len(jsonObject(nil)) != 0 || len(jsonObject([]byte("null"))) != 0 {
		t.Fatal("jsonObject fallback failed")
	}
	if hasMeaningfulHardware(nil, nil) || floatFromInt32Ptr(nil) != 0 || floatFromInt64Ptr(nil) != 0 {
		t.Fatal("mapper nil helper mismatch")
	}

	// LoadBundle & loadBundle satellite error branches
	if _, err := LoadBundle(ctx, q, "missing"); err == nil {
		t.Fatal("LoadBundle missing expected err")
	}
	for _, qname := range []string{"GetNodeResourcesByNodeID", "GetNodeSecurityByNodeID", "GetNodeHardwareByNodeID", "GetNodeConfigByNodeID"} {
		stub.errBySQL = map[string]error{qname: dbErr}
		if _, err := LoadBundle(ctx, q, "n1"); err == nil {
			t.Fatalf("LoadBundle expected err on %s", qname)
		}
		if _, err := svc.loadBundle(ctx, q, "n1"); err == nil {
			t.Fatalf("loadBundle expected err on %s", qname)
		}
	}
	stub.errBySQL = nil

	// AuthStatus with full fields + DB errors.
	as, svcErr := svc.AuthStatus(ctx, "n1")
	if svcErr != nil || as["isLocked"] != true || as["keyRotationOverdue"] != true || as["hasPendingToken"] != true {
		t.Fatalf("AuthStatus full: %+v %+v", as, svcErr)
	}
	stub.errBySQL = map[string]error{"GetNodeByID": dbErr}
	if _, err := svc.AuthStatus(ctx, "n1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("AuthStatus get node err: %+v", err)
	}
	if _, err := svc.GenerateRegistrationToken(ctx, "n1"); err == nil || err.Code != "TOKEN_ERROR" {
		t.Fatalf("GenerateRegistrationToken get err: %+v", err)
	}
	if _, err := svc.RotateKeys(ctx, "n1", "x"); err == nil || err.Code != "ROTATION_ERROR" {
		t.Fatalf("RotateKeys get err: %+v", err)
	}
	if _, err := svc.Migrate(ctx, "n1", "https://panel.example.com"); err == nil || err.Code != "MIGRATION_ERROR" {
		t.Fatalf("Migrate get err: %+v", err)
	}
	if _, err := svc.FindByID(ctx, "n1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindByID err: %+v", err)
	}
	if err := svc.Delete(ctx, "n1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete get err: %+v", err)
	}
	if _, err := svc.StartDrain(ctx, "n1", "r"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("StartDrain get err: %+v", err)
	}
	if _, err := svc.StopDrain(ctx, "n1"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("StopDrain get err: %+v", err)
	}
	if _, err := svc.Update(ctx, "n1", map[string]any{"hostname": "x.example.com"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update get err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetNodeSecurityByNodeID": dbErr}
	if _, err := svc.AuthStatus(ctx, "n1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("AuthStatus sec err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpsertNodeSecurityRegistrationToken": dbErr}
	if _, err := svc.GenerateRegistrationToken(ctx, "n1"); err == nil || err.Code != "TOKEN_ERROR" {
		t.Fatalf("GenerateRegistrationToken upsert err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CountServersOnNode": dbErr}
	if err := svc.Delete(ctx, "n1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete count err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateNodeDrain": dbErr}
	if _, err := svc.StartDrain(ctx, "n1", "r"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("StartDrain exec err: %+v", err)
	}
	if _, err := svc.StopDrain(ctx, "n1"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("StopDrain exec err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetNodeResourcesByNodeID": dbErr}
	if _, err := svc.Update(ctx, "n1", map[string]any{"hostname": "x.example.com"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update res err: %+v", err)
	}
	stub.errBySQL = map[string]error{"FindNodeNameConflict": dbErr}
	if _, err := svc.Update(ctx, "n1", map[string]any{"name": "beta"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update name conflict err: %+v", err)
	}
	// FindByID self-heal error branch (negative allocated + SyncAllocatedResourcesFromServers failure).
	stub.errBySQL = map[string]error{"SumServerResourcesForNode": dbErr}
	if _, err := svc.FindByID(ctx, "n1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindByID self-heal err: %+v", err)
	}
	stub.errBySQL = nil

	// Auth Register / RotateKeys / Migrate missing master secret + DB errors + non-HMAC token.
	noneTok, _ := jwt.NewWithClaims(jwt.SigningMethodNone, registrationClaims{Type: "wrong"}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := svc.verifyRegistrationToken(noneTok); err == nil {
		t.Fatal("expected non-HMAC token rejected")
	}
	wrongTypeTok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, registrationClaims{Type: "other", NodeID: "n1"}).SignedString([]byte(cfg.JWT.Secret))
	if _, err := svc.Register(ctx, wrongTypeTok, "-----BEGIN PUBLIC KEY-----\nabc\n-----END PUBLIC KEY-----"); err == nil || err.Code != "INVALID_TOKEN" {
		t.Fatalf("Register wrong token type: %+v", err)
	}

	validTok, _ := svc.signRegistrationToken("n1", "alpha", time.Hour)
	th := hashToken(validTok)
	s1 := stub.security["n1"]
	s1.RegistrationToken = &th
	s1.TokenExpiresAt = &future
	stub.security["n1"] = s1
	validPub, _, _ := secrets.GenerateNodeKeyPair()

	// Missing master secret on Register, RotateKeys, Migrate
	if _, err := svc.Register(ctx, validTok, validPub); err == nil || err.Code != "SERVER_ERROR" {
		t.Fatalf("Register no master: %+v", err)
	}
	if _, err := svc.RotateKeys(ctx, "n1", validPub); err == nil || err.Code != "SERVER_ERROR" {
		t.Fatalf("RotateKeys no master: %+v", err)
	}
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	if _, err := svc.Migrate(ctx, "n1", "https://panel.example.com"); err == nil || err.Code != "SERVER_ERROR" {
		t.Fatalf("Migrate no master: %+v", err)
	}

	// Fingerprint conflict DB error + RegisterNodeSecurity / RotateNodeSecurityKeys / MigrateNodeSecurity DB errors.
	sec.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	stub.errBySQL = map[string]error{"FindNodeSecurityFingerprintConflict": dbErr}
	if _, err := svc.Register(ctx, validTok, validPub); err == nil || err.Code != "REGISTRATION_ERROR" {
		t.Fatalf("Register fp err: %+v", err)
	}
	if _, err := svc.RotateKeys(ctx, "n1", validPub); err == nil || err.Code != "ROTATION_ERROR" {
		t.Fatalf("RotateKeys fp err: %+v", err)
	}
	stub.errBySQL = map[string]error{"RegisterNodeSecurity": dbErr}
	if _, err := svc.Register(ctx, validTok, validPub); err == nil || err.Code != "REGISTRATION_ERROR" {
		t.Fatalf("Register save err: %+v", err)
	}
	stub.errBySQL = map[string]error{"RotateNodeSecurityKeys": dbErr}
	if _, err := svc.RotateKeys(ctx, "n1", validPub); err == nil || err.Code != "ROTATION_ERROR" {
		t.Fatalf("RotateKeys save err: %+v", err)
	}
	stub.errBySQL = map[string]error{"MigrateNodeSecurity": dbErr}
	if _, err := svc.Migrate(ctx, "n1", "https://panel.example.com"); err == nil || err.Code != "MIGRATION_ERROR" {
		t.Fatalf("Migrate save err: %+v", err)
	}
	stub.errBySQL = nil
	// Register happy path when node.Hostname == "" falls back to node.Name.
	if res, err := svc.Register(ctx, validTok, validPub); err != nil || res["nodeId"] != "n1" {
		t.Fatalf("Register empty hostname fallback: %+v %+v", res, err)
	}
	if res, err := svc.Migrate(ctx, "n1", "https://panel.example.com"); err != nil || res["nodeName"] != "alpha" {
		t.Fatalf("Migrate happy path: %+v %+v", res, err)
	}

	// Config DB errors + DaemonSettings populated values.
	ds, err := svc.DaemonSettings(ctx)
	if err != nil || ds["logLevel"] != "debug" {
		t.Fatalf("DaemonSettings: %+v %+v", ds, err)
	}
	for _, qname := range []string{"GetNodeByID", "GetNodeConfigByNodeID"} {
		stub.errBySQL = map[string]error{qname: dbErr}
		if _, err := svc.RemoteConfig(ctx, "n1"); err == nil || err.Code != "FETCH_ERROR" {
			t.Fatalf("RemoteConfig err %s: %+v", qname, err)
		}
		if _, err := svc.UpdateRemoteConfig(ctx, "n1", map[string]any{"a": 1}); err == nil || err.Code != "UPDATE_ERROR" {
			t.Fatalf("UpdateRemoteConfig err %s: %+v", qname, err)
		}
		if _, err := svc.NodeDaemonSettings(ctx, "n1"); err == nil || err.Code != "SETTINGS_ERROR" {
			t.Fatalf("NodeDaemonSettings err %s: %+v", qname, err)
		}
	}
	stub.errBySQL = map[string]error{"UpsertNodeConfig": dbErr}
	if _, err := svc.UpdateRemoteConfig(ctx, "n1", map[string]any{"a": 1}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("UpdateRemoteConfig upsert err: %+v", err)
	}
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	stub.errBySQL = map[string]error{"SetNodeConfigPushedAt": dbErr}
	if _, err := svc.UpdateRemoteConfig(ctx, "n1", map[string]any{"a": 1}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("UpdateRemoteConfig pushedAt err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetNodeByID": dbErr}
	if _, err := svc.PushRemoteConfig(ctx, "n1"); err == nil || err.Code != "PUSH_ERROR" {
		t.Fatalf("PushRemoteConfig get err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetNodeConfigByNodeID": dbErr}
	if _, err := svc.PushRemoteConfig(ctx, "n1"); err == nil || err.Code != "PUSH_ERROR" {
		t.Fatalf("PushRemoteConfig cfg err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpsertNodeConfigPushedAt": dbErr}
	if _, err := svc.PushRemoteConfig(ctx, "n1"); err == nil || err.Code != "PUSH_ERROR" {
		t.Fatalf("PushRemoteConfig save err: %+v", err)
	}
	stub.errBySQL = nil

	// Manager: EnsureConnectionTracking re-arms live untracked session, UpdateHeartbeat auto-registers, RequestNodeControl timeout quiet=true/false.
	reg.Register("n-rearm", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.EnsureConnectionTracking("n-rearm")
	if mgr.GetConnection("n-rearm") == nil {
		t.Fatal("expected EnsureConnectionTracking to re-arm n-rearm")
	}
	reg.Register("n-untracked", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.UpdateHeartbeat("n-untracked", &heartbeats.Snapshot{NodeID: "n-untracked", Timestamp: now})
	if mgr.GetConnection("n-untracked") == nil {
		t.Fatal("expected UpdateHeartbeat to auto-register n-untracked")
	}
	if res := mgr.RequestNodeControl(ctx, "n-rearm", func(cid string) *services.ControlEvent { return &services.ControlEvent{CorrelationId: &cid} }, 10*time.Millisecond, true); res != nil {
		t.Fatalf("expected nil on quiet timeout, got %+v", res)
	}
	if res := mgr.RequestNodeControl(ctx, "n-rearm", func(cid string) *services.ControlEvent { return &services.ControlEvent{CorrelationId: &cid} }, 10*time.Millisecond, false); res != nil {
		t.Fatalf("expected nil on noisy timeout, got %+v", res)
	}
}
