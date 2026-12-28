'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'
import { StatusMark, type StatusTone } from '../primitives/status-mark'

export interface VigilCapsuleProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  onlineNodes: number
  totalNodes: number
  onlinePlayers?: number
  status?: StatusTone
  issueCount?: number
  /** Custom readout label when node/player counts aren't used. */
  label?: string
  nodesUnitLabel?: string
  onlineUnitLabel?: string
  alertSingularLabel?: string
  alertPluralLabel?: string
}

/**
 * Compact HorizonBar operational telemetry capsule (`2/2 nodes · 258 online`).
 * Adapts to `2/2 · 258` at 1024px to preserve horizontal headroom, and accurately
 * shifts glyph + color to `warn` or `fault` when degraded.
 */
export const VigilCapsule = React.forwardRef<HTMLButtonElement, VigilCapsuleProps>(
  function VigilCapsule(
    {
      onlineNodes,
      totalNodes,
      onlinePlayers,
      status = 'live',
      issueCount = 0,
      label,
      nodesUnitLabel = 'nodes',
      onlineUnitLabel = 'online',
      alertSingularLabel = 'alert',
      alertPluralLabel = 'alerts',
      className,
      type = 'button',
      ...props
    },
    ref,
  ) {
    const hasIssues = issueCount > 0 && (status === 'fault' || status === 'warn')
    const nodesRatio = `${onlineNodes}/${totalNodes}`

    return (
      <button
        ref={ref}
        type={type}
        data-slot="vigil-capsule"
        data-tone={status}
        className={cn(
          'ae-hit-target inline-flex h-8 items-center gap-2 rounded-[var(--ae-radius-sm)] border px-2.5 text-[0.75rem] font-medium tabular-nums whitespace-nowrap',
          'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
          hasIssues && status === 'fault'
            ? 'border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault-soft-fg)]'
            : hasIssues && status === 'warn'
              ? 'border-[var(--ae-status-warn)] bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn-soft-fg)]'
              : 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-secondary)] hover:border-[var(--ae-border-control)] hover:text-[var(--ae-text-primary)]',
          className,
        )}
        {...props}
      >
        {status !== 'live' ? <StatusMark tone={status} /> : null}
        {label ? (
          <span>{label}</span>
        ) : (
          <span className="inline-flex items-center gap-1.5">
            <span className="text-[var(--ae-text-primary)]">{nodesRatio}</span>
            <span className="hidden xl:inline">{nodesUnitLabel}</span>
            {onlinePlayers !== undefined ? (
              <>
                <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                  ·
                </span>
                <span className="text-[var(--ae-text-primary)]">{onlinePlayers}</span>
                <span className="hidden xl:inline">{onlineUnitLabel}</span>
              </>
            ) : null}
            {hasIssues ? (
              <>
                <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                  ·
                </span>
                <span>
                  {issueCount} {issueCount === 1 ? alertSingularLabel : alertPluralLabel}
                </span>
              </>
            ) : null}
          </span>
        )}
      </button>
    )
  },
)
