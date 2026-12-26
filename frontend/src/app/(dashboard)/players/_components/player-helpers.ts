import type { LivePlayer } from '@/types/api-responses'
import type { StatusTone } from '@/ui'

export type PingQuality = 'Good' | 'Fair' | 'High'

export interface PingPresentation {
  /** Explicit non-color latency readout, e.g. `Good · 24ms`, `Fair · 95ms`, `High · 210ms`, or `—`. */
  label: string
  /** Numeric latency readout without quality prefix, e.g. `24ms` or `—`. */
  msLabel: string
  quality: PingQuality | null
  tone: StatusTone
  available: boolean
}

export function getPingPresentation(pingMs?: number | null): PingPresentation {
  if (pingMs == null || !Number.isFinite(pingMs) || pingMs < 0) {
    return {
      label: '—',
      msLabel: '—',
      quality: null,
      tone: 'neutral',
      available: false,
    }
  }

  const rounded = Math.round(pingMs)
  const msLabel = `${rounded}ms`

  if (rounded < 60) {
    return {
      label: `Good · ${msLabel}`,
      msLabel,
      quality: 'Good',
      tone: 'live',
      available: true,
    }
  }

  if (rounded <= 150) {
    return {
      label: `Fair · ${msLabel}`,
      msLabel,
      quality: 'Fair',
      tone: 'warn',
      available: true,
    }
  }

  return {
    label: `High · ${msLabel}`,
    msLabel,
    quality: 'High',
    tone: 'fault',
    available: true,
  }
}

export function formatConnectedDuration(
  connectedAt?: string | null,
  nowMs: number = Date.now(),
): string {
  if (!connectedAt) return '—'
  const startedMs = Date.parse(connectedAt)
  if (Number.isNaN(startedMs)) return '—'

  const diffSec = Math.max(0, Math.floor((nowMs - startedMs) / 1000))
  if (diffSec < 60) return '<1m'

  const totalMinutes = Math.floor(diffSec / 60)
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60
  if (hours === 0) return `${minutes}m`

  const days = Math.floor(hours / 24)
  const remHours = hours % 24
  if (days === 0) {
    return minutes > 0 ? `${hours}h ${minutes}m` : `${hours}h`
  }

  return remHours > 0 ? `${days}d ${remHours}h` : `${days}d`
}

export function shortUuid(uuid: string): string {
  if (!uuid) return '—'
  return uuid.length > 8 ? `${uuid.slice(0, 8)}…` : uuid
}

export function getPlayerInitials(username: string): string {
  const trimmed = username.trim()
  if (!trimmed) return '?'
  return trimmed.slice(0, 2).toUpperCase()
}

export interface PlayerOverviewStats {
  totalOnline: number
  activeServers: number
  activeGroups: number
  averagePingMs: number | null
}

export function computePlayerStats(
  players: LivePlayer[],
  reportedTotal?: number,
): PlayerOverviewStats {
  const serverIds = new Set<string>()
  const groupIds = new Set<string>()
  let pingSum = 0
  let pingCount = 0

  for (const player of players) {
    if (player.serverId) serverIds.add(player.serverId)
    if (player.groupId) groupIds.add(player.groupId)
    if (typeof player.pingMs === 'number' && Number.isFinite(player.pingMs) && player.pingMs >= 0) {
      pingSum += player.pingMs
      pingCount += 1
    }
  }

  return {
    totalOnline:
      typeof reportedTotal === 'number' && reportedTotal >= players.length
        ? reportedTotal
        : players.length,
    activeServers: serverIds.size,
    activeGroups: groupIds.size,
    averagePingMs: pingCount > 0 ? Math.round(pingSum / pingCount) : null,
  }
}
