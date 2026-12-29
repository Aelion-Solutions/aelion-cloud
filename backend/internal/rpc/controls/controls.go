// Package controls holds typed ControlEvent builders (ports
// backend/rpc/node-controls.ts). Builders receive the correlation id from
// the session registry's Request wrapper.
package controls

import (
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/emptypb"

	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// Builder produces a correlated ControlEvent (ports ControlEventBuilder).
type Builder func(correlationID string) *services.ControlEvent

// --- Server lifecycle ---

func serverID(cid, controlCase, id string) *services.ControlEvent {
	ev := &services.ControlEvent{CorrelationId: &cid}
	req := &services.ServerIdRequest{ServerId: id}
	switch controlCase {
	case "stopServer":
		ev.Event = &services.ControlEvent_StopServer{StopServer: req}
	case "restartServer":
		ev.Event = &services.ControlEvent_RestartServer{RestartServer: req}
	case "killServer":
		ev.Event = &services.ControlEvent_KillServer{KillServer: req}
	case "deleteServer":
		ev.Event = &services.ControlEvent_DeleteServer{DeleteServer: req}
	}
	return ev
}

func StopServer(id string) Builder {
	return func(cid string) *services.ControlEvent { return serverID(cid, "stopServer", id) }
}

func RestartServer(id string) Builder {
	return func(cid string) *services.ControlEvent { return serverID(cid, "restartServer", id) }
}

func KillServer(id string) Builder {
	return func(cid string) *services.ControlEvent { return serverID(cid, "killServer", id) }
}

func DeleteServer(id string) Builder {
	return func(cid string) *services.ControlEvent { return serverID(cid, "deleteServer", id) }
}

func StartServerFromConfig(cfg *types.ServerStartConfig) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_StartServer{StartServer: cfg}}
	}
}

func ProvisionServerFromRequest(req *services.ProvisionServerRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ProvisionServer{ProvisionServer: req}}
	}
}

func CleanupOrphans(activeServerIDs []string, dryRun bool) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_CleanupOrphans{
			CleanupOrphans: &services.CleanupOrphanServersRequest{DryRun: dryRun, ActiveServerIds: activeServerIDs},
		}}
	}
}

// --- Files ---

func ListFiles(req *types.ListFilesRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ListFiles{ListFiles: req}}
	}
}

func ReadFile(req *types.ReadFileRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ReadFile{ReadFile: req}}
	}
}

func WriteFile(req *types.WriteFileRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_WriteFile{WriteFile: req}}
	}
}

func DeleteFile(req *types.DeleteFileRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_DeleteFile{DeleteFile: req}}
	}
}

func CreateDirectory(req *types.CreateDirectoryRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_CreateDirectory{CreateDirectory: req}}
	}
}

func MoveFile(req *types.MoveFileRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_MoveFile{MoveFile: req}}
	}
}

func CopyFile(req *types.CopyFileRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_CopyFile{CopyFile: req}}
	}
}

func WriteFileChunk(req *types.WriteFileChunkRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_WriteFileChunk{WriteFileChunk: req}}
	}
}

func ReadFileChunk(req *types.ReadFileChunkRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ReadFileChunk{ReadFileChunk: req}}
	}
}

func CompressFiles(req *types.CompressFilesRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_CompressFiles{CompressFiles: req}}
	}
}

func ExtractZip(req *types.ExtractZipRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ExtractZip{ExtractZip: req}}
	}
}

func UpsertSftpAccount(req *types.UpsertSftpAccountRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_UpsertSftpAccount{UpsertSftpAccount: req}}
	}
}

func RevokeSftpAccount(req *types.RevokeSftpAccountRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_RevokeSftpAccount{RevokeSftpAccount: req}}
	}
}

func SyncSftpAccounts(req *types.SyncSftpAccountsRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_SyncSftpAccounts{SyncSftpAccounts: req}}
	}
}

// --- Snapshots ---

func CreateSnapshot(req *types.CreateSnapshotRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_CreateSnapshot{CreateSnapshot: req}}
	}
}

func ListSnapshots(req *types.ListSnapshotsRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ListSnapshots{ListSnapshots: req}}
	}
}

func RestoreSnapshot(req *types.RestoreSnapshotRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_RestoreSnapshot{RestoreSnapshot: req}}
	}
}

func DeleteSnapshot(req *types.DeleteSnapshotRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_DeleteSnapshot{DeleteSnapshot: req}}
	}
}

func SnapshotStats(req *types.SnapshotStatsRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_SnapshotStats{SnapshotStats: req}}
	}
}

// --- Templates ---

