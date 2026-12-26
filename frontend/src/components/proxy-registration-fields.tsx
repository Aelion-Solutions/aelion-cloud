'use client'

import { useQuery } from '@tanstack/react-query'
import type { ApiResponse, RestProxyRelationRole } from '@aelion/shared'
import {
  isProxySoftware,
  PROXY_RELATION_ROLE_OPTIONS_STRINGS,
  proxyRelationRoleFromJSON,
  proxyRelationRoleToJSON,
  ProxyRelationRole,
  serverSoftwareFromJSON,
} from '@aelion/shared'
import { api } from '@/lib/api'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

const NONE_VALUE = '__none__'

const PROXY_ROLE_LABELS: Record<RestProxyRelationRole, string> = {
  lobby: 'lobby - try / first join',
  backend: 'backend - game server',
  try: 'try - try-list only',
}

interface ProxyServerOption {
  id: string
  name: string
  software?: string | number
}

export interface ProxyRegistrationValue {
  proxyServerId: string
  proxyRole: RestProxyRelationRole
}

interface ProxyRegistrationFieldsProps {
  value: ProxyRegistrationValue
  onChange: (next: ProxyRegistrationValue) => void
  /** Optional helper under the section title. */
  description?: string
  /** Exclude this server id from the proxy list (edit dialog). */
  excludeServerId?: string
  disabled?: boolean
}

function isProxyOption(software: ProxyServerOption['software']): boolean {
  if (software == null) return false
  try {
    if (typeof software === 'number') {
      return isProxySoftware(software)
    }
    return isProxySoftware(serverSoftwareFromJSON(String(software)))
  } catch {
    return false
  }
}

export function readProxyRegistrationRole(value: string): RestProxyRelationRole {
  return proxyRelationRoleToJSON(proxyRelationRoleFromJSON(value)) as RestProxyRelationRole
}

/**
 * Picker for which Velocity/Bungee proxy a backend should register under.
 */
export function ProxyRegistrationFields({
  value,
  onChange,
  description = 'Optional. Registers this server on the selected Velocity/Bungee proxy backend list. Create the proxy as a normal server first.',
  excludeServerId,
  disabled = false,
}: ProxyRegistrationFieldsProps) {
  const { data: proxies = [], isLoading } = useQuery({
    queryKey: ['servers', 'proxy-options'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<ProxyServerOption[]>>('/api/servers')
      const rows = response.data.data ?? []
      return rows.filter((s) => isProxyOption(s.software))
    },
  })

  const options = excludeServerId
    ? proxies.filter((proxy) => proxy.id !== excludeServerId)
    : proxies

  return (
    <div className="border-t pt-4 mt-2 space-y-4">
      <div>
        <Label className="text-sm font-medium">Register under proxy</Label>
        <p className="text-xs text-muted-foreground mt-1">{description}</p>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="grid gap-2">
          <Label htmlFor="proxyServerId">Proxy server</Label>
          <Select
            value={value.proxyServerId || NONE_VALUE}
            onValueChange={(next) =>
              onChange({
                ...value,
                proxyServerId: next === NONE_VALUE ? '' : next,
              })
            }
            disabled={isLoading || disabled}
          >
            <SelectTrigger id="proxyServerId" className="w-full">
              <SelectValue placeholder={isLoading ? 'Loading…' : 'None'} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={NONE_VALUE}>None</SelectItem>
              {options.map((proxy) => (
                <SelectItem key={proxy.id} value={proxy.id}>
                  {proxy.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {!isLoading && options.length === 0 && (
            <p className="text-xs text-muted-foreground">
              No Velocity/Bungee servers found yet.
            </p>
          )}
        </div>

        <div className="grid gap-2">
          <Label htmlFor="proxyRole">Proxy role</Label>
          <Select
            value={value.proxyRole}
            onValueChange={(next) =>
              onChange({ ...value, proxyRole: readProxyRegistrationRole(next) })
            }
            disabled={!value.proxyServerId || disabled}
          >
            <SelectTrigger id="proxyRole" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {PROXY_RELATION_ROLE_OPTIONS_STRINGS.map((role) => (
                <SelectItem key={role} value={role}>
                  {PROXY_ROLE_LABELS[role as RestProxyRelationRole] ?? role}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <p className="text-xs text-muted-foreground">
            Lobby/try entries are preferred when players connect with no server chosen.
          </p>
        </div>
      </div>
    </div>
  )
}

export const DEFAULT_PROXY_ROLE = proxyRelationRoleToJSON(
  ProxyRelationRole.BACKEND,
) as RestProxyRelationRole

export const DEFAULT_GROUP_PROXY_ROLE = proxyRelationRoleToJSON(
  ProxyRelationRole.LOBBY,
) as RestProxyRelationRole
