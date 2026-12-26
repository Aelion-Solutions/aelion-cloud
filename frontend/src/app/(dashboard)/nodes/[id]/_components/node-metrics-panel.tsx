'use client'

import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { formatChartAxisTime, type TelemetryRange } from '@/lib/format-date'
import { formatMemoryMiB, formatMemoryRatio } from '@/lib/format-memory'
import {
  getNodeAllocatableDiskMb,
  getNodeAllocatableMemoryMb,
  getNodeDiskWarningThreshold,
  getNodeHostDisk,
  getNodeHostMemory,
  getNodeMemoryWarningThreshold,
} from '@/lib/node-capacity'
import {
  AllocationLedger,
  SkeletonBlock,
  SplitDetail,
  TelemetryStage,
  type AllocationLedgerItem,
  type ProgressMeterTone,
  type TelemetryMetricTab,
  type TelemetryPoint,
  type TelemetryStatItem,
} from '@/ui'
import type { MetricsRange, NodeApiResponse, NodeMetricsResponse } from '@/types'

const NODE_RANGES: readonly TelemetryRange[] = ['1h', '24h', '7d', '30d']

type NodeMetricKey = 'cpu' | 'memory' | 'disk' | 'players'

const METRIC_TABS: readonly TelemetryMetricTab[] = [
  { id: 'cpu', label: 'CPU usage' },
  { id: 'memory', label: 'Memory used' },
  { id: 'disk', label: 'Disk used' },
  { id: 'players', label: 'Servers & players' },
]

interface NodeMetricsPanelProps {
  nodeId: string
  node?: NodeApiResponse
}

function getCapacityTone(percent: number, warningAt: number): ProgressMeterTone {
  if (percent >= warningAt + 10) return 'fault'
  if (percent >= warningAt) return 'warn'
  return 'neutral'
}

function buildAllocationItems(node: NodeApiResponse): AllocationLedgerItem[] {
  const cpuAllocated = Math.max(0, node.allocatedResources.cpu)
  const cpuTotal = node.resources.cpu
  const cpuPercent = cpuTotal > 0 ? Math.min(100, (cpuAllocated / cpuTotal) * 100) : 0

  const memAllocated = Math.max(0, node.allocatedResources.memory)
  const memAllocatable = getNodeAllocatableMemoryMb(node)
  const memPercent = memAllocatable > 0 ? Math.min(100, (memAllocated / memAllocatable) * 100) : 0
  const memWarnAt = getNodeMemoryWarningThreshold(node)

  const diskAllocated = Math.max(0, node.allocatedResources.disk)
  const diskAllocatable = getNodeAllocatableDiskMb(node)
  const diskPercent = diskAllocatable > 0 ? Math.min(100, (diskAllocated / diskAllocatable) * 100) : 0
  const diskWarnAt = getNodeDiskWarningThreshold(node)

  const hostMemory = getNodeHostMemory(node)
  const hostDisk = getNodeHostDisk(node)

  const items: AllocationLedgerItem[] = [
    {
      id: 'cpu',
      label: 'CPU cores',
      percent: cpuPercent,
      detail: `${cpuAllocated} / ${cpuTotal} cores`,
      tone: getCapacityTone(cpuPercent, 85),
    },
    {
      id: 'memory',
      label: 'Memory allocated',
      percent: memPercent,
      detail: formatMemoryRatio(memAllocated, memAllocatable),
      tone: getCapacityTone(memPercent, memWarnAt),
    },
  ]

  if (hostMemory && hostMemory.used != null && hostMemory.usedPercent != null) {
    items.push({
      id: 'host-memory',
      label: 'Host memory',
      percent: hostMemory.usedPercent,
      detail: formatMemoryRatio(hostMemory.used, hostMemory.total),
      tone: getCapacityTone(hostMemory.usedPercent, memWarnAt),
    })
  }

  items.push({
    id: 'disk',
    label: 'Disk allocated',
    percent: diskPercent,
    detail: formatMemoryRatio(diskAllocated, diskAllocatable),
    tone: getCapacityTone(diskPercent, diskWarnAt),
  })

  if (hostDisk && hostDisk.used != null && hostDisk.usedPercent != null) {
    items.push({
      id: 'host-disk',
      label: 'Host disk',
      percent: hostDisk.usedPercent,
      detail: formatMemoryRatio(hostDisk.used, hostDisk.total),
      tone: getCapacityTone(hostDisk.usedPercent, diskWarnAt),
    })
  }

  return items
}

