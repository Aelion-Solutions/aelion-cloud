'use client'

import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Activity } from 'lucide-react'
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { api } from '@/lib/api'
import type { MetricsRange, NodeMetricsResponse } from '@/types/api-responses'

const NODE_RANGES: readonly MetricsRange[] = ['1h', '24h', '7d', '30d']

interface NodeMetricsPanelProps {
  nodeId: string
}

interface NodeChartPoint {
  time: string
  cpuPercent: number
  memoryUsedMb: number
  diskUsedMb: number
  serverCount: number
  playerCount: number
}

function formatNodeMetricTime(iso: string, range: MetricsRange): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  if (range === '7d' || range === '30d') {
    return date.toLocaleDateString([], { month: 'short', day: 'numeric', hour: '2-digit' })
  }
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

function NodeMetricTooltip({
  active,
  payload,
  label,
  unit,
}: {
  active?: boolean
  label?: string | number
  payload?: ReadonlyArray<{ value?: number | string | null; dataKey?: string; name?: string }>
  unit: string
}) {
  if (!active || !payload?.length) return null
  return (
    <div className="rounded-md border border-border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-md">
      <p className="text-muted-foreground">{label}</p>
      {payload.map((entry, idx) => (
        <p key={idx} className="mt-0.5 font-medium tabular-nums text-foreground">
          {entry.name ? `${entry.name}: ` : ''}
          {typeof entry.value === 'number'
            ? unit === '%'
              ? `${entry.value.toFixed(1)}%`
              : `${entry.value}${unit ? ` ${unit}` : ''}`
            : '-'}
        </p>
      ))}
    </div>
  )
}

function NodeAreaChart({
  data,
  dataKey,
  color,
  gradientId,
  unit,
  name,
}: {
  data: NodeChartPoint[]
  dataKey: 'cpuPercent' | 'memoryUsedMb' | 'diskUsedMb'
  color: string
  gradientId: string
  unit: string
  name: string
}) {
  return (
    <ResponsiveContainer width="100%" height={130}>
      <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
        <defs>
          <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={color} stopOpacity={0.4} />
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
          domain={[0, 'auto']}
          tick={{ fontSize: 11, fill: 'var(--muted-foreground)' }}
          tickLine={false}
          axisLine={false}
          width={48}
        />
        <Tooltip
          content={({ active, payload, label }) => (
            <NodeMetricTooltip active={active} payload={payload} label={label} unit={unit} />
          )}
          cursor={{ stroke: 'var(--muted-foreground)', strokeDasharray: '4 4', strokeOpacity: 0.5 }}
        />
        <Area
          type="linear"
          name={name}
          dataKey={dataKey}
          stroke={color}
          strokeWidth={2}
          fill={`url(#${gradientId})`}
          fillOpacity={1}
          dot={false}
          activeDot={{ r: 3, strokeWidth: 0, fill: color }}
          isAnimationActive={false}
        />
      </AreaChart>
    </ResponsiveContainer>
  )
}

