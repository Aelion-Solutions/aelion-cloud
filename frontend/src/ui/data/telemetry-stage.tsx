'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'
import type { TelemetryRange } from '@/lib/format-date'
import { Sightline } from '../primitives/sightline'

export interface TelemetryMetricTab {
  id: string
  label: string
}

export interface TelemetryStatItem {
  id: string
  label: string
  value: string
  delta?: string
}

export interface TelemetryPoint {
  timestamp: string
  value: number
  secondaryValue?: number
}

export interface TelemetryStageProps {
  title: string
  ranges?: readonly TelemetryRange[]
  activeRange?: TelemetryRange
  onRangeChange?: (range: TelemetryRange) => void
  metrics?: readonly TelemetryMetricTab[]
  activeMetric?: string
  onMetricChange?: (metricId: string) => void
  stats?: readonly TelemetryStatItem[]
  peakLabel?: string
  points: readonly TelemetryPoint[]
  valueUnit?: string
  valueLabel?: string
  renderChart?: (points: readonly TelemetryPoint[]) => React.ReactNode
  emptyMessage?: string
  className?: string
}

const DEFAULT_RANGES: readonly TelemetryRange[] = ['1h', '24h', '7d', '30d']

function DefaultRazorLinePlot({
  points,
  valueUnit,
}: {
  points: readonly TelemetryPoint[]
  valueUnit?: string
}) {
  const width = 640
  const height = 220
  const padLeft = 40
  const padRight = 16
  const padTop = 14
  const padBottom = 26
  const innerW = width - padLeft - padRight
  const innerH = height - padTop - padBottom

  const values = points.map((p) => p.value)
  const rawMax = Math.max(...values, 1)
  const rawMin = Math.min(...values, 0)
  const domainMin = rawMin < 0 ? rawMin : 0
  const domainMax = rawMax === domainMin ? domainMin + 1 : rawMax
  const span = domainMax - domainMin

  const coords = points.map((point, idx) => {
    const x =
      points.length === 1
        ? padLeft + innerW / 2
        : padLeft + (idx / (points.length - 1)) * innerW
    const y = padTop + innerH - ((point.value - domainMin) / span) * innerH
    return { x, y, point }
  })

  const pathData = coords
    .map((coord, idx) => `${idx === 0 ? 'M' : 'L'}${coord.x.toFixed(1)},${coord.y.toFixed(1)}`)
    .join(' ')

  const yTicks = [domainMax, domainMin + span / 2, domainMin]
  const xTickIndices =
    points.length <= 2
      ? points.map((_, i) => i)
      : [0, Math.floor((points.length - 1) / 2), points.length - 1]

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      className="h-[240px] w-full select-none"
      role="img"
      aria-label="Telemetry trend plot"
    >
      {yTicks.map((tick, idx) => {
        const y = padTop + (idx / (yTicks.length - 1)) * innerH
        const formatted = Number.isInteger(tick) ? String(tick) : tick.toFixed(1)
        return (
          <g key={`y-${idx}`}>
            <line
              x1={padLeft}
              x2={width - padRight}
              y1={y}
              y2={y}
              stroke="var(--ae-border-subtle)"
              strokeWidth={1}
            />
            <text
              x={padLeft - 8}
              y={y + 4}
              textAnchor="end"
              fill="var(--ae-text-muted)"
              fontSize="11"
              fontFamily="var(--ae-font-mono)"
            >
              {valueUnit ? `${formatted}${valueUnit}` : formatted}
            </text>
          </g>
        )
      })}

      <path
        d={pathData}
        fill="none"
        stroke="var(--ae-accent)"
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
      />

      {coords.length === 1 ? (
        <circle cx={coords[0].x} cy={coords[0].y} r={3} fill="var(--ae-accent)" />
      ) : null}

      {xTickIndices.map((idx) => {
        const coord = coords[idx]
        if (!coord) return null
        return (
          <text
            key={`x-${idx}`}
            x={coord.x}
            y={height - 6}
            textAnchor={idx === 0 ? 'start' : idx === points.length - 1 ? 'end' : 'middle'}
            fill="var(--ae-text-muted)"
            fontSize="11"
            fontFamily="var(--ae-font-mono)"
          >
            {coord.point.timestamp}
          </text>
        )
      })}
    </svg>
  )
}

