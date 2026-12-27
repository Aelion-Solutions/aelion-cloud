'use client'

import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import {
  SkeletonBlock,
  TelemetryStage,
  type TelemetryMetricTab,
  type TelemetryPoint,
  type TelemetryStatItem,
} from '@/ui'
import { api } from '@/lib/api'
import { formatChartAxisTime, type TelemetryRange } from '@/lib/format-date'
import { formatBytes, formatBytesRatio } from '@/lib/format-memory'
import { useI18n } from '@/lib/i18n'
import type { FleetMetricsResponse, MetricsRange } from '@/types/api-responses'
import { formatDeltaBaseline } from './dashboard-helpers'

const FLEET_RANGES: readonly TelemetryRange[] = ['1h', '24h', '7d', '30d']

type FleetMetricTab = 'players' | 'resources' | 'tick'

interface FleetChartPoint {
  time: string
  totalPlayers: number
  runningServers: number
  avgCpuPercent: number
  totalCpuPercent: number
  memoryPercent: number
  memoryUsedBytes: number
  memoryCapacityBytes: number
  memoryUsedGib: number
  avgTps: number | null
  avgMspt: number | null
}

interface FleetTooltipEntry {
  value?: number | string | null
  dataKey?: string
  name?: string
  payload?: FleetChartPoint
}

const BYTES_PER_GIB = 1024 * 1024 * 1024

function roundOneDecimal(value: number): number {
  return Math.round(value * 10) / 10
}

function FleetChartTooltip({
  active,
  label,
  payload,
  tab,
}: {
  active?: boolean
  label?: string | number
  payload?: ReadonlyArray<FleetTooltipEntry>
  tab: FleetMetricTab
}) {
  if (!active || !payload?.length) return null
  const point = payload[0]?.payload
  if (!point) return null

  return (
    <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] px-3 py-2 text-[0.75rem] text-[var(--ae-text-primary)] shadow-md">
      <p className="font-mono text-[var(--ae-text-muted)]">{label}</p>
      {tab === 'players' ? (
        <>
          <p className="mt-1 font-mono font-medium tabular-nums">
            Players: {point.totalPlayers.toLocaleString('en-US')}
          </p>
          <p className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-secondary)]">
            Running servers: {point.runningServers.toLocaleString('en-US')}
          </p>
        </>
      ) : null}
      {tab === 'resources' ? (
        <>
          <p className="mt-1 font-mono font-medium tabular-nums">
            Memory:{' '}
            {point.memoryCapacityBytes > 0
              ? `${formatBytesRatio(point.memoryUsedBytes, point.memoryCapacityBytes)} (${point.memoryPercent.toFixed(1)}%)`
              : formatBytes(point.memoryUsedBytes)}
          </p>
          <p className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-secondary)]">
            Avg CPU: {point.avgCpuPercent.toFixed(1)}% (Total {point.totalCpuPercent.toFixed(1)}%)
          </p>
        </>
      ) : null}
      {tab === 'tick' ? (
        <>
          <p className="mt-1 font-mono font-medium tabular-nums">
            Avg TPS: {point.avgTps !== null ? point.avgTps.toFixed(1) : '—'}
          </p>
          <p className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-secondary)]">
            Avg MSPT: {point.avgMspt !== null ? `${point.avgMspt.toFixed(1)} ms` : '—'}
          </p>
        </>
      ) : null}
    </div>
  )
}

function SeriesLegend({
  primaryLabel,
  secondaryLabel,
}: {
  primaryLabel: string
  secondaryLabel: string
}) {
  return (
    <div className="mb-2 flex flex-wrap items-center justify-end gap-4 text-[0.75rem] text-[var(--ae-text-muted)]">
      <span className="inline-flex items-center gap-1.5">
        <span
          aria-hidden="true"
          className="inline-block h-0.5 w-3.5 rounded-[var(--ae-radius-full)] bg-[var(--ae-accent)]"
        />
        <span>{primaryLabel}</span>
      </span>
      <span className="inline-flex items-center gap-1.5">
        <span
          aria-hidden="true"
          className="inline-block h-0 w-3.5 border-t border-dashed border-[var(--ae-text-muted)]"
        />
        <span>{secondaryLabel}</span>
      </span>
    </div>
  )
}

export interface FleetMetricsPanelProps {
  enabled?: boolean
  className?: string
}

