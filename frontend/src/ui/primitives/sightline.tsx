import * as React from 'react'
import { cn } from '@/lib/utils'

export type SightlineOrientation = 'horizontal' | 'vertical'
export type SightlineTone = 'accent' | 'live' | 'warn' | 'fault' | 'active'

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
}

/**
 * Precision inset rounded-cap active indicator for navigation anchors and ContextRail items.
 * - Horizontal: centered 16px x 2px rounded-full capsule inset inside bottom padding
 * - Vertical: centered 2px x 14px rounded-full capsule inset from row edges
 * Never clips against parent border radii.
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
      className={cn(
        orientation === 'horizontal' ? 'ae-sightline' : 'ae-sightline-vertical',
        TONE_BG[tone],
        className,
      )}
      {...props}
    />
  )
}
