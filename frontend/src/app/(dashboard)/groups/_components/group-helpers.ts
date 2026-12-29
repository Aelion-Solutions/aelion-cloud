import type { RestGroupScaleEvent, RestServerGroup, ScalingMetric } from '@aelion/shared'
import {
  groupStatusToJSON,
  scalingMetricToJSON,
  ServerStatus,
  serverStatusToJSON,
} from '@aelion/shared'
import { getServerDisplayStatus } from '@/lib/server-normalize'
import { formatDateTime } from '@/lib/format-date'
import { formatMemoryMiB } from '@/lib/format-memory'
import type { LedgerRowStatus, StatusTone } from '@/ui'

export type GroupListItem = RestServerGroup

const UNHEALTHY_MEMBER_STATUSES = new Set<ServerStatus>([
  ServerStatus.CRASHED,
  ServerStatus.ERROR,
  ServerStatus.STOPPED,
])

/** Desired lifecycle transitions — match backend isGroupMemberUnhealthy. */
const TRANSITIONAL_DESIRED = new Set([
  'provisioning',
  'starting',
  'stopping',
  'restarting',
])

function desiredStatusKey(server: {
  status?: unknown
  statusRaw?: string
}): string {
  if (typeof server.statusRaw === 'string' && server.statusRaw.length > 0) {
    return server.statusRaw.toLowerCase()
  }
  if (typeof server.status === 'string') {
    return server.status.toLowerCase()
  }
  if (typeof server.status === 'number') {
    return serverStatusToJSON(server.status as ServerStatus).toLowerCase()
  }
  return ''
}

export function formatScalingMetric(metric: unknown): string {
  if (typeof metric === 'string') {
    return metric.replace(/_/g, ' ')
  }
  if (metric != null) {
    return scalingMetricToJSON(metric as ScalingMetric).replace(/_/g, ' ')
  }
  return 'utilization'
}

export function getLastScaleEvent(group: GroupListItem): RestGroupScaleEvent | undefined {
  const scaling = group.scaling as { lastScaleEvent?: RestGroupScaleEvent } | undefined
  return scaling?.lastScaleEvent
}

export function normalizeGroupStatus(status: GroupListItem['status']): string {
  if (status == null) return 'paused'
  if (typeof status === 'string') return status
  return groupStatusToJSON(status)
}

export function formatScaleEventTime(iso: string): string {
  const formatted = formatDateTime(iso)
  return formatted === '—' ? iso : formatted
}

export function scaleActionLabel(action: string): string {
  return action.replace(/_/g, ' ')
}

export function isGroupAutoscaled(group: GroupListItem): boolean {
  return group.mode === 'autoscaled' || Boolean(group.scaling?.enabled)
}

export function isGroupCapacityDraining(group: GroupListItem): boolean {
  const drain = group.scaling?.capacityDrain
  if (drain && typeof drain.startedAt === 'string' && drain.startedAt.length > 0) {
    return true
  }
  // Fallback when live panel events omit capacityDrain but still publish drain holds.
  const msg = group.scaling?.lastScaleEvent?.message ?? ''
  if (!msg) return false
  if (/Capacity drain complete/i.test(msg) || /Capacity drain cancelled/i.test(msg)) {
    return false
  }
  return /Capacity drain/i.test(msg)
}

export function isGroupHealCircuitOpen(group: GroupListItem): boolean {
  const scaling = group.scaling as { healCircuitOpen?: boolean } | undefined
  return scaling?.healCircuitOpen === true
}

export function groupStatusBadgeVariant(
  status: string,
): 'default' | 'secondary' | 'destructive' | 'outline' {
  if (status === 'active') return 'default'
  if (status === 'scaling') return 'secondary'
  if (status === 'error') return 'destructive'
  return 'outline'
}

/** Numbers counted from the live server list, per group. */
export interface GroupLiveStats {
  serverCount: number
  unhealthyCount: number
  runningCount: number
  playerCount: number
}