/**
 * Focal wide fleet/node/server telemetry chart stage:
 * - Range switcher (1h | 24h | 7d | 30d)
 * - Metric sub-tabs with full-width 1px baseline hairline + flush hover-expanding Sightline
 * - Integrated tabular stat strip & auto-fit non-overlapping peak callout
 * - Razor 2px Iris trace (zero gradient wash) + sr-only accessible data table
 */
export function TelemetryStage({
  title,
  ranges = DEFAULT_RANGES,
  activeRange = '24h',
  onRangeChange,
  metrics,
  activeMetric,
  onMetricChange,
  stats,
  peakLabel,
  points,
  valueUnit,
  valueLabel = 'Value',
  renderChart,
  emptyMessage = 'No telemetry data recorded for this window',
  className,
}: TelemetryStageProps) {
  return (
    <section
      aria-label={title}
      data-slot="telemetry-stage"
      className={cn(
        'flex flex-col rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]',
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-3 px-5 pt-4">
        <div className="flex flex-wrap items-center gap-2.5">
          <h2 className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
            {title}
          </h2>
          {peakLabel ? (
            <span
              data-slot="telemetry-peak"
              className="inline-flex w-fit items-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-2 py-0.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-secondary)]"
            >
              {peakLabel}
            </span>
          ) : null}
        </div>

        {ranges.length > 0 && onRangeChange ? (
          <div
            role="group"
            aria-label="Telemetry time range"
            className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
          >
            {ranges.map((range) => {
              const active = range === activeRange
              return (
                <button
                  key={range}
                  type="button"
                  aria-pressed={active}
                  onClick={() => onRangeChange(range)}
                  className={cn(
                    'ae-hit-target h-7 rounded-[var(--ae-radius-sm)] px-2.5 font-mono text-[0.75rem] font-medium tabular-nums',
                    'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    active
                      ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                      : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                  )}
                >
                  {range}
                </button>
              )
            })}
          </div>
        ) : null}
      </div>

      {metrics && metrics.length > 0 && onMetricChange ? (
        <div
          role="tablist"
          aria-label="Telemetry metric"
          className="mt-3 flex items-center gap-5 overflow-x-auto border-b border-[var(--ae-border-subtle)] px-5"
        >
          {metrics.map((metric) => {
            const active = metric.id === activeMetric
            return (
              <button
                key={metric.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => onMetricChange(metric.id)}
                className={cn(
                  'ae-sightline-host relative pb-2.5 pt-1 text-[0.8125rem] font-medium whitespace-nowrap',
                  'transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  active
                    ? 'text-[var(--ae-text-primary)]'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {metric.label}
                {active ? (
                  <span className="pointer-events-none absolute inset-x-0 bottom-[-1px] flex justify-center">
                    <Sightline orientation="horizontal" tone="accent" />
                  </span>
                ) : null}
              </button>
            )
          })}
        </div>
      ) : null}

      {stats && stats.length > 0 ? (
        <dl className="flex flex-wrap items-baseline gap-x-6 gap-y-2 px-5 pt-4">
          {stats.map((stat) => (
            <div key={stat.id} className="flex items-baseline gap-2">
              <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">{stat.label}</dt>
              <dd className="font-mono text-[1.125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
                {stat.value}
              </dd>
              {stat.delta ? (
                <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                  {stat.delta}
                </span>
              ) : null}
            </div>
          ))}
        </dl>
      ) : null}

      <div className="px-5 pb-4 pt-3">
        {points.length === 0 ? (
          <div className="flex h-[220px] items-center justify-center rounded-[var(--ae-radius-sm)] border border-dashed border-[var(--ae-border-subtle)] text-[0.8125rem] text-[var(--ae-text-muted)]">
            {emptyMessage}
          </div>
        ) : renderChart ? (
          renderChart(points)
        ) : (
          <DefaultRazorLinePlot points={points} valueUnit={valueUnit} />
        )}
      </div>

      {/* Screen-reader accessible tabular companion for plotted series */}
      {points.length > 0 ? (
        <table className="sr-only">
          <caption>{title} data points</caption>
          <thead>
            <tr>
              <th scope="col">Time</th>
              <th scope="col">{valueLabel}</th>
            </tr>
          </thead>
          <tbody>
            {points.map((point, idx) => (
              <tr key={`${point.timestamp}-${idx}`}>
                <td>{point.timestamp}</td>
                <td>
                  {point.value}
                  {valueUnit ?? ''}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
    </section>
  )
}
