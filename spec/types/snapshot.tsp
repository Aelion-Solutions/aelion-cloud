import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Snapshot {
enum SnapshotStatus {
  @Aelion.rest("pending")
  @Aelion.db("PENDING")
  SNAPSHOT_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("pending")
  @Aelion.db("PENDING")
  SNAPSHOT_STATUS_PENDING: 1,
  @Aelion.rest("completed")
  @Aelion.db("COMPLETED")
  SNAPSHOT_STATUS_COMPLETED: 2,
  @Aelion.rest("failed")
  @Aelion.db("FAILED")
  SNAPSHOT_STATUS_FAILED: 3,
  @Aelion.rest("corrupted")
  @Aelion.db("CORRUPTED")
  SNAPSHOT_STATUS_CORRUPTED: 4,
  @Aelion.rest("available")
  @Aelion.db("AVAILABLE")
  SNAPSHOT_STATUS_AVAILABLE: 5,
  @Aelion.rest("deleted")
  @Aelion.db("DELETED")
  SNAPSHOT_STATUS_DELETED: 6,
  @Aelion.rest("restored")
  @Aelion.db("RESTORED")
  SNAPSHOT_STATUS_RESTORED: 7,
}
enum SnapshotOffsiteStatus {
  @Aelion.rest("not_configured")
  @Aelion.db("NOT_CONFIGURED")
  SNAPSHOT_OFFSITE_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("not_configured")
  @Aelion.db("NOT_CONFIGURED")
  SNAPSHOT_OFFSITE_STATUS_NOT_CONFIGURED: 1,
  @Aelion.rest("pending")
  @Aelion.db("PENDING")
  SNAPSHOT_OFFSITE_STATUS_PENDING: 2,
  @Aelion.rest("uploaded")
  @Aelion.db("UPLOADED")
  SNAPSHOT_OFFSITE_STATUS_UPLOADED: 3,
  @Aelion.rest("failed")
  @Aelion.db("FAILED")
  SNAPSHOT_OFFSITE_STATUS_FAILED: 4,
}
enum SnapshotRestoreStatus {
  @Aelion.rest("in_progress")
  @Aelion.db("IN_PROGRESS")
  SNAPSHOT_RESTORE_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("in_progress")
  @Aelion.db("IN_PROGRESS")
  SNAPSHOT_RESTORE_STATUS_IN_PROGRESS: 1,
  @Aelion.rest("completed")
  @Aelion.db("COMPLETED")
  SNAPSHOT_RESTORE_STATUS_COMPLETED: 2,
  @Aelion.rest("failed")
  @Aelion.db("FAILED")
  SNAPSHOT_RESTORE_STATUS_FAILED: 3,
  @Aelion.rest("verified")
  @Aelion.db("VERIFIED")
  SNAPSHOT_RESTORE_STATUS_VERIFIED: 4,
}
model ServerSnapshot {
  @field(1)
  id: string;
  @field(2)
  server_id: string;
  @field(3)
  snapshot_id?: string;
  @field(4)
  daemon_snapshot_id?: string;
  @field(5)
  server_name?: string;
  @field(6)
  timestamp: Protobuf.WellKnown.Timestamp;
  @field(7)
  size_bytes?: int64;
  @field(8)
  path: string;
  @field(9)
  compressed: boolean;
  @field(10)
  include_worlds?: boolean;
  @field(11)
  status: SnapshotStatus;
  @field(12)
  "error"?: string;
  @field(13)
  created_at: Protobuf.WellKnown.Timestamp;
}
model CreateSnapshotRequest {
  @field(1)
  server_id: string;
  @field(2)
  snapshot_id?: string;
  @field(3)
  include_worlds?: boolean;
  @field(4)
  include_logs?: boolean;
  @field(5)
  include_cache?: boolean;
  @field(6)
  compressed?: boolean;
}
model ListSnapshotsRequest {
  @field(1)
  server_id: string;
}
model ListSnapshotsResponse {
  @field(1)
  snapshots: ServerSnapshot[];
}
model RestoreSnapshotRequest {
  @field(1)
  server_id: string;
  @field(2)
  snapshot_id: string;
  @field(3)
  verify?: boolean;
  @field(4)
  auto_start?: boolean;
}
model DeleteSnapshotRequest {
  @field(1)
  server_id: string;
  @field(2)
  snapshot_id: string;
}
model SnapshotStatsRequest {
  @field(1)
  server_id: string;
}
model SnapshotStatsResponse {
  @field(1)
  count: int32;
  @field(2)
  total_bytes: int64;
}
model SnapshotScheduleSettings {
  @field(1)
  enabled: boolean;
  @field(2)
  interval_minutes: int32;
  @field(3)
  include_worlds: boolean;
  @field(4)
  include_logs: boolean;
  @field(5)
  include_cache: boolean;
  @field(6)
  last_run_at?: Protobuf.WellKnown.Timestamp;
}
model SnapshotOffsiteConfig {
  @field(1)
  provider: string;
  @field(2)
  bucket: string;
  @field(3)
  region?: string;
  @field(4)
  endpoint?: string;
  @field(5)
  access_key_id: string;
  @field(6)
  secret_access_key: string;
}
model SnapshotOffsiteSettings {
  @field(1)
  enabled: boolean;
  @field(2)
  target?: string;
  @field(3)
  config?: SnapshotOffsiteConfig;
}
model GetSnapshotSettingsResponse {
  @field(1)
  schedule: SnapshotScheduleSettings;
  @field(2)
  offsite: SnapshotOffsiteSettings;
}
model SnapshotOffsiteSettingsUpdate {
  @field(1)
  enabled?: boolean;
  @field(2)
  target?: string;
  @field(3)
  config?: SnapshotOffsiteConfig;
}
model UpdateSnapshotSettingsRequest {
  @field(1)
  schedule?: SnapshotScheduleSettings;
  @field(2)
  offsite?: SnapshotOffsiteSettingsUpdate;
}
model UpdateSnapshotSettingsResponse {
  @field(1)
  schedule: SnapshotScheduleSettings;
  @field(2)
  offsite: SnapshotOffsiteSettings;
}
model RestoreSnapshotSteps {
  @field(1)
  stopped: boolean;
  @field(2)
  restored: boolean;
  @field(3)
  verified: boolean;
  @field(4)
  started: boolean;
}
model SnapshotVerificationResult {
  @field(1)
  valid: boolean;
  @field(2)
  "error"?: string;
  @field(3)
  size_bytes?: int64;
  @field(4)
  file_count?: int32;
}
model RestoreSnapshotResponse {
  @field(1)
  snapshot_id: string;
  @field(2)
  status: SnapshotRestoreStatus;
  @field(3)
  steps?: RestoreSnapshotSteps;
  @field(4)
  verification?: SnapshotVerificationResult;
  @field(5)
  "error"?: string;
}
}
