import * as React from 'react'
import { cn } from '@/lib/utils'

export type ProgressMeterTone = 'neutral' | 'live' | 'warn' | 'fault' | 'active'

export interface ProgressMeterProps extends React.HTMLAttributes<HTMLDivElement> {
  value: number
  max?: number
  label?: string
  valueLabel?: string
  detail?: string
  tone?: ProgressMeterTone
  size?: 'sm' | 'md'
}

const FILL_CLASS: Record<ProgressMeterTone, string> = {
  neutral: 'bg-[var(--ae-bar-neutral)]',
  live: 'bg-[var(--ae-status-live)]',
  warn: 'bg-[var(--ae-status-warn)]',
  fault: 'bg-[var(--ae-status-fault)]',
  active: 'bg-[var(--ae-status-active)]',
}

const VALUE_INK_CLASS: Record<ProgressMeterTone, string> = {
  neutral: 'text-[var(--ae-text-secondary)]',
  live: 'text-[var(--ae-text-secondary)]',
  warn: 'text-[var(--ae-status-warn)]',
  fault: 'text-[var(--ae-status-fault)]',
  active: 'text-[var(--ae-status-active)]',
}

/**
 * Clean flat progress meter with semantic Vantage status tones (zero gradients).
 */
export function ProgressMeter({
  value,
  max = 100,
  label,
  valueLabel,
  detail,
  tone = 'neutral',
  size = 'md',
  className,
  ...props
}: ProgressMeterProps) {
  const safeMax = max > 0 ? max : 100
  const clamped = Math.max(0, Math.min(safeMax, Number.isFinite(value) ? value : 0))
  const percent = (clamped / safeMax) * 100

  return (
    <div
      data-slot="progress-meter"
      data-tone={tone}
      className={cn('flex w-full flex-col gap-1.5', className)}
      {...props}
    >
      {label || valueLabel ? (
        <div className="flex items-baseline justify-between gap-2 text-[0.8125rem] leading-4">
          {label ? (
            <span className="font-medium text-[var(--ae-text-primary)]">{label}</span>
          ) : (
            <span />
          )}
          {valueLabel ? (
            <span className={cn('font-medium tabular-nums', VALUE_INK_CLASS[tone])}>
              {valueLabel}
            </span>
          ) : null}
        </div>
      ) : null}

      <div
        role="progressbar"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={safeMax}
        aria-valuenow={Math.round(clamped * 10) / 10}
        className={cn(
          'w-full overflow-hidden rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-recessed)]',
          size === 'sm' ? 'h-1.5' : 'h-2',
        )}
      >
        <div
          className={cn(
            'h-full rounded-[var(--ae-radius-xs)] transition-[width] duration-[var(--ae-duration-base)] ease-[var(--ae-ease)]',
            FILL_CLASS[tone],
          )}
          style={{ width: `${percent}%` }}
        />
      </div>

      {detail ? (
        <p className="text-[0.75rem] tabular-nums leading-4 text-[var(--ae-text-muted)]">
          {detail}
        </p>
      ) : null}
    </div>
  )
}
