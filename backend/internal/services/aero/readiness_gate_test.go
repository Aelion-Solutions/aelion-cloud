package aero

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestHashAeroPluginConfig_WithReadinessGateDeterministic(t *testing.T) {
	blockLogins := true
	base := AeroPluginConfig{
		PanelURL:         "https://panel.example.com",
		ServerID:         "srv_rg1",
		Token:            "aero_abcd1234_tok",
		PanelInsecureSSL: false,
		Control: AeroControlConfig{
			Enabled: false,
			Bind:    "127.0.0.1",
			Port:    25580,
			Token:   "act_ctrl",
		},
	}
	hashWithout, err := HashAeroPluginConfig(base)
	if err != nil {
		t.Fatalf("hash without gate: %v", err)
	}

	withGate := base
	withGate.ReadinessGate = &servers.ReadinessGateConfig{
		Enabled:               true,
		RequiredPlugins:       []string{"PluginA", "PluginB"},
		RequireSignals:        []string{"ready-signal"},
		TimeoutSeconds:        60,
		ActionOnFailure:       servers.ReadinessActionShutdown,
		BlockLoginsUntilReady: &blockLogins,
		UnreadyKickMessage:    "Starting up",
		FailedKickMessage:     "Startup failed",
	}
	hashWith, err := HashAeroPluginConfig(withGate)
	if err != nil {
		t.Fatalf("hash with gate: %v", err)
	}
	if hashWith == hashWithout {
		t.Fatal("expected contentHash to change when readinessGate is added")
	}
	hashWith2, err := HashAeroPluginConfig(withGate)
	if err != nil || hashWith2 != hashWith {
		t.Fatalf("expected deterministic hash, got %q vs %q err=%v", hashWith, hashWith2, err)
	}

	// Mutating any readinessGate field must invalidate the content hash.
	changed := withGate
	changedGate := *withGate.ReadinessGate
	changedGate.TimeoutSeconds = 90
	changed.ReadinessGate = &changedGate
	hashChanged, err := HashAeroPluginConfig(changed)
	if err != nil || hashChanged == hashWith {
		t.Fatalf("expected contentHash to change when timeoutSeconds changes")
	}

	// Provision env carries AELION_AERO_READINESS_GATE JSON when configured.
	envWithout := BuildAeroProvisionEnv(base)
	if _, ok := envWithout["AELION_AERO_READINESS_GATE"]; ok {
		t.Fatal("expected AELION_AERO_READINESS_GATE omitted when readinessGate is nil")
	}
	envWith := BuildAeroProvisionEnv(withGate)
	rawRG, ok := envWith["AELION_AERO_READINESS_GATE"]
	if !ok || rawRG == "" {
		t.Fatal("expected AELION_AERO_READINESS_GATE in provision env")
	}
	var parsed servers.ReadinessGateConfig
	if err := json.Unmarshal([]byte(rawRG), &parsed); err != nil {
		t.Fatalf("invalid AELION_AERO_READINESS_GATE JSON: %v", err)
	}
	if !parsed.Enabled || parsed.TimeoutSeconds != 60 || len(parsed.RequiredPlugins) != 2 {
		t.Fatalf("unexpected decoded readinessGate: %+v", parsed)
	}
}

type readinessInjectStubDB struct {
	*drainCacheStubDB
	portAllocs map[string]db.ServerPortAllocation
}

func (d *readinessInjectStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FindAeroControlPortAllocation") && len(args) > 0 {
		if sid, ok := args[0].(string); ok {
			if pa, found := d.portAllocs[sid]; found {
				return aeroRow{scan: func(dest ...any) error { return scanAeroStruct(pa, dest) }}
			}
		}
		return aeroRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
	return d.drainCacheStubDB.QueryRow(ctx, sql, args...)
}

