import type { JobData, RestServerGroup, Server as CloudServer } from '@aelion/shared'
import {
  JobStatus,
  ServerStatus,
  isProvisioningServerStatus,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
} from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import type { LedgerRowStatus, StatusTone } from '@/ui'
import type { TelemetryRange } from '@/lib/format-date'
import {
  getNodeHostDisk,
  getNodeHostMemory,
  getNodeMemoryWarningThreshold,
  type HostResourceUsage,
} from '@/lib/node-capacity'
import {
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  type NormalizedServer,
} from '@/lib/server-normalize'
import { getServerSoftwareLabel } from '@/lib/runtime-options'
import {
  PROBLEM_SERVER_STATUSES,
  buildWorkloadHealthIssues,
  countErrorGroups,
} from '@/lib/workload-health'

export { PROBLEM_SERVER_STATUSES }

export type PlatformStatusLabel = 'Operational' | 'Attention needed' | 'Degraded'

export interface AttentionItem {
  id: string
  message: string
  href?: string
  actionLabel?: string
  severity: 'critical' | 'warning'
  onAction?: () => void
}

export interface AuditLogRow {
  id: string
  action: string
  resource: string
  resourceId?: string
  username?: string
  details?: Record<string, unknown>
  createdAt?: string
  timestamp?: string
}

export interface HostMemorySummary {
  total: number
  used: number | null
  available: number | null
  usedPercent: number | null
}

export interface AttentionItemsParams {
  servers?: NormalizedServer<CloudServer>[]
  groups?: RestServerGroup[]
  nodes?: NodeApiResponse[]
  jobs?: JobData[]
  onlineNodes: number
  lockedNodes: number
  memoryPercent: number
  memoryWarningAt: number
  memoryCriticalAt: number
  hostMemory: HostMemorySummary | null
  diskPercent: number
  canReadNodes: boolean
  canReadJobs: boolean
  canReadGroups: boolean
}

export function getPlatformStatus(params: {
  onlineNodes: number
  totalNodes: number
  memoryPercent: number
  hostMemoryPercent?: number | null
  memoryWarningAt?: number
  memoryCriticalAt?: number
  crashedCount: number
  errorGroupCount?: number
  hasNodeData: boolean
}): {
  label: PlatformStatusLabel
  stripStatus: 'healthy' | 'warning' | 'degraded' | 'unhealthy'
  issues: string[]
} {
  const issues: string[] = []
  const {
    onlineNodes,
    totalNodes,
    memoryPercent,
    hostMemoryPercent,
    memoryWarningAt = 85,
    memoryCriticalAt = 95,
    crashedCount,
    errorGroupCount = 0,
    hasNodeData,
  } = params

  if (crashedCount > 0) {
    issues.push(`${crashedCount} server${crashedCount === 1 ? '' : 's'} crashed or in error`)
  }

  if (errorGroupCount > 0) {
    issues.push(
      `${errorGroupCount} server group${errorGroupCount === 1 ? '' : 's'} unhealthy`,
    )
  }

  if (hasNodeData && totalNodes > 0) {
    const offlineNodes = totalNodes - onlineNodes
    if (offlineNodes > 0) {
      issues.push(`${offlineNodes} of ${totalNodes} nodes offline`)
    }
  }

  if (memoryPercent >= memoryCriticalAt) {
    issues.push(`Memory allocation critical (${memoryPercent.toFixed(0)}%)`)
  } else if (memoryPercent >= memoryWarningAt) {
    issues.push(`Memory allocation elevated (${memoryPercent.toFixed(0)}%)`)
  }

  if (hostMemoryPercent != null && hostMemoryPercent >= memoryCriticalAt) {
    issues.push(`Host memory critical (${hostMemoryPercent.toFixed(0)}%)`)
  } else if (hostMemoryPercent != null && hostMemoryPercent >= memoryWarningAt) {
    issues.push(`Host memory elevated (${hostMemoryPercent.toFixed(0)}%)`)
  }

  if (crashedCount > 0 || errorGroupCount > 0) {
    return { label: 'Degraded', stripStatus: 'unhealthy', issues }
  }

  const nodeRatio = hasNodeData && totalNodes > 0 ? onlineNodes / totalNodes : 1
  const memCritical =
    memoryPercent >= memoryCriticalAt
    || (hostMemoryPercent != null && hostMemoryPercent >= memoryCriticalAt)
  const memWarn =
    memoryPercent >= memoryWarningAt
    || (hostMemoryPercent != null && hostMemoryPercent >= memoryWarningAt)

  if (nodeRatio < 0.5 || memCritical) {
    return { label: 'Degraded', stripStatus: 'degraded', issues }
  }

  if (nodeRatio < 1 || memWarn) {
    return { label: 'Attention needed', stripStatus: 'warning', issues }
  }

  return { label: 'Operational', stripStatus: 'healthy', issues }
}

