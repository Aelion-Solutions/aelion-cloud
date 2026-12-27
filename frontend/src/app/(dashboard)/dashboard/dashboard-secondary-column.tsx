'use client'

import Link from 'next/link'
import { Network } from 'lucide-react'
import {
  ActionButton,
  AllocationLedger,
  EmptyView,
  InlineNotice,
  SkeletonBlock,
  type AllocationLedgerItem,
  type ProgressMeterTone,
} from '@/ui'
import type { Server as CloudServer } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import type { NormalizedServer } from '@/lib/server-normalize'
import { formatError } from '@/lib/format-error'
import { formatMemoryMiB, formatMemoryRatio } from '@/lib/format-memory'
import { useT } from '@/lib/i18n'
import type { HostMemorySummary } from './dashboard-helpers'

export interface DashboardCapacityMetrics {
  allocatableMemory: number
  allocatedMemory: number
  memoryPercent: number
  memoryWarningAt: number
  memoryCriticalAt: number
  hostMemory: HostMemorySummary | null
  hostDisk?: HostMemorySummary | null
  totalDisk: number
  allocatedDisk: number
  diskPercent: number
  nodeOnlinePercent: number
  onlineNodes: number
  serversRunningPercent: number
  runningServers: number
  crashedServers?: number
  playerPercent?: number
  totalPlayers?: number
  playerCapacity?: number
}

export interface DashboardCapacityLedgerProps {
  permissions: {
    canReadServers: boolean
    canReadNodes: boolean
    canCreateNodes: boolean
  }
  nodesQuery: { isLoading: boolean; isError: boolean; error?: unknown }
  nodes?: NodeApiResponse[]
  servers?: NormalizedServer<CloudServer>[]
  metrics: DashboardCapacityMetrics
  className?: string
}

function utilizationTone(percent: number): ProgressMeterTone {
  if (percent >= 90) return 'fault'
  if (percent >= 70) return 'warn'
  return 'live'
}

function availabilityTone(
  activeCount: number,
  totalCount: number,
  hasFault = false,
): ProgressMeterTone {
  if (totalCount <= 0) return 'neutral'
  if (hasFault || activeCount <= 0) return 'fault'
  if (activeCount < totalCount) return 'warn'
  return 'live'
}

