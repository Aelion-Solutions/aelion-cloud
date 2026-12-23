'use client'

import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export type MetricTone = 'default' | 'success' | 'warning' | 'destructive' | 'primary' | 'accent'

export interface MetricStripItem {
  key: string
  label: string
  value: ReactNode
  icon?: React.ComponentType<{ className?: string }>
  tone?: MetricTone
  hidden?: boolean
}

const toneValueClass: Record<MetricTone, string> = {
  default: 'text-foreground',
  success: 'text-success',
  warning: 'text-warning',
  destructive: 'text-destructive',
  primary: 'text-primary',
  accent: 'text-accent',
}

const toneIconClass: Record<MetricTone, string> = {
  default: 'text-muted-foreground',
  success: 'text-success',
  warning: 'text-warning',
  destructive: 'text-destructive',
  primary: 'text-primary',
  accent: 'text-accent',
}

export function MetricStrip({
  items,
  className,
}: {
  items: MetricStripItem[]
  className?: string
}) {
  const visible = items.filter((item) => !item.hidden)
  if (visible.length === 0) return null

  return (
    <div className={cn('ae-metric-strip', className)}>
      {visible.map((item, index) => {
        const tone = item.tone ?? 'default'
        const Icon = item.icon
        return (
          <div key={item.key} className="contents">
            {index > 0 ? <div className="ae-metric-strip__divider" aria-hidden /> : null}
            <div className="ae-metric-strip__item">
              {Icon ? <Icon className={cn('h-3.5 w-3.5 shrink-0', toneIconClass[tone])} /> : null}
              <span className={cn('ae-metric-strip__value', toneValueClass[tone])}>{item.value}</span>
              <span className="ae-metric-strip__label">{item.label}</span>
            </div>
          </div>
        )
      })}
    </div>
  )
}
