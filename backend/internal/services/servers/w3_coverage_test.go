package servers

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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type w3SrvPgResult struct {
	fields []pgproto3.FieldDescription
	rows   [][][]byte
	tag    string
	errMsg string
}

func w3SrvStructToPgResult(v any) w3SrvPgResult {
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
		elem := ft
		if isPtr {
			elem = ft.Elem()
		}
		switch {
		case elem == timeType:
			oid = 1184
		case elem.Kind() == reflect.Bool:
			oid = 16
		case elem.Kind() == reflect.Int32:
			oid = 23
		case elem.Kind() == reflect.Int64:
			oid = 20
		case elem.Kind() == reflect.Float64:
			oid = 701
		}
		if !isPtr || !f.IsNil() {
			fv := f
			if isPtr {
				fv = f.Elem()
			}
			switch {
			case elem == timeType:
				t := fv.Interface().(time.Time)
				if t.IsZero() {
					t = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				}
				val = []byte(t.UTC().Format("2006-01-02 15:04:05.999999Z07:00"))
			case elem.Kind() == reflect.Bool:
				if fv.Bool() {
					val = []byte("t")
				} else {
					val = []byte("f")
				}
			case elem.Kind() == reflect.Int32 || elem.Kind() == reflect.Int64:
				val = []byte(strconv.FormatInt(fv.Int(), 10))
			case elem.Kind() == reflect.Float64:
				val = []byte(strconv.FormatFloat(fv.Float(), 'f', -1, 64))
			case elem.Kind() == reflect.Slice && elem.Elem().Kind() == reflect.Uint8:
				val = fv.Bytes()
			default:
				val = []byte(fmt.Sprint(fv.Interface()))
			}
		}
		fields[i] = pgproto3.FieldDescription{Name: []byte(strings.ToLower(rt.Field(i).Name)), DataTypeOID: oid}
		row[i] = val
	}
	return w3SrvPgResult{fields: fields, rows: [][][]byte{row}, tag: "SELECT 1"}
}

func startW3SrvFakePgPool(t *testing.T, handler func(sql string) w3SrvPgResult) *pgxpool.Pool {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_ = ln.Close()
		<-done
	})
	return pool
}

type w3SrvDB struct {
	mu           sync.Mutex
	errBySQL     map[string]error
	servers      map[string]db.Server
	withGroup    map[string]db.GetServerByIDWithGroupRow
	users        map[string]db.User
	nodeWithRes  map[string]db.GetNodeWithResourcesByIDRow
	nodeRes      map[string]db.NodeResource
	nodeListRes  []db.NodeResource
	usedPorts    []int32
	parents      []db.ListParentsOfServerRow
	staleRows    []db.ListStaleProvisioningServersRow
	roleSlug     string
	rolePerms    []byte
	portConflict bool
	nameConflict bool
}

func (d *w3SrvDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			return err
		}
	}
	return nil
}