func TestBuildAndInjectAeroConfig_IncludesGroupReadinessGate(t *testing.T) {
	applog.InitTest()
	grpID := "grp-lobby"
	panelTok := "aero_12345678_panel"
	ctrlTok := "act_ctrl_secret"
	stub := &readinessInjectStubDB{
		drainCacheStubDB: &drainCacheStubDB{
			serversByID: map[string]db.Server{
				"srv-1": {
					ID:               "srv-1",
					Name:             "lobby-1",
					NodeID:           "node-1",
					Software:         db.ServerSoftwarePAPER,
					GroupID:          &grpID,
					AeroEnabled:      true,
					AeroTokenHash:    &panelTok,
					AeroPanelToken:   &panelTok,
					AeroControlToken: &ctrlTok,
					AeroControlPort:  25580,
				},
			},
			groupByID: map[string]db.GetServerGroupByIDRow{
				grpID: {
					ID:           grpID,
					Name:         "lobby",
					ServerConfig: []byte(`{"readinessGate":{"enabled":true,"requiredPlugins":["PluginA"],"requireSignals":["ready-signal"],"timeoutSeconds":60,"actionOnFailure":"shutdown"}}`),
				},
			},
		},
		portAllocs: map[string]db.ServerPortAllocation{
			"srv-1": {ID: "pa-1", ServerID: "srv-1", NodeID: "node-1", Port: 25580, Kind: "AERO_CONTROL"},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	var captured *services.ControlEvent_EnsureAeroConfig
	reg.Register("node-1", func(ev *services.ControlEvent) error {
		if e, ok := ev.Event.(*services.ControlEvent_EnsureAeroConfig); ok {
			captured = e
		}
		written := true
		data, _ := json.Marshal(map[string]any{"written": written})
		go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       true,
					PayloadJson:   data,
				},
			},
		})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("node-1")

	setSvc := settings.NewService(&store.Store{Queries: q}, nil)
	svc := NewService(q, mgr, setSvc, secrets.NewManager(), servers.NewStatsCache(), nil)
	res, svcErr := svc.InjectAeroConfigOnDaemon(context.Background(), "srv-1")
	if svcErr != nil {
		t.Fatalf("InjectAeroConfigOnDaemon: %+v", svcErr)
	}
	if !res.Written {
		t.Fatal("expected written=true")
	}
	if captured == nil || captured.EnsureAeroConfig == nil {
		t.Fatal("expected EnsureAeroConfig RPC to be sent")
	}
	rgJSON := captured.EnsureAeroConfig.GetReadinessGateJson()
	if rgJSON == "" {
		t.Fatal("expected readiness_gate_json to be populated on EnsureAeroConfigRequest")
	}
	if !strings.Contains(rgJSON, `"requiredPlugins":["PluginA"]`) || !strings.Contains(rgJSON, `"actionOnFailure":"shutdown"`) {
		t.Fatalf("unexpected readiness_gate_json: %s", rgJSON)
	}
}

func TestSelfStatusReadinessPatchAndMerge(t *testing.T) {
	pending := " pending "
	reason := "  waiting for\x00 PluginA\t\n"
	patch := buildAeroSelfStatusPatch("srv-1", AeroSelfStatusBody{
		ReadinessState:  &pending,
		ReadinessReason: &reason,
	})
	if patch.ReadinessState == nil || *patch.ReadinessState != servers.ReadinessStatePending {
		t.Fatalf("ReadinessState = %v, want PENDING", patch.ReadinessState)
	}
	if patch.ReadinessReason == nil || *patch.ReadinessReason != "waiting for PluginA" {
		t.Fatalf("ReadinessReason = %v, want sanitized string", patch.ReadinessReason)
	}

	// Unknown readinessState is ignored cleanly; oversized reason is capped at 256 bytes.
	bogus := "EXPLODED"
	longReason := strings.Repeat("é", 200) // 400 UTF-8 bytes
	patch2 := buildAeroSelfStatusPatch("srv-1", AeroSelfStatusBody{
		ReadinessState:  &bogus,
		ReadinessReason: &longReason,
	})
	if patch2.ReadinessState != nil {
		t.Fatalf("expected invalid readinessState ignored, got %q", *patch2.ReadinessState)
	}
	if patch2.ReadinessReason == nil || len(*patch2.ReadinessReason) > maxReadinessReasonLen {
		t.Fatalf("expected readinessReason capped <= %d bytes, got len=%d", maxReadinessReasonLen, len(*patch2.ReadinessReason))
	}

	// Merge preserves readiness across unrelated pushes, and clears stale reason on READY.
	s1 := mergeAeroSelfStatus(aeroSelfStatus{}, patch, 1000)
	if s1.ReadinessState != servers.ReadinessStatePending || s1.ReadinessReason != "waiting for PluginA" {
		t.Fatalf("unexpected merged s1: %+v", s1)
	}
	motd := "Hello"
	s2 := mergeAeroSelfStatus(s1, AeroSelfStatusPatch{ServerID: "srv-1", Motd: &motd}, 2000)
	if s2.ReadinessState != servers.ReadinessStatePending || s2.ReadinessReason != "waiting for PluginA" {
		t.Fatalf("unrelated push clobbered readiness: %+v", s2)
	}
	ready := servers.ReadinessStateReady
	s3 := mergeAeroSelfStatus(s2, AeroSelfStatusPatch{ServerID: "srv-1", ReadinessState: &ready}, 3000)
	if s3.ReadinessState != servers.ReadinessStateReady || s3.ReadinessReason != "" {
		t.Fatalf("expected READY transition to clear stale reason: %+v", s3)
	}

	// Nil service / nil redis safety for GetServerReadiness.
	var nilSvc *Service
	if _, ok := nilSvc.GetServerReadiness(context.Background(), "srv-1"); ok {
		t.Fatal("nil service must return ok=false")
	}
	emptySvc := &Service{}
	if _, ok := emptySvc.GetServerReadiness(context.Background(), "srv-1"); ok {
		t.Fatal("nil redis must return ok=false")
	}
}

