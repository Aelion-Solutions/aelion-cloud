import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Template {

alias Extern_ServerSoftware = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerSoftware">;
alias Extern_ServerType = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerType">;

enum TemplateCategory {
  @Aelion.rest("custom")
  @Aelion.db("CUSTOM")
  TEMPLATE_CATEGORY_UNSPECIFIED: 0,
  @Aelion.rest("lobby")
  @Aelion.db("LOBBY")
  TEMPLATE_CATEGORY_LOBBY: 1,
  @Aelion.rest("game")
  @Aelion.db("GAME")
  TEMPLATE_CATEGORY_GAME: 2,
  @Aelion.rest("survival")
  @Aelion.db("SURVIVAL")
  TEMPLATE_CATEGORY_SURVIVAL: 3,
  @Aelion.rest("creative")
  @Aelion.db("CREATIVE")
  TEMPLATE_CATEGORY_CREATIVE: 4,
  @Aelion.rest("proxy")
  @Aelion.db("PROXY")
  TEMPLATE_CATEGORY_PROXY: 5,
  @Aelion.rest("custom")
  @Aelion.db("CUSTOM")
  TEMPLATE_CATEGORY_CUSTOM: 6,
}
enum TemplateSyncState {
  @Aelion.rest("pending")
  @Aelion.db("PENDING")
  TEMPLATE_SYNC_STATE_UNSPECIFIED: 0,
  @Aelion.rest("pending")
  @Aelion.db("PENDING")
  TEMPLATE_SYNC_STATE_PENDING: 1,
  @Aelion.rest("syncing")
  @Aelion.db("SYNCING")
  TEMPLATE_SYNC_STATE_SYNCING: 2,
  @Aelion.rest("synced")
  @Aelion.db("SYNCED")
  TEMPLATE_SYNC_STATE_SYNCED: 3,
  @Aelion.rest("error")
  @Aelion.db("ERROR")
  TEMPLATE_SYNC_STATE_ERROR: 4,
  @Aelion.rest("outdated")
  @Aelion.db("OUTDATED")
  TEMPLATE_SYNC_STATE_OUTDATED: 5,
}
enum TemplateApplyStage {
  TEMPLATE_APPLY_STAGE_UNSPECIFIED: 0,
  TEMPLATE_APPLY_STAGE_PREPARING: 1,
  TEMPLATE_APPLY_STAGE_STOPPING_SERVER: 2,
  TEMPLATE_APPLY_STAGE_CREATING_SNAPSHOT: 3,
  TEMPLATE_APPLY_STAGE_APPLYING_FILES: 4,
  TEMPLATE_APPLY_STAGE_RESTARTING_SERVER: 5,
  TEMPLATE_APPLY_STAGE_COMPLETE: 6,
  TEMPLATE_APPLY_STAGE_FAILED: 7,
}
model TemplateFile {
  @field(1)
  path: string;
  @field(2)
  size: int64;
  @field(3)
  checksum: string;
  @field(4)
  uploaded_at?: string;
  @field(5)
  mime_type?: string;
  @field(6)
  is_directory?: boolean;
}
model TemplateManifest {
  @field(1)
  template_id: string;
  @field(2)
  template_name: string;
  @field(3)
  version: string;
  @field(4)
  files: TemplateFile[];
  @field(5)
  total_size: int64;
  @field(6)
  checksum: string;
  @field(7)
  entry_point_jar?: string;
  @field(8)
  generated_at: string;
}
model TemplateSyncProgress {
  @field(1)
  node_id: string;
  @field(2)
  template_id: string;
  @field(3)
  stage?: string;
  @field(4)
  progress: int32;
  @field(5)
  "message"?: string;
}
model TemplateApplyProgress {
  @field(1)
  node_id: string;
  @field(2)
  server_id: string;
  @field(3)
  template_id: string;
  @field(4)
  stage: TemplateApplyStage;
  @field(5)
  progress: int32;
  @field(6)
  "message"?: string;
  @field(7)
  files_processed?: int32;
  @field(8)
  total_files?: int32;
}
model ApplyTemplateRequest {
  @field(1)
  server_id: string;
  @field(2)
  template_id: string;
  @field(3)
  server_name: string;
  @field(4)
  memory: int32;
  @field(5)
  port: int32;
  @field(6)
  java_path: string;
  @field(7)
  jvm_args: string[];
  @field(8)
  server_args: string[];
  @field(9)
  environment: Protobuf.Map<string, string>;
  @field(10)
  restart_on_crash: boolean;
  @field(11)
  max_restarts: int32;
  @field(12)
  overwrite_files?: boolean;
  @field(13)
  restart_after_apply?: boolean;
  @field(14)
  create_snapshot?: boolean;
}
model SyncTemplateRequest {
  @field(1)
  template_id: string;
  @field(2)
  manifest: TemplateManifest;
  @field(3)
  archive_checksum?: string;
}
model CheckTemplateRequest {
  @field(1)
  template_id: string;
  @field(2)
  checksum: string;
}
model CheckTemplateResponse {
  @field(1)
  exists: boolean;
  @field(2)
  in_sync: boolean;
  @field(3)
  "error"?: string;
}
model CachedTemplateEntry {
  @field(1)
  template_id: string;
  @field(2)
  manifest: TemplateManifest;
}
model ListTemplatesResponse {
  @field(1)
  templates: CachedTemplateEntry[];
}
model TemplateSyncStatus {
  @field(1)
  node_id: string;
  @field(2)
  node_name: string;
  @field(3)
  status: TemplateSyncState;
  @field(4)
  synced_at?: string;
  @field(5)
  checksum?: string;
  @field(6)
  error_message?: string;
}
model TemplateConfig {
  @field(1)
  memory: int32;
  @field(2)
  max_players?: int32;
  @field(3)
  java_version?: string;
  @field(4)
  jvm_args: string[];
  @field(5)
  server_args: string[];
  @field(6)
  start_command?: string;
  @field(7)
  environment: Protobuf.Map<string, string>;
}
model TemplateUsageCount {
  @field(1)
  servers?: int32;
  @field(2)
  groups?: int32;
}
model ServerTemplate {
  @field(1)
  id: string;
  @field(2)
  name: string;
  @field(3)
  description?: string;
  @field(4)
  server_software: Extern_ServerSoftware;
  @field(5)
  minecraft_version: string;
  @field(6)
  category: TemplateCategory;
  @field(7)
  "type": Extern_ServerType;
  @field(8)
  version: string;
  @field(9)
  files: TemplateFile[];
  @field(10)
  total_size: int64;
  @field(11)
  file_count: int32;
  @field(12)
  checksum?: string;
  @field(13)
  entry_point_jar?: string;
  @field(14)
  allowed_node_ids: string[];
  @field(15)
  default_config: TemplateConfig;
  @field(16)
  default_ram: int32;
  @field(17)
  min_ram: int32;
  @field(18)
  max_ram: int32;
  @field(19)
  default_disk: int32;
  @field(20)
  min_disk: int32;
  @field(21)
  max_disk: int32;
  @field(22)
  default_cores: float64;
  @field(23)
  min_cores: float64;
  @field(24)
  max_cores: float64;
  @field(25)
  node_sync: TemplateSyncStatus[];
  @field(26)
  usage_count?: TemplateUsageCount;
  @field(27)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(28)
  updated_at: Protobuf.WellKnown.Timestamp;
}
model CreateTemplateRequest {
  @field(1)
  name: string;
  @field(2)
  description?: string;
  @field(3)
  server_software?: Extern_ServerSoftware;
  @field(4)
  minecraft_version?: string;
  @field(5)
  category?: TemplateCategory;
  @field(6)
  allowed_node_ids: string[];
  @field(7)
  "type"?: Extern_ServerType;
  @field(8)
  version?: string;
  @field(9)
  default_config: TemplateConfig;
  @field(10)
  default_ram?: int32;
  @field(11)
  min_ram?: int32;
  @field(12)
  max_ram?: int32;
  @field(13)
  default_disk?: int32;
  @field(14)
  min_disk?: int32;
  @field(15)
  max_disk?: int32;
  @field(16)
  default_cores?: float64;
  @field(17)
  min_cores?: float64;
  @field(18)
  max_cores?: float64;
}
model UpdateTemplateRequest {
  @field(1)
  name?: string;
  @field(2)
  description?: string;
  @field(3)
  server_software?: Extern_ServerSoftware;
  @field(4)
  minecraft_version?: string;
  @field(5)
  category?: TemplateCategory;
  @field(6)
  allowed_node_ids: string[];
  @field(7)
  "type"?: Extern_ServerType;
  @field(8)
  version?: string;
  @field(9)
  default_config?: TemplateConfig;
  @field(10)
  default_ram?: int32;
  @field(11)
  min_ram?: int32;
  @field(12)
  max_ram?: int32;
  @field(13)
  default_disk?: int32;
  @field(14)
  min_disk?: int32;
  @field(15)
  max_disk?: int32;
  @field(16)
  default_cores?: float64;
  @field(17)
  min_cores?: float64;
  @field(18)
  max_cores?: float64;
}
model TemplateFileUploadRequest {
  @field(1)
  target_path?: string;
}
model TemplateSyncRequest {
  @field(1)
  node_ids: string[];
  @field(2)
  force?: boolean;
}
model ApplyTemplateToServerRequest {
  @field(1)
  template_id: string;
  @field(2)
  overwrite_files?: boolean;
  @field(3)
  restart_after_apply?: boolean;
  @field(4)
  create_snapshot?: boolean;
}
model ApplyTemplateToServerResult {
  @field(1)
  job_id: string;
  @field(2)
  server_id: string;
  @field(3)
  template_id: string;
  @field(4)
  "message": string;
}
model SoftwareVersionOption {
  @field(1)
  version: string;
  @field(2)
  label: string;
}
}
