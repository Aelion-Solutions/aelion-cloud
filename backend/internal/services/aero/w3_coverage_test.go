package aero

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// w3PgResult is one query outcome for the in-memory Postgres wire stub.
type w3PgResult struct {
	fields []pgproto3.FieldDescription
	rows   [][][]byte
	tag    string
	errMsg string
}

func w3StructToPgResult(v any) w3PgResult {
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
		oid := uint32(25) // TEXT
		var val []byte

		isPtr := ft.Kind() == reflect.Ptr
		elemType := ft
		if isPtr {
			elemType = ft.Elem()
		}

		switch {
		case elemType == timeType:
			oid = 1184 // TIMESTAMPTZ
		case elemType.Kind() == reflect.Bool:
			oid = 16
		case elemType.Kind() == reflect.Int32:
			oid = 23
		case elemType.Kind() == reflect.Int64:
			oid = 20
		case elemType.Kind() == reflect.Float64:
			oid = 701
		case elemType.Kind() == reflect.Slice && elemType.Elem().Kind() == reflect.Uint8:
			oid = 25 // JSONB/TEXT raw bytes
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
				b := fv.Bytes()
				if b != nil {
					val = b
				}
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
	return w3PgResult{fields: fields, rows: [][][]byte{row}, tag: "SELECT 1"}
}

func startW3FakePgPool(t *testing.T, handler func(sql string) w3PgResult) *pgxpool.Pool {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake pg: %v", err)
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
		t.Fatalf("parse fake pg config: %v", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("new fake pg pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_ = ln.Close()
		<-done
	})
	return pool
}

type w3AeroDB struct {
	aeroStubDB
	errBySQL       map[string]error
	failNth        map[string]int
	counts         map[string]int
	tplByID        map[string]db.GetTemplateAeroFieldsByIDRow
	tplByName      map[string]db.FindTemplateAeroFieldsByNameRow
	tplDefaults    map[string]db.GetTemplateDefaultsByIDRow
	nodeWithRes    map[string]db.GetNodeWithResourcesByIDRow
	nodesByID      map[string]db.Node
	settingsByKey  map[string]db.SystemSetting
	siblingErr     error
	upsertRelErr   error
	createdSrvName string
}

func (d *w3AeroDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			if d.failNth != nil {
				if want, ok := d.failNth[sub]; ok {
					if d.counts == nil {
						d.counts = map[string]int{}
					}
					d.counts[sub]++
					if d.counts[sub] != want {
						continue
					}
				}
			}
			return err
		}
	}
	return nil
}

func (d *w3AeroDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	err := d.matchErr(sql)
	d.mu.Unlock()
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return d.aeroStubDB.Exec(ctx, sql, args...)
}

func (d *w3AeroDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	err := d.matchErr(sql)
	d.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if strings.Contains(sql, "ListSiblingRelations") && d.siblingErr != nil {
		return nil, d.siblingErr
	}
	return d.aeroStubDB.Query(ctx, sql, args...)
}

