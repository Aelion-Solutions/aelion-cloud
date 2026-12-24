package topology

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanTopoStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type topoRow struct{ scan func(...any) error }

func (r topoRow) Scan(dest ...any) error { return r.scan(dest...) }

type topoRows struct {
	items []any
	idx   int
}

func (r *topoRows) Close()                                       {}
func (r *topoRows) Err() error                                   { return nil }
func (r *topoRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *topoRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *topoRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *topoRows) Scan(dest ...any) error {
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(r.items[r.idx-1]))
		return nil
	}
	return scanTopoStruct(r.items[r.idx-1], dest)
}
func (r *topoRows) Values() ([]any, error) { return nil, nil }
func (r *topoRows) RawValues() [][]byte    { return nil }
func (r *topoRows) Conn() *pgx.Conn        { return nil }

type topoStubDB struct {
	serversByID map[string]db.Server
	nodesByID   map[string]db.Node
	children    []db.ListChildrenOfProxyRow
	parents     []db.ListParentsOfServerRow
	edges       []db.ListProxyRelationEdgesRow
	siblings    []db.ListSiblingRelationsRow
	otherParent *db.FindOtherProxyParentForChildRow
	existingRel *db.ServerRelation
}

func (d *topoStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("DELETE 1"), nil
}

func (d *topoStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListChildrenOfProxy"):
		return &topoRows{items: toAny(d.children)}, nil
	case strings.Contains(sql, "ListParentsOfServer"):
		return &topoRows{items: toAny(d.parents)}, nil
	case strings.Contains(sql, "ListProxyRelationEdges"):
		return &topoRows{items: toAny(d.edges)}, nil
	case strings.Contains(sql, "ListSiblingRelations"):
		return &topoRows{items: toAny(d.siblings)}, nil
	case strings.Contains(sql, "DeleteServerRelationsForChild"):
		return &topoRows{items: []any{"proxy-1"}}, nil
	default:
		return &topoRows{}, nil
	}
}

