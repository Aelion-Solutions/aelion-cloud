import {
  ServerManagementType,
  ServerSoftware,
  serverSoftwareToJSON,
  type RestProxyRelationRole,
  type Server,
} from '@aelion/shared'
import { DEFAULT_PROXY_ROLE } from '@/components/proxy-registration-fields'

export type EditableServer = Server & {
  customJarUrl?: string | null
}

export interface EditServerFormData {
  name: string
  nodeId: string
  proxyServerId: string
  proxyRole: RestProxyRelationRole
  memory: number
  port: number
  maxPlayers: number
  version: string
  customJarUrl: string
  startAfterVersionChange: boolean
}

export function softwareKey(server: EditableServer | null): string {
  if (!server?.software) return serverSoftwareToJSON(ServerSoftware.PAPER)
  return typeof server.software === 'string'
    ? server.software
    : serverSoftwareToJSON(server.software)
}

export function isGroupManaged(server: EditableServer | null): boolean {
  return server?.managementType === ServerManagementType.GROUP
}

export function getInitialServerFormData(server: EditableServer | null): EditServerFormData {
  return {
    name: server?.name || '',
    nodeId: server?.nodeId || '',
    proxyServerId: '',
    proxyRole: DEFAULT_PROXY_ROLE,
    memory: server?.memory || 1024,
    port: server?.port || 25565,
    maxPlayers: server?.maxPlayers || 20,
    version: server?.version || '',
    customJarUrl: server?.customJarUrl || '',
    startAfterVersionChange: false,
  }
}
