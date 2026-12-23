import { ServerStatus } from '@aelion/shared'
import { getServerDisplayStatus, getServerDisplayStatusRaw, type NormalizedServer } from '@/lib/server-normalize'

type ServerStatusLike = Pick<
  NormalizedServer<{ status: unknown; liveStatus?: unknown }>,
  'status' | 'statusRaw' | 'liveStatus' | 'liveStatusRaw'
>

export function serverStatusDotClass(status: ServerStatus, statusRaw?: string | null): string {
  if (statusRaw === 'provisioning') return 'bg-primary'
  switch (status) {
    case ServerStatus.RUNNING:
      return 'bg-success'
    case ServerStatus.STOPPED:
      return 'bg-muted-foreground/50'
    case ServerStatus.STARTING:
    case ServerStatus.STOPPING:
    case ServerStatus.RESTARTING:
      return 'bg-warning'
    case ServerStatus.CRASHED:
    case ServerStatus.ERROR:
      return 'bg-destructive'
    default:
      return 'bg-muted-foreground/50'
  }
}

export const SERVER_STATUS_DOT: Record<number, string> = {
  [ServerStatus.RUNNING]: 'bg-success',
  [ServerStatus.STOPPED]: 'bg-muted-foreground/50',
  [ServerStatus.STARTING]: 'bg-warning',
  [ServerStatus.STOPPING]: 'bg-warning',
  [ServerStatus.CRASHED]: 'bg-destructive',
  [ServerStatus.ERROR]: 'bg-destructive',
  [ServerStatus.RESTARTING]: 'bg-warning',
}

export function serverStatusDotFromRecord(
  status: number,
  statusRaw?: string | null,
): string {
  if (statusRaw === 'provisioning') return 'bg-primary'
  return SERVER_STATUS_DOT[status] ?? 'bg-muted-foreground/50'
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
