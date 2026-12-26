import * as React from 'react'
import { cn } from '@/lib/utils'

export interface DividerProps extends React.HTMLAttributes<HTMLDivElement> {
  orientation?: 'horizontal' | 'vertical'
  emphasis?: 'subtle' | 'control'
  decorative?: boolean
}

/**
 * Crisp 1px structural hairline divider.
 */
export function Divider({
  orientation = 'horizontal',
  emphasis = 'subtle',
  decorative = true,
  className,
  ...props
}: DividerProps) {
  return (
    <div
      data-slot="divider"
      role={decorative ? 'none' : 'separator'}
      aria-orientation={decorative ? undefined : orientation}
      aria-hidden={decorative ? true : undefined}
      className={cn(
        'shrink-0',
        emphasis === 'control' ? 'bg-[var(--ae-border-control)]' : 'bg-[var(--ae-border-subtle)]',
        orientation === 'horizontal' ? 'h-px w-full' : 'h-full w-px self-stretch',
        className,
      )}
      {...props}
    />
  )
}
