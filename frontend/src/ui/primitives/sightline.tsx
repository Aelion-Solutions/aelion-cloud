import * as React from 'react'
import { cn } from '@/lib/utils'

export type SightlineOrientation = 'horizontal' | 'vertical' | 'status-line'
export type SightlineTone = 'accent' | 'live' | 'warn' | 'fault' | 'active' | 'muted'

export interface SightlineProps extends React.HTMLAttributes<HTMLSpanElement> {
  orientation?: SightlineOrientation
  tone?: SightlineTone
  /**
   * Marks a horizontal tab Sightline as active (full label width) vs inactive
   * (hidden at rest, centered preview bar on hover/focus-visible).
   */
  active?: boolean
}

const TONE_BG: Record<SightlineTone, string> = {
  accent: 'bg-[var(--ae-accent)]',
  live: 'bg-[var(--ae-status-live)]',
  warn: 'bg-[var(--ae-status-warn)]',
  fault: 'bg-[var(--ae-status-fault)]',
  active: 'bg-[var(--ae-status-active)]',
  muted: 'bg-[var(--ae-text-muted)]',
}

const ORIENTATION_CLASS: Record<SightlineOrientation, string> = {
  horizontal: 'ae-sightline',
  vertical: 'ae-sightline-vertical',
  'status-line': 'ae-status-line',
}

/**
 * Rounded-cap Sightline indicator:
 * - Horizontal: full-label-width 2px bar hidden at rest (scaleX(0)), centered hover/focus preview (scaleX(0.38)), full width when active (scaleX(1))
 * - Status-line: inset left 2px x 10px bar encoding status hue + hover (1.5x) / active (1.8x) expansion
 * - Vertical: 2px x 14px vertical accent bar
 */
export function Sightline({
  orientation = 'horizontal',
  tone = 'accent',
  active,
  className,
  ...props
}: SightlineProps) {
  return (
    <span
      aria-hidden="true"
      data-slot="sightline"
      data-orientation={orientation}
      data-tone={tone}
      data-active={active !== undefined ? String(active) : undefined}
      className={cn(ORIENTATION_CLASS[orientation], TONE_BG[tone], className)}
      {...props}
    />
  )
}