func (d *w3AeroDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	err := d.matchErr(sql)
	d.mu.Unlock()
	if err != nil {
		return aeroRow{scan: func(...any) error { return err }}
	}
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetTemplateAeroFieldsByID"):
		row, ok := d.tplByID[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "FindTemplateAeroFieldsByName"):
		row, ok := d.tplByName[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetTemplateDefaultsByID"):
		row, ok := d.tplDefaults[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetNodeWithResourcesByID"):
		row, ok := d.nodeWithRes[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetNodeByID"):
		row, ok := d.nodesByID[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetSetting"):
		row, ok := d.settingsByKey[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "UpsertServerRelation"):
		if d.upsertRelErr != nil {
			return aeroRow{scan: func(...any) error { return d.upsertRelErr }}
		}
		rel := db.ServerRelation{
			ID:        args[0].(string),
			ParentID:  args[1].(string),
			ChildID:   args[2].(string),
			Role:      args[3].(db.ProxyRelationRole),
			CreatedAt: time.Now(),
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(rel, dest) }}
	case strings.Contains(sql, "UpsertServerMember"):
		return aeroRow{scan: func(dest ...any) error {
			return scanAeroStruct(db.ServerMember{ID: "m1"}, dest)
		}}
	}
	return d.aeroStubDB.QueryRow(ctx, sql, args...)
}

type stubGroupCreator struct {
	lastIn GroupCreateInput
	res    GroupCreateResult
	err    *common.ServiceError
}

func (g *stubGroupCreator) CreateGroup(_ context.Context, in GroupCreateInput) (GroupCreateResult, *common.ServiceError) {
	g.lastIn = in
	if g.err != nil {
		return GroupCreateResult{}, g.err
	}
	return g.res, nil
}

func TestW3CreatorServerAndGroupFlows(t *testing.T) {
	applog.InitTest()
	owner := "usr-owner"
	stub := &w3AeroDB{
		aeroStubDB: aeroStubDB{
			serversByID: map[string]db.Server{
				"proxy-1": {ID: "proxy-1", Name: "vel-1", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, OwnerID: &owner},
				"paper-1": {ID: "paper-1", Name: "paper-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, OwnerID: &owner},
			},
			nodeRes: map[string]db.NodeResource{
				"n1": {NodeID: "n1", PortRangeStart: 25565, PortRangeEnd: 25600},
			},
		},
		tplByID: map[string]db.GetTemplateAeroFieldsByIDRow{
			"tpl-1": {ID: "tpl-1", ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4"},
		},
		tplByName: map[string]db.FindTemplateAeroFieldsByNameRow{
			"Survival": {ID: "tpl-1", ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4"},
		},
		tplDefaults: map[string]db.GetTemplateDefaultsByIDRow{
			"tpl-1": {DefaultRam: 2048, DefaultDisk: 10240, DefaultCores: 2, Revision: 1},
		},
		nodeWithRes: map[string]db.GetNodeWithResourcesByIDRow{
			"n1": {
				ID: "nr-1", NodeID: "n1",
				TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000,
				PortRangeStart: 25565, PortRangeEnd: 25600,
				ReservedPorts: []byte("[]"),
			},
		},
		nodesByID: map[string]db.Node{
			"n1": {ID: "n1", Name: "node-1", Hostname: "edge.example.com"},
		},
	}

	var createdServer db.Server
	pool := startW3FakePgPool(t, func(sql string) w3PgResult {
		if strings.Contains(sql, "INSERT INTO servers") {
			createdServer = db.Server{
				ID:             "srv-created",
				Name:           stub.createdSrvName,
				NodeID:         "n1",
				Software:       db.ServerSoftwarePAPER,
				Version:        "1.21.4",
				Status:         db.ServerStatusPROVISIONING,
				ManagementType: db.ServerManagementTypeSTANDALONE,
				Port:           25565,
				Memory:         2048,
				MaxPlayers:     20,
				JvmArgs:        []byte("[]"),
				ServerArgs:     []byte("[]"),
				Environment:    []byte("{}"),
				OwnerID:        &owner,
			}
			stub.mu.Lock()
			stub.serversByID[createdServer.ID] = createdServer
			stub.mu.Unlock()
			return w3StructToPgResult(createdServer)
		}
		return w3PgResult{tag: "UPDATE 1"}
	})

	q := db.New(stub)
	st := &store.Store{Pool: pool, Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := `{"aeroApplied":true}`
		if _, ok := ev.GetEvent().(*services.ControlEvent_ReadFile); ok {
			payload = `{"content":"[servers]\n","encoding":"utf-8"}`
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       true,
					PayloadJson:   []byte(payload),
				},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")

	setSvc := settings.NewService(st, nil)
	srvSvc := servers.NewService(st, mgr, setSvc, nil, nil, nil)
	accessSvc := servers.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "admin"}))
	topoSvc := topology.NewService(q, mgr, nil)
	auditLog := audit.New(st)
	grpStub := &stubGroupCreator{res: GroupCreateResult{ID: "grp-1", Name: "Bedwars", Status: "ACTIVE"}}

	creator := NewCreator(q, srvSvc, grpStub, accessSvc, topoSvc, auditLog)
	ctx := context.Background()

	// Validation & lookup error cases for CreateServerFromAero.
	if _, err := creator.CreateServerFromAero(ctx, "missing", CreateServerBody{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing actor: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetServerByID": errors.New("db down")}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{}); err == nil || err.Code != "AERO_CREATE_ERROR" {
		t.Fatalf("actor db err: %+v", err)
	}
	stub.errBySQL = nil

	if _, err := creator.CreateServerFromAero(ctx, "paper-1", CreateServerBody{Name: "x"}); err == nil || err.Code != "INVALID_PROXY" {
		t.Fatalf("non-proxy actor: %+v", err)
	}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "  "}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty name: %+v", err)
	}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", Template: "Survival", Software: "paper"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("both template & software: %+v", err)
	}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", Software: "paper"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("missing version: %+v", err)
	}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", TemplateID: "no-tpl"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("templateId not found: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetTemplateAeroFieldsByID": errors.New("tpl err")}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", TemplateID: "tpl-1"}); err == nil || err.Code != "AERO_CREATE_ERROR" {
		t.Fatalf("templateId db err: %+v", err)
	}
	stub.errBySQL = nil

	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", Template: "NoSuch"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("template name not found: %+v", err)
	}
	stub.errBySQL = map[string]error{"FindTemplateAeroFieldsByName": errors.New("tpl name err")}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", Template: "Survival"}); err == nil || err.Code != "AERO_CREATE_ERROR" {
		t.Fatalf("template name db err: %+v", err)
	}
	stub.errBySQL = nil

	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", Software: "paper", Version: "1.21.4", Role: "bogus"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("bad role: %+v", err)
	}
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{Name: "s1", Software: "notreal", Version: "1.21.4"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("bad software: %+v", err)
	}

	// servers.Create failure (unknown explicit node).
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{
		Name: "s-bad-node", Software: "paper", Version: "1.21.4", NodeID: "missing-node",
	}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("create bad node: %+v", err)
	}

	// Happy path via template name + explicit AutoStart=false + CustomJarURL + JavaPath + GroupID.
	autoFalse := false
	stub.createdSrvName = "game-1"
	res, svcErr := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{
		Name:         "game-1",
		Template:     "Survival",
		NodeID:       "n1",
		GroupID:      "",
		Role:         "lobby",
		CustomJarURL: "https://example.com/paper.jar",
		JavaPath:     "/usr/bin/java",
		AutoStart:    &autoFalse,
	})
	if svcErr != nil || res.ID != "srv-created" || res.Name != "game-1" {
		t.Fatalf("CreateServerFromAero success failed: res=%+v err=%+v", res, svcErr)
	}

	// EnsureServerOwner warning + AttachProxyChild failure triggers rollback delete.
	stub.createdSrvName = "game-2"
	stub.errBySQL = map[string]error{"SetServerOwner": errors.New("owner warn")}
	stub.upsertRelErr = errors.New("attach boom")
	if _, err := creator.CreateServerFromAero(ctx, "proxy-1", CreateServerBody{
		Name:       "game-2",
		TemplateID: "tpl-1",
		NodeID:     "n1",
	}); err == nil || err.Code != "INVALID_PROXY" {
		t.Fatalf("attach rollback expected INVALID_PROXY, got %+v", err)
	}
	stub.errBySQL = nil
	stub.upsertRelErr = nil

	// CreateGroupFromAero: nil groups -> NOT_IMPLEMENTED.
	noGrpCreator := NewCreator(q, srvSvc, nil, accessSvc, topoSvc, auditLog)
	if _, err := noGrpCreator.CreateGroupFromAero(ctx, "proxy-1", map[string]any{}); err == nil || err.Code != "NOT_IMPLEMENTED" {
		t.Fatalf("nil groups: %+v", err)
	}

	// CreateGroupFromAero validation & actor errors.
	if _, err := creator.CreateGroupFromAero(ctx, "missing", map[string]any{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("group missing actor: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetServerByID": errors.New("boom")}
	if _, err := creator.CreateGroupFromAero(ctx, "proxy-1", map[string]any{}); err == nil || err.Code != "AERO_CREATE_ERROR" {
		t.Fatalf("group actor db err: %+v", err)
	}
	stub.errBySQL = nil

	if _, err := creator.CreateGroupFromAero(ctx, "proxy-1", map[string]any{"name": ""}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("group empty name: %+v", err)
	}
	if _, err := creator.CreateGroupFromAero(ctx, "proxy-1", map[string]any{"name": "g", "templateId": ""}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("group empty templateId: %+v", err)
	}
	if _, err := creator.CreateGroupFromAero(ctx, "proxy-1", map[string]any{"name": "g", "templateId": "tpl-1", "type": ""}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("group empty type: %+v", err)
	}

	// CreateGroupFromAero happy path with float64/int scaling, serverConfig, nodeSelector, description.
	gRes, gErr := creator.CreateGroupFromAero(ctx, "proxy-1", map[string]any{
		"name":               "Bedwars",
		"templateId":         "tpl-1",
		"type":               "GAME",
		"description":        "Mini-game pool",
		"playerDistribution": "balance",
		"scaling": map[string]any{
			"enabled":        true,
			"minInstances":   float64(2),
			"cooldownPeriod": 45,
		},
		"serverConfig": map[string]any{"memory": 2048},
		"nodeSelector": map[string]any{"tags": []any{"eu", "fast"}},
	})
	if gErr != nil || gRes.ID != "grp-1" || grpStub.lastIn.Scaling.MaxInstances != 2 || grpStub.lastIn.Scaling.CooldownPeriod != 45 || len(grpStub.lastIn.NodeSelector.Tags) != 2 {
		t.Fatalf("CreateGroupFromAero success: res=%+v err=%+v in=%+v", gRes, gErr, grpStub.lastIn)
	}

	// Group creator returns error.
	grpStub.err = common.Err("dup group", "CONFLICT")
	if _, err := creator.CreateGroupFromAero(ctx, "proxy-1", map[string]any{
		"name": "Bedwars", "templateId": "tpl-1", "type": "GAME",
		"scaling": map[string]any{"minInstances": "bad"},
	}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("group error propagation: %+v", err)
	}
	if intFromMap(nil, "k", 7) != 7 || max(5, 2) != 5 || max(1, 3) != 3 {
		t.Fatal("create helpers mismatch")
	}
}

func TestW3AeroConfigTokensFleetPlayersSelfStatus(t *testing.T) {
	owner := "usr-1"
	gid := "grp-1"
	srv1 := "srv-1"
	srv2 := "srv-2"
	name1 := "alpha"
	name2 := "beta"
	status := db.ServerStatusRUNNING
	sw := db.ServerSoftwarePAPER
	nodeID := "n1"
	maxP := int32(10)
	curP5 := int32(5)
	curP2 := int32(2)

	stub := &w3AeroDB{
		aeroStubDB: aeroStubDB{
			serversByID: map[string]db.Server{
				"srv-paper": {ID: "srv-paper", Name: "paper", NodeID: "n1", Software: db.ServerSoftwarePAPER},
				"srv-empty": {ID: "srv-empty", Name: "nonode", NodeID: "", Software: db.ServerSoftwarePAPER},
			},
			serverGroups: map[string]db.GetServerByIDWithGroupRow{
				"srv-paper": {ID: "srv-paper", Name: "paper", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "n1", MaxPlayers: 10, CurrentPlayers: 1},
			},
			actorByID: map[string]db.GetAeroActorByIDRow{
				"srv-paper": {ID: "srv-paper", OwnerID: &owner},
			},
			ownerServers: []db.ListServersByOwnerForAeroRow{
				{ID: "srv-paper", Name: "paper", Status: db.ServerStatusSTOPPED, Software: db.ServerSoftwarePAPER, NodeID: "n1", MaxPlayers: 10, CurrentPlayers: 0, GroupID: nil},
			},
			ownerGroups: []db.ListServerGroupsByOwnerForAeroRow{
				{ID: "grp-empty", Name: "EmptyGrp", Status: db.GroupStatusACTIVE, PlayerDistribution: ""},
			},
			lobbyRows: []db.ListOwnerLobbyGroupsForAeroRow{
				{ID: "grp-nil", Name: "NilSrv", Scaling: []byte(`{}`)},
				{ID: "grp-a", Name: "LobbyA", Scaling: []byte(`{}`), ServerID: &srv1, ServerName: &name1, Status: &status, Software: &sw, NodeID: &nodeID, MaxPlayers: &maxP, CurrentPlayers: &curP5},
				{ID: "grp-b", Name: "LobbyB", Scaling: []byte(`{}`), ServerID: &srv2, ServerName: &name2, Status: &status, Software: &sw, NodeID: &nodeID, MaxPlayers: &maxP, CurrentPlayers: &curP2},
			},
			proxies: []db.ListRunningProxiesByOwnerRow{
				{ID: "proxy-nonode", NodeID: "", Software: db.ServerSoftwareVELOCITY},
				{ID: "proxy-fail", NodeID: "n1", Software: db.ServerSoftwareVELOCITY},
			},
			nodeRes: map[string]db.NodeResource{
				"n1": {NodeID: "n1", PortRangeStart: 25565, PortRangeEnd: 25570},
			},
		},
		settingsByKey: map[string]db.SystemSetting{},
	}

	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	sec := secrets.NewManager()
	sec.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	stats := servers.NewStatsCache()
	svc := NewService(q, mgr, settings.NewService(st, nil), sec, stats, rdb)
	ctx := context.Background()

	// RenderAeroIdentityJSON
	rendered, err := RenderAeroIdentityJSON(AeroPluginConfig{
		PanelURL: "https://panel.example.com",
		ServerID: "srv-1",
		Token:    "tok",
		Control:  AeroControlConfig{Enabled: true, Bind: "127.0.0.1", Port: 25580, Token: "act"},
	})
	if err != nil || !strings.Contains(rendered, `"panelUrl": "https://panel.example.com"`) {
		t.Fatalf("RenderAeroIdentityJSON: %q err=%v", rendered, err)
	}

	// ResolvePanelPublicUrl: settings, env fallback, empty fallback.
	stub.settingsByKey["urls.backendUrl"] = db.SystemSetting{Key: "urls.backendUrl", Value: "https://from-settings.example.com/api/", Type: "string"}
	if got := svc.ResolvePanelPublicUrl(ctx); got != "https://from-settings.example.com" {
		t.Fatalf("ResolvePanelPublicUrl settings = %q", got)
	}
	delete(stub.settingsByKey, "urls.backendUrl")
	t.Setenv("API_URL", "")
	t.Setenv("BACKEND_URL", "")
	t.Setenv("AELION_PUBLIC_URL", "")
	if got := svc.ResolvePanelPublicUrl(ctx); got != "" {
		t.Fatalf("ResolvePanelPublicUrl empty = %q", got)
	}

	// ResolveAeroControlPortFallback invalid number -> DefaultAeroControlPort.
	stub.settingsByKey["aero.controlPort"] = db.SystemSetting{Key: "aero.controlPort", Value: "70000", Type: "number"}
	if got := svc.ResolveAeroControlPortFallback(ctx); got != DefaultAeroControlPort {
		t.Fatalf("ResolveAeroControlPortFallback out-of-range = %d", got)
	}
	delete(stub.settingsByKey, "aero.controlPort")

	// derefOr nil fallback
	if derefOr(nil, "fb") != "fb" {
		t.Fatal("derefOr nil failed")
	}

	// resolvePlayers negative clamps & dbMax < 1 clamp.
	cur, mx := svc.resolvePlayers("no-stats", -4, 0)
	if cur != 0 || mx != 1 {
		t.Fatalf("resolvePlayers db clamp = (%d,%d)", cur, mx)
	}
	stats.Remember(&types.ServerStats{ServerId: "neg-stats", Players: -5})
	cur, mx = svc.resolvePlayers("neg-stats", 3, 20)
	if cur != 0 || mx != 20 {
		t.Fatalf("resolvePlayers stats clamp = (%d,%d)", cur, mx)
	}

	// FindJoinableLobbyGroupForOwner tie-breaking & non-joinable.
	reg.Register("n1", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("n1")
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"srv-1", "srv-2"}})
	bestLobby, err := svc.FindJoinableLobbyGroupForOwner(ctx, owner, "other")
	if err != nil || bestLobby == nil || bestLobby.GroupID != "grp-b" {
		t.Fatalf("FindJoinableLobbyGroupForOwner best = %+v err=%v", bestLobby, err)
	}
	// None running -> (nil, nil)
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: nil})
	if none, err := svc.FindJoinableLobbyGroupForOwner(ctx, owner, "other"); err != nil || none != nil {
		t.Fatalf("FindJoinableLobbyGroupForOwner none = %+v err=%v", none, err)
	}

	// join.go strategies: empty, fill_first (tie-break), random, round_robin (with & nil rr), balance (tie-break), lowest_ping.
	if pickJoinableMember([]AeroGroupMemberPayload{{ID: "a", Joinable: false}}, "balance", nil, "g") != nil {
		t.Fatal("expected nil when no joinable members")
	}
	rr := newRoundRobinState()
	if rr.pick("g", nil) != nil {
		t.Fatal("expected nil on empty rr.pick")
	}
	members := []AeroGroupMemberPayload{
		{ID: "m2", Name: "b-srv", CurrentPlayers: 5, MaxPlayers: 10, Joinable: true},
		{ID: "m1", Name: "a-srv", CurrentPlayers: 5, MaxPlayers: 10, Joinable: true},
		{ID: "m3", Name: "c-srv", CurrentPlayers: 2, MaxPlayers: 10, Joinable: true},
	}
	if p := pickJoinableMember(members, "fill_first", rr, "g"); p == nil || p.ID != "m1" {
		t.Fatalf("fill_first tie-break = %+v", p)
	}
	if p := pickJoinableMember(members, "random", rr, "g"); p == nil {
		t.Fatal("random returned nil")
	}
	if p := pickJoinableMember(members, "round_robin", rr, "g"); p == nil || p.ID != "m1" {
		t.Fatalf("round_robin #1 = %+v", p)
	}
	if p := pickJoinableMember(members, "round_robin", nil, "g"); p == nil || p.ID != "m3" {
		t.Fatalf("round_robin nil rr fallback = %+v", p)
	}
	if p := pickJoinableMember(members, "lowest_ping", rr, "g"); p == nil || p.ID != "m3" {
		t.Fatalf("lowest_ping = %+v", p)
	}
	if p := pickJoinableMember(members[:2], "balance", rr, "g"); p == nil || p.ID != "m1" {
		t.Fatalf("balance tie-break = %+v", p)
	}

	// SelfStatus nil redis guards + corrupt JSON.
	nilRedisSvc := NewService(q, mgr, settings.NewService(st, nil), sec, stats, nil)
	nilRedisSvc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{ServerID: "s1"})
	if _, ok := nilRedisSvc.GetAeroSelfStatus(ctx, "s1"); ok {
		t.Fatal("expected false for nil redis")
	}
	nilRedisSvc.ClearAeroSelfStatus(ctx, "s1")
	_ = mr.Set(selfStatusKey("bad-json"), "{not-json")
	if _, ok := svc.GetAeroSelfStatus(ctx, "bad-json"); ok {
		t.Fatal("expected false for corrupt JSON")
	}
	motd := "Hello"
	svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{ServerID: "s-merge", Motd: &motd})
	pCount := int32(4)
	svc.RememberAeroSelfStatus(ctx, AeroSelfStatusPatch{ServerID: "s-merge", CurrentPlayers: &pCount})
	if stEntry, ok := svc.GetAeroSelfStatus(ctx, "s-merge"); !ok || stEntry.Motd != "Hello" || stEntry.CurrentPlayers == nil || *stEntry.CurrentPlayers != 4 {
		t.Fatalf("selfstatus merge failed: %+v ok=%v", stEntry, ok)
	}
	svc.ClearAeroSelfStatus(ctx, "s-merge")

	// PushFleetNotify async wrapper + daemon control failure + nil owner lookup + empty name fallback.
	proxyBusy := "proxy busy"
	notifyCh := make(chan struct{}, 2)
	reg.Register("n1", func(ev *services.ControlEvent) error {
		select {
		case notifyCh <- struct{}{}:
		default:
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: false, Error: &proxyBusy},
			},
		})
		return nil
	}, func() {})
	svc.PushFleetNotify(ctx, servers.FleetNotifyEvent{ID: "srv-paper", Status: "running", GroupID: &gid})
	select {
	case <-notifyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected PushFleetNotify to invoke daemon control")
	}
	// Missing owner & DB lookup error -> silent return.
	svc.pushFleetNotifyAsync(ctx, servers.FleetNotifyEvent{ID: "no-owner-srv", Status: "running"})
	stub.errBySQL = map[string]error{"ListRunningProxiesByOwner": errors.New("proxies err")}
	svc.pushFleetNotifyAsync(ctx, servers.FleetNotifyEvent{ID: "srv-paper", Status: "running", OwnerID: &owner})
	stub.errBySQL = nil

	// Players error paths: not found, DB error, NO_NODE, daemon failure, resolveProxyServerName branches.
	if _, err := svc.ListAeroPlayers(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ListAeroPlayers missing: %+v", err)
	}
	if _, err := svc.ListAeroPlayers(ctx, "srv-paper"); err == nil || err.Code != "AERO_LIST_PLAYERS_ERROR" {
		t.Fatalf("ListAeroPlayers daemon err: %+v", err)
	}
	if err := svc.KickAeroPlayer(ctx, AeroKickPlayerInput{ServerID: "missing", UUID: "u1"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("KickAeroPlayer missing: %+v", err)
	}
	if err := svc.KickAeroPlayer(ctx, AeroKickPlayerInput{ServerID: "srv-empty", UUID: "u1"}); err == nil || err.Code != "NO_NODE" {
		t.Fatalf("KickAeroPlayer no node: %+v", err)
	}
	if err := svc.KickAeroPlayer(ctx, AeroKickPlayerInput{ServerID: "srv-paper", UUID: "u1"}); err == nil || err.Code != "AERO_KICK_ERROR" {
		t.Fatalf("KickAeroPlayer daemon err: %+v", err)
	}
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "missing", UUID: "u1"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Transfer missing: %+v", err)
	}
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-empty", UUID: "u1"}); err == nil || err.Code != "NO_NODE" {
		t.Fatalf("Transfer no node: %+v", err)
	}
	// Explicit ProxyServerName + daemon failure.
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-paper", UUID: "u1", ProxyServerName: "hub"}); err == nil || err.Code != "AERO_TRANSFER_ERROR" {
		t.Fatalf("Transfer daemon fail: %+v", err)
	}
	// Group with 0 joinable members -> NO_CAPACITY.
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-paper", UUID: "u1", GroupName: "EmptyGrp"}); err == nil || err.Code != "NO_CAPACITY" {
		t.Fatalf("Transfer NO_CAPACITY: %+v", err)
	}
	// resolveProxyServerName when ListAeroServersForActor fails falls through ("", nil).
	svc.InvalidateAllFleetCache()
	stub.errBySQL = map[string]error{"GetAeroActorByID": errors.New("actor err")}
	if name, err := svc.resolveProxyServerName(ctx, "srv-paper", AeroTransferPlayerInput{ServerName: "x"}); err != nil || name != "" {
		t.Fatalf("resolveProxyServerName fallthrough: %q %+v", name, err)
	}
	if _, err := svc.resolveProxyServerName(ctx, "srv-paper", AeroTransferPlayerInput{GroupName: "g"}); err == nil || err.Code != "AERO_LIST_GROUPS_ERROR" {
		t.Fatalf("resolveProxyServerName group err: %+v", err)
	}
	stub.errBySQL = nil

	// DB error branches across fleet/tokens/config.
	dbErr := errors.New("db err")
	stub.errBySQL = map[string]error{"GetServerByIDWithGroup": dbErr}
	if _, err := svc.GetAeroServerInfo(ctx, "srv-paper"); err == nil || err.Code != "AERO_SERVER_INFO_ERROR" {
		t.Fatalf("GetAeroServerInfo db err: %+v", err)
	}
	stub.errBySQL = nil
	if _, err := svc.GetAeroServerInfo(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("GetAeroServerInfo not found: %+v", err)
	}
	if _, err := svc.ListAeroServersForActor(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ListAeroServersForActor missing: %+v", err)
	}
	if _, err := svc.ListAeroGroupsForActor(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ListAeroGroupsForActor missing: %+v", err)
	}
	svc.InvalidateAllFleetCache()
	stub.errBySQL = map[string]error{"ListServersByOwnerForAero": dbErr}
	if _, err := svc.ListAeroServersForActor(ctx, "srv-paper"); err == nil || err.Code != "AERO_LIST_SERVERS_ERROR" {
		t.Fatalf("ListAeroServersForActor list err: %+v", err)
	}
	svc.InvalidateAllFleetCache()
	if _, err := svc.ListAeroGroupsForActor(ctx, "srv-paper"); err == nil || err.Code != "AERO_LIST_GROUPS_ERROR" {
		t.Fatalf("ListAeroGroupsForActor members err: %+v", err)
	}
	stub.errBySQL = map[string]error{"ListServerGroupsByOwnerForAero": dbErr}
	if _, err := svc.ListAeroGroupsForActor(ctx, "srv-paper"); err == nil || err.Code != "AERO_LIST_GROUPS_ERROR" {
		t.Fatalf("ListAeroGroupsForActor groups err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetServerByID": dbErr}
	if _, err := svc.BuildAeroPluginConfig(ctx, "srv-paper"); err == nil || err.Code != "AERO_CONFIG_ERROR" {
		t.Fatalf("BuildAeroPluginConfig db err: %+v", err)
	}
	if _, err := svc.InjectAeroConfigOnDaemon(ctx, "srv-paper"); err == nil || err.Code != "AERO_INJECT_ERROR" {
		t.Fatalf("InjectAeroConfigOnDaemon db err: %+v", err)
	}
	if _, err := svc.EnsureServerAeroTokens(ctx, "srv-paper"); err == nil || err.Code != "AERO_TOKEN_ERROR" {
		t.Fatalf("EnsureServerAeroTokens db err: %+v", err)
	}
	if _, err := svc.RotateServerAeroTokens(ctx, "srv-paper"); err == nil || err.Code != "AERO_TOKEN_ROTATE_ERROR" {
		t.Fatalf("RotateServerAeroTokens db err: %+v", err)
	}
	if _, err := svc.ListAeroPlayers(ctx, "srv-paper"); err == nil || err.Code != "AERO_LIST_PLAYERS_ERROR" {
		t.Fatalf("ListAeroPlayers db err: %+v", err)
	}
	if err := svc.KickAeroPlayer(ctx, AeroKickPlayerInput{ServerID: "srv-paper", UUID: "u1"}); err == nil || err.Code != "AERO_KICK_ERROR" {
		t.Fatalf("KickAeroPlayer db err: %+v", err)
	}
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-paper", UUID: "u1"}); err == nil || err.Code != "AERO_TRANSFER_ERROR" {
		t.Fatalf("TransferAeroPlayer db err: %+v", err)
	}
	stub.errBySQL = map[string]error{"FindServerByAeroTokenHash": dbErr}
	if _, err := svc.FindServerByAeroToken(ctx, "t"); err == nil {
		t.Fatal("FindServerByAeroToken expected err")
	}
	stub.errBySQL = map[string]error{"ClaimServerAeroTokens": dbErr}
	if _, err := svc.EnsureServerAeroTokens(ctx, "srv-paper"); err == nil || err.Code != "AERO_TOKEN_ERROR" {
		t.Fatalf("ClaimServerAeroTokens err: %+v", err)
	}
	stub.errBySQL = map[string]error{"SetServerAeroTokens": dbErr}
	if _, err := svc.RotateServerAeroTokens(ctx, "srv-paper"); err == nil || err.Code != "AERO_TOKEN_ROTATE_ERROR" {
		t.Fatalf("SetServerAeroTokens err: %+v", err)
	}
	if _, err := svc.RotateServerAeroTokens(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("RotateServerAeroTokens missing: %+v", err)
	}

	// EnsureAeroControlPortAllocation error branches + retry exhaustion.
	stub.errBySQL = map[string]error{"FindAeroControlPortAllocation": dbErr}
	if _, err := svc.EnsureAeroControlPortAllocation(ctx, "srv-paper", "n1"); err == nil || err.Code != "PORT_ALLOC_ERROR" {
		t.Fatalf("FindAeroControlPortAllocation err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetNodeResourcesByNodeID": dbErr}
	if _, err := svc.EnsureAeroControlPortAllocation(ctx, "srv-paper", "n1"); err == nil || err.Code != "PORT_ALLOC_ERROR" {
		t.Fatalf("findAvailablePort err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CreateAeroControlPortAllocation": dbErr}
	if _, err := svc.EnsureAeroControlPortAllocation(ctx, "srv-paper", "n1"); err == nil || err.Code != "PORT_ALLOC_ERROR" {
		t.Fatalf("CreateAeroControlPortAllocation err: %+v", err)
	}
	stub.errBySQL = map[string]error{"SetServerAeroControlPort": dbErr}
	if _, err := svc.EnsureAeroControlPortAllocation(ctx, "srv-paper", "n1"); err == nil || err.Code != "PORT_ALLOC_ERROR" {
		t.Fatalf("SetServerAeroControlPort new err: %+v", err)
	}
	// Existing port alloc + SetServerAeroControlPort error.
	if _, err := svc.EnsureAeroControlPortAllocation(ctx, "srv-paper", "n1"); err == nil || err.Code != "PORT_ALLOC_ERROR" {
		t.Fatalf("SetServerAeroControlPort existing err: %+v", err)
	}
	stub.errBySQL = nil
	stub.portAlloc = map[string]db.ServerPortAllocation{}
	stub.portConflicts = 10 // exhaust all 5 retries
	if _, err := svc.EnsureAeroControlPortAllocation(ctx, "srv-paper", "n1"); err == nil || err.Code != "PORT_ALLOC_ERROR" {
		t.Fatalf("retry exhaustion err: %+v", err)
	}
	stub.portConflicts = 0

	// maybeReencryptLegacyTokens migration DB errors + toTokenBundle decrypt failure.
	plainP := "aero_abcd_plain"
	plainC := "act_plain"
	h := HashAeroToken(plainP)
	legacySrv := db.Server{
		ID: "srv-legacy", Software: db.ServerSoftwarePAPER, AeroEnabled: true,
		AeroTokenHash: &h, AeroPanelToken: &plainP, AeroControlToken: &plainC,
	}
	stub.errBySQL = map[string]error{"SetServerAeroPanelToken": dbErr}
	_ = svc.maybeReencryptLegacyTokens(ctx, legacySrv)
	stub.errBySQL = map[string]error{"SetServerAeroControlToken": dbErr}
	_ = svc.maybeReencryptLegacyTokens(ctx, legacySrv)
	stub.errBySQL = nil

	badCipher := "enc:v1:invalid:ciphertext"
	if _, err := svc.toTokenBundle(db.Server{ID: "s", AeroTokenHash: &h, AeroPanelToken: &badCipher, AeroControlToken: &plainC}); err == nil || err.Code != "AERO_TOKEN_ERROR" {
		t.Fatalf("toTokenBundle bad panel cipher: %+v", err)
	}
	if _, err := svc.toTokenBundle(db.Server{ID: "s", AeroTokenHash: &h, AeroPanelToken: &plainP, AeroControlToken: &badCipher}); err == nil || err.Code != "AERO_TOKEN_ERROR" {
		t.Fatalf("toTokenBundle bad control cipher: %+v", err)
	}
	if b, err := svc.toTokenBundle(db.Server{ID: "s", AeroTokenHash: &h, AeroPanelToken: &plainP, AeroControlToken: &plainC, AeroControlPort: 0}); err != nil || b.AeroControlPort != DefaultAeroControlPort {
		t.Fatalf("toTokenBundle default port: %+v %+v", b, err)
	}

	// EnsureRuntimeConfig success path + InjectAeroConfigOnDaemon SetServerAeroConfigHash error warning.
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       true,
					PayloadJson:   []byte(`{"written":true}`),
				},
			},
		})
		return nil
	}, func() {})
	stub.errBySQL = map[string]error{"SetServerAeroConfigHash": dbErr}
	if err := svc.EnsureRuntimeConfig(ctx, "srv-paper"); err != nil {
		t.Fatalf("EnsureRuntimeConfig success with hash-save warn failed: %v", err)
	}
	stub.errBySQL = nil
	if _, err := svc.InjectAeroConfigOnDaemon(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("InjectAeroConfigOnDaemon missing: %+v", err)
	}
}
