package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ResourceSettings mirrors NodeResourceSettings from nodes/types.ts.
type ResourceSettings struct {
	Memory                 *float64 `json:"memory"`
	Disk                   *float64 `json:"disk"`
	Cpu                    *float64 `json:"cpu"`
	CpuCores               *float64 `json:"cpuCores"`
	CpuWarningThreshold    *float64 `json:"cpuWarningThreshold"`
	MemoryWarningThreshold *float64 `json:"memoryWarningThreshold"`
	DiskWarningThreshold   *float64 `json:"diskWarningThreshold"`
}

// CreateNodeInput mirrors CreateNodeInput from nodes/types.ts.
type CreateNodeInput struct {
	Name      string           `json:"name"`
	Hostname  string           `json:"hostname"`
	Resources ResourceSettings `json:"resources"`
	Location  *string          `json:"location"`
	Tags      []string         `json:"tags"`
}

// validateResources ports nodes/validators.ts validateResources.
func validateResources(res *ResourceSettings) *common.ServiceError {
	// totalCpuCores is owned by daemon hardware telemetry - not set via panel API.
	if res.CpuCores != nil || res.Cpu != nil {
		return common.Err("CPU core count is detected from the node daemon and cannot be set manually", "INVALID_RESOURCES")
	}
	if res.Memory != nil && *res.Memory < 0 {
		return common.Err("Resources cannot be negative", "INVALID_RESOURCES")
	}
	if res.Disk != nil && *res.Disk < 0 {
		return common.Err("Resources cannot be negative", "INVALID_RESOURCES")
	}
	for _, threshold := range []*float64{res.CpuWarningThreshold, res.MemoryWarningThreshold, res.DiskWarningThreshold} {
		if threshold != nil && *threshold < 0 {
			return common.Err("Warning thresholds cannot be negative", "INVALID_RESOURCES")
		}
	}
	return nil
}

// FindAll ports crud.findAll.
func (s *Service) FindAll(ctx context.Context) ([]RestNode, *common.ServiceError) {
	nodes, err := s.q.ListNodes(ctx)
	if err != nil {
		s.log.Error("findAll error", "error", err)
		return nil, common.Err("Failed to fetch nodes", "FETCH_ERROR")
	}

	// Bulk-load satellite rows (Prisma include equivalent).
	resourcesByNode := map[string]db.NodeResource{}
	if rows, err := s.q.ListNodeResources(ctx); err == nil {
		for _, row := range rows {
			resourcesByNode[row.NodeID] = row
		}
	} else {
		s.log.Error("findAll error", "error", err)
		return nil, common.Err("Failed to fetch nodes", "FETCH_ERROR")
	}
	securityByNode := map[string]db.NodeSecurity{}
	if rows, err := s.q.ListNodeSecurity(ctx); err == nil {
		for _, row := range rows {
			securityByNode[row.NodeID] = row
		}
	} else {
		s.log.Error("findAll error", "error", err)
		return nil, common.Err("Failed to fetch nodes", "FETCH_ERROR")
	}
	hardwareByNode := map[string]db.NodeHardware{}
	if rows, err := s.q.ListNodeHardware(ctx); err == nil {
		for _, row := range rows {
			hardwareByNode[row.NodeID] = row
		}
	} else {
		s.log.Error("findAll error", "error", err)
		return nil, common.Err("Failed to fetch nodes", "FETCH_ERROR")
	}
	configByNode := map[string]db.NodeConfig{}
	if rows, err := s.q.ListNodeConfigs(ctx); err == nil {
		for _, row := range rows {
			configByNode[row.NodeID] = row
		}
	} else {
		s.log.Error("findAll error", "error", err)
		return nil, common.Err("Failed to fetch nodes", "FETCH_ERROR")
	}

	connections := s.manager.Connections()
	out := make([]RestNode, 0, len(nodes))
	for _, node := range nodes {
		bundle := &Bundle{Node: node}
		if row, ok := resourcesByNode[node.ID]; ok {
			bundle.Resources = &row
		}
		if row, ok := securityByNode[node.ID]; ok {
			bundle.Security = &row
		}
		if row, ok := hardwareByNode[node.ID]; ok {
			bundle.Hardware = &row
		}
		if row, ok := configByNode[node.ID]; ok {
			bundle.Config = &row
		}
		connection := connections[node.ID]
		out = append(out, MapNodeToResponse(bundle, connection != nil, connection))
	}
	return out, nil
}

