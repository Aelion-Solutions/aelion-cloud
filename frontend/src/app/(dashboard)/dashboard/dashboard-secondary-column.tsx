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
  const { canReadServers, canReadNodes, canCreateNodes } = permissions

  if (canReadNodes && nodesQuery.isLoading) {
    return (
      <section
        aria-label="Capacity"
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
        aria-label="Capacity"
        className={`flex flex-col rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5 ${className ?? ''}`}
      >
        <h2 className="mb-4 text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
          Capacity
        </h2>
        <InlineNotice
          tone="fault"
          title="Failed to load capacity data"
          description={
            nodesQuery.error ? formatError(nodesQuery.error, 'Unable to fetch node metrics') : undefined
          }
        />
      </section>
    )
  }

  if (!canReadNodes) {
    return (
      <EmptyView
        icon={Network}
        title="Node capacity requires nodes.read"
        description="Request node read permissions to inspect fleet memory and storage"
        className={className}
      />
    )
  }

  if (!nodes?.length) {
    return (
      <EmptyView
        icon={Network}
        title="No nodes registered"
        description="Connect a daemon host to track allocatable memory and disk"
        action={
          canCreateNodes ? (
            <ActionButton variant="secondary" size="sm" asChild>
              <Link href="/nodes">Add a node</Link>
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
      label: 'Memory allocated',
      percent: metrics.memoryPercent,
      detail: `${formatMemoryRatio(metrics.allocatedMemory, metrics.allocatableMemory)} allocatable`,
      tone: utilizationTone(metrics.memoryPercent),
    })
  }

  if (metrics.hostMemory) {
    if (metrics.hostMemory.usedPercent != null && metrics.hostMemory.used != null) {
      items.push({
        id: 'host-memory',
        label: 'Host memory',
        percent: metrics.hostMemory.usedPercent,
        detail: `${formatMemoryRatio(metrics.hostMemory.used, metrics.hostMemory.total)} used`,
        tone: utilizationTone(metrics.hostMemory.usedPercent),
      })
    } else {
      items.push({
        id: 'host-memory',
        label: 'Host memory',
        percent: 0,
        detail: `${formatMemoryMiB(metrics.hostMemory.total)} · usage pending`,
        tone: 'neutral',
      })
    }
  }

  if (metrics.totalDisk > 0) {
    items.push({
      id: 'disk-allocated',
      label: 'Disk allocated',
      percent: metrics.diskPercent,
      detail: `${formatMemoryRatio(metrics.allocatedDisk, metrics.totalDisk)} allocatable`,
      tone: utilizationTone(metrics.diskPercent),
    })
  }

  if (metrics.hostDisk) {
    if (metrics.hostDisk.usedPercent != null && metrics.hostDisk.used != null) {
      items.push({
        id: 'host-disk',
        label: 'Host disk',
        percent: metrics.hostDisk.usedPercent,
        detail: `${formatMemoryRatio(metrics.hostDisk.used, metrics.hostDisk.total)} used`,
        tone: utilizationTone(metrics.hostDisk.usedPercent),
      })
    } else {
      items.push({
        id: 'host-disk',
        label: 'Host disk',
        percent: 0,
        detail: `${formatMemoryMiB(metrics.hostDisk.total)} · usage pending`,
        tone: 'neutral',
      })
    }
  }

  items.push({
    id: 'nodes-online',
    label: 'Nodes online',
    percent: metrics.nodeOnlinePercent,
    detail: `${metrics.onlineNodes} of ${nodes.length} connected`,
    tone: availabilityTone(metrics.onlineNodes, nodes.length),
  })

  if (canReadServers) {
    const totalServers = servers?.length ?? 0
    items.push({
      id: 'servers-running',
      label: 'Servers running',
      percent: metrics.serversRunningPercent,
      detail: `${metrics.runningServers} of ${totalServers} running`,
      tone: availabilityTone(
        metrics.runningServers,
        totalServers,
        (metrics.crashedServers ?? 0) > 0,
      ),
    })
  }

  return (
    <AllocationLedger
      title="Capacity"
      headerAction={
        <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
          {nodes.length} {nodes.length === 1 ? 'node' : 'nodes'}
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
