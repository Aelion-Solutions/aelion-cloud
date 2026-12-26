'use client'

import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ServerStatus, formatDuration } from '@aelion/shared'
import { usePanelSubscription, type ServerStatsPoint } from '@/lib/rpc'
import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Cpu, Gauge, MemoryStick, Users, Clock, Timer, Activity, type LucideIcon } from 'lucide-react'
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

interface MetricsTabProps {
  serverId: string
  serverStatus: ServerStatus
  allocatedMemoryMb: number
  /** Last spawn→ready duration from daemon, persisted on the server row. */
  lastBootDurationMs?: number | null
  /** Last daemon stats snapshot from API cache (seeds UI before next live push). */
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

interface SpikeAreaChartProps {
  data: ChartPoint[]
  dataKey: 'cpu' | 'memory' | 'players'
  color: string
  gradientId: string
  unit: string
  yDomain: [number, number | 'auto']
}

interface MetricsStatusItem {
  icon: LucideIcon
  label: string
  value: ReactNode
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

function formatPointTime(isoOrDate: string, range: MetricsRange): string {
  const date = new Date(isoOrDate)
  if (Number.isNaN(date.getTime())) return isoOrDate
  if (range === '7d' || range === '30d') {
    return date.toLocaleDateString([], { month: 'short', day: 'numeric', hour: '2-digit' })
  }
  return date.toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
    ...(range === '1h' ? { second: '2-digit' } : {}),
  })
}

function toChartPoint(stats: ServerStatsPoint, range: MetricsRange = '1h'): ChartPoint {
  const tsMs = new Date(stats.timestamp).getTime()
  return {
    timestampMs: Number.isFinite(tsMs) ? tsMs : Date.now(),
    time: formatPointTime(stats.timestamp, range),
    cpu: Math.round(stats.cpu * 10) / 10,
    memory: stats.memory,
    players: stats.players,
    tps: typeof stats.tps === 'number' && Number.isFinite(stats.tps) ? Math.round(stats.tps * 10) / 10 : null,
    mspt: typeof stats.mspt === 'number' && Number.isFinite(stats.mspt) ? Math.round(stats.mspt * 10) / 10 : null,
  }
}

interface SpikeTooltipProps {
  active?: boolean
  label?: string | number
  payload?: ReadonlyArray<{ value?: number | string | null; name?: string; dataKey?: string }>
  unit: string
}

function SpikeTooltip({ active, payload, label, unit }: SpikeTooltipProps) {
  if (!active || !payload?.length) return null
  const value = payload[0]?.value
  if (typeof value !== 'number') return null

  return (
    <div className="rounded-md border border-border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md">
      <p className="text-muted-foreground">{label}</p>
      <p className="mt-0.5 font-medium tabular-nums text-foreground">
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
    <div className="rounded-md border border-border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md">
      <p className="text-muted-foreground">{label}</p>
      {typeof tpsEntry?.value === 'number' && (
        <p className="mt-0.5 font-medium tabular-nums text-foreground">
          TPS: {tpsEntry.value.toFixed(1)}
        </p>
      )}
      {typeof msptEntry?.value === 'number' && (
        <p className="mt-0.5 font-medium tabular-nums text-foreground">
          MSPT: {msptEntry.value.toFixed(1)} ms
        </p>
      )}
    </div>
  )
}

function SpikeAreaChart({
  data,
  dataKey,
  color,
  gradientId,
  unit,
  yDomain,
}: SpikeAreaChartProps) {
  return (
    <ResponsiveContainer width="100%" height={130}>
      <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
        <defs>
          <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity={0.45} />
            <stop offset="100%" stopColor={color} stopOpacity={0.02} />
          </linearGradient>
        </defs>
        <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
        <XAxis
          dataKey="time"
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
          tickLine={false}
          axisLine={{ stroke: 'var(--border)' }}
          minTickGap={48}
          interval="preserveStartEnd"
        />
        <YAxis
          domain={yDomain}
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
          tickLine={false}
          axisLine={false}
          width={44}
        />
        <Tooltip
          content={({ active, payload, label }) => (
            <SpikeTooltip active={active} payload={payload} label={label} unit={unit} />
          )}
          cursor={{ stroke: 'var(--muted-foreground)', strokeDasharray: '4 4', strokeOpacity: 0.5 }}
        />
        <Area
          type="linear"
          dataKey={dataKey}
          stroke={color}
          strokeWidth={2}
          fill={`url(#${gradientId})`}
          fillOpacity={1}
          baseValue={0}
          dot={false}
          activeDot={{ r: 3, strokeWidth: 0, fill: color }}
          isAnimationActive={false}
        />
      </AreaChart>
    </ResponsiveContainer>
  )
}

