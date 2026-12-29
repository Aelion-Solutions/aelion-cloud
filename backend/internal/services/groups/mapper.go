package groups

import (
	"encoding/json"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func parseScalingJSON(raw []byte) ScalingConfig {
	var partial map[string]any
	if json.Unmarshal(raw, &partial) != nil {
		return ScalingConfig{MinInstances: 0, MaxInstances: 1, CooldownPeriod: 60}
	}
	var scaling ScalingConfig
	_ = json.Unmarshal(raw, &scaling)
	if scaling.MinInstances == 0 && scaling.MaxInstances == 0 {
		scaling.MinInstances = 0
		scaling.MaxInstances = 1
	}
	if scaling.CooldownPeriod == 0 {
		scaling.CooldownPeriod = 60
	}
	if scaling.EvaluationPeriod == 0 {
		scaling.EvaluationPeriod = 60
	}
	if scaling.ScaleUpThreshold == 0 {
		scaling.ScaleUpThreshold = 75
	}
	if scaling.ScaleDownThreshold == 0 {
		scaling.ScaleDownThreshold = 25
	}
	if scaling.ScaleUpIncrement == 0 {
		scaling.ScaleUpIncrement = 1
	}
	if scaling.ScaleDownIncrement == 0 {
		scaling.ScaleDownIncrement = 1
	}
	if scaling.ScalingMetric == "" {
		scaling.ScalingMetric = normalizeScalingMetricWire(partial["scalingMetric"])
	}
	return scaling
}

func parseServerConfigJSON(raw []byte) ServerConfig {
	var cfg ServerConfig
	if json.Unmarshal(raw, &cfg) != nil {
		return ServerConfig{"memory": 1024, "maxPlayers": 20}
	}
	return cfg
}

func parseNodeSelectorJSON(raw []byte) *NodeSelector {
	if len(raw) == 0 {
		return nil
	}
	var sel NodeSelector
	if json.Unmarshal(raw, &sel) != nil {
		return nil
	}
	return &sel
}

func mapGroupRow(
	row db.GetServerGroupByIDRow,
	servers []db.ListGroupServerSummariesRow,
) Data {
	return mapGroupFields(
		row.ID, row.Name, row.Description, row.Type, row.TemplateID,
		row.TemplateDeploy, row.Scaling, row.ServerConfig, row.NodeSelector,
		row.PlayerDistribution, row.StaticTemplatePolicy, row.Status,
		row.CreatedAt, row.UpdatedAt,
		row.TemplateRowID, row.TemplateName, row.TemplateRevision, row.TemplateFileCount,
		servers,
	)
}

func mapListGroupRow(row db.ListServerGroupsRow, servers []db.ListGroupServerSummariesRow) Data {
	return mapGroupFields(
		row.ID, row.Name, row.Description, row.Type, row.TemplateID,
		row.TemplateDeploy, row.Scaling, row.ServerConfig, row.NodeSelector,
		row.PlayerDistribution, row.StaticTemplatePolicy, row.Status,
		row.CreatedAt, row.UpdatedAt,
		row.TemplateRowID, row.TemplateName, row.TemplateRevision, row.TemplateFileCount,
		servers,
	)
}

func mapGroupFields(
	id, name string,
	description *string,
	serverType db.ServerType,
	templateID string,
	templateDeploy, scaling, serverConfig, nodeSelector []byte,
	playerDistribution db.PlayerDistributionStrategy,
	staticPolicy db.StaticTemplatePolicy,
	status db.GroupStatus,
	createdAt, updatedAt time.Time,
	templateRowID, templateName *string,
	templateRevision, templateFileCount *int32,
	servers []db.ListGroupServerSummariesRow,
) Data {
	scalingCfg := parseScalingJSON(scaling)
	deploy := ParseTemplateDeploy(templateDeploy)
	serverIDs := make([]string, 0, len(servers))
	staticCount := 0
	for _, s := range servers {
		serverIDs = append(serverIDs, s.ID)
		if s.ManagementType == db.ServerManagementTypeSTANDALONE {
			staticCount++
		}
	}
	mode := "static"
	if scalingCfg.Enabled {
		mode = "autoscaled"
	}
	var template *TemplateRef
	var drift *GroupTemplateDrift
	tplRevision := 0
	tplFileCount := 0
	if templateRowID != nil && templateName != nil {
		if templateRevision != nil {
			tplRevision = int(*templateRevision)
		}
		if templateFileCount != nil {
			tplFileCount = int(*templateFileCount)
		}
		template = &TemplateRef{
			ID: *templateRowID, Name: *templateName,
			Revision: tplRevision, FileCount: tplFileCount,
		}
		d := ComputeTemplateDrift(templateID, tplRevision, tplFileCount, deploy, servers)
		drift = &d
	}
	return Data{
		ID:             id,
		Name:           name,
		Description:    description,
		Type:           mappers.ServerTypeToJSON(mappers.ServerTypeFromDb(string(serverType))),
		TemplateID:     templateID,
		Template:       template,
		TemplateDeploy: &deploy,
		TemplateDrift:  drift,
		Scaling:        scalingCfg,
		ServerConfig:   parseServerConfigJSON(serverConfig),
		NodeSelector:   parseNodeSelectorJSON(nodeSelector),
		PlayerDistribution: mappers.PlayerDistributionStrategyToJSON(
			mappers.PlayerDistributionStrategyFromDb(string(playerDistribution)),
		),
		Status:            mappers.GroupStatusToJSON(mappers.GroupStatusFromDb(string(status))),
		Servers:           serverIDs,
		Mode:              mode,
		StaticMemberCount: staticCount,
		StaticTemplatePolicy: mappers.StaticTemplatePolicyToJSON(
			mappers.StaticTemplatePolicyFromDb(string(staticPolicy)),
		),
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
}

// ToProto maps REST group data to the panel event proto shape.
func ToProto(g Data) *types.ServerGroup {
	out := &types.ServerGroup{
		Id:                   g.ID,
		Name:                 g.Name,
		Type:                 mappers.ServerTypeFromJSON(g.Type),
		TemplateId:           g.TemplateID,
		Status:               mappers.GroupStatusFromJSON(g.Status),
		Servers:              g.Servers,
		CreatedAt:            timestamppb.New(g.CreatedAt),
		UpdatedAt:            timestamppb.New(g.UpdatedAt),
		PlayerDistribution:   mappers.PlayerDistributionStrategyFromJSON(g.PlayerDistribution),
		StaticTemplatePolicy: mappers.StaticTemplatePolicyFromJSON(g.StaticTemplatePolicy),
		GroupMode:            mappers.GroupModeFromJSON(g.Mode),
		Scaling:              scalingToProto(g.Scaling),
		ServerConfig:         serverConfigToProto(g.ServerConfig),
	}
	if g.Description != nil {
		out.Description = g.Description
	}
	if g.StaticMemberCount > 0 {
		n := int32(g.StaticMemberCount)
		out.StaticMemberCount = &n
	}
	if g.NodeSelector != nil {
		out.NodeSelector = &types.NodeSelector{
			Tags:           g.NodeSelector.Tags,
			ExcludeNodes:   g.NodeSelector.ExcludeNodes,
			PreferredNodes: g.NodeSelector.PreferredNodes,
		}
	}
	if g.Template != nil {
		tpl := &types.GroupTemplateSummary{
			Name: g.Template.Name,
		}
		if g.Template.ID != "" {
			id := g.Template.ID
			tpl.Id = &id
		}
		rev := int32(g.Template.Revision)
		tpl.Revision = &rev
		fc := int32(g.Template.FileCount)
		tpl.FileCount = &fc
		out.Template = tpl
	}
	if g.TemplateDeploy != nil {
		out.TemplateDeploy = templateDeployToProto(g.TemplateDeploy)
	}
	if g.TemplateDrift != nil {
		out.TemplateDrift = templateDriftToProto(g.TemplateDrift)
	}
	if g.TemplateSync != nil {
		out.TemplateSync = templateSyncToProto(g.TemplateSync)
	}
	return out
}

func scalingToProto(s ScalingConfig) *types.GroupScaling {
	out := &types.GroupScaling{
		Enabled:            s.Enabled,
		MinInstances:       int32(s.MinInstances),
		MaxInstances:       int32(s.MaxInstances),
		MinNonEmpty:        int32(s.MinNonEmpty),
		ScalingMetric:      mappers.ScalingMetricFromJSON(s.ScalingMetric),
		ScaleUpThreshold:   float64(s.ScaleUpThreshold),
		ScaleDownThreshold: float64(s.ScaleDownThreshold),
		EvaluationPeriod:   int32(s.EvaluationPeriod),
		CooldownPeriod:     int32(s.CooldownPeriod),
		ScaleUpIncrement:   int32(s.ScaleUpIncrement),
		ScaleDownIncrement: int32(s.ScaleDownIncrement),
	}
	if s.TargetPlayersPerServer != nil {
		v := int32(*s.TargetPlayersPerServer)
		out.TargetPlayersPerServer = &v
	}
	if s.LastScaleEvent != nil {
		out.LastScaleEvent = scaleEventToProto(s.LastScaleEvent)
	}
	out.HealCircuitOpen = s.HealCircuitOpen
	if s.CapacityDrain != nil && s.CapacityDrain.StartedAt != "" {
		drain := &types.GroupCapacityDrain{}
		if t, err := time.Parse(time.RFC3339, s.CapacityDrain.StartedAt); err == nil {
			drain.StartedAt = timestamppb.New(t)
		}
		drain.KickMessage = s.CapacityDrain.KickMessage
		out.CapacityDrain = drain
	}
	return out
}

func scaleEventToProto(e *GroupScaleEvent) *types.GroupScaleEvent {
	out := &types.GroupScaleEvent{
		Action:  mappers.GroupScaleActionFromJSON(e.Action),
		Message: e.Message,
	}
	if e.Utilization != nil {
		out.Utilization = e.Utilization
	}
	if e.CurrentInstances != nil {
		v := int32(*e.CurrentInstances)
		out.CurrentInstances = &v
	}
	if e.DesiredInstances != nil {
		v := int32(*e.DesiredInstances)
		out.DesiredInstances = &v
	}
	if t, err := time.Parse(time.RFC3339, e.At); err == nil {
		out.Timestamp = timestamppb.New(t)
	}
	return out
}

func serverConfigToProto(cfg ServerConfig) *types.GroupServerConfig {
	out := &types.GroupServerConfig{
		Environment: map[string]string{},
	}
	if cfg == nil {
		return out
	}
	if v, ok := asInt32(cfg["memory"]); ok {
		out.Memory = v
	}
	if v, ok := asInt32(cfg["maxPlayers"]); ok {
		out.MaxPlayers = v
	}
	if s, ok := cfg["javaPath"].(string); ok && s != "" {
		out.JavaPath = &s
	}
	out.JvmArgs = asStringSlice(cfg["jvmArgs"])
	out.ServerArgs = asStringSlice(cfg["serverArgs"])
	if env, ok := cfg["environment"].(map[string]any); ok {
		for k, raw := range env {
			if s, ok := raw.(string); ok {
				out.Environment[k] = s
			}
		}
	}
	if b, ok := cfg["autoStart"].(bool); ok {
		out.AutoStart = b
	}
	if b, ok := cfg["restartOnCrash"].(bool); ok {
		out.RestartOnCrash = b
	}
	if v, ok := asInt32(cfg["maxRestarts"]); ok {
		out.MaxRestarts = v
	}
	return out
}

func templateDeployToProto(d *GroupTemplateDeploy) *types.GroupTemplateDeploy {
	out := &types.GroupTemplateDeploy{
		TemplateId: d.TemplateID,
		Revision:   int32(d.Revision),
	}
	if d.Rollout != nil {
		out.Rollout = &types.GroupTemplateDeployRollout{
			Mode:             mappers.TemplateRolloutModeFromJSON(d.Rollout.Mode),
			TargetTemplateId: d.Rollout.TargetTemplateID,
			TargetRevision:   int32(d.Rollout.TargetRevision),
		}
		if t, err := time.Parse(time.RFC3339, d.Rollout.StartedAt); err == nil {
			out.Rollout.StartedAt = timestamppb.New(t)
		}
	}
	if d.PendingRollout != nil {
		out.PendingRollout = &types.GroupTemplatePendingRollout{
			Mode:             mappers.TemplateRolloutModeFromJSON(d.PendingRollout.Mode),
			TargetTemplateId: d.PendingRollout.TargetTemplateID,
			TargetRevision:   int32(d.PendingRollout.TargetRevision),
		}
		if t, err := time.Parse(time.RFC3339, d.PendingRollout.RequestedAt); err == nil {
			out.PendingRollout.RequestedAt = timestamppb.New(t)
		}
	}
	return out
}

func templateDriftToProto(d *GroupTemplateDrift) *types.GroupTemplateDrift {
	out := &types.GroupTemplateDrift{
		Detected:           d.Detected,
		CurrentTemplateId:  d.CurrentTemplateID,
		CurrentRevision:    int32(d.CurrentRevision),
		DeployedTemplateId: d.DeployedTemplateID,
		DeployedRevision:   int32(d.DeployedRevision),
		StaleServerCount:   int32(d.StaleServerCount),
		RolloutActive:      d.RolloutActive,
		TemplateFileCount:  int32(d.TemplateFileCount),
		TemplateEmpty:      d.TemplateEmpty,
	}
	if d.Reason != "" {
		reason := mappers.GroupTemplateDriftReasonFromJSON(d.Reason)
		out.Reason = &reason
	}
	if d.RolloutMode != "" {
		mode := mappers.TemplateRolloutModeFromJSON(d.RolloutMode)
		out.RolloutMode = &mode
	}
	return out
}

func templateSyncToProto(s *GroupTemplateSync) *types.GroupTemplateSync {
	nodes := make([]*types.GroupTemplateSyncNode, 0, len(s.Nodes))
	for _, n := range s.Nodes {
		node := &types.GroupTemplateSyncNode{
			NodeId:   n.NodeID,
			NodeName: n.NodeName,
			Status:   n.Status,
			Error:    n.Error,
		}
		if n.Progress != nil {
			p := int32(*n.Progress)
			node.Progress = &p
		}
		nodes = append(nodes, node)
	}
	return &types.GroupTemplateSync{
		Ready:           s.Ready,
		RequiredNodeIds: s.RequiredNodeIDs,
		Nodes:           nodes,
	}
}

func asInt32(v any) (int32, bool) {
	switch n := v.(type) {
	case int:
		return int32(n), true
	case int32:
		return n, true
	case int64:
		return int32(n), true
	case float64:
		return int32(n), true
	case float32:
		return int32(n), true
	default:
		return 0, false
	}
}

func asStringSlice(v any) []string {
	switch s := v.(type) {
	case []string:
		return s
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str, ok := item.(string); ok {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func applyScalingDefaults(scaling ScalingConfig) ScalingConfig {
	out := scaling
	if out.ScalingMetric == "" {
		out.ScalingMetric = "utilization"
	}
	if out.ScaleUpThreshold == 0 {
		out.ScaleUpThreshold = 75
	}
	if out.ScaleDownThreshold == 0 {
		out.ScaleDownThreshold = 25
	}
	if out.EvaluationPeriod == 0 {
		out.EvaluationPeriod = 60
	}
	if out.CooldownPeriod == 0 {
		out.CooldownPeriod = 60
	}
	if out.ScaleUpIncrement == 0 {
		out.ScaleUpIncrement = 1
	}
	if out.ScaleDownIncrement == 0 {
		out.ScaleDownIncrement = 1
	}
	return out
}

func resolveStatusForScaling(enabled bool) db.GroupStatus {
	if enabled {
		return db.GroupStatusACTIVE
	}
	return db.GroupStatusPAUSED
}

func marshalScaling(sc ScalingConfig) []byte {
	b, _ := json.Marshal(sc)
	return b
}

func marshalServerConfig(cfg ServerConfig) []byte {
	b, _ := json.Marshal(cfg)
	return b
}

func marshalNodeSelector(sel *NodeSelector) []byte {
	if sel == nil {
		return nil
	}
	b, _ := json.Marshal(sel)
	return b
}
