import type { RestGroupScaleEvent, RestServerGroup, ScalingMetric } from '@aelion/shared'
import {
  groupStatusToJSON,
  scalingMetricToJSON,
  ServerStatus,
  serverStatusToJSON,
} from '@aelion/shared'
import { getServerDisplayStatus } from '@/lib/server-normalize'

export type GroupListItem = RestServerGroup

const UNHEALTHY_MEMBER_STATUSES = new Set<ServerStatus>([
  ServerStatus.CRASHED,
  ServerStatus.ERROR,
  ServerStatus.STOPPED,
])

/** Desired lifecycle transitions - match backend isGroupMemberUnhealthy. */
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
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return date.toLocaleString()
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
