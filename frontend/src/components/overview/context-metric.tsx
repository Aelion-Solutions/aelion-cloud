import { type LucideIcon } from 'lucide-react'
import { type ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** @deprecated legacy tones - map to semantic */
type LegacyTone = 'blue' | 'purple' | 'green' | 'orange'

type ContextMetricTone = 'neutral' | 'primary' | 'success' | 'warning' | 'destructive' | LegacyTone

const toneStyles: Record<
  Exclude<ContextMetricTone, LegacyTone>,
  { container: string; icon: string }
> = {
  neutral: {
    container: 'bg-muted/60',
    icon: 'text-muted-foreground',
  },
  primary: {
    container: 'bg-primary/10',
    icon: 'text-primary',
  },
  success: {
    container: 'bg-success/10',
    icon: 'text-success',
  },
  warning: {
    container: 'bg-warning/10',
    icon: 'text-warning',
  },
  destructive: {
    container: 'bg-destructive/10',
    icon: 'text-destructive',
  },
}

const legacyToneMap: Record<LegacyTone, keyof typeof toneStyles> = {
  blue: 'neutral',
  green: 'success',
  purple: 'neutral',
  orange: 'neutral',
}

function resolveTone(tone: ContextMetricTone): keyof typeof toneStyles {
  if (tone in legacyToneMap) {
    return legacyToneMap[tone as LegacyTone]
  }
  return tone as keyof typeof toneStyles
}

interface ContextMetricProps {
  label: string
  value: ReactNode
  detail?: string
  icon: LucideIcon
  tone?: ContextMetricTone
  /** split: label/value left, icon right. compact: icon left, tighter stack */
  variant?: 'split' | 'compact' | 'inline'
  className?: string
}

export function ContextMetric({
  label,
  value,
  detail,
  icon: Icon,
  tone = 'neutral',
  variant = 'split',
  className,
}: ContextMetricProps) {
  const styles = toneStyles[resolveTone(tone)]

  if (variant === 'inline') {
    return (
      <div className={cn('flex items-baseline gap-2 min-w-0', className)}>
        <span className="text-xs text-muted-foreground shrink-0">{label}</span>
        <span className="text-sm font-medium tabular-nums">{value}</span>
      </div>
    )
  }

  if (variant === 'compact') {
    return (
      <div className={cn('flex items-start gap-3 min-w-[7rem]', className)}>
        <div
          className={cn(
            'h-9 w-9 rounded-lg flex items-center justify-center shrink-0',
            styles.container,
          )}
        >
          <Icon className={cn('h-4 w-4', styles.icon)} />
        </div>
        <div className="min-w-0">
          <p className="text-xs text-muted-foreground">{label}</p>
          <div className="text-lg font-semibold tabular-nums leading-tight">{value}</div>
          {detail ? (
            <p className="text-xs text-foreground/55 mt-0.5">{detail}</p>
          ) : null}
        </div>
      </div>
    )
  }

  return (
    <div className={cn('flex items-start justify-between gap-3', className)}>
      <div className="min-w-0 flex-1">
        <p className="text-sm text-muted-foreground">{label}</p>
        <div className="text-lg font-semibold tabular-nums leading-none mt-0.5">{value}</div>
        {detail ? (
          <p className="text-xs text-foreground/55 mt-1.5">{detail}</p>
        ) : null}
      </div>
      <div
        className={cn(
          'h-10 w-10 rounded-lg flex items-center justify-center shrink-0',
          styles.container,
        )}
      >
        <Icon className={cn('h-5 w-5', styles.icon)} />
      </div>
    </div>
  )
}