export function NodeMetricsPanel({ nodeId, node }: NodeMetricsPanelProps) {
  const [range, setRange] = useState<MetricsRange>('24h')
  const [activeMetric, setActiveMetric] = useState<NodeMetricKey>('cpu')

  const metricsQuery = useQuery({
    queryKey: ['node-metrics', nodeId, range],
    enabled: Boolean(nodeId),
    retry: false,
    queryFn: async (): Promise<NodeMetricsResponse | null> => {
      try {
        const response = await api.get(`/api/nodes/${encodeURIComponent(nodeId)}/metrics?range=${range}`)
        const payload = response.data?.data as NodeMetricsResponse | undefined
        if (!payload || !Array.isArray(payload.points)) return null
        return payload
      } catch {
        return null
      }
    },
  })

  const rawPoints = useMemo(
    () => (Array.isArray(metricsQuery.data?.points) ? metricsQuery.data.points : []),
    [metricsQuery.data],
  )

  const stageSeries = useMemo(() => {
    if (rawPoints.length === 0) {
      return {
        points: [] as TelemetryPoint[],
        stats: [] as TelemetryStatItem[],
        peakLabel: undefined as string | undefined,
        valueUnit: '',
        valueLabel: 'Value',
      }
    }

    if (activeMetric === 'cpu') {
      const points: TelemetryPoint[] = rawPoints.map((pt) => ({
        timestamp: formatChartAxisTime(pt.timestamp, range),
        value: Math.round((pt.cpuPercent ?? 0) * 10) / 10,
      }))
      const values = points.map((p) => p.value)
      const current = values[values.length - 1] ?? 0
      const peak = Math.max(...values)
      const avg = values.reduce((acc, v) => acc + v, 0) / values.length
      return {
        points,
        stats: [
          { id: 'current', label: 'Current', value: `${current.toFixed(1)}%` },
          { id: 'avg', label: 'Average', value: `${avg.toFixed(1)}%` },
          { id: 'peak', label: 'Peak', value: `${peak.toFixed(1)}%` },
        ],
        peakLabel: `Peak ${peak.toFixed(1)}%`,
        valueUnit: '%',
        valueLabel: 'CPU usage',
      }
    }

    if (activeMetric === 'memory' || activeMetric === 'disk') {
      const rawMb = rawPoints.map((pt) =>
        Math.max(0, activeMetric === 'memory' ? (pt.memoryUsedMb ?? 0) : (pt.diskUsedMb ?? 0)),
      )
      const peakMb = Math.max(...rawMb, 0)
      const useGiB = peakMb >= 1024
      const points: TelemetryPoint[] = rawPoints.map((pt, idx) => {
        const mb = rawMb[idx] ?? 0
        const value = useGiB ? Math.round((mb / 1024) * 10) / 10 : Math.round(mb)
        return {
          timestamp: formatChartAxisTime(pt.timestamp, range),
          value,
        }
      })
      const currentMb = rawMb[rawMb.length - 1] ?? 0
      const avgMb = rawMb.reduce((acc, v) => acc + v, 0) / rawMb.length
      return {
        points,
        stats: [
          { id: 'current', label: 'Current', value: formatMemoryMiB(currentMb) },
          { id: 'avg', label: 'Average', value: formatMemoryMiB(avgMb) },
          { id: 'peak', label: 'Peak', value: formatMemoryMiB(peakMb) },
        ],
        peakLabel: `Peak ${formatMemoryMiB(peakMb)}`,
        valueUnit: useGiB ? ' GiB' : ' MiB',
        valueLabel: activeMetric === 'memory' ? 'Memory used' : 'Disk used',
      }
    }

    const points: TelemetryPoint[] = rawPoints.map((pt) => ({
      timestamp: formatChartAxisTime(pt.timestamp, range),
      value: pt.playerCount ?? 0,
      secondaryValue: pt.serverCount ?? 0,
    }))
    const latest = rawPoints[rawPoints.length - 1]
    const peakPlayers = Math.max(...rawPoints.map((pt) => pt.playerCount ?? 0))
    const peakServers = Math.max(...rawPoints.map((pt) => pt.serverCount ?? 0))
    return {
      points,
      stats: [
        { id: 'players', label: 'Players', value: String(latest?.playerCount ?? 0) },
        { id: 'peak-players', label: 'Peak players', value: String(peakPlayers) },
        { id: 'servers', label: 'Running servers', value: String(latest?.serverCount ?? peakServers) },
      ],
      peakLabel: `Peak ${peakPlayers} players`,
      valueUnit: '',
      valueLabel: 'Players',
    }
  }, [rawPoints, activeMetric, range])

  const allocationItems = useMemo(() => (node ? buildAllocationItems(node) : []), [node])

  const telemetryNode = metricsQuery.isLoading ? (
    <div className="space-y-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5">
      <div className="flex items-center justify-between">
        <SkeletonBlock className="h-5 w-36" />
        <SkeletonBlock className="h-8 w-44" />
      </div>
      <SkeletonBlock className="h-[240px] w-full" />
    </div>
  ) : (
    <TelemetryStage
      title="Node telemetry"
      ranges={NODE_RANGES}
      activeRange={range}
      onRangeChange={(nextRange) => setRange(nextRange)}
      metrics={METRIC_TABS}
      activeMetric={activeMetric}
      onMetricChange={(id) => setActiveMetric(id as NodeMetricKey)}
      stats={stageSeries.stats}
      peakLabel={stageSeries.peakLabel}
      points={stageSeries.points}
      valueUnit={stageSeries.valueUnit}
      valueLabel={stageSeries.valueLabel}
      emptyMessage={`No historical node metrics for the last ${range}`}
    />
  )

  if (!node) {
    return telemetryNode
  }

  return (
    <SplitDetail
      ratio="8/4"
      primary={telemetryNode}
      secondary={
        <AllocationLedger
          title="Resource Allocation"
          items={allocationItems}
          className="h-full"
        />
      }
    />
  )
}