function auditResourceName(log: AuditLogRow): string {
  const resource = log.resource?.replace(/_/g, ' ') || 'resource'
  if (typeof log.details?.name === 'string') return log.details.name
  if (typeof log.details?.serverName === 'string') return log.details.serverName
  if (log.resourceId) return `${resource} ${log.resourceId.slice(0, 8)}`
  return resource
}

export function formatAuditMessage(log: AuditLogRow): string {
  const action = log.action?.replace(/_/g, ' ') || 'updated'
  return `${action}: ${auditResourceName(log)}`
}

export function openAdminTab(tab: string) {
  if (typeof window !== 'undefined') {
    sessionStorage.setItem('settings-tab', tab)
  }
}

function aggregateHostResource(
  nodes: NodeApiResponse[] | undefined,
  getter: (node: NodeApiResponse) => HostResourceUsage | null,
): HostMemorySummary | null {
  if (!nodes?.length) return null
  let total = 0
  let used = 0
  let withTotal = 0
  let withUsage = 0
  for (const node of nodes) {
    const host = getter(node)
    if (!host) continue
    total += host.total
    withTotal += 1
    if (host.used != null) {
      used += host.used
      withUsage += 1
    }
  }
  if (withTotal === 0 || total <= 0) return null
  return {
    total,
    used: withUsage > 0 ? used : null,
    available: withUsage > 0 ? Math.max(0, total - used) : null,
    usedPercent: withUsage > 0 ? (used / total) * 100 : null,
  }
}

export function computeHostMemory(nodes: NodeApiResponse[] | undefined): HostMemorySummary | null {
  return aggregateHostResource(nodes, getNodeHostMemory)
}

export function computeHostDisk(nodes: NodeApiResponse[] | undefined): HostMemorySummary | null {
  return aggregateHostResource(nodes, getNodeHostDisk)
}

function pushMemoryAttentionItems(
  items: AttentionItem[],
  params: Pick<
    AttentionItemsParams,
    'memoryPercent' | 'memoryWarningAt' | 'memoryCriticalAt' | 'hostMemory' | 'canReadNodes'
  >,
) {
  const { memoryPercent, memoryWarningAt, memoryCriticalAt, hostMemory, canReadNodes } = params
  const nodesHref = canReadNodes ? '/nodes' : undefined

  if (memoryPercent >= memoryCriticalAt) {
    items.push({
      id: 'memory-critical',
      message: `Memory allocation critical (${memoryPercent.toFixed(0)}% of allocatable)`,
      href: nodesHref,
      severity: 'critical',
    })
  } else if (memoryPercent >= memoryWarningAt) {
    items.push({
      id: 'memory-high',
      message: `Memory allocation elevated (${memoryPercent.toFixed(0)}% of allocatable)`,
      href: nodesHref,
      severity: 'warning',
    })
  }

  const hostPercent = hostMemory?.usedPercent
  if (hostPercent != null && hostPercent >= memoryCriticalAt) {
    items.push({
      id: 'host-memory-critical',
      message: `Host memory critical (${hostPercent.toFixed(0)}% used)`,
      href: nodesHref,
      severity: 'critical',
    })
  } else if (hostPercent != null && hostPercent >= memoryWarningAt) {
    items.push({
      id: 'host-memory-high',
      message: `Host memory elevated (${hostPercent.toFixed(0)}% used)`,
      href: nodesHref,
      severity: 'warning',
    })
  }
}

