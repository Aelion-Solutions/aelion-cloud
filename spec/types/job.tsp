import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Job {
enum JobType {
  @Aelion.rest("server.start")
  @Aelion.db("SERVER_START")
  JOB_TYPE_UNSPECIFIED: 0,
  @Aelion.rest("server.start")
  @Aelion.db("SERVER_START")
  JOB_TYPE_SERVER_START: 1,
  @Aelion.rest("server.stop")
  @Aelion.db("SERVER_STOP")
  JOB_TYPE_SERVER_STOP: 2,
  @Aelion.rest("server.restart")
  @Aelion.db("SERVER_RESTART")
  JOB_TYPE_SERVER_RESTART: 3,
  @Aelion.rest("server.backup")
  @Aelion.db("SERVER_BACKUP")
  JOB_TYPE_SERVER_BACKUP: 4,
  @Aelion.rest("server.restore")
  @Aelion.db("SERVER_RESTORE")
  JOB_TYPE_SERVER_RESTORE: 5,
  @Aelion.rest("server.deploy")
  @Aelion.db("SERVER_DEPLOY")
  JOB_TYPE_SERVER_DEPLOY: 6,
  @Aelion.rest("node.sync")
  @Aelion.db("NODE_SYNC")
  JOB_TYPE_NODE_SYNC: 7,
  @Aelion.rest("node.cleanup")
  @Aelion.db("NODE_CLEANUP")
  JOB_TYPE_NODE_CLEANUP: 8,
  @Aelion.rest("system.backup")
  @Aelion.db("SYSTEM_BACKUP")
  JOB_TYPE_SYSTEM_BACKUP: 9,
  @Aelion.rest("system.cleanup")
  @Aelion.db("SYSTEM_CLEANUP")
  JOB_TYPE_SYSTEM_CLEANUP: 10,
  @Aelion.rest("template.sync")
  @Aelion.db("TEMPLATE_SYNC")
  JOB_TYPE_TEMPLATE_SYNC: 11,
  @Aelion.rest("template.deploy")
  @Aelion.db("TEMPLATE_DEPLOY")
  JOB_TYPE_TEMPLATE_DEPLOY: 12,
  @Aelion.rest("group.template_rollout")
  @Aelion.db("GROUP_TEMPLATE_ROLLOUT")
  JOB_TYPE_GROUP_TEMPLATE_ROLLOUT: 13,
  @Aelion.rest("plugin.prefetch")
  @Aelion.db("PLUGIN_PREFETCH")
  JOB_TYPE_PLUGIN_PREFETCH: 14,
}
enum JobStatus {
  @Aelion.rest("pending")
  @Aelion.db("PENDING")
  JOB_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("pending")
  @Aelion.db("PENDING")
  JOB_STATUS_PENDING: 1,
  @Aelion.rest("processing")
  @Aelion.db("PROCESSING")
  JOB_STATUS_PROCESSING: 2,
  @Aelion.rest("completed")
  @Aelion.db("COMPLETED")
  JOB_STATUS_COMPLETED: 3,
  @Aelion.rest("failed")
  @Aelion.db("FAILED")
  JOB_STATUS_FAILED: 4,
  @Aelion.rest("cancelled")
  @Aelion.db("CANCELLED")
  JOB_STATUS_CANCELLED: 5,
}
model ServerActionPayload {
  @field(1)
  server_id: string;
  @field(2)
  node_id?: string;
  @field(3)
  action: string;
}
model BackupPayload {
  @field(1)
  server_id?: string;
  @field(2)
  target_path?: string;
  @field(3)
  include_world?: boolean;
  @field(4)
  include_plugins?: boolean;
}
model DeploymentPayload {
  @field(1)
  server_id: string;
  @field(2)
  template_id: string;
  @field(3)
  node_id: string;
  @field(4)
  overwrite_files?: boolean;
  @field(5)
  restart_after_apply?: boolean;
  @field(6)
  create_snapshot?: boolean;
}
model CleanupPayload {
  @field(1)
  node_id?: string;
  @field(2)
  older_than_days?: int32;
}
model Job {
  @field(1)
  id: string;
  @field(2)
  "type": JobType;
  @field(3)
  status: JobStatus;
  @field(4)
  priority: int32;
  @field(6)
  result?: string;
  @field(7)
  "error"?: string;
  @field(8)
  resource_type?: string;
  @field(9)
  resource_id?: string;
  @field(10)
  progress: int32;
  @field(11)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(12)
  started_at: Protobuf.WellKnown.Timestamp;
  @field(13)
  completed_at: Protobuf.WellKnown.Timestamp;
  @field(14)
  created_by?: string;
  @field(15)
  attempts: int32;
  @field(16)
  max_attempts: int32;
  @field(17)
  queue_name: string;
  @field(18)
  cancel_requested_at: Protobuf.WellKnown.Timestamp;
  @field(19)
  cancel_requested_by?: string;
  @field(20)
  @Aelion.oneof("payload")
  server_action?: ServerActionPayload;
  @field(21)
  @Aelion.oneof("payload")
  backup?: BackupPayload;
  @field(22)
  @Aelion.oneof("payload")
  deployment?: DeploymentPayload;
  @field(23)
  @Aelion.oneof("payload")
  cleanup?: CleanupPayload;
}
model CreateJobRequest {
  @field(1)
  "type": JobType;
  @field(3)
  priority?: int32;
  @field(4)
  created_by?: string;
  @field(5)
  max_attempts?: int32;
  @field(6)
  queue_name?: string;
  @field(7)
  resource_type?: string;
  @field(8)
  resource_id?: string;
  @field(20)
  @Aelion.oneof("payload")
  server_action?: ServerActionPayload;
  @field(21)
  @Aelion.oneof("payload")
  backup?: BackupPayload;
  @field(22)
  @Aelion.oneof("payload")
  deployment?: DeploymentPayload;
  @field(23)
  @Aelion.oneof("payload")
  cleanup?: CleanupPayload;
}
model JobFilter {
  @field(1)
  "type": JobType[];
  @field(2)
  status: JobStatus[];
  @field(3)
  created_by?: string;
  @field(4)
  resource_type?: string;
  @field(5)
  resource_id?: string;
  @field(6)
  limit?: int32;
  @field(7)
  offset?: int32;
}
model JobStats {
  @field(1)
  total: int32;
  @field(2)
  pending: int32;
  @field(3)
  processing: int32;
  @field(4)
  completed: int32;
  @field(5)
  failed: int32;
  @field(6)
  cancelled: int32;
  @field(7)
  by_type: Protobuf.Map<string, int32>;
}
model UpdateJobProgress {
  @field(1)
  job_id: string;
  @field(2)
  progress: int32;
  @field(3)
  result?: string;
}
model JobResult {
  @field(1)
  success: boolean;
  @field(2)
  data?: string;
  @field(3)
  "error"?: string;
  @field(4)
  completed_at: Protobuf.WellKnown.Timestamp;
}
}
