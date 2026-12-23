import { type ReactNode } from 'react'
import { cn } from '@/lib/utils'

interface SectionShellProps {
  title?: string
  action?: ReactNode
  children: ReactNode
  className?: string
  contentClassName?: string
}

export function SectionShell({
  title,
  action,
  children,
  className,
  contentClassName,
}: SectionShellProps) {
  return (
    <section
      className={cn(
        'rounded-lg border border-border/70 bg-card/30',
        className,
      )}
    >
      {title ? (
        <div className="flex items-center justify-between gap-3 border-b border-border/60 px-3 py-2">
          <h2 className="text-sm font-medium">{title}</h2>
          {action}
        </div>
      ) : null}
      <div className={cn(title ? 'px-4 py-3' : 'p-4', contentClassName)}>{children}</div>
    </section>
  )
}
