import * as React from 'react'
import { cn } from '@/lib/utils'

export type StatusTone = 'live' | 'warn' | 'fault' | 'active' | 'neutral'
export type StatusMarkVariant = 'inline' | 'tag'

export interface StatusMarkProps extends React.HTMLAttributes<HTMLSpanElement> {
  tone: StatusTone
  label?: string
  variant?: StatusMarkVariant
}

/**
 * Distinct geometric glyph per operational state — never color-only.
 */
export const STATUS_GLYPHS: Record<StatusTone, string> = {
  live: '●',
  warn: '▲',
  fault: '◆',
  active: '◌',
  neutral: '○',
}

const INLINE_TONE_CLASS: Record<StatusTone, string> = {
  live: 'text-[var(--ae-status-live)]',
  warn: 'text-[var(--ae-status-warn)]',
  fault: 'text-[var(--ae-status-fault)]',
  active: 'text-[var(--ae-status-active)]',
  neutral: 'text-[var(--ae-text-muted)]',
}

const TAG_TONE_CLASS: Record<StatusTone, string> = {
  live: 'bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]',
  warn: 'bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn-soft-fg)]',
  fault: 'bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault-soft-fg)]',
  active: 'bg-[var(--ae-status-active-soft)] text-[var(--ae-status-active-soft-fg)]',
  neutral: 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]',
}

function StatusGlyphSvg({ tone }: { tone: StatusTone }) {
  switch (tone) {
    case 'live':
      return (
        <svg viewBox="0 0 10 10" className="h-2.5 w-2.5 shrink-0" aria-hidden="true">
          <circle cx="5" cy="5" r="3.5" fill="currentColor" />
        </svg>
      )
    case 'warn':
      return (
        <svg viewBox="0 0 10 10" className="h-2.5 w-2.5 shrink-0" aria-hidden="true">
          <path d="M5 1.5L9 8.5H1L5 1.5Z" fill="currentColor" />
        </svg>
      )
    case 'fault':
      return (
        <svg viewBox="0 0 10 10" className="h-2.5 w-2.5 shrink-0" aria-hidden="true">
          <path d="M5 1L9 5L5 9L1 5L5 1Z" fill="currentColor" />
        </svg>
      )
    case 'active':
      return (
        <svg viewBox="0 0 10 10" className="h-2.5 w-2.5 shrink-0" aria-hidden="true">
          <circle
            cx="5"
            cy="5"
            r="3.25"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeDasharray="2.5 2"
          />
        </svg>
      )
    case 'neutral':
      return (
        <svg viewBox="0 0 10 10" className="h-2.5 w-2.5 shrink-0" aria-hidden="true">
          <circle cx="5" cy="5" r="3.25" fill="none" stroke="currentColor" strokeWidth="1.5" />
        </svg>
      )
  }
}

/**
 * Operational status indicator combining distinct geometric shape + semantic tint.
 * Rectangular 6px radius in tag mode (never rounded-full pill badges).
 */
export function StatusMark({
  tone,
  label,
  variant = 'inline',
  className,
  ...props
}: StatusMarkProps) {
  if (variant === 'tag') {
    return (
      <span
        data-slot="status-mark"
        data-tone={tone}
        data-glyph={STATUS_GLYPHS[tone]}
        className={cn(
          'inline-flex items-center gap-1.5 rounded-[var(--ae-radius-sm)] px-2 py-0.5 text-[0.75rem] font-medium leading-4',
          TAG_TONE_CLASS[tone],
          className,
        )}
        {...props}
      >
        <StatusGlyphSvg tone={tone} />
        {label ? <span>{label}</span> : <span className="sr-only">{tone}</span>}
      </span>
    )
  }

  return (
    <span
      data-slot="status-mark"
      data-tone={tone}
      data-glyph={STATUS_GLYPHS[tone]}
      className={cn(
        'inline-flex items-center gap-1.5 text-[0.8125rem] font-medium leading-5',
        className,
      )}
      {...props}
    >
      <span className={cn('inline-flex items-center', INLINE_TONE_CLASS[tone])}>
        <StatusGlyphSvg tone={tone} />
      </span>
      {label ? <span className="text-[var(--ae-text-primary)]">{label}</span> : null}
    </span>
  )
}