// FindByID ports crud.findById (with the negative-allocation self-heal).
func (s *Service) FindByID(ctx context.Context, id string) (*RestNode, *common.ServiceError) {
	bundle, err := s.loadBundle(ctx, s.q, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("findById error", "error", err)
		return nil, common.Err("Failed to fetch node", "FETCH_ERROR")
	}

	if res := bundle.Resources; res != nil &&
		(res.AllocatedCpuCores < 0 || res.AllocatedMemoryMb < 0 || res.AllocatedDiskMb < 0) {
		if err := s.manager.SyncAllocatedResourcesFromServers(ctx, id, ""); err != nil {
			s.log.Error("findById error", "error", err)
			return nil, common.Err("Failed to fetch node", "FETCH_ERROR")
		}
		refreshed, err := s.loadBundle(ctx, s.q, id)
		if err == nil {
			bundle = refreshed
		}
	}

	connection := s.manager.GetConnection(id)
	mapped := MapNodeToResponse(bundle, connection != nil, connection)
	return &mapped, nil
}

// ConnectionsStatus ports crud.getConnectionsStatus.
func (s *Service) ConnectionsStatus() (*ConnectionsStatusResponse, *common.ServiceError) {
	connections := s.manager.Connections()
	ids := make([]string, 0, len(connections))
	entries := make([]ConnectionStatusEntry, 0, len(connections))
	for nodeID, conn := range connections {
		ids = append(ids, nodeID)
		entries = append(entries, ConnectionStatusEntry{
			NodeID:        nodeID,
			LastHeartbeat: common.ISO(conn.LastHeartbeat),
		})
	}
	return &ConnectionsStatusResponse{
		ConnectedNodeIDs: ids,
		Connections:      entries,
		TotalConnected:   len(connections),
	}, nil
}

// Create ports crud.create.
func (s *Service) Create(ctx context.Context, input CreateNodeInput) (*RestNode, *common.ServiceError) {
	if r := common.ValidateName(input.Name, "Name"); !r.Valid {
		return nil, common.Err(r.Error, "INVALID_NAME")
	}
	if r := common.ValidateHostname(input.Hostname); !r.Valid {
		return nil, common.Err(r.Error, "INVALID_HOSTNAME")
	}
	if svcErr := validateResources(&input.Resources); svcErr != nil {
		return nil, svcErr
	}

	if _, err := s.q.FindNodeIDByName(ctx, input.Name); err == nil {
		return nil, common.Err("Node name already exists", "CONFLICT")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}

	tags := input.Tags
	if tags == nil {
		tags = []string{}
	}
	tagsJSON, _ := json.Marshal(tags)

	memory := 0.0
	if input.Resources.Memory != nil {
		memory = *input.Resources.Memory
	}
	disk := 0.0
	if input.Resources.Disk != nil {
		disk = *input.Resources.Disk
	}
	cpuThreshold := int32(80)
	if input.Resources.CpuWarningThreshold != nil && *input.Resources.CpuWarningThreshold != 0 {
		cpuThreshold = int32(*input.Resources.CpuWarningThreshold)
	}
	memThreshold := int32(85)
	if input.Resources.MemoryWarningThreshold != nil && *input.Resources.MemoryWarningThreshold != 0 {
		memThreshold = int32(*input.Resources.MemoryWarningThreshold)
	}
	diskThreshold := int32(90)
	if input.Resources.DiskWarningThreshold != nil && *input.Resources.DiskWarningThreshold != 0 {
		diskThreshold = int32(*input.Resources.DiskWarningThreshold)
	}

	nodeID := store.NewID()
	tx, err := s.st.Pool.Begin(ctx)
	if err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if _, err := qtx.CreateNode(ctx, db.CreateNodeParams{
		ID:       nodeID,
		Name:     input.Name,
		Hostname: input.Hostname,
		Location: input.Location,
		Tags:     tagsJSON,
	}); err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}
	if err := qtx.CreateNodeResources(ctx, db.CreateNodeResourcesParams{
		ID:                     store.NewID(),
		NodeID:                 nodeID,
		TotalCpuCores:          0,
		TotalMemoryMb:          int32(memory),
		TotalDiskMb:            int64(disk),
		CpuWarningThreshold:    cpuThreshold,
		MemoryWarningThreshold: memThreshold,
		DiskWarningThreshold:   diskThreshold,
	}); err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}
	if err := qtx.CreateNodeSecurity(ctx, db.CreateNodeSecurityParams{ID: store.NewID(), NodeID: nodeID}); err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}
	if err := qtx.CreateNodeConfig(ctx, db.CreateNodeConfigParams{ID: store.NewID(), NodeID: nodeID}); err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}

	bundle, err := s.loadBundle(ctx, qtx, nodeID)
	if err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}
	if err := tx.Commit(ctx); err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create node", "CREATE_ERROR")
	}

	mapped := MapNodeToResponse(bundle, false, nil)
	return &mapped, nil
}

