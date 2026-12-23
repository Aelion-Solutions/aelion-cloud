import {
  ServerManagementType,
  ServerStatus,
  isProvisioningServerStatus,
} from '@aelion/shared'
import { getServerDisplayStatus } from '@/lib/server-normalize'

export const MULTI_CONSOLE_MAX_SERVERS = 20

export type BulkLifecycleAction = 'start' | 'stop' | 'restart'
export type BulkAction = BulkLifecycleAction | 'delete' | 'console'

export type BulkSkipReason = 'group-managed' | 'wrong-status' | 'provisioning'

export interface BulkServerRef {
  id: string
  name: string
  managementType?: unknown
  status?: unknown
  statusRaw?: string
  liveStatus?: unknown
  liveStatusRaw?: string
}

export interface BulkSkip {
  server: BulkServerRef
  reason: BulkSkipReason
}

export interface BulkClassification<T extends BulkServerRef = BulkServerRef> {
  eligible: T[]
  skipped: BulkSkip[]
}

function isGroupManaged(server: BulkServerRef): boolean {
  return server.managementType === ServerManagementType.GROUP
}

function isProvisioning(server: BulkServerRef): boolean {
  return isProvisioningServerStatus(
    typeof server.status === 'number' || typeof server.status === 'string'
      ? (server.status as ServerStatus | string)
      : ServerStatus.STOPPED,
    server.statusRaw,
  )
}

function displayStatus(server: BulkServerRef): ServerStatus {
  return getServerDisplayStatus(server)
}

export function canBulkStart(server: BulkServerRef): boolean {
  if (isProvisioning(server)) return false
  const status = displayStatus(server)
  if (isGroupManaged(server)) {
    return status === ServerStatus.CRASHED || status === ServerStatus.ERROR
  }
  return (
    status === ServerStatus.STOPPED
    || status === ServerStatus.CRASHED
    || status === ServerStatus.ERROR
  )
}

export function canBulkStop(server: BulkServerRef): boolean {
  if (isProvisioning(server) || isGroupManaged(server)) return false
  return displayStatus(server) === ServerStatus.RUNNING
}

export function canBulkRestart(server: BulkServerRef): boolean {
  if (isProvisioning(server)) return false
  return displayStatus(server) === ServerStatus.RUNNING
}

export function canBulkDelete(server: BulkServerRef): boolean {
  if (isProvisioning(server)) return false
  return !isGroupManaged(server)
}

export function canBulkConsole(server: BulkServerRef): boolean {
  if (isProvisioning(server)) return false
  return displayStatus(server) === ServerStatus.RUNNING
}

function eligibilityFor(action: BulkAction, server: BulkServerRef): boolean {
  switch (action) {
    case 'start':
      return canBulkStart(server)
    case 'stop':
      return canBulkStop(server)
    case 'restart':
      return canBulkRestart(server)
    case 'delete':
      return canBulkDelete(server)
    case 'console':
      return canBulkConsole(server)
    default:
      return false
  }
}

function skipReasonFor(action: BulkAction, server: BulkServerRef): BulkSkipReason {
  if (isProvisioning(server)) return 'provisioning'
  if (
    (action === 'stop' || action === 'delete')
    && isGroupManaged(server)
  ) {
    return 'group-managed'
  }
  if (action === 'start' && isGroupManaged(server) && !canBulkStart(server)) {
    return 'wrong-status'
  }
  return 'wrong-status'
}

export function classifyBulkTargets<T extends BulkServerRef>(
  servers: T[],
  action: BulkAction,
): BulkClassification<T> {
  const eligible: T[] = []
  const skipped: BulkSkip[] = []

  for (const server of servers) {
    if (eligibilityFor(action, server)) {
      eligible.push(server)
    } else {
      skipped.push({ server, reason: skipReasonFor(action, server) })
    }
  }

  return { eligible, skipped }
}

