import * as React from 'react'
import { cn } from '@/lib/utils'

export type KeycapProps = React.HTMLAttributes<HTMLElement>

/**
 * 4px-radius monospace keyboard shortcut badge.
 */
export function Keycap({ className, children, ...props }: KeycapProps) {
  return (
    <kbd
      data-slot="keycap"
      className={cn(
        'inline-flex items-center justify-center rounded-[var(--ae-radius-xs)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5 font-mono text-[var(--ae-type-kbd)] font-medium leading-none text-[var(--ae-text-secondary)]',
        className,
      )}
      {...props}
    >
      {children}
    </kbd>
  )
}
