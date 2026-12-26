'use client'

import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import type { ApiResponse, Server as CloudServer } from '@aelion/shared'
import { formatDuration } from '@aelion/shared'
import { api } from '@/lib/api'
import {
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  normalizeServersFromApi,
  type NormalizedServer,
} from '@/lib/server-normalize'
import {
  ContextRail,
  ContextRailSlot,
  StatusMark,
  type ContextRailItem,
  type ContextRailSection,
} from '@/ui'
import { getServerStatusVisual } from '../../_components/server-status-helpers'

export interface ServerContextRailProxyInfo {
  parentId?: string
  parentName?: string
  role?: string
  address?: string
}

export interface ServerContextRailProps {
  serverId: string
  enabled: boolean
  hostname?: string
  port?: number
  nodeId?: string | null
  nodeName?: string | null
  runtimeLabel?: string
  uptimeSeconds?: number | null
  templateName?: string | null
  groupName?: string | null
  proxyInfo?: ServerContextRailProxyInfo | null
}

/**
 * Mounts ONE 224px collapsible ContextRail into the enclosing VantageDeck:
 * - Sibling fleet servers with inset left 2px status-colored vertical indicator lines
 *   (NO redundant green dots; degraded rows show concise `Fault`/`Drain` text; healthy rows show `players/max`)
 * - Proxy route & Runtime specs cards pinned cleanly in the rail footer
 */
export function ServerContextRail({
  serverId,
  enabled,
  hostname,
  port,
  nodeId,
  nodeName,
  runtimeLabel,
  uptimeSeconds,
  templateName,
  groupName,
  proxyInfo,
}: ServerContextRailProps) {
  const { data: fleetServers = [] } = useQuery<NormalizedServer<CloudServer>[]>({
    queryKey: ['servers'],
    enabled,
    staleTime: 30_000,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers')
        return normalizeServersFromApi(response.data.data) as NormalizedServer<CloudServer>[]
      } catch {
        return []
      }
    },
  })

  const sections = useMemo<ContextRailSection[]>(() => {
    const items: ContextRailItem[] = [...fleetServers]
      .sort((a, b) => a.name.localeCompare(b.name))
      .map((srv) => {
        const status = getServerDisplayStatus(srv)
        const raw = getServerDisplayStatusRaw(srv)
        const visual = getServerStatusVisual(status, raw)
        return {
          id: srv.id,
          label: srv.name,
          href: `/servers/${srv.id}`,
          active: srv.id === serverId,
          mono: true,
          status: visual.railStatus,
          degradedLabel: visual.degradedLabel,
          meta: `${srv.currentPlayers ?? 0}/${srv.maxPlayers ?? 20}`,
        }
      })

    return [{ id: 'fleet-servers', items }]
  }, [fleetServers, serverId])

  const footer = useMemo(() => {
    const address = hostname && port ? `${hostname}:${port}` : null
    const uptimeLabel =
      typeof uptimeSeconds === 'number' && Number.isFinite(uptimeSeconds) && uptimeSeconds > 0
        ? formatDuration(uptimeSeconds)
        : '—'

    return (
      <div className="space-y-3">
        {proxyInfo?.parentName ? (
          <div className="space-y-1.5">
            <p className="px-1 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
              Proxy route
            </p>
            <div className="space-y-1.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-2.5 text-[0.75rem]">
              <div className="flex items-center justify-between gap-2">
                {proxyInfo.parentId ? (
                  <Link
                    href={`/servers/${proxyInfo.parentId}`}
                    className="truncate font-mono font-medium text-[var(--ae-text-primary)] hover:text-[var(--ae-accent)]"
                  >
                    {proxyInfo.parentName}
                  </Link>
                ) : (
                  <span className="truncate font-mono font-medium text-[var(--ae-text-primary)]">
                    {proxyInfo.parentName}
                  </span>
                )}
                <StatusMark tone="live" label="Healthy" className="shrink-0 text-[0.75rem]" />
              </div>
              {groupName ? (
                <p className="truncate text-[var(--ae-text-muted)]">
                  Group: <span className="text-[var(--ae-text-primary)]">{groupName}</span>
                </p>
              ) : null}
              {proxyInfo.role ? (
                <p className="truncate text-[var(--ae-text-muted)]">
                  Role: <span className="font-mono text-[var(--ae-text-secondary)]">{proxyInfo.role}</span>
                </p>
              ) : null}
              {proxyInfo.address || address ? (
                <p className="truncate font-mono tabular-nums text-[var(--ae-text-muted)]">
                  {proxyInfo.address || address}
                </p>
              ) : null}
            </div>
          </div>
        ) : null}

        <div className="space-y-1.5">
          <p className="px-1 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
            Runtime specs
          </p>
          <dl className="space-y-1.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-2.5 text-[0.75rem]">
            <div className="flex items-baseline justify-between gap-2">
              <dt className="text-[var(--ae-text-muted)]">Host node</dt>
              <dd className="truncate font-mono text-[var(--ae-text-primary)]">
                {nodeId ? (
                  <Link href={`/nodes/${nodeId}`} className="hover:text-[var(--ae-accent)]">
                    {nodeName || nodeId}
                  </Link>
                ) : (
                  '—'
                )}
              </dd>
            </div>
            <div className="flex items-baseline justify-between gap-2">
              <dt className="text-[var(--ae-text-muted)]">Runtime</dt>
              <dd className="truncate font-mono text-[var(--ae-text-primary)]">
                {runtimeLabel || '—'}
              </dd>
            </div>
            <div className="flex items-baseline justify-between gap-2">
              <dt className="text-[var(--ae-text-muted)]">Uptime</dt>
              <dd className="font-mono tabular-nums text-[var(--ae-text-primary)]">
                {uptimeLabel}
              </dd>
            </div>
            {templateName ? (
              <div className="flex items-baseline justify-between gap-2">
                <dt className="text-[var(--ae-text-muted)]">Template</dt>
                <dd className="truncate font-mono text-[var(--ae-text-primary)]">
                  {templateName}
                </dd>
              </div>
            ) : null}
          </dl>
        </div>
      </div>
    )
  }, [proxyInfo, hostname, port, groupName, nodeId, nodeName, runtimeLabel, uptimeSeconds, templateName])

  const railNode = useMemo(
    () => (
      <ContextRail
        title="Fleet servers"
        sections={sections}
        footer={footer}
      />
    ),
    [sections, footer],
  )

  return <ContextRailSlot>{railNode}</ContextRailSlot>
}