export function FleetMetricsPanel({ enabled = true, className }: FleetMetricsPanelProps) {
  const { intlLocale, t } = useI18n()
  const [range, setRange] = useState<MetricsRange>('24h')
  const [activeTab, setActiveTab] = useState<FleetMetricTab>('players')

  const fleetTabs = useMemo<readonly TelemetryMetricTab[]>(
    () => [
      { id: 'players', label: t('dashboard.telemetry.tab.players') },
      { id: 'resources', label: t('dashboard.telemetry.tab.resources') },
      { id: 'tick', label: t('dashboard.telemetry.tab.tick') },
    ],
    [t],
  )

  const fleetQuery = useQuery({
    queryKey: ['fleet-metrics', range],
    enabled,
    retry: false,
    refetchInterval: range === '1h' ? 60_000 : false,
    queryFn: async (): Promise<FleetMetricsResponse | null> => {
      try {
        const response = await api.get(`/api/metrics/fleet?range=${range}`)
        const payload = response.data?.data as FleetMetricsResponse | undefined
        if (!payload || !Array.isArray(payload.points)) return null
        return payload
      } catch {
        return null
      }
    },
  })

  const rawPoints = fleetQuery.data?.points
  const fleetResolution = fleetQuery.data?.resolution

  const chartData = useMemo<FleetChartPoint[]>(() => {
    if (!Array.isArray(rawPoints)) return []
    return rawPoints.map((pt) => {
      const memUsedBytes = pt.totalMemoryBytes ?? 0
      const memCapBytes = pt.totalMemoryCapacityBytes ?? 0
      const memPct =
        memCapBytes > 0 ? Math.min(100, Math.max(0, (memUsedBytes / memCapBytes) * 100)) : 0
      return {
        time: formatChartAxisTime(pt.timestamp, range, { locale: intlLocale }),
        totalPlayers: pt.totalPlayers ?? 0,
        runningServers: pt.runningServers ?? 0,
        avgCpuPercent: roundOneDecimal(pt.avgCpuPercent ?? 0),
        totalCpuPercent: roundOneDecimal(pt.totalCpuPercent ?? 0),
        memoryPercent: roundOneDecimal(memPct),
        memoryUsedBytes: memUsedBytes,
        memoryCapacityBytes: memCapBytes,
        memoryUsedGib: roundOneDecimal(memUsedBytes / BYTES_PER_GIB),
        avgTps:
          typeof pt.avgTps === 'number' && Number.isFinite(pt.avgTps)
            ? roundOneDecimal(pt.avgTps)
            : null,
        avgMspt:
          typeof pt.avgMspt === 'number' && Number.isFinite(pt.avgMspt)
            ? roundOneDecimal(pt.avgMspt)
            : null,
      }
    })
  }, [rawPoints, range, intlLocale])

  const hasEnoughSamples = chartData.length >= 2
  const hasTickData = useMemo(
    () => chartData.some((pt) => pt.avgTps !== null || pt.avgMspt !== null),
    [chartData],
  )
  const hasCapacityData = useMemo(
    () => chartData.some((pt) => pt.memoryCapacityBytes > 0),
    [chartData],
  )

  const summary = useMemo(() => {
    if (!hasEnoughSamples) return null
    let peakPlayers = 0
    let peakPlayersTime = chartData[0].time
    let peakServers = 0
    let peakMemoryPct = 0
    let peakMemoryBytes = 0
    let minTps: number | null = null
    let playerSum = 0
    let cpuSum = 0

    for (const pt of chartData) {
      playerSum += pt.totalPlayers
      cpuSum += pt.avgCpuPercent
      if (pt.totalPlayers >= peakPlayers) {
        peakPlayers = pt.totalPlayers
        peakPlayersTime = pt.time
      }
      if (pt.runningServers > peakServers) peakServers = pt.runningServers
      if (pt.memoryPercent > peakMemoryPct) peakMemoryPct = pt.memoryPercent
      if (pt.memoryUsedBytes > peakMemoryBytes) peakMemoryBytes = pt.memoryUsedBytes
      if (pt.avgTps !== null && (minTps === null || pt.avgTps < minTps)) {
        minTps = pt.avgTps
      }
    }

    const latestPoint = chartData[chartData.length - 1]
    const avgPlayers = playerSum / chartData.length
    const avgCpu = cpuSum / chartData.length

    return {
      peakPlayers,
      peakPlayersTime,
      peakServers,
      peakMemoryPct,
      peakMemoryBytes,
      minTps,
      avgPlayers,
      avgCpu,
      latestPoint,
    }
  }, [chartData, hasEnoughSamples])

  const accessiblePoints = useMemo<TelemetryPoint[]>(() => {
    if (!hasEnoughSamples) return []
    if (activeTab === 'tick' && !hasTickData) return []
    return chartData.map((pt) => {
      if (activeTab === 'players') {
        return {
          timestamp: pt.time,
          value: pt.totalPlayers,
          secondaryValue: pt.runningServers,
        }
      }
      if (activeTab === 'resources') {
        return {
          timestamp: pt.time,
          value: hasCapacityData ? pt.memoryPercent : pt.memoryUsedGib,
          secondaryValue: pt.avgCpuPercent,
        }
      }
      return {
        timestamp: pt.time,
        value: pt.avgTps ?? 0,
        secondaryValue: pt.avgMspt ?? 0,
      }
    })
  }, [activeTab, chartData, hasCapacityData, hasEnoughSamples, hasTickData])

  const stats = useMemo<TelemetryStatItem[]>(() => {
    if (!summary) return []
    const latest = summary.latestPoint
    if (activeTab === 'players') {
      return [
        {
          id: 'active-players',
          label: t('dashboard.telemetry.activePlayers'),
          value: latest.totalPlayers.toLocaleString(intlLocale),
          delta: formatDeltaBaseline(latest.totalPlayers, summary.avgPlayers, range),
        },
        {
          id: 'peak-players',
          label: t('dashboard.telemetry.rangePeak', { range }),
          value: summary.peakPlayers.toLocaleString(intlLocale),
        },
        {
          id: 'running-servers',
          label: t('dashboard.telemetry.runningServers'),
          value: latest.runningServers.toLocaleString(intlLocale),
        },
      ]
    }
    if (activeTab === 'resources') {
      return [
        {
          id: 'memory',
          label: t('dashboard.telemetry.latestMemory'),
          value:
            latest.memoryCapacityBytes > 0
              ? `${formatBytesRatio(latest.memoryUsedBytes, latest.memoryCapacityBytes)} (${latest.memoryPercent.toFixed(1)}%)`
              : formatBytes(latest.memoryUsedBytes),
        },
        {
          id: 'avg-cpu',
          label: t('dashboard.telemetry.latestAvgCpu'),
          value: `${latest.avgCpuPercent.toFixed(1)}%`,
          delta: formatDeltaBaseline(latest.avgCpuPercent, summary.avgCpu, range),
        },
      ]
    }
    return [
      {
        id: 'avg-tps',
        label: t('dashboard.telemetry.latestAvgTps'),
        value: latest.avgTps !== null ? latest.avgTps.toFixed(1) : '—',
      },
      {
        id: 'avg-mspt',
        label: t('dashboard.telemetry.latestAvgMspt'),
        value: latest.avgMspt !== null ? `${latest.avgMspt.toFixed(1)} ms` : '—',
      },
    ]
  }, [activeTab, intlLocale, range, summary, t])

  const peakLabel = useMemo(() => {
    if (!summary) return undefined
    const bucketSuffix = fleetResolution ? ` · ${fleetResolution}` : ''
    if (activeTab === 'players') {
      return `Peak ${summary.peakPlayers.toLocaleString('en-US')} · ${summary.peakPlayersTime}${bucketSuffix}`
    }
    if (activeTab === 'resources') {
      const memPeak = hasCapacityData
        ? `${summary.peakMemoryPct.toFixed(1)}%`
        : formatBytes(summary.peakMemoryBytes)
      return `Peak ${memPeak}${bucketSuffix}`
    }
    if (summary.minTps !== null) {
      return `Min ${summary.minTps.toFixed(1)} TPS${bucketSuffix}`
    }
    return undefined
  }, [activeTab, fleetResolution, hasCapacityData, summary])

  if (!enabled) return null

  const valueUnit =
    activeTab === 'resources'
      ? hasCapacityData
        ? '%'
        : ' GiB'
      : activeTab === 'tick'
        ? ' TPS'
        : ''

  const valueLabel =
    activeTab === 'players'
      ? t('dashboard.telemetry.players')
      : activeTab === 'resources'
        ? hasCapacityData
          ? t('dashboard.telemetry.memoryPct')
          : t('dashboard.telemetry.memoryGib')
        : t('dashboard.telemetry.avgTps')

  const emptyMessage =
    activeTab === 'tick' && hasEnoughSamples && !hasTickData
      ? t('dashboard.telemetry.emptyTick')
      : t('dashboard.telemetry.emptyRange', { range })

  if (fleetQuery.isLoading) {
    return (
      <section
        aria-label={t('dashboard.telemetry.title')}
        data-slot="fleet-telemetry-loading"
        className="flex flex-col rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5"
      >
        <div className="flex items-center justify-between gap-3">
          <SkeletonBlock className="h-5 w-32" radius="xs" />
          <SkeletonBlock className="h-8 w-40" radius="sm" />
        </div>
        <SkeletonBlock className="mt-4 h-[240px] w-full" radius="sm" />
      </section>
    )
  }

  return (
    <TelemetryStage
      title={t('dashboard.telemetry.title')}
      ranges={FLEET_RANGES}
      activeRange={range}
      onRangeChange={setRange}
      metrics={fleetTabs}
      activeMetric={activeTab}
      onMetricChange={(id) => setActiveTab(id as FleetMetricTab)}
      stats={stats}
      peakLabel={peakLabel}
      points={accessiblePoints}
      valueUnit={valueUnit}
      valueLabel={valueLabel}
      emptyMessage={emptyMessage}
      className={className}
      renderChart={() => (
        <div>
          {activeTab === 'players' ? (
            <SeriesLegend
              primaryLabel={t('dashboard.telemetry.players')}
              secondaryLabel={t('dashboard.telemetry.runningServers')}
            />
          ) : activeTab === 'resources' ? (
            <SeriesLegend
              primaryLabel={
                hasCapacityData
                  ? t('dashboard.telemetry.memoryPct')
                  : t('dashboard.telemetry.memoryGib')
              }
              secondaryLabel={t('dashboard.telemetry.avgCpuPct')}
            />
          ) : (
            <SeriesLegend
              primaryLabel={t('dashboard.telemetry.avgTps')}
              secondaryLabel={t('dashboard.telemetry.avgMspt')}
            />
          )}

          <ResponsiveContainer width="100%" height={220}>
            <LineChart data={chartData} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
              <CartesianGrid
                strokeDasharray="3 3"
                stroke="var(--ae-border-subtle)"
                vertical={false}
              />
              <XAxis
                dataKey="time"
                tick={{
                  fontSize: 11,
                  fill: 'var(--ae-text-muted)',
                  fontFamily: 'var(--ae-font-sans)',
                }}
                tickLine={false}
                axisLine={{ stroke: 'var(--ae-border-subtle)' }}
                minTickGap={48}
                interval="preserveStartEnd"
              />
              <YAxis
                domain={activeTab === 'resources' && hasCapacityData ? [0, 100] : [0, 'auto']}
                tick={{
                  fontSize: 11,
                  fill: 'var(--ae-text-muted)',
                  fontFamily: 'var(--ae-font-sans)',
                }}
                tickLine={false}
                axisLine={false}
                width={44}
              />
              <Tooltip
                content={({ active, payload, label }) => (
                  <FleetChartTooltip
                    active={active}
                    payload={payload as ReadonlyArray<FleetTooltipEntry> | undefined}
                    label={label}
                    tab={activeTab}
                  />
                )}
                cursor={{
                  stroke: 'var(--ae-border-control)',
                  strokeDasharray: '4 4',
                }}
              />

              {activeTab === 'players' ? (
                <>
                  <Line
                    type="monotone"
                    name="Players"
                    dataKey="totalPlayers"
                    stroke="var(--ae-accent)"
                    strokeWidth={2}
                    dot={false}
                    activeDot={{ r: 3.5, strokeWidth: 0, fill: 'var(--ae-accent)' }}
                    isAnimationActive={false}
                  />
                  <Line
                    type="monotone"
                    name="Running servers"
                    dataKey="runningServers"
                    stroke="var(--ae-text-muted)"
                    strokeWidth={1.5}
                    strokeDasharray="4 4"
                    dot={false}
                    activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--ae-text-muted)' }}
                    isAnimationActive={false}
                  />
                </>
              ) : activeTab === 'resources' ? (
                <>
                  <Line
                    type="monotone"
                    name={hasCapacityData ? 'Memory %' : 'Memory (GiB)'}
                    dataKey={hasCapacityData ? 'memoryPercent' : 'memoryUsedGib'}
                    stroke="var(--ae-accent)"
                    strokeWidth={2}
                    dot={false}
                    activeDot={{ r: 3.5, strokeWidth: 0, fill: 'var(--ae-accent)' }}
                    isAnimationActive={false}
                  />
                  <Line
                    type="monotone"
                    name="Avg CPU %"
                    dataKey="avgCpuPercent"
                    stroke="var(--ae-text-muted)"
                    strokeWidth={1.5}
                    strokeDasharray="4 4"
                    dot={false}
                    activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--ae-text-muted)' }}
                    isAnimationActive={false}
                  />
                </>
              ) : (
                <>
                  <Line
                    type="monotone"
                    name="Avg TPS"
                    dataKey="avgTps"
                    stroke="var(--ae-accent)"
                    strokeWidth={2}
                    connectNulls
                    dot={false}
                    activeDot={{ r: 3.5, strokeWidth: 0, fill: 'var(--ae-accent)' }}
                    isAnimationActive={false}
                  />
                  <Line
                    type="monotone"
                    name="Avg MSPT"
                    dataKey="avgMspt"
                    stroke="var(--ae-text-muted)"
                    strokeWidth={1.5}
                    strokeDasharray="4 4"
                    connectNulls
                    dot={false}
                    activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--ae-text-muted)' }}
                    isAnimationActive={false}
                  />
                </>
              )}
            </LineChart>
          </ResponsiveContainer>
        </div>
      )}
    />
  )
}
