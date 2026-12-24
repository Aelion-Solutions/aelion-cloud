package aero

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanAeroStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type aeroRow struct{ scan func(...any) error }

func (r aeroRow) Scan(dest ...any) error { return r.scan(dest...) }

type aeroRows struct {
	items []any
	idx   int
}

func (r *aeroRows) Close()                                       {}
func (r *aeroRows) Err() error                                   { return nil }
func (r *aeroRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *aeroRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *aeroRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *aeroRows) Scan(dest ...any) error { return scanAeroStruct(r.items[r.idx-1], dest) }
func (r *aeroRows) Values() ([]any, error) { return nil, nil }
func (r *aeroRows) RawValues() [][]byte    { return nil }
func (r *aeroRows) Conn() *pgx.Conn        { return nil }

type aeroStubDB struct {
	mu            sync.Mutex
	serversByID   map[string]db.Server
	serverGroups  map[string]db.GetServerByIDWithGroupRow
	actorByID     map[string]db.GetAeroActorByIDRow
	ownerServers  []db.ListServersByOwnerForAeroRow
	ownerGroups   []db.ListServerGroupsByOwnerForAeroRow
	lobbyRows     []db.ListOwnerLobbyGroupsForAeroRow
	proxies       []db.ListRunningProxiesByOwnerRow
	tokenLookup   map[string]db.FindServerByAeroTokenHashRow
	portAlloc     map[string]db.ServerPortAllocation
	nodeRes       map[string]db.NodeResource
	portConflicts int
}

func (d *aeroStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "ClaimServerAeroTokens"):
		id := args[0].(string)
		if srv, ok := d.serversByID[id]; ok {
			srv.AeroEnabled = true
			srv.AeroTokenHash = args[1].(*string)
			srv.AeroTokenPrefix = args[2].(*string)
			srv.AeroPanelToken = args[3].(*string)
			srv.AeroControlToken = args[4].(*string)
			srv.AeroControlPort = args[5].(int32)
			d.serversByID[id] = srv
		}
		return pgconn.NewCommandTag("UPDATE 1"), nil
	case strings.Contains(sql, "SetServerAeroTokens"):
		id := args[0].(string)
		if srv, ok := d.serversByID[id]; ok {
			srv.AeroEnabled = true
			srv.AeroTokenHash = args[1].(*string)
			srv.AeroTokenPrefix = args[2].(*string)
			srv.AeroPanelToken = args[3].(*string)
			srv.AeroControlToken = args[4].(*string)
			d.serversByID[id] = srv
		}
	case strings.Contains(sql, "SetServerAeroPanelToken"):
		id := args[0].(string)
		if srv, ok := d.serversByID[id]; ok {
			srv.AeroPanelToken = args[1].(*string)
			d.serversByID[id] = srv
		}
	case strings.Contains(sql, "SetServerAeroControlToken"):
		id := args[0].(string)
		if srv, ok := d.serversByID[id]; ok {
			srv.AeroControlToken = args[1].(*string)
			d.serversByID[id] = srv
		}
	case strings.Contains(sql, "SetServerAeroControlPort"):
		id := args[0].(string)
		if srv, ok := d.serversByID[id]; ok {
			srv.AeroControlPort = args[1].(int32)
			d.serversByID[id] = srv
		}
	case strings.Contains(sql, "SetServerAeroConfigHash"):
		id := args[0].(string)
		if srv, ok := d.serversByID[id]; ok {
			srv.AeroConfigHash = args[1].(*string)
			d.serversByID[id] = srv
		}
	}
	return pgconn.CommandTag{}, nil
}

func (d *aeroStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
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
	case strings.Contains(sql, "ListServersByOwnerForAero"):
		return &aeroRows{items: toAny(d.ownerServers)}, nil
	case strings.Contains(sql, "ListServerGroupsByOwnerForAero"):
		return &aeroRows{items: toAny(d.ownerGroups)}, nil
	case strings.Contains(sql, "ListOwnerLobbyGroupsForAero"):
		return &aeroRows{items: toAny(d.lobbyRows)}, nil
	case strings.Contains(sql, "ListRunningProxiesByOwner"):
		return &aeroRows{items: toAny(d.proxies)}, nil
	default:
		return &aeroRows{}, nil
	}
}