func (d *topoStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.serversByID[strArg]
		if !ok {
			return topoRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return topoRow{scan: func(dest ...any) error { return scanTopoStruct(srv, dest) }}
	case strings.Contains(sql, "GetNodeByID"):
		n, ok := d.nodesByID[strArg]
		if !ok {
			return topoRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return topoRow{scan: func(dest ...any) error { return scanTopoStruct(n, dest) }}
	case strings.Contains(sql, "FindOtherProxyParentForChild"):
		if d.otherParent == nil {
			return topoRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return topoRow{scan: func(dest ...any) error { return scanTopoStruct(*d.otherParent, dest) }}
	case strings.Contains(sql, "GetServerRelation"):
		if d.existingRel == nil {
			return topoRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return topoRow{scan: func(dest ...any) error { return scanTopoStruct(*d.existingRel, dest) }}
	case strings.Contains(sql, "UpsertServerRelation"):
		rel := db.ServerRelation{
			ID: args[0].(string), ParentID: args[1].(string), ChildID: args[2].(string),
			Role: args[3].(db.ProxyRelationRole), ConfigName: args[4].(*string), AddressOverride: args[5].(*string),
			CreatedAt: time.Now().UTC(),
		}
		d.existingRel = &rel
		return topoRow{scan: func(dest ...any) error { return scanTopoStruct(rel, dest) }}
	default:
		return topoRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type spyProxyMode struct {
	enabled, disabled int
	enableErr         error
	disableErr        error
}

func (s *spyProxyMode) Enable(context.Context, string, string) error {
	s.enabled++
	return s.enableErr
}
func (s *spyProxyMode) Disable(context.Context, string) error {
	s.disabled++
	return s.disableErr
}

func TestTopologyRelationsProxySyncAndDisk(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	dist := db.PlayerDistributionStrategyBALANCE
	gid := "grp-1"

	stub := &topoStubDB{
		serversByID: map[string]db.Server{
			"proxy-vel": {ID: "proxy-vel", Name: "Velocity", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING},
			"proxy-bng": {ID: "proxy-bng", Name: "Bungee", NodeID: "n1", Software: db.ServerSoftwareBUNGEECORD, Status: db.ServerStatusRUNNING},
			"child-1":   {ID: "child-1", Name: "Lobby 1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, Port: 25566, MaxPlayers: 50, CurrentPlayers: 10},
		},
		nodesByID: map[string]db.Node{
			"n1": {ID: "n1", Hostname: "localhost"},
		},
		children: []db.ListChildrenOfProxyRow{
			{
				ID: "rel-1", ParentID: "proxy-vel", ChildID: "child-1", Role: db.ProxyRelationRoleLOBBY,
				CreatedAt: now, ParentName: "Velocity", ChildName: "Lobby 1", ChildStatus: db.ServerStatusRUNNING,
				ChildPort: 25566, ChildHostname: "localhost", ChildGroupID: &gid,
				ChildMaxPlayers: 50, ChildCurrentPlayers: 10, ChildPlayerDistribution: &dist,
			},
		},
		parents: []db.ListParentsOfServerRow{
			{
				ID: "rel-1", ParentID: "proxy-vel", ChildID: "child-1", Role: db.ProxyRelationRoleLOBBY,
				CreatedAt: now, ParentName: "Velocity", ChildName: "Lobby 1", ChildStatus: db.ServerStatusRUNNING,
				ChildPort: 25566, ChildHostname: "localhost",
			},
		},
		edges: []db.ListProxyRelationEdgesRow{
			{ParentID: "proxy-vel", ChildID: "child-1", ParentName: "Velocity"},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	pm := &spyProxyMode{}
	_ = NewService(q, mgr, nil)
	svc := NewService(q, mgr, pm)
	ctx := context.Background()

	// ValidateProxyServerID
	if err := svc.ValidateProxyServerID(ctx, nil); err != nil {
		t.Fatalf("nil proxyServerId: %+v", err)
	}
	if err := svc.ValidateProxyServerID(ctx, 123); err == nil || err.Code != "INVALID_PROXY" {
		t.Fatalf("non-string proxyServerId: %+v", err)
	}
	if err := svc.ValidateProxyServerID(ctx, "missing"); err == nil || err.Code != "INVALID_PROXY" {
		t.Fatalf("missing proxyServerId: %+v", err)
	}
	if err := svc.ValidateProxyServerID(ctx, "child-1"); err == nil || err.Code != "INVALID_PROXY" {
		t.Fatalf("non-proxy server: %+v", err)
	}
	if err := svc.ValidateProxyServerID(ctx, "proxy-vel"); err != nil {
		t.Fatalf("valid velocity proxy: %+v", err)
	}

	// Pure helpers: SanitizeBackendName, DeriveAddress, ResolveRegistryName, normalizeRole, normalizeConfigName, itoa
	if SanitizeBackendName("___") != "server" || SanitizeBackendName("My Lobby #1") != "My_Lobby_1" {
		t.Fatal("SanitizeBackendName mismatch")
	}
	ovr := "198.51.100.5:25599"
	if DeriveAddress("localhost", 25566, nil) != "127.0.0.1:25566" || DeriveAddress("node1", 25566, &ovr) != ovr {
		t.Fatal("DeriveAddress mismatch")
	}
	if itoa(0) != "0" || itoa(-5) != "-5" {
		t.Fatal("itoa mismatch")
	}
	if normalizeRole(nil) != "backend" {
		t.Fatal("normalizeRole(nil)")
	}
	cfgClear := apicommon.OptionalString{Set: true, Value: nil}
	if v, changed := normalizeConfigName(cfgClear); !changed || v != nil {
		t.Fatal("normalizeConfigName clear")
	}
	cfgVal := "  main-lobby "
	if v, changed := normalizeConfigName(apicommon.OptionalString{Set: true, Value: &cfgVal}); !changed || v == nil || *v != "main-lobby" {
		t.Fatalf("normalizeConfigName set: %v %v", v, changed)
	}

	// ListChildren, ListParents, ListEdges
	if kids, err := svc.ListChildrenOfProxy(ctx, "proxy-vel"); err != nil || len(kids) != 1 || kids[0].RegistryName != "Lobby_1" {
		t.Fatalf("ListChildrenOfProxy: %+v err=%+v", kids, err)
	}
	if pars, err := svc.ListParentsOfServer(ctx, "child-1"); err != nil || len(pars) != 1 {
		t.Fatalf("ListParentsOfServer: %+v err=%+v", pars, err)
	}
	if edges, err := svc.ListProxyRelationEdges(ctx); err != nil || len(edges) != 1 {
		t.Fatalf("ListProxyRelationEdges: %+v err=%+v", edges, err)
	}

	// UpsertRelation validation guards
	if _, err := svc.UpsertRelation(ctx, UpsertRelationInput{ParentID: "a", ChildID: "a"}); err == nil || err.Code != "INVALID_RELATION" {
		t.Fatalf("self relation: %+v", err)
	}
	if _, err := svc.UpsertRelation(ctx, UpsertRelationInput{ParentID: "child-1", ChildID: "proxy-vel"}); err == nil || err.Code != "INVALID_PROXY" {
		t.Fatalf("non-proxy parent: %+v", err)
	}
	stub.otherParent = &db.FindOtherProxyParentForChildRow{ParentName: "Other"}
	if _, err := svc.UpsertRelation(ctx, UpsertRelationInput{ParentID: "proxy-vel", ChildID: "child-1"}); err == nil || err.Code != "ALREADY_ATTACHED" {
		t.Fatalf("already attached: %+v", err)
	}
	stub.otherParent = nil
	stub.siblings = []db.ListSiblingRelationsRow{{ChildName: "Lobby 1"}}
	if _, err := svc.UpsertRelation(ctx, UpsertRelationInput{ParentID: "proxy-vel", ChildID: "child-1"}); err == nil || err.Code != "CONFIG_NAME_CLASH" {
		t.Fatalf("name clash: %+v", err)
	}
	stub.siblings = nil

	// Attach, Resync, Update, Unlink with live daemon responding to ReadFile/WriteFile/UpdateProxyBackends
	var wroteFiles []string
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := []byte(`{"aeroApplied":true}`)
		switch e := ev.GetEvent().(type) {
		case *services.ControlEvent_ReadFile:
			if e.ReadFile.GetPath() == "velocity.toml" {
				payload = []byte(`{"content":"[servers]\ntry = []\n","encoding":"utf-8"}`)
			} else {
				payload = []byte(`{"content":"servers:\n  lobby:\n    address: 127.0.0.1:25565\n","encoding":"utf-8"}`)
			}
		case *services.ControlEvent_WriteFile:
			wroteFiles = append(wroteFiles, e.WriteFile.GetPath())
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: payload},
			},
		})
		return nil
	}, func() {})

	role := "lobby"
	res, svcErr := svc.AttachProxyChild(ctx, "proxy-vel", "child-1", &role, apicommon.OptionalString{})
	if svcErr != nil || res.Count != 1 || res.ActiveCount != 1 || pm.enabled != 1 {
		t.Fatalf("AttachProxyChild: res=%+v err=%+v pm=%+v", res, svcErr, pm)
	}
	if _, err := svc.ResyncProxyBackends(ctx, "child-1"); err == nil || err.Code != "INVALID_PROXY" {
		t.Fatalf("Resync non-proxy: %+v", err)
	}
	if res, err := svc.ResyncProxyBackends(ctx, "proxy-bng"); err != nil || res.Count != 1 {
		t.Fatalf("Resync bungee: %+v err=%+v", res, err)
	}
	svc.SyncProxyBackends(ctx, "proxy-vel")
	svc.SyncProxiesForChild(ctx, "child-1")

	if _, err := svc.UpdateProxyChildRelation(ctx, "proxy-vel", "child-1", &role, apicommon.OptionalString{}, apicommon.OptionalString{Set: true, Value: &ovr}); err != nil {
		t.Fatalf("UpdateProxyChildRelation: %+v", err)
	}

	stub.parents = nil
	if _, err := svc.UnlinkChildFromProxy(ctx, "child-1", "proxy-vel"); err != nil || pm.disabled != 1 {
		t.Fatalf("UnlinkChildFromProxy: err=%+v disabled=%d", err, pm.disabled)
	}
	if removed, err := svc.RemoveRelationsForChild(ctx, "child-1"); err != nil || len(removed) != 1 {
		t.Fatalf("RemoveRelationsForChild: %+v err=%v", removed, err)
	}

	// ProxyMode enable error branch
	pm.enableErr = errors.New("forwarding fail")
	if _, err := svc.LinkChildToProxy(ctx, "child-1", "proxy-vel", &role, apicommon.OptionalString{}); err == nil || err.Code != "FORWARDING_SETUP_FAILED" {
		t.Fatalf("expected forwarding error, got %+v", err)
	}
	if len(wroteFiles) == 0 {
		t.Fatal("expected proxy registry files written to disk")
	}
}