export function NodeMetricsPanel({ nodeId }: NodeMetricsPanelProps) {
  const [range, setRange] = useState<MetricsRange>('24h')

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

  const chartData = useMemo<NodeChartPoint[]>(() => {
    const raw = metricsQuery.data?.points
    if (!Array.isArray(raw)) return []
    return raw.map((pt) => ({
      time: formatNodeMetricTime(pt.timestamp, range),
      cpuPercent: Math.round((pt.cpuPercent ?? 0) * 10) / 10,
      memoryUsedMb: Math.round(pt.memoryUsedMb ?? 0),
      diskUsedMb: Math.round(pt.diskUsedMb ?? 0),
      serverCount: pt.serverCount ?? 0,
      playerCount: pt.playerCount ?? 0,
    }))
  }, [metricsQuery.data?.points, range])

  return (
    <PanelShell>
      <PanelToolbar className="flex-wrap gap-2">
        <div>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Activity className="h-4 w-4" />
            Historical Node Metrics
          </p>
          <p className="text-xs text-muted-foreground">
            Recorded host CPU, memory, disk, and player trends
          </p>
        </div>
        <div className="flex items-center gap-1" role="group" aria-label="Node metrics range">
          {NODE_RANGES.map((option) => (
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
      <PanelBody>
        {metricsQuery.isLoading ? (
          <div className="grid gap-3 md:grid-cols-2">
            <Skeleton className="h-40 w-full" />
            <Skeleton className="h-40 w-full" />
          </div>
        ) : chartData.length === 0 ? (
          <PanelEmpty
            icon={Activity}
            title="No historical node metrics"
            description={`No samples recorded for the last ${range} yet.`}
            className="py-4"
          />
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">
                CPU Usage (%)
              </div>
              <div className="px-1 pb-2">
                <NodeAreaChart
                  data={chartData}
                  dataKey="cpuPercent"
                  color="var(--chart-1)"
                  gradientId="node-metrics-cpu"
                  unit="%"
                  name="CPU"
                />
              </div>
            </div>

            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">
                Memory Used (MB)
              </div>
              <div className="px-1 pb-2">
                <NodeAreaChart
                  data={chartData}
                  dataKey="memoryUsedMb"
                  color="var(--chart-2)"
                  gradientId="node-metrics-mem"
                  unit="MB"
                  name="Memory"
                />
              </div>
            </div>

            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">
                Disk Used (MB)
              </div>
              <div className="px-1 pb-2">
                <NodeAreaChart
                  data={chartData}
                  dataKey="diskUsedMb"
                  color="var(--chart-3)"
                  gradientId="node-metrics-disk"
                  unit="MB"
                  name="Disk"
                />
              </div>
            </div>

            <div className="rounded-md border border-border/70 bg-transparent">
              <div className="flex items-center justify-between px-3 pt-2.5 pb-1 text-xs font-medium text-muted-foreground">
                <span>Servers &amp; Players</span>
                <span className="flex items-center gap-3 text-[11px]">
                  <span className="inline-flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-[var(--chart-4)]" />
                    Servers
                  </span>
                  <span className="inline-flex items-center gap-1">
                    <span className="h-2 w-2 rounded-full bg-[var(--chart-5)]" />
                    Players
                  </span>
                </span>
              </div>
              <div className="px-1 pb-2">
                <ResponsiveContainer width="100%" height={130}>
                  <AreaChart data={chartData} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
                    <defs>
                      <linearGradient id="node-metrics-servers" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor="var(--chart-4)" stopOpacity={0.35} />
                        <stop offset="100%" stopColor="var(--chart-4)" stopOpacity={0.02} />
                      </linearGradient>
                      <linearGradient id="node-metrics-players" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor="var(--chart-5)" stopOpacity={0.35} />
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
                      width={48}
                    />
                    <Tooltip
                      content={({ active, payload, label }) => (
                        <NodeMetricTooltip active={active} payload={payload} label={label} unit="" />
                      )}
                      cursor={{ stroke: 'var(--muted-foreground)', strokeDasharray: '4 4', strokeOpacity: 0.5 }}
                    />
                    <Area
                      type="linear"
                      name="Servers"
                      dataKey="serverCount"
                      stroke="var(--chart-4)"
                      strokeWidth={2}
                      fill="url(#node-metrics-servers)"
                      fillOpacity={1}
                      dot={false}
                      isAnimationActive={false}
                    />
                    <Area
                      type="linear"
                      name="Players"
                      dataKey="playerCount"
                      stroke="var(--chart-5)"
                      strokeWidth={2}
                      fill="url(#node-metrics-players)"
                      fillOpacity={1}
                      dot={false}
                      isAnimationActive={false}
                    />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </div>
          </div>
        )}
      </PanelBody>
    </PanelShell>
  )
}