function TpsMsptAreaChart({ data }: { data: ChartPoint[] }) {
  return (
    <ResponsiveContainer width="100%" height={130}>
      <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
        <defs>
          <linearGradient id="metrics-tps-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--chart-4)" stopOpacity={0.35} />
            <stop offset="100%" stopColor="var(--chart-4)" stopOpacity={0.02} />
          </linearGradient>
          <linearGradient id="metrics-mspt-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--chart-5)" stopOpacity={0.3} />
            <stop offset="100%" stopColor="var(--chart-5)" stopOpacity={0.02} />
          </linearGradient>
        </defs>
        <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />
        <XAxis
          dataKey="time"
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
          tickLine={false}
          axisLine={{ stroke: 'var(--border)' }}
          minTickGap={48}
          interval="preserveStartEnd"
        />
        <YAxis
          domain={[0, 'auto']}
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
          tickLine={false}
          axisLine={false}
          width={44}
        />
        <Tooltip
          content={({ active, payload, label }) => (
            <TickTooltip active={active} payload={payload} label={label} />
          )}
          cursor={{ stroke: 'var(--muted-foreground)', strokeDasharray: '4 4', strokeOpacity: 0.5 }}
        />
        <Area
          type="linear"
          dataKey="tps"
          stroke="var(--chart-4)"
          strokeWidth={2}
          fill="url(#metrics-tps-fill)"
          fillOpacity={1}
          connectNulls
          dot={false}
          activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-4)' }}
          isAnimationActive={false}
        />
        <Area
          type="linear"
          dataKey="mspt"
          stroke="var(--chart-5)"
          strokeWidth={2}
          fill="url(#metrics-mspt-fill)"
          fillOpacity={1}
          connectNulls
          dot={false}
          activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-5)' }}
          isAnimationActive={false}
        />
      </AreaChart>
    </ResponsiveContainer>
  )
}

function MetricsStatusBar({ items }: { items: MetricsStatusItem[] }) {
  return (
    <div className="flex flex-wrap items-stretch divide-x divide-border/70 rounded-md border border-border/70 bg-muted/20">
      {items.map(({ icon: Icon, label, value }) => (
        <div key={label} className="min-w-[7.5rem] flex-1 px-3 py-2">
          <div className="flex items-center gap-1.5 text-[11px] uppercase tracking-wide text-muted-foreground">
            <Icon className="h-3.5 w-3.5 shrink-0" />
            <span>{label}</span>
          </div>
          <div className="mt-0.5 text-sm font-medium tabular-nums text-foreground">{value}</div>
        </div>
      ))}
    </div>
  )
}

