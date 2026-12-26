import * as React from 'react'
import { cn } from '@/lib/utils'
import { ProgressMeter, type ProgressMeterTone } from '../feedback/progress-meter'

export interface AllocationLedgerItem {
  id: string
  label: string
  percent: number
  /** Tabular binary IEC readout such as `36.0 / 84.0 GiB` or `2 of 2`. */
  detail: string
  /** Defaults to neutral graphite to preserve <2% Iris quarantine. */
  tone?: ProgressMeterTone
}

export interface AllocationLedgerProps extends React.HTMLAttributes<HTMLElement> {
  title?: string
  items: readonly AllocationLedgerItem[]
  headerAction?: React.ReactNode
}

/**
 * Right-hand capacity ledger with neutral graphite progress bars and binary GiB/MiB tabular figures.
 */
export function AllocationLedger({
  title = 'Capacity',
  items,
  headerAction,
  className,
  ...props
}: AllocationLedgerProps) {
  return (
    <section
      aria-label={title}
      data-slot="allocation-ledger"
      className={cn(
        'flex flex-col rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5',
        className,
      )}
      {...props}
    >
      <div className="mb-4 flex items-center justify-between gap-2">
        <h2 className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
          {title}
        </h2>
        {headerAction}
      </div>

      <div className="flex flex-1 flex-col justify-between gap-4">
        {items.map((item) => {
          const safePercent = Math.max(0, Math.min(100, Number.isFinite(item.percent) ? item.percent : 0))
          return (
            <ProgressMeter
              key={item.id}
              label={item.label}
              value={safePercent}
              max={100}
              valueLabel={`${safePercent.toFixed(1)}%`}
              detail={item.detail}
              tone={item.tone ?? 'neutral'}
              size="md"
            />
          )
        })}
      </div>
    </section>
  )
}
