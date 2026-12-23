import { type ReactNode } from 'react'
import { cn } from '@/lib/utils'

type StatusPanelStatus = 'healthy' | 'degraded' | 'unhealthy' | 'offline' | 'warning'

const statusStyles: Record<
  StatusPanelStatus,
  { border: string; background: string; title: string }
> = {
  healthy: {
    border: 'border-l-success',
    background: 'bg-success/8',
    title: 'text-success',
  },
  degraded: {
    border: 'border-l-warning',
    background: 'bg-warning/8',
    title: 'text-warning',
  },
  unhealthy: {
    border: 'border-l-destructive',
    background: 'bg-destructive/10',
    title: 'text-destructive',
  },
  offline: {
    border: 'border-l-muted-foreground/40',
    background: 'bg-muted/40',
    title: 'text-muted-foreground',
  },
  warning: {
    border: 'border-l-warning',
    background: 'bg-warning/8',
    title: 'text-warning',
  },
}

interface StatusPanelProps {
  status: StatusPanelStatus
  title: string
  description?: string
  badge?: ReactNode
  children?: ReactNode
  className?: string
  size?: 'default' | 'compact'
}

export function StatusPanel({
  status,
  title,
  description,
  badge,
  children,
  className,
  size = 'default',
}: StatusPanelProps) {
  const styles = statusStyles[status]
  const compact = size === 'compact'

  return (
    <div
      className={cn(
        'rounded-lg border border-border/60 border-l-4',
        compact ? 'px-4 py-3' : 'px-5 py-4',
        styles.border,
        styles.background,
        className,
      )}
    >
      <div className="flex items-center justify-between gap-4">
        <div className="min-w-0">
          <h3 className={cn(compact ? 'text-sm font-semibold' : 'text-base font-semibold', styles.title)}>
            {title}
          </h3>
          {description ? (
            <p className="text-sm text-muted-foreground mt-0.5">{description}</p>
          ) : null}
        </div>
        {badge}
      </div>
      {children ? <div className={compact ? 'mt-3' : 'mt-4'}>{children}</div> : null}
    </div>
  )
}
