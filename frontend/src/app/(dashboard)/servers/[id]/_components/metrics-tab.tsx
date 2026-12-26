'use client'

import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ServerStatus, formatDuration } from '@aelion/shared'
import { usePanelSubscription, type ServerStatsPoint } from '@/lib/rpc'
import { api } from '@/lib/api'
import { formatChartAxisTime } from '@/lib/format-date'
import { formatMemoryRatio } from '@/lib/format-memory'
import {
  EmptyView,
  InlineNotice,
  Tag,
  TelemetryStage,
  type TelemetryMetricTab,
  type TelemetryPoint,
  type TelemetryStatItem,
} from '@/ui'
import { Gauge } from 'lucide-react'
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { TabBody, TabShell } from './tab-shell'
import type { MetricsRange, ServerMetricsResponse } from '@/types/api-responses'

const MAX_POINTS = 120
const METRICS_RANGES: readonly MetricsRange[] = ['1h', '24h', '7d', '30d']

type MetricTabId = 'cpu' | 'memory' | 'players' | 'tick'

const METRIC_TABS: readonly TelemetryMetricTab[] = [
  { id: 'cpu', label: 'CPU' },
  { id: 'memory', label: 'Memory' },
  { id: 'players', label: 'Players' },
  { id: 'tick', label: 'TPS & MSPT' },
]

interface MetricsTabProps {
  serverId: string
  serverStatus: ServerStatus
  allocatedMemoryMb: number
  lastBootDurationMs?: number | null
  initialStats?: ServerStatsPoint | null
}

interface ChartPoint {
  timestampMs: number
  time: string
  cpu: number
  memory: number
  players: number
  tps: number | null
  mspt: number | null
}

function pushPoint(buffer: ChartPoint[], point: ChartPoint): ChartPoint[] {
  const next = [...buffer, point]
  return next.length > MAX_POINTS ? next.slice(next.length - MAX_POINTS) : next
}

function formatBootDuration(ms: number): string {
  if (ms < 1000) return `${ms} ms`
  const seconds = ms / 1000
  if (seconds < 60) return `${seconds.toFixed(1)} s`
  return formatDuration(Math.round(seconds))
}

function toChartPoint(stats: ServerStatsPoint, range: MetricsRange = '1h'): ChartPoint {
  const tsMs = new Date(stats.timestamp).getTime()
  return {
    timestampMs: Number.isFinite(tsMs) ? tsMs : Date.now(),
    time: formatChartAxisTime(stats.timestamp, range),
    cpu: Math.round(stats.cpu * 10) / 10,
    memory: stats.memory,
    players: stats.players,
    tps:
      typeof stats.tps === 'number' && Number.isFinite(stats.tps)
        ? Math.round(stats.tps * 10) / 10
        : null,
    mspt:
      typeof stats.mspt === 'number' && Number.isFinite(stats.mspt)
        ? Math.round(stats.mspt * 10) / 10
        : null,
  }
}

function RazorTooltip({
  active,
  payload,
  label,
  unit,
}: {
  active?: boolean
  label?: string | number
  payload?: ReadonlyArray<{ value?: number | string | null; dataKey?: string }>
  unit: string
}) {
  if (!active || !payload?.length) return null
  const value = payload[0]?.value
  if (typeof value !== 'number') return null

  return (
    <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] px-3 py-2 text-[0.75rem] shadow-md">
      <p className="font-mono text-[var(--ae-text-muted)]">{label}</p>
      <p className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
        {unit === '%' ? value.toFixed(1) : value}
        {unit === '%' ? '%' : unit ? ` ${unit}` : ''}
      </p>
    </div>
  )
}

function TickTooltip({
  active,
  payload,
  label,
}: {
  active?: boolean
  label?: string | number
  payload?: ReadonlyArray<{ value?: number | string | null; dataKey?: string }>
}) {
  if (!active || !payload?.length) return null
  const tpsEntry = payload.find((p) => p.dataKey === 'tps')
  const msptEntry = payload.find((p) => p.dataKey === 'mspt')

  return (
    <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] px-3 py-2 text-[0.75rem] shadow-md">
      <p className="font-mono text-[var(--ae-text-muted)]">{label}</p>
      {typeof tpsEntry?.value === 'number' && (
        <p className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
          TPS: {tpsEntry.value.toFixed(1)}
        </p>
      )}
      {typeof msptEntry?.value === 'number' && (
        <p className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
          MSPT: {msptEntry.value.toFixed(1)} ms
        </p>
      )}
    </div>
  )
}

