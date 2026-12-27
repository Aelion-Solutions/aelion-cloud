'use client'

import { cn } from '@/lib/utils'

export interface AppLoaderProps {
  size?: 'sm' | 'md' | 'lg'
  className?: string
  label?: string
}

const sizes = {
  sm: { cell: 5, gap: 2, grid: 19 },
  md: { cell: 7, gap: 3, grid: 27 },
  lg: { cell: 9, gap: 3, grid: 33 },
}

/** 3x3 cascade grid pulse (preview #34). */
export function AppLoader({ size = 'md', className, label }: AppLoaderProps) {
  const { cell, gap, grid } = sizes[size]

  return (
    <div
      className={cn('inline-flex flex-col items-center gap-2 text-[var(--ae-accent)]', className)}
      role="status"
      aria-label={label ?? 'Loading'}
    >
      <div
        className="grid"
        style={{
          width: grid,
          height: grid,
          gridTemplateColumns: 'repeat(3, 1fr)',
          gap,
        }}
      >
        {Array.from({ length: 9 }, (_, i) => (
          <span
            key={i}
            className="animate-grid-pulse rounded-[2px] bg-current"
            style={{
              width: cell,
              height: cell,
              animationDelay: `${((i % 3) + Math.floor(i / 3)) * 100}ms`,
            }}
          />
        ))}
      </div>
      {label ? <span className="text-[0.875rem] text-[var(--ae-text-muted)]">{label}</span> : null}
    </div>
  )
}