func (d *aeroStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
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
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		row, ok := d.serverGroups[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.serversByID[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(srv, dest) }}
	case strings.Contains(sql, "GetAeroActorByID"):
		a, ok := d.actorByID[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(a, dest) }}
	case strings.Contains(sql, "FindServerByAeroTokenHash"):
		row, ok := d.tokenLookup[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "FindAeroControlPortAllocation"):
		row, ok := d.portAlloc[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(row, dest) }}
	case strings.Contains(sql, "CreateAeroControlPortAllocation"):
		if d.portConflicts > 0 {
			d.portConflicts--
			return aeroRow{scan: func(...any) error { return &pgconn.PgError{Code: "23505"} }}
		}
		alloc := db.ServerPortAllocation{
			ID: args[0].(string), ServerID: args[1].(string), NodeID: args[2].(string), Port: args[3].(int32),
		}
		if d.portAlloc == nil {
			d.portAlloc = map[string]db.ServerPortAllocation{}
		}
		d.portAlloc[alloc.ServerID] = alloc
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(alloc, dest) }}
	case strings.Contains(sql, "GetNodeResourcesByNodeID"):
		nr, ok := d.nodeRes[strArg]
		if !ok {
			return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(nr, dest) }}
	default:
		return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func newTestAeroSvc(t *testing.T, stub *aeroStubDB, withMaster bool) (*Service, sessionregistry.Registry, *nodes.Manager, *servers.StatsCache) {
	t.Helper()
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	sec := secrets.NewManager()
	if withMaster {
		sec.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	}
	stats := servers.NewStatsCache()
	svc := NewService(q, mgr, settings.NewService(st, nil), sec, stats, rdb)
	return svc, reg, mgr, stats
}

