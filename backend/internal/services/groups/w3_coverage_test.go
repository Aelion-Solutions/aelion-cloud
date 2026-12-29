package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type w3GrpPgResult struct {
	fields []pgproto3.FieldDescription
	rows   [][][]byte
	tag    string
	errMsg string
}

func w3GrpStructRow(v any) ([]pgproto3.FieldDescription, [][]byte) {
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
	return fields, row
}

func startW3GrpFakePgPool(t *testing.T, handler func(sql string) w3GrpPgResult) *pgxpool.Pool {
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

func w3GrpRiverJobResult(withDup bool) w3GrpPgResult {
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
		[]byte("88"), []byte(`{}`), []byte("0"), nil, []byte("{}"), ts, []byte("{}"), nil,
		[]byte("template.deploy"), []byte("3"), []byte(`{}`), []byte("2"), []byte("template"),
		[]byte("available"), ts, []byte("{}"), nil, nil,
	}
	if withDup {
		fields = append(fields, pgproto3.FieldDescription{Name: []byte("unique_skipped_as_duplicate"), DataTypeOID: 16})
		row = append(row, []byte("f"))
	}
	return w3GrpPgResult{fields: fields, rows: [][][]byte{row}, tag: "INSERT 0 1"}
}

type w3GrpStubDB struct {
	mu sync.Mutex
	grpCrudDB
	errBySQL       map[string]error
	serversByID    map[string]db.Server
	serverWithGrp  map[string]db.GetServerByIDWithGroupRow
	actorByID      map[string]db.GetAeroActorByIDRow
	ownerServers   []db.ListServersByOwnerForAeroRow
	ownerGroups    []db.ListServerGroupsByOwnerForAeroRow
	lobbyRows      []db.ListOwnerLobbyGroupsForAeroRow
	nodeWithRes    map[string]db.GetNodeWithResourcesByIDRow
	nodeRes        map[string]db.NodeResource
	nodesByID      map[string]db.Node
	nodesBasic     []db.ListNodesBasicRow
	tplDefaults    map[string]db.GetTemplateDefaultsByIDRow
	groupServerIDs map[string][]string
	offlineNodeIDs []string
	syncByTpl      []db.ListTemplateNodeSyncRowsRow
	scalerGroups   []db.ListServerGroupsForScalerRow
	nodeCandidates []db.NodeResource
	upsertRelErr   error
	deleteSrvErrID string
	deletedServers []string
}

func (d *w3GrpStubDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			return err
		}
	}
	return nil
}

