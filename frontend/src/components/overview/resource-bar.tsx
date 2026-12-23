import { Progress } from '@/components/ui/progress'
import { cn } from '@/lib/utils'
import type { LucideIcon } from 'lucide-react'

interface ResourceBarThresholds {
  /** Utilization warning threshold (default 70). */
  warningAt?: number
  /** Utilization critical threshold (default 90). */
  criticalAt?: number
}

interface ResourceBarProps {
  label: string
  percent: number
  caption?: string
  icon?: LucideIcon
  mode?: 'utilization' | 'availability'
  thresholds?: ResourceBarThresholds
  className?: string
}

function getFillClass(
  percent: number,
  mode: 'utilization' | 'availability',
  warningAt: number,
  criticalAt: number,
): string {
  if (mode === 'availability') {
    if (percent >= 90) return '[&_[data-slot=progress-indicator]]:bg-success'
    if (percent >= 50) return '[&_[data-slot=progress-indicator]]:bg-warning'
    return '[&_[data-slot=progress-indicator]]:bg-destructive'
  }

  if (percent >= criticalAt) return '[&_[data-slot=progress-indicator]]:bg-destructive'
  if (percent >= warningAt) return '[&_[data-slot=progress-indicator]]:bg-warning'
  return '[&_[data-slot=progress-indicator]]:bg-primary'
}

export function ResourceBar({
  label,
  percent,
  caption,
  icon: Icon,
  mode = 'utilization',
  thresholds,
  className,
}: ResourceBarProps) {
  const clamped = Math.max(0, Math.min(100, percent))
  const warningAt = thresholds?.warningAt ?? 70
  const criticalAt = thresholds?.criticalAt ?? 90
  const warn = Math.min(warningAt, criticalAt)
  const crit = Math.max(warningAt, criticalAt)

  return (
    <div className={cn('space-y-1.5', className)}>
      <div className="flex items-center justify-between gap-2 text-sm">
        <span className="flex items-center gap-2 min-w-0">
          {Icon ? <Icon className="h-3.5 w-3.5 text-muted-foreground shrink-0" /> : null}
          <span className="font-medium truncate">{label}</span>
        </span>
        <span
          className={cn(
            'shrink-0 text-xs tabular-nums',
            mode === 'utilization' && clamped >= crit
              ? 'text-destructive'
              : mode === 'utilization' && clamped >= warn
                ? 'text-warning'
                : 'text-foreground/55',
          )}
        >
          {clamped.toFixed(1)}%
        </span>
      </div>
      <Progress value={clamped} className={cn('h-1.5', getFillClass(clamped, mode, warn, crit))} />
      {caption ? <p className="text-xs tabular-nums text-foreground/55">{caption}</p> : null}
    </div>
  )
}
