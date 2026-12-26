import * as React from 'react'
import { cn } from '@/lib/utils'

export type SightlineOrientation = 'horizontal' | 'vertical' | 'status-line'
export type SightlineTone = 'accent' | 'live' | 'warn' | 'fault' | 'active' | 'muted'

export interface SightlineProps extends React.HTMLAttributes<HTMLSpanElement> {
  orientation?: SightlineOrientation
  tone?: SightlineTone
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
 * Hover-expanding rounded-cap Sightline indicator:
 * - Horizontal: 14px x 2px rounded-full bar expanding via GPU scaleX(1.75) on hover/focus
 * - Status-line: inset left 2px x 10px bar encoding status hue + hover (1.5x) / active (1.8x) expansion
 * - Vertical: 2px x 14px vertical accent bar
 */
export function Sightline({
  orientation = 'horizontal',
  tone = 'accent',
  className,
  ...props
}: SightlineProps) {
  return (
    <span
      aria-hidden="true"
      data-slot="sightline"
      data-orientation={orientation}
      data-tone={tone}
      className={cn(ORIENTATION_CLASS[orientation], TONE_BG[tone], className)}
      {...props}
    />
  )
}
