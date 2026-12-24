package groups

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanGroupStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

func TestMapperParsingAndProto(t *testing.T) {
	badSc := parseScalingJSON([]byte("not-json"))
	if badSc.MaxInstances != 1 || badSc.CooldownPeriod != 60 {
		t.Fatalf("bad scaling JSON defaults: %+v", badSc)
	}
	zeroSc := parseScalingJSON([]byte(`{"scalingMetric": 1}`))
	if zeroSc.MaxInstances != 1 || zeroSc.EvaluationPeriod != 60 || zeroSc.ScaleUpThreshold != 75 || zeroSc.ScaleDownThreshold != 25 || zeroSc.ScaleUpIncrement != 1 || zeroSc.ScaleDownIncrement != 1 || zeroSc.ScalingMetric != "time_based" {
		t.Fatalf("zero scaling JSON defaults: %+v", zeroSc)
	}
	if got := normalizeScalingMetricWire(float64(2)); got != "player_count" {
		t.Fatalf("metric 2 = %q", got)
	}
	if got := normalizeScalingMetricWire(float64(99)); got != "utilization" {
		t.Fatalf("metric 99 = %q", got)
	}
	if got := normalizeScalingMetricWire("  "); got != "utilization" {
		t.Fatalf("blank metric = %q", got)
	}
	if got := normalizeScalingMetricWire(nil); got != "utilization" {
		t.Fatalf("nil metric = %q", got)
	}

	fallbackCfg := parseServerConfigJSON([]byte("invalid"))
	if fallbackCfg["memory"] != 1024 || fallbackCfg["maxPlayers"] != 20 {
		t.Fatalf("fallback server config: %+v", fallbackCfg)
	}
	if parseNodeSelectorJSON(nil) != nil || parseNodeSelectorJSON([]byte("bad")) != nil {
		t.Fatal("expected nil selector for empty/bad JSON")
	}
	sel := parseNodeSelectorJSON([]byte(`{"tags":["eu"],"excludeNodes":["n2"],"preferredNodes":["n1"]}`))
	if sel == nil || len(sel.Tags) != 1 || sel.PreferredNodes[0] != "n1" {
		t.Fatalf("parsed selector: %+v", sel)
	}

	now := time.Now().UTC()
	desc := "Lobby fleet"
	tplID := "tpl-1"
	tplName := "Lobby Template"
	tplRev := int32(3)
	tplFiles := int32(10)
	staleRev := int32(1)
	otherTpl := "tpl-old"

	deployJSON := marshalTemplateDeploy(GroupTemplateDeploy{TemplateID: tplID, Revision: 2})
	scalingJSON := marshalScaling(applyScalingDefaults(ScalingConfig{
		Enabled:      true,
		MinInstances: 1,
		MaxInstances: 5,
	}))
	cfgJSON := marshalServerConfig(ServerConfig{
		"memory":         2048,
		"maxPlayers":     50,
		"javaPath":       "/usr/bin/java",
		"jvmArgs":        []any{"-Xms1G"},
		"serverArgs":     []any{"nogui"},
		"environment":    map[string]any{"ENV": "prod"},
		"autoStart":      true,
		"restartOnCrash": true,
		"maxRestarts":    3,
	})
	selJSON := marshalNodeSelector(sel)
	if marshalNodeSelector(nil) != nil {
		t.Fatal("expected nil for nil NodeSelector")
	}

	members := []db.ListGroupServerSummariesRow{
		{ID: "srv-1", ManagementType: db.ServerManagementTypeGROUP, TemplateID: &tplID, TemplateRevision: &staleRev},
		{ID: "srv-2", ManagementType: db.ServerManagementTypeSTANDALONE, TemplateID: &otherTpl},
	}

	row := db.GetServerGroupByIDRow{
		ID:                   "grp-1",
		Name:                 "Lobbies",
		Description:          &desc,
		Type:                 db.ServerTypeLOBBY,
		TemplateID:           tplID,
		TemplateDeploy:       deployJSON,
		Scaling:              scalingJSON,
		ServerConfig:         cfgJSON,
		NodeSelector:         selJSON,
		PlayerDistribution:   db.PlayerDistributionStrategyBALANCE,
		StaticTemplatePolicy: db.StaticTemplatePolicy("MANUAL"),
		Status:               db.GroupStatusACTIVE,
		CreatedAt:            now,
		UpdatedAt:            now,
		TemplateRowID:        &tplID,
		TemplateName:         &tplName,
		TemplateRevision:     &tplRev,
		TemplateFileCount:    &tplFiles,
	}
	data := mapGroupRow(row, members)
	if data.Mode != "autoscaled" || data.StaticMemberCount != 1 || len(data.Servers) != 2 {
		t.Fatalf("mapGroupRow mismatch: %+v", data)
	}
	if data.TemplateDrift == nil || !data.TemplateDrift.Detected || data.TemplateDrift.Reason != "revision" || data.TemplateDrift.StaleServerCount != 2 {
		t.Fatalf("unexpected template drift: %+v", data.TemplateDrift)
	}

	listData := mapListGroupRow(db.ListServerGroupsRow{
		ID: "grp-2", Name: "Static", Type: db.ServerTypeGAME, TemplateID: tplID,
		Scaling: []byte(`{"enabled":false}`), ServerConfig: []byte(`{}`),
		PlayerDistribution:   db.PlayerDistributionStrategyFILLFIRST,
		StaticTemplatePolicy: db.StaticTemplatePolicy("INCLUDE"), Status: db.GroupStatusPAUSED,
		CreatedAt: now, UpdatedAt: now,
	}, nil)
	if listData.Mode != "static" || listData.Template != nil {
		t.Fatalf("mapListGroupRow mismatch: %+v", listData)
	}

	targetPlayers := 25
	util := 82.5
	curInst := 2
	desInst := 3
	prog := 50
	errStr := "offline"
	kickMsg := "draining"
	data.Scaling.TargetPlayersPerServer = &targetPlayers
	data.Scaling.LastScaleEvent = &GroupScaleEvent{
		Action:           "scale_up",
		Message:          "high load",
		Utilization:      &util,
		CurrentInstances: &curInst,
		DesiredInstances: &desInst,
		At:               now.Format(time.RFC3339),
	}
	data.Scaling.CapacityDrain = &CapacityDrainState{
		StartedAt:   now.Format(time.RFC3339),
		KickMessage: &kickMsg,
	}
	data.TemplateDeploy = &GroupTemplateDeploy{
		TemplateID: tplID,
		Revision:   2,
		Rollout: &GroupTemplateRolloutActive{
			Mode:             "rolling",
			TargetTemplateID: tplID,
			TargetRevision:   3,
			StartedAt:        now.Format(time.RFC3339),
		},
		PendingRollout: &GroupTemplatePendingRollout{
			Mode:             "full",
			TargetTemplateID: tplID,
			TargetRevision:   4,
			RequestedAt:      now.Format(time.RFC3339),
		},
	}
	data.TemplateDrift.RolloutMode = "rolling"
	data.TemplateSync = &GroupTemplateSync{
		Ready:           false,
		RequiredNodeIDs: []string{"node-1"},
		Nodes: []GroupTemplateSyncNode{
			{NodeID: "node-1", NodeName: "alpha", Status: "syncing", Progress: &prog, Error: &errStr},
		},
	}

	proto := ToProto(data)
	if proto.GetId() != "grp-1" || proto.GetStaticMemberCount() != 1 || proto.GetNodeSelector() == nil || proto.GetTemplate() == nil {
		t.Fatalf("ToProto basic fields: %+v", proto)
	}
	if proto.GetScaling().GetTargetPlayersPerServer() != 25 || proto.GetScaling().GetLastScaleEvent() == nil || proto.GetScaling().GetCapacityDrain() == nil {
		t.Fatalf("ToProto scaling: %+v", proto.GetScaling())
	}
	if proto.GetServerConfig().GetMemory() != 2048 || proto.GetServerConfig().GetEnvironment()["ENV"] != "prod" {
		t.Fatalf("ToProto serverConfig: %+v", proto.GetServerConfig())
	}
	if proto.GetTemplateDeploy().GetRollout() == nil || proto.GetTemplateDeploy().GetPendingRollout() == nil || proto.GetTemplateSync() == nil {
		t.Fatalf("ToProto deploy/sync missing")
	}

	if _, ok := asInt32(int32(5)); !ok {
		t.Fatal("asInt32 int32")
	}
	if _, ok := asInt32(int64(5)); !ok {
		t.Fatal("asInt32 int64")
	}
	if _, ok := asInt32(float32(5)); !ok {
		t.Fatal("asInt32 float32")
	}
	if _, ok := asInt32("bad"); ok {
		t.Fatal("asInt32 string should fail")
	}
	if got := asStringSlice([]string{"a"}); len(got) != 1 {
		t.Fatal("asStringSlice []string")
	}
	if got := asStringSlice(123); got != nil {
		t.Fatal("asStringSlice int should be nil")
	}
	if serverConfigToProto(nil) == nil {
		t.Fatal("serverConfigToProto(nil)")
	}
	if resolveStatusForScaling(true) != db.GroupStatusACTIVE || resolveStatusForScaling(false) != db.GroupStatusPAUSED {
		t.Fatal("resolveStatusForScaling mismatch")
	}
	if b := buildInitialTemplateDeploy("t1", 2); !strings.Contains(string(b), `"revision":2`) {
		t.Fatalf("buildInitialTemplateDeploy = %s", string(b))
	}
	if ParseTemplateDeploy([]byte("{}")) != (GroupTemplateDeploy{}) || ParseTemplateDeploy([]byte("bad")) != (GroupTemplateDeploy{}) {
		t.Fatal("ParseTemplateDeploy edge cases failed")
	}
}

