import type { ServerStatsPoint } from '@/lib/rpc'

/** Shape of REST `liveStats` on server detail (tps may be null). */
export type ServerLiveStatsSnapshot = {
  serverId: string
  cpu: number
  memory: number
  memoryMax: number
  players: number
  uptime: number
  tps?: number | null
  timestamp: string
}

/** REST snapshots use `tps: null`; RPC points omit missing TPS. */
export function liveStatsToPoint(seed: ServerLiveStatsSnapshot): ServerStatsPoint {
  return {
    serverId: seed.serverId,
    cpu: seed.cpu,
    memory: seed.memory,
    memoryMax: seed.memoryMax,
    players: seed.players,
    uptime: seed.uptime,
    tps: seed.tps ?? undefined,
    timestamp: seed.timestamp,
  }
}

/** Keep the newer of two stats snapshots (by timestamp). */
export function preferNewerLiveStats(
  prev: ServerStatsPoint | null,
  next: ServerStatsPoint,
): ServerStatsPoint {
  if (!prev) return next
  if (new Date(next.timestamp).getTime() > new Date(prev.timestamp).getTime()) {
    return next
  }
  return prev
}

/** Patch lastBootDurationMs when a status event carries a finite boot duration. */
export function withBootDurationFromStatus<T extends { lastBootDurationMs?: number | null }>(
  current: T,
  bootDurationMs: unknown,
): T {
  if (typeof bootDurationMs === 'number' && Number.isFinite(bootDurationMs)) {
    return { ...current, lastBootDurationMs: bootDurationMs }
  }
  return current
}
