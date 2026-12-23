import type { RestProxyRelationRole } from '@aelion/shared'

export type ProxyRole = RestProxyRelationRole

export interface ServerRelationRow {
  id: string
  parentId: string
  childId: string
  role: ProxyRole
  configName: string | null
  registryName: string
  addressOverride: string | null
  address: string
  childName: string
  childStatus: string
  parentName: string
  createdAt: string
}

export interface OccupiedBackend {
  childId: string
  parentId: string
  parentName: string
}

export interface ProxyChildrenPayload {
  children: ServerRelationRow[]
  occupiedBackends: OccupiedBackend[]
}

export interface ServerListItem {
  id: string
  name: string
  software?: string | number
  status?: string
  liveStatus?: string
}

export interface ProxyTabProps {
  serverId: string
  software: import('@aelion/shared').ServerSoftware | string | number | undefined
}

export interface ProxySyncResult {
  count?: number
  activeCount?: number
  /** Present only when the daemon attempted Aero hot-apply; false means it failed. */
  aeroApplied?: boolean
}