func (d *w3SrvDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.matchErr(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	if strings.Contains(sql, "UpdateServerStatusOnly") && len(args) >= 2 {
		id := args[0].(string)
		if s, ok := d.servers[id]; ok {
			s.Status = args[1].(db.ServerStatus)
			d.servers[id] = s
		}
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *w3SrvDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.matchErr(sql); err != nil {
		return nil, err
	}
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListNodesWithResourcesByIDs"):
		return &svcFlowRows{items: toAny(d.nodeListRes)}, nil
	case strings.Contains(sql, "ListServerPortsExcluding"), strings.Contains(sql, "ListServerPortsForNode"), strings.Contains(sql, "ListAllocatedPortsForNode"):
		return &svcFlowRows{items: toAny(d.usedPorts)}, nil
	case strings.Contains(sql, "ListParentsOfServer"):
		return &svcFlowRows{items: toAny(d.parents)}, nil
	case strings.Contains(sql, "ListStaleProvisioningServers"):
		return &svcFlowRows{items: toAny(d.staleRows)}, nil
	default:
		return &svcFlowRows{}, nil
	}
}

func (d *w3SrvDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.matchErr(sql); err != nil {
		return svcFlowRow{scan: func(...any) error { return err }}
	}
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		row, ok := d.withGroup[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		s, ok := d.servers[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(s, dest) }}
	case strings.Contains(sql, "FindServerIDOnNode"):
		nid := ""
		if len(args) >= 2 {
			nid, _ = args[1].(string)
		}
		if s, ok := d.servers[strArg]; ok && s.NodeID == nid {
			return svcFlowRow{scan: func(dest ...any) error { *dest[0].(*string) = s.ID; return nil }}
		}
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetTemplateDefaultsByID"):
		return svcFlowRow{scan: func(dest ...any) error {
			return scanSvcFlowStruct(db.GetTemplateDefaultsByIDRow{DefaultRam: 2048, DefaultDisk: 10240, DefaultCores: 2, Revision: 1}, dest)
		}}
	case strings.Contains(sql, "GetServerNodeID"):
		s, ok := d.servers[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { *dest[0].(*string) = s.NodeID; return nil }}
	case strings.Contains(sql, "GetUserByID"):
		u, ok := d.users[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(u, dest) }}
	case strings.Contains(sql, "GetNodeWithResourcesByID"):
		r, ok := d.nodeWithRes[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(r, dest) }}
	case strings.Contains(sql, "GetNodeResourcesByNodeID"):
		r, ok := d.nodeRes[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(r, dest) }}
	case strings.Contains(sql, "FindServerIDByName"):
		if d.nameConflict {
			return svcFlowRow{scan: func(dest ...any) error { *dest[0].(*string) = "dup"; return nil }}
		}
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "FindServerPortConflictOnNode"):
		if d.portConflict {
			return svcFlowRow{scan: func(dest ...any) error { *dest[0].(*string) = "conflict"; return nil }}
		}
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		slug := d.roleSlug
		perms := d.rolePerms
		if perms == nil {
			perms = []byte("[]")
		}
		row := db.GetUserRoleAndPermissionsRow{RoleSlug: &slug, Permissions: perms}
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(row, dest) }}
	case strings.Contains(sql, "UpdateServerVersionRecord"):
		s := d.servers[strArg]
		if len(args) >= 2 {
			if v, ok := args[1].(string); ok {
				s.Version = v
			}
		}
		d.servers[strArg] = s
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(s, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return svcFlowRow{scan: func(dest ...any) error {
			return scanSvcFlowStruct(db.SumServerResourcesForNodeRow{}, dest)
		}}
	case strings.Contains(sql, "MarkServerErrorIfProvisioning"):
		s, ok := d.servers[strArg]
		if !ok {
			return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return svcFlowRow{scan: func(dest ...any) error { *dest[0].(*string) = s.NodeID; return nil }}
	case strings.Contains(sql, "UpsertServerMember"):
		return svcFlowRow{scan: func(dest ...any) error { return scanSvcFlowStruct(db.ServerMember{ID: "m1"}, dest) }}
	default:
		return svcFlowRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type w3TplSyncer struct {
	err *common.ServiceError
}

func (t *w3TplSyncer) EnsureSynced(context.Context, string, string, time.Duration) *common.ServiceError {
	return t.err
}

type w3ErrAero struct{ err error }

func (a w3ErrAero) ProvisionEnvironment(context.Context, string) map[string]string { return nil }
func (a w3ErrAero) EnsureRuntimeConfig(context.Context, string) error              { return a.err }

type w3ErrPlugins struct{ err error }

func (p w3ErrPlugins) InstallAllOnDaemon(context.Context, string) error { return p.err }

type w3ErrProxyMode struct{ err error }

func (p w3ErrProxyMode) EnsureChildForwarding(context.Context, string) error { return p.err }

func TestW3ServersCreateTransferSnapshotsAndValidate(t *testing.T) {
	applog.InitTest()
	ownerOld := "usr-old"
	disk := int64(10240)
	cores := 2.0
	stub := &w3SrvDB{
		servers: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "alpha", NodeID: "n1", OwnerID: &ownerOld, Memory: 2048, Disk: &disk, Cores: &cores},
		},
		users: map[string]db.User{
			"usr-new": {ID: "usr-new", Username: "bob"},
		},
		nodeWithRes: map[string]db.GetNodeWithResourcesByIDRow{
			"n1":      {ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000, PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte("[25570]")},
			"n-tight": {ID: "nr4", NodeID: "n-tight", TotalCpuCores: 2, TotalMemoryMb: 2048, TotalDiskMb: 4096, PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte("[]")},
			"n-drain": {ID: "nr2", NodeID: "n-drain", IsDraining: true, TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000},
			"n-small": {ID: "nr3", NodeID: "n-small", TotalCpuCores: 1, TotalMemoryMb: 512, TotalDiskMb: 1024, PortRangeStart: 25565, PortRangeEnd: 25565, ReservedPorts: []byte("[]")},
		},
		nodeRes: map[string]db.NodeResource{
			"n1": {ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000, PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte("[25570]")},
		},
		nodeListRes: []db.NodeResource{
			{ID: "nr3", NodeID: "n-small", TotalCpuCores: 1, TotalMemoryMb: 512, TotalDiskMb: 1024, PortRangeStart: 25565, PortRangeEnd: 25565, ReservedPorts: []byte("[]")},
			{ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000, PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte("[25570]")},
		},
	}

	var txMu sync.Mutex
	failTxSQL := ""
	pool := startW3SrvFakePgPool(t, func(sql string) w3SrvPgResult {
		txMu.Lock()
		sub := failTxSQL
		txMu.Unlock()
		if sub != "" && strings.Contains(sql, sub) {
			return w3SrvPgResult{errMsg: "tx fail " + sub}
		}
		if strings.Contains(sql, "INSERT INTO servers") {
			return w3SrvStructToPgResult(db.Server{
				ID: "srv-created", Name: "new-srv", NodeID: "n1",
				Software: db.ServerSoftwarePAPER, Version: "1.21.4",
				Status: db.ServerStatusPROVISIONING, ManagementType: db.ServerManagementTypeSTANDALONE,
				Port: 25565, Memory: 2048, MaxPlayers: 20, JvmArgs: []byte("[]"), ServerArgs: []byte("[]"), Environment: []byte("{}"),
			})
		}
		return w3SrvPgResult{tag: "UPDATE 1"}
	})

	q := db.New(stub)
	st := &store.Store{Pool: pool, Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(st, mgr, settings.NewService(st, nil), nil, nil, nil)
	sftpResynced := 0
	svc.SetSftpResync(func(context.Context, string) { sftpResynced++ })
	ctx := context.Background()

	// 1. Service.Create placement validation & auto-select + explicit + tx paths.
	sw := "paper"
	ver := "1.21.4"
	if _, err := svc.Create(ctx, CreateInput{Name: "a", Software: &sw, Version: &ver}); err == nil || err.Code != "NODE_OFFLINE" {
		t.Fatalf("auto-select no online nodes: %+v", err)
	}
	reg.Register("n1", func(*servicespb.ControlEvent) error { return nil }, func() {})
	reg.Register("n-tight", func(*servicespb.ControlEvent) error { return nil }, func() {})
	reg.Register("n-drain", func(*servicespb.ControlEvent) error { return nil }, func() {})
	reg.Register("n-small", func(*servicespb.ControlEvent) error { return nil }, func() {})

	// Auto-select skips n-small (insufficient resources) and picks n1!
	if row, err := svc.Create(ctx, CreateInput{Name: "auto-1", Software: &sw, Version: &ver, SkipProvision: true}); err != nil || row.ID != "srv-created" {
		t.Fatalf("Create auto-select SkipProvision: %+v %+v", row, err)
	}
	// Explicit node: draining, insufficient mem/disk/cores, bad port range, reserved port, port conflict.
	nDrain := "n-drain"
	if _, err := svc.Create(ctx, CreateInput{Name: "e1", NodeID: &nDrain, Software: &sw, Version: &ver}); err == nil || err.Code != "NODE_DRAINING" {
		t.Fatalf("draining node: %+v", err)
	}
	n1 := "n1"
	nTight := "n-tight"
	overMem := int32(4096)
	if _, err := svc.Create(ctx, CreateInput{Name: "e2", NodeID: &nTight, Software: &sw, Version: &ver, Memory: &overMem}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("over mem: %+v", err)
	}
	okMem := int32(1024)
	overDisk := int64(8192)
	if _, err := svc.Create(ctx, CreateInput{Name: "e3", NodeID: &nTight, Software: &sw, Version: &ver, Memory: &okMem, Disk: &overDisk}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("over disk: %+v", err)
	}
	okDisk := int64(2048)
	overCores := 4.0
	if _, err := svc.Create(ctx, CreateInput{Name: "e4", NodeID: &nTight, Software: &sw, Version: &ver, Memory: &okMem, Disk: &okDisk, Cores: &overCores}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("over cores: %+v", err)
	}
	badPort := int32(30000)
	if _, err := svc.Create(ctx, CreateInput{Name: "e5", NodeID: &n1, Software: &sw, Version: &ver, Port: &badPort}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("out-of-range port: %+v", err)
	}
	resPort := int32(25570)
	if _, err := svc.Create(ctx, CreateInput{Name: "e6", NodeID: &n1, Software: &sw, Version: &ver, Port: &resPort}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("reserved port: %+v", err)
	}
	okPort := int32(25565)
	stub.portConflict = true
	if _, err := svc.Create(ctx, CreateInput{Name: "e7", NodeID: &n1, Software: &sw, Version: &ver, Port: &okPort}); err == nil || err.Code != "RESOURCE_VALIDATION_FAILED" {
		t.Fatalf("port conflict: %+v", err)
	}
	stub.portConflict = false

	// Create with SkipProvision=false + TemplateSyncer (error & ok) + tx errors.
	tplSync := &w3TplSyncer{err: common.Err("sync err", "SYNC_FAILED")}
	svc.SetTemplateSyncer(tplSync)
	tplID := "tpl-1"
	if _, err := svc.Create(ctx, CreateInput{Name: "e8", NodeID: &n1, Software: &sw, Version: &ver, Port: &okPort, TemplateID: &tplID}); err == nil || err.Code != "SYNC_FAILED" {
		t.Fatalf("template sync err: %+v", err)
	}
	tplSync.err = nil
	if _, err := svc.Create(ctx, CreateInput{Name: "e9", NodeID: &n1, Software: &sw, Version: &ver, Port: &okPort, TemplateID: &tplID}); err != nil {
		t.Fatalf("Create with provisioner & tpl sync: %+v", err)
	}
	if err := svc.StartProvision(ctx, "srv-1"); err != nil {
		t.Fatalf("StartProvision: %v", err)
	}
	for _, sub := range []string{"IncrementNodeAllocatedResources", "INSERT INTO servers", "UpsertPrimaryPortAllocation"} {
		txMu.Lock()
		failTxSQL = sub
		txMu.Unlock()
		if _, err := svc.Create(ctx, CreateInput{Name: "e10", NodeID: &n1, Software: &sw, Version: &ver, Port: &okPort}); err == nil || err.Code != "CREATE_ERROR" {
			t.Fatalf("Create tx fail %s: %+v", sub, err)
		}
	}
	txMu.Lock()
	failTxSQL = ""
	txMu.Unlock()

	// 2. AccessService.TransferServerOwnership + DB error branches.
	accessSvc := NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "member"}))
	accessSvc.SetSftpResync(func(context.Context, string) { sftpResynced++ })
	if err := accessSvc.TransferServerOwnership(ctx, "missing", "usr-new"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("transfer missing srv: %+v", err)
	}
	if err := accessSvc.TransferServerOwnership(ctx, "srv-1", "missing-u"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("transfer missing user: %+v", err)
	}
	if err := accessSvc.TransferServerOwnership(ctx, "srv-1", "usr-new"); err != nil {
		t.Fatalf("transfer happy path: %+v", err)
	}
	for _, sub := range []string{"SetServerOwner", "UpsertServerMember"} {
		txMu.Lock()
		failTxSQL = sub
		txMu.Unlock()
		if err := accessSvc.TransferServerOwnership(ctx, "srv-1", "usr-new"); err == nil || err.Code != "UPDATE_ERROR" {
			t.Fatalf("transfer tx fail %s: %+v", sub, err)
		}
	}
	txMu.Lock()
	failTxSQL = ""
	txMu.Unlock()

	dbErr := errors.New("db fail")
	stub.errBySQL = map[string]error{"GetServerByID": dbErr}
	if err := accessSvc.TransferServerOwnership(ctx, "srv-1", "usr-new"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("transfer get srv err: %+v", err)
	}
	if err := accessSvc.RemoveServerMember(ctx, "srv-1", "u"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("remove member get err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetUserByID": dbErr}
	if err := accessSvc.TransferServerOwnership(ctx, "srv-1", "usr-new"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("transfer get user err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetUserRoleAndPermissions": dbErr}
	if _, _, err := accessSvc.EffectiveLevel(ctx, "u1", "srv-1"); err == nil {
		t.Fatal("EffectiveLevel err expected")
	}
	if _, err := accessSvc.CanAccessServer(ctx, "u1", "srv-1", AccessViewer); err == nil {
		t.Fatal("CanAccessServer err expected")
	}
	if _, _, err := accessSvc.AccessibleServerIDs(ctx, "u1", AccessViewer); err == nil {
		t.Fatal("AccessibleServerIDs err expected")
	}
	if _, _, err := accessSvc.AccessibleGroupIDs(ctx, "u1", AccessViewer); err == nil {
		t.Fatal("AccessibleGroupIDs err expected")
	}
	if _, err := accessSvc.CanAccessGroup(ctx, "u1", "g1", AccessViewer); err == nil {
		t.Fatal("CanAccessGroup err expected")
	}
	stub.errBySQL = map[string]error{"SetServerOwner": dbErr, "SetServerGroupOwner": dbErr, "UpsertServerMember": dbErr}
	if err := accessSvc.EnsureServerOwner(ctx, "srv-1", "u1"); err == nil {
		t.Fatal("EnsureServerOwner err expected")
	}
	if err := accessSvc.EnsureGroupOwner(ctx, "g1", "u1"); err == nil {
		t.Fatal("EnsureGroupOwner err expected")
	}
	if err := accessSvc.UpsertServerMember(ctx, "srv-1", "u1", AccessOperator); err == nil {
		t.Fatal("UpsertServerMember err expected")
	}
	stub.errBySQL = nil

	// 3. SyncSnapshotsFromDaemon (happy path + tx errors).
	if err := SyncSnapshotsFromDaemon(ctx, pool, q, stub.servers["srv-1"], []map[string]any{
		{"id": ""},
		{"id": "snap-1", "serverName": "custom-name", "timestamp": "2026-01-01T00:00:00Z", "size": float64(1024), "compressed": true, "path": "/backups/snap-1.tar.gz"},
	}); err != nil {
		t.Fatalf("SyncSnapshotsFromDaemon happy path: %v", err)
	}
	for _, sub := range []string{"UpsertServerSnapshot", "MarkSnapshotsMissingFromDaemonDeleted"} {
		txMu.Lock()
		failTxSQL = sub
		txMu.Unlock()
		if err := SyncSnapshotsFromDaemon(ctx, pool, q, stub.servers["srv-1"], []map[string]any{{"id": "snap-1"}}); err == nil {
			t.Fatalf("SyncSnapshotsFromDaemon fail %s expected err", sub)
		}
	}
	txMu.Lock()
	failTxSQL = ""
	txMu.Unlock()

	// 4. ValidateResourceAllocation (not found, db err, excludeServerID, valid).
	if res, err := ValidateResourceAllocation(ctx, q, "missing-node", 1024, nil, nil, nil, ""); err != nil || res.Valid {
		t.Fatalf("ValidateResourceAllocation missing node: %+v err=%v", res, err)
	}
	if res, err := ValidateResourceAllocation(ctx, q, "n1", 2048, &disk, &cores, &okPort, "srv-1"); err != nil || !res.Valid {
		t.Fatalf("ValidateResourceAllocation valid: %+v err=%v", res, err)
	}
	stub.errBySQL = map[string]error{"GetNodeResourcesByNodeID": dbErr}
	if _, err := ValidateResourceAllocation(ctx, q, "n1", 1024, nil, nil, nil, ""); err == nil {
		t.Fatal("expected ValidateResourceAllocation res err")
	}
	stub.errBySQL = map[string]error{"GetServerByID": dbErr}
	if _, err := ValidateResourceAllocation(ctx, q, "n1", 1024, nil, nil, nil, "srv-1"); err == nil {
		t.Fatal("expected ValidateResourceAllocation exclude err")
	}
	stub.errBySQL = map[string]error{"ListServerPortsExcluding": dbErr}
	if _, err := ValidateResourceAllocation(ctx, q, "n1", 1024, nil, nil, nil, ""); err == nil {
		t.Fatal("expected ValidateResourceAllocation ports err")
	}
	stub.errBySQL = nil
}

func TestW3ChangeVersionProxyModeRecoveryAndEvents(t *testing.T) {
	applog.InitTest()
	owner := "u1"
	stub := &w3SrvDB{
		servers: map[string]db.Server{
			"srv-run":  {ID: "srv-run", Name: "run-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Version: "1.21.1", Status: db.ServerStatusRUNNING, ProxyMode: false, JvmArgs: []byte("[]"), ServerArgs: []byte("[]"), Environment: []byte("{}")},
			"srv-stop": {ID: "srv-stop", Name: "stop-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Version: "1.21.1", Status: db.ServerStatusSTOPPED, ProxyMode: true, JvmArgs: []byte("[]"), ServerArgs: []byte("[]"), Environment: []byte("{}")},
			"srv-vel":  {ID: "srv-vel", Name: "vel-1", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING},
			"srv-bng":  {ID: "srv-bng", Name: "bng-1", NodeID: "n1", Software: db.ServerSoftwareBUNGEECORD, Status: db.ServerStatusRUNNING},
			"srv-prov": {ID: "srv-prov", Name: "prov-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusPROVISIONING, AutoStart: true, OwnerID: &owner},
		},
		withGroup: map[string]db.GetServerByIDWithGroupRow{
			"srv-prov": {ID: "srv-prov", Name: "prov-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusPROVISIONING, AutoStart: true, OwnerID: &owner},
		},
		parents: []db.ListParentsOfServerRow{
			{ParentID: "srv-vel", ChildID: "srv-run"},
		},
		staleRows: []db.ListStaleProvisioningServersRow{
			{ID: "srv-prov"},
			{ID: "srv-missing"},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 2*time.Second)
	ctx := context.Background()

	// Daemon controls controllable per scenario.
	stopOK := true
	stopErr := ""
	replaceOK := true
	startOK := true
	startErr := ""
	velSecretResp := `{"secret":"s3cr3t-fwd"}`
	velOK := true
	readPropsResp := `{"content":"online-mode=true\n","encoding":"utf-8"}`
	readPropsOK := true
	readPropsErr := ""
	writePropsOK := true
	cfgFwdOK := true

	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		resp := &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true}
		switch ev.GetEvent().(type) {
		case *servicespb.ControlEvent_StopServer:
			resp.Success = stopOK
			if stopErr != "" {
				e := stopErr
				resp.Error = &e
			}
			if stopOK {
				targetID := ev.GetStopServer().GetServerId()
				stub.mu.Lock()
				if s, ok := stub.servers[targetID]; ok {
					s.Status = db.ServerStatusSTOPPED
					stub.servers[targetID] = s
				}
				stub.mu.Unlock()
				mgr.RemoveServerFromHeartbeat("n1", targetID)
			}
		case *servicespb.ControlEvent_ReplaceServerJar:
			resp.Success = replaceOK
		case *servicespb.ControlEvent_StartServer:
			resp.Success = startOK
			if startErr != "" {
				e := startErr
				resp.Error = &e
			}
		case *servicespb.ControlEvent_EnsureVelocityForwarding:
			resp.Success = velOK
			resp.PayloadJson = []byte(velSecretResp)
		case *servicespb.ControlEvent_ReadFile:
			resp.Success = readPropsOK
			resp.PayloadJson = []byte(readPropsResp)
			if readPropsErr != "" {
				e := readPropsErr
				resp.Error = &e
			}
		case *servicespb.ControlEvent_WriteFile:
			resp.Success = writePropsOK
		case *servicespb.ControlEvent_ConfigureBackendProxyMode:
			resp.Success = cfgFwdOK
		}
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"srv-run"}})

	// 1. ChangeVersionService: running server -> stop -> replace -> update -> startAfter!
	cv := NewChangeVersionService(q, mgr, nil, nil)
	if !isInactiveLiveStatus(types.ServerStatus_SERVER_STATUS_STOPPED) || isInactiveLiveStatus(types.ServerStatus_SERVER_STATUS_RUNNING) {
		t.Fatal("isInactiveLiveStatus mismatch")
	}
	vTarget := "1.21.4"
	if _, err := cv.performVersionChange(ctx, stub.servers["srv-run"], types.ServerSoftware_SERVER_SOFTWARE_PAPER, vTarget, nil, true); err != nil {
		t.Fatalf("performVersionChange active+startAfter failed: %+v", err)
	}
	// Error branches in stop, replace, start.
	stopOK = false
	stopErr = "cannot stop"
	if err := cv.stopServerForVersionChange(ctx, stub.servers["srv-run"]); err == nil || err.Code != "STOP_FAILED" {
		t.Fatalf("stopServerForVersionChange fail: %+v", err)
	}
	stopOK = true
	stopErr = ""
	cCtx, cCancel := context.WithCancel(ctx)
	cCancel()
	if cv.waitUntilInactive(cCtx, "srv-vel", time.Second) {
		t.Fatal("expected waitUntilInactive false on canceled ctx for running server")
	}
	replaceOK = false
	if err := cv.replaceJarOnNode(ctx, stub.servers["srv-stop"], "1.21.4", nil); err == nil || err.Code != "REPLACE_FAILED" {
		t.Fatalf("replaceJarOnNode fail: %+v", err)
	}
	replaceOK = true
	startOK = false
	startErr = "jvm missing"
	if _, err := cv.startServerAfterVersionChange(ctx, stub.servers["srv-stop"]); err == nil || err.Code != "START_FAILED" {
		t.Fatalf("startServerAfterVersionChange fail: %+v", err)
	}
	startOK = true
	startErr = ""

	// 2. ProxyModeService & helpers: Enable (running + stopped + deferred missing server.properties), Disable (running + stopped), ResolveProxyForwardingOptions, EnsureChildForwarding.
	pm := NewProxyModeService(q, mgr, nil)
	// ResolveProxyForwardingOptions BungeeCord + Velocity errors
	if opts, err := pm.ResolveProxyForwardingOptions(ctx, "srv-bng"); err != nil || !opts.LegacyBungee {
		t.Fatalf("ResolveProxyForwardingOptions bungee: %+v %v", opts, err)
	}
	velOK = false
	if _, err := pm.ResolveProxyForwardingOptions(ctx, "srv-vel"); err == nil {
		t.Fatal("expected velocity forwarding error")
	}
	velOK = true
	velSecretResp = `{bad-json`
	if _, err := pm.ResolveProxyForwardingOptions(ctx, "srv-vel"); err == nil {
		t.Fatal("expected velocity bad json error")
	}
	velSecretResp = `{"secret":""}`
	if _, err := pm.ResolveProxyForwardingOptions(ctx, "srv-vel"); err == nil {
		t.Fatal("expected velocity empty secret error")
	}
	velSecretResp = `{"secret":"s3cr3t-fwd"}`

	// Enable on running server -> stopServerForProxyConfig + UpdateServerProxyMode + read/write server.properties + configureBackendForwarding + startServerAfterProxyConfig!
	sRun := stub.servers["srv-run"]
	sRun.Status = db.ServerStatusRUNNING
	sRun.ProxyMode = false
	stub.servers["srv-run"] = sRun
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"srv-run"}})
	if err := pm.Enable(ctx, "srv-run", "srv-vel"); err != nil {
		t.Fatalf("ProxyMode Enable running failed: %v", err)
	}
	// Enable deferred when server.properties missing returns nil!
	readPropsOK = false
	readPropsErr = "no such file: server.properties"
	if err := pm.Enable(ctx, "srv-stop", "srv-vel"); err != nil {
		t.Fatalf("ProxyMode Enable deferred missing server.properties should return nil, got %v", err)
	}
	readPropsErr = "permission denied"
	if err := pm.EnsureChildForwarding(ctx, "srv-run"); err == nil {
		t.Fatal("expected EnsureChildForwarding error on non-missing read failure")
	}
	readPropsOK = true
	readPropsErr = ""

	// Disable on running server & stopped server.
	sRun.Status = db.ServerStatusRUNNING
	sRun.ProxyMode = true
	stub.servers["srv-run"] = sRun
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"srv-run"}})
	if err := pm.Disable(ctx, "srv-run"); err != nil {
		t.Fatalf("ProxyMode Disable running failed: %v", err)
	}
	sStop := stub.servers["srv-stop"]
	sStop.Status = db.ServerStatusSTOPPED
	sStop.ProxyMode = false
	stub.servers["srv-stop"] = sStop
	if err := pm.Disable(ctx, "srv-stop"); err != nil {
		t.Fatalf("ProxyMode Disable already false stopped failed: %v", err)
	}
	// Helper error paths: non-utf8, bad json, write fail, configure/clear fail, offline node, start non-busy fail.
	readPropsResp = `{"content":"x","encoding":"base64"}`
	if _, err := readServerProperties(ctx, mgr, "n1", "srv-stop"); err == nil {
		t.Fatal("expected non-utf8 error")
	}
	readPropsResp = `{bad`
	if _, err := readServerProperties(ctx, mgr, "n1", "srv-stop"); err == nil {
		t.Fatal("expected parse error")
	}
	readPropsResp = `{"content":"online-mode=true\n","encoding":"utf-8"}`
	writePropsOK = false
	if err := writeServerProperties(ctx, mgr, "n1", "srv-stop", "x"); err == nil {
		t.Fatal("expected write fail")
	}
	writePropsOK = true
	cfgFwdOK = false
	if err := configureBackendForwarding(ctx, mgr, sStop, ProxyForwardingOptions{ForwardingSecret: "s"}); err == nil {
		t.Fatal("expected configureBackendForwarding fail")
	}
	if err := clearBackendForwarding(ctx, mgr, sStop); err == nil {
		t.Fatal("expected clearBackendForwarding fail")
	}
	cfgFwdOK = true
	if _, err := readServerProperties(ctx, mgr, "n-offline", "srv-stop"); err == nil {
		t.Fatal("expected offline error")
	}
	if err := writeServerProperties(ctx, mgr, "n-offline", "srv-stop", "x"); err == nil {
		t.Fatal("expected write offline error")
	}
	startOK = false
	startErr = "fatal crash"
	if err := pm.startServerAfterProxyConfig(ctx, sStop); err == nil {
		t.Fatal("expected startServerAfterProxyConfig fail")
	}
	startOK = true
	startErr = ""

	// 3. ProvisioningRecovery StartLoop + error branches.
	rec := NewProvisioningRecovery(q, mgr, 0)
	if n := rec.recoverStaleProvisioningServers(ctx); n != 1 {
		t.Fatalf("recoverStaleProvisioningServers = %d, want 1", n)
	}
	stub.errBySQL = map[string]error{"ListStaleProvisioningServers": errors.New("db err")}
	if n := rec.recoverStaleProvisioningServers(ctx); n != 0 {
		t.Fatalf("recoverStaleProvisioningServers list err = %d", n)
	}
	stub.errBySQL = map[string]error{"FailTrackingJobsByResource": errors.New("job err")}
	if n := rec.recoverStaleProvisioningServers(ctx); n != 1 {
		t.Fatalf("recoverStaleProvisioningServers job err still recovers = %d", n)
	}
	stub.errBySQL = nil
	rCtx, rCancel := context.WithCancel(ctx)
	rec.StartLoop(rCtx)
	rCancel()

	// 4. Events + Nop adapters + handleProvisionComplete / handleProvisionError branches.
	NopTopologySyncer{}.SyncProxyBackends(ctx, "p1")
	NopTopologySyncer{}.SyncProxiesForChild(ctx, "c1")
	_ = NopChildProxyModeEnsurer{}.EnsureChildForwarding(ctx, "c1")
	NopFleetNotifier{}.PushFleetNotify(ctx, FleetNotifyEvent{ID: "s1"})

	evSvc := NewEvents(q, mgr, NewStatsCache(), NewOrphanSuppressor(nil), nil, nil, nil, nil, w3ErrAero{err: errors.New("aero warn")}, nil)
	evSvc.SetPluginInstaller(w3ErrPlugins{err: errors.New("plugin warn")})
	evSvc.SetProxyModeEnsurer(w3ErrProxyMode{err: errors.New("proxy warn")})

	// ProvisionComplete: wrong node ignored, AutoStart=true with aero/plugins/proxyMode warnings.
	evSvc.handleProvisionComplete(ctx, "n-wrong", "srv-prov", "done")
	evSvc.handleProvisionComplete(ctx, "n1", "srv-prov", "done")
	// ProvisionComplete with AutoStart=false -> STOPPED + fleet notify.
	wgRow := stub.withGroup["srv-prov"]
	wgRow.AutoStart = false
	wgRow.Status = db.ServerStatusPROVISIONING
	stub.withGroup["srv-prov"] = wgRow
	evSvc.handleProvisionComplete(ctx, "n1", "srv-prov", "done")

	// ProvisionError: wrong node ignored, empty message + >2000 char truncation + DB errors.
	evSvc.handleProvisionError(ctx, "n-wrong", "srv-prov", "err")
	evSvc.handleProvisionError(ctx, "n1", "srv-prov", "")
	evSvc.handleProvisionError(ctx, "n1", "srv-prov", strings.Repeat("x", 2100))
	stub.errBySQL = map[string]error{"SetServerErrorStatus": errors.New("err save fail")}
	evSvc.handleProvisionError(ctx, "n1", "srv-prov", "boom")
	stub.errBySQL = nil

	// persistStatusLifecycle branches (including STARTING & DB error paths).
	bootMs := int64(1500)
	_ = evSvc.persistStatusLifecycle(ctx, &types.ServerStatusEvent{ServerId: "srv-run", BootDurationMs: &bootMs}, types.ServerStatus_SERVER_STATUS_RUNNING, "")
	_ = evSvc.persistStatusLifecycle(ctx, &types.ServerStatusEvent{ServerId: "srv-run"}, types.ServerStatus_SERVER_STATUS_STARTING, "")
	_ = evSvc.persistStatusLifecycle(ctx, &types.ServerStatusEvent{ServerId: "srv-run"}, types.ServerStatus_SERVER_STATUS_STOPPED, "")
	_ = evSvc.persistStatusLifecycle(ctx, &types.ServerStatusEvent{ServerId: "srv-run"}, types.ServerStatus_SERVER_STATUS_CRASHED, "oom")
	stub.errBySQL = map[string]error{
		"UpdateServerStatusRunning":  errors.New("err"),
		"UpdateServerStatusStarting": errors.New("err"),
		"UpdateServerStatusStopped":  errors.New("err"),
	}
	_ = evSvc.persistStatusLifecycle(ctx, &types.ServerStatusEvent{ServerId: "srv-run"}, types.ServerStatus_SERVER_STATUS_RUNNING, "")
	_ = evSvc.persistStatusLifecycle(ctx, &types.ServerStatusEvent{ServerId: "srv-run"}, types.ServerStatus_SERVER_STATUS_STARTING, "")
	_ = evSvc.persistStatusLifecycle(ctx, &types.ServerStatusEvent{ServerId: "srv-run"}, types.ServerStatus_SERVER_STATUS_STOPPED, "")
	stub.errBySQL = nil

	// Extra ProxyMode branches: already proxyMode=true (running & stopped, no forwarding opts), unsupported proxy software, missing server, Disable error.
	sRun.Status = db.ServerStatusRUNNING
	sRun.ProxyMode = true
	stub.servers["srv-run"] = sRun
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"srv-run"}})
	if err := pm.enableProxyModeOnServer(ctx, "srv-run", ProxyForwardingOptions{}); err != nil {
		t.Fatalf("enableProxyModeOnServer already enabled running: %v", err)
	}
	sStop.Status = db.ServerStatusSTOPPED
	sStop.ProxyMode = true
	stub.servers["srv-stop"] = sStop
	if err := pm.enableProxyModeOnServer(ctx, "srv-stop", ProxyForwardingOptions{}); err != nil {
		t.Fatalf("enableProxyModeOnServer already enabled stopped: %v", err)
	}
	if err := pm.enableProxyModeOnServer(ctx, "srv-vel", ProxyForwardingOptions{}); err != nil {
		t.Fatalf("enableProxyModeOnServer unsupported software should nil: %v", err)
	}
	if err := pm.Disable(ctx, "srv-vel"); err != nil {
		t.Fatalf("Disable unsupported software should nil: %v", err)
	}
	if err := pm.Disable(ctx, "missing-srv"); err == nil {
		t.Fatal("Disable missing server expected err")
	}
	if err := pm.enableProxyModeOnServer(ctx, "missing-srv", ProxyForwardingOptions{}); err == nil {
		t.Fatal("enableProxyModeOnServer missing expected err")
	}
	// ResolveForChild with no parents & error.
	savedParents := stub.parents
	stub.parents = nil
	if _, has, err := pm.ResolveForChild(ctx, "srv-run"); err != nil || has {
		t.Fatalf("ResolveForChild no parents: has=%v err=%v", has, err)
	}
	stub.errBySQL = map[string]error{"ListParentsOfServer": errors.New("db err")}
	if _, _, err := pm.ResolveForChild(ctx, "srv-run"); err == nil {
		t.Fatal("ResolveForChild db err expected")
	}
	if err := pm.EnsureChildForwarding(ctx, "srv-run"); err == nil {
		t.Fatal("EnsureChildForwarding db err expected")
	}
	stub.errBySQL = nil
	stub.parents = savedParents

	// DesiredSync CleanupNodeOrphans (DB err, offline, daemon fail, daemon success) + scheduleOrphanSweep re-arm.
	ds := NewDesiredSync(q, mgr, nil, nil)
	stub.errBySQL = map[string]error{"ListServersForDesiredSync": errors.New("db err")}
	if res := ds.CleanupNodeOrphans(ctx, "n1", true); res.Success {
		t.Fatalf("CleanupNodeOrphans db err expected failure: %+v", res)
	}
	stub.errBySQL = nil
	if res := ds.CleanupNodeOrphans(ctx, "n-offline", true); res.Success || res.Error != "Node is unavailable" {
		t.Fatalf("CleanupNodeOrphans offline unexpected: %+v", res)
	}
	// Daemon fail (empty error -> default message) + daemon success with parsed failed entry.
	setCtrlResp := func(ok bool, errMsg string, data string) {
		reg.Register("n-clean", func(ev *servicespb.ControlEvent) error {
			cid := ev.GetCorrelationId()
			var ep *string
			if errMsg != "" {
				ep = &errMsg
			}
			var payload []byte
			if data != "" {
				payload = []byte(data)
			}
			go reg.HandleDaemonEvent("n-clean", &servicespb.DaemonEvent{
				Event: &servicespb.DaemonEvent_ControlResponse{
					ControlResponse: &servicespb.ControlResponse{
						CorrelationId: cid,
						Success:       ok,
						Error:         ep,
						PayloadJson:   payload,
					},
				},
			})
			return nil
		}, func() {})
		mgr.RegisterNode("n-clean")
	}
	setCtrlResp(false, "", "")
	if res := ds.CleanupNodeOrphans(ctx, "n-clean", false); res.Success || res.Error == "" {
		t.Fatalf("CleanupNodeOrphans daemon fail unexpected: %+v", res)
	}
	setCtrlResp(true, "", `{"foundServerIds":["o1","o2"],"removedServerIds":["o1"],"failed":[{"serverId":"o2","error":"busy"}]}`)
	if res := ds.CleanupNodeOrphans(ctx, "n-clean", false); !res.Success || len(res.Found) != 2 || len(res.Removed) != 1 || len(res.Failed) != 1 {
		t.Fatalf("CleanupNodeOrphans daemon ok unexpected: %+v", res)
	}
	evSvc.scheduleOrphanSweep("n1")
	evSvc.scheduleOrphanSweep("n1")
	evSvc.mu.Lock()
	if tmr := evSvc.orphanSweep["n1"]; tmr != nil {
		tmr.Stop()
		delete(evSvc.orphanSweep, "n1")
	}
	evSvc.mu.Unlock()
}
