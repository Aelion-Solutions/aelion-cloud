import {
  serverStatusFromJSON,
  serverManagementTypeFromJSON,
  serverTypeFromJSON,
  serverSoftwareFromJSON,
  ServerStatus,
  serverStatusToJSON,
} from '@aelion/shared'

type ServerLike = {
  status: unknown
  liveStatus?: unknown
  managementType?: unknown
  type?: unknown
  software?: unknown
}

export type NormalizedServer<T extends ServerLike> = T & {
  /** Original DB desired status string (e.g. provisioning) preserved for display. */
  statusRaw: string
  /** Computed runtime status string from API when available. */
  liveStatusRaw?: string
}

export function normalizeServerFromApi<T extends ServerLike>(server: T): NormalizedServer<T> {
  const statusRaw = typeof server.status === 'string' ? server.status : 'stopped'
  const liveStatusRaw = typeof server.liveStatus === 'string' ? server.liveStatus : undefined
  const normalized: ServerLike = { ...server }

  if (typeof server.status === 'string') {
    normalized.status = serverStatusFromJSON(server.status)
  }

  if (liveStatusRaw) {
    normalized.liveStatus = serverStatusFromJSON(liveStatusRaw)
  }

  if (typeof server.managementType === 'string') {
    normalized.managementType = serverManagementTypeFromJSON(server.managementType)
  }

  if (typeof server.type === 'string') {
    normalized.type = serverTypeFromJSON(server.type)
  }

  if (typeof server.software === 'string') {
    normalized.software = serverSoftwareFromJSON(server.software)
  }

  return {
    ...(normalized as T),
    statusRaw,
    liveStatusRaw,
  }
}

const DESIRED_PASSTHROUGH = new Set(['provisioning', 'error'])

function isDesiredPassthrough(statusRaw: string | undefined): boolean {
  if (!statusRaw) return false
  return DESIRED_PASSTHROUGH.has(statusRaw) || DESIRED_PASSTHROUGH.has(statusRaw.toLowerCase())
}

/** The process of a booting server exists before the server is ready, so it is not running yet. */
function isStillBooting(server: {
  statusRaw?: string
  liveStatus?: unknown
  liveStatusRaw?: string
}): boolean {
  if (server.statusRaw?.toLowerCase() !== 'starting') return false
  return (
    server.liveStatus === ServerStatus.RUNNING || server.liveStatusRaw?.toLowerCase() === 'running'
  )
}

export function getServerDisplayStatus(
  server: {
    status?: unknown
    statusRaw?: string
    liveStatus?: unknown
    liveStatusRaw?: string
  },
): ServerStatus {
  // Desired provisioning/error badges win over live status (product convention).
  if (isDesiredPassthrough(server.statusRaw)) {
    return serverStatusFromJSON(server.statusRaw!)
  }

  if (isStillBooting(server)) {
    return ServerStatus.STARTING
  }

  if (typeof server.liveStatus === 'number') {
    return server.liveStatus as ServerStatus
  }

  if (server.liveStatusRaw) {
    return serverStatusFromJSON(server.liveStatusRaw)
  }

  if (typeof server.status === 'number') {
    return server.status as ServerStatus
  }

  if (server.statusRaw) {
    return serverStatusFromJSON(server.statusRaw)
  }

  if (typeof server.status === 'string') {
    return serverStatusFromJSON(server.status)
  }

  return ServerStatus.STOPPED
}

export function getServerDisplayStatusRaw(
  server: {
    status?: unknown
    statusRaw?: string
    liveStatusRaw?: string
  },
): string {
  if (isDesiredPassthrough(server.statusRaw)) {
    return server.statusRaw!.toLowerCase()
  }

  if (isStillBooting(server)) {
    return 'starting'
  }

  if (server.liveStatusRaw) {
    return server.liveStatusRaw
  }

  if (server.statusRaw) {
    return server.statusRaw
  }

  if (typeof server.status === 'number') {
    return serverStatusToJSON(server.status as ServerStatus)
  }

  if (typeof server.status === 'string') {
    return server.status
  }

  return 'stopped'
}

/** Apply a panel/daemon status event to both desired and live display fields. */
export function patchServerDesiredStatus<T extends NormalizedServer<ServerLike>>(
  server: T,
  status: ServerStatus,
): T {
  const statusRaw = serverStatusToJSON(status)
  return {
    ...server,
    status,
    statusRaw,
    liveStatus: status,
    liveStatusRaw: statusRaw,
  }
}

export function normalizeServersFromApi<T extends ServerLike>(servers: T[] | null | undefined): NormalizedServer<T>[] {
  return (servers || []).map(normalizeServerFromApi)
}