export function buildAttentionItems(params: AttentionItemsParams): AttentionItem[] {
  const {
    servers,
    groups,
    nodes,
    jobs,
    onlineNodes,
    lockedNodes,
    memoryPercent,
    memoryWarningAt,
    memoryCriticalAt,
    hostMemory,
    diskPercent,
    canReadNodes,
    canReadJobs,
    canReadGroups,
  } = params

  const items: AttentionItem[] = []

  for (const issue of buildWorkloadHealthIssues({
    servers,
    groups: canReadGroups ? groups : undefined,
  })) {
    items.push({
      id: issue.id,
      message: issue.description
        ? `${issue.title}: ${issue.description}`
        : issue.title,
      href: issue.href,
      actionLabel: 'View',
      severity: issue.type === 'critical' ? 'critical' : 'warning',
    })
  }

  const offlineNodes = (nodes?.length ?? 0) - onlineNodes
  if (canReadNodes && offlineNodes > 0) {
    items.push({
      id: 'nodes-offline',
      message: `${offlineNodes} of ${nodes?.length} nodes offline`,
      href: '/nodes',
      actionLabel: 'View nodes',
      severity: 'warning',
    })
  }

  if (canReadNodes && lockedNodes > 0) {
    items.push({
      id: 'nodes-locked',
      message: `${lockedNodes} node${lockedNodes === 1 ? '' : 's'} locked (auth failures)`,
      href: '/nodes',
      actionLabel: 'Inspect',
      severity: 'critical',
    })
  }

  const restarting = servers?.filter((s) => getServerDisplayStatus(s) === ServerStatus.RESTARTING) ?? []
  if (restarting.length > 0) {
    items.push({
      id: 'restarting',
      message: `${restarting.length} server${restarting.length === 1 ? '' : 's'} pending restart`,
      href: `/servers/${restarting[0].id}`,
      actionLabel: 'View',
      severity: 'warning',
    })
  }

  const provisioning =
    servers?.filter((s) => isProvisioningServerStatus(getServerDisplayStatus(s), getServerDisplayStatusRaw(s))) ?? []
  if (provisioning.length > 0) {
    items.push({
      id: 'provisioning',
      message: `${provisioning.length} server${provisioning.length === 1 ? '' : 's'} still provisioning`,
      href: `/servers/${provisioning[0].id}`,
      actionLabel: 'View',
      severity: 'warning',
    })
  }

  pushMemoryAttentionItems(items, {
    memoryPercent,
    memoryWarningAt,
    memoryCriticalAt,
    hostMemory,
    canReadNodes,
  })

  if (diskPercent >= 90) {
    items.push({
      id: 'disk-high',
      message: `Disk allocation high (${diskPercent.toFixed(0)}%)`,
      href: canReadNodes ? '/nodes' : undefined,
      severity: 'warning',
    })
  }

  const failedJobs = jobs?.filter((j) => j.status === JobStatus.FAILED).slice(0, 3) ?? []
  if (canReadJobs && failedJobs.length > 0) {
    items.push({
      id: 'jobs-failed',
      message: `${failedJobs.length} recently failed job${failedJobs.length === 1 ? '' : 's'}`,
      href: '/admin',
      actionLabel: 'View jobs',
      severity: 'warning',
      onAction: () => openAdminTab('jobs'),
    })
  }

  return items
}

export function buildAttentionHealthyDetail(
  canReadNodes: boolean,
  canReadServers: boolean,
  nodes: NodeApiResponse[] | undefined,
  servers: NormalizedServer<CloudServer>[] | undefined,
  canReadGroups = false,
  groups?: RestServerGroup[],
): string {
  const parts: string[] = []
  if (canReadNodes && (nodes?.length ?? 0) > 0) {
    parts.push('all nodes connected')
  }
  if (canReadServers && (servers?.length ?? 0) > 0) {
    parts.push('all servers healthy')
  }
  if (canReadGroups && (groups?.length ?? 0) > 0 && countErrorGroups(groups) === 0) {
    parts.push('all groups healthy')
  }
  if (parts.length === 0) return 'Nothing currently requires attention'
  if (parts.length === 1) return `${parts[0][0].toUpperCase()}${parts[0].slice(1)}`
  if (parts.length === 2) {
    return `${parts[0][0].toUpperCase()}${parts[0].slice(1)} and ${parts[1]}`
  }
  return `${parts[0][0].toUpperCase()}${parts[0].slice(1)}, ${parts.slice(1, -1).join(', ')}, and ${parts[parts.length - 1]}`
}

