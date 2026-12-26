'use client'

import { useMemo, useState } from 'react'
import Link from 'next/link'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, RestServerGroup, Server as CloudServer } from '@aelion/shared'
import { ServerStatus } from '@aelion/shared'
import {
  AlertOctagon,
  AlertTriangle,
  ArrowRight,
  Layers,
  Network,
  PackageCheck,
  RefreshCw,
  RotateCcw,
  ServerCrash,
} from 'lucide-react'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { api, getApiErrorMessage } from '@/lib/api'
import { getServerDisplayStatus, type NormalizedServer } from '@/lib/server-normalize'
import { isGroupHealCircuitOpen } from '@/app/(dashboard)/groups/_components/group-helpers'
import type { NodeApiResponse, PluginInventoryResponse } from '@/types/api-responses'
import { openAdminTab, PROBLEM_SERVER_STATUSES } from './dashboard-helpers'

export interface IncidentStripProps {
  nodes?: NodeApiResponse[]
  groups?: RestServerGroup[]
  servers?: NormalizedServer<CloudServer>[]
  canReadNodes: boolean
  canReadGroups: boolean
  canUpdateGroups: boolean
  canReadServers: boolean
  canReadPlugins: boolean
}

function getNodeIncidentKind(node: NodeApiResponse): 'draining' | 'maintenance' | 'offline' | null {
  if (node.isDraining) return 'draining'
  const rawStatus: unknown = node.status
  const persisted = typeof rawStatus === 'string' ? rawStatus.toUpperCase() : ''
  if (persisted === 'MAINTENANCE' || node.liveStatus === 'maintenance') return 'maintenance'
  if (persisted === 'OFFLINE' || node.liveStatus === 'offline' || node.isConnected === false) {
    return 'offline'
  }
  return null
}

function isGroupRolloutActive(group: RestServerGroup): boolean {
  if (group.templateDrift?.rolloutActive) return true
  const deploy = group.templateDeploy as
    | { rollout?: { mode?: string | null; active?: boolean } | null }
    | undefined
  if (deploy?.rollout?.active) return true
  return Boolean(deploy?.rollout?.mode)
}

function getGroupRolloutLabel(group: RestServerGroup): string {
  const mode =
    group.templateDrift?.rolloutMode ??
    (group.templateDeploy as { rollout?: { mode?: string | null } | null } | undefined)?.rollout
      ?.mode
  return mode === 'full' ? 'Full rollout' : 'Gradual rollout'
}