func TestMergeAeroSelfStatus_ClearsStaleLocalJoinableOnReadinessUnblock(t *testing.T) {
	svc := &Service{stats: servers.NewStatsCache()}
	runtimeMap := livestatus.RuntimeMap{
		"node-1": {
			NodeConnected:    true,
			RunningServerIDs: []string{"srv-1"},
			HeartbeatCount:   5,
		},
	}
	falseVal := false
	trueVal := true
	pending := servers.ReadinessStatePending
	failed := servers.ReadinessStateFailed
	ready := servers.ReadinessStateReady
	disabled := servers.ReadinessStateDisabled

	// 1. PENDING(localJoinable=false) -> READY(localJoinable=nil) clears stale false -> joinable=true.
	pendingEntry := mergeAeroSelfStatus(aeroSelfStatus{}, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &pending,
		LocalJoinable:  &falseVal,
	}, 1000)
	readyEntry := mergeAeroSelfStatus(pendingEntry, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &ready,
	}, 2000)
	if readyEntry.LocalJoinable != nil {
		t.Fatalf("expected stale LocalJoinable cleared on PENDING->READY, got %v", *readyEntry.LocalJoinable)
	}
	payload := svc.toServerPayload(context.Background(), serverPayloadInput{
		ID:                   "srv-1",
		Name:                 "lobby-1",
		Status:               db.ServerStatusRUNNING,
		Software:             db.ServerSoftwarePAPER,
		NodeID:               "node-1",
		MaxPlayers:           20,
		CurrentPlayers:       1,
		ReadinessGateEnabled: true,
		SelfStatusLoaded:     true,
		SelfStatus:           readyEntry,
		RuntimeMap:           runtimeMap,
	})
	if !payload.Joinable {
		t.Fatal("expected joinable=true after PENDING(localJoinable=false) -> READY(localJoinable=nil)")
	}

	// 2. FAILED(localJoinable=false) -> READY(localJoinable=nil) also clears stale false.
	failedEntry := mergeAeroSelfStatus(aeroSelfStatus{}, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &failed,
		LocalJoinable:  &falseVal,
	}, 1000)
	recovered := mergeAeroSelfStatus(failedEntry, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &ready,
	}, 2000)
	if recovered.LocalJoinable != nil {
		t.Fatalf("expected stale LocalJoinable cleared on FAILED->READY, got %v", *recovered.LocalJoinable)
	}

	// 3. PENDING(localJoinable=false) -> DISABLED(localJoinable=nil) clears stale false.
	disabledEntry := mergeAeroSelfStatus(pendingEntry, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &disabled,
	}, 2000)
	if disabledEntry.LocalJoinable != nil {
		t.Fatalf("expected stale LocalJoinable cleared on PENDING->DISABLED, got %v", *disabledEntry.LocalJoinable)
	}

	// 4. Explicit localJoinable=false on READY is honored -> joinable=false.
	readyExplicitFalse := mergeAeroSelfStatus(pendingEntry, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &ready,
		LocalJoinable:  &falseVal,
	}, 2000)
	if readyExplicitFalse.LocalJoinable == nil || *readyExplicitFalse.LocalJoinable {
		t.Fatalf("expected explicit LocalJoinable=false honored on READY, got %v", readyExplicitFalse.LocalJoinable)
	}
	payloadFalse := svc.toServerPayload(context.Background(), serverPayloadInput{
		ID:                   "srv-1",
		Name:                 "lobby-1",
		Status:               db.ServerStatusRUNNING,
		Software:             db.ServerSoftwarePAPER,
		NodeID:               "node-1",
		MaxPlayers:           20,
		CurrentPlayers:       1,
		ReadinessGateEnabled: true,
		SelfStatusLoaded:     true,
		SelfStatus:           readyExplicitFalse,
		RuntimeMap:           runtimeMap,
	})
	if payloadFalse.Joinable {
		t.Fatal("expected joinable=false when READY explicitly sets localJoinable=false")
	}

	// 5. Explicit localJoinable=true on READY is honored -> joinable=true.
	readyExplicitTrue := mergeAeroSelfStatus(pendingEntry, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &ready,
		LocalJoinable:  &trueVal,
	}, 2000)
	if readyExplicitTrue.LocalJoinable == nil || !*readyExplicitTrue.LocalJoinable {
		t.Fatalf("expected explicit LocalJoinable=true honored on READY, got %v", readyExplicitTrue.LocalJoinable)
	}

	// 6. READY(localJoinable=false) -> READY(localJoinable=nil) keeps explicit false.
	readyStillFalse := mergeAeroSelfStatus(readyExplicitFalse, AeroSelfStatusPatch{
		ServerID:       "srv-1",
		ReadinessState: &ready,
	}, 3000)
	if readyStillFalse.LocalJoinable == nil || *readyStillFalse.LocalJoinable {
		t.Fatalf("expected READY->READY without localJoinable to preserve false, got %v", readyStillFalse.LocalJoinable)
	}
}

