import "@typespec/protobuf";
import "../lib/aelion.tsp";

using TypeSpec.Protobuf;
using Aelion;

@package({ name: "aelion.cloud.v2" })
namespace Group {

alias Extern_ServerType = Extern<"aelion/cloud/v2/types/server.proto", "aelion.cloud.v2.ServerType">;

enum GroupScaleAction {
  @Aelion.rest("hold")
  @Aelion.db("HOLD")
  GROUP_SCALE_ACTION_UNSPECIFIED: 0,
  @Aelion.rest("scale_up")
  @Aelion.db("SCALE_UP")
  GROUP_SCALE_ACTION_SCALE_UP: 1,
  @Aelion.rest("scale_down")
  @Aelion.db("SCALE_DOWN")
  GROUP_SCALE_ACTION_SCALE_DOWN: 2,
  @Aelion.rest("hold")
  @Aelion.db("HOLD")
  GROUP_SCALE_ACTION_HOLD: 3,
  @Aelion.rest("cooldown")
  @Aelion.db("COOLDOWN")
  GROUP_SCALE_ACTION_COOLDOWN: 4,
  @Aelion.rest("error")
  @Aelion.db("ERROR")
  GROUP_SCALE_ACTION_ERROR: 5,
}
enum TemplateRolloutMode {
  @Aelion.rest("gradual")
  @Aelion.db("GRADUAL")
  TEMPLATE_ROLLOUT_MODE_UNSPECIFIED: 0,
  @Aelion.rest("gradual")
  @Aelion.db("GRADUAL")
  TEMPLATE_ROLLOUT_MODE_GRADUAL: 1,
  @Aelion.rest("full")
  @Aelion.db("FULL")
  TEMPLATE_ROLLOUT_MODE_FULL: 2,
}
enum GroupTemplateDriftReason {
  @Aelion.rest("revision")
  @Aelion.db("REVISION")
  GROUP_TEMPLATE_DRIFT_REASON_UNSPECIFIED: 0,
  @Aelion.rest("revision")
  @Aelion.db("REVISION")
  GROUP_TEMPLATE_DRIFT_REASON_REVISION: 1,
  @Aelion.rest("template_switch")
  @Aelion.db("TEMPLATE_SWITCH")
  GROUP_TEMPLATE_DRIFT_REASON_TEMPLATE_SWITCH: 2,
}
enum ScalingMetric {
  @Aelion.rest("player_count")
  @Aelion.db("PLAYER_COUNT")
  SCALING_METRIC_UNSPECIFIED: 0,
  @Aelion.rest("player_count")
  @Aelion.db("PLAYER_COUNT")
  SCALING_METRIC_PLAYER_COUNT: 1,
  @Aelion.rest("utilization")
  @Aelion.db("UTILIZATION")
  SCALING_METRIC_UTILIZATION: 2,
  @Aelion.rest("available_slots")
  @Aelion.db("AVAILABLE_SLOTS")
  SCALING_METRIC_AVAILABLE_SLOTS: 3,
  @Aelion.rest("time_based")
  @Aelion.db("TIME_BASED")
  SCALING_METRIC_TIME_BASED: 4,
}
enum PlayerDistributionStrategy {
  @Aelion.rest("fill_first")
  @Aelion.db("FILL_FIRST")
  PLAYER_DISTRIBUTION_STRATEGY_UNSPECIFIED: 0,
  @Aelion.rest("fill_first")
  @Aelion.db("FILL_FIRST")
  PLAYER_DISTRIBUTION_STRATEGY_FILL_FIRST: 1,
  @Aelion.rest("balance")
  @Aelion.db("BALANCE")
  PLAYER_DISTRIBUTION_STRATEGY_BALANCE: 2,
  @Aelion.rest("lowest_ping")
  @Aelion.db("LOWEST_PING")
  PLAYER_DISTRIBUTION_STRATEGY_LOWEST_PING: 3,
  @Aelion.rest("random")
  @Aelion.db("RANDOM")
  PLAYER_DISTRIBUTION_STRATEGY_RANDOM: 4,
  @Aelion.rest("round_robin")
  @Aelion.db("ROUND_ROBIN")
  PLAYER_DISTRIBUTION_STRATEGY_ROUND_ROBIN: 5,
}
enum GroupStatus {
  @Aelion.rest("paused")
  @Aelion.db("PAUSED")
  GROUP_STATUS_UNSPECIFIED: 0,
  @Aelion.rest("active")
  @Aelion.db("ACTIVE")
  GROUP_STATUS_ACTIVE: 1,
  @Aelion.rest("paused")
  @Aelion.db("PAUSED")
  GROUP_STATUS_PAUSED: 2,
  @Aelion.rest("scaling")
  @Aelion.db("SCALING")
  GROUP_STATUS_SCALING: 3,
  @Aelion.rest("error")
  @Aelion.db("ERROR")
  GROUP_STATUS_ERROR: 4,
}
enum StaticTemplatePolicy {
  @Aelion.rest("none")
  @Aelion.db("NONE")
  STATIC_TEMPLATE_POLICY_UNSPECIFIED: 0,
  @Aelion.rest("none")
  @Aelion.db("NONE")
  STATIC_TEMPLATE_POLICY_NONE: 1,
  @Aelion.rest("on_assign")
  @Aelion.db("ON_ASSIGN")
  STATIC_TEMPLATE_POLICY_ON_ASSIGN: 2,
  @Aelion.rest("enforce")
  @Aelion.db("ENFORCE")
  STATIC_TEMPLATE_POLICY_ENFORCE: 3,
}
enum GroupMode {
  @Aelion.rest("static")
  @Aelion.db("STATIC")
  GROUP_MODE_UNSPECIFIED: 0,
  @Aelion.rest("static")
  @Aelion.db("STATIC")
  GROUP_MODE_STATIC: 1,
  @Aelion.rest("autoscaled")
  @Aelion.db("AUTOSCALED")
  GROUP_MODE_AUTOSCALED: 2,
}
model GroupScaleEvent {
  @field(1)
  action: GroupScaleAction;
  @field(2)
  "message": string;
  @field(3)
  utilization?: float64;
  @field(4)
  current_instances?: int32;
  @field(5)
  desired_instances?: int32;
  @field(6)
  timestamp: Protobuf.WellKnown.Timestamp;
}
model GroupCapacityDrain {
  @field(1)
  started_at: Protobuf.WellKnown.Timestamp;
  @field(2)
  kick_message?: string;
}
model GroupTemplateSummary {
  @field(1)
  id?: string;
  @field(2)
  name: string;
  @field(3)
  revision?: int32;
  @field(4)
  file_count?: int32;
}
model GroupTemplatePendingRollout {
  @field(1)
  mode: TemplateRolloutMode;
  @field(2)
  target_template_id: string;
  @field(3)
  target_revision: int32;
  @field(4)
  requested_at: Protobuf.WellKnown.Timestamp;
}
model GroupTemplateDeployRollout {
  @field(1)
  mode: TemplateRolloutMode;
  @field(2)
  target_template_id: string;
  @field(3)
  target_revision: int32;
  @field(4)
  started_at: Protobuf.WellKnown.Timestamp;
}
model GroupTemplateDeploy {
  @field(1)
  template_id: string;
  @field(2)
  revision: int32;
  @field(3)
  rollout: GroupTemplateDeployRollout;
  @field(4)
  pending_rollout: GroupTemplatePendingRollout;
}
model GroupTemplateDrift {
  @field(1)
  detected: boolean;
  @field(2)
  reason?: GroupTemplateDriftReason;
  @field(3)
  current_template_id: string;
  @field(4)
  current_revision: int32;
  @field(5)
  deployed_template_id: string;
  @field(6)
  deployed_revision: int32;
  @field(7)
  stale_server_count: int32;
  @field(8)
  rollout_active: boolean;
  @field(9)
  rollout_mode?: TemplateRolloutMode;
  @field(10)
  template_file_count: int32;
  @field(11)
  template_empty: boolean;
}
model GroupTemplateSyncNode {
  @field(1)
  node_id: string;
  @field(2)
  node_name: string;
  @field(3)
  status: string;
  @field(4)
  progress?: int32;
  @field(5)
  "error"?: string;
}
model GroupTemplateSync {
  @field(1)
  ready: boolean;
  @field(2)
  required_node_ids: string[];
  @field(3)
  nodes: GroupTemplateSyncNode[];
}
model ScalingSchedule {
  @field(1)
  days_of_week: int32[];
  @field(2)
  start_time: string;
  @field(3)
  end_time: string;
  @field(4)
  min_instances: int32;
  @field(5)
  timezone?: string;
}
model GroupScaling {
  @field(1)
  enabled: boolean;
  @field(2)
  min_instances: int32;
  @field(3)
  max_instances: int32;
  @field(4)
  min_non_empty: int32;
  @field(5)
  target_players_per_server?: int32;
  @field(6)
  scaling_metric: ScalingMetric;
  @field(7)
  scale_up_threshold: float64;
  @field(8)
  scale_down_threshold: float64;
  @field(9)
  evaluation_period: int32;
  @field(10)
  cooldown_period: int32;
  @field(11)
  scale_up_increment: int32;
  @field(12)
  scale_down_increment: int32;
  @field(13)
  schedule: ScalingSchedule[];
  @field(14)
  last_scale_event: GroupScaleEvent;
  @field(15)
  capacity_drain: GroupCapacityDrain;
  @field(16)
  heal_circuit_open: boolean;
}
model GroupServerConfig {
  @field(1)
  memory: int32;
  @field(2)
  max_players: int32;
  @field(3)
  java_path?: string;
  @field(4)
  jvm_args: string[];
  @field(5)
  server_args: string[];
  @field(6)
  environment: Protobuf.Map<string, string>;
  @field(7)
  auto_start: boolean;
  @field(8)
  restart_on_crash: boolean;
  @field(9)
  max_restarts: int32;
}
model NodeSelector {
  @field(1)
  tags: string[];
  @field(2)
  exclude_nodes: string[];
  @field(3)
  preferred_nodes: string[];
}
model ServerGroup {
  @field(1)
  id: string;
  @field(2)
  name: string;
  @field(3)
  description?: string;
  @field(4)
  "type": Extern_ServerType;
  @field(5)
  template_id: string;
  @field(6)
  scaling: GroupScaling;
  @field(7)
  server_config: GroupServerConfig;
  @field(8)
  node_selector: NodeSelector;
  @field(9)
  player_distribution: PlayerDistributionStrategy;
  @field(10)
  status: GroupStatus;
  @field(11)
  servers: string[];
  @field(12)
  created_at: Protobuf.WellKnown.Timestamp;
  @field(13)
  updated_at: Protobuf.WellKnown.Timestamp;
  @field(14)
  static_template_policy: StaticTemplatePolicy;
  @field(15)
  group_mode: GroupMode;
  @field(16)
  static_member_count?: int32;
  @field(17)
  template: GroupTemplateSummary;
  @field(18)
  template_deploy: GroupTemplateDeploy;
  @field(19)
  template_drift: GroupTemplateDrift;
  @field(20)
  template_sync: GroupTemplateSync;
}
model CreateGroupRequest {
  @field(1)
  name: string;
  @field(2)
  description?: string;
  @field(3)
  "type": Extern_ServerType;
  @field(4)
  template_id: string;
  @field(5)
  scaling: GroupScaling;
  @field(6)
  server_config: GroupServerConfig;
  @field(7)
  node_selector: NodeSelector;
  @field(8)
  player_distribution?: PlayerDistributionStrategy;
}
model UpdateGroupRequest {
  @field(1)
  name?: string;
  @field(2)
  description?: string;
  @field(3)
  "type"?: Extern_ServerType;
  @field(4)
  template_id?: string;
  @field(5)
  scaling: GroupScaling;
  @field(6)
  server_config: GroupServerConfig;
  @field(7)
  node_selector: NodeSelector;
  @field(8)
  player_distribution?: PlayerDistributionStrategy;
  @field(9)
  status?: GroupStatus;
}
}
