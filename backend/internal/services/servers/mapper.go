// Package servers ports backend/services/servers/*: the REST mapper,
// server-level access control, resource validation and the CRUD/members
// service used by internal/httpapi/routes/servers.go.
//
// Scope note (phase 3a): lifecycle actions, provisioning, snapshots,
// topology, Aero and groups CRUD are out of scope - see Provisioner and the
// TODO(debt) markers below.
package servers

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// GroupRef is the minimal group projection embedded in GET /:id responses
// (ports the Prisma `include: { group: { select: { id, name } } }`).
type GroupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Response mirrors mapServerToResponse's REST wire shape exactly.
type Response struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	GroupID            *string           `json:"groupId"`
	Group              *GroupRef         `json:"group,omitempty"`
	NodeID             string            `json:"nodeId"`
	Type               string            `json:"type"`
	Software           string            `json:"software"`
	Version            string            `json:"version"`
	CustomJarURL       *string           `json:"customJarUrl"`
	ProxyMode          bool              `json:"proxyMode"`
	Status             string            `json:"status"`
	LastError          *string           `json:"lastError"`
	LiveStatus         string            `json:"liveStatus"`
	ManagementType     string            `json:"managementType"`
	Port               int32             `json:"port"`
	Memory             int32             `json:"memory"`
	Disk               *int64            `json:"disk"`
	Cores              *float64          `json:"cores"`
	MaxPlayers         int32             `json:"maxPlayers"`
	CurrentPlayers     int32             `json:"currentPlayers"`
	TemplateID         *string           `json:"templateId"`
	TemplateRevision   *int32            `json:"templateRevision"`
	AeroEnabled        bool              `json:"aeroEnabled"`
	AeroControlPort    int32             `json:"aeroControlPort,omitempty"`
	JavaPath           *string           `json:"javaPath"`
	JvmArgs            []string          `json:"jvmArgs"`
	ServerArgs         []string          `json:"serverArgs"`
	Environment        map[string]string `json:"environment"`
	AutoStart          bool              `json:"autoStart"`
	AutoStartOnBoot    bool              `json:"autoStartOnBoot"`
	RestartOnCrash     bool              `json:"restartOnCrash"`
	MaxRestarts        int32             `json:"maxRestarts"`
	StartedAt          *string           `json:"startedAt"`
	StoppedAt          *string           `json:"stoppedAt"`
	LastBootDurationMs *int32            `json:"lastBootDurationMs"`
	// LiveStats is always null in phase 3a (server-stats-cache is RPC/session
	// scope, ported alongside daemon Events in a later sub-phase).
	LiveStats any    `json:"liveStats"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// ComputeLiveStatus ports getServerRuntimeContext + computeServerLiveStatus
// for a single server, given a live nodes.Manager snapshot.
func ComputeLiveStatus(server db.Server, manager *nodes.Manager) types.ServerStatus {
	runtime := RuntimeFor(BuildRuntimeMap(manager), server.NodeID)
	return livestatus.Compute(livestatus.Input{
		ServerID:           server.ID,
		NodeID:             server.NodeID,
		DesiredStatus:      string(server.Status),
		NodeConnected:      runtime.NodeConnected,
		RunningServerIDs:   runtime.RunningServerIDs,
		HeartbeatCount:     runtime.HeartbeatCount,
		NodeReconnectAgeMs: runtime.NodeReconnectAgeMs,
	})
}

// ToResponse ports mapServerToResponse.
func ToResponse(server db.Server, group *GroupRef, runtime livestatus.Runtime) Response {
	liveStatusEnum := livestatus.Compute(livestatus.Input{
		ServerID:           server.ID,
		NodeID:             server.NodeID,
		DesiredStatus:      string(server.Status),
		NodeConnected:      runtime.NodeConnected,
		RunningServerIDs:   runtime.RunningServerIDs,
		HeartbeatCount:     runtime.HeartbeatCount,
		NodeReconnectAgeMs: runtime.NodeReconnectAgeMs,
	})

	// Keep DB "provisioning" in liveStatus - proto STARTING would otherwise
	// mislabel it "Starting".
	liveStatus := mappers.ServerStatusToJSON(liveStatusEnum)
	if server.Status == db.ServerStatusPROVISIONING {
		liveStatus = "provisioning"
	}

	softwareEnum := mappers.ServerSoftwareFromDb(string(server.Software))

	var disk *int64
	if server.Disk != nil && *server.Disk != 0 {
		disk = server.Disk
	}

	return Response{
		ID:                 server.ID,
		Name:               server.Name,
		GroupID:            server.GroupID,
		Group:              group,
		NodeID:             server.NodeID,
		Type:               mappers.ServerTypeToJSON(serverguards.InferProvisionedServerType(softwareEnum)),
		Software:           mappers.ServerSoftwareToJSON(softwareEnum),
		Version:            server.Version,
		CustomJarURL:       server.CustomJarUrl,
		ProxyMode:          server.ProxyMode,
		Status:             mappers.ServerStatusToJSON(mappers.ServerStatusFromDb(string(server.Status))),
		LastError:          server.LastError,
		LiveStatus:         liveStatus,
		ManagementType:     mappers.ServerManagementTypeToJSON(mappers.ServerManagementTypeFromDb(string(server.ManagementType))),
		Port:               server.Port,
		Memory:             server.Memory,
		Disk:               disk,
		Cores:              server.Cores,
		MaxPlayers:         server.MaxPlayers,
		CurrentPlayers:     server.CurrentPlayers,
		TemplateID:         server.TemplateID,
		TemplateRevision:   server.TemplateRevision,
		AeroEnabled:        server.AeroEnabled,
		AeroControlPort:    server.AeroControlPort,
		JavaPath:           server.JavaPath,
		JvmArgs:            common.StringsFromJSON(server.JvmArgs),
		ServerArgs:         common.StringsFromJSON(server.ServerArgs),
		Environment:        common.StringMapFromJSON(server.Environment),
		AutoStart:          server.AutoStart,
		AutoStartOnBoot:    server.AutoStartOnBoot,
		RestartOnCrash:     server.RestartOnCrash,
		MaxRestarts:        server.MaxRestarts,
		StartedAt:          common.ISOPtr(server.StartedAt),
		StoppedAt:          common.ISOPtr(server.StoppedAt),
		LastBootDurationMs: server.LastBootDurationMs,
		LiveStats:          nil,
		CreatedAt:          common.ISO(server.CreatedAt),
		UpdatedAt:          common.ISO(server.UpdatedAt),
	}
}

// ToProto builds a *types.Server for panel-event payloads (serverCreated/
// serverUpdated - ports publish.ts's publishServerCreated/publishServerUpdated
// field set, but reads from the DB row directly since the Go Publisher
// interface only carries a server ID, not the pre-mapped REST snapshot TS
// had in hand at the call site).
func ToProto(server db.Server) *types.Server {
	softwareEnum := mappers.ServerSoftwareFromDb(string(server.Software))

	var disk *int32
	if server.Disk != nil {
		d := int32(*server.Disk)
		disk = &d
	}

	var createdAt, updatedAt, startedAt, stoppedAt *timestamppb.Timestamp
	if !server.CreatedAt.IsZero() {
		createdAt = timestamppb.New(server.CreatedAt)
	}
	if !server.UpdatedAt.IsZero() {
		updatedAt = timestamppb.New(server.UpdatedAt)
	}
	if server.StartedAt != nil {
		startedAt = timestamppb.New(*server.StartedAt)
	}
	if server.StoppedAt != nil {
		stoppedAt = timestamppb.New(*server.StoppedAt)
	}

	return &types.Server{
		Id:             server.ID,
		Name:           server.Name,
		GroupId:        server.GroupID,
		NodeId:         server.NodeID,
		Type:           serverguards.InferProvisionedServerType(softwareEnum),
		Software:       softwareEnum,
		Version:        server.Version,
		ProxyMode:      server.ProxyMode,
		Status:         mappers.ServerStatusFromDb(string(server.Status)),
		ManagementType: mappers.ServerManagementTypeFromDb(string(server.ManagementType)),
		Port:           server.Port,
		Memory:         server.Memory,
		Disk:           disk,
		Cores:          server.Cores,
		MaxPlayers:     server.MaxPlayers,
		CurrentPlayers: server.CurrentPlayers,
		TemplateId:     server.TemplateID,
		JavaPath:       server.JavaPath,
		JvmArgs:        common.StringsFromJSON(server.JvmArgs),
		ServerArgs:     common.StringsFromJSON(server.ServerArgs),
		Environment:    common.StringMapFromJSON(server.Environment),
		AutoStart:      server.AutoStart,
		RestartOnCrash: server.RestartOnCrash,
		MaxRestarts:    server.MaxRestarts,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
		StartedAt:      startedAt,
		StoppedAt:      stoppedAt,
	}
}

// ServerFromWithGroupRow strips the joined group_name column off
// GetServerByIDWithGroupRow, returning the plain db.Server (ports the
// Prisma `server` object embedded alongside `include: { group }`).
func ServerFromWithGroupRow(row db.GetServerByIDWithGroupRow) db.Server {
	return db.Server{
		ID:                              row.ID,
		Name:                            row.Name,
		GroupID:                         row.GroupID,
		NodeID:                          row.NodeID,
		Software:                        row.Software,
		Version:                         row.Version,
		CustomJarUrl:                    row.CustomJarUrl,
		ProxyMode:                       row.ProxyMode,
		AeroEnabled:                     row.AeroEnabled,
		AeroTokenHash:                   row.AeroTokenHash,
		AeroTokenPrefix:                 row.AeroTokenPrefix,
		AeroPanelToken:                  row.AeroPanelToken,
		AeroControlToken:                row.AeroControlToken,
		AeroControlPort:                 row.AeroControlPort,
		AeroConfigHash:                  row.AeroConfigHash,
		Status:                          row.Status,
		LastError:                       row.LastError,
		ManagementType:                  row.ManagementType,
		Port:                            row.Port,
		Memory:                          row.Memory,
		Disk:                            row.Disk,
		Cores:                           row.Cores,
		MaxPlayers:                      row.MaxPlayers,
		CurrentPlayers:                  row.CurrentPlayers,
		OwnerID:                         row.OwnerID,
		TemplateID:                      row.TemplateID,
		TemplateRevision:                row.TemplateRevision,
		JavaPath:                        row.JavaPath,
		JvmArgs:                         row.JvmArgs,
		ServerArgs:                      row.ServerArgs,
		Environment:                     row.Environment,
		AutoStart:                       row.AutoStart,
		AutoStartOnBoot:                 row.AutoStartOnBoot,
		RestartOnCrash:                  row.RestartOnCrash,
		MaxRestarts:                     row.MaxRestarts,
		SnapshotScheduleEnabled:         row.SnapshotScheduleEnabled,
		SnapshotScheduleIntervalMinutes: row.SnapshotScheduleIntervalMinutes,
		SnapshotScheduleIncludeWorlds:   row.SnapshotScheduleIncludeWorlds,
		SnapshotScheduleIncludeLogs:     row.SnapshotScheduleIncludeLogs,
		SnapshotScheduleIncludeCache:    row.SnapshotScheduleIncludeCache,
		SnapshotScheduleLastRunAt:       row.SnapshotScheduleLastRunAt,
		SnapshotOffsiteEnabled:          row.SnapshotOffsiteEnabled,
		SnapshotOffsiteTarget:           row.SnapshotOffsiteTarget,
		SnapshotOffsiteConfig:           row.SnapshotOffsiteConfig,
		StartedAt:                       row.StartedAt,
		StoppedAt:                       row.StoppedAt,
		LastBootDurationMs:              row.LastBootDurationMs,
		CreatedAt:                       row.CreatedAt,
		UpdatedAt:                       row.UpdatedAt,
	}
}

// BuildRuntimeMap ports buildNodeRuntimeMap: a snapshot of every connected
// node's runtime context, keyed by node id.
func BuildRuntimeMap(manager *nodes.Manager) livestatus.RuntimeMap {
	m := livestatus.RuntimeMap{}
	for _, nodeID := range manager.ConnectedNodeIDs() {
		conn := manager.GetConnection(nodeID)
		if conn == nil {
			continue
		}
		var runningIDs, startingIDs []string
		if conn.LastHeartbeatData != nil {
			runningIDs = conn.LastHeartbeatData.RunningServers
			startingIDs = conn.LastHeartbeatData.StartingServers
		}
		var reconnectAge int64
		if !conn.ConnectedAt.IsZero() {
			reconnectAge = time.Since(conn.ConnectedAt).Milliseconds()
		}
		m[nodeID] = livestatus.Runtime{
			NodeConnected:      true,
			RunningServerIDs:   runningIDs,
			StartingServerIDs:  startingIDs,
			HeartbeatCount:     conn.HeartbeatCount,
			NodeReconnectAgeMs: reconnectAge,
		}
	}
	return m
}