func TestSelfStatusGameGroupAndMapName_PreservedInFleetPayloads(t *testing.T) {
	svc := &Service{stats: servers.NewStatsCache()}
	runtimeMap := livestatus.RuntimeMap{
		"node-1": {
			NodeConnected:    true,
			RunningServerIDs: []string{"srv-1"},
			HeartbeatCount:   5,
		},
	}

	gameGroup := "  bedwars-4v4\x00\n "
	mapName := "  Airshow\t "
	patch := buildAeroSelfStatusPatch("srv-1", AeroSelfStatusBody{
		GameGroup: &gameGroup,
		MapName:   &mapName,
	})
	merged := mergeAeroSelfStatus(aeroSelfStatus{}, patch, 1000)
	if merged.GameGroup != "bedwars-4v4" || merged.MapName != "Airshow" {
		t.Fatalf("unexpected gameGroup/mapName: %+v", merged)
	}

	// Unrelated push preserves gameGroup and mapName.
	motd := "Arena 1"
	merged2 := mergeAeroSelfStatus(merged, AeroSelfStatusPatch{ServerID: "srv-1", Motd: &motd}, 2000)
	if merged2.GameGroup != "bedwars-4v4" || merged2.MapName != "Airshow" {
		t.Fatalf("unrelated push clobbered gameGroup/mapName: %+v", merged2)
	}

	payload := svc.toServerPayload(context.Background(), serverPayloadInput{
		ID:               "srv-1",
		Name:             "bw-1",
		Status:           db.ServerStatusRUNNING,
		Software:         db.ServerSoftwarePAPER,
		NodeID:           "node-1",
		MaxPlayers:       16,
		CurrentPlayers:   4,
		SelfStatusLoaded: true,
		SelfStatus:       merged2,
		RuntimeMap:       runtimeMap,
	})
	if payload.GameGroup == nil || *payload.GameGroup != "bedwars-4v4" {
		t.Fatalf("payload.GameGroup = %v, want bedwars-4v4", payload.GameGroup)
	}
	if payload.MapName == nil || *payload.MapName != "Airshow" {
		t.Fatalf("payload.MapName = %v, want Airshow", payload.MapName)
	}
	member := toGroupMember(payload)
	if member.GameGroup == nil || *member.GameGroup != "bedwars-4v4" {
		t.Fatalf("member.GameGroup = %v, want bedwars-4v4", member.GameGroup)
	}
	if member.MapName == nil || *member.MapName != "Airshow" {
		t.Fatalf("member.MapName = %v, want Airshow", member.MapName)
	}
}