func SyncTemplate(req *types.SyncTemplateRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_SyncTemplate{SyncTemplate: req}}
	}
}

func CheckTemplate(req *types.CheckTemplateRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_CheckTemplate{CheckTemplate: req}}
	}
}

func ListTemplates() Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ListTemplates{ListTemplates: &emptypb.Empty{}}}
	}
}

func DeleteTemplate(templateID string) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_DeleteTemplate{DeleteTemplate: &types.IdRequest{Id: templateID}}}
	}
}

func ApplyTemplate(req *types.ApplyTemplateRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ApplyTemplate{ApplyTemplate: req}}
	}
}

// --- Node control ---

func RunHealthCheck(deep bool) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_RunHealthCheck{
			RunHealthCheck: &services.RunHealthCheckRequest{Deep: &deep},
		}}
	}
}

func UpdateConfig(cfg *types.NodeRemoteConfig) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_UpdateConfig{UpdateConfig: cfg}}
	}
}

// NodeRemoteConfigFromJSON builds a NodeRemoteConfig from an arbitrary JSON
// object (ports create(NodeRemoteConfigSchema, config) from a plain record).
func NodeRemoteConfigFromJSON(raw []byte) (*types.NodeRemoteConfig, error) {
	cfg := &types.NodeRemoteConfig{}
	opts := protojson.UnmarshalOptions{DiscardUnknown: true}
	if err := opts.Unmarshal(raw, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// AuthRevoked is uncorrelated (ports controlAuthRevoked).
func AuthRevoked(reason string) *services.ControlEvent {
	return &services.ControlEvent{Event: &services.ControlEvent_AuthRevoked{AuthRevoked: &services.AuthRevoked{Reason: reason}}}
}

// --- Console / proxy / Aero ---

func ConsoleCommand(cmd *types.ConsoleCommand) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ConsoleCommand{ConsoleCommand: cmd}}
	}
}

// ConsoleCommandFromPayload ports controlConsoleCommandFromPayload.
func ConsoleCommandFromPayload(serverID, command, userID string) Builder {
	cmd := &types.ConsoleCommand{ServerId: serverID, Command: command}
	if userID != "" {
		cmd.UserId = &userID
	}
	return ConsoleCommand(cmd)
}

func UpdateProxyBackends(req *types.UpdateProxyBackendsRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_UpdateProxyBackends{UpdateProxyBackends: req}}
	}
}

func ReplaceServerJar(req *types.ReplaceServerJarRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ReplaceServerJar{ReplaceServerJar: req}}
	}
}

func EnsureVelocityForwarding(serverID string) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_EnsureVelocityForwarding{
			EnsureVelocityForwarding: &types.EnsureVelocityForwardingRequest{ServerId: serverID},
		}}
	}
}

func ConfigureBackendProxyMode(req *types.ConfigureBackendProxyModeRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ConfigureBackendProxyMode{ConfigureBackendProxyMode: req}}
	}
}

func EnsureAeroConfig(req *types.EnsureAeroConfigRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_EnsureAeroConfig{EnsureAeroConfig: req}}
	}
}

func AeroKickPlayer(req *types.AeroKickPlayerRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_AeroKickPlayer{AeroKickPlayer: req}}
	}
}

func AeroTransferPlayer(req *types.AeroTransferPlayerRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_AeroTransferPlayer{AeroTransferPlayer: req}}
	}
}

func AeroListPlayers(serverID string) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_AeroListPlayers{
			AeroListPlayers: &types.AeroListPlayersRequest{ServerId: serverID},
		}}
	}
}

func AeroFleetNotify(req *types.AeroFleetNotifyRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_AeroFleetNotify{AeroFleetNotify: req}}
	}
}

func AeroBroadcast(req *types.AeroBroadcastRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_AeroBroadcast{AeroBroadcast: req}}
	}
}

func TriggerDaemonUpdate(req *services.TriggerDaemonUpdateRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_TriggerDaemonUpdate{TriggerDaemonUpdate: req}}
	}
}

func ScanServerPlugins(serverID string) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_ScanServerPlugins{
			ScanServerPlugins: &services.ServerIdRequest{ServerId: serverID},
		}}
	}
}

func SyncServerModules(req *types.SyncServerModulesRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_SyncServerModules{SyncServerModules: req}}
	}
}

func PutModuleChunk(req *types.PutModuleChunkRequest) Builder {
	return func(cid string) *services.ControlEvent {
		return &services.ControlEvent{CorrelationId: &cid, Event: &services.ControlEvent_PutModuleChunk{PutModuleChunk: req}}
	}
}