func (d *w3GrpStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	err := d.matchErr(sql)
	delErrID := d.deleteSrvErrID
	d.mu.Unlock()
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	if strings.Contains(sql, "DeleteServer") && !strings.Contains(sql, "Group") && len(args) > 0 {
		id := args[0].(string)
		if id == delErrID {
			return pgconn.CommandTag{}, errors.New("delete srv failed")
		}
		d.mu.Lock()
		d.deletedServers = append(d.deletedServers, id)
		delete(d.serversByID, id)
		d.mu.Unlock()
		return pgconn.NewCommandTag("DELETE 1"), nil
	}
	if strings.Contains(sql, "ClaimServerAeroTokens") && len(args) >= 6 {
		id := args[0].(string)
		d.mu.Lock()
		if srv, ok := d.serversByID[id]; ok {
			srv.AeroEnabled = true
			srv.AeroTokenHash = args[1].(*string)
			srv.AeroTokenPrefix = args[2].(*string)
			srv.AeroPanelToken = args[3].(*string)
			srv.AeroControlToken = args[4].(*string)
			srv.AeroControlPort = args[5].(int32)
			d.serversByID[id] = srv
		}
		d.mu.Unlock()
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return d.grpCrudDB.Exec(ctx, sql, args...)
}

func (d *w3GrpStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	err := d.matchErr(sql)
	d.mu.Unlock()
	if err != nil {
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
	case strings.Contains(sql, "ListGroupManagedServerIDsOnNode"):
		nid := args[0].(string)
		return &grpRows{items: toAny(d.groupServerIDs[nid])}, nil
	case strings.Contains(sql, "ListDistinctOfflineGroupNodeIDs"):
		return &grpRows{items: toAny(d.offlineNodeIDs)}, nil
	case strings.Contains(sql, "ListNodesBasic"):
		return &grpRows{items: toAny(d.nodesBasic)}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncRows"):
		return &grpRows{items: toAny(d.syncByTpl)}, nil
	case strings.Contains(sql, "ListServerGroupsForScaler"):
		return &grpRows{items: toAny(d.scalerGroups)}, nil
	case strings.Contains(sql, "ListNodesWithResourcesByIDs"):
		return &grpRows{items: toAny(d.nodeCandidates)}, nil
	case strings.Contains(sql, "ListOwnerLobbyGroupsForAero"):
		return &grpRows{items: toAny(d.lobbyRows)}, nil
	case strings.Contains(sql, "ListServersByOwnerForAero"):
		return &grpRows{items: toAny(d.ownerServers)}, nil
	case strings.Contains(sql, "ListServerGroupsByOwnerForAero"):
		return &grpRows{items: toAny(d.ownerGroups)}, nil
	}
	return d.grpCrudDB.Query(ctx, sql, args...)
}

func (d *w3GrpStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	err := d.matchErr(sql)
	d.mu.Unlock()
	if err != nil {
		return provStubRow{scan: func(...any) error { return err }}
	}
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
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		row, ok := d.serverWithGrp[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		d.mu.Lock()
		srv, ok := d.serversByID[strArg]
		d.mu.Unlock()
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(srv, dest) }}
	case strings.Contains(sql, "GetAeroActorByID"):
		a, ok := d.actorByID[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(a, dest) }}
	case strings.Contains(sql, "GetNodeWithResourcesByID"):
		r, ok := d.nodeWithRes[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(r, dest) }}
	case strings.Contains(sql, "GetNodeResourcesByNodeID"):
		r, ok := d.nodeRes[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(r, dest) }}
	case strings.Contains(sql, "GetNodeByID"):
		n, ok := d.nodesByID[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(n, dest) }}
	case strings.Contains(sql, "GetTemplateDefaultsByID"):
		r, ok := d.tplDefaults[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(r, dest) }}
	case strings.Contains(sql, "CreateAeroControlPortAllocation"):
		alloc := db.ServerPortAllocation{ID: args[0].(string), ServerID: args[1].(string), NodeID: args[2].(string), Port: args[3].(int32)}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(alloc, dest) }}
	case strings.Contains(sql, "UpsertServerRelation"):
		if d.upsertRelErr != nil {
			return provStubRow{scan: func(...any) error { return d.upsertRelErr }}
		}
		rel := db.ServerRelation{ID: args[0].(string), ParentID: args[1].(string), ChildID: args[2].(string), Role: args[3].(db.ProxyRelationRole), CreatedAt: time.Now()}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(rel, dest) }}
	case strings.Contains(sql, "UpsertServerMember"):
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(db.ServerMember{ID: "m1"}, dest) }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		slug := "admin"
		row := db.GetUserRoleAndPermissionsRow{RoleSlug: &slug, Permissions: []byte(`["*"]`)}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
	case strings.Contains(sql, "GetServerGroupForDrain"):
		g, ok := d.groupsByID[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		row := db.GetServerGroupForDrainRow{ID: g.ID, Status: g.Status, Scaling: g.Scaling, TemplateDeploy: g.TemplateDeploy}
		return provStubRow{scan: func(dest ...any) error { return scanGroupStruct(row, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		return provStubRow{scan: func(dest ...any) error {
			return scanGroupStruct(db.SumServerResourcesForNodeRow{}, dest)
		}}
	case strings.Contains(sql, "IsNodeRecentlyActive"):
		return provStubRow{scan: func(dest ...any) error { *dest[0].(*bool) = false; return nil }}
	case strings.Contains(sql, "GetServerGroupScaling"):
		g, ok := d.groupsByID[strArg]
		if !ok {
			return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return provStubRow{scan: func(dest ...any) error { *dest[0].(*[]byte) = g.Scaling; return nil }}
	}
	return d.grpCrudDB.QueryRow(ctx, sql, args...)
}

func TestW3GroupsAdapterEvacuatePurgeProvisionAndRollout(t *testing.T) {
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	owner := "usr-owner"
	rev := int32(2)
	fc := int32(3)
	cs := "sha-abc"
	gid := "grp-1"
	lobbyGid := "grp-lobby"
	lobbySrvID := "srv-lobby"
	lobbySrvName := "lobby-1"
	runStatus := db.ServerStatusRUNNING
	paperSw := db.ServerSoftwarePAPER
	nodeID := "n1"
	maxP := int32(20)
	curP := int32(1)
	panelTok := "aero_1234_tok"
	ctrlTok := "act_tok"
	tokHash := aero.HashAeroToken(panelTok)

	stub := &w3GrpStubDB{
		grpCrudDB: grpCrudDB{
			groupsByID: map[string]db.GetServerGroupByIDRow{
				gid: {
					ID: gid, Name: "Bedwars", Type: db.ServerTypeGAME, Status: db.GroupStatusPAUSED,
					TemplateID: "tpl-1", TemplateRevision: &rev, TemplateFileCount: &fc, TemplateChecksum: &cs,
					Scaling:        []byte(`{"enabled":true,"minInstances":1,"maxInstances":3}`),
					ServerConfig:   []byte(`{"proxyServerId":"proxy-1","proxyRole":"backend"}`),
					TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":1}`),
				},
			},
			templates: map[string]db.Template{
				"tpl-1": {
					ID: "tpl-1", Name: "BW", ServerSoftware: db.ServerSoftwarePAPER,
					MinecraftVersion: "1.21.4", Revision: 2, Checksum: &cs,
					DefaultConfig: []byte(`{"memory":2048}`), AllowedNodeIds: []byte(`["n1"]`),
				},
			},
			summaries: []db.ListGroupServerSummariesRow{
				{ID: "srv-old", TemplateID: &[]string{"tpl-1"}[0], TemplateRevision: &[]int32{1}[0]},
			},
		},
		serversByID: map[string]db.Server{
			"proxy-1": {ID: "proxy-1", Name: "vel-1", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING},
			"srv-1": {
				ID: "srv-1", Name: "bw-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING,
				AeroEnabled: true, AeroTokenHash: &tokHash, AeroPanelToken: &panelTok, AeroControlToken: &ctrlTok, AeroControlPort: 25580,
			},
			"srv-purge-ok":    {ID: "srv-purge-ok", Name: "p1", NodeID: "n-off"},
			"srv-purge-bad":   {ID: "srv-purge-bad", Name: "p2", NodeID: "n-off"},
			"srv-purge-clean": {ID: "srv-purge-clean", Name: "p3", NodeID: "n-clean"},
		},
		serverWithGrp: map[string]db.GetServerByIDWithGroupRow{
			"srv-1": {ID: "srv-1", Name: "bw-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "n1", MaxPlayers: 20, CurrentPlayers: 2},
		},
		actorByID: map[string]db.GetAeroActorByIDRow{
			"srv-1": {ID: "srv-1", OwnerID: &owner},
		},
		ownerServers: []db.ListServersByOwnerForAeroRow{
			{ID: lobbySrvID, Name: lobbySrvName, Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "n1", MaxPlayers: 20, CurrentPlayers: 1, GroupID: &lobbyGid},
		},
		ownerGroups: []db.ListServerGroupsByOwnerForAeroRow{
			{ID: lobbyGid, Name: "Lobby", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE},
		},
		lobbyRows: []db.ListOwnerLobbyGroupsForAeroRow{
			{ID: lobbyGid, Name: "Lobby", Scaling: []byte(`{}`), ServerID: &lobbySrvID, ServerName: &lobbySrvName, Status: &runStatus, Software: &paperSw, NodeID: &nodeID, MaxPlayers: &maxP, CurrentPlayers: &curP},
		},
		nodeWithRes: map[string]db.GetNodeWithResourcesByIDRow{
			"n1": {ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000, PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte("[]")},
		},
		nodeRes: map[string]db.NodeResource{
			"n1": {NodeID: "n1", PortRangeStart: 25565, PortRangeEnd: 25600},
		},
		nodesByID: map[string]db.Node{
			"n1": {ID: "n1", Name: "Node 1", Hostname: "edge.example.com"},
		},
		nodesBasic: []db.ListNodesBasicRow{{ID: "n1", Name: "Node 1"}},
		tplDefaults: map[string]db.GetTemplateDefaultsByIDRow{
			"tpl-1": {DefaultRam: 2048, DefaultDisk: 10240, DefaultCores: 2, Revision: 2},
		},
		groupServerIDs: map[string][]string{
			"n-off": {"srv-purge-ok", "srv-purge-bad"},
			"n-skp": {"srv-purge-ok"},
		},
		offlineNodeIDs: []string{"n-skp", "n-off"},
		deleteSrvErrID: "srv-purge-bad",
	}

	pool := startW3GrpFakePgPool(t, func(sql string) w3GrpPgResult {
		switch {
		case strings.Contains(sql, "INSERT INTO servers"):
			created := db.Server{
				ID: "srv-managed-new", Name: "bw-managed", NodeID: "n1",
				Software: db.ServerSoftwarePAPER, Version: "1.21.4",
				Status: db.ServerStatusPROVISIONING, ManagementType: db.ServerManagementTypeGROUP,
				Port: 25565, Memory: 2048, MaxPlayers: 20, JvmArgs: []byte("[]"), ServerArgs: []byte("[]"), Environment: []byte("{}"),
			}
			stub.mu.Lock()
			stub.serversByID[created.ID] = created
			stub.mu.Unlock()
			fields, row := w3GrpStructRow(created)
			return w3GrpPgResult{fields: fields, rows: [][][]byte{row}, tag: "SELECT 1"}
		case strings.Contains(sql, "CreateJobIdempotent"):
			fields, row := w3GrpStructRow(db.Job{
				ID: "job-grp-1", Type: db.JobTypeTEMPLATEDEPLOY, Status: db.JobStatusPENDING,
				Payload: []byte(`{}`), MaxAttempts: 3, CreatedAt: time.Now(),
			})
			return w3GrpPgResult{fields: fields, rows: [][][]byte{row}, tag: "SELECT 1"}
		case strings.Contains(sql, "river_job") && strings.Contains(sql, "INSERT"):
			return w3GrpRiverJobResult(strings.Contains(sql, "unique_skipped_as_duplicate"))
		default:
			return w3GrpPgResult{tag: "UPDATE 1"}
		}
	})

	q := db.New(stub)
	st := &store.Store{Pool: pool, Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	setSvc := settings.NewService(st, nil)
	srvSvc := servers.NewService(st, mgr, setSvc, nil, nil, nil)
	accessSvc := servers.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "admin"}))
	topoSvc := topology.NewService(q, mgr, nil)
	sec := secrets.NewManager()
	aeroSvc := aero.NewService(q, mgr, setSvc, sec, servers.NewStatsCache(), rdb)
	rc, err := jobs.NewClient(pool, jobs.RegisterWorkers(jobs.WorkerDeps{Log: slog.Default()}), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	disp := jobs.NewDispatcher(st, rc)

	svc := NewService(q, mgr, srvSvc, accessSvc, setSvc, nil, topoSvc, aeroSvc, nil, disp)
	ctx := context.Background()

	// Daemon responder controllable for Aero evacuate tests.
	injectOK := true
	listPlayersJSON := `{"players":[{"uuid":"p1","name":"Steve"}]}`
	listPlayersOK := true
	// Looks at the player list after a transfer until the player is gone, 0 to keep the list as it is.
	listsUntilOut, listsAfterTransfer := 0, 0
	kickOK := true
	transferOK := true
	var transferTargets []string
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		resp := &servicespb.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true}
		switch ev.GetEvent().(type) {
		case *servicespb.ControlEvent_ReadFile:
			resp.PayloadJson = []byte(`{"content":"[servers]\n","encoding":"utf-8"}`)
		case *servicespb.ControlEvent_EnsureAeroConfig:
			resp.Success = injectOK
			resp.PayloadJson = []byte(`{"written":true}`)
		case *servicespb.ControlEvent_AeroListPlayers:
			resp.Success = listPlayersOK
			resp.PayloadJson = []byte(listPlayersJSON)
			if listsUntilOut > 0 && len(transferTargets) > 0 {
				if listsAfterTransfer++; listsAfterTransfer >= listsUntilOut {
					resp.PayloadJson = []byte(`{"players":[]}`)
				}
			}
		case *servicespb.ControlEvent_AeroKickPlayer:
			resp.Success = kickOK
		case *servicespb.ControlEvent_AeroTransferPlayer:
			resp.Success = transferOK
			transferTargets = append(transferTargets, ev.GetAeroTransferPlayer().GetProxyServerName())
		}
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{lobbySrvID, "srv-1"}})

	// 1. AeroAdapter.CreateGroup (both success and error).
	adapter := AeroAdapter{Svc: svc}
	if _, err := adapter.CreateGroup(ctx, aero.GroupCreateInput{Name: "Bad", TemplateID: "missing", Type: "game"}); err == nil {
		t.Fatal("expected AeroAdapter invalid template error")
	}
	stub.groupsByID["placeholder"] = stub.groupsByID[gid]
	if _, err := adapter.CreateGroup(ctx, aero.GroupCreateInput{
		Name: "NewGrp", TemplateID: "tpl-1", Type: "game", NodeSelector: &aero.GroupNodeSelectorInput{Tags: []string{"eu"}},
	}); err != nil && err.Code != "NOT_FOUND" {
		t.Fatalf("AeroAdapter unexpected err: %+v", err)
	}

	// 2. EvacuateOccupiedDrainServer: all outcomes!
	type evacIn = struct {
		ServerID, GroupID, GroupType, OwnerID string
		CapacityDrain                         CapacityDrainState
		IsDrainStillActive                    func(context.Context) bool
	}
	injectOK = false
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1"}); r.Kind != "passive" {
		t.Fatalf("inject fail = %+v", r)
	}
	injectOK = true
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", IsDrainStillActive: func(context.Context) bool { return false }}); r.Kind != "cancelled" {
		t.Fatalf("cancelled pre-list = %+v", r)
	}
	listPlayersOK = false
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1"}); r.Kind != "passive" {
		t.Fatalf("list fail = %+v", r)
	}
	listPlayersOK = true
	listPlayersJSON = `{"players":[]}`
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1"}); r.Kind != "empty" {
		t.Fatalf("empty players = %+v", r)
	}
	listPlayersJSON = `{"players":[{"uuid":"p1","name":"Steve"}]}`
	// Lobby kick: success, all fail, cancelled mid-loop.
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupType: "LOBBY"}); r.Kind != "evacuated" || r.Mode != "kick" || r.Count != 1 {
		t.Fatalf("lobby kick = %+v", r)
	}
	kickOK = false
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupType: "lobby"}); r.Kind != "passive" {
		t.Fatalf("lobby all kicks failed = %+v", r)
	}
	kickOK = true
	calls := 0
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupType: "lobby", IsDrainStillActive: func(context.Context) bool { calls++; return calls == 1 }}); r.Kind != "cancelled" {
		t.Fatalf("lobby cancelled mid-loop = %+v", r)
	}
	// Non-lobby transfer: no owner -> waiting_lobby, no lobby -> waiting_lobby, transfer ok, all transfer fail, cancelled mid-loop.
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupType: "GAME"}); r.Kind != "waiting_lobby" {
		t.Fatalf("no owner = %+v", r)
	}
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupID: gid, GroupType: "GAME", OwnerID: owner}); r.Kind != "evacuated" || r.Mode != "transfer" {
		t.Fatalf("game transfer = %+v", r)
	}
	transferOK = false
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupID: gid, GroupType: "GAME", OwnerID: owner}); r.Kind != "passive" {
		t.Fatalf("game transfer fail = %+v", r)
	}
	transferOK = true
	calls = 0
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupID: gid, GroupType: "GAME", OwnerID: owner, IsDrainStillActive: func(context.Context) bool { calls++; return calls == 1 }}); r.Kind != "cancelled" {
		t.Fatalf("game cancelled mid-loop = %+v", r)
	}
	savedLobbies := stub.lobbyRows
	stub.lobbyRows = nil
	if r := svc.EvacuateOccupiedDrainServer(ctx, evacIn{ServerID: "srv-1", GroupID: gid, GroupType: "GAME", OwnerID: owner}); r.Kind != "waiting_lobby" {
		t.Fatalf("no joinable lobby = %+v", r)
	}
	stub.lobbyRows = savedLobbies

	// Rollout evacuation: never back onto the server that is replaced.
	aeroSvc.SetFleetCacheTTL(0)
	savedServers, savedGroups := stub.ownerServers, stub.ownerGroups
	member := func(id string, players int32) db.ListServersByOwnerForAeroRow {
		return db.ListServersByOwnerForAeroRow{ID: id, Name: id, Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "n1", MaxPlayers: 20, CurrentPlayers: players, GroupID: &gid}
	}
	stub.ownerGroups = append(slices.Clone(savedGroups), db.ListServerGroupsByOwnerForAeroRow{
		ID: gid, Name: "Bedwars", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE,
	})
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{lobbySrvID, "srv-1", "srv-2"}})
	for _, tc := range []struct {
		name       string
		sibling    bool
		lobby      bool
		lobbyFirst bool
		want       string
	}{
		{"full, only member", false, true, true, "lobby-1"},
		{"full, with sibling", true, true, true, "lobby-1"},
		{"full, no lobby, with sibling", true, false, true, "srv-2"},
		{"full, nowhere to go", false, false, true, ""},
		{"gradual, only member", false, true, false, "lobby-1"},
		{"gradual, with new server", true, true, false, "srv-2"},
	} {
		stub.ownerServers = append(slices.Clone(savedServers), member("srv-1", 0))
		if tc.sibling {
			stub.ownerServers = append(stub.ownerServers, member("srv-2", 5))
		}
		stub.lobbyRows = nil
		if tc.lobby {
			stub.lobbyRows = savedLobbies
		}
		transferTargets = nil
		moved, left := svc.evacuateRolloutServerPlayers(ctx, "srv-1", gid, "GAME", owner, tc.lobbyFirst)
		if tc.want == "" {
			if moved != 0 || left != 1 || len(transferTargets) != 0 {
				t.Fatalf("%s: moved=%d left=%d targets=%v", tc.name, moved, left, transferTargets)
			}
			continue
		}
		if moved != 1 || left != 0 || !slices.Equal(transferTargets, []string{tc.want}) {
			t.Fatalf("%s: moved=%d left=%d targets=%v, want %s", tc.name, moved, left, transferTargets, tc.want)
		}
	}
	stub.ownerServers, stub.ownerGroups, stub.lobbyRows = savedServers, savedGroups, savedLobbies

	// A full rollout sends players to the lobby and deletes the server only after they left.
	fullRow := stub.groupsByID[gid]
	savedDeploy := fullRow.TemplateDeploy
	fullRow.OwnerID = &owner
	fullRow.TemplateDeploy = []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"full","startedAt":"2026-01-01T00:00:00Z","targetTemplateId":"tpl-1","targetRevision":2}}`)
	stub.groupsByID[gid] = fullRow
	fullRollout := ParseTemplateDeploy(fullRow.TemplateDeploy).Rollout
	occupied := stub.serversByID["srv-1"]
	for _, tc := range []struct {
		name          string
		listsUntilOut int
		wantEvacuated int
	}{
		{"players leave", 2, 1},
		{"player never leaves", -1, 0},
	} {
		occupied.CurrentPlayers = 1
		stub.serversByID["srv-1"] = occupied
		stub.ownerServers = append(slices.Clone(savedServers), member("srv-1", 1), member("srv-2", 0))
		stub.ownerGroups = append(slices.Clone(savedGroups), db.ListServerGroupsByOwnerForAeroRow{
			ID: gid, Name: "Bedwars", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE,
		})
		transferTargets, listsAfterTransfer, listsUntilOut = nil, 0, tc.listsUntilOut
		deleted, evacuated, cancelled, svcErr := svc.deleteServersForFullRollout(ctx, fullRow, fullRollout,
			GroupTemplateRolloutTarget{TemplateID: "tpl-1", Revision: 2},
			[]db.ListGroupServerSummariesRow{{ID: "srv-1", TemplateID: &[]string{"tpl-1"}[0], TemplateRevision: &[]int32{1}[0], ManagementType: db.ServerManagementTypeGROUP}})
		if svcErr != nil || cancelled || deleted != 1 || evacuated != tc.wantEvacuated {
			t.Fatalf("%s: deleted=%d evacuated=%d cancelled=%v err=%+v", tc.name, deleted, evacuated, cancelled, svcErr)
		}
		if len(transferTargets) == 0 || transferTargets[0] != "lobby-1" {
			t.Fatalf("%s: targets=%v, want the lobby first", tc.name, transferTargets)
		}
		if tc.listsUntilOut > 0 && listsAfterTransfer < tc.listsUntilOut {
			t.Fatalf("%s: deleted after %d looks, players needed %d to leave", tc.name, listsAfterTransfer, tc.listsUntilOut)
		}
		if tc.listsUntilOut < 0 && len(transferTargets) != 2 {
			t.Fatalf("%s: %d transfers, want a second try", tc.name, len(transferTargets))
		}
	}
	occupied.CurrentPlayers = 0
	stub.serversByID["srv-1"] = occupied
	fullRow.TemplateDeploy = savedDeploy
	fullRow.OwnerID = nil
	stub.groupsByID[gid] = fullRow
	stub.ownerServers, stub.ownerGroups = savedServers, savedGroups
	listsUntilOut = 0

	// 3. NodeLifecycle + PurgeEphemeralGroupServersOnNode / OnOfflineNodes.
	nl := NewNodeLifecycle(svc)
	nl.bootGrace = 0
	nl.offlineArmed["n-off"] = struct{}{}
	nl.ScheduleEphemeralPurge("n-skp")
	nl.ScheduleEphemeralPurge("n-skp") // re-arms existing timer
	if !nl.HasPendingPurge("n-skp") {
		t.Fatal("expected pending purge for n-skp")
	}
	purgeRes, err := svc.PurgeEphemeralGroupServersOnOfflineNodes(ctx, []string{"n1"}, nl)
	if err != nil || purgeRes.Purged != 1 || purgeRes.Failed != 1 {
		t.Fatalf("PurgeEphemeralGroupServersOnOfflineNodes: %+v err=%v", purgeRes, err)
	}
	nl.CancelEphemeralPurge("n-skp")
	// Clean-only purge logs Info branch.
	stub.deleteSrvErrID = ""
	stub.groupServerIDs["n-clean"] = []string{"srv-purge-clean"}
	if pr, err := svc.PurgeEphemeralGroupServersOnNode(ctx, "n-clean"); err != nil || pr.Purged != 1 {
		t.Fatalf("PurgeEphemeralGroupServersOnNode clean: %+v err=%v", pr, err)
	}

	// 4. CreateGroupManagedServer (happy path + owner warn + attach rollback + provision error).
	grpRow := db.ListServerGroupsForScalerRow{
		ID: gid, Name: "Bedwars", Type: db.ServerTypeGAME, TemplateID: "tpl-1",
		OwnerID: &owner, ServerConfig: []byte(`{"proxyServerId":"proxy-1","proxyRole":"backend"}`),
	}
	createdSrv, svcErr := svc.CreateGroupManagedServer(ctx, grpRow, "bw-auto-1", "n1")
	if svcErr != nil || createdSrv.ID != "srv-managed-new" {
		t.Fatalf("CreateGroupManagedServer happy path: %+v err=%+v", createdSrv, svcErr)
	}
	stub.upsertRelErr = errors.New("attach fail")
	if _, err := svc.CreateGroupManagedServer(ctx, grpRow, "bw-auto-2", "n1"); err == nil {
		t.Fatal("expected CreateGroupManagedServer rollback error on attach fail")
	}
	stub.upsertRelErr = nil
	if _, err := svc.CreateGroupManagedServer(ctx, db.ListServerGroupsForScalerRow{ID: gid, TemplateID: "missing-tpl"}, "x", "n1"); err == nil {
		t.Fatal("expected provision error")
	}

	// 5. QueueTemplateApply (happy path with fake pg pool + nil jobs error).
	if jobID, err := svc.QueueTemplateApply(ctx, "srv-1", "tpl-1", "n1", owner); err != nil || jobID == "" {
		t.Fatalf("QueueTemplateApply failed: id=%q err=%+v", jobID, err)
	}

	// 6. Rollout & resolveRequiredNodeIDsForGroup & ensureTemplateSyncedForGroup & beginFullRollout.
	// With servers in group:
	stub.scalerRows = []db.ListGroupServersForScalerRow{{ID: "srv-1", NodeID: "n1"}}
	if reqNodes, err := svc.resolveRequiredNodeIDsForGroup(ctx, gid, "tpl-1"); err != nil || len(reqNodes) != 1 {
		t.Fatalf("resolveRequiredNodeIDsForGroup with servers: %v err=%v", reqNodes, err)
	}
	// Empty servers + allowedNodeIds, then empty allowedNodeIds + connected, then empty connected -> ListNodesBasic.
	stub.scalerRows = nil
	if reqNodes, err := svc.resolveRequiredNodeIDsForGroup(ctx, gid, "tpl-1"); err != nil || len(reqNodes) != 1 {
		t.Fatalf("resolveRequiredNodeIDsForGroup allowed: %v err=%v", reqNodes, err)
	}
	tCopy := stub.templates["tpl-1"]
	tCopy.AllowedNodeIds = nil
	stub.templates["tpl-1"] = tCopy
	if reqNodes, err := svc.resolveRequiredNodeIDsForGroup(ctx, gid, "tpl-1"); err != nil || len(reqNodes) != 1 {
		t.Fatalf("resolveRequiredNodeIDsForGroup connected: %v err=%v", reqNodes, err)
	}
	// ensureTemplateSyncedForGroup queues sync job (NeedsSync=true) when not synced, and errors when syncing.
	if res, err := svc.StartFullRollout(ctx, gid, owner); err != nil || !res.NeedsSync || res.SyncJobID == "" {
		t.Fatalf("StartFullRollout needs sync: %+v err=%+v", res, err)
	}
	stub.syncByTpl = []db.ListTemplateNodeSyncRowsRow{{NodeID: "n1", Status: db.TemplateSyncStateSYNCING}}
	if _, err := svc.ensureTemplateSyncedForGroup(ctx, gid, "tpl-1", owner); err == nil || err.Code != "SYNC_IN_PROGRESS" {
		t.Fatalf("ensureTemplateSyncedForGroup syncing: %+v", err)
	}
	// When synced -> beginFullRollout enqueues GROUPTEMPLATEROLLOUT!
	stub.syncByTpl = []db.ListTemplateNodeSyncRowsRow{{NodeID: "n1", Status: db.TemplateSyncStateSYNCED, Checksum: &cs}}
	if res, err := svc.StartFullRollout(ctx, gid, owner); err != nil || res.JobID == "" {
		t.Fatalf("StartFullRollout ready: %+v err=%+v", res, err)
	}

	// 7. CancelCapacityDrain branches + AutoScaler Start/Stop/TriggerOnNodeConnect/setGroupCapacityStatus/heal/drain/reclaim.
	if _, err := svc.CancelCapacityDrain(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CancelCapacityDrain missing: %+v", err)
	}
	if _, err := svc.CancelCapacityDrain(ctx, gid); err != nil {
		t.Fatalf("CancelCapacityDrain not draining fast path: %+v", err)
	}
	if _, err := svc.StartCapacityDrain(ctx, gid, &[]string{"Bye"}[0]); err != nil {
		t.Fatalf("StartCapacityDrain: %+v", err)
	}
	if _, err := svc.CancelCapacityDrain(ctx, gid); err != nil {
		t.Fatalf("CancelCapacityDrain active: %+v", err)
	}

	scaler := svc.Scaler()
	scaler.lastScaleActionAt = map[string]time.Time{}
	scaler.lastEvacuateAt = map[string]time.Time{}
	scaler.lastEvaluatedAt = map[string]time.Time{}
	scaler.groupsInProgress = map[string]struct{}{}
	scaler.consecutiveCreateFailures = map[string]int{}
	scaler.pendingTerminalTriggers = map[string]*time.Timer{}
	scaler.pendingRetryAfterInProgress = map[string]struct{}{}
	// Run Start/Stop lifecycle on an isolated AutoScaler/Service with an empty DB
	// so the background goroutine exits cleanly on context cancellation without
	// racing against subsequent mutations to stub or a concurrent manual Stop().
	loopStub := &w3GrpStubDB{}
	loopSvc := NewService(db.New(loopStub), mgr, srvSvc, accessSvc, setSvc, nil, topoSvc, aeroSvc, nil, disp)
	loopScaler := loopSvc.Scaler()
	sCtx, sCancel := context.WithCancel(ctx)
	loopScaler.Start(sCtx, 0)
	loopScaler.Start(sCtx, time.Hour) // already running no-op
	loopScaler.TriggerForGroup(gid, "test")
	loopScaler.TriggerForGroup(gid, "test-replace") // stops previous pending trigger
	sCancel()

	scaler.TriggerOnNodeConnect()
	scaler.mu.Lock()
	scaler.evaluationInProgress = true
	scaler.mu.Unlock()
	scaler.TriggerOnNodeConnect() // sets evaluationPending
	scaler.mu.Lock()
	scaler.evaluationInProgress = false
	scaler.mu.Unlock()

	// setGroupCapacityStatus branches
	scaler.setGroupCapacityStatus(ctx, gid, ScalingConfig{Enabled: true, MinInstances: 2}, 1, 1)
	scaler.setGroupCapacityStatus(ctx, gid, ScalingConfig{Enabled: true, MinInstances: 0}, 0, 1)
	scaler.setGroupCapacityStatus(ctx, gid, ScalingConfig{Enabled: true, MinInstances: 1}, 1, 1)

	// healUnhealthyMember: provision error, no eligible node, success!
	scaler.healUnhealthyMember(ctx, db.ListServerGroupsForScalerRow{ID: gid, TemplateID: "missing"}, ScalingConfig{}, nil, db.ListGroupServersForScalerRow{ID: "u1"}, 0, 1)
	scaler.healUnhealthyMember(ctx, grpRow, ScalingConfig{Enabled: true, MinInstances: 1}, nil, db.ListGroupServersForScalerRow{ID: "u1"}, 0, 1)
	stub.nodeCandidates = []db.NodeResource{
		{ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 100000},
	}
	scaler.healUnhealthyMember(ctx, grpRow, ScalingConfig{Enabled: true, MinInstances: 1}, nil, db.ListGroupServersForScalerRow{ID: "u1"}, 0, 1)

	// handleCapacityDrain: empty group clears drain, stopped empty deletes, running empty stops, occupied evacuates.
	startedAt := time.Now().UTC().Format(time.RFC3339)
	drainScaling, _ := json.Marshal(ScalingConfig{CapacityDrain: &CapacityDrainState{StartedAt: startedAt}})
	gRow := stub.groupsByID[gid]
	gRow.Scaling = drainScaling
	stub.groupsByID[gid] = gRow
	drainState := CapacityDrainState{StartedAt: startedAt}
	rtMap := livestatus.RuntimeMap{"n1": {NodeConnected: true, RunningServerIDs: []string{"srv-1"}}}

	// 0 group managed -> clears drain
	scaler.handleCapacityDrain(ctx, grpRow, drainState, nil, nil, rtMap)
	// Restore drain, test empty stopped delete, running empty stop, occupied evacuate.
	gRow.Scaling = drainScaling
	stub.groupsByID[gid] = gRow
	scaler.handleCapacityDrain(ctx, grpRow, drainState, []db.ListGroupServersForScalerRow{
		{ID: "srv-stopped", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusSTOPPED, CurrentPlayers: 0},
	}, nil, rtMap)
	scaler.handleCapacityDrain(ctx, grpRow, drainState, []db.ListGroupServersForScalerRow{
		{ID: "srv-1", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusRUNNING, CurrentPlayers: 0},
	}, nil, rtMap)
	scaler.handleCapacityDrain(ctx, grpRow, drainState, []db.ListGroupServersForScalerRow{
		{ID: "srv-1", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusRUNNING, CurrentPlayers: 3},
	}, nil, rtMap)

	// reclaimEmptyStoppedMembers with cleaned > 0 & failed > 0.
	stub.deleteSrvErrID = "srv-reclaim-fail"
	scaler.reclaimEmptyStoppedMembers(ctx, grpRow, ScalingConfig{Enabled: true, MinInstances: 1}, []db.ListGroupServersForScalerRow{
		{ID: "srv-reclaim-ok", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusSTOPPED, CurrentPlayers: 0},
		{ID: "srv-reclaim-fail", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP, Status: db.ServerStatusSTOPPED, CurrentPlayers: 0},
	}, rtMap, 0, 1)

	// CRUD DB error branches (FindAll, FindByID, Create, Update, DeleteGroup, ReleaseServers) + Rollout + Drain + Reclaim.
	dbErr := errors.New("db fail")
	stub.errBySQL = map[string]error{"ListServerGroups": dbErr}
	if _, err := svc.FindAll(ctx, ""); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindAll err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetServerGroupByID": dbErr}
	if _, err := svc.FindByID(ctx, gid, ""); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindByID err: %+v", err)
	}
	stub.errBySQL = map[string]error{"FindServerGroupIDByName": dbErr}
	if _, err := svc.Create(ctx, CreateInput{Name: "X", TemplateID: "tpl-1", Type: "game"}); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create find err: %+v", err)
	}
	stub.errBySQL = map[string]error{"InsertServerGroup": dbErr}
	if _, err := svc.Create(ctx, CreateInput{Name: "X", TemplateID: "tpl-1", Type: "game"}); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create insert err: %+v", err)
	}
	stub.errBySQL = map[string]error{"DeleteServerGroup": dbErr}
	if _, err := svc.DeleteGroup(ctx, gid); err == nil {
		t.Fatal("DeleteGroup expected err")
	}
	stub.errBySQL = map[string]error{"CountServersInGroup": dbErr}
	if _, err := svc.DeleteGroup(ctx, gid); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteGroup count err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetServerGroupByID": dbErr}
	if _, err := svc.DeleteGroup(ctx, gid); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteGroup fetch err: %+v", err)
	}
	stub.errBySQL = map[string]error{"ListServerIDsInGroup": dbErr}
	if _, err := svc.ReleaseServers(ctx, gid); err == nil {
		t.Fatal("ReleaseServers expected err")
	}
	stub.errBySQL = map[string]error{"GetServerGroupByID": dbErr}
	if _, err := svc.ReleaseServers(ctx, gid); err == nil || err.Code != "RELEASE_ERROR" {
		t.Fatalf("ReleaseServers fetch err: %+v", err)
	}
	stub.errBySQL = map[string]error{"ReleaseServersFromGroup": dbErr}
	stub.serverIDs = []string{"srv-1"}
	if _, err := svc.ReleaseServers(ctx, gid); err == nil || err.Code != "RELEASE_ERROR" {
		t.Fatalf("ReleaseServers exec err: %+v", err)
	}
	stub.errBySQL = nil

	// ReleaseServers NOT_FOUND, empty, and happy path + DeleteGroup NOT_FOUND, GROUP_NOT_EMPTY, happy path.
	if _, err := svc.ReleaseServers(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ReleaseServers missing: %+v", err)
	}
	if n, err := svc.ReleaseServers(ctx, gid); err != nil || n != 1 {
		t.Fatalf("ReleaseServers ok: n=%d err=%+v", n, err)
	}
	stub.serverIDs = nil
	if n, err := svc.ReleaseServers(ctx, gid); err != nil || n != 0 {
		t.Fatalf("ReleaseServers empty: n=%d err=%+v", n, err)
	}
	if _, err := svc.DeleteGroup(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("DeleteGroup missing: %+v", err)
	}

	// Update NO_UPDATES + CAPACITY_DRAIN_IN_PROGRESS + UPDATE_ERROR.
	if _, err := svc.Update(ctx, gid, UpdateInput{}); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("Update NO_UPDATES: %+v", err)
	}
	activeStatus := "active"
	gDrain := stub.groupsByID[gid]
	gDrain.Scaling = drainScaling
	stub.groupsByID[gid] = gDrain
	if _, err := svc.Update(ctx, gid, UpdateInput{Scaling: &ScalingConfig{Enabled: true}}); err == nil || err.Code != "CAPACITY_DRAIN_IN_PROGRESS" {
		t.Fatalf("Update scaling during drain: %+v", err)
	}
	if _, err := svc.Update(ctx, gid, UpdateInput{Status: &activeStatus}); err == nil || err.Code != "CAPACITY_DRAIN_IN_PROGRESS" {
		t.Fatalf("Update status during drain: %+v", err)
	}
	if !svc.IsCapacityDrainStillActive(ctx, gid, startedAt) {
		t.Fatal("IsCapacityDrainStillActive expected true")
	}
	if svc.IsCapacityDrainStillActive(ctx, "missing", startedAt) {
		t.Fatal("IsCapacityDrainStillActive missing expected false")
	}
	if _, err := svc.StartCapacityDrain(ctx, "missing", nil); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("StartCapacityDrain missing: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateServerGroupFields": dbErr}
	gDrain.Scaling = []byte(`{"enabled":false,"minInstances":0,"maxInstances":2}`)
	stub.groupsByID[gid] = gDrain
	pausedStatus := "paused"
	if _, err := svc.Update(ctx, gid, UpdateInput{Status: &pausedStatus}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update db err: %+v", err)
	}
	stub.errBySQL = nil

	// ResumePendingRollout (missing, none, gradual, full) + ExecuteFullRollout (missing, db err, minInstances=0, minInstances=1).
	svc.ResumePendingRollout(ctx, "missing")
	svc.ResumePendingRollout(ctx, gid)
	gradDeploy, _ := json.Marshal(GroupTemplateDeploy{
		TemplateID: "tpl-1", Revision: 1,
		PendingRollout: &GroupTemplatePendingRollout{Mode: "gradual", TargetTemplateID: "tpl-1", TargetRevision: 2},
	})
	gRoll := stub.groupsByID[gid]
	gRoll.TemplateDeploy = gradDeploy
	stub.groupsByID[gid] = gRoll
	svc.ResumePendingRollout(ctx, gid)
	fullDeploy, _ := json.Marshal(GroupTemplateDeploy{
		TemplateID: "tpl-1", Revision: 1,
		PendingRollout: &GroupTemplatePendingRollout{Mode: "full", TargetTemplateID: "tpl-1", TargetRevision: 2},
	})
	gRoll.TemplateDeploy = fullDeploy
	stub.groupsByID[gid] = gRoll
	svc.ResumePendingRollout(ctx, gid)

	if _, err := svc.ExecuteFullRollout(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ExecuteFullRollout missing: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetServerGroupByID": dbErr}
	if _, err := svc.ExecuteFullRollout(ctx, gid); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("ExecuteFullRollout db err: %+v", err)
	}
	gRoll.TemplateDeploy = []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"full","targetTemplateId":"tpl-1","targetRevision":2}}`)
	stub.groupsByID[gid] = gRoll
	stub.errBySQL = map[string]error{"ListGroupServerSummaries": dbErr}
	if _, err := svc.ExecuteFullRollout(ctx, gid); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("ExecuteFullRollout summaries err: %+v", err)
	}
	stub.errBySQL = nil
	// minInstances=0 with scaling disabled -> warning path.
	gRoll.Scaling = []byte(`{"enabled":false,"minInstances":0,"maxInstances":2}`)
	stub.groupsByID[gid] = gRoll
	stub.summaries = []db.ListGroupServerSummariesRow{{ID: "srv-standalone", ManagementType: db.ServerManagementTypeSTANDALONE}}
	if res, err := svc.ExecuteFullRollout(ctx, gid); err != nil || res["warning"] == "" {
		t.Fatalf("ExecuteFullRollout min=0: %+v %+v", res, err)
	}
	// minInstances=1 with scaling disabled + no nodes -> warning path, then with node candidate -> provisioned=1!
	gRoll.Scaling = []byte(`{"enabled":false,"minInstances":1,"maxInstances":2}`)
	stub.groupsByID[gid] = gRoll
	savedCand := stub.nodeCandidates
	stub.nodeCandidates = nil
	if res, err := svc.ExecuteFullRollout(ctx, gid); err != nil || res["warning"] == "" {
		t.Fatalf("ExecuteFullRollout no nodes: %+v %+v", res, err)
	}
	stub.nodeCandidates = savedCand
	stub.groupsByID[gid] = gRoll
	if res, err := svc.ExecuteFullRollout(ctx, gid); err != nil || res["provisioned"] != 1 {
		t.Fatalf("ExecuteFullRollout provisioned: %+v %+v", res, err)
	}

	// ReclaimStaleGroupMembers exported helper + DataToRestGroup + DeleteGroup happy path.
	stub.errBySQL = map[string]error{"ListGroupServersForScaler": dbErr}
	if c, f := svc.ReclaimStaleGroupMembers(ctx, gid); c != 0 || f != 0 {
		t.Fatalf("ReclaimStaleGroupMembers db err: %d %d", c, f)
	}
	stub.errBySQL = nil
	_, _ = svc.ReclaimStaleGroupMembers(ctx, gid)
	_ = DataToRestGroup(Data{ID: gid})
	if name, err := svc.DeleteGroup(ctx, gid); err != nil || name == "" {
		t.Fatalf("DeleteGroup ok: name=%q err=%+v", name, err)
	}
}
