'use client'

import * as React from 'react'
import Link from 'next/link'
import { cn } from '@/lib/utils'
import { StatusMark, type StatusTone } from '../primitives/status-mark'

export interface VigilActionChip {
  id: string
  target: string
  actionLabel: string
  href?: string
  onAction?: () => void
  mono?: boolean
}

export interface VigilPassiveNote {
  id: string
  target: string
  detail: string
  mono?: boolean
}

export interface VigilStripProps extends React.HTMLAttributes<HTMLDivElement> {
  faultCount?: number
  warnCount?: number
  summaryLabel?: string
  actions?: readonly VigilActionChip[]
  passiveNotes?: readonly VigilPassiveNote[]
  showHealthy?: boolean
  healthyLabel?: string
}

/**
 * Unified operational triage strip.
 * Uniform 12px rounded card (zero vertical left-edge stripe), semantic StatusMark glyphs,
 * interactive action chips (>=44px mobile hit targets), and plain-text unboxed passive notes.
 * Collapses cleanly when healthy unless `showHealthy` is enabled.
 */
export function VigilStrip({
  faultCount = 0,
  warnCount = 0,
  summaryLabel,
  actions = [],
  passiveNotes = [],
  showHealthy = false,
  healthyLabel = 'All systems nominal',
  className,
  ...props
}: VigilStripProps) {
  const hasFaults = faultCount > 0
  const hasWarnings = warnCount > 0
  const hasItems = actions.length > 0 || passiveNotes.length > 0
  const isHealthy = !hasFaults && !hasWarnings && !hasItems

  if (isHealthy && !showHealthy) {
    return null
  }

  if (isHealthy) {
    return (
      <div
        role="status"
        data-slot="vigil-strip"
        data-state="healthy"
        className={cn(
          'flex items-center gap-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-4 py-2.5 text-[0.8125rem] text-[var(--ae-text-secondary)]',
          className,
        )}
        {...props}
      >
        <StatusMark tone="live" label={healthyLabel} />
      </div>
    )
  }

  const summaryTone: StatusTone = hasFaults ? 'fault' : 'warn'

  return (
    <section
      aria-label="Fleet status triage"
      data-slot="vigil-strip"
      data-state={hasFaults ? 'fault' : 'warn'}
      className={cn(
        'flex flex-col gap-2.5 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-4 py-2.5 lg:flex-row lg:items-center lg:justify-between lg:gap-4',
        className,
      )}
      {...props}
    >
      <div className="flex flex-col gap-2.5 lg:flex-row lg:flex-wrap lg:items-center lg:gap-3 min-w-0">
        <div className="flex flex-wrap items-center gap-2.5 lg:border-r lg:border-[var(--ae-border-subtle)] lg:pr-3.5 shrink-0">
          {summaryLabel ? (
            <StatusMark tone={summaryTone} label={summaryLabel} />
          ) : (
            <>
              {hasFaults ? (
                <StatusMark
                  tone="fault"
                  label={`${faultCount} ${faultCount === 1 ? 'fault' : 'faults'}`}
                />
              ) : null}
              {hasFaults && hasWarnings ? (
                <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                  ·
                </span>
              ) : null}
              {hasWarnings ? (
                <StatusMark
                  tone="warn"
                  label={`${warnCount} draining`}
                />
              ) : null}
            </>
          )}
        </div>

        {actions.length > 0 ? (
          <div className="flex flex-wrap items-center gap-2">
            {actions.map((chip) => {
              const chipClass = cn(
                'ae-hit-target inline-flex min-h-8 items-center gap-1.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] px-2.5 py-1 text-[0.8125rem] text-[var(--ae-text-primary)]',
                'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                'hover:border-[var(--ae-border-control-hover)] hover:bg-[var(--ae-bg-hover)]',
              )
              const inner = (
                <>
                  <span className={cn('font-medium', chip.mono ? 'font-mono' : undefined)}>
                    {chip.target}
                  </span>
                  <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                    ·
                  </span>
                  <span className="font-medium text-[var(--ae-accent)]">{chip.actionLabel}</span>
                </>
              )

              if (chip.href) {
                return (
                  <Link
                    key={chip.id}
                    href={chip.href}
                    onClick={chip.onAction}
                    className={chipClass}
                  >
                    {inner}
                  </Link>
                )
              }

              return (
                <button
                  key={chip.id}
                  type="button"
                  onClick={chip.onAction}
                  className={chipClass}
                >
                  {inner}
                </button>
              )
            })}
          </div>
        ) : null}

        {passiveNotes.length > 0 ? (
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[0.8125rem] text-[var(--ae-text-secondary)]">
            {passiveNotes.map((note) => (
              <span key={note.id} className="inline-flex items-center gap-1">
                <span
                  className={cn(
                    'font-medium text-[var(--ae-text-primary)]',
                    note.mono ? 'font-mono' : undefined,
                  )}
                >
                  {note.target}
                </span>
                <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                  ·
                </span>
                <span>{note.detail}</span>
              </span>
            ))}
          </div>
        ) : null}
      </div>
    </section>
  )
}
