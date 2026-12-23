/**
 * UI helpers and option lists for enum-backed form controls.
 * Wire/DB enum conversions live in ./generated/mappers.ts.
 */
import {
  ServerSoftware,
  ServerType,
  ServerStatus,
  ServerAccessLevel,
  ProxyRelationRole,
} from './generated/aelion/cloud/v2/types/server_pb.js';
import { JobType, JobStatus } from './generated/aelion/cloud/v2/types/job_pb.js';
import {
  GroupStatus,
  PlayerDistributionStrategy,
  ScalingMetric,
  StaticTemplatePolicy,
  GroupScaleAction,
  GroupMode,
} from './generated/aelion/cloud/v2/types/group_pb.js';
import { TemplateCategory } from './generated/aelion/cloud/v2/types/template_pb.js';
import { PersistedNodeStatus } from './generated/aelion/cloud/v2/types/node_pb.js';
import {
  jobStatusToJSON,
  jobTypeToJSON,
  persistedNodeStatusToJSON,
  playerDistributionStrategyToJSON,
  proxyRelationRoleToJSON,
  scalingMetricToJSON,
  serverAccessLevelToJSON,
  serverSoftwareToJSON,
  serverStatusToJSON,
  serverTypeToJSON,
  staticTemplatePolicyToJSON,
  groupScaleActionToJSON,
  groupModeToJSON,
  groupStatusToJSON,
  templateCategoryToJSON,
} from './generated/mappers.js';

export * from './domain/server-guards.js';
export * from './domain/software-resources.js';
export * from './domain/server-provision-config.js';
export * from './domain/node-config.js';
export type { ApiError, ApiResponse, DaemonActionResult } from './types/api.js';
export {
  CLIENT_HEALTH_EVENT_TYPE_STRING_OPTIONS,
  type ClientHealthEvent,
  type ClientHealthEventTypeString,
} from './types/health.js';

export type JobPayload = Record<string, unknown>;
export type JobPriority = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10;

const SERVER_STATUS_LABELS: Record<string, string> = {
  provisioning: 'Provisioning',
  stopped: 'Stopped',
  starting: 'Starting',
  running: 'Running',
  stopping: 'Stopping',
  crashed: 'Crashed',
  restarting: 'Restarting',
  error: 'Error',
};

/** Human-readable server status (accepts wire string or proto enum). */
export function formatServerStatusLabel(status: ServerStatus | string): string {
  if (typeof status === 'string') {
    return SERVER_STATUS_LABELS[status] ?? status;
  }
  const wire = serverStatusToJSON(status);
  return SERVER_STATUS_LABELS[wire] ?? wire;
}

export function isProvisioningServerStatus(status: ServerStatus | string, statusRaw?: string): boolean {
  if (statusRaw === 'provisioning' || statusRaw === 'PROVISIONING') return true;
  if (status === ServerStatus.PROVISIONING) return true;
  return status === 'provisioning' || status === 'PROVISIONING';
}

const JOB_STATUS_LABELS: Record<string, string> = {
  pending: 'Pending',
  processing: 'Processing',
  completed: 'Completed',
  failed: 'Failed',
  cancelled: 'Cancelled',
};

/** Human-readable job status (accepts wire string or proto enum). */
export function formatJobStatusLabel(status: JobStatus | string): string {
  if (typeof status === 'string') {
    return JOB_STATUS_LABELS[status] ?? status;
  }
  const wire = jobStatusToJSON(status);
  return JOB_STATUS_LABELS[wire] ?? wire;
}

const JOB_TYPE_LABELS: Record<string, string> = {
  'server.start': 'Start Server',
  'server.stop': 'Stop Server',
  'server.restart': 'Restart Server',
  'server.backup': 'Backup Server',
  'server.restore': 'Restore Server',
  'server.deploy': 'Deploy Server',
  'node.sync': 'Sync Node',
  'node.cleanup': 'Cleanup Node',
  'system.backup': 'System Backup',
  'system.cleanup': 'System Cleanup',
  'template.sync': 'Sync Template',
  'template.deploy': 'Deploy Template',
  'group.template_rollout': 'Group Template Rollout',
  'plugin.prefetch': 'Prefetch Plugin',
};

/** Human-readable job type (accepts wire string or proto enum). */
export function formatJobTypeLabel(type: JobType | string): string {
  if (typeof type === 'string') {
    return JOB_TYPE_LABELS[type] ?? type;
  }
  const wire = jobTypeToJSON(type);
  return JOB_TYPE_LABELS[wire] ?? wire;
}

export const SERVER_SOFTWARE_OPTIONS: ServerSoftware[] = [
  ServerSoftware.PAPER, ServerSoftware.VELOCITY,
  ServerSoftware.BUNGEECORD, ServerSoftware.FORGE, ServerSoftware.FABRIC,
  ServerSoftware.VANILLA, ServerSoftware.CUSTOM,
];
export const SERVER_SOFTWARE_OPTIONS_STRINGS = SERVER_SOFTWARE_OPTIONS.map(serverSoftwareToJSON);
export const PROXY_SERVER_SOFTWARE: ServerSoftware[] = [ServerSoftware.VELOCITY, ServerSoftware.BUNGEECORD];
export const SERVER_TYPE_OPTIONS: ServerType[] = [
  ServerType.JAVA, ServerType.PROXY, ServerType.LOBBY, ServerType.GAME, ServerType.CUSTOM,
];
export const SERVER_TYPE_OPTIONS_STRINGS = SERVER_TYPE_OPTIONS.map(serverTypeToJSON);
export const PLAYER_DISTRIBUTION_STRATEGY_OPTIONS: PlayerDistributionStrategy[] = [
  PlayerDistributionStrategy.FILL_FIRST, PlayerDistributionStrategy.BALANCE,
  PlayerDistributionStrategy.LOWEST_PING, PlayerDistributionStrategy.RANDOM,
];
export const PLAYER_DISTRIBUTION_STRATEGY_OPTIONS_STRINGS =
  PLAYER_DISTRIBUTION_STRATEGY_OPTIONS.map(playerDistributionStrategyToJSON);
