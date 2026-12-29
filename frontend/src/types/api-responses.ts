

import type { PersistedNodeStatus } from '@aelion/shared'

export type NodeLiveStatusLabel = 'online' | 'offline' | 'maintenance' | 'error'

export interface NodeApiResponse {
  id: string
  name: string
  hostname: string
  status: PersistedNodeStatus | null
  liveStatus: NodeLiveStatusLabel
  resources: {
    cpu: number
    memory: number
    disk: number
    cpuWarningThreshold?: number
    memoryWarningThreshold?: number
    diskWarningThreshold?: number
  }
  allocatedResources: { cpu: number; memory: number; disk: number }
  location?: string
  tags: string[]
  lastHeartbeat?: string
  createdAt: string
  updatedAt: string
  maxAllocatableRam?: number
  maxAllocatableDisk?: number
  maxAllocatableCores?: number
  reservedRam?: number
  reservedDisk?: number
  reservedCores?: number
  allowCpuOverallocation?: boolean
  allowMemoryOverallocation?: boolean
  portRangeStart?: number
  portRangeEnd?: number
  reservedPorts: number[]
  isRegistered?: boolean
  lastAuthAt?: string | null
  authFailures?: number
  isLocked?: boolean
  isConnected?: boolean
  isDraining?: boolean
  drainStartedAt?: string | null
  drainReason?: string | null
  daemonVersion?: string | null
  sessionConnectedAt?: string | null
  sessionUptimeSeconds?: number | null
  hardware?: NodeHardwareApiResponse
  hardwareUpdatedAt?: string
  sftp?: {
    enabled: boolean
    listening: boolean
    port: number
    fingerprint?: string
  }
}

export interface NodeHardwareApiResponse {
  cpu?: {
    model: string
    cores: number
    threads: number
    speed: number
    architecture?: string
  }
  memory?: {
    total: number
    available: number
    type?: string
    speed?: number
  }
  storage?: {
    total: number
    available: number
    type?: string
    path?: string
  }
  system?: {
    os: string
    kernel?: string
    hostname: string
    uptime: number
  }
  network?: {
    interfaces: Array<{
      name: string
      ip: string
      mac?: string
      isInternal: boolean
    }>
  }
  java?: Array<{
    version: string
    vendor: string
    path: string
    isDefault: boolean
  }>
  detectedAt?: string
}

export interface ServerApiResponse {
  id: string
  name: string
  status: number
  liveStatus?: string
  port: number
  nodeId: string
  memory: number
  maxPlayers: number
  currentPlayers?: number
  onlinePlayers?: number
  version?: string
  type?: string
  startedAt?: string
  createdAt: string
  updatedAt: string
}

export interface NodeCardApiData {
  id: string
  name: string
  hostname: string
  status: PersistedNodeStatus | null
  liveStatus: NodeLiveStatusLabel
  resources: {
    cpu: number
    memory: number
    disk: number
    cpuWarningThreshold?: number
    memoryWarningThreshold?: number
    diskWarningThreshold?: number
  }
  allocatedResources: { cpu: number; memory: number; disk: number }
  location?: string
  tags: string[]
  reservedPorts: number[]
  maxAllocatableRam?: number
  maxAllocatableDisk?: number
  maxAllocatableCores?: number
  reservedRam?: number
  reservedDisk?: number
  reservedCores?: number
  allowCpuOverallocation?: boolean
  allowMemoryOverallocation?: boolean
  portRangeStart?: number
  portRangeEnd?: number
  lastHeartbeat?: string
  heartbeatCount?: number
  missedHeartbeats?: number
  createdAt: string
  updatedAt: string
  isRegistered?: boolean
  lastAuthAt?: string | null
  authFailures?: number
  isLocked?: boolean
  isConnected?: boolean
  isDraining?: boolean
  drainStartedAt?: string | null
  drainReason?: string | null
  daemonVersion?: string | null
  sessionConnectedAt?: string | null
  sessionUptimeSeconds?: number | null
  hardware?: NodeHardwareApiResponse
  hardwareUpdatedAt?: string
}

export interface ServerCardApiData {
  id: string
  name: string
  status: number
  liveStatus?: string
  port: number
  nodeId: string
  memory: number
  maxPlayers: number
  currentPlayers?: number
  onlinePlayers?: number
}

export interface NodeInventoryItemResponse {
  serverId: string
  serverName: string
  port: number | null
}

export interface NodeInventoryApiResponse {
  nodeId: string
  nodeName?: string
  runningServers: NodeInventoryItemResponse[]
  timestamp: string | null
  message?: string
  allocated?: { memory?: number }
  total?: { memory?: number }
}

