import { ServerStatus } from '@aelion/shared'
import { getServerDisplayStatus, getServerDisplayStatusRaw, type NormalizedServer } from '@/lib/server-normalize'

type ServerStatusLike = Pick<
  NormalizedServer<{ status: unknown; liveStatus?: unknown }>,
  'status' | 'statusRaw' | 'liveStatus' | 'liveStatusRaw'
>

export function serverStatusDotClass(status: ServerStatus, statusRaw?: string | null): string {
  if (statusRaw === 'provisioning') return 'bg-[var(--ae-status-active)]'
  switch (status) {
    case ServerStatus.RUNNING:
      return 'bg-[var(--ae-status-live)]'
    case ServerStatus.STOPPED:
      return 'bg-[var(--ae-text-muted)]/50'
    case ServerStatus.STARTING:
    case ServerStatus.STOPPING:
    case ServerStatus.RESTARTING:
      return 'bg-[var(--ae-status-warn)]'
    case ServerStatus.CRASHED:
    case ServerStatus.ERROR:
      return 'bg-[var(--ae-status-fault)]'
    default:
      return 'bg-[var(--ae-text-muted)]/50'
  }
}

export const SERVER_STATUS_DOT: Record<number, string> = {
  [ServerStatus.RUNNING]: 'bg-[var(--ae-status-live)]',
  [ServerStatus.STOPPED]: 'bg-[var(--ae-text-muted)]/50',
  [ServerStatus.STARTING]: 'bg-[var(--ae-status-warn)]',
  [ServerStatus.STOPPING]: 'bg-[var(--ae-status-warn)]',
  [ServerStatus.CRASHED]: 'bg-[var(--ae-status-fault)]',
  [ServerStatus.ERROR]: 'bg-[var(--ae-status-fault)]',
  [ServerStatus.RESTARTING]: 'bg-[var(--ae-status-warn)]',
}

export function serverStatusDotFromRecord(
  status: number,
  statusRaw?: string | null,
): string {
  if (statusRaw === 'provisioning') return 'bg-[var(--ae-status-active)]'
  return SERVER_STATUS_DOT[status] ?? 'bg-[var(--ae-text-muted)]/50'
}

export function serverStatusDotFromServer(server: ServerStatusLike): string {
  const displayStatus = getServerDisplayStatus(server)
  const displayRaw = getServerDisplayStatusRaw(server)
  return serverStatusDotFromRecord(displayStatus, displayRaw)
}

export function formatServerConnectionAddress(server: {
  hostname?: string | null
  port?: number | null
}): string {
  const host = server.hostname?.trim() || 'localhost'
  const port = server.port ?? 25565
  return `${host}:${port}`
}