export const SCALING_METRIC_OPTIONS: ScalingMetric[] = [
  ScalingMetric.PLAYER_COUNT, ScalingMetric.UTILIZATION,
  ScalingMetric.AVAILABLE_SLOTS, ScalingMetric.TIME_BASED,
];
export const SCALING_METRIC_OPTIONS_STRINGS = SCALING_METRIC_OPTIONS.map(scalingMetricToJSON);
export const TEMPLATE_CATEGORY_OPTIONS: TemplateCategory[] = [
  TemplateCategory.LOBBY, TemplateCategory.GAME, TemplateCategory.SURVIVAL,
  TemplateCategory.CREATIVE, TemplateCategory.PROXY, TemplateCategory.CUSTOM,
];
export const TEMPLATE_CATEGORY_OPTIONS_STRINGS = TEMPLATE_CATEGORY_OPTIONS.map(templateCategoryToJSON);
export const GROUP_STATUS_OPTIONS: GroupStatus[] = [
  GroupStatus.ACTIVE, GroupStatus.PAUSED, GroupStatus.SCALING, GroupStatus.ERROR,
];
export const GROUP_STATUS_OPTIONS_STRINGS = GROUP_STATUS_OPTIONS.map(groupStatusToJSON);
export const STATIC_TEMPLATE_POLICY_OPTIONS: StaticTemplatePolicy[] = [
  StaticTemplatePolicy.NONE, StaticTemplatePolicy.ON_ASSIGN, StaticTemplatePolicy.ENFORCE,
];
export const STATIC_TEMPLATE_POLICY_OPTIONS_STRINGS =
  STATIC_TEMPLATE_POLICY_OPTIONS.map(staticTemplatePolicyToJSON);
export const GROUP_SCALE_ACTION_OPTIONS: GroupScaleAction[] = [
  GroupScaleAction.SCALE_UP, GroupScaleAction.SCALE_DOWN,
  GroupScaleAction.HOLD, GroupScaleAction.COOLDOWN, GroupScaleAction.ERROR,
];
export const GROUP_SCALE_ACTION_OPTIONS_STRINGS =
  GROUP_SCALE_ACTION_OPTIONS.map(groupScaleActionToJSON);
export const GROUP_MODE_OPTIONS: GroupMode[] = [GroupMode.STATIC, GroupMode.AUTOSCALED];
export const GROUP_MODE_OPTIONS_STRINGS = GROUP_MODE_OPTIONS.map(groupModeToJSON);
export const PROXY_RELATION_ROLE_OPTIONS: ProxyRelationRole[] = [
  ProxyRelationRole.BACKEND, ProxyRelationRole.LOBBY, ProxyRelationRole.TRY,
];
export const PROXY_RELATION_ROLE_OPTIONS_STRINGS =
  PROXY_RELATION_ROLE_OPTIONS.map(proxyRelationRoleToJSON);
export const SERVER_ACCESS_LEVEL_OPTIONS: ServerAccessLevel[] = [
  ServerAccessLevel.VIEWER, ServerAccessLevel.OPERATOR, ServerAccessLevel.OWNER,
];
export const SERVER_ACCESS_LEVEL_OPTIONS_STRINGS =
  SERVER_ACCESS_LEVEL_OPTIONS.map(serverAccessLevelToJSON);
export const PERSISTED_NODE_STATUS_OPTIONS: PersistedNodeStatus[] = [
  PersistedNodeStatus.MAINTENANCE, PersistedNodeStatus.ERROR,
];
export const PERSISTED_NODE_STATUS_OPTIONS_STRINGS =
  PERSISTED_NODE_STATUS_OPTIONS.map(persistedNodeStatusToJSON).filter((s): s is string => s !== null);
export const JOB_TYPE_OPTIONS: JobType[] = [
  JobType.SERVER_START, JobType.SERVER_STOP, JobType.SERVER_RESTART,
  JobType.SERVER_BACKUP, JobType.SERVER_RESTORE, JobType.SERVER_DEPLOY,
  JobType.NODE_SYNC, JobType.NODE_CLEANUP,
  JobType.SYSTEM_BACKUP, JobType.SYSTEM_CLEANUP,
  JobType.TEMPLATE_SYNC, JobType.TEMPLATE_DEPLOY, JobType.GROUP_TEMPLATE_ROLLOUT,
  JobType.PLUGIN_PREFETCH,
];
export const JOB_TYPE_OPTIONS_STRINGS = JOB_TYPE_OPTIONS.map(jobTypeToJSON);
export const JOB_STATUS_OPTIONS: JobStatus[] = [
  JobStatus.PENDING, JobStatus.PROCESSING,
  JobStatus.COMPLETED, JobStatus.FAILED, JobStatus.CANCELLED,
];
export const JOB_STATUS_OPTIONS_STRINGS = JOB_STATUS_OPTIONS.map(jobStatusToJSON);

/** @deprecated Use consoleLineTypeToJSON from generated mappers. */
export { consoleLineTypeToJSON as ConsoleLineTypeToJSON } from './generated/mappers.js';
