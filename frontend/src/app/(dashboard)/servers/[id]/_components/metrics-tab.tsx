'use client'

import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { ServerStatus, formatDuration } from '@aelion/shared'
import { usePanelSubscription, type ServerStatsPoint } from '@/lib/rpc'
import { Cpu, Gauge, MemoryStick, Users, Clock, Timer, type LucideIcon } from 'lucide-react'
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

const MAX_POINTS = 120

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
  time: string
  cpu: number
  memory: number
}

interface SpikeAreaChartProps {
  data: ChartPoint[]
  dataKey: 'cpu' | 'memory'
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

function toChartPoint(stats: ServerStatsPoint): ChartPoint {
  return {
    time: new Date(stats.timestamp).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }),
    cpu: Math.round(stats.cpu * 10) / 10,
    memory: stats.memory,
  }
}

interface SpikeTooltipProps {
  active?: boolean
  label?: string | number
  payload?: ReadonlyArray<{ value?: number | string | null }>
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
        {unit === '%' ? '%' : ` ${unit}`}
      </p>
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
  const [latest, setLatest] = useState<ServerStatsPoint | null>(() =>
    initialStats && initialStats.serverId === serverId ? initialStats : null,
  )
  const [history, setHistory] = useState<ChartPoint[]>(() => {
    if (!initialStats || initialStats.serverId !== serverId) return []
    return [toChartPoint(initialStats)]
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
    setHistory((prev) => (prev.length > 0 ? prev : [toChartPoint(initialStats)]))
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
    setHistory((prev) => pushPoint(prev, toChartPoint(stats)))
  }, [serverId])

  usePanelSubscription(
    { serverIds: [serverId] },
    { onServerStats },
  )

  const memoryPercent = useMemo(() => {
    if (!latest || !memoryMax) return 0
    return Math.min(100, Math.round((latest.memory / memoryMax) * 100))
  }, [latest, memoryMax])

  const isRunning = serverStatus === ServerStatus.RUNNING
  const hasBoot =
    typeof lastBootDurationMs === 'number' &&
    Number.isFinite(lastBootDurationMs) &&
    lastBootDurationMs >= 0

  if (!isRunning) {
    return (
      <TabShell>
        <TabBody>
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
      value: latest ? `${latest.cpu.toFixed(1)}%` : '-',
    },
    {
      icon: MemoryStick,
      label: latest ? `Memory (${memoryPercent}%)` : 'Memory',
      value: latest ? `${latest.memory} / ${memoryMax || '-'} MB` : '-',
    },
    {
      icon: Users,
      label: 'Players',
      value: latest?.players ?? '-',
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
        <MetricsStatusBar items={statusItems} />

        {history.length === 0 ? (
          <MetricsNotice
            icon={Gauge}
            title="Waiting for metrics"
            description="Live stats appear once the daemon reports server metrics."
            pulse
          />
        ) : (
          <div className="grid gap-3 lg:grid-cols-2">
            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">CPU %</div>
              <div className="px-1 pb-2">
                <SpikeAreaChart
                  data={history}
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
                data={history}
                dataKey="memory"
                color="var(--chart-2)"
                gradientId="metrics-memory-fill"
                unit="MB"
                yDomain={[0, memoryMax || 'auto']}
              />
            </div>
          </div>
        </div>
      )}
      </TabBody>
    </TabShell>
  )
}
