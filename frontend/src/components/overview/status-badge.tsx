import { cn } from '@/lib/utils'

export type StatusBadgeVariant =
  | 'running'
  | 'stopped'
  | 'transitional'
  | 'crashed'
  | 'offline'
  | 'provisioning'
  | 'neutral'

const variantStyles: Record<
  StatusBadgeVariant,
  { dot: string; badge: string }
> = {
  running: {
    dot: 'bg-success',
    badge: 'border-success/30 bg-success/10 text-success',
  },
  stopped: {
    dot: 'bg-muted-foreground/40',
    badge: 'border-border bg-muted/50 text-muted-foreground',
  },
  transitional: {
    dot: 'bg-warning animate-pulse',
    badge: 'border-warning/30 bg-warning/10 text-warning',
  },
  crashed: {
    dot: 'bg-destructive',
    badge: 'border-destructive/30 bg-destructive/10 text-destructive',
  },
  offline: {
    dot: 'bg-muted-foreground/30',
    badge: 'border-border bg-muted/40 text-muted-foreground',
  },
  provisioning: {
    dot: 'bg-primary',
    badge: 'border-primary/30 bg-primary/10 text-primary',
  },
  neutral: {
    dot: 'bg-muted-foreground/50',
    badge: 'border-border bg-muted/50 text-foreground',
  },
}

interface StatusBadgeProps {
  variant: StatusBadgeVariant
  label: string
  className?: string
  pulse?: boolean
}

export function StatusBadge({ variant, label, className, pulse }: StatusBadgeProps) {
  const styles = variantStyles[variant]

  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-medium',
        styles.badge,
        className,
      )}
    >
      <span
        className={cn('h-1.5 w-1.5 rounded-full shrink-0', styles.dot, pulse && 'animate-pulse')}
      />
      {label}
    </span>
  )
}