func TestScalerMathAdditionalEdgeCases(t *testing.T) {
	tp := 10
	got := ComputeGroupDesiredCount(ScalingConfig{
		MinInstances:           1,
		MaxInstances:           10,
		ScaleUpThreshold:       80,
		ScaleDownThreshold:     20,
		TargetPlayersPerServer: &tp,
	}, 2, 35, 100, 2, nil)
	if got != 4 {
		t.Fatalf("target players desired = %d, want 4", got)
	}

	got = ComputeGroupDesiredCount(ScalingConfig{
		MinInstances:       0,
		MaxInstances:       5,
		MinNonEmpty:        3,
		ScaleUpThreshold:   80,
		ScaleDownThreshold: 20,
	}, 1, 0, 100, 0, nil)
	if got != 3 {
		t.Fatalf("minNonEmpty desired = %d, want 3", got)
	}

	if scaleDownNeedToStop(2, 5, 0) != 0 || scaleDownNeedToStop(5, 2, 1) != 2 {
		t.Fatal("scaleDownNeedToStop mismatch")
	}

	if GetScheduledTarget(nil, 12, 0) != nil {
		t.Fatal("empty schedule should return nil")
	}
	if GetScheduledTarget([]ScalingScheduleEntry{{Time: "invalid", Instances: 2}, {Time: "1:2:3", Instances: 2}, {Time: "ab:cd", Instances: 2}}, 12, 0) != nil {
		t.Fatal("all invalid entries should return nil")
	}
	sched := []ScalingScheduleEntry{
		{Time: "18:00", Instances: 6},
		{Time: "08:00", Instances: -2},
	}
	if got := GetScheduledTarget(sched, 6, 0); got == nil || *got != 6 {
		t.Fatalf("wrap-around before 08:00 should pick 18:00 entry (6), got %v", got)
	}
	if got := GetScheduledTarget(sched, 9, 0); got == nil || *got != 0 {
		t.Fatalf("negative instances should clamp to 0, got %v", got)
	}
	if errBadTime.Error() == "" {
		t.Fatal("expected non-empty parse error")
	}
}