function RazorSeriesChart({
  data,
  dataKey,
  stroke,
  unit,
  yDomain,
  height = 240,
}: {
  data: ChartPoint[]
  dataKey: 'cpu' | 'memory' | 'players'
  stroke: string
  unit: string
  yDomain: [number, number | 'auto']
  height?: number
}) {
  return (
    <ResponsiveContainer width="100%" height={height}>
      <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
        <CartesianGrid stroke="var(--ae-border-subtle)" vertical={false} />
        <XAxis
          dataKey="time"
          tick={{ fontSize: 11, fill: 'var(--ae-text-muted)' }}
          tickLine={false}
          axisLine={{ stroke: 'var(--ae-border-subtle)' }}
          minTickGap={48}
          interval="preserveStartEnd"
        />
        <YAxis
          domain={yDomain}
          tick={{ fontSize: 11, fill: 'var(--ae-text-muted)' }}
          tickLine={false}
          axisLine={false}
          width={44}
        />
        <Tooltip
          content={({ active, payload, label }) => (
            <RazorTooltip active={active} payload={payload} label={label} unit={unit} />
          )}
          cursor={{ stroke: 'var(--ae-border-control)', strokeWidth: 1 }}
        />
        <Area
          type="linear"
          dataKey={dataKey}
          stroke={stroke}
          strokeWidth={2}
          fill="none"
          fillOpacity={0}
          baseValue={0}
          dot={false}
          activeDot={{ r: 3, strokeWidth: 0, fill: stroke }}
          isAnimationActive={false}
        />
      </AreaChart>
    </ResponsiveContainer>
  )
}

function RazorTickChart({
  data,
  height = 140,
}: {
  data: ChartPoint[]
  height?: number
}) {
  return (
    <ResponsiveContainer width="100%" height={height}>
      <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
        <CartesianGrid stroke="var(--ae-border-subtle)" vertical={false} />
        <XAxis
          dataKey="time"
          tick={{ fontSize: 11, fill: 'var(--ae-text-muted)' }}
          tickLine={false}
          axisLine={{ stroke: 'var(--ae-border-subtle)' }}
          minTickGap={48}
          interval="preserveStartEnd"
        />
        <YAxis
          domain={[0, 'auto']}
          tick={{ fontSize: 11, fill: 'var(--ae-text-muted)' }}
          tickLine={false}
          axisLine={false}
          width={44}
        />
        <Tooltip
          content={({ active, payload, label }) => (
            <TickTooltip active={active} payload={payload} label={label} />
          )}
          cursor={{ stroke: 'var(--ae-border-control)', strokeWidth: 1 }}
        />
        <Area
          type="linear"
          dataKey="tps"
          stroke="var(--ae-accent)"
          strokeWidth={2}
          fill="none"
          fillOpacity={0}
          connectNulls
          dot={false}
          activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--ae-accent)' }}
          isAnimationActive={false}
        />
        <Area
          type="linear"
          dataKey="mspt"
          stroke="var(--ae-text-secondary)"
          strokeWidth={2}
          fill="none"
          fillOpacity={0}
          connectNulls
          dot={false}
          activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--ae-text-secondary)' }}
          isAnimationActive={false}
        />
      </AreaChart>
    </ResponsiveContainer>
  )
}