/** True when the group should be serving players but none of its servers is running. */
export function hasNoRunningServer(
  group: GroupListItem,
  serverCount: number,
  runningCount: number | undefined,
): boolean {
  if (runningCount === undefined || runningCount > 0) return false
  if (normalizeGroupStatus(group.status) === 'paused') return false
  return serverCount > 0 || (isGroupAutoscaled(group) && (group.scaling?.minInstances ?? 0) > 0)
}

/** Tone of the status label. "Active" is only green while the group really works. */
export function groupBadgeTone(
  group: GroupListItem,
  unhealthyCount: number,
  noRunningServer: boolean,
): StatusTone {
  const tone = groupStatusToTone(normalizeGroupStatus(group.status))
  if (tone !== 'live') return tone
  if (unhealthyCount > 0) return 'fault'
  if (noRunningServer || isGroupHealCircuitOpen(group)) return 'warn'
  return tone
}

export function groupStatusToTone(status: string): StatusTone {
  if (status === 'active') return 'live'
  if (status === 'scaling') return 'active'
  if (status === 'error') return 'fault'
  return 'neutral'
}

export function groupRowStatus(
  group: GroupListItem,
  unhealthyCount: number,
  noRunningServer = false,
): LedgerRowStatus {
  const status = normalizeGroupStatus(group.status)
  if (status === 'error' || unhealthyCount > 0 || group.templateDrift?.templateEmpty) {
    return 'fault'
  }
  if (
    noRunningServer ||
    isGroupCapacityDraining(group) ||
    isGroupHealCircuitOpen(group) ||
    group.templateDrift?.detected ||
    (group.templateSync != null && !group.templateSync.ready)
  ) {
    return 'warn'
  }
  if (status === 'scaling' || group.templateDrift?.rolloutActive) {
    return 'active'
  }
  if (status === 'active') {
    return 'live'
  }
  return 'muted'
}

export function formatGroupMemory(group: GroupListItem): string {
  const mem = (group.serverConfig as { memory?: number } | undefined)?.memory
  if (typeof mem !== 'number' || !Number.isFinite(mem) || mem <= 0) return '—'
  return formatMemoryMiB(mem)
}

export function formatGroupScalingBounds(group: GroupListItem): string {
  if (!group.scaling?.enabled) return 'Off'
  if (
    typeof group.scaling.minInstances === 'number' ||
    typeof group.scaling.maxInstances === 'number'
  ) {
    return `${group.scaling.minInstances ?? '—'} – ${group.scaling.maxInstances ?? '—'}`
  }
  return '—'
}

export function isGroupMemberDisplayUnhealthy(server: {
  status?: unknown
  statusRaw?: string
  liveStatus?: unknown
  liveStatusRaw?: string
}): boolean {
  const desired = desiredStatusKey(server)
  if (desired === 'crashed' || desired === 'error') return true
  // Mid-restart live status collapses to STOPPED while desired stays RESTARTING.
  if (TRANSITIONAL_DESIRED.has(desired)) return false
  return UNHEALTHY_MEMBER_STATUSES.has(getServerDisplayStatus(server))
}

export function countUnhealthyGroupMembers(
  servers: Array<{
    groupId?: string | null
    status?: unknown
    statusRaw?: string
    liveStatus?: unknown
    liveStatusRaw?: string
  }>,
  groupId: string,
): number {
  let count = 0
  for (const server of servers) {
    if (server.groupId !== groupId) continue
    if (isGroupMemberDisplayUnhealthy(server)) count += 1
  }
  return count
}

export function unhealthyMembersLabel(count: number): string {
  if (count <= 0) return ''
  if (count === 1) return '1 unhealthy'
  return `${count} unhealthy`
}

export function isForbiddenHttpError(error: unknown): boolean {
  if (!error || typeof error !== 'object') return false
  if ('response' in error) {
    return (error as { response?: { status?: number } }).response?.status === 403
  }
  if ('status' in error) {
    return (error as { status?: number }).status === 403
  }
  return false
}

export function extractErrorRequestId(error: unknown): string | undefined {
  if (!error || typeof error !== 'object') return undefined
  return (error as { response?: { data?: { error?: { requestId?: string } } } }).response?.data
    ?.error?.requestId
}