func inputString(input map[string]any, key string) (string, bool) {
	v, ok := input[key]
	if !ok {
		return "", false
	}
	str, isStr := v.(string)
	return str, isStr
}

func inputFloat(input map[string]any, key string) (float64, bool) {
	v, ok := input[key]
	if !ok {
		return 0, false
	}
	n, isNum := v.(float64)
	return n, isNum
}

func inputBool(input map[string]any, key string) (bool, bool) {
	v, ok := input[key]
	if !ok {
		return false, false
	}
	b, isBool := v.(bool)
	return b, isBool
}

func parseNodeStatusUpdate(v any) *db.PersistedNodeStatus {
	str, ok := v.(string)
	if !ok {
		return nil
	}
	var statusEnum db.PersistedNodeStatus
	switch str {
	case "maintenance":
		statusEnum = db.PersistedNodeStatusMAINTENANCE
	case "error":
		statusEnum = db.PersistedNodeStatusERROR
	default:
		return nil
	}
	return &statusEnum
}

func applyNodeRowUpdates(existing db.Node, input map[string]any) (db.Node, bool) {
	nodeRow := existing
	changed := false
	if name, ok := inputString(input, "name"); ok && name != "" {
		nodeRow.Name = name
		changed = true
	}
	if hostname, ok := inputString(input, "hostname"); ok && hostname != "" {
		nodeRow.Hostname = hostname
		changed = true
	}
	if v, ok := input["location"]; ok {
		if str, isStr := v.(string); isStr {
			nodeRow.Location = &str
		} else {
			nodeRow.Location = nil
		}
		changed = true
	}
	if v, ok := input["tags"]; ok {
		if arr, isArr := v.([]any); isArr {
			raw, _ := json.Marshal(arr)
			nodeRow.Tags = raw
			changed = true
		}
	}
	if v, ok := input["status"]; ok {
		nodeRow.Status = parseNodeStatusUpdate(v)
		changed = true
		if nodeRow.Status != nil && *nodeRow.Status == db.PersistedNodeStatusMAINTENANCE {
			nodeRow.IsDraining = true
			if existing.DrainStartedAt == nil {
				now := time.Now()
				nodeRow.DrainStartedAt = &now
			}
		}
	}
	if v, ok := input["drainReason"]; ok {
		if str, isStr := v.(string); isStr {
			nodeRow.DrainReason = &str
		} else {
			nodeRow.DrainReason = nil
		}
		changed = true
	}
	if isDraining, ok := inputBool(input, "isDraining"); ok {
		nodeRow.IsDraining = isDraining
		changed = true
		if isDraining && existing.DrainStartedAt == nil {
			now := time.Now()
			nodeRow.DrainStartedAt = &now
		}
		if !isDraining {
			nodeRow.DrainStartedAt = nil
			if _, has := input["drainReason"]; !has {
				nodeRow.DrainReason = nil
			}
		}
	}
	return nodeRow, changed
}

