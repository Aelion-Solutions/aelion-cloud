import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Daemon {
alias Extern_IdRequest = Extern<"aelion/cloud/v2/types/common.proto", "aelion.cloud.v2.IdRequest">;
alias Extern_ConsoleLine = Extern<"aelion/cloud/v2/types/console.proto", "aelion.cloud.v2.ConsoleLine">;
alias Extern_ConsoleCommand = Extern<"aelion/cloud/v2/types/console.proto", "aelion.cloud.v2.ConsoleCommand">;
alias Extern_ConsoleHistory = Extern<"aelion/cloud/v2/types/console.proto", "aelion.cloud.v2.ConsoleHistory">;
alias Extern_ListFilesRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.ListFilesRequest">;
alias Extern_ReadFileRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.ReadFileRequest">;
alias Extern_WriteFileRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.WriteFileRequest">;
alias Extern_DeleteFileRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.DeleteFileRequest">;
alias Extern_CreateDirectoryRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.CreateDirectoryRequest">;
alias Extern_MoveFileRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.MoveFileRequest">;
alias Extern_CopyFileRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.CopyFileRequest">;
alias Extern_WriteFileChunkRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.WriteFileChunkRequest">;
alias Extern_ReadFileChunkRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.ReadFileChunkRequest">;
alias Extern_CompressFilesRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.CompressFilesRequest">;
alias Extern_ExtractZipRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.ExtractZipRequest">;
alias Extern_UpsertSftpAccountRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.UpsertSftpAccountRequest">;
alias Extern_RevokeSftpAccountRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.RevokeSftpAccountRequest">;
alias Extern_SyncSftpAccountsRequest = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.SyncSftpAccountsRequest">;
alias Extern_SftpLoginEvent = Extern<"aelion/cloud/v2/types/file.proto", "aelion.cloud.v2.SftpLoginEvent">;
alias Extern_NodeHeartbeat = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.NodeHeartbeat">;
alias Extern_DetectedHardware = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.DetectedHardware">;
alias Extern_NodeRemoteConfig = Extern<"aelion/cloud/v2/types/node.proto", "aelion.cloud.v2.NodeRemoteConfig">;
alias Extern_CreateSnapshotRequest = Extern<"aelion/cloud/v2/types/snapshot.proto", "aelion.cloud.v2.CreateSnapshotRequest">;
alias Extern_ListSnapshotsRequest = Extern<"aelion/cloud/v2/types/snapshot.proto", "aelion.cloud.v2.ListSnapshotsRequest">;
alias Extern_RestoreSnapshotRequest = Extern<"aelion/cloud/v2/types/snapshot.proto", "aelion.cloud.v2.RestoreSnapshotRequest">;
alias Extern_DeleteSnapshotRequest = Extern<"aelion/cloud/v2/types/snapshot.proto", "aelion.cloud.v2.DeleteSnapshotRequest">;
alias Extern_SnapshotStatsRequest = Extern<"aelion/cloud/v2/types/snapshot.proto", "aelion.cloud.v2.SnapshotStatsRequest">;
alias Extern_ServerStatusEvent = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerStatusEvent">;
alias Extern_ServerStats = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerStats">;
alias Extern_ServerStartConfig = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerStartConfig">;
alias Extern_ServerSoftware = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerSoftware">;
alias Extern_ServerManagementType = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerManagementType">;
alias Extern_ProvisionProgress = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ProvisionProgress">;
alias Extern_UpdateProxyBackendsRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.UpdateProxyBackendsRequest">;
alias Extern_ReplaceServerJarRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ReplaceServerJarRequest">;
alias Extern_EnsureVelocityForwardingRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.EnsureVelocityForwardingRequest">;
alias Extern_ConfigureBackendProxyModeRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ConfigureBackendProxyModeRequest">;
alias Extern_EnsureAeroConfigRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.EnsureAeroConfigRequest">;
alias Extern_AeroKickPlayerRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.AeroKickPlayerRequest">;
alias Extern_AeroTransferPlayerRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.AeroTransferPlayerRequest">;
alias Extern_AeroListPlayersRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.AeroListPlayersRequest">;
alias Extern_AeroFleetNotifyRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.AeroFleetNotifyRequest">;
alias Extern_AeroBroadcastRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.AeroBroadcastRequest">;
alias Extern_SyncServerModulesRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.SyncServerModulesRequest">;
alias Extern_PutModuleChunkRequest = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.PutModuleChunkRequest">;
alias Extern_ApplyTemplateRequest = Extern<"aelion/cloud/v2/types/template.proto", "aelion.cloud.v2.ApplyTemplateRequest">;
alias Extern_SyncTemplateRequest = Extern<"aelion/cloud/v2/types/template.proto", "aelion.cloud.v2.SyncTemplateRequest">;
alias Extern_CheckTemplateRequest = Extern<"aelion/cloud/v2/types/template.proto", "aelion.cloud.v2.CheckTemplateRequest">;
alias Extern_TemplateSyncProgress = Extern<"aelion/cloud/v2/types/template.proto", "aelion.cloud.v2.TemplateSyncProgress">;
alias Extern_TemplateApplyProgress = Extern<"aelion/cloud/v2/types/template.proto", "aelion.cloud.v2.TemplateApplyProgress">;

/** Events sent from daemon to backend via Session stream. */
model DaemonEvent {
  @field(10)
  correlation_id?: string;
  @field(1)
  @Aelion.oneof("event")
  heartbeat?: Extern_NodeHeartbeat;
  @field(2)
  @Aelion.oneof("event")
  server_status_changed?: Extern_ServerStatusEvent;
  @field(3)
  @Aelion.oneof("event")
  server_stats?: Extern_ServerStats;
  @field(4)
  @Aelion.oneof("event")
  console_output?: Extern_ConsoleLine;
  @field(5)
  @Aelion.oneof("event")
  provision_progress?: Extern_ProvisionProgress;
  @field(6)
  @Aelion.oneof("event")
  template_sync_progress?: Extern_TemplateSyncProgress;
  @field(7)
  @Aelion.oneof("event")
  template_apply_progress?: Extern_TemplateApplyProgress;
  @field(8)
  @Aelion.oneof("event")
  hardware_update?: Extern_DetectedHardware;
  @field(9)
  @Aelion.oneof("event")
  control_response?: ControlResponse;
  @field(11)
  @Aelion.oneof("event")
  console_output_batch?: Extern_ConsoleHistory;
  @field(12)
  @Aelion.oneof("event")
  sftp_login?: Extern_SftpLoginEvent;
}

/** Commands sent from backend to daemon via Session stream. */
model ControlEvent {
  @field(10)
  correlation_id?: string;
  @field(1)
  @Aelion.oneof("event")
  console_command?: Extern_ConsoleCommand;
  @field(2)
  @Aelion.oneof("event")
  auth_revoked?: AuthRevoked;
  @field(3)
  @Aelion.oneof("event")
  ping?: Ping;
  @field(4)
  @Aelion.oneof("event")
  start_server?: Extern_ServerStartConfig;
  @field(5)
  @Aelion.oneof("event")
  stop_server?: ServerIdRequest;
  @field(6)
  @Aelion.oneof("event")
  restart_server?: ServerIdRequest;
  @field(7)
  @Aelion.oneof("event")
  kill_server?: ServerIdRequest;
  @field(8)
  @Aelion.oneof("event")
  delete_server?: ServerIdRequest;
  @field(9)
  @Aelion.oneof("event")
  provision_server?: ProvisionServerRequest;
  @field(11)
  @Aelion.oneof("event")
  cleanup_orphans?: CleanupOrphanServersRequest;
  @field(12)
  @Aelion.oneof("event")
  list_files?: Extern_ListFilesRequest;
  @field(13)
  @Aelion.oneof("event")
  read_file?: Extern_ReadFileRequest;
  @field(14)
  @Aelion.oneof("event")
  write_file?: Extern_WriteFileRequest;
  @field(15)
  @Aelion.oneof("event")
  delete_file?: Extern_DeleteFileRequest;
  @field(16)
  @Aelion.oneof("event")
  create_directory?: Extern_CreateDirectoryRequest;
  @field(17)
  @Aelion.oneof("event")
  move_file?: Extern_MoveFileRequest;
  @field(18)
  @Aelion.oneof("event")
  copy_file?: Extern_CopyFileRequest;
  @field(19)
  @Aelion.oneof("event")
  create_snapshot?: Extern_CreateSnapshotRequest;
  @field(20)
  @Aelion.oneof("event")
  list_snapshots?: Extern_ListSnapshotsRequest;
  @field(21)
  @Aelion.oneof("event")
  restore_snapshot?: Extern_RestoreSnapshotRequest;
  @field(22)
  @Aelion.oneof("event")
  delete_snapshot?: Extern_DeleteSnapshotRequest;
  @field(23)
  @Aelion.oneof("event")
  snapshot_stats?: Extern_SnapshotStatsRequest;
  @field(24)
  @Aelion.oneof("event")
  sync_template?: Extern_SyncTemplateRequest;
  @field(25)
  @Aelion.oneof("event")
  check_template?: Extern_CheckTemplateRequest;
  @field(26)
  @Aelion.oneof("event")
  delete_template?: Extern_IdRequest;
  @field(27)
  @Aelion.oneof("event")
  apply_template?: Extern_ApplyTemplateRequest;
  @field(28)
  @Aelion.oneof("event")
  run_health_check?: RunHealthCheckRequest;
  @field(29)
  @Aelion.oneof("event")
  update_config?: Extern_NodeRemoteConfig;
  @field(30)
  @Aelion.oneof("event")
  list_templates?: Protobuf.WellKnown.Empty;
  @field(31)
  @Aelion.oneof("event")
  update_proxy_backends?: Extern_UpdateProxyBackendsRequest;
  @field(32)
  @Aelion.oneof("event")
  replace_server_jar?: Extern_ReplaceServerJarRequest;
  @field(33)
  @Aelion.oneof("event")
  ensure_velocity_forwarding?: Extern_EnsureVelocityForwardingRequest;
  @field(34)
  @Aelion.oneof("event")
  configure_backend_proxy_mode?: Extern_ConfigureBackendProxyModeRequest;
  @field(35)
  @Aelion.oneof("event")
  ensure_aero_config?: Extern_EnsureAeroConfigRequest;
  @field(36)
  @Aelion.oneof("event")
  aero_kick_player?: Extern_AeroKickPlayerRequest;
  @field(37)
  @Aelion.oneof("event")
  aero_transfer_player?: Extern_AeroTransferPlayerRequest;
  @field(38)
  @Aelion.oneof("event")
  aero_list_players?: Extern_AeroListPlayersRequest;
  @field(39)
  @Aelion.oneof("event")
  aero_fleet_notify?: Extern_AeroFleetNotifyRequest;
  @field(40)
  @Aelion.oneof("event")
  write_file_chunk?: Extern_WriteFileChunkRequest;
  @field(41)
  @Aelion.oneof("event")
  read_file_chunk?: Extern_ReadFileChunkRequest;
  @field(42)
  @Aelion.oneof("event")
  compress_files?: Extern_CompressFilesRequest;
  @field(43)
  @Aelion.oneof("event")
  extract_zip?: Extern_ExtractZipRequest;
  @field(44)
  @Aelion.oneof("event")
  upsert_sftp_account?: Extern_UpsertSftpAccountRequest;
  @field(45)
  @Aelion.oneof("event")
  revoke_sftp_account?: Extern_RevokeSftpAccountRequest;
  @field(46)
  @Aelion.oneof("event")
  sync_sftp_accounts?: Extern_SyncSftpAccountsRequest;
  @field(47)
  @Aelion.oneof("event")
  trigger_daemon_update?: TriggerDaemonUpdateRequest;
  @field(48)
  @Aelion.oneof("event")
  scan_server_plugins?: ServerIdRequest;
  @field(49)
  @Aelion.oneof("event")
  aero_broadcast?: Extern_AeroBroadcastRequest;
  @field(50)
  @Aelion.oneof("event")
  sync_server_modules?: Extern_SyncServerModulesRequest;
  @field(51)
  @Aelion.oneof("event")
  put_module_chunk?: Extern_PutModuleChunkRequest;
}

/** Response from daemon for correlated control commands. */
model ControlResponse {
  @field(1)
  correlation_id: string;
  @field(2)
  success: boolean;
  @field(3)
  "error"?: string;
  @field(4)
  payload_json?: bytes;
}

model AuthRevoked {
  @field(1)
  reason: string;
}

model Ping {
  @field(1)
  timestamp: int64;
}

model RotateDaemonKeysRequest {
  @field(1)
  new_public_key: string;
}

model RotateDaemonKeysResponse {
  @field(1)
  backend_public_key: string;
  /** ISO 8601 timestamp for the next scheduled key rotation. */
  @field(2)
  key_rotation_due_at: string;
}

model ServerIdRequest {
  @field(1)
  server_id: string;
}

model ProvisionServerRequest {
  @field(1)
  server_id: string;
  @field(2)
  name: string;
  @field(3)
  software: Extern_ServerSoftware;
  @field(4)
  version: string;
  @field(5)
  memory: int32;
  @field(6)
  port: int32;
  @field(7)
  template_id?: string;
  @field(8)
  environment: Protobuf.Map<string, string>;
  @field(9)
  max_players?: int32;
  @field(10)
  management_type: Extern_ServerManagementType;
  @field(11)
  custom_jar_url?: string;
  @field(12)
  auto_start: boolean;
  @field(13)
  java_path: string;
  @field(14)
  jvm_args: string[];
  @field(15)
  server_args: string[];
  @field(16)
  restart_on_crash: boolean;
  @field(17)
  max_restarts: int32;
  /** When true, WriteInitialConfig sets online-mode=false for game servers. */
  @field(18)
  proxy_mode: boolean;
  /** Velocity modern forwarding secret to write into paper-global.yml before first start. */
  @field(19)
  forwarding_secret?: string;
  /** Legacy BungeeCord forwarding (spigot.yml bungeecord=true) instead of Velocity secret. */
  @field(20)
  legacy_bungee: boolean;
  /** Group display name for template variable substitution. Empty for standalone. */
  @field(21)
  group_name?: string;
}

model CleanupOrphanServersRequest {
  @field(1)
  dry_run: boolean;
  @field(2)
  active_server_ids: string[];
}

model CleanupOrphanServersFailedRemoval {
  @field(1)
  server_id: string;
  @field(2)
  "error": string;
}

model CleanupOrphanServersResponse {
  @field(1)
  found_server_ids: string[];
  @field(2)
  removed_server_ids: string[];
  @field(3)
  failed: CleanupOrphanServersFailedRemoval[];
}

model HealthStatusResponse {
  @field(1)
  healthy: boolean;
  @field(2)
  checks: Protobuf.Map<string, string>;
}

model RunHealthCheckRequest {
  @field(1)
  deep?: boolean;
}

model TriggerDaemonUpdateRequest {
  @field(1)
  channel?: string;
  @field(2)
  target_version?: string;
  @field(3)
  dry_run: boolean;
}

@Protobuf.service
interface DaemonService {
  /** Long-lived bidirectional session for heartbeats, telemetry, and push commands. */
  @stream(StreamMode.Duplex)
  op Session(...DaemonEvent): ControlEvent;

  /** Key rotation (unary; all other daemon commands use ControlEvent on Session). */
  op RotateDaemonKeys(...RotateDaemonKeysRequest): RotateDaemonKeysResponse;
}
}