function MetricsNotice({
  icon: Icon,
  title,
  description,
  footer,
  pulse,
}: {
  icon: LucideIcon
  title: string
  description: string
  footer?: ReactNode
  pulse?: boolean
}) {
  return (
    <div className="rounded-md border border-border/70 px-3 py-3 text-center text-xs text-muted-foreground">
      <Icon className={`mx-auto mb-1.5 h-5 w-5 ${pulse ? 'animate-pulse' : ''}`} />
      <p className="text-sm font-medium text-foreground">{title}</p>
      <p className="mt-1">{description}</p>
      {footer}
    </div>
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
        const response = await api.get(`/api/servers/${encodeURIComponent(serverId)}/metrics?range=${range}`)
        const payload = response.data?.data as ServerMetricsResponse | undefined
        if (!payload || !Array.isArray(payload.points)) return null
        return payload
      } catch {
        return null
      }
    },
  })

  // Keep seeded when REST cache arrives after mount / tab remount.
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

  const onServerStats = useCallback((stats: ServerStatsPoint) => {
    if (stats.serverId !== serverId) return
    setLatest(stats)
    setLiveHistory((prev) => pushPoint(prev, toChartPoint(stats, '1h')))
  }, [serverId])

  usePanelSubscription(
    { serverIds: [serverId] },
    { onServerStats },
  )

  const historicalPoints = useMemo<ChartPoint[]>(() => {
    const raw = historicalQuery.data?.points
    if (!Array.isArray(raw) || raw.length === 0) return []
    return raw.map((point) => {
      const tsMs = new Date(point.timestamp).getTime()
      const memoryMb = Math.round((point.memoryBytes ?? 0) / (1024 * 1024))
      return {
        timestampMs: Number.isFinite(tsMs) ? tsMs : 0,
        time: formatPointTime(point.timestamp, range),
        cpu: Math.round((point.cpuPercent ?? 0) * 10) / 10,
        memory: memoryMb,
        players: point.players ?? 0,
        tps: typeof point.tps === 'number' && Number.isFinite(point.tps) ? Math.round(point.tps * 10) / 10 : null,
        mspt: typeof point.mspt === 'number' && Number.isFinite(point.mspt) ? Math.round(point.mspt * 10) / 10 : null,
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

  const rangeControls = (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
        <span>Time range</span>
        {historicalQuery.data?.resolution && (
          <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px]">
            {historicalQuery.data.resolution} buckets
          </span>
        )}
      </div>
      <div className="flex items-center gap-1" role="group" aria-label="Metrics time range">
        {METRICS_RANGES.map((option) => (
          <Button
            key={option}
            type="button"
            size="sm"
            variant={range === option ? 'default' : 'outline'}
            aria-pressed={range === option}
            className="h-7 px-2.5 text-xs"
            onClick={() => setRange(option)}
          >
            {option}
          </Button>
        ))}
      </div>
    </div>
  )

  if (!isRunning && historicalPoints.length === 0) {
    return (
      <TabShell>
        <TabBody className="space-y-3">
          {rangeControls}
          <MetricsNotice
            icon={Gauge}
            title="Server is not running"
            description="Start the server to view live performance metrics."
            footer={
              hasBoot ? (
                <p className="mt-2 text-foreground">
                  Last boot: {formatBootDuration(lastBootDurationMs)}
                </p>
              ) : undefined
            }
          />
        </TabBody>
      </TabShell>
    )
  }

  const statusItems: MetricsStatusItem[] = [
    {
      icon: Cpu,
      label: 'CPU',
      value: displayCpu !== null ? `${displayCpu.toFixed(1)}%` : '-',
    },
    {
      icon: MemoryStick,
      label: displayMemory !== null && memoryMax > 0 ? `Memory (${memoryPercent}%)` : 'Memory',
      value: displayMemory !== null ? `${displayMemory} / ${memoryMax || '-'} MB` : '-',
    },
    {
      icon: Users,
      label: 'Players',
      value: displayPlayers !== null ? displayPlayers : '-',
    },
    {
      icon: Activity,
      label: 'TPS / MSPT',
      value:
        latestTick.tps !== null || latestTick.mspt !== null
          ? `${latestTick.tps !== null ? latestTick.tps.toFixed(1) : '-'} / ${latestTick.mspt !== null ? `${latestTick.mspt.toFixed(1)}ms` : '-'}`
          : '-',
    },
    {
      icon: Clock,
      label: 'Uptime',
      value: latest ? formatDuration(latest.uptime) : '-',
    },
    {
      icon: Timer,
      label: 'Boot',
      value: hasBoot ? formatBootDuration(lastBootDurationMs) : '-',
    },
  ]

  return (
    <TabShell>
      <TabBody className="space-y-3">
        {rangeControls}
        {isRunning && <MetricsStatusBar items={statusItems} />}
        {!isRunning && historicalPoints.length > 0 && (
          <div className="rounded-md border border-border/70 bg-muted/20 px-3 py-2 text-xs text-muted-foreground">
            Server is not running. Displaying stored historical metrics for the last {range}.
          </div>
        )}

        {blendedHistory.length === 0 ? (
          <MetricsNotice
            icon={Gauge}
            title={range === '1h' ? 'Waiting for metrics' : `No metrics for ${range}`}
            description={
              range === '1h'
                ? 'Live stats appear once the daemon reports server metrics.'
                : 'No historical samples have been recorded for this range yet.'
            }
            pulse={range === '1h'}
          />
        ) : (
          <div className="grid gap-3 lg:grid-cols-2">
            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">CPU %</div>
              <div className="px-1 pb-2">
                <SpikeAreaChart
                  data={blendedHistory}
                  dataKey="cpu"
                  color="var(--chart-1)"
                  gradientId="metrics-cpu-fill"
                  unit="%"
                  yDomain={[0, 'auto']}
                />
              </div>
            </div>

            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">
                Memory (MB)
              </div>
              <div className="px-1 pb-2">
                <SpikeAreaChart
                  data={blendedHistory}
                  dataKey="memory"
                  color="var(--chart-2)"
                  gradientId="metrics-memory-fill"
                  unit="MB"
                  yDomain={[0, memoryMax || 'auto']}
                />
              </div>
            </div>

            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">
                Players
              </div>
              <div className="px-1 pb-2">
                <SpikeAreaChart
                  data={blendedHistory}
                  dataKey="players"
                  color="var(--chart-3)"
                  gradientId="metrics-players-fill"
                  unit="players"
                  yDomain={[0, 'auto']}
                />
              </div>
            </div>

            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="flex items-center justify-between px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">
                <span>TPS / MSPT</span>
                {hasTickData && (
                  <span className="flex items-center gap-3 text-[11px]">
                    <span className="inline-flex items-center gap-1">
                      <span className="h-2 w-2 rounded-full bg-[var(--chart-4)]" />
                      TPS
                    </span>
                    <span className="inline-flex items-center gap-1">
                      <span className="h-2 w-2 rounded-full bg-[var(--chart-5)]" />
                      MSPT (ms)
                    </span>
                  </span>
                )}
              </div>
              <div className="px-1 pb-2">
                {hasTickData ? (
                  <TpsMsptAreaChart data={blendedHistory} />
                ) : (
                  <div className="flex h-[130px] items-center justify-center px-3 text-center text-xs text-muted-foreground">
                    TPS &amp; MSPT telemetry appears once reported by Aero.
                  </div>
                )}
              </div>
            </div>
          </div>
        )}
      </TabBody>
    </TabShell>
  )
}