func TestAeroTokensConfigAndInjector(t *testing.T) {
	stub := &aeroStubDB{
		serversByID: map[string]db.Server{
			"srv-paper":   {ID: "srv-paper", Name: "paper-1", NodeID: "n1", Software: db.ServerSoftwarePAPER},
			"srv-vanilla": {ID: "srv-vanilla", Name: "vanilla-1", NodeID: "n1", Software: db.ServerSoftwareVANILLA},
		},
		nodeRes: map[string]db.NodeResource{
			"n1": {NodeID: "n1", PortRangeStart: 25565, PortRangeEnd: 25600},
		},
		portConflicts: 1,
	}
	svc, reg, _, _ := newTestAeroSvc(t, stub, true)
	ctx := context.Background()

	// Pure helpers
	if !SoftwareSupportsAero(db.ServerSoftwarePAPER) || SoftwareSupportsAero(db.ServerSoftwareVANILLA) {
		t.Fatal("SoftwareSupportsAero mismatch")
	}
	if AeroOperatorConfigRelativePath(db.ServerSoftwareVELOCITY) != "plugins/aelionaero/config.yml" || AeroOperatorConfigRelativePath(db.ServerSoftwarePAPER) != "plugins/AelionAero/config.yml" {
		t.Fatal("AeroOperatorConfigRelativePath mismatch")
	}
	if AeroIdentityRelativePath(db.ServerSoftwareVELOCITY) != "plugins/aelionaero/aero.ae" || AeroIdentityRelativePath(db.ServerSoftwarePAPER) != "plugins/AelionAero/aero.ae" {
		t.Fatal("AeroIdentityRelativePath mismatch")
	}
	if got := NormalizePanelPublicUrl(" https://panel.example.com/api/// "); got != "https://panel.example.com" {
		t.Fatalf("NormalizePanelPublicUrl = %q", got)
	}
	t.Setenv("API_URL", "https://api.example.com/api/")
	if got := svc.ResolvePanelPublicUrl(ctx); got != "https://api.example.com" {
		t.Fatalf("ResolvePanelPublicUrl = %q", got)
	}
	if svc.ResolveAeroControlPortFallback(ctx) != DefaultAeroControlPort {
		t.Fatal("ResolveAeroControlPortFallback mismatch")
	}

	// Unsupported software returns nil bundle
	if b, err := svc.EnsureServerAeroTokens(ctx, "srv-vanilla"); err != nil || b != nil {
		t.Fatalf("vanilla tokens: b=%+v err=%+v", b, err)
	}
	if _, err := svc.EnsureServerAeroTokens(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing server: %+v", err)
	}

	// Mint new encrypted tokens + retry port allocation conflict
	bundle, svcErr := svc.EnsureServerAeroTokens(ctx, "srv-paper")
	if svcErr != nil || bundle == nil || !strings.HasPrefix(bundle.AeroPanelToken, "aero_") || !strings.HasPrefix(bundle.AeroControlToken, "act_") {
		t.Fatalf("EnsureServerAeroTokens failed: bundle=%+v err=%+v", bundle, svcErr)
	}

	// Re-calling returns same decrypted tokens
	again, svcErr := svc.EnsureServerAeroTokens(ctx, "srv-paper")
	if svcErr != nil || again.AeroPanelToken != bundle.AeroPanelToken || again.AeroControlPort != bundle.AeroControlPort {
		t.Fatalf("second EnsureServerAeroTokens mismatch: %+v vs %+v (err=%+v)", again, bundle, svcErr)
	}

	// Legacy plaintext migration path
	plainPanel := "aero_1234_plain"
	plainCtrl := "act_plain"
	hash := HashAeroToken(plainPanel)
	srv := stub.serversByID["srv-paper"]
	srv.AeroPanelToken = &plainPanel
	srv.AeroControlToken = &plainCtrl
	srv.AeroTokenHash = &hash
	stub.serversByID["srv-paper"] = srv
	migrated, svcErr := svc.EnsureServerAeroTokens(ctx, "srv-paper")
	if svcErr != nil || migrated.AeroPanelToken != plainPanel {
		t.Fatalf("legacy migration failed: %+v err=%+v", migrated, svcErr)
	}
	if !secrets.IsRecoverableSecretCiphertext(*stub.serversByID["srv-paper"].AeroPanelToken) {
		t.Fatal("expected legacy plaintext token to be re-encrypted in DB")
	}

	// Rotate tokens
	rotated, svcErr := svc.RotateServerAeroTokens(ctx, "srv-paper")
	if svcErr != nil || rotated.AeroPanelToken == plainPanel {
		t.Fatalf("RotateServerAeroTokens failed: %+v err=%+v", rotated, svcErr)
	}
	if b, err := svc.RotateServerAeroTokens(ctx, "srv-vanilla"); err != nil || b != nil {
		t.Fatalf("rotate vanilla: %+v %+v", b, err)
	}

	// FindServerByAeroToken
	tokHash := HashAeroToken("tok-1")
	stub.tokenLookup = map[string]db.FindServerByAeroTokenHashRow{
		tokHash: {ID: "srv-paper", Name: "paper-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING},
	}
	ref, err := svc.FindServerByAeroToken(ctx, "tok-1")
	if err != nil || ref == nil || ref.ID != "srv-paper" {
		t.Fatalf("FindServerByAeroToken: ref=%+v err=%v", ref, err)
	}
	if missingRef, err := svc.FindServerByAeroToken(ctx, "unknown"); err != nil || missingRef != nil {
		t.Fatalf("FindServerByAeroToken missing: %+v err=%v", missingRef, err)
	}

	// ProvisionEnvironment & RenderAeroIdentityJSON & StripAeroEnvKeys
	env := svc.ProvisionEnvironment(ctx, "srv-paper")
	if env["AELION_AERO_SERVER_ID"] != "srv-paper" || env["AELION_AERO_CONTROL_ENABLED"] != "true" {
		t.Fatalf("ProvisionEnvironment: %+v", env)
	}
	env["KEEP"] = "1"
	stripped := StripAeroEnvKeys(env)
	if len(stripped) != 1 || stripped["KEEP"] != "1" {
		t.Fatalf("StripAeroEnvKeys: %+v", stripped)
	}
	if svc.ProvisionEnvironment(ctx, "srv-vanilla") != nil || svc.ProvisionEnvironment(ctx, "missing") != nil {
		t.Fatal("expected nil ProvisionEnvironment for vanilla/missing")
	}

	// InjectAeroConfigOnDaemon: daemon offline -> error, then daemon online -> written=true, then hash match -> written=false
	if err := svc.EnsureRuntimeConfig(ctx, "srv-paper"); err == nil {
		t.Fatal("expected error injecting when node offline")
	}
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

	injRes, svcErr := svc.InjectAeroConfigOnDaemon(ctx, "srv-paper")
	if svcErr != nil || !injRes.Written {
		t.Fatalf("InjectAeroConfigOnDaemon first write: res=%+v err=%+v", injRes, svcErr)
	}
	// Second call skips because aeroConfigHash matches
	injRes2, svcErr := svc.InjectAeroConfigOnDaemon(ctx, "srv-paper")
	if svcErr != nil || injRes2.Written {
		t.Fatalf("InjectAeroConfigOnDaemon cached skip: res=%+v err=%+v", injRes2, svcErr)
	}
	if res, err := svc.InjectAeroConfigOnDaemon(ctx, "srv-vanilla"); err != nil || res.Written {
		t.Fatalf("vanilla inject: %+v %+v", res, err)
	}

	// Plaintext fallback when master secret unavailable
	noMasterSvc, _, _, _ := newTestAeroSvc(t, stub, false)
	if sealed := noMasterSvc.sealAeroSecret("plain", "srv-1", "panel"); sealed != "plain" {
		t.Fatalf("expected plaintext fallback without master secret, got %q", sealed)
	}
	if _, err := noMasterSvc.openAeroSecret(*stub.serversByID["srv-paper"].AeroPanelToken, "srv-paper", "panel"); err == nil {
		t.Fatal("expected error opening encrypted token without master secret")
	}
	if isUniqueViolation(errors.New("other")) || !isUniqueViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("isUniqueViolation mismatch")
	}
}