export function MetricsTab({
  serverId,
  serverStatus,
  allocatedMemoryMb,
  lastBootDurationMs,
  initialStats = null,
}: MetricsTabProps) {
  const [range, setRange] = useState<MetricsRange>('1h')
  const [activeMetric, setActiveMetric] = useState<MetricTabId>('cpu')
  const [latest, setLatest] = useState<ServerStatsPoint | null>(() =>
    initialStats && initialStats.serverId === serverId ? initialStats : null,
  )
  const [liveHistory, setLiveHistory] = useState<ChartPoint[]>(() => {
    if (!initialStats || initialStats.serverId !== serverId) return []
    return [toChartPoint(initialStats, '1h')]
  })

  const historicalQuery = useQuery({
    queryKey: ['server-metrics', serverId, range],
    enabled: Boolean(serverId),
    retry: false,
    refetchInterval: range === '1h' ? 60000 : false,
    queryFn: async (): Promise<ServerMetricsResponse | null> => {
      try {
        const response = await api.get(
          `/api/servers/${encodeURIComponent(serverId)}/metrics?range=${range}`,
        )
        const payload = response.data?.data as ServerMetricsResponse | undefined
        if (!payload || !Array.isArray(payload.points)) return null
        return payload
      } catch {
        return null
      }
    },
  })

  useEffect(() => {
    if (!initialStats || initialStats.serverId !== serverId) return
    setLatest((prev) => {
      if (!prev) return initialStats
      if (new Date(initialStats.timestamp).getTime() > new Date(prev.timestamp).getTime()) {
        return initialStats
      }
      return prev
    })
    setLiveHistory((prev) => (prev.length > 0 ? prev : [toChartPoint(initialStats, '1h')]))
  }, [initialStats, serverId])

  const memoryMax = useMemo<number>(() => {
    if (allocatedMemoryMb > 0) return allocatedMemoryMb
    const statsMemoryMax = latest?.memoryMax
    if (typeof statsMemoryMax === 'number' && statsMemoryMax > 0) return statsMemoryMax
    return 0
  }, [allocatedMemoryMb, latest?.memoryMax])

  const onServerStats = useCallback(
    (stats: ServerStatsPoint) => {
      if (stats.serverId !== serverId) return
      setLatest(stats)
      setLiveHistory((prev) => pushPoint(prev, toChartPoint(stats, '1h')))
    },
    [serverId],
  )

  usePanelSubscription({ serverIds: [serverId] }, { onServerStats })

  const historicalPoints = useMemo<ChartPoint[]>(() => {
    const raw = historicalQuery.data?.points
    if (!Array.isArray(raw) || raw.length === 0) return []
    return raw.map((point) => {
      const tsMs = new Date(point.timestamp).getTime()
      const memoryMb = Math.round((point.memoryBytes ?? 0) / (1024 * 1024))
      return {
        timestampMs: Number.isFinite(tsMs) ? tsMs : 0,
        time: formatChartAxisTime(point.timestamp, range),
        cpu: Math.round((point.cpuPercent ?? 0) * 10) / 10,
        memory: memoryMb,
        players: point.players ?? 0,
        tps:
          typeof point.tps === 'number' && Number.isFinite(point.tps)
            ? Math.round(point.tps * 10) / 10
            : null,
        mspt:
          typeof point.mspt === 'number' && Number.isFinite(point.mspt)
            ? Math.round(point.mspt * 10) / 10
            : null,
      }
    })
  }, [historicalQuery.data?.points, range])

  const blendedHistory = useMemo<ChartPoint[]>(() => {
    if (range !== '1h') {
      return historicalPoints
    }
    if (historicalPoints.length === 0) {
      return liveHistory
    }
    const lastHistTs = historicalPoints[historicalPoints.length - 1]?.timestampMs ?? 0
    const newerLive = liveHistory.filter((pt) => pt.timestampMs > lastHistTs)
    return [...historicalPoints, ...newerLive]
  }, [range, historicalPoints, liveHistory])

  const hasTickData = blendedHistory.some((pt) => pt.tps !== null || pt.mspt !== null)

  let latestTick: { tps: number | null; mspt: number | null } = { tps: null, mspt: null }
  if (latest && (typeof latest.tps === 'number' || typeof latest.mspt === 'number')) {
    latestTick = { tps: latest.tps ?? null, mspt: latest.mspt ?? null }
  } else {
    for (let i = blendedHistory.length - 1; i >= 0; i -= 1) {
      const pt = blendedHistory[i]
      if (pt && (pt.tps !== null || pt.mspt !== null)) {
        latestTick = { tps: pt.tps, mspt: pt.mspt }
        break
      }
    }
  }

  const latestSample = blendedHistory.length > 0 ? blendedHistory[blendedHistory.length - 1] : null
  const displayCpu = latest ? latest.cpu : (latestSample?.cpu ?? null)
  const displayMemory = latest ? latest.memory : (latestSample?.memory ?? null)
  const displayPlayers = latest ? latest.players : (latestSample?.players ?? null)

  const memoryPercent = useMemo(() => {
    if (displayMemory === null || !memoryMax) return 0
    return Math.min(100, Math.round((displayMemory / memoryMax) * 100))
  }, [displayMemory, memoryMax])

  const isRunning = serverStatus === ServerStatus.RUNNING
  const hasBoot =
    typeof lastBootDurationMs === 'number' &&
    Number.isFinite(lastBootDurationMs) &&
    lastBootDurationMs >= 0

  const stagePoints = useMemo<TelemetryPoint[]>(() => {
    return blendedHistory.map((pt) => {
      if (activeMetric === 'memory') return { timestamp: pt.time, value: pt.memory }
      if (activeMetric === 'players') return { timestamp: pt.time, value: pt.players }
      if (activeMetric === 'tick') return { timestamp: pt.time, value: pt.tps ?? 0 }
      return { timestamp: pt.time, value: pt.cpu }
    })
  }, [blendedHistory, activeMetric])

  const stageUnit =
    activeMetric === 'cpu'
      ? ' %'
      : activeMetric === 'memory'
        ? ' MiB'
        : activeMetric === 'tick'
          ? ' TPS'
          : ''

  const stageValueLabel =
    activeMetric === 'cpu'
      ? 'CPU'
      : activeMetric === 'memory'
        ? 'Memory'
        : activeMetric === 'players'
          ? 'Players'
          : 'TPS'

  const statsItems = useMemo<TelemetryStatItem[]>(() => {
    const items: TelemetryStatItem[] = [
      {
        id: 'cpu',
        label: 'CPU',
        value: displayCpu !== null ? `${displayCpu.toFixed(1)}%` : '—',
      },
      {
        id: 'memory',
        label: displayMemory !== null && memoryMax > 0 ? `Memory (${memoryPercent}%)` : 'Memory',
        value: displayMemory !== null ? `${displayMemory} / ${memoryMax || '—'} MB` : '—',
        delta:
          displayMemory !== null && memoryMax > 0
            ? formatMemoryRatio(displayMemory, memoryMax)
            : undefined,
      },
      {
        id: 'players',
        label: 'Players',
        value: displayPlayers !== null ? String(displayPlayers) : '—',
      },
      {
        id: 'tick',
        label: 'TPS / MSPT',
        value:
          latestTick.tps !== null || latestTick.mspt !== null
            ? `${latestTick.tps !== null ? latestTick.tps.toFixed(1) : '—'} / ${latestTick.mspt !== null ? `${latestTick.mspt.toFixed(1)}ms` : '—'}`
            : '—',
      },
      {
        id: 'uptime',
        label: 'Uptime',
        value: latest ? formatDuration(latest.uptime) : '—',
      },
      {
        id: 'boot',
        label: 'Boot',
        value: hasBoot ? formatBootDuration(lastBootDurationMs) : '—',
      },
    ]
    return items
  }, [
    displayCpu,
    displayMemory,
    memoryMax,
    memoryPercent,
    displayPlayers,
    latestTick.tps,
    latestTick.mspt,
    latest,
    hasBoot,
    lastBootDurationMs,
  ])

  if (!isRunning && historicalPoints.length === 0) {
    return (
      <TabShell>
        <TabBody className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
              Server telemetry
            </span>
            <div
              role="group"
              aria-label="Metrics time range"
              className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
            >
              {METRICS_RANGES.map((option) => (
                <button
                  key={option}
                  type="button"
                  aria-pressed={range === option}
                  onClick={() => setRange(option)}
                  className={
                    range === option
                      ? 'h-7 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-surface)] px-2.5 font-mono text-[0.75rem] font-medium text-[var(--ae-text-primary)] shadow-xs'
                      : 'h-7 rounded-[var(--ae-radius-sm)] px-2.5 font-mono text-[0.75rem] font-medium text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]'
                  }
                >
                  {option}
                </button>
              ))}
            </div>
          </div>

          <EmptyView
            icon={Gauge}
            title="Server is not running"
            description="Start the server to view live performance metrics"
            action={
              hasBoot ? (
                <Tag tone="mono">Last boot: {formatBootDuration(lastBootDurationMs)}</Tag>
              ) : undefined
            }
          />
        </TabBody>
      </TabShell>
    )
  }

  const renderFocalChart = (): ReactNode => {
    if (activeMetric === 'tick') {
      if (!hasTickData) {
        return (
          <div className="flex h-[240px] items-center justify-center rounded-[var(--ae-radius-sm)] border border-dashed border-[var(--ae-border-subtle)] text-[0.8125rem] text-[var(--ae-text-muted)]">
            TPS &amp; MSPT telemetry appears once reported by Aero
          </div>
        )
      }
      return <RazorTickChart data={blendedHistory} height={240} />
    }
    if (activeMetric === 'memory') {
      return (
        <RazorSeriesChart
          data={blendedHistory}
          dataKey="memory"
          stroke="var(--ae-accent)"
          unit="MiB"
          yDomain={[0, memoryMax || 'auto']}
          height={240}
        />
      )
    }
    if (activeMetric === 'players') {
      return (
        <RazorSeriesChart
          data={blendedHistory}
          dataKey="players"
          stroke="var(--ae-accent)"
          unit="players"
          yDomain={[0, 'auto']}
          height={240}
        />
      )
    }
    return (
      <RazorSeriesChart
        data={blendedHistory}
        dataKey="cpu"
        stroke="var(--ae-accent)"
        unit="%"
        yDomain={[0, 'auto']}
        height={240}
      />
    )
  }

  const companionSeries = METRIC_TABS.filter((tab) => tab.id !== activeMetric)

  return (
    <div className="space-y-4">
      {!isRunning && historicalPoints.length > 0 && (
        <InlineNotice
          tone="active"
          title={`Server is not running. Displaying stored historical metrics for the last ${range}`}
        />
      )}

      {blendedHistory.length === 0 ? (
        <TabShell>
          <TabBody className="space-y-3">
            <TelemetryStage
              title="Server telemetry"
              ranges={METRICS_RANGES}
              activeRange={range}
              onRangeChange={setRange}
              metrics={METRIC_TABS}
              activeMetric={activeMetric}
              onMetricChange={(id) => setActiveMetric(id as MetricTabId)}
              stats={isRunning ? statsItems : undefined}
              peakLabel={
                historicalQuery.data?.resolution
                  ? `${historicalQuery.data.resolution} buckets`
                  : undefined
              }
              points={[]}
              emptyMessage={
                range === '1h'
                  ? 'Waiting for metrics'
                  : `No metrics for ${range}`
              }
              className="border-0"
            />
          </TabBody>
        </TabShell>
      ) : (
        <>
          <TelemetryStage
            title="Server telemetry"
            ranges={METRICS_RANGES}
            activeRange={range}
            onRangeChange={setRange}
            metrics={METRIC_TABS}
            activeMetric={activeMetric}
            onMetricChange={(id) => setActiveMetric(id as MetricTabId)}
            stats={isRunning ? statsItems : undefined}
            peakLabel={
              historicalQuery.data?.resolution
                ? `${historicalQuery.data.resolution} buckets`
                : undefined
            }
            points={stagePoints}
            valueUnit={stageUnit}
            valueLabel={stageValueLabel}
            renderChart={renderFocalChart}
          />

          {/* Compact companion traces (strictly neutral graphite razor 2px lines, zero rainbow fills) */}
          <div className="grid gap-3 lg:grid-cols-3">
            {companionSeries.map((series) => (
              <div
                key={series.id}
                className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-3"
              >
                <div className="mb-2 flex items-center justify-between text-[0.75rem] font-medium text-[var(--ae-text-secondary)]">
                  <span>{series.label}</span>
                </div>
                {series.id === 'tick' ? (
                  hasTickData ? (
                    <RazorTickChart data={blendedHistory} height={120} />
                  ) : (
                    <div className="flex h-[120px] items-center justify-center text-center text-[0.75rem] text-[var(--ae-text-muted)]">
                      TPS &amp; MSPT telemetry appears once reported by Aero
                    </div>
                  )
                ) : series.id === 'memory' ? (
                  <RazorSeriesChart
                    data={blendedHistory}
                    dataKey="memory"
                    stroke="var(--ae-text-secondary)"
                    unit="MiB"
                    yDomain={[0, memoryMax || 'auto']}
                    height={120}
                  />
                ) : series.id === 'players' ? (
                  <RazorSeriesChart
                    data={blendedHistory}
                    dataKey="players"
                    stroke="var(--ae-text-secondary)"
                    unit="players"
                    yDomain={[0, 'auto']}
                    height={120}
                  />
                ) : (
                  <RazorSeriesChart
                    data={blendedHistory}
                    dataKey="cpu"
                    stroke="var(--ae-text-secondary)"
                    unit="%"
                    yDomain={[0, 'auto']}
                    height={120}
                  />
                )}
              </div>
            ))}
          </div>
        </>
      )}
    </div>
  )
}
