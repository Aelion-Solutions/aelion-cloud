'use client'

import { MetricStrip } from '@/components/shell'
import type { MetricStripItem } from '@/components/shell'
import { Network, Wifi, ShieldCheck, ShieldAlert } from 'lucide-react'

interface NodeStatsCardsProps {
  total: number
  connected: number
  registered: number
  locked: number
}

export function NodeStatsCards({ total, connected, registered, locked }: NodeStatsCardsProps) {
  const items: MetricStripItem[] = [
    { key: 'total', label: 'Total', value: total, icon: Network, tone: 'default' },
    { key: 'connected', label: 'Connected', value: connected, icon: Wifi, tone: 'success' },
    { key: 'registered', label: 'Registered', value: registered, icon: ShieldCheck, tone: 'primary' },
    {
      key: 'locked',
      label: 'Locked',
      value: locked,
      icon: ShieldAlert,
      tone: 'destructive',
      hidden: locked === 0,
    },
  ]

  return <MetricStrip items={items} />
}
