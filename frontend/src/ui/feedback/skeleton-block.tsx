import * as React from 'react'
import { cn } from '@/lib/utils'

export type SkeletonRadius = 'xs' | 'sm' | 'md' | 'full'

export interface SkeletonBlockProps extends React.HTMLAttributes<HTMLDivElement> {
  radius?: SkeletonRadius
}

const RADIUS_CLASS: Record<SkeletonRadius, string> = {
  xs: 'rounded-[var(--ae-radius-xs)]',
  sm: 'rounded-[var(--ae-radius-sm)]',
  md: 'rounded-[var(--ae-radius-md)]',
  full: 'rounded-[var(--ae-radius-full)]',
}

/**
 * Calm structural placeholder block using canonical elevated surface token.
 */
export function SkeletonBlock({ radius = 'sm', className, ...props }: SkeletonBlockProps) {
  return (
    <div
      aria-hidden="true"
      data-slot="skeleton-block"
      className={cn('animate-pulse bg-[var(--ae-bg-elevated)]', RADIUS_CLASS[radius], className)}
      {...props}
    />
  )
}
