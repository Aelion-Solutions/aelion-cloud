import type { ServerTemplate, TemplateSyncStatus } from '@aelion/shared'
import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt'
import type { LedgerRowStatus } from '@/ui'

export interface EditableTemplate extends ServerTemplate {
  allowedNodeIds: string[]
  revision?: number
}

interface SyncSummary {
  synced: number
  total: number
  outdated: number
  errors: number
  status: 'synced' | 'partial' | 'none'
}

export interface TemplateItemActions {
  onEdit: (template: EditableTemplate) => void
  onManageFiles: (template: EditableTemplate) => void
  onModules: (template: EditableTemplate) => void
  onSync: (templateId: string) => void
  onOpenSyncStatus: (template: EditableTemplate) => void
  onCheckDrift: (template: EditableTemplate) => void
  onDelete: (template: EditableTemplate) => void
  canUpdate?: boolean
  canDelete?: boolean
}

export function getSyncSummary(nodeSync?: TemplateSyncStatus[]): SyncSummary {
  if (!nodeSync || nodeSync.length === 0) {
    return { synced: 0, total: 0, outdated: 0, errors: 0, status: 'none' }
  }
  const synced = nodeSync.filter((ns) => (ns.status as unknown as string) === 'synced').length
  const outdated = nodeSync.filter((ns) => (ns.status as unknown as string) === 'outdated').length
  const errors = nodeSync.filter((ns) => (ns.status as unknown as string) === 'error').length
  const total = nodeSync.length
  return {
    synced,
    total,
    outdated,
    errors,
    status: synced === total ? 'synced' : synced > 0 ? 'partial' : 'none',
  }
}

export function getTemplateStatusTone(isEmpty: boolean, sync: SyncSummary): LedgerRowStatus {
  if (isEmpty || sync.errors > 0) return 'fault'
  if (sync.outdated > 0 || sync.status === 'partial') return 'warn'
  if (sync.status === 'synced') return 'live'
  return 'muted'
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

export function extractRequestId(error: unknown): string | undefined {
  if (!error || typeof error !== 'object') return undefined
  return (error as { response?: { data?: { error?: { requestId?: string } } } }).response?.data
    ?.error?.requestId
}

export function normalizeUpdatedAt(
  value: string | Date | Timestamp | null | undefined,
): string | Date | null | undefined {
  if (value == null) return value
  if (value instanceof Date || typeof value === 'string') return value
  if (typeof value === 'object' && 'seconds' in value) {
    return timestampDate(value as Timestamp)
  }
  return undefined
}

export function formatSoftwareLabel(value: string | number | undefined): string {
  if (value == null) return 'Unknown'
  const text = String(value).replace(/_/g, ' ').trim()
  if (!text) return 'Unknown'
  return text.charAt(0).toUpperCase() + text.slice(1)
}