export interface SnapshotApiItem {
  id: string
  serverId: string
  snapshotId?: string
  daemonSnapshotId?: string
  serverName?: string
  timestamp?: string
  size?: number
  sizeBytes?: number | string
  status?: string
  offsiteStatus?: string
  includeLogs?: boolean
  includeCache?: boolean
  includeWorlds?: boolean
  createdAt?: string
  description?: string
}

// --- F1: Alerting & Notification Webhooks ---

export type NotificationChannelType = 'discord' | 'slack' | 'webhook'
export type NotificationSeverity = 'info' | 'warning' | 'critical'

export interface NotificationChannel {
  id: string
  name: string
  type: NotificationChannelType
  urlMasked?: string
  urlDisplay?: string
  url?: string
  hasSecret?: boolean
  events: string[]
  enabled: boolean
  minSeverity: NotificationSeverity
  cooldownSec: number
  createdAt?: string
  updatedAt?: string
}

export interface NotificationChannelPayload {
  name: string
  type: NotificationChannelType
  url?: string
  secret?: string
  clearSecret?: boolean
  events: string[]
  enabled: boolean
  minSeverity: NotificationSeverity
  cooldownSec: number
}

export interface NotificationTestResult {
  delivered: boolean
  statusCode?: number
  error?: string
}

export interface NotificationDelivery {
  id: string
  channelId: string
  channelName?: string
  event: string
  severity?: string
  resourceId?: string
  statusCode?: number | null
  delivered?: boolean
  success?: boolean
  error?: string | null
  attempts?: number
  createdAt: string
}

// --- F2: Historical Metrics ---

export type MetricsRange = '1h' | '24h' | '7d' | '30d'

export interface ServerMetricPoint {
  timestamp: string
  cpuPercent: number
  memoryBytes: number
  players: number
  tps?: number | null
  mspt?: number | null
}

export interface ServerMetricsResponse {
  range: MetricsRange
  resolution: '1m' | '1h'
  points: ServerMetricPoint[]
}

export interface NodeMetricPoint {
  timestamp: string
  cpuPercent: number
  memoryUsedMb: number
  memoryTotalMb: number
  diskUsedMb: number
  diskTotalMb: number
  serverCount: number
  playerCount: number
}

export interface NodeMetricsResponse {
  range: MetricsRange
  resolution: '1m' | '1h'
  points: NodeMetricPoint[]
}

export interface FleetMetricPoint {
  timestamp: string
  totalPlayers: number
  runningServers: number
  totalCpuPercent: number
  avgCpuPercent: number
  totalMemoryBytes: number
  totalMemoryCapacityBytes: number
  avgTps?: number | null
  avgMspt?: number | null
}

export interface FleetMetricsResponse {
  range: MetricsRange
  resolution: '1m' | '1h'
  points: FleetMetricPoint[]
}

export interface SystemHaStatus {
  enabled: boolean
  instanceId: string
  activeLocks: string[]
  replicaCount?: number
  activeReplicas?: number
}

// --- F3: Scheduled Tasks / Cron Engine ---

export type ScheduleTargetType = 'server' | 'group' | 'tag' | 'fleet'
export type ScheduleActionType =
  | 'graceful_restart'
  | 'console_command'
  | 'snapshot'
  | 'template_rollout'
  | 'plugin_update_check'

export interface ScheduledTask {
  id: string
  name: string
  cronExpr: string
  timezone: string
  targetType: ScheduleTargetType
  targetId?: string | null
  action: ScheduleActionType
  payload?: Record<string, unknown> | null
  enabled: boolean
  nextRunAt?: string | null
  lastRunAt?: string | null
  lastStatus?: string | null
  lastError?: string | null
  createdAt?: string
  updatedAt?: string
}

export interface ScheduledTaskPayload {
  name: string
  cronExpr: string
  timezone: string
  targetType: ScheduleTargetType
  targetId?: string | null
  action: ScheduleActionType
  payload?: Record<string, unknown>
  enabled: boolean
}

export interface ScheduledTaskRun {
  id: string
  taskId: string
  status: string
  startedAt: string
  completedAt?: string | null
  finishedAt?: string | null
  durationMs?: number | null
  output?: string | null
  error?: string | null
}

// --- F5: Remote Panel & Daemon Fleet Updater ---

export type UpdateChannel = 'stable' | 'rc' | 'nightly'

export interface NodeUpdateStatus {
  nodeId: string
  nodeName: string
  status: string
  currentVersion?: string | null
  latestVersion?: string | null
  updateAvailable: boolean
  isSourceBuild?: boolean
  commitSha?: string | null
}