export function IncidentStrip({
  nodes,
  groups,
  servers,
  canReadNodes,
  canReadGroups,
  canUpdateGroups,
  canReadServers,
  canReadPlugins,
}: IncidentStripProps) {
  const queryClient = useQueryClient()
  const [resettingGroupId, setResettingGroupId] = useState<string | null>(null)

  const pluginInventoryQuery = useQuery({
    queryKey: ['plugins', 'inventory'],
    enabled: canReadPlugins,
    retry: false,
    staleTime: 60_000,
    queryFn: async (): Promise<PluginInventoryResponse | null> => {
      try {
        const response = await api.get('/api/plugins/inventory')
        const data = response.data?.data as PluginInventoryResponse | undefined
        if (!data || !Array.isArray(data.servers)) return null
        return data
      } catch {
        return null
      }
    },
  })

  const resetCircuitMutation = useMutation({
    mutationFn: async (groupId: string) => {
      setResettingGroupId(groupId)
      const response = await api.post<ApiResponse<RestServerGroup>>(
        `/api/groups/${encodeURIComponent(groupId)}/heal-circuit/reset`,
      )
      return response.data.data
    },
    onSuccess: (updated) => {
      if (updated) {
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) => {
          if (!Array.isArray(current)) return current
          return current.map((item) => (item.id === updated.id ? { ...item, ...updated } : item))
        })
      }
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      toast.success('Heal circuit breaker reset')
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to reset heal circuit breaker'))
    },
    onSettled: () => {
      setResettingGroupId(null)
    },
  })

  const nodeIncidents = useMemo(() => {
    if (!canReadNodes || !nodes?.length) return []
    const items: Array<{ id: string; name: string; kind: 'draining' | 'maintenance' | 'offline' }> =
      []
    for (const node of nodes) {
      const kind = getNodeIncidentKind(node)
      if (kind) {
        items.push({ id: node.id, name: node.name, kind })
      }
    }
    return items
  }, [canReadNodes, nodes])

  const openCircuitGroups = useMemo(() => {
    if (!canReadGroups || !groups?.length) return []
    return groups.filter((group) => isGroupHealCircuitOpen(group))
  }, [canReadGroups, groups])

  const activeRolloutGroups = useMemo(() => {
    if (!canReadGroups || !groups?.length) return []
    return groups.filter((group) => isGroupRolloutActive(group))
  }, [canReadGroups, groups])

  const crashedServers = useMemo(() => {
    if (!canReadServers || !servers?.length) return []
    return servers.filter((server) => PROBLEM_SERVER_STATUSES.has(getServerDisplayStatus(server)))
  }, [canReadServers, servers])

  const pluginDrift = useMemo(() => {
    if (!canReadPlugins) return { driftedServers: 0, driftedJars: 0 }
    const serverEntries = pluginInventoryQuery.data?.servers ?? []
    let driftedServers = 0
    let driftedJars = 0
    for (const srv of serverEntries) {
      const count = (srv.plugins ?? []).filter((plugin) => plugin.drifted).length
      if (count > 0) {
        driftedServers += 1
        driftedJars += count
      }
    }
    return { driftedServers, driftedJars }
  }, [canReadPlugins, pluginInventoryQuery.data?.servers])

  const totalIncidentCount =
    nodeIncidents.length +
    openCircuitGroups.length +
    activeRolloutGroups.length +
    crashedServers.length +
    (pluginDrift.driftedServers > 0 ? 1 : 0)

  if (totalIncidentCount === 0) {
    return null
  }

  return (
    <section
      role="region"
      aria-label="Live operational incidents"
      className="rounded-lg border border-amber-500/35 bg-amber-500/[0.06] px-3 py-2.5 dark:border-amber-400/30 dark:bg-amber-500/[0.08]"
    >
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-amber-900 dark:text-amber-200">
          <AlertTriangle className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span>Active operational signals</span>
        </div>
        <Badge
          variant="outline"
          className="border-amber-600/35 bg-amber-500/15 text-xs font-medium tabular-nums text-amber-900 dark:border-amber-400/35 dark:text-amber-200"
        >
          {totalIncidentCount} {totalIncidentCount === 1 ? 'signal' : 'signals'}
        </Badge>
      </div>

      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
        {nodeIncidents.map((node) => {
          const isOffline = node.kind === 'offline'
          return (
            <Link
              key={`node-${node.id}`}
              href={`/nodes/${node.id}`}
              className={
                isOffline
                  ? 'inline-flex min-w-0 items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-xs font-medium text-destructive transition-colors hover:bg-destructive/15 dark:text-red-200'
                  : 'inline-flex min-w-0 items-center justify-between gap-2 rounded-md border border-amber-600/40 bg-amber-500/15 px-2.5 py-1.5 text-xs font-medium text-amber-950 transition-colors hover:bg-amber-500/20 dark:border-amber-400/40 dark:text-amber-200'
              }
            >
              <span className="inline-flex min-w-0 items-center gap-1.5">
                <Network className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span className="truncate">{node.name}</span>
              </span>
              <span className="inline-flex shrink-0 items-center gap-1 capitalize">
                <span>{node.kind}</span>
                <ArrowRight className="h-3 w-3" aria-hidden="true" />
              </span>
            </Link>
          )
        })}

        {openCircuitGroups.map((group) => {
          const isResetting =
            resetCircuitMutation.isPending && resettingGroupId === group.id
          return (
            <div
              key={`circuit-${group.id}`}
              className="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-xs text-destructive dark:text-red-200"
            >
              <Link
                href="/groups"
                className="inline-flex min-w-0 items-center gap-1.5 font-medium hover:underline"
              >
                <AlertOctagon className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span className="truncate">{group.name}</span>
                <span className="shrink-0 opacity-90">· Heal circuit open</span>
              </Link>
              {canUpdateGroups ? (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={isResetting}
                  className="h-6 border-destructive/40 bg-background/80 px-2 text-[11px] text-destructive hover:bg-destructive/15 dark:text-red-200"
                  onClick={() => resetCircuitMutation.mutate(group.id)}
                >
                  <RotateCcw
                    className={`mr-1 h-3 w-3 ${isResetting ? 'animate-spin' : ''}`}
                    aria-hidden="true"
                  />
                  Reset Circuit
                </Button>
              ) : null}
            </div>
          )
        })}

        {activeRolloutGroups.map((group) => (
          <Link
            key={`rollout-${group.id}`}
            href="/groups"
            className="inline-flex min-w-0 items-center justify-between gap-2 rounded-md border border-primary/35 bg-primary/10 px-2.5 py-1.5 text-xs font-medium text-primary transition-colors hover:bg-primary/15 dark:text-sky-200"
          >
            <span className="inline-flex min-w-0 items-center gap-1.5">
              <Layers className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              <span className="truncate">{group.name}</span>
            </span>
            <span className="inline-flex shrink-0 items-center gap-1">
              <RefreshCw className="h-3 w-3" aria-hidden="true" />
              <span>{getGroupRolloutLabel(group)}</span>
            </span>
          </Link>
        ))}

        {crashedServers.map((server) => {
          const isCrashed = getServerDisplayStatus(server) === ServerStatus.CRASHED
          return (
            <Link
              key={`server-${server.id}`}
              href={`/servers/${server.id}`}
              className="inline-flex min-w-0 items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-2.5 py-1.5 text-xs font-medium text-destructive transition-colors hover:bg-destructive/15 dark:text-red-200"
            >
              <span className="inline-flex min-w-0 items-center gap-1.5">
                <ServerCrash className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                <span className="truncate">{server.name}</span>
              </span>
              <span className="inline-flex shrink-0 items-center gap-1">
                <span>{isCrashed ? 'Crashed' : 'Error'}</span>
                <ArrowRight className="h-3 w-3" aria-hidden="true" />
              </span>
            </Link>
          )
        })}

        {pluginDrift.driftedServers > 0 ? (
          <Link
            href="/admin?tab=plugins"
            onClick={() => openAdminTab('plugins')}
            className="inline-flex min-w-0 items-center justify-between gap-2 rounded-md border border-amber-600/40 bg-amber-500/15 px-2.5 py-1.5 text-xs font-medium text-amber-950 transition-colors hover:bg-amber-500/20 dark:border-amber-400/40 dark:text-amber-200"
          >
            <span className="inline-flex min-w-0 items-center gap-1.5">
              <PackageCheck className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              <span className="truncate">
                Plugin JAR drift on {pluginDrift.driftedServers}{' '}
                {pluginDrift.driftedServers === 1 ? 'server' : 'servers'}
              </span>
            </span>
            <span className="inline-flex shrink-0 items-center gap-1">
              <span className="tabular-nums">({pluginDrift.driftedJars})</span>
              <ArrowRight className="h-3 w-3" aria-hidden="true" />
            </span>
          </Link>
        ) : null}
      </div>
    </section>
  )
}
