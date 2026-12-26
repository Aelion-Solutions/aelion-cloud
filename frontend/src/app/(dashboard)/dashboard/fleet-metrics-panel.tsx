'use client'

import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Activity, Cpu, Gauge, Users } from 'lucide-react'
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { PanelBody, PanelEmpty, PanelShell, PanelToolbar } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import type { FleetMetricsResponse, MetricsRange } from '@/types/api-responses'

const FLEET_RANGES: readonly MetricsRange[] = ['1h', '24h', '7d', '30d']

type FleetMetricTab = 'players' | 'resources' | 'tick'

interface FleetTabDefinition {
  id: FleetMetricTab
  label: string
  icon: typeof Users
}

const FLEET_TABS: readonly FleetTabDefinition[] = [
  { id: 'players', label: 'Players & Servers', icon: Users },
  { id: 'resources', label: 'Memory & CPU', icon: Cpu },
  { id: 'tick', label: 'Fleet TPS / MSPT', icon: Gauge },
]

interface FleetChartPoint {
  time: string
  totalPlayers: number
  runningServers: number
  avgCpuPercent: number
  totalCpuPercent: number
  memoryPercent: number
  memoryUsedGb: number
  memoryCapacityGb: number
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

function formatFleetTime(iso: string, range: MetricsRange): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  if (range === '7d' || range === '30d') {
    return date.toLocaleDateString([], { month: 'short', day: 'numeric', hour: '2-digit' })
  }
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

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

  return (
    <div className="rounded-md border border-border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md">
      <p className="text-muted-foreground">{label}</p>
      {tab === 'players' && point ? (
        <>
          <p className="mt-1 font-medium tabular-nums text-foreground">
            Players: {point.totalPlayers.toLocaleString()}
          </p>
          <p className="mt-0.5 font-medium tabular-nums text-foreground">
            Running servers: {point.runningServers.toLocaleString()}
          </p>
        </>
      ) : null}
      {tab === 'resources' && point ? (
        <>
          <p className="mt-1 font-medium tabular-nums text-foreground">
            Memory: {point.memoryUsedGb.toFixed(2)}
            {point.memoryCapacityGb > 0
              ? ` / ${point.memoryCapacityGb.toFixed(2)} GiB (${point.memoryPercent.toFixed(1)}%)`
              : ' GiB'}
          </p>
          <p className="mt-0.5 font-medium tabular-nums text-foreground">
            Avg CPU: {point.avgCpuPercent.toFixed(1)}% (Total {point.totalCpuPercent.toFixed(1)}%)
          </p>
        </>
      ) : null}
      {tab === 'tick' && point ? (
        <>
          <p className="mt-1 font-medium tabular-nums text-foreground">
            Avg TPS: {point.avgTps !== null ? point.avgTps.toFixed(1) : '-'}
          </p>
          <p className="mt-0.5 font-medium tabular-nums text-foreground">
            Avg MSPT: {point.avgMspt !== null ? `${point.avgMspt.toFixed(1)} ms` : '-'}
          </p>
        </>
      ) : null}
    </div>
  )
}

function LegendItem({ colorClass, label }: { colorClass: string; label: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
      <span className={cn('h-2 w-2 rounded-full', colorClass)} aria-hidden="true" />
      <span>{label}</span>
    </span>
  )
}

export interface FleetMetricsPanelProps {
  enabled?: boolean
}