func applyNodeResourceSettings(resRow *db.NodeResource, resInput *ResourceSettings) bool {
	if resInput == nil {
		return false
	}
	changed := false
	if resInput.Memory != nil && *resInput.Memory != 0 {
		resRow.TotalMemoryMb = int32(*resInput.Memory)
		changed = true
	}
	if resInput.Disk != nil && *resInput.Disk != 0 {
		resRow.TotalDiskMb = int64(*resInput.Disk)
		changed = true
	}
	if resInput.CpuWarningThreshold != nil && *resInput.CpuWarningThreshold != 0 {
		resRow.CpuWarningThreshold = int32(*resInput.CpuWarningThreshold)
		changed = true
	}
	if resInput.MemoryWarningThreshold != nil && *resInput.MemoryWarningThreshold != 0 {
		resRow.MemoryWarningThreshold = int32(*resInput.MemoryWarningThreshold)
		changed = true
	}
	if resInput.DiskWarningThreshold != nil && *resInput.DiskWarningThreshold != 0 {
		resRow.DiskWarningThreshold = int32(*resInput.DiskWarningThreshold)
		changed = true
	}
	return changed
}

func applyNodeResourceUpdates(existingResources *db.NodeResource, resInput *ResourceSettings, input map[string]any) (db.NodeResource, bool) {
	var resRow db.NodeResource
	if existingResources != nil {
		resRow = *existingResources
	}
	changed := applyNodeResourceSettings(&resRow, resInput)
	if n, ok := inputFloat(input, "maxAllocatableRam"); ok {
		v := int32(n)
		resRow.MaxAllocatableMemoryMb = &v
		changed = true
	}
	if n, ok := inputFloat(input, "maxAllocatableDisk"); ok {
		v := int64(n)
		resRow.MaxAllocatableDiskMb = &v
		changed = true
	}
	if n, ok := inputFloat(input, "maxAllocatableCores"); ok {
		v := n
		resRow.MaxAllocatableCpuCores = &v
		changed = true
	}
	if n, ok := inputFloat(input, "reservedRam"); ok {
		resRow.ReservedMemoryMb = int32(n)
		changed = true
	}
	if n, ok := inputFloat(input, "reservedDisk"); ok {
		resRow.ReservedDiskMb = int64(n)
		changed = true
	}
	if n, ok := inputFloat(input, "reservedCores"); ok {
		resRow.ReservedCpuCores = n
		changed = true
	}
	if b, ok := inputBool(input, "allowCpuOverallocation"); ok {
		resRow.AllowCpuOverallocation = b
		changed = true
	}
	if b, ok := inputBool(input, "allowMemoryOverallocation"); ok {
		resRow.AllowMemoryOverallocation = b
		changed = true
	}
	if n, ok := inputFloat(input, "portRangeStart"); ok {
		resRow.PortRangeStart = int32(n)
		changed = true
	}
	if n, ok := inputFloat(input, "portRangeEnd"); ok {
		resRow.PortRangeEnd = int32(n)
		changed = true
	}
	if v, ok := input["reservedPorts"]; ok {
		if arr, isArr := v.([]any); isArr {
			raw, _ := json.Marshal(arr)
			resRow.ReservedPorts = raw
			changed = true
		}
	}
	return resRow, changed
}

func parseResourceSettingsInput(input map[string]any) *ResourceSettings {
	raw, ok := input["resources"]
	if !ok {
		return nil
	}
	buf, _ := json.Marshal(raw)
	parsed := &ResourceSettings{}
	if err := json.Unmarshal(buf, parsed); err != nil {
		return nil
	}
	return parsed
}

