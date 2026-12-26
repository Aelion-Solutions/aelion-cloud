import * as React from 'react'
import { cn } from '@/lib/utils'

export type TagTone = 'neutral' | 'accent' | 'live' | 'warn' | 'fault' | 'active' | 'mono'

export interface TagProps extends React.HTMLAttributes<HTMLSpanElement> {
  tone?: TagTone
}

const TONE_CLASS: Record<TagTone, string> = {
  neutral: 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] border-[var(--ae-border-subtle)]',
  accent: 'bg-[var(--ae-accent-soft)] text-[var(--ae-accent-soft-fg)] border-transparent',
  live: 'bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)] border-transparent',
  warn: 'bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn-soft-fg)] border-transparent',
  fault: 'bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault-soft-fg)] border-transparent',
  active: 'bg-[var(--ae-status-active-soft)] text-[var(--ae-status-active-soft-fg)] border-transparent',
  mono: 'bg-[var(--ae-bg-recessed)] text-[var(--ae-text-primary)] border-[var(--ae-border-subtle)] font-mono tabular-nums',
}

/**
 * Rectangular 6px-radius operational tag (never rounded-full pill badges).
 */
export function Tag({ tone = 'neutral', className, children, ...props }: TagProps) {
  return (
    <span
      data-slot="tag"
      data-tone={tone}
      className={cn(
        'inline-flex items-center gap-1 rounded-[var(--ae-radius-sm)] border px-2 py-0.5 text-[0.75rem] font-medium leading-4',
        TONE_CLASS[tone],
        className,
      )}
      {...props}
    >
      {children}
    </span>
  )
}
