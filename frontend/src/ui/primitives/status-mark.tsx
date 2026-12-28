import * as React from 'react'
import { cn } from '@/lib/utils'

export type StatusTone = 'live' | 'warn' | 'fault' | 'active' | 'neutral'
export type StatusMarkVariant = 'inline' | 'tag'

export interface StatusMarkProps extends React.HTMLAttributes<HTMLSpanElement> {
  tone: StatusTone
  label?: string
  variant?: StatusMarkVariant
}

const TONE_TEXT_CLASS: Record<StatusTone, string> = {
  live: 'text-[var(--ae-status-live)]',
  warn: 'text-[var(--ae-status-warn)]',
  fault: 'text-[var(--ae-status-fault)]',
  active: 'text-[var(--ae-status-active)]',
  neutral: 'text-[var(--ae-text-muted)]',
}

/**
 * Operational status text rendered in clean semantic color — no dot, no pill/box container.
 */
export function StatusMark({
  tone,
  label,
  variant = 'inline',
  className,
  ...props
}: StatusMarkProps) {
  return (
    <span
      data-slot="status-mark"
      data-tone={tone}
      className={cn(
        'inline-flex items-center font-medium tabular-nums',
        variant === 'tag' ? 'text-[0.75rem] leading-4' : 'text-[0.8125rem] leading-5',
        TONE_TEXT_CLASS[tone],
        className,
      )}
      {...props}
    >
      {label ?? <span className="sr-only">{tone}</span>}
    </span>
  )
}