export function FleetMetricsPanel({ enabled = true }: FleetMetricsPanelProps) {
  const [range, setRange] = useState<MetricsRange>('24h')
  const [activeTab, setActiveTab] = useState<FleetMetricTab>('players')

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

  const chartData = useMemo<FleetChartPoint[]>(() => {
    const raw = fleetQuery.data?.points
    if (!Array.isArray(raw)) return []
    return raw.map((pt) => {
      const memUsedGb = (pt.totalMemoryBytes ?? 0) / BYTES_PER_GIB
      const memCapGb = (pt.totalMemoryCapacityBytes ?? 0) / BYTES_PER_GIB
      const memPct =
        memCapGb > 0 ? Math.min(100, Math.max(0, (memUsedGb / memCapGb) * 100)) : 0
      return {
        time: formatFleetTime(pt.timestamp, range),
        totalPlayers: pt.totalPlayers ?? 0,
        runningServers: pt.runningServers ?? 0,
        avgCpuPercent: roundOneDecimal(pt.avgCpuPercent ?? 0),
        totalCpuPercent: roundOneDecimal(pt.totalCpuPercent ?? 0),
        memoryPercent: roundOneDecimal(memPct),
        memoryUsedGb: Math.round(memUsedGb * 100) / 100,
        memoryCapacityGb: Math.round(memCapGb * 100) / 100,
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
  }, [fleetQuery.data?.points, range])

  const hasEnoughSamples = chartData.length >= 2
  const hasTickData = useMemo(
    () => chartData.some((pt) => pt.avgTps !== null || pt.avgMspt !== null),
    [chartData],
  )
  const hasCapacityData = useMemo(
    () => chartData.some((pt) => pt.memoryCapacityGb > 0),
    [chartData],
  )

  const summary = useMemo(() => {
    if (!hasEnoughSamples) return null
    let peakPlayers = 0
    let peakServers = 0
    const latestPoint = chartData[chartData.length - 1]
    for (const pt of chartData) {
      if (pt.totalPlayers > peakPlayers) peakPlayers = pt.totalPlayers
      if (pt.runningServers > peakServers) peakServers = pt.runningServers
    }
    return { peakPlayers, peakServers, latestPoint }
  }, [chartData, hasEnoughSamples])

  if (!enabled) return null

  return (
    <PanelShell>
      <PanelToolbar className="flex-wrap gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <Activity className="h-4 w-4 shrink-0 text-muted-foreground" />
            <h2 className="text-sm font-medium text-foreground">Fleet historical trends</h2>
            {fleetQuery.data?.resolution ? (
              <span className="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                {fleetQuery.data.resolution} buckets
              </span>
            ) : null}
          </div>
          <p className="text-xs text-muted-foreground">
            Cluster-wide players, resource utilization, and tick health over time
          </p>
        </div>

        <div
          className="flex flex-wrap items-center gap-1"
          role="group"
          aria-label="Fleet metrics time range"
        >
          {FLEET_RANGES.map((option) => (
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
      </PanelToolbar>

      <PanelBody className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div
            className="flex flex-wrap items-center gap-1"
            role="tablist"
            aria-label="Fleet metric views"
          >
            {FLEET_TABS.map(({ id, label, icon: Icon }) => {
              const selected = activeTab === id
              return (
                <Button
                  key={id}
                  type="button"
                  role="tab"
                  size="sm"
                  aria-selected={selected}
                  variant={selected ? 'secondary' : 'ghost'}
                  className={cn(
                    'h-7 gap-1.5 px-2.5 text-xs',
                    selected && 'border border-border/80 font-medium text-foreground',
                  )}
                  onClick={() => setActiveTab(id)}
                >
                  <Icon className="h-3.5 w-3.5 shrink-0" />
                  <span>{label}</span>
                </Button>
              )
            })}
          </div>

          {hasEnoughSamples ? (
            <div className="flex flex-wrap items-center gap-3">
              {activeTab === 'players' ? (
                <>
                  <LegendItem colorClass="bg-[var(--chart-1)]" label="Players" />
                  <LegendItem colorClass="bg-[var(--chart-2)]" label="Running servers" />
                </>
              ) : activeTab === 'resources' ? (
                <>
                  <LegendItem
                    colorClass="bg-[var(--chart-2)]"
                    label={hasCapacityData ? 'Memory %' : 'Memory (GiB)'}
                  />
                  <LegendItem colorClass="bg-[var(--chart-1)]" label="Avg CPU %" />
                </>
              ) : (
                <>
                  <LegendItem colorClass="bg-[var(--chart-4)]" label="Avg TPS" />
                  <LegendItem colorClass="bg-[var(--chart-5)]" label="Avg MSPT (ms)" />
                </>
              )}
            </div>
          ) : null}
        </div>

        {fleetQuery.isLoading ? (
          <Skeleton className="h-48 w-full rounded-md" />
        ) : !hasEnoughSamples ? (
          <PanelEmpty
            icon={Activity}
            title="Not enough fleet metrics yet"
            description={`Historical fleet trends appear once at least 2 samples are recorded for the last ${range}.`}
            className="py-6"
          />
        ) : activeTab === 'tick' && !hasTickData ? (
          <PanelEmpty
            icon={Gauge}
            title="No fleet TPS / MSPT telemetry yet"
            description="Fleet tick metrics appear once Aero reports TPS and MSPT from running servers."
            className="py-6"
          />
        ) : (
          <div className="space-y-2.5">
            {summary ? (
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                {activeTab === 'players' ? (
                  <>
                    <span>
                      Peak players:{' '}
                      <strong className="font-medium tabular-nums text-foreground">
                        {summary.peakPlayers.toLocaleString()}
                      </strong>
                    </span>
                    <span>
                      Peak running servers:{' '}
                      <strong className="font-medium tabular-nums text-foreground">
                        {summary.peakServers.toLocaleString()}
                      </strong>
                    </span>
                  </>
                ) : activeTab === 'resources' && summary.latestPoint ? (
                  <>
                    <span>
                      Latest memory:{' '}
                      <strong className="font-medium tabular-nums text-foreground">
                        {summary.latestPoint.memoryUsedGb.toFixed(2)}
                        {summary.latestPoint.memoryCapacityGb > 0
                          ? ` / ${summary.latestPoint.memoryCapacityGb.toFixed(2)} GiB (${summary.latestPoint.memoryPercent.toFixed(1)}%)`
                          : ' GiB'}
                      </strong>
                    </span>
                    <span>
                      Latest avg CPU:{' '}
                      <strong className="font-medium tabular-nums text-foreground">
                        {summary.latestPoint.avgCpuPercent.toFixed(1)}%
                      </strong>
                    </span>
                  </>
                ) : summary.latestPoint ? (
                  <>
                    <span>
                      Latest avg TPS:{' '}
                      <strong className="font-medium tabular-nums text-foreground">
                        {summary.latestPoint.avgTps !== null
                          ? summary.latestPoint.avgTps.toFixed(1)
                          : '-'}
                      </strong>
                    </span>
                    <span>
                      Latest avg MSPT:{' '}
                      <strong className="font-medium tabular-nums text-foreground">
                        {summary.latestPoint.avgMspt !== null
                          ? `${summary.latestPoint.avgMspt.toFixed(1)} ms`
                          : '-'}
                      </strong>
                    </span>
                  </>
                ) : null}
              </div>
            ) : null}

            <div className="rounded-md border border-border/70 bg-transparent px-1 pt-2 pb-1">
              <ResponsiveContainer width="100%" height={190}>
                <AreaChart data={chartData} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
                  <defs>
                    <linearGradient id="fleet-primary-fill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="var(--chart-1)" stopOpacity={0.35} />
                      <stop offset="100%" stopColor="var(--chart-1)" stopOpacity={0.02} />
                    </linearGradient>
                    <linearGradient id="fleet-secondary-fill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="var(--chart-2)" stopOpacity={0.32} />
                      <stop offset="100%" stopColor="var(--chart-2)" stopOpacity={0.02} />
                    </linearGradient>
                    <linearGradient id="fleet-tps-fill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="var(--chart-4)" stopOpacity={0.35} />
                      <stop offset="100%" stopColor="var(--chart-4)" stopOpacity={0.02} />
                    </linearGradient>
                    <linearGradient id="fleet-mspt-fill" x1="0" y1="0" x2="0" y2="1">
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
                    domain={
                      activeTab === 'resources' && hasCapacityData ? [0, 100] : [0, 'auto']
                    }
                    tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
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
                      stroke: 'var(--muted-foreground)',
                      strokeDasharray: '4 4',
                      strokeOpacity: 0.5,
                    }}
                  />
                  {activeTab === 'players' ? (
                    <>
                      <Area
                        type="linear"
                        name="Players"
                        dataKey="totalPlayers"
                        stroke="var(--chart-1)"
                        strokeWidth={2}
                        fill="url(#fleet-primary-fill)"
                        fillOpacity={1}
                        dot={false}
                        activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-1)' }}
                        isAnimationActive={false}
                      />
                      <Area
                        type="linear"
                        name="Running servers"
                        dataKey="runningServers"
                        stroke="var(--chart-2)"
                        strokeWidth={2}
                        fill="url(#fleet-secondary-fill)"
                        fillOpacity={1}
                        dot={false}
                        activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-2)' }}
                        isAnimationActive={false}
                      />
                    </>
                  ) : activeTab === 'resources' ? (
                    <>
                      <Area
                        type="linear"
                        name={hasCapacityData ? 'Memory %' : 'Memory (GiB)'}
                        dataKey={hasCapacityData ? 'memoryPercent' : 'memoryUsedGb'}
                        stroke="var(--chart-2)"
                        strokeWidth={2}
                        fill="url(#fleet-secondary-fill)"
                        fillOpacity={1}
                        dot={false}
                        activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-2)' }}
                        isAnimationActive={false}
                      />
                      <Area
                        type="linear"
                        name="Avg CPU %"
                        dataKey="avgCpuPercent"
                        stroke="var(--chart-1)"
                        strokeWidth={2}
                        fill="url(#fleet-primary-fill)"
                        fillOpacity={1}
                        dot={false}
                        activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-1)' }}
                        isAnimationActive={false}
                      />
                    </>
                  ) : (
                    <>
                      <Area
                        type="linear"
                        name="Avg TPS"
                        dataKey="avgTps"
                        stroke="var(--chart-4)"
                        strokeWidth={2}
                        fill="url(#fleet-tps-fill)"
                        fillOpacity={1}
                        connectNulls
                        dot={false}
                        activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-4)' }}
                        isAnimationActive={false}
                      />
                      <Area
                        type="linear"
                        name="Avg MSPT"
                        dataKey="avgMspt"
                        stroke="var(--chart-5)"
                        strokeWidth={2}
                        fill="url(#fleet-mspt-fill)"
                        fillOpacity={1}
                        connectNulls
                        dot={false}
                        activeDot={{ r: 3, strokeWidth: 0, fill: 'var(--chart-5)' }}
                        isAnimationActive={false}
                      />
                    </>
                  )}
                </AreaChart>
              </ResponsiveContainer>
            </div>
          </div>
        )}
      </PanelBody>
    </PanelShell>
  )
}
