'use client'

import { Network, ShieldAlert, ShieldCheck, Wifi } from 'lucide-react'
import { cn } from '@/lib/utils'

interface NodeStatsCardsProps {
  total: number
  connected: number
  registered: number
  locked: number
}

export function NodeStatsCards({ total, connected, registered, locked }: NodeStatsCardsProps) {
  const items = [
    {
      key: 'total',
      label: 'Total',
      value: total,
      icon: Network,
      valueClass: 'text-[var(--ae-text-primary)]',
      iconClass: 'text-[var(--ae-text-muted)]',
    },
    {
      key: 'connected',
      label: 'Connected',
      value: connected,
      icon: Wifi,
      valueClass: connected > 0 ? 'text-[var(--ae-status-live)]' : 'text-[var(--ae-text-primary)]',
      iconClass: connected > 0 ? 'text-[var(--ae-status-live)]' : 'text-[var(--ae-text-muted)]',
    },
    {
      key: 'registered',
      label: 'Registered',
      value: registered,
      icon: ShieldCheck,
      valueClass: 'text-[var(--ae-text-primary)]',
      iconClass: 'text-[var(--ae-text-muted)]',
    },
    ...(locked > 0
      ? [
          {
            key: 'locked',
            label: 'Locked',
            value: locked,
            icon: ShieldAlert,
            valueClass: 'text-[var(--ae-status-fault)]',
            iconClass: 'text-[var(--ae-status-fault)]',
          },
        ]
      : []),
  ]

  return (
    <dl
      className={cn(
        'grid gap-px overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-border-subtle)]',
        items.length === 4 ? 'grid-cols-2 lg:grid-cols-4' : 'grid-cols-3',
      )}
    >
      {items.map((item) => {
        const Icon = item.icon
        return (
          <div
            key={item.key}
            className="flex items-center justify-between gap-2 bg-[var(--ae-bg-surface)] px-4 py-3"
          >
            <div>
              <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">{item.label}</dt>
              <dd className={cn('mt-0.5 font-mono text-[1.125rem] font-medium tabular-nums', item.valueClass)}>
                {item.value}
              </dd>
            </div>
            <Icon size={16} strokeWidth={1.5} className={cn('shrink-0', item.iconClass)} aria-hidden="true" />
          </div>
        )
      })}
    </dl>
  )
}