func (s *Service) persistNodeUpdateTx(ctx context.Context, id string, nodeRow db.Node, nodeChanged bool, resRow db.NodeResource, resChanged bool) (*Bundle, *common.ServiceError) {
	tx, err := s.st.Pool.Begin(ctx)
	if err != nil {
		s.log.Error("update error", "error", err)
		return nil, common.Err("Failed to update node", "UPDATE_ERROR")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if nodeChanged {
		if err := qtx.UpdateNodeRow(ctx, db.UpdateNodeRowParams{
			ID:             id,
			Name:           nodeRow.Name,
			Hostname:       nodeRow.Hostname,
			Location:       nodeRow.Location,
			Tags:           nodeRow.Tags,
			Status:         nodeRow.Status,
			IsDraining:     nodeRow.IsDraining,
			DrainStartedAt: nodeRow.DrainStartedAt,
			DrainReason:    nodeRow.DrainReason,
		}); err != nil {
			s.log.Error("update error", "error", err)
			return nil, common.Err("Failed to update node", "UPDATE_ERROR")
		}
	}
	if resChanged {
		if err := qtx.UpdateNodeResourcesRow(ctx, db.UpdateNodeResourcesRowParams{
			NodeID:                    id,
			TotalMemoryMb:             resRow.TotalMemoryMb,
			TotalDiskMb:               resRow.TotalDiskMb,
			CpuWarningThreshold:       resRow.CpuWarningThreshold,
			MemoryWarningThreshold:    resRow.MemoryWarningThreshold,
			DiskWarningThreshold:      resRow.DiskWarningThreshold,
			MaxAllocatableCpuCores:    resRow.MaxAllocatableCpuCores,
			MaxAllocatableMemoryMb:    resRow.MaxAllocatableMemoryMb,
			MaxAllocatableDiskMb:      resRow.MaxAllocatableDiskMb,
			ReservedCpuCores:          resRow.ReservedCpuCores,
			ReservedMemoryMb:          resRow.ReservedMemoryMb,
			ReservedDiskMb:            resRow.ReservedDiskMb,
			AllowCpuOverallocation:    resRow.AllowCpuOverallocation,
			AllowMemoryOverallocation: resRow.AllowMemoryOverallocation,
			PortRangeStart:            resRow.PortRangeStart,
			PortRangeEnd:              resRow.PortRangeEnd,
			ReservedPorts:             resRow.ReservedPorts,
		}); err != nil {
			s.log.Error("update error", "error", err)
			return nil, common.Err("Failed to update node", "UPDATE_ERROR")
		}
	}
	bundle, err := s.loadBundle(ctx, qtx, id)
	if err != nil {
		s.log.Error("update error", "error", err)
		return nil, common.Err("Node not found after update", "UPDATE_ERROR")
	}
	if err := tx.Commit(ctx); err != nil {
		s.log.Error("update error", "error", err)
		return nil, common.Err("Failed to update node", "UPDATE_ERROR")
	}
	return bundle, nil
}

// Update ports crud.update. The input is the raw JSON body (presence semantics
// mirror the TS `!== undefined` checks).
func (s *Service) Update(ctx context.Context, id string, input map[string]any) (*RestNode, *common.ServiceError) {
	if name, ok := inputString(input, "name"); ok {
		if r := common.ValidateName(name, "Name"); !r.Valid {
			return nil, common.Err(r.Error, "INVALID_NAME")
		}
	}
	if hostname, ok := inputString(input, "hostname"); ok {
		if r := common.ValidateHostname(hostname); !r.Valid {
			return nil, common.Err(r.Error, "INVALID_HOSTNAME")
		}
	}

	existing, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("update error", "error", err)
		return nil, common.Err("Failed to update node", "UPDATE_ERROR")
	}
	var existingResources *db.NodeResource
	if res, err := s.q.GetNodeResourcesByNodeID(ctx, id); err == nil {
		existingResources = &res
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("update error", "error", err)
		return nil, common.Err("Failed to update node", "UPDATE_ERROR")
	}

	if name, ok := inputString(input, "name"); ok && name != "" && name != existing.Name {
		if _, err := s.q.FindNodeNameConflict(ctx, db.FindNodeNameConflictParams{Name: name, ID: id}); err == nil {
			return nil, common.Err("Node name already exists", "CONFLICT")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Error("update error", "error", err)
			return nil, common.Err("Failed to update node", "UPDATE_ERROR")
		}
	}

	resInput := parseResourceSettingsInput(input)
	if resInput != nil {
		if svcErr := validateResources(resInput); svcErr != nil {
			return nil, svcErr
		}
	}

	nodeRow, nodeChanged := applyNodeRowUpdates(existing, input)
	resRow, resChanged := applyNodeResourceUpdates(existingResources, resInput, input)

	if existingResources != nil && resRow.PortRangeStart != 0 && resRow.PortRangeEnd != 0 && resRow.PortRangeStart > resRow.PortRangeEnd {
		return nil, common.Err("Port range start must be less than or equal to end", "INVALID_PORT_RANGE")
	}
	if !nodeChanged && !resChanged {
		return nil, common.Err("No updates provided", "NO_UPDATES")
	}

	bundle, svcErr := s.persistNodeUpdateTx(ctx, id, nodeRow, nodeChanged, resRow, resChanged && existingResources != nil)
	if svcErr != nil {
		return nil, svcErr
	}

	connection := s.manager.GetConnection(id)
	mapped := MapNodeToResponse(bundle, connection != nil, connection)
	s.events.OnNodeUpdated(ctx, id)
	return &mapped, nil
}