func TestToServerPayload_ReadinessGateFailClosed(t *testing.T) {
	svc := &Service{stats: servers.NewStatsCache()}
	runtimeMap := livestatus.RuntimeMap{
		"node-1": {
			NodeConnected:    true,
			RunningServerIDs: []string{"srv-1"},
			HeartbeatCount:   5,
		},
	}
	trueVal := true
	falseVal := false

	mkInput := func(gateEnabled, draining bool, self aeroSelfStatus) serverPayloadInput {
		return serverPayloadInput{
			ID:                   "srv-1",
			Name:                 "lobby-1",
			Status:               db.ServerStatusRUNNING,
			Software:             db.ServerSoftwarePAPER,
			NodeID:               "node-1",
			MaxPlayers:           20,
			CurrentPlayers:       2,
			Draining:             draining,
			ReadinessGateEnabled: gateEnabled,
			SelfStatusLoaded:     true,
			SelfStatus:           self,
			RuntimeMap:           runtimeMap,
		}
	}

	// 1. Gate enabled + no self-status yet -> fail-closed joinable=false!
	pNoStatus := svc.toServerPayload(context.Background(), mkInput(true, false, aeroSelfStatus{}))
	if pNoStatus.Joinable {
		t.Fatal("expected fail-closed joinable=false when readinessGate enabled and no self-status yet")
	}
	if pNoStatus.ReadinessState != nil || pNoStatus.ReadinessReason != nil {
		t.Fatalf("expected nil readiness fields when absent, got state=%v reason=%v", pNoStatus.ReadinessState, pNoStatus.ReadinessReason)
	}

	// 2. Gate enabled + PENDING -> joinable=false.
	pPending := svc.toServerPayload(context.Background(), mkInput(true, false, aeroSelfStatus{
		ReadinessState:  servers.ReadinessStatePending,
		ReadinessReason: "waiting for PluginA",
	}))
	if pPending.Joinable {
		t.Fatal("expected joinable=false on PENDING")
	}
	if pPending.ReadinessState == nil || *pPending.ReadinessState != servers.ReadinessStatePending {
		t.Fatalf("unexpected readinessState: %v", pPending.ReadinessState)
	}
	if pPending.ReadinessReason == nil || *pPending.ReadinessReason != "waiting for PluginA" {
		t.Fatalf("unexpected readinessReason: %v", pPending.ReadinessReason)
	}

	// 3. Gate enabled + FAILED -> joinable=false.
	pFailed := svc.toServerPayload(context.Background(), mkInput(true, false, aeroSelfStatus{
		ReadinessState:  servers.ReadinessStateFailed,
		ReadinessReason: "missing PluginA",
	}))
	if pFailed.Joinable {
		t.Fatal("expected joinable=false on FAILED")
	}

	// 4. Gate enabled + DISABLED -> fail-closed joinable=false.
	pDisabled := svc.toServerPayload(context.Background(), mkInput(true, false, aeroSelfStatus{
		ReadinessState: servers.ReadinessStateDisabled,
	}))
	if pDisabled.Joinable {
		t.Fatal("expected fail-closed joinable=false when gate enabled but plugin reports DISABLED")
	}

	// 5. Gate enabled + READY -> joinable=true (and propagates to group member).
	pReady := svc.toServerPayload(context.Background(), mkInput(true, false, aeroSelfStatus{
		ReadinessState: servers.ReadinessStateReady,
		LocalJoinable:  &trueVal,
	}))
	if !pReady.Joinable {
		t.Fatal("expected joinable=true when gate enabled and READY")
	}
	member := toGroupMember(pReady)
	if !member.Joinable || member.ReadinessState == nil || *member.ReadinessState != servers.ReadinessStateReady {
		t.Fatalf("unexpected group member readiness: %+v", member)
	}

	// 6. Gate enabled + READY still respects LocalJoinable=false and Draining=true.
	pLocalFalse := svc.toServerPayload(context.Background(), mkInput(true, false, aeroSelfStatus{
		ReadinessState: servers.ReadinessStateReady,
		LocalJoinable:  &falseVal,
	}))
	if pLocalFalse.Joinable {
		t.Fatal("expected LocalJoinable=false to override READY")
	}
	pDraining := svc.toServerPayload(context.Background(), mkInput(true, true, aeroSelfStatus{
		ReadinessState: servers.ReadinessStateReady,
		LocalJoinable:  &trueVal,
	}))
	if pDraining.Joinable {
		t.Fatal("expected Draining=true to override READY")
	}

	// 7. Gate disabled + PENDING/FAILED still forces joinable=false; no status allows joinable=true.
	if svc.toServerPayload(context.Background(), mkInput(false, false, aeroSelfStatus{ReadinessState: servers.ReadinessStatePending})).Joinable {
		t.Fatal("expected PENDING to force joinable=false even when group gate disabled")
	}
	if svc.toServerPayload(context.Background(), mkInput(false, false, aeroSelfStatus{ReadinessState: servers.ReadinessStateFailed})).Joinable {
		t.Fatal("expected FAILED to force joinable=false even when group gate disabled")
	}
	if !svc.toServerPayload(context.Background(), mkInput(false, false, aeroSelfStatus{})).Joinable {
		t.Fatal("expected joinable=true when gate disabled and no readiness failure")
	}
}

