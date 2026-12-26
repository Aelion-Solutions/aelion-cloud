import * as React from 'react'
import type { LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import { VantageIcon } from '../primitives/vantage-icon'

export interface EmptyViewProps extends React.HTMLAttributes<HTMLDivElement> {
  icon?: LucideIcon
  title: string
  description?: string
  action?: React.ReactNode
}

/**
 * Calm empty state with crisp sentence-case copy (zero trailing periods) and optional single action.
 */
export function EmptyView({
  icon,
  title,
  description,
  action,
  className,
  ...props
}: EmptyViewProps) {
  return (
    <div
      data-slot="empty-view"
      className={cn(
        'flex flex-col items-center justify-center rounded-[var(--ae-radius-md)] border border-dashed border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-6 py-10 text-center',
        className,
      )}
      {...props}
    >
      {icon ? (
        <div className="mb-3 inline-flex h-10 w-10 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-elevated)]">
          <VantageIcon icon={icon} tone="muted" />
        </div>
      ) : null}
      <p className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">{title}</p>
      {description ? (
        <p className="mt-1 max-w-sm text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
          {description}
        </p>
      ) : null}
      {action ? <div className="mt-4">{action}</div> : null}
    </div>
  )
}
