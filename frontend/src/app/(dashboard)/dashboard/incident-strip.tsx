'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, JobData, RestServerGroup, Server as CloudServer } from '@aelion/shared'
import { toast } from 'sonner'
import { VigilStrip, type VigilActionChip, type VigilPassiveNote } from '@/ui'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { getServerDisplayStatus, type NormalizedServer } from '@/lib/server-normalize'
import { isGroupErrorStatus } from '@/lib/workload-health'
import { isGroupHealCircuitOpen } from '@/app/(dashboard)/groups/_components/group-helpers'
import type { NodeApiResponse, PluginInventoryResponse } from '@/types/api-responses'
import {
  openAdminTab,
  PROBLEM_SERVER_STATUSES,
  type HostMemorySummary,
} from './dashboard-helpers'

export interface IncidentStripProps {
  nodes?: NodeApiResponse[]
  groups?: RestServerGroup[]
  servers?: NormalizedServer<CloudServer>[]
  recentFailedJobs?: JobData[]
  memoryPercent?: number
  memoryWarningAt?: number
  memoryCriticalAt?: number
  hostMemory?: HostMemorySummary | null
  diskPercent?: number
  canReadNodes: boolean
  canReadGroups: boolean
  canUpdateGroups: boolean
  canReadServers: boolean
  canReadPlugins: boolean
  canReadJobs?: boolean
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
  recentFailedJobs,
  memoryPercent = 0,
  memoryWarningAt = 85,
  memoryCriticalAt = 95,
  hostMemory = null,
  diskPercent = 0,
  canReadNodes,
  canReadGroups,
  canUpdateGroups,
  canReadServers,
  canReadPlugins,
  canReadJobs = false,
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
      toast.error(formatError(error, 'Failed to reset heal circuit breaker'))
    },
    onSettled: () => {
      setResettingGroupId(null)
    },
  })

  const pluginServers = pluginInventoryQuery.data?.servers
  const isResetPending = resetCircuitMutation.isPending
  const resetCircuit = resetCircuitMutation.mutate

  const { faultCount, warnCount, summaryLabel, actions, passiveNotes } = useMemo(() => {
    const nextActions: VigilActionChip[] = []
    const nextNotes: VigilPassiveNote[] = []
    let faults = 0
    let draining = 0
    let otherWarnings = 0

    if (canReadServers && servers?.length) {
      for (const server of servers) {
        if (PROBLEM_SERVER_STATUSES.has(getServerDisplayStatus(server))) {
          faults += 1
          nextActions.push({
            id: `server-${server.id}`,
            target: server.name,
            actionLabel: 'Inspect',
            href: `/servers/${server.id}`,
            mono: true,
          })
        }
      }
    }

    const openCircuitIds = new Set<string>()
    if (canReadGroups && groups?.length) {
      for (const group of groups) {
        if (isGroupHealCircuitOpen(group)) {
          openCircuitIds.add(group.id)
          faults += 1
          const isResetting = isResetPending && resettingGroupId === group.id
          if (canUpdateGroups) {
            nextActions.push({
              id: `circuit-${group.id}`,
              target: group.name,
              actionLabel: isResetting ? 'Resetting' : 'Reset circuit',
              onAction: () => {
                if (!isResetting) {
                  resetCircuit(group.id)
                }
              },
            })
          } else {
            nextActions.push({
              id: `circuit-${group.id}`,
              target: group.name,
              actionLabel: 'Inspect circuit',
              href: '/groups',
            })
          }
        } else if (isGroupErrorStatus(group.status)) {
          faults += 1
          nextActions.push({
            id: `group-error-${group.id}`,
            target: group.name,
            actionLabel: 'Inspect',
            href: '/groups',
          })
        }

        if (isGroupRolloutActive(group)) {
          otherWarnings += 1
          nextActions.push({
            id: `rollout-${group.id}`,
            target: group.name,
            actionLabel: getGroupRolloutLabel(group),
            href: '/groups',
          })
        }
      }
    }

    if (canReadNodes && nodes?.length) {
      for (const node of nodes) {
        const kind = getNodeIncidentKind(node)
        if (kind === 'offline') {
          faults += 1
          nextActions.push({
            id: `node-${node.id}`,
            target: node.name,
            actionLabel: 'Offline',
            href: `/nodes/${node.id}`,
            mono: true,
          })
        } else if (kind === 'draining') {
          draining += 1
          nextActions.push({
            id: `node-${node.id}`,
            target: node.name,
            actionLabel: 'Draining',
            href: `/nodes/${node.id}`,
            mono: true,
          })
        } else if (kind === 'maintenance') {
          otherWarnings += 1
          nextActions.push({
            id: `node-${node.id}`,
            target: node.name,
            actionLabel: 'Maintenance',
            href: `/nodes/${node.id}`,
            mono: true,
          })
        }

        if (node.isLocked && kind !== 'offline') {
          faults += 1
          nextActions.push({
            id: `node-locked-${node.id}`,
            target: node.name,
            actionLabel: 'Locked',
            href: `/nodes/${node.id}`,
            mono: true,
          })
        }
      }
    }

    if (canReadPlugins) {
      const serverEntries = pluginServers ?? []
      let driftedServers = 0
      let driftedJars = 0
      for (const srv of serverEntries) {
        const count = (srv.plugins ?? []).filter((plugin) => plugin.drifted).length
        if (count > 0) {
          driftedServers += 1
          driftedJars += count
        }
      }
      if (driftedServers > 0) {
        otherWarnings += 1
        nextActions.push({
          id: 'plugin-drift',
          target: `Plugin JAR drift on ${driftedServers} ${driftedServers === 1 ? 'server' : 'servers'}`,
          actionLabel: `Review (${driftedJars})`,
          href: '/admin?tab=plugins',
          onAction: () => openAdminTab('plugins'),
        })
      }
    }

    if (canReadNodes) {
      if (memoryPercent >= memoryCriticalAt) {
        faults += 1
        nextNotes.push({
          id: 'memory-critical',
          target: 'Memory allocation',
          detail: `Critical (${memoryPercent.toFixed(0)}%)`,
        })
      } else if (memoryPercent >= memoryWarningAt) {
        otherWarnings += 1
        nextNotes.push({
          id: 'memory-elevated',
          target: 'Memory allocation',
          detail: `Elevated (${memoryPercent.toFixed(0)}%)`,
        })
      }

      const hostPercent = hostMemory?.usedPercent
      if (hostPercent != null && hostPercent >= memoryCriticalAt) {
        faults += 1
        nextNotes.push({
          id: 'host-memory-critical',
          target: 'Host memory',
          detail: `Critical (${hostPercent.toFixed(0)}%)`,
        })
      } else if (hostPercent != null && hostPercent >= memoryWarningAt) {
        otherWarnings += 1
        nextNotes.push({
          id: 'host-memory-elevated',
          target: 'Host memory',
          detail: `Elevated (${hostPercent.toFixed(0)}%)`,
        })
      }

      if (diskPercent >= 90) {
        otherWarnings += 1
        nextNotes.push({
          id: 'disk-high',
          target: 'Disk allocation',
          detail: `High (${diskPercent.toFixed(0)}%)`,
        })
      }
    }

    if (canReadJobs && recentFailedJobs && recentFailedJobs.length > 0) {
      otherWarnings += 1
      const count = recentFailedJobs.length
      nextActions.push({
        id: 'jobs-failed',
        target: `${count} failed ${count === 1 ? 'job' : 'jobs'}`,
        actionLabel: 'View jobs',
        href: '/admin',
        onAction: () => openAdminTab('jobs'),
      })
    }

    // Build an explicit summary label when non-draining warnings are present
    // so VigilStrip's default "N draining" wording never mislabels drift/maintenance/jobs.
    let computedSummary: string | undefined
    if (otherWarnings > 0) {
      const parts: string[] = []
      if (faults > 0) parts.push(`${faults} ${faults === 1 ? 'fault' : 'faults'}`)
      if (draining > 0) parts.push(`${draining} draining`)
      parts.push(`${otherWarnings} ${otherWarnings === 1 ? 'warning' : 'warnings'}`)
      computedSummary = parts.join(' · ')
    }

    return {
      faultCount: faults,
      warnCount: draining + otherWarnings,
      summaryLabel: computedSummary,
      actions: nextActions,
      passiveNotes: nextNotes,
    }
  }, [
    canReadServers,
    servers,
    canReadGroups,
    groups,
    canUpdateGroups,
    canReadNodes,
    nodes,
    canReadPlugins,
    pluginServers,
    memoryPercent,
    memoryWarningAt,
    memoryCriticalAt,
    hostMemory,
    diskPercent,
    canReadJobs,
    recentFailedJobs,
    isResetPending,
    resetCircuit,
    resettingGroupId,
  ])

  return (
    <VigilStrip
      faultCount={faultCount}
      warnCount={warnCount}
      summaryLabel={summaryLabel}
      actions={actions}
      passiveNotes={passiveNotes}
    />
  )
}
