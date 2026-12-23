import {
  ServerStatus,
  groupStatusToJSON,
  type RestServerGroup,
} from '@aelion/shared'
import { getServerDisplayStatus, type NormalizedServer } from '@/lib/server-normalize'
import type { Server as CloudServer } from '@aelion/shared'
import {
  countUnhealthyGroupMembers,
  isGroupAutoscaled,
  normalizeGroupStatus,
} from '@/app/(dashboard)/groups/_components/group-helpers'

export const PROBLEM_SERVER_STATUSES = new Set([ServerStatus.CRASHED, ServerStatus.ERROR])

export function isGroupErrorStatus(status: unknown): boolean {
  if (status == null) return false
  if (typeof status === 'string') {
    return status.toLowerCase() === 'error'
  }
  try {
    return groupStatusToJSON(status as Parameters<typeof groupStatusToJSON>[0]) === 'error'
  } catch {
    return false
  }
}

function lastScaleEventAction(group: RestServerGroup): string {
  const scaling = group.scaling as { lastScaleEvent?: { action?: string } } | undefined
  return scaling?.lastScaleEvent?.action?.toLowerCase() ?? ''
}

function countGroupMembers(
  servers: Array<{ groupId?: string | null }> | undefined,
  groupId: string,
): number {
  if (!servers?.length) return 0
  let count = 0
  for (const server of servers) {
    if (server.groupId === groupId) count++
  }
  return count
}

export function countProblemServers(
  servers: Array<{
    status?: unknown
    statusRaw?: string
    liveStatus?: unknown
    liveStatusRaw?: string
  }> | undefined,
): number {
  if (!servers?.length) return 0
  return servers.filter((s) => PROBLEM_SERVER_STATUSES.has(getServerDisplayStatus(s))).length
}

export function countErrorGroups(groups: Array<{ status?: unknown }> | undefined): number {
  if (!groups?.length) return 0
  return groups.filter((g) => isGroupErrorStatus(g.status)).length
}

export interface WorkloadHealthIssue {
  id: string
  type: 'critical' | 'warning'
  title: string
  description: string
  href: string
}

function formatGroupList(groups: RestServerGroup[]): string {
  if (groups.length === 1) {
    return groups[0].name || groups[0].id
  }
  return groups
    .slice(0, 3)
    .map((g) => g.name || g.id.slice(0, 8))
    .join(', ')
    + (groups.length > 3 ? ` +${groups.length - 3} more` : '')
}

/** Shared workload issues for dashboard attention + sidebar health indicator. */
export function buildWorkloadHealthIssues(params: {
  servers?: NormalizedServer<CloudServer>[]
  groups?: RestServerGroup[]
}): WorkloadHealthIssue[] {
  const issues: WorkloadHealthIssue[] = []
  const problemServers = params.servers?.filter((s) =>
    PROBLEM_SERVER_STATUSES.has(getServerDisplayStatus(s)),
  ) ?? []
  if (problemServers.length > 0) {
    const first = problemServers[0]
    issues.push({
      id: 'servers-problem',
      type: 'critical',
      title:
        problemServers.length === 1
          ? 'Server crashed or in error'
          : `${problemServers.length} servers crashed or in error`,
      description:
        problemServers.length === 1
          ? first.name || first.id
          : problemServers
              .slice(0, 3)
              .map((s) => s.name || s.id.slice(0, 8))
              .join(', ')
            + (problemServers.length > 3 ? ` +${problemServers.length - 3} more` : ''),
      href: first ? `/servers/${first.id}` : '/servers',
    })
  }

  const groups = params.groups ?? []
  const servers = params.servers ?? []

  const errorGroups = groups.filter((g) => isGroupErrorStatus(g.status))
  const allMembersUnhealthyGroups = groups.filter((group) => {
    if (!isGroupAutoscaled(group)) return false
    const memberCount = countGroupMembers(servers, group.id)
    if (memberCount === 0) return false
    const unhealthyCount = countUnhealthyGroupMembers(servers, group.id)
    return unhealthyCount === memberCount
  })

  const criticalGroups = [...errorGroups]
  for (const group of allMembersUnhealthyGroups) {
    if (!criticalGroups.some((g) => g.id === group.id)) {
      criticalGroups.push(group)
    }
  }

  if (criticalGroups.length > 0) {
    issues.push({
      id: 'groups-error',
      type: 'critical',
      title:
        criticalGroups.length === 1
          ? 'Server group unhealthy'
          : `${criticalGroups.length} server groups unhealthy`,
      description: formatGroupList(criticalGroups),
      href: '/groups',
    })
  }

  const warningGroups = groups.filter((group) => {
    if (criticalGroups.some((g) => g.id === group.id)) return false
    const action = lastScaleEventAction(group)
    if (action === 'warning') return true
    if (normalizeGroupStatus(group.status) !== 'active') return false
    return countUnhealthyGroupMembers(servers, group.id) > 0
  })

  if (warningGroups.length > 0) {
    const first = warningGroups[0]
    const eventMsg = (first.scaling as { lastScaleEvent?: { message?: string } } | undefined)
      ?.lastScaleEvent?.message
    issues.push({
      id: 'groups-warning',
      type: 'warning',
      title:
        warningGroups.length === 1
          ? 'Server group needs attention'
          : `${warningGroups.length} server groups need attention`,
      description: eventMsg || formatGroupList(warningGroups),
      href: '/groups',
    })
  }

  return issues
}