export function DashboardCapacityLedger({
  permissions,
  nodesQuery,
  nodes,
  servers,
  metrics,
  className,
}: DashboardCapacityLedgerProps) {
  const t = useT()
  const { canReadServers, canReadNodes, canCreateNodes } = permissions

  if (canReadNodes && nodesQuery.isLoading) {
    return (
      <section
        aria-label={t('dashboard.capacity.title')}
        data-slot="allocation-ledger-loading"
        className={`flex flex-col rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5 ${className ?? ''}`}
      >
        <SkeletonBlock className="mb-4 h-5 w-24" radius="xs" />
        <div className="space-y-4">
          <SkeletonBlock className="h-10 w-full" radius="xs" />
          <SkeletonBlock className="h-10 w-full" radius="xs" />
          <SkeletonBlock className="h-10 w-full" radius="xs" />
          <SkeletonBlock className="h-10 w-full" radius="xs" />
        </div>
      </section>
    )
  }

  if (canReadNodes && nodesQuery.isError) {
    return (
      <section
        aria-label={t('dashboard.capacity.title')}
        className={`flex flex-col rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5 ${className ?? ''}`}
      >
        <h2 className="mb-4 text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
          {t('dashboard.capacity.title')}
        </h2>
        <InlineNotice
          tone="fault"
          title={t('dashboard.capacity.loadErrorTitle')}
          description={
            nodesQuery.error
              ? formatError(nodesQuery.error, t('dashboard.capacity.loadErrorFallback'))
              : undefined
          }
        />
      </section>
    )
  }

  if (!canReadNodes) {
    return (
      <EmptyView
        icon={Network}
        title={t('dashboard.capacity.noPermissionTitle')}
        description={t('dashboard.capacity.noPermissionDesc')}
        className={className}
      />
    )
  }

  if (!nodes?.length) {
    return (
      <EmptyView
        icon={Network}
        title={t('dashboard.capacity.noNodesTitle')}
        description={t('dashboard.capacity.noNodesDesc')}
        action={
          canCreateNodes ? (
            <ActionButton variant="secondary" size="sm" asChild>
              <Link href="/nodes">{t('dashboard.capacity.addNode')}</Link>
            </ActionButton>
          ) : undefined
        }
        className={className}
      />
    )
  }

  const items: AllocationLedgerItem[] = []

  if (metrics.allocatableMemory > 0) {
    items.push({
      id: 'memory-allocated',
      label: t('dashboard.capacity.memoryAllocated'),
      percent: metrics.memoryPercent,
      detail: t('dashboard.capacity.allocatable', {
        ratio: formatMemoryRatio(metrics.allocatedMemory, metrics.allocatableMemory),
      }),
      tone: utilizationTone(metrics.memoryPercent),
    })
  }

  if (metrics.hostMemory) {
    if (metrics.hostMemory.usedPercent != null && metrics.hostMemory.used != null) {
      items.push({
        id: 'host-memory',
        label: t('dashboard.capacity.hostMemory'),
        percent: metrics.hostMemory.usedPercent,
        detail: t('dashboard.capacity.used', {
          ratio: formatMemoryRatio(metrics.hostMemory.used, metrics.hostMemory.total),
        }),
        tone: utilizationTone(metrics.hostMemory.usedPercent),
      })
    } else {
      items.push({
        id: 'host-memory',
        label: t('dashboard.capacity.hostMemory'),
        percent: 0,
        detail: t('dashboard.capacity.usagePending', {
          total: formatMemoryMiB(metrics.hostMemory.total),
        }),
        tone: 'neutral',
      })
    }
  }

  if (metrics.totalDisk > 0) {
    items.push({
      id: 'disk-allocated',
      label: t('dashboard.capacity.diskAllocated'),
      percent: metrics.diskPercent,
      detail: t('dashboard.capacity.allocatable', {
        ratio: formatMemoryRatio(metrics.allocatedDisk, metrics.totalDisk),
      }),
      tone: utilizationTone(metrics.diskPercent),
    })
  }

  if (metrics.hostDisk) {
    if (metrics.hostDisk.usedPercent != null && metrics.hostDisk.used != null) {
      items.push({
        id: 'host-disk',
        label: t('dashboard.capacity.hostDisk'),
        percent: metrics.hostDisk.usedPercent,
        detail: t('dashboard.capacity.used', {
          ratio: formatMemoryRatio(metrics.hostDisk.used, metrics.hostDisk.total),
        }),
        tone: utilizationTone(metrics.hostDisk.usedPercent),
      })
    } else {
      items.push({
        id: 'host-disk',
        label: t('dashboard.capacity.hostDisk'),
        percent: 0,
        detail: t('dashboard.capacity.usagePending', {
          total: formatMemoryMiB(metrics.hostDisk.total),
        }),
        tone: 'neutral',
      })
    }
  }

  items.push({
    id: 'nodes-online',
    label: t('dashboard.capacity.nodesOnline'),
    percent: metrics.nodeOnlinePercent,
    detail: t('dashboard.capacity.connectedOf', {
      online: metrics.onlineNodes,
      total: nodes.length,
    }),
    tone: availabilityTone(metrics.onlineNodes, nodes.length),
  })

  if (canReadServers) {
    const totalServers = servers?.length ?? 0
    items.push({
      id: 'servers-running',
      label: t('dashboard.capacity.serversRunning'),
      percent: metrics.serversRunningPercent,
      detail: t('dashboard.capacity.runningOf', {
        running: metrics.runningServers,
        total: totalServers,
      }),
      tone: availabilityTone(
        metrics.runningServers,
        totalServers,
        (metrics.crashedServers ?? 0) > 0,
      ),
    })
  }

  return (
    <AllocationLedger
      title={t('dashboard.capacity.title')}
      headerAction={
        <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
          {t(nodes.length === 1 ? 'dashboard.capacity.nodeSingular' : 'dashboard.capacity.nodePlural', {
            count: nodes.length,
          })}
        </span>
      }
      items={items}
      className={className}
    />
  )
}

/**
 * Compatibility export for legacy callers/tests importing `DashboardSecondaryColumn`.
 */
export function DashboardSecondaryColumn(props: DashboardCapacityLedgerProps) {
  return <DashboardCapacityLedger {...props} />
}