export interface SystemUpdateStatus {
  channel: UpdateChannel
  currentVersion: string
  latestVersion?: string | null
  updateAvailable: boolean
  isSourceBuild?: boolean
  commitSha?: string | null
  releaseUrl?: string | null
  releaseNotes?: string | null
  publishedAt?: string | null
  checkedAt?: string | null
  error?: string | null
  nodes?: NodeUpdateStatus[]
}

export interface TriggerUpdateResponse {
  updated?: boolean
  dryRun?: boolean
  channel?: string
  currentVersion?: string
  targetVersion?: string
  latestVersion?: string
  updateAvailable?: boolean
  message?: string
  nodeId?: string
  drainFirst?: boolean
  status?: string
}

// --- F7 & R3: Plugin Scope, Pin, Rollback & Inventory ---

export type PluginScopeMode = 'global' | 'scoped' | 'manual'

export interface PluginScope {
  mode: PluginScopeMode
  groupTypes?: string[]
  groupIds?: string[]
  tags?: string[]
  serverIds?: string[]
  excludeGroupIds?: string[]
  excludeTags?: string[]
}

export interface PluginInventoryEntry {
  filename: string
  name?: string
  version?: string
  sha256?: string
  sizeBytes?: number
  expectedVersion?: string
  drifted: boolean
}

export interface ServerPluginInventory {
  serverId: string
  serverName: string
  nodeId: string
  plugins: PluginInventoryEntry[]
}

export interface PluginInventoryResponse {
  servers: ServerPluginInventory[]
}

export interface PluginUpdateCheckResult {
  checked?: number
  updatesAvailable?: number
  packages?: Array<{
    id: string
    currentVersion?: string | null
    latestRemoteVersion?: string | null
    updateAvailable?: boolean
  }>
}

export interface PluginRollbackResult {
  id?: string
  packageId?: string
  previousVersion?: string | null
  rolledBackTo?: string | null
  targetVersion?: string | null
  rolloutTriggeredGroups?: string[]
  message?: string
}

// --- F8: Graceful Server Action ---

export interface GracefulActionPayload {
  gracefulDrain: true
  countdownSeconds: number
  transferGroupId?: string
  message?: string
}

// --- R4: Node Drain Status ---

export type NodeDrainPhase = 'idle' | 'cordoned' | 'draining' | 'blocked' | 'drained'

export interface BlockingStandaloneServer {
  id: string
  name: string
  status: string
  currentPlayers: number
}

export interface NodeDrainStatus {
  nodeId: string
  nodeName: string
  isDraining: boolean
  phase: NodeDrainPhase
  remainingServers: number
  remainingPlayers: number
  /** Stopped servers that stay on the node. They do not block the drain. */
  stoppedServers?: number
  blockingStandalone: BlockingStandaloneServer[]
  drainStartedAt?: string | null
  drainReason?: string | null
  error?: string
}

// --- Wave E: Live Network Players, Server Broadcast & Template Drift ---

export interface LivePlayer {
  uuid: string
  username: string
  serverId: string
  serverName: string
  groupId?: string | null
  groupName?: string | null
  proxyServerId?: string | null
  proxyServerName?: string | null
  pingMs?: number | null
  protocolVersion?: number | null
  connectedAt?: string | null
}

export interface LivePlayersResponse {
  total: number
  players: LivePlayer[]
}

export interface TransferPlayerPayload {
  targetServerId?: string
  targetGroupId?: string
}

export interface TransferPlayerResponse {
  transferred: boolean
  target: string
}

export interface KickPlayerPayload {
  reason?: string
}

export interface KickPlayerResponse {
  kicked: boolean
}

export type BroadcastType = 'chat' | 'title' | 'actionbar'

export interface ServerBroadcastPayload {
  type?: BroadcastType
  message: string
  subtitle?: string
  fadeInMs?: number
  stayMs?: number
  fadeOutMs?: number
}

export interface TemplateDriftServer {
  serverId: string
  serverName: string
  revision: number | null
  isStale: boolean
  status?: string
}

export interface TemplateDriftGroup {
  groupId: string
  groupName: string
  currentRevision: number | null
  latestRevision: number
  isStale: boolean
  rolloutActive: boolean
  totalServers: number
  staleServerCount: number
  servers: TemplateDriftServer[]
}

export interface TemplateDriftResponse {
  templateId: string
  templateName: string
  latestRevision: number
  totalGroups: number
  staleGroups: number
  staleServers: number
  groups: TemplateDriftGroup[]
}

export interface RolloutStaleResponse {
  triggeredGroups: string[]
  skippedGroups: string[]
}
