import * as React from 'react'
import type { LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

export type VantageIconTone = 'secondary' | 'muted' | 'primary' | 'accent' | 'inherit'
export type VantageIconSize = 'default' | 'dock' | 'sm'

export interface VantageIconProps extends Omit<React.HTMLAttributes<HTMLSpanElement>, 'children'> {
  icon: LucideIcon
  size?: VantageIconSize
  tone?: VantageIconTone
  label?: string
}

const ICON_PX: Record<VantageIconSize, number> = {
  sm: 14,
  default: 16,
  dock: 18,
}

const TONE_CLASS: Record<VantageIconTone, string> = {
  secondary: 'text-[var(--ae-text-secondary)]',
  muted: 'text-[var(--ae-text-muted)]',
  primary: 'text-[var(--ae-text-primary)]',
  accent: 'text-[var(--ae-accent)]',
  inherit: 'text-current',
}

/**
 * Fixed 20px alignment box around a Lucide icon with strict 1.5px stroke weight.
 */
export function VantageIcon({
  icon: Icon,
  size = 'default',
  tone = 'secondary',
  label,
  className,
  ...props
}: VantageIconProps) {
  return (
    <span
      className={cn(
        'inline-flex h-5 w-5 shrink-0 items-center justify-center',
        TONE_CLASS[tone],
        className,
      )}
      aria-hidden={label ? undefined : true}
      role={label ? 'img' : undefined}
      aria-label={label}
      {...props}
    >
      <Icon size={ICON_PX[size]} strokeWidth={1.5} aria-hidden="true" />
    </span>
  )
}