type provStubDB struct {
	tpl    *db.Template
	tplErr error
}

type provStubRow struct{ scan func(...any) error }

func (r provStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type provEmptyRows struct{}

func (provEmptyRows) Close()                                       {}
func (provEmptyRows) Err() error                                   { return nil }
func (provEmptyRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (provEmptyRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (provEmptyRows) Next() bool                                   { return false }
func (provEmptyRows) Scan(...any) error                            { return nil }
func (provEmptyRows) Values() ([]any, error)                       { return nil, nil }
func (provEmptyRows) RawValues() [][]byte                          { return nil }
func (provEmptyRows) Conn() *pgx.Conn                              { return nil }

func (d *provStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (d *provStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return provEmptyRows{}, nil
}

func (d *provStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "GetTemplateByID") {
		return provStubRow{scan: func(dest ...any) error {
			if d.tplErr != nil {
				return d.tplErr
			}
			if d.tpl == nil {
				return pgx.ErrNoRows
			}
			return scanGroupStruct(*d.tpl, dest)
		}}
	}
	return provStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func TestProvisionConfigMergingAndResolve(t *testing.T) {
	mem1, mem2 := int32(1024), int32(4096)
	mp := int32(50)
	disk := int64(20480)
	cores := 2.5
	auto := false
	restart := false
	maxR := int32(5)
	jarURL := "https://example.com/server.jar"
	proxyMode := true

	base := provisionLayer{Version: "1.20.4", Software: "paper", Memory: &mem1}
	overlay := provisionLayer{
		Version: "1.21.4", Software: "purpur", Memory: &mem2, MaxPlayers: &mp,
		Disk: &disk, Cores: &cores, JavaPath: "/opt/java", JvmArgs: []string{"-Xmx4G"},
		ServerArgs: []string{"--nogui"}, Environment: map[string]string{"A": "B"},
		AutoStart: &auto, RestartOnCrash: &restart, MaxRestarts: &maxR,
		CustomJarURL: &jarURL, ProxyMode: &proxyMode,
	}
	merged := mergeLayers(base, overlay)
	if merged.Version != "1.21.4" || merged.Software != "purpur" || *merged.Memory != 4096 || *merged.MaxPlayers != 50 || !*merged.ProxyMode {
		t.Fatalf("mergeLayers mismatch: %+v", merged)
	}

	parsedLayer := parseTemplateDefaultConfig([]byte(`{
		"version":"1.21.1","software":"paper","memory":2048,"maxPlayers":40,"disk":10240,"cores":2,
		"javaPath":"/usr/bin/java","jvmArgs":["-Xms1G"],"serverArgs":["nogui"],
		"environment":{"FOO":"bar"},"autoStart":false,"restartOnCrash":true,"maxRestarts":4,
		"customJarUrl":"https://example.com/custom.jar","proxyMode":true
	}`))
	if parsedLayer.Version != "1.21.1" || *parsedLayer.Memory != 2048 || parsedLayer.Environment["FOO"] != "bar" || !*parsedLayer.ProxyMode {
		t.Fatalf("parseTemplateDefaultConfig mismatch: %+v", parsedLayer)
	}
	if parseTemplateDefaultConfig(nil).Version != "" || parseTemplateDefaultConfig([]byte("bad")).Version != "" {
		t.Fatal("empty/bad template default config should yield zero layer")
	}
	if isGroupScalableSoftware(types.ServerSoftware_SERVER_SOFTWARE_VELOCITY) || isGroupScalableSoftware(types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD) || !isGroupScalableSoftware(types.ServerSoftware_SERVER_SOFTWARE_PAPER) {
		t.Fatal("isGroupScalableSoftware mismatch")
	}

	entry := "paper.jar"
	stub := &provStubDB{
		tpl: &db.Template{
			ID:               "tpl-1",
			Name:             "Paper",
			ServerSoftware:   db.ServerSoftwarePAPER,
			MinecraftVersion: "1.21.4",
			DefaultConfig:    []byte(`{"memory":2048}`),
			DefaultRam:       2048,
			DefaultDisk:      10240,
			DefaultCores:     2.0,
			EntryPointJar:    &entry,
		},
	}
	st := &store.Store{Queries: db.New(stub)}
	svc := &Service{
		q:        st.Queries,
		settings: settings.NewService(st, nil),
	}

	groupCfg, _ := json.Marshal(map[string]any{"maxPlayers": 60, "proxyMode": true})
	res, err := svc.ResolveGroupServerProvision(context.Background(), "tpl-1", "LOBBY", groupCfg)
	if err != nil {
		t.Fatalf("ResolveGroupServerProvision failed: %v", err)
	}
	if res.Software != types.ServerSoftware_SERVER_SOFTWARE_PAPER || res.Memory != 2048 || res.MaxPlayers != 60 || !res.ProxyMode || !res.UsesTemplateEntryPointJar {
		t.Fatalf("unexpected resolved provision: %+v", res)
	}

	stub.tpl.ServerSoftware = db.ServerSoftwareVELOCITY
	if _, err := svc.ResolveGroupServerProvision(context.Background(), "tpl-1", "PROXY", []byte(`{}`)); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("expected velocity rejection, got %v", err)
	}

	stub.tpl = nil
	stub.tplErr = errors.New("missing tpl")
	if _, err := svc.ResolveGroupServerProvision(context.Background(), "tpl-missing", "GAME", []byte(`{}`)); err == nil {
		t.Fatal("expected error for missing template")
	}
}