export function countSkipReasons(skipped: BulkSkip[]): Record<BulkSkipReason, number> {
  const counts: Record<BulkSkipReason, number> = {
    'group-managed': 0,
    'wrong-status': 0,
    provisioning: 0,
  }
  for (const item of skipped) {
    counts[item.reason] += 1
  }
  return counts
}

const ACTION_PAST: Record<BulkLifecycleAction | 'delete', string> = {
  start: 'Started',
  stop: 'Stopped',
  restart: 'Restarted',
  delete: 'Deleted',
}

const ACTION_FAIL: Record<BulkLifecycleAction | 'delete', string> = {
  start: 'start',
  stop: 'stop',
  restart: 'restart',
  delete: 'delete',
}

export function formatBulkSummaryToast(params: {
  action: BulkLifecycleAction | 'delete'
  succeeded: number
  failed: number
  skipped: BulkSkip[]
}): string {
  const { action, succeeded, failed, skipped } = params
  const parts: string[] = []

  if (succeeded > 0) {
    parts.push(`${ACTION_PAST[action]} ${succeeded}`)
  } else if (failed === 0 && skipped.length > 0) {
    parts.push(`No servers eligible to ${ACTION_FAIL[action]}`)
  } else if (succeeded === 0 && failed === 0) {
    parts.push(`No servers to ${ACTION_FAIL[action]}`)
  }

  if (failed > 0) {
    parts.push(`failed ${failed}`)
  }

  const reasons = countSkipReasons(skipped)
  const skipParts: string[] = []
  if (reasons['group-managed'] > 0) {
    skipParts.push(`${reasons['group-managed']} group-managed`)
  }
  if (reasons.provisioning > 0) {
    skipParts.push(`${reasons.provisioning} provisioning`)
  }
  if (reasons['wrong-status'] > 0) {
    skipParts.push(`${reasons['wrong-status']} wrong status`)
  }
  if (skipParts.length > 0) {
    parts.push(`skipped ${skipped.length} (${skipParts.join(', ')})`)
  }

  return parts.join(' · ')
}

export type BulkToastLevel = 'success' | 'error' | 'message'

/** Choose toast severity so total failure is not shown as success. */
export function bulkSummaryToastLevel(params: {
  succeeded: number
  failed: number
}): BulkToastLevel {
  if (params.succeeded === 0 && params.failed > 0) return 'error'
  if (params.failed > 0) return 'message'
  if (params.succeeded > 0) return 'success'
  return 'message'
}

export function bulkActionDisabledReason(
  action: BulkAction,
  classification: BulkClassification,
): string | null {
  if (classification.eligible.length > 0) return null
  const reasons = countSkipReasons(classification.skipped)
  if (reasons['group-managed'] > 0 && reasons['group-managed'] === classification.skipped.length) {
    return 'All selected are group-managed'
  }
  if (reasons.provisioning > 0 && reasons.provisioning === classification.skipped.length) {
    return 'All selected are still provisioning'
  }
  if (action === 'console') {
    return 'No selected servers are running'
  }
  return `No selected servers can ${action}`
}

export function pruneSelectedIds(
  selectedIds: Set<string>,
  availableIds: Iterable<string>,
): Set<string> {
  const available = new Set(availableIds)
  const next = new Set<string>()
  for (const id of selectedIds) {
    if (available.has(id)) next.add(id)
  }
  return next
}

export function selectAllVisibleIds(visibleServers: { id: string }[]): Set<string> {
  return new Set(visibleServers.map((server) => server.id))
}

export function capMultiConsoleIds(ids: string[]): {
  ids: string[]
  truncated: number
} {
  if (ids.length <= MULTI_CONSOLE_MAX_SERVERS) {
    return { ids, truncated: 0 }
  }
  return {
    ids: ids.slice(0, MULTI_CONSOLE_MAX_SERVERS),
    truncated: ids.length - MULTI_CONSOLE_MAX_SERVERS,
  }
}