func TestAeroFleetPlayersAndFleetNotify(t *testing.T) {
	owner := "usr-1"
	gid := "grp-lobby"
	gname := "Lobby"
	srvID := "srv-1"
	srvName := "lobby-1"
	status := db.ServerStatusRUNNING
	sw := db.ServerSoftwarePAPER
	nodeID := "n1"
	maxP := int32(20)
	curP := int32(5)

	stub := &aeroStubDB{
		serversByID: map[string]db.Server{
			"srv-1":      {ID: "srv-1", Name: "lobby-1", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING},
			"srv-nonode": {ID: "srv-nonode", Name: "orphan", NodeID: ""},
		},
		serverGroups: map[string]db.GetServerByIDWithGroupRow{
			"srv-1": {ID: "srv-1", Name: "lobby-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "n1", MaxPlayers: 20, CurrentPlayers: 5, GroupID: &gid, GroupName: &gname},
		},
		actorByID: map[string]db.GetAeroActorByIDRow{
			"srv-1":     {ID: "srv-1", OwnerID: &owner},
			"srv-noown": {ID: "srv-noown", OwnerID: nil},
		},
		ownerServers: []db.ListServersByOwnerForAeroRow{
			{ID: "srv-1", Name: "lobby-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "n1", MaxPlayers: 20, CurrentPlayers: 5, GroupID: &gid, GroupName: &gname},
		},
		ownerGroups: []db.ListServerGroupsByOwnerForAeroRow{
			{ID: "grp-lobby", Name: "Lobby", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE},
		},
		lobbyRows: []db.ListOwnerLobbyGroupsForAeroRow{
			{ID: "grp-lobby", Name: "Lobby", Scaling: []byte(`{}`), ServerID: &srvID, ServerName: &srvName, Status: &status, Software: &sw, NodeID: &nodeID, MaxPlayers: &maxP, CurrentPlayers: &curP},
			{ID: "grp-draining", Name: "Draining", Scaling: []byte(`{"capacityDrain":{"startedAt":"2026-01-01"}}`), ServerID: &srvID, ServerName: &srvName, Status: &status, Software: &sw, NodeID: &nodeID, MaxPlayers: &maxP, CurrentPlayers: &curP},
		},
		proxies: []db.ListRunningProxiesByOwnerRow{
			{ID: "proxy-1", NodeID: "n1", Software: db.ServerSoftwareVELOCITY},
			{ID: "non-proxy", NodeID: "n1", Software: db.ServerSoftwarePAPER},
		},
	}

	svc, reg, mgr, stats := newTestAeroSvc(t, stub, true)
	ctx := context.Background()

	var notifyHits int
	var mu sync.Mutex
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := `{"ok":true}`
		switch ev.GetEvent().(type) {
		case *services.ControlEvent_AeroListPlayers:
			payload = `{"players":[{"uuid":"u1","name":"Steve"},{"uuid":"  ","name":"Skip"}]}`
		case *services.ControlEvent_AeroFleetNotify:
			mu.Lock()
			notifyHits++
			mu.Unlock()
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: []byte(payload)},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n1")
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{NodeID: "n1", Timestamp: time.Now(), RunningServers: []string{"srv-1"}})
	stats.Remember(&types.ServerStats{ServerId: "srv-1", Players: 7})

	// RecordAeroSelfStatus clamping negative players + MOTD attached to server payload
	motd := "Welcome!"
	neg := int32(-3)
	svc.RecordAeroSelfStatus(ctx, "srv-1", AeroSelfStatusBody{Motd: &motd, CurrentPlayers: &neg, MaxPlayers: &neg})

	if h := GetAeroHealthPayload(); !h.Ok || h.Version == "" {
		t.Fatalf("GetAeroHealthPayload: %+v", h)
	}

	info, svcErr := svc.GetAeroServerInfo(ctx, "srv-1")
	if svcErr != nil || !info.Joinable || info.CurrentPlayers != 7 || info.Motd == nil || *info.Motd != "Welcome!" {
		t.Fatalf("GetAeroServerInfo: %+v err=%+v", info, svcErr)
	}

	listed, svcErr := svc.ListAeroServersForActor(ctx, "srv-1")
	if svcErr != nil || len(listed) != 1 {
		t.Fatalf("ListAeroServersForActor: %+v err=%+v", listed, svcErr)
	}
	if empty, err := svc.ListAeroServersForActor(ctx, "srv-noown"); err != nil || len(empty) != 0 {
		t.Fatalf("no-owner servers: %+v %+v", empty, err)
	}

	grps, svcErr := svc.ListAeroGroupsForActor(ctx, "srv-1")
	if svcErr != nil || len(grps) != 1 || grps[0].LiveStatus != "online" || grps[0].MemberCount != 1 {
		t.Fatalf("ListAeroGroupsForActor: %+v err=%+v", grps, svcErr)
	}

	lobby, err := svc.FindJoinableLobbyGroupForOwner(ctx, owner, "other-grp")
	if err != nil || lobby == nil || lobby.GroupID != "grp-lobby" {
		t.Fatalf("FindJoinableLobbyGroupForOwner: %+v err=%v", lobby, err)
	}

	// Players: list, kick, transfer (explicit, by server name, by group name, validation errors)
	players, svcErr := svc.ListAeroPlayers(ctx, "srv-1")
	if svcErr != nil || len(players) != 1 || players[0].UUID != "u1" {
		t.Fatalf("ListAeroPlayers: %+v err=%+v", players, svcErr)
	}
	if _, err := svc.ListAeroPlayers(ctx, "srv-nonode"); err == nil || err.Code != "NO_NODE" {
		t.Fatalf("ListAeroPlayers no node: %+v", err)
	}

	if err := svc.KickAeroPlayer(ctx, AeroKickPlayerInput{ServerID: "srv-1", UUID: ""}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("KickAeroPlayer empty uuid: %+v", err)
	}
	if err := svc.KickAeroPlayer(ctx, AeroKickPlayerInput{ServerID: "srv-1", UUID: "u1", Message: "bye"}); err != nil {
		t.Fatalf("KickAeroPlayer failed: %+v", err)
	}

	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-1", UUID: ""}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("Transfer empty uuid: %+v", err)
	}
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-1", UUID: "u1"}); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("Transfer no target: %+v", err)
	}
	if tr, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-1", UUID: "u1", ServerName: "lobby-1"}); err != nil || tr.ProxyServerName != "lobby-1" {
		t.Fatalf("Transfer by serverName: %+v err=%+v", tr, err)
	}
	if tr, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-1", UUID: "u1", GroupName: "Lobby"}); err != nil || tr.ProxyServerName != "lobby-1" {
		t.Fatalf("Transfer by groupName: %+v err=%+v", tr, err)
	}
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-1", UUID: "u1", ServerName: "missing"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Transfer missing server: %+v", err)
	}
	if _, err := svc.TransferAeroPlayer(ctx, AeroTransferPlayerInput{ServerID: "srv-1", UUID: "u1", GroupName: "missing"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Transfer missing group: %+v", err)
	}

	// FleetNotify async push (directly test pushFleetNotifyAsync for deterministic completion)
	svc.pushFleetNotifyAsync(ctx, servers.FleetNotifyEvent{
		ID: "srv-1", Name: "lobby-1", Status: "running", OwnerID: &owner, GroupID: &gid, GroupName: &gname,
	})
	svc.pushFleetNotifyAsync(ctx, servers.FleetNotifyEvent{ID: "srv-1", Status: "ignored-status"})
	svc.pushFleetNotifyAsync(ctx, servers.FleetNotifyEvent{ID: "", Status: "running"})
	if StatusEnumToNotifyWire(types.ServerStatus_SERVER_STATUS_RUNNING) != "running" {
		t.Fatal("StatusEnumToNotifyWire mismatch")
	}
	mu.Lock()
	hits := notifyHits
	mu.Unlock()
	if hits != 1 {
		t.Fatalf("expected 1 fleet notify to velocity proxy, got %d", hits)
	}
}
