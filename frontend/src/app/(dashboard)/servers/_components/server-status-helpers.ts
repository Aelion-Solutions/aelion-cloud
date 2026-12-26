import { ServerStatus } from '@aelion/shared'
import type { ContextRailItemStatus, LedgerRowStatus, StatusTone } from '@/ui'

export interface ServerStatusVisual {
  railStatus: ContextRailItemStatus
  rowStatus: LedgerRowStatus
  markTone: StatusTone
  degradedLabel?: string
}

/**
 * Maps Aelion ServerStatus + raw string status onto canonical Vantage V2 visual semantics.
 * Degraded states emit a concise non-color word (`Fault` / `Drain`) so status is never color-only.
 */
export function getServerStatusVisual(
  status: ServerStatus,
  statusRaw?: string,
): ServerStatusVisual {
  const raw = (statusRaw ?? '').toLowerCase()
  if (raw === 'provisioning' || status === ServerStatus.PROVISIONING) {
    return { railStatus: 'active', rowStatus: 'active', markTone: 'active' }
  }
  if (raw === 'draining') {
    return {
      railStatus: 'warn',
      rowStatus: 'warn',
      markTone: 'warn',
      degradedLabel: 'Drain',
    }
  }

  switch (status) {
    case ServerStatus.RUNNING:
      return { railStatus: 'live', rowStatus: 'live', markTone: 'live' }
    case ServerStatus.STARTING:
    case ServerStatus.RESTARTING:
      return { railStatus: 'active', rowStatus: 'active', markTone: 'active' }
    case ServerStatus.STOPPING:
      return {
        railStatus: 'warn',
        rowStatus: 'warn',
        markTone: 'warn',
        degradedLabel: 'Drain',
      }
    case ServerStatus.CRASHED:
    case ServerStatus.ERROR:
      return {
        railStatus: 'fault',
        rowStatus: 'fault',
        markTone: 'fault',
        degradedLabel: 'Fault',
      }
    case ServerStatus.STOPPED:
    default:
      return { railStatus: 'muted', rowStatus: 'muted', markTone: 'neutral' }
  }
}
