package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func scanNodeStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type nodeStubRow struct {
	scan func(...any) error
}

func (r nodeStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type nodeStubRows struct {
	items []any
	idx   int
	err   error
}

func (r *nodeStubRows) Close()                                       {}
func (r *nodeStubRows) Err() error                                   { return r.err }
func (r *nodeStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *nodeStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *nodeStubRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *nodeStubRows) Scan(dest ...any) error {
	return scanNodeStruct(r.items[r.idx-1], dest)
}
func (r *nodeStubRows) Values() ([]any, error) { return nil, nil }
func (r *nodeStubRows) RawValues() [][]byte    { return nil }
func (r *nodeStubRows) Conn() *pgx.Conn        { return nil }

type nodeStubDB struct {
	mu          sync.Mutex
	nodesByID   map[string]db.Node
	resByID     map[string]db.NodeResource
	secByID     map[string]db.NodeSecurity
	hwByID      map[string]db.NodeHardware
	cfgByID     map[string]db.NodeConfig
	listResRows []db.NodeResource
	sumRow      *db.SumServerResourcesForNodeRow
	sumErr      error
	queryErr    error
	execErr     error
	upsertedCfg *db.NodeConfig
	execCount   int
}

func (d *nodeStubDB) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execCount++
	if d.execErr != nil {
		return pgconn.CommandTag{}, d.execErr
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *nodeStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	if strings.Contains(sql, "ListNodesWithResourcesByIDs") {
		items := make([]any, 0, len(d.listResRows))
		for _, r := range d.listResRows {
			items = append(items, r)
		}
		return &nodeStubRows{items: items}, nil
	}
	return &nodeStubRows{}, nil
}

func (d *nodeStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	idArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			idArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetNodeByID"):
		n, ok := d.nodesByID[idArg]
		if !ok {
			return nodeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeStubRow{scan: func(dest ...any) error { return scanNodeStruct(n, dest) }}
	case strings.Contains(sql, "GetNodeResourcesByNodeID"):
		r, ok := d.resByID[idArg]
		if !ok {
			return nodeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeStubRow{scan: func(dest ...any) error { return scanNodeStruct(r, dest) }}
	case strings.Contains(sql, "GetNodeSecurityByNodeID"):
		s, ok := d.secByID[idArg]
		if !ok {
			return nodeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeStubRow{scan: func(dest ...any) error { return scanNodeStruct(s, dest) }}
	case strings.Contains(sql, "GetNodeHardwareByNodeID"):
		h, ok := d.hwByID[idArg]
		if !ok {
			return nodeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeStubRow{scan: func(dest ...any) error { return scanNodeStruct(h, dest) }}
	case strings.Contains(sql, "GetNodeConfigByNodeID"):
		c, ok := d.cfgByID[idArg]
		if !ok {
			return nodeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return nodeStubRow{scan: func(dest ...any) error { return scanNodeStruct(c, dest) }}
	case strings.Contains(sql, "UpsertNodeConfig"):
		var raw []byte
		var ver int32
		if len(args) >= 4 {
			raw, _ = args[2].([]byte)
			ver, _ = args[3].(int32)
		}
		row := db.NodeConfig{ID: "cfg-1", NodeID: idArg, Config: raw, ConfigVersion: ver}
		d.upsertedCfg = &row
		return nodeStubRow{scan: func(dest ...any) error { return scanNodeStruct(row, dest) }}
	case strings.Contains(sql, "SumServerResourcesForNode"):
		if d.sumErr != nil {
			return nodeStubRow{scan: func(...any) error { return d.sumErr }}
		}
		sum := db.SumServerResourcesForNodeRow{}
		if d.sumRow != nil {
			sum = *d.sumRow
		}
		return nodeStubRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = sum.Memory
			*dest[1].(*int64) = sum.Disk
			*dest[2].(*float64) = sum.Cores
			return nil
		}}
	default:
		return nodeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func registerRespondingDaemon(reg sessionregistry.Registry, nodeID string, responder func(*services.ControlEvent) *services.ControlResponse) *bool {
	closed := false
	reg.Register(nodeID, func(ev *services.ControlEvent) error {
		if responder != nil && ev.CorrelationId != nil {
			resp := responder(ev)
			if resp != nil {
				go reg.HandleDaemonEvent(nodeID, &services.DaemonEvent{
					Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
				})
			}
		}
		return nil
	}, func() { closed = true })
	return &closed
}

func TestSelectNodeRankingAndFilters(t *testing.T) {
	stub := &nodeStubDB{
		nodesByID: map[string]db.Node{
			"n1": {ID: "n1", Tags: []byte(`["eu","ssd"]`)},
			"n2": {ID: "n2", Tags: []byte(`["eu","nvme"]`)},
			"n3": {ID: "n3", Tags: []byte(`["us"]`)},
		},
		listResRows: []db.NodeResource{
			{NodeID: "n1", TotalMemoryMb: 8192, ReservedMemoryMb: 1024, AllocatedMemoryMb: 4096, TotalCpuCores: 4, ReservedCpuCores: 1, AllocatedCpuCores: 1},
			{NodeID: "n2", TotalMemoryMb: 16384, ReservedMemoryMb: 1024, AllocatedMemoryMb: 2048, TotalCpuCores: 8, ReservedCpuCores: 1, AllocatedCpuCores: 2},
			{NodeID: "n3", TotalMemoryMb: 4096, ReservedMemoryMb: 1024, AllocatedMemoryMb: 3000, TotalCpuCores: 4, AllowMemoryOverallocation: true, AllowCpuOverallocation: true},
		},
	}
	reg := sessionregistry.New()
	m := NewManager(reg, db.New(stub), nil, 0)

	// No connected nodes
	if id, err := m.SelectNode(context.Background(), 1024, nil, 1); err != nil || id != "" {
		t.Fatalf("no connected nodes: id=%q err=%v", id, err)
	}

	registerRespondingDaemon(reg, "n1", nil)
	registerRespondingDaemon(reg, "n2", nil)
	registerRespondingDaemon(reg, "n3", nil)

	// Best memory wins (n2 has 13312 MB free)
	if id, err := m.SelectNode(context.Background(), 2048, nil, 1); err != nil || id != "n2" {
		t.Fatalf("best node = %q err=%v, want n2", id, err)
	}

	// Exclude n2 -> n1 wins (n3 has 96 MB booked even though overallocation allows it)
	if id, err := m.SelectNode(context.Background(), 2048, &NodeSelectorOptions{ExcludeNodes: []string{"n2"}}, 1); err != nil || id != "n1" {
		t.Fatalf("exclude n2 = %q err=%v, want n1", id, err)
	}

	// Tags filter + preferred node
	if id, err := m.SelectNode(context.Background(), 1024, &NodeSelectorOptions{Tags: []string{"eu"}, PreferredNodes: []string{"n1"}}, 1); err != nil || id != "n1" {
		t.Fatalf("preferred eu = %q err=%v, want n1", id, err)
	}

	// Tags filter with no match
	if id, err := m.SelectNode(context.Background(), 1024, &NodeSelectorOptions{Tags: []string{"gpu"}}, 1); err != nil || id != "" {
		t.Fatalf("no matching tag = %q err=%v", id, err)
	}

	// High memory request only satisfied by overallocation node n3
	if id, err := m.SelectNode(context.Background(), 32768, nil, -1); err != nil || id != "n3" {
		t.Fatalf("overallocation = %q err=%v, want n3", id, err)
	}

	// AllowedNodes restricts placement to the allowlist (n2 is otherwise best).
	if id, err := m.SelectNode(context.Background(), 2048, &NodeSelectorOptions{AllowedNodes: []string{"n1", "n3"}}, 1); err != nil || id != "n1" {
		t.Fatalf("allowed n1,n3 = %q err=%v, want n1", id, err)
	}

	// AllowedNodes wins over a preferred node outside the allowlist.
	if id, err := m.SelectNode(context.Background(), 1024, &NodeSelectorOptions{AllowedNodes: []string{"n1"}, PreferredNodes: []string{"n2"}}, 1); err != nil || id != "n1" {
		t.Fatalf("allowed n1 + preferred n2 = %q err=%v, want n1", id, err)
	}

	// AllowedNodes with no eligible member selects nothing.
	if id, err := m.SelectNode(context.Background(), 2048, &NodeSelectorOptions{AllowedNodes: []string{"nonexistent"}}, 1); err != nil || id != "" {
		t.Fatalf("allowed nonexistent = %q err=%v, want empty", id, err)
	}

	// parseNodeTags helper
	if parseNodeTags(nil) != nil || parseNodeTags([]byte("bad")) != nil {
		t.Fatal("parseNodeTags edge cases")
	}
}

func TestManagerControlHeartbeatAndLifecycle(t *testing.T) {
	stub := &nodeStubDB{
		sumRow: &db.SumServerResourcesForNodeRow{Memory: 4096, Disk: 20480, Cores: 2.5},
	}
	reg := sessionregistry.New()
	m := NewManager(reg, db.New(stub), nil, 0)
	m.SetEvents(nil)
	m.SetEvents(events.Nop{})

	// RequestNodeControl on disconnected node
	if res := m.RequestNodeControl(context.Background(), "offline", controls.ListTemplates(), 0, false); res != nil {
		t.Fatalf("expected nil on disconnected node, got %+v", res)
	}
	if m.SendConsoleCommand(context.Background(), "offline", "srv-1", "say hi") {
		t.Fatal("expected false sending console command to offline node")
	}
	if m.PushConfigUpdate(context.Background(), "offline", []byte("{bad")) {
		t.Fatal("expected false for invalid config JSON")
	}

	// Connected daemon returning success / failure / timeout
	closed := registerRespondingDaemon(reg, "n1", func(ev *services.ControlEvent) *services.ControlResponse {
		return &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: []byte(`{"ok":true}`)}
	})
	m.EnsureConnectionTracking("n1")
	if m.GetConnection("n1") == nil || len(m.Connections()) != 1 || len(m.ConnectedNodeIDs()) != 1 {
		t.Fatal("EnsureConnectionTracking failed to re-arm live session")
	}

	hw := &types.DetectedHardware{DetectedAt: "2026-01-01T00:00:00Z"}
	m.UpdateHardwareSnapshot("n1", hw)
	if m.GetConnection("n1").LastHardwareSnapshot != hw {
		t.Fatal("hardware snapshot not updated")
	}

	// Add/Remove server from heartbeat edge cases (nil heartbeat data initially)
	m.RemoveServerFromHeartbeat("n1", "srv-1")
	m.AddServerToHeartbeat("n1", "srv-1")
	if len(m.LastHeartbeat("n1").RunningServers) != 1 {
		t.Fatal("AddServerToHeartbeat should initialize snapshot when nil")
	}
	m.RemoveServerFromHeartbeat("n1", "not-present")
	m.AddServerToHeartbeat("unknown", "srv-1")

	res := m.RequestNodeControl(context.Background(), "n1", controls.ListTemplates(), time.Second, false)
	if res == nil || !res.Success {
		t.Fatalf("RequestNodeControl success failed: %+v", res)
	}
	if !m.SendConsoleCommand(context.Background(), "n1", "srv-1", "list") {
		t.Fatal("SendConsoleCommand should return true when connected")
	}
	if !m.PushConfigUpdate(context.Background(), "n1", []byte(`{}`)) {
		t.Fatal("PushConfigUpdate should succeed")
	}

	// Daemon error response (non-transient)
	registerRespondingDaemon(reg, "n-err", func(ev *services.ControlEvent) *services.ControlResponse {
		errMsg := "permission denied"
		return &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: false, Error: &errMsg}
	})
	errRes := m.RequestNodeControl(context.Background(), "n-err", controls.ListTemplates(), time.Second, false)
	if errRes == nil || errRes.Success || errRes.Error != "permission denied" {
		t.Fatalf("expected non-transient error result, got %+v", errRes)
	}

	// Transient timeout response returns nil
	registerRespondingDaemon(reg, "n-timeout", nil)
	if toRes := m.RequestNodeControl(context.Background(), "n-timeout", controls.ListTemplates(), 20*time.Millisecond, true); toRes != nil {
		t.Fatalf("expected nil on timeout, got %+v", toRes)
	}

	// checkHeartbeats forces offline after MaxMissedHeartbeats
	m.mu.Lock()
	m.connections["n1"].LastHeartbeat = time.Now().Add(-3 * HeartbeatTimeout)
	m.connections["n1"].MissedHeartbeats = MaxMissedHeartbeats - 1
	m.mu.Unlock()
	m.checkHeartbeats()
	if !*closed {
		t.Fatal("expected checkHeartbeats to close overdue session")
	}

	// ForceOffline on untracked node without session
	m.RegisterNode("n-nosess")
	m.ForceOffline("n-nosess", "manual")
	if m.GetConnection("n-nosess") != nil {
		t.Fatal("expected n-nosess unregistered")
	}

	// RevokeConnection with and without session
	revClosed := registerRespondingDaemon(reg, "n-rev", nil)
	m.RegisterNode("n-rev")
	m.RevokeConnection("n-rev", "key rotated")
	if !*revClosed {
		t.Fatal("expected RevokeConnection to close session")
	}
	m.RevokeConnection("n-absent", "cleanup")

	// SyncAllocatedResourcesFromServers
	if err := m.SyncAllocatedResourcesFromServers(context.Background(), "n1", ""); err != nil {
		t.Fatalf("SyncAllocatedResourcesFromServers: %v", err)
	}
	stub.sumErr = errors.New("sum fail")
	if err := m.SyncAllocatedResourcesFromServers(context.Background(), "n1", ""); err == nil {
		t.Fatal("expected error on sum failure")
	}
}

func TestLoadBundleToProtoAndRemoteConfig(t *testing.T) {
	now := time.Now().UTC()
	maint := db.PersistedNodeStatusMAINTENANCE
	errStat := db.PersistedNodeStatusERROR
	loc := "eu-central"
	drainReason := "upgrade"
	fp := "SHA256:xyz"
	diskType := "nvme"
	mac := "aa:bb:cc:dd:ee:ff"
	memType := "DDR5"
	memSpeed := int32(4800)
	maxRam := int32(14336)
	maxDisk := int64(92160)

	stub := &nodeStubDB{
		nodesByID: map[string]db.Node{
			"n1": {
				ID: "n1", Name: "alpha", Hostname: "alpha.example.com",
				Status: &maint, IsDraining: true, DrainStartedAt: &now, DrainReason: &drainReason,
				Location: &loc, Tags: []byte(`["eu"]`), LastHeartbeat: &now, CreatedAt: now, UpdatedAt: now,
			},
		},
		resByID: map[string]db.NodeResource{
			"n1": {
				NodeID:                 "n1",
				TotalCpuCores:          8,
				TotalMemoryMb:          16384,
				TotalDiskMb:            102400,
				AllocatedCpuCores:      4,
				AllocatedMemoryMb:      6144,
				AllocatedDiskMb:        51200,
				MaxAllocatableMemoryMb: &maxRam,
				MaxAllocatableDiskMb:   &maxDisk,
				MaxAllocatableCpuCores: float64Ptr(7),
				ReservedMemoryMb:       2048,
				ReservedDiskMb:         10240,
				ReservedCpuCores:       1,
			},
		},
		secByID: map[string]db.NodeSecurity{
			"n1": {NodeID: "n1", IsRegistered: true, KeyFingerprint: &fp, LastAuthAt: &now},
		},
		hwByID: map[string]db.NodeHardware{
			"n1": {NodeID: "n1", Platform: strPtr("linux"), PlatformVersion: strPtr("6.8"), Architecture: strPtr("amd64"), DiskType: &diskType},
		},
		cfgByID: map[string]db.NodeConfig{
			"n1": {ID: "cfg-1", NodeID: "n1", Config: []byte(`{"logLevel":"debug"}`), ConfigVersion: 2, PushedAt: &now},
		},
	}

	q := db.New(stub)
	bundle, err := LoadBundle(context.Background(), q, "n1")
	if err != nil || bundle.Resources == nil || bundle.Security == nil || bundle.Hardware == nil || bundle.Config == nil {
		t.Fatalf("LoadBundle failed: bundle=%+v err=%v", bundle, err)
	}
	if _, err := LoadBundle(context.Background(), q, "missing"); err == nil {
		t.Fatal("expected error for missing node")
	}

	// ToProto coverage (nil, maintenance, error, online, offline, hardware)
	if ToProto(nil, false, nil) != nil {
		t.Fatal("ToProto(nil) should be nil")
	}
	liveHW := &types.DetectedHardware{
		Cpu:     &types.CpuInfo{Model: "EPYC", Cores: 16, Threads: 32, Speed: 3200, Architecture: "x86_64"},
		Memory:  &types.MemoryInfo{Total: 65536, Available: 32768, Type: &memType, Speed: &memSpeed},
		Storage: &types.StorageInfo{Total: 1000000, Available: 500000, Path: "/srv"},
		System:  &types.SystemInfo{Os: "Ubuntu", Kernel: "6.8", Hostname: "alpha-host", Uptime: 999},
		Network: &types.NetworkInfo{Interfaces: []*types.NetworkInterface{{Name: "eth0", Ip: "198.51.100.10", Mac: &mac, IsInternal: false}, nil}},
		Java:    []*types.JavaInstallation{{Version: "21", Vendor: "Temurin", Path: "/usr/bin/java", IsDefault: true}, {Path: ""}, nil},
	}
	conn := &Connection{
		NodeID:               "n1",
		ConnectedAt:          now.Add(-time.Minute),
		LastHeartbeat:        now,
		LastHardwareSnapshot: liveHW,
		LastHeartbeatData: &heartbeats.Snapshot{
			NodeID: "n1", SFTPEnabled: true, SFTPListening: true, SFTPPort: 2022, SFTPFingerprint: "SHA256:sftp",
		},
	}
	protoNode := ToProto(bundle, true, conn)
	if protoNode.GetLiveStatus() != types.NodeLiveStatus_NODE_LIVE_STATUS_MAINTENANCE || protoNode.GetResources().GetCpu() != 8 || protoNode.GetHardware() != liveHW {
		t.Fatalf("ToProto mismatch: %+v", protoNode)
	}
	if protoNode.GetAllocatedResources().GetCpu() != 4 ||
		protoNode.GetAllocatedResources().GetMemory() != 6144 ||
		protoNode.GetAllocatedResources().GetDisk() != 51200 {
		t.Fatalf("ToProto allocated resources mismatch: %+v", protoNode.GetAllocatedResources())
	}
	if protoNode.GetMaxAllocatableRam() != 14336 ||
		protoNode.GetMaxAllocatableDisk() != 92160 ||
		protoNode.GetMaxAllocatableCores() != 7 ||
		protoNode.GetReservedRam() != 2048 ||
		protoNode.GetReservedDisk() != 10240 ||
		protoNode.GetReservedCores() != 1 {
		t.Fatalf("ToProto capacity fields mismatch: %+v", protoNode)
	}
	if protoNode.IsRegistered == nil || !protoNode.GetIsRegistered() ||
		protoNode.AuthFailures == nil || protoNode.GetAuthFailures() != 0 ||
		protoNode.IsLocked == nil || protoNode.GetIsLocked() ||
		protoNode.GetLastAuthAt() == nil || !protoNode.GetLastAuthAt().AsTime().Equal(now) {
		t.Fatalf("ToProto security fields mismatch: %+v", protoNode)
	}
	bundle.Node.Status = &errStat
	if ToProto(bundle, false, nil).GetLiveStatus() != types.NodeLiveStatus_NODE_LIVE_STATUS_ERROR {
		t.Fatal("expected ERROR live status")
	}
	bundle.Node.Status = nil
	if ToProto(bundle, true, nil).GetLiveStatus() != types.NodeLiveStatus_NODE_LIVE_STATUS_ONLINE || ToProto(bundle, false, nil).GetLiveStatus() != types.NodeLiveStatus_NODE_LIVE_STATUS_OFFLINE {
		t.Fatal("expected ONLINE/OFFLINE live status")
	}

	// MapNodeToResponse with live HW, drain, SFTP
	restNode := MapNodeToResponse(bundle, true, conn)
	if restNode.Sftp == nil || restNode.Sftp.Port != 2022 || restNode.DrainReason == nil || restNode.Hardware == nil || len(restNode.Hardware.Java) != 1 || len(restNode.Hardware.Network.Interfaces) != 1 {
		t.Fatalf("MapNodeToResponse mismatch: %+v", restNode)
	}
	if valueOrNil(nil) != nil || valueOrNil(&loc) != loc {
		t.Fatal("valueOrNil mismatch")
	}

	// Service RemoteConfig / UpdateRemoteConfig / PushRemoteConfig / DaemonSettings / NodeDaemonSettings
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := NewManager(reg, q, nil, 0)
	svc := NewService(st, mgr, settings.NewService(st, nil), nil, nil, nil, nil)
	svc.SetEvents(nil)
	if svc.Manager() != mgr {
		t.Fatal("Manager getter mismatch")
	}

	rc, svcErr := svc.RemoteConfig(context.Background(), "n1")
	if svcErr != nil || rc["version"] != int32(2) {
		t.Fatalf("RemoteConfig: %+v err=%+v", rc, svcErr)
	}
	if _, svcErr := svc.RemoteConfig(context.Background(), "missing"); svcErr == nil || svcErr.Code != "NOT_FOUND" {
		t.Fatalf("RemoteConfig missing: %+v", svcErr)
	}

	// PushRemoteConfig while disconnected
	if _, svcErr := svc.PushRemoteConfig(context.Background(), "n1"); svcErr == nil || svcErr.Code != "NOT_CONNECTED" {
		t.Fatalf("PushRemoteConfig offline: %+v", svcErr)
	}

	// Connect node and test UpdateRemoteConfig + PushRemoteConfig
	registerRespondingDaemon(reg, "n1", func(ev *services.ControlEvent) *services.ControlResponse {
		return &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true}
	})
	mgr.RegisterNode("n1")

	upd, svcErr := svc.UpdateRemoteConfig(context.Background(), "n1", map[string]any{"logLevel": "warn"})
	if svcErr != nil || upd["version"] != int32(3) || upd["pushed"] != true {
		t.Fatalf("UpdateRemoteConfig: %+v err=%+v", upd, svcErr)
	}
	pushed, svcErr := svc.PushRemoteConfig(context.Background(), "n1")
	if svcErr != nil || pushed["pushed"] != true {
		t.Fatalf("PushRemoteConfig online: %+v err=%+v", pushed, svcErr)
	}

	// DaemonSettings & NodeDaemonSettings
	ds, svcErr := svc.DaemonSettings(context.Background())
	if svcErr != nil || ds["logLevel"] != "info" {
		t.Fatalf("DaemonSettings: %+v err=%+v", ds, svcErr)
	}
	nds, svcErr := svc.NodeDaemonSettings(context.Background(), "n1")
	if svcErr != nil {
		t.Fatalf("NodeDaemonSettings err: %+v", svcErr)
	}
	merged := nds["settings"].(map[string]any)
	if merged["logLevel"] != "debug" {
		t.Fatalf("expected node override logLevel=debug, got %+v", merged)
	}
	if _, err := json.Marshal(nds); err != nil {
		t.Fatalf("json marshal nds: %v", err)
	}
}

func TestToProtoSecurityFields(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	lastAuth := now.Add(-10 * time.Minute)
	futureLock := now.Add(30 * time.Minute)
	pastLock := now.Add(-5 * time.Minute)

	baseNode := db.Node{
		ID:        "node-sec-1",
		Name:      "edge-1",
		Hostname:  "edge-1.example.com",
		CreatedAt: now,
		UpdatedAt: now,
	}

	t.Run("registered node", func(t *testing.T) {
		got := ToProto(&Bundle{
			Node: baseNode,
			Security: &db.NodeSecurity{
				NodeID:       baseNode.ID,
				IsRegistered: true,
				LastAuthAt:   &lastAuth,
				AuthFailures: 0,
			},
		}, true, nil)

		if got.IsRegistered == nil || !got.GetIsRegistered() {
			t.Fatalf("expected IsRegistered=true, got %v", got.IsRegistered)
		}
		if got.GetLastAuthAt() == nil || !got.GetLastAuthAt().AsTime().Equal(lastAuth) {
			t.Fatalf("expected LastAuthAt=%v, got %v", lastAuth, got.GetLastAuthAt())
		}
		if got.AuthFailures == nil || got.GetAuthFailures() != 0 {
			t.Fatalf("expected AuthFailures=0, got %v", got.AuthFailures)
		}
		if got.IsLocked == nil || got.GetIsLocked() {
			t.Fatalf("expected IsLocked=false, got %v", got.IsLocked)
		}
	})

	t.Run("unregistered node", func(t *testing.T) {
		got := ToProto(&Bundle{
			Node: baseNode,
			Security: &db.NodeSecurity{
				NodeID:       baseNode.ID,
				IsRegistered: false,
				AuthFailures: 0,
			},
		}, false, nil)

		if got.IsRegistered == nil || got.GetIsRegistered() {
			t.Fatalf("expected IsRegistered=false, got %v", got.IsRegistered)
		}
		if got.GetLastAuthAt() != nil {
			t.Fatalf("expected LastAuthAt=nil, got %v", got.GetLastAuthAt())
		}
		if got.AuthFailures == nil || got.GetAuthFailures() != 0 {
			t.Fatalf("expected AuthFailures=0, got %v", got.AuthFailures)
		}
		if got.IsLocked == nil || got.GetIsLocked() {
			t.Fatalf("expected IsLocked=false, got %v", got.IsLocked)
		}
	})

	t.Run("locked node", func(t *testing.T) {
		got := ToProto(&Bundle{
			Node: baseNode,
			Security: &db.NodeSecurity{
				NodeID:       baseNode.ID,
				IsRegistered: true,
				LastAuthAt:   &lastAuth,
				AuthFailures: 5,
				LockedUntil:  &futureLock,
			},
		}, false, nil)

		if got.IsRegistered == nil || !got.GetIsRegistered() {
			t.Fatalf("expected IsRegistered=true, got %v", got.IsRegistered)
		}
		if got.GetLastAuthAt() == nil || !got.GetLastAuthAt().AsTime().Equal(lastAuth) {
			t.Fatalf("expected LastAuthAt=%v, got %v", lastAuth, got.GetLastAuthAt())
		}
		if got.AuthFailures == nil || got.GetAuthFailures() != 5 {
			t.Fatalf("expected AuthFailures=5, got %v", got.AuthFailures)
		}
		if got.IsLocked == nil || !got.GetIsLocked() {
			t.Fatalf("expected IsLocked=true, got %v", got.IsLocked)
		}
	})

	t.Run("expired lock is not locked", func(t *testing.T) {
		got := ToProto(&Bundle{
			Node: baseNode,
			Security: &db.NodeSecurity{
				NodeID:       baseNode.ID,
				IsRegistered: true,
				AuthFailures: 3,
				LockedUntil:  &pastLock,
			},
		}, false, nil)

		if got.AuthFailures == nil || got.GetAuthFailures() != 3 {
			t.Fatalf("expected AuthFailures=3, got %v", got.AuthFailures)
		}
		if got.IsLocked == nil || got.GetIsLocked() {
			t.Fatalf("expected IsLocked=false for expired lock, got %v", got.IsLocked)
		}
	})

	t.Run("nil security leaves optional fields unset", func(t *testing.T) {
		got := ToProto(&Bundle{Node: baseNode}, false, nil)

		if got.IsRegistered != nil || got.LastAuthAt != nil || got.AuthFailures != nil || got.IsLocked != nil {
			t.Fatalf("expected nil security fields when bundle.Security is nil, got %+v", got)
		}
	})
}

func TestToProtoCoversAllSecurityAndCoreFields(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	lastHeartbeat := now.Add(-15 * time.Second)
	lastAuth := now.Add(-5 * time.Minute)
	lockedUntil := now.Add(20 * time.Minute)
	hwDetected := now.Add(-2 * time.Minute)
	maint := db.PersistedNodeStatusMAINTENANCE
	loc := "eu-west-1"
	maxRam := int32(28672)
	maxDisk := int64(204800)
	maxCores := 14.0
	memType := "DDR5"
	memSpeed := int32(5200)
	diskType := "nvme"
	mac := "aa:bb:cc:dd:ee:01"

	bundle := &Bundle{
		Node: db.Node{
			ID:            "node-full-1",
			Name:          "edge-full",
			Hostname:      "edge-full.example.com",
			Status:        &maint,
			Location:      &loc,
			Tags:          []byte(`["eu","nvme"]`),
			LastHeartbeat: &lastHeartbeat,
			CreatedAt:     now.Add(-24 * time.Hour),
			UpdatedAt:     now,
		},
		Resources: &db.NodeResource{
			NodeID:                 "node-full-1",
			TotalCpuCores:          16,
			TotalMemoryMb:          32768,
			TotalDiskMb:            256000,
			AllocatedCpuCores:      6,
			AllocatedMemoryMb:      12288,
			AllocatedDiskMb:        65536,
			MaxAllocatableMemoryMb: &maxRam,
			MaxAllocatableDiskMb:   &maxDisk,
			MaxAllocatableCpuCores: &maxCores,
			ReservedMemoryMb:       2048,
			ReservedDiskMb:         16384,
			ReservedCpuCores:       2,
			PortRangeStart:         25565,
			PortRangeEnd:           25700,
			ReservedPorts:          []byte(`[25565,25575]`),
		},
		Security: &db.NodeSecurity{
			NodeID:       "node-full-1",
			IsRegistered: true,
			LastAuthAt:   &lastAuth,
			AuthFailures: 2,
			LockedUntil:  &lockedUntil,
		},
		Hardware: &db.NodeHardware{
			NodeID:     "node-full-1",
			DiskType:   &diskType,
			DetectedAt: hwDetected,
			UpdatedAt:  hwDetected,
		},
		Config: &db.NodeConfig{
			ID:            "cfg-full-1",
			NodeID:        "node-full-1",
			Config:        []byte(`{"logLevel":"info"}`),
			ConfigVersion: 4,
			PushedAt:      &now,
		},
	}

	liveHW := &types.DetectedHardware{
		Cpu:        &types.CpuInfo{Model: "EPYC 9654", Cores: 16, Threads: 32, Speed: 3400, Architecture: "x86_64"},
		Memory:     &types.MemoryInfo{Total: 32768, Available: 20480, Type: &memType, Speed: &memSpeed},
		Storage:    &types.StorageInfo{Total: 256000, Available: 190000, Type: &diskType, Path: "/var/lib/aelion"},
		System:     &types.SystemInfo{Os: "Ubuntu 24.04", Kernel: "6.8", Hostname: "edge-full", Uptime: 4200},
		Network:    &types.NetworkInfo{Interfaces: []*types.NetworkInterface{{Name: "eth0", Ip: "198.51.100.42", Mac: &mac}}},
		Java:       []*types.JavaInstallation{{Version: "21.0.5", Vendor: "Temurin", Path: "/usr/bin/java", IsDefault: true}},
		DetectedAt: hwDetected.Format(time.RFC3339Nano),
	}
	conn := &Connection{
		NodeID:               bundle.Node.ID,
		ConnectedAt:          now.Add(-time.Hour),
		LastHeartbeat:        lastHeartbeat,
		LastHardwareSnapshot: liveHW,
	}

	got := ToProto(bundle, true, conn)
	if got == nil {
		t.Fatal("ToProto returned nil for populated bundle")
	}

	// Proto-descriptor completeness guard: every declared field on types.Node
	// must be populated when a full Bundle + Connection is provided so future
	// schema additions cannot be silently dropped by ToProto.
	msg := got.ProtoReflect()
	fields := msg.Descriptor().Fields()
	if fields.Len() == 0 {
		t.Fatal("types.Node descriptor has no fields")
	}
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if !msg.Has(fd) {
			t.Errorf("ToProto omitted types.Node field %q (number %d)", fd.Name(), fd.Number())
		}
	}

	// Explicit semantic assertions for security, connectivity, capacity, and hardware.
	if !got.GetIsRegistered() {
		t.Fatalf("expected IsRegistered=true, got %v", got.IsRegistered)
	}
	if !got.GetIsLocked() {
		t.Fatalf("expected IsLocked=true, got %v", got.IsLocked)
	}
	if got.GetAuthFailures() != 2 {
		t.Fatalf("expected AuthFailures=2, got %d", got.GetAuthFailures())
	}
	if !got.GetLastAuthAt().AsTime().Equal(lastAuth) {
		t.Fatalf("expected LastAuthAt=%v, got %v", lastAuth, got.GetLastAuthAt().AsTime())
	}
	if !got.GetIsConnected() {
		t.Fatalf("expected IsConnected=true, got %v", got.IsConnected)
	}
	if got.GetResources().GetCpu() != 16 || got.GetResources().GetMemory() != 32768 || got.GetResources().GetDisk() != 256000 {
		t.Fatalf("unexpected Resources: %+v", got.GetResources())
	}
	if got.GetHardware() != liveHW {
		t.Fatalf("expected Hardware pointer to match live snapshot")
	}
	if !got.GetHardwareUpdatedAt().AsTime().Equal(hwDetected) {
		t.Fatalf("expected HardwareUpdatedAt=%v, got %v", hwDetected, got.GetHardwareUpdatedAt().AsTime())
	}
}

func TestToProtoHardwareFallbackFromBundle(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	liveHB := now.Add(-5 * time.Second)
	dbHB := now.Add(-2 * time.Minute)
	model := "AMD EPYC 7763"
	cores := int32(16)
	threads := int32(32)
	mhz := int32(2450)
	memTotal := int32(32768)
	memAvail := int32(12000)
	diskTotal := int64(102400)
	diskAvail := int64(51200)
	diskType := "nvme"
	platform := "linux"
	kernel := "6.8.0"
	arch := "amd64"
	host := "staging-01"

	bundle := &Bundle{
		Node: db.Node{
			ID:            "node-fb-1",
			Name:          "staging-01",
			Hostname:      "10.201.0.55",
			LastHeartbeat: &dbHB,
			CreatedAt:     now.Add(-time.Hour),
			UpdatedAt:     now,
		},
		Hardware: &db.NodeHardware{
			NodeID:            "node-fb-1",
			CpuModel:          &model,
			CpuCores:          &cores,
			CpuThreads:        &threads,
			CpuFrequencyMhz:   &mhz,
			TotalMemoryMb:     &memTotal,
			AvailableMemoryMb: &memAvail,
			TotalDiskMb:       &diskTotal,
			AvailableDiskMb:   &diskAvail,
			DiskType:          &diskType,
			Platform:          &platform,
			PlatformVersion:   &kernel,
			Architecture:      &arch,
			Hostname:          &host,
			DetectedAt:        now,
		},
	}

	// Nil connection falls back to bundle.Hardware and node.LastHeartbeat.
	gotOffline := ToProto(bundle, false, nil)
	if gotOffline.GetHardware() == nil {
		t.Fatal("expected Hardware fallback from bundle.Hardware when connection is nil")
	}
	if gotOffline.GetHardware().GetCpu().GetModel() != model ||
		gotOffline.GetHardware().GetCpu().GetArchitecture() != arch ||
		gotOffline.GetHardware().GetCpu().GetSpeed() != mhz ||
		gotOffline.GetHardware().GetMemory().GetTotal() != memTotal ||
		gotOffline.GetHardware().GetMemory().GetAvailable() != memAvail ||
		gotOffline.GetHardware().GetStorage().GetTotal() != 102400 ||
		gotOffline.GetHardware().GetStorage().GetAvailable() != 51200 ||
		gotOffline.GetHardware().GetSystem().GetHostname() != host {
		t.Fatalf("unexpected fallback hardware: %+v", gotOffline.GetHardware())
	}
	if !gotOffline.GetLastHeartbeat().AsTime().Equal(dbHB) {
		t.Fatalf("expected DB LastHeartbeat fallback, got %v", gotOffline.GetLastHeartbeat().AsTime())
	}

	// Connected node without LastHardwareSnapshot still falls back to bundle.Hardware,
	// while using live connection.LastHeartbeat.
	gotNoSnap := ToProto(bundle, true, &Connection{NodeID: "node-fb-1", LastHeartbeat: liveHB})
	if gotNoSnap.GetHardware() == nil || gotNoSnap.GetHardware().GetCpu().GetModel() != model {
		t.Fatalf("expected fallback hardware when snapshot nil, got %+v", gotNoSnap.GetHardware())
	}
	if !gotNoSnap.GetLastHeartbeat().AsTime().Equal(liveHB) {
		t.Fatalf("expected live connection LastHeartbeat=%v, got %v", liveHB, gotNoSnap.GetLastHeartbeat().AsTime())
	}

	// Non-meaningful persisted hardware returns nil.
	emptyBundle := &Bundle{
		Node:     bundle.Node,
		Hardware: &db.NodeHardware{NodeID: "node-fb-1"},
	}
	if gotEmpty := ToProto(emptyBundle, false, nil); gotEmpty.GetHardware() != nil {
		t.Fatalf("expected nil hardware for empty persisted row, got %+v", gotEmpty.GetHardware())
	}
}