func TestAeroFleetEndpoints_EnforceGroupReadinessGateFailClosed(t *testing.T) {
	applog.InitTest()
	owner := "owner-1"
	grpGated := "grp-gated"
	grpOpen := "grp-open"
	stub := &drainCacheStubDB{
		actorByID: map[string]db.GetAeroActorByIDRow{
			"actor-1": {ID: "actor-1", OwnerID: &owner},
		},
		nodesList: []db.Node{{ID: "node-1"}},
		ownerGroups: []db.ListServerGroupsByOwnerForAeroRow{
			{ID: grpGated, Name: "GatedLobby", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE},
			{ID: grpOpen, Name: "OpenLobby", Status: db.GroupStatusACTIVE, PlayerDistribution: db.PlayerDistributionStrategyBALANCE},
		},
		fullGroups: []db.ListServerGroupsRow{
			{ID: grpGated, Name: "GatedLobby", ServerConfig: []byte(`{"readinessGate":{"enabled":true,"requiredPlugins":["PluginA"]}}`)},
			{ID: grpOpen, Name: "OpenLobby", ServerConfig: []byte(`{}`)},
		},
		ownerServers: []db.ListServersByOwnerForAeroRow{
			{ID: "srv-gated", Name: "gated-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-1", MaxPlayers: 20, GroupID: &grpGated},
			{ID: "srv-open", Name: "open-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-1", MaxPlayers: 20, GroupID: &grpOpen},
		},
		serverWithGroup: map[string]db.GetServerByIDWithGroupRow{
			"srv-gated": {ID: "srv-gated", Name: "gated-1", Status: db.ServerStatusRUNNING, Software: db.ServerSoftwarePAPER, NodeID: "node-1", MaxPlayers: 20, GroupID: &grpGated},
		},
		groupByID: map[string]db.GetServerGroupByIDRow{
			grpGated: {ID: grpGated, Name: "GatedLobby", ServerConfig: []byte(`{"readinessGate":{"enabled":true}}`)},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	reg.Register("node-1", func(*services.ControlEvent) error { return nil }, func() {})
	mgr := nodes.NewManager(reg, q, nil, 0)
	mgr.RegisterNode("node-1")
	mgr.UpdateHeartbeat("node-1", &heartbeats.Snapshot{
		NodeID:         "node-1",
		Timestamp:      time.Now(),
		RunningServers: []string{"srv-gated", "srv-open"},
	})
	svc := NewService(q, mgr, nil, secrets.NewManager(), servers.NewStatsCache(), nil)

	list, svcErr := svc.ListAeroServersForActor(context.Background(), "actor-1")
	if svcErr != nil || len(list) != 2 {
		t.Fatalf("ListAeroServersForActor: len=%d err=%+v", len(list), svcErr)
	}
	byID := map[string]AeroServerInfoPayload{}
	for _, item := range list {
		byID[item.ID] = item
	}
	if byID["srv-gated"].Joinable {
		t.Fatal("expected srv-gated joinable=false before READY self-status arrives")
	}
	if !byID["srv-open"].Joinable {
		t.Fatal("expected srv-open joinable=true without readinessGate")
	}

	single, svcErr := svc.GetAeroServerInfo(context.Background(), "srv-gated")
	if svcErr != nil || single == nil || single.Joinable {
		t.Fatalf("GetAeroServerInfo gated server should fail closed: single=%+v err=%+v", single, svcErr)
	}
}
