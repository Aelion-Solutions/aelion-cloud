'use client'

import { useMemo } from 'react'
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
import { Divider, SelectField } from '@/ui'

const NONE_VALUE = '__none__'

const PROXY_ROLE_LABELS: Record<RestProxyRelationRole, string> = {
  lobby: 'Lobby — try / first join',
  backend: 'Backend — game server',
  try: 'Try — try-list only',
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
  description = 'Optional — registers this server on the selected Velocity/Bungee proxy backend list',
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

  const options = useMemo(
    () => (excludeServerId ? proxies.filter((proxy) => proxy.id !== excludeServerId) : proxies),
    [proxies, excludeServerId],
  )

  const proxySelectOptions = useMemo(
    () => [
      { value: NONE_VALUE, label: 'None' },
      ...options.map((proxy) => ({ value: proxy.id, label: proxy.name })),
    ],
    [options],
  )

  const roleSelectOptions = useMemo(
    () =>
      PROXY_RELATION_ROLE_OPTIONS_STRINGS.map((role) => ({
        value: role,
        label: PROXY_ROLE_LABELS[role as RestProxyRelationRole] ?? role,
      })),
    [],
  )

  return (
    <div className="mt-2 space-y-4">
      <Divider />
      <div className="space-y-0.5">
        <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
          Register under proxy
        </p>
        <p className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">{description}</p>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <SelectField
          id="proxyServerId"
          label="Proxy server"
          value={value.proxyServerId || NONE_VALUE}
          onValueChange={(next) =>
            onChange({
              ...value,
              proxyServerId: next === NONE_VALUE ? '' : next,
            })
          }
          options={proxySelectOptions}
          placeholder={isLoading ? 'Loading' : 'None'}
          disabled={isLoading || disabled}
          hint={!isLoading && options.length === 0 ? 'No Velocity/Bungee servers found yet' : undefined}
        />

        <SelectField
          id="proxyRole"
          label="Proxy role"
          value={value.proxyRole}
          onValueChange={(next) =>
            onChange({ ...value, proxyRole: readProxyRegistrationRole(next) })
          }
          options={roleSelectOptions}
          disabled={!value.proxyServerId || disabled}
          hint="Lobby and try entries are preferred when players connect without a target server"
        />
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
