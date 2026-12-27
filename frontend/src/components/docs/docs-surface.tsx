import * as React from 'react'
import { cn } from '@/lib/utils'

/**
 * Server-safe Aelion Vantage documentation surface primitives built strictly on
 * canonical `--ae-*` tokens, 1px `--ae-border-subtle` hairlines, and 4px grid geometry.
 */

export function DocsCard({ className, ...props }: React.ComponentProps<'section'>) {
  return (
    <section
      data-slot="docs-card"
      className={cn(
        'flex flex-col rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)]',
        className,
      )}
      {...props}
    />
  )
}

export function DocsCardHeader({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="docs-card-header"
      className={cn('flex flex-col gap-1 px-5 pt-5 pb-3', className)}
      {...props}
    />
  )
}

export function DocsCardTitle({ className, children, ...props }: React.ComponentProps<'h2'>) {
  return (
    <h2
      data-slot="docs-card-title"
      className={cn(
        'text-[1rem] font-medium leading-snug text-[var(--ae-text-primary)]',
        className,
      )}
      {...props}
    >
      {children}
    </h2>
  )
}

export function DocsCardDescription({ className, ...props }: React.ComponentProps<'p'>) {
  return (
    <p
      data-slot="docs-card-description"
      className={cn('text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]', className)}
      {...props}
    />
  )
}

export function DocsCardContent({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="docs-card-content"
      className={cn('px-5 pb-5 pt-1 text-[0.875rem] text-[var(--ae-text-secondary)]', className)}
      {...props}
    />
  )
}

export type DocsAlertTone = 'neutral' | 'warn' | 'fault' | 'live' | 'active'

const ALERT_TONE_CLASS: Record<DocsAlertTone, string> = {
  neutral:
    'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]',
  warn: 'border-[var(--ae-status-warn)] bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn-soft-fg)]',
  fault:
    'border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault-soft-fg)]',
  live: 'border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]',
  active:
    'border-[var(--ae-status-active)] bg-[var(--ae-status-active-soft)] text-[var(--ae-status-active-soft-fg)]',
}

export function DocsAlert({
  tone = 'neutral',
  className,
  ...props
}: React.ComponentProps<'div'> & { tone?: DocsAlertTone }) {
  return (
    <div
      role="note"
      data-slot="docs-alert"
      data-tone={tone}
      className={cn(
        'relative grid w-full grid-cols-[1rem_1fr] items-start gap-x-3 gap-y-1 rounded-[var(--ae-radius-md)] border px-4 py-3 text-[0.875rem]',
        '[&>svg]:mt-0.5 [&>svg]:size-4 [&>svg]:shrink-0 [&>svg]:text-current',
        ALERT_TONE_CLASS[tone],
        className,
      )}
      {...props}
    />
  )
}

export function DocsAlertTitle({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="docs-alert-title"
      className={cn('col-start-2 font-medium leading-snug text-[var(--ae-text-primary)]', className)}
      {...props}
    />
  )
}

export function DocsAlertDescription({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="docs-alert-description"
      className={cn(
        'col-start-2 text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)] [&_p]:leading-relaxed',
        className,
      )}
      {...props}
    />
  )
}

export function DocsTable({ className, ...props }: React.ComponentProps<'table'>) {
  return (
    <div className="w-full overflow-x-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)]">
      <table
        data-slot="docs-table"
        className={cn('w-full border-collapse text-left text-[0.8125rem]', className)}
        {...props}
      />
    </div>
  )
}

export function DocsTableHeader({ className, ...props }: React.ComponentProps<'thead'>) {
  return (
    <thead
      className={cn(
        'border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] text-[0.75rem] font-medium text-[var(--ae-text-muted)]',
        className,
      )}
      {...props}
    />
  )
}

export function DocsTableBody({ className, ...props }: React.ComponentProps<'tbody'>) {
  return (
    <tbody
      className={cn('divide-y divide-[var(--ae-border-subtle)]', className)}
      {...props}
    />
  )
}

export function DocsTableRow({ className, ...props }: React.ComponentProps<'tr'>) {
  return (
    <tr
      className={cn(
        'transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]',
        className,
      )}
      {...props}
    />
  )
}

export function DocsTableHead({ className, ...props }: React.ComponentProps<'th'>) {
  return (
    <th
      className={cn('px-3 py-2 font-medium text-[var(--ae-text-muted)]', className)}
      {...props}
    />
  )
}

export function DocsTableCell({ className, ...props }: React.ComponentProps<'td'>) {
  return (
    <td
      className={cn('px-3 py-2.5 text-[var(--ae-text-secondary)] align-top', className)}
      {...props}
    />
  )
}