export function rankServerForOverview(s: NormalizedServer<CloudServer>): number {
  const st = getServerDisplayStatus(s)
  if (PROBLEM_SERVER_STATUSES.has(st)) return 0
  if (st === ServerStatus.STARTING || st === ServerStatus.RESTARTING) return 1
  if (st === ServerStatus.RUNNING) return 2
  return 3
}

export function getMemoryThresholds(nodes: NodeApiResponse[] | undefined): {
  memoryWarningAt: number
  memoryCriticalAt: number
} {
  const memoryWarningAt = nodes?.length
    ? Math.min(...nodes.map((n) => getNodeMemoryWarningThreshold(n)))
    : 85
  return { memoryWarningAt, memoryCriticalAt: Math.min(95, memoryWarningAt + 10) }
}

export function buildSoftwareBreakdown(servers: NormalizedServer<CloudServer>[] | undefined) {
  if (!servers?.length) return []
  const counts = new Map<string, number>()
  for (const s of servers) {
    const key = typeof s.software === 'number'
      ? getServerSoftwareLabel(s.software)
      : getServerSoftwareLabel(serverSoftwareFromJSON(serverSoftwareToJSON(s.software as never)))
    counts.set(key, (counts.get(key) || 0) + 1)
  }
  return [...counts.entries()].sort((a, b) => b[1] - a[1])
}

export function buildStateBreakdown(counts: {
  runningServers: number
  stoppedServers: number
  startingServers: number
  crashedServers: number
}) {
  return [
    { label: 'Running', count: counts.runningServers },
    { label: 'Stopped', count: counts.stoppedServers },
    { label: 'Transitioning', count: counts.startingServers },
    { label: 'Failed', count: counts.crashedServers },
  ].filter((r) => r.count > 0)
}

export function buildServersPerNode(
  servers: NormalizedServer<CloudServer>[] | undefined,
  nodeNameById: Map<string, string>,
) {
  if (!servers?.length) return []
  const counts = new Map<string, number>()
  for (const s of servers) {
    const id = s.nodeId || 'unassigned'
    counts.set(id, (counts.get(id) || 0) + 1)
  }
  return [...counts.entries()]
    .map(([id, count]) => ({
      id,
      name: id === 'unassigned' ? 'Unassigned' : nodeNameById.get(id) || id.slice(0, 8),
      count,
    }))
    .sort((a, b) => b.count - a.count)
    .slice(0, 6)
}

export function mapServerStatusToLedgerStatus(
  server: NormalizedServer<CloudServer>,
): LedgerRowStatus {
  const status = getServerDisplayStatus(server)
  if (PROBLEM_SERVER_STATUSES.has(status)) return 'fault'
  if (
    status === ServerStatus.STARTING
    || status === ServerStatus.RESTARTING
    || status === ServerStatus.STOPPING
  ) {
    return 'active'
  }
  if (status === ServerStatus.RUNNING) return 'live'
  return 'muted'
}

export function mapServerStatusToTone(server: NormalizedServer<CloudServer>): StatusTone {
  const ledger = mapServerStatusToLedgerStatus(server)
  return ledger === 'muted' ? 'neutral' : ledger
}

export function formatDeltaBaseline(
  latest: number,
  average: number,
  range: TelemetryRange,
): string | undefined {
  if (!Number.isFinite(latest) || !Number.isFinite(average) || average <= 0) {
    return undefined
  }
  const pct = ((latest - average) / average) * 100
  const sign = pct >= 0 ? '+' : ''
  const baseline = range === '7d' ? '7d avg' : `${range} avg`
  return `${sign}${pct.toFixed(1)}% vs ${baseline}`
}