// Delete ports crud.deleteNode.
func (s *Service) Delete(ctx context.Context, id string) *common.ServiceError {
	if _, err := s.q.GetNodeByID(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("delete error", "error", err)
		return common.Err("Failed to delete node", "DELETE_ERROR")
	}

	serverCount, err := s.q.CountServersOnNode(ctx, id)
	if err != nil {
		s.log.Error("delete error", "error", err)
		return common.Err("Failed to delete node", "DELETE_ERROR")
	}
	if serverCount > 0 {
		return common.Err("Cannot delete node with active servers. Move or delete servers first.", "NODE_IN_USE")
	}

	// Cascade deletes handle related tables (resources, security, hardware, config).
	if err := s.q.DeleteNode(ctx, id); err != nil {
		s.log.Error("delete error", "error", err)
		return common.Err("Failed to delete node", "DELETE_ERROR")
	}
	if s.manager != nil {
		s.manager.RevokeConnection(id, "Node deleted")
	}
	return nil
}

// drainResult shapes the NodeDrainResult REST payload.
func drainResult(node db.Node) DrainResult {
	return DrainResult{
		ID:             node.ID,
		Name:           node.Name,
		Status:         persistedStatusToJSON(node.Status),
		IsDraining:     node.IsDraining,
		DrainStartedAt: isoOrNil(node.DrainStartedAt),
		DrainReason:    valueOrNil(node.DrainReason),
	}
}

// StartDrain ports crud.startDrain.
func (s *Service) StartDrain(ctx context.Context, id, reason string) (*DrainResult, *common.ServiceError) {
	existing, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("startDrain error", "error", err)
		return nil, common.Err("Failed to enable node draining", "UPDATE_ERROR")
	}

	drainStartedAt := existing.DrainStartedAt
	if drainStartedAt == nil {
		now := time.Now()
		drainStartedAt = &now
	}
	drainReason := existing.DrainReason
	if reason != "" {
		drainReason = &reason
	}
	maintenance := db.PersistedNodeStatusMAINTENANCE
	updated, err := s.q.UpdateNodeDrain(ctx, db.UpdateNodeDrainParams{
		ID:             id,
		Status:         &maintenance,
		IsDraining:     true,
		DrainStartedAt: drainStartedAt,
		DrainReason:    drainReason,
	})
	if err != nil {
		s.log.Error("startDrain error", "error", err)
		return nil, common.Err("Failed to enable node draining", "UPDATE_ERROR")
	}
	result := drainResult(updated)
	s.events.OnNodeUpdated(ctx, id)
	return &result, nil
}

// StopDrain ports crud.stopDrain.
func (s *Service) StopDrain(ctx context.Context, id string) (*DrainResult, *common.ServiceError) {
	existing, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("stopDrain error", "error", err)
		return nil, common.Err("Failed to disable node draining", "UPDATE_ERROR")
	}

	s.cancelActiveDrain(id)

	nextStatus := existing.Status
	if nextStatus != nil && *nextStatus == db.PersistedNodeStatusMAINTENANCE {
		nextStatus = nil
	}
	updated, err := s.q.UpdateNodeDrain(ctx, db.UpdateNodeDrainParams{
		ID:             id,
		Status:         nextStatus,
		IsDraining:     false,
		DrainStartedAt: nil,
		DrainReason:    nil,
	})
	if err != nil {
		s.log.Error("stopDrain error", "error", err)
		return nil, common.Err("Failed to disable node draining", "UPDATE_ERROR")
	}
	result := drainResult(updated)
	s.events.OnNodeUpdated(ctx, id)
	return &result, nil
}
