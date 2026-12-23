import { type ReactNode } from 'react'
import { cn } from '@/lib/utils'

type StatusStripStatus = 'healthy' | 'warning' | 'degraded' | 'unhealthy' | 'offline'

const statusStyles: Record<StatusStripStatus, { border: string; bg: string; title: string }> = {
  healthy: {
    border: 'border-l-success',
    bg: 'bg-success/8',
    title: 'text-success',
  },
  warning: {
    border: 'border-l-warning',
    bg: 'bg-warning/8',
    title: 'text-warning',
  },
  degraded: {
    border: 'border-l-warning',
    bg: 'bg-warning/10',
    title: 'text-warning',
  },
  unhealthy: {
    border: 'border-l-destructive',
    bg: 'bg-destructive/10',
    title: 'text-destructive',
  },
  offline: {
    border: 'border-l-muted-foreground/40',
    bg: 'bg-muted/40',
    title: 'text-muted-foreground',
  },
}

interface StatusStripProps {
  status: StatusStripStatus
  title: string
  metrics?: ReactNode
  trailing?: ReactNode
  className?: string
}

export function StatusStrip({ status, title, metrics, trailing, className }: StatusStripProps) {
  const styles = statusStyles[status]

  return (
    <div
      className={cn(
        'flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border border-border/60 border-l-4 px-4 py-2.5 min-h-11',
        styles.border,
        styles.bg,
        className,
      )}
    >
      <span className={cn('text-sm font-medium shrink-0', styles.title)}>{title}</span>
      {metrics ? (
        <span className="text-sm text-foreground/70 flex flex-wrap items-center gap-x-3 gap-y-1">
          {metrics}
        </span>
      ) : null}
      {trailing ? <span className="ml-auto shrink-0">{trailing}</span> : null}
    </div>
  )
}
