import * as React from 'react'
import { cn } from '@/lib/utils'

export type SplitDetailRatio = '8/4' | '7/5' | 'sidebar'

export interface SplitDetailProps extends React.HTMLAttributes<HTMLDivElement> {
  ratio?: SplitDetailRatio
  primary: React.ReactNode
  secondary: React.ReactNode
}

const RATIO_CLASS: Record<SplitDetailRatio, string> = {
  '8/4': 'lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]',
  '7/5': 'lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]',
  sidebar: 'lg:grid-cols-[260px_minmax(0,1fr)]',
}

/**
 * Asymmetric split layout container (8/4 telemetry + ledger, 7/5, or master-detail sidebar).
 */
export function SplitDetail({
  ratio = '8/4',
  primary,
  secondary,
  className,
  ...props
}: SplitDetailProps) {
  return (
    <div
      data-slot="split-detail"
      data-ratio={ratio}
      className={cn('grid grid-cols-1 gap-4', RATIO_CLASS[ratio], className)}
      {...props}
    >
      <div className="min-w-0">{primary}</div>
      <div className="min-w-0">{secondary}</div>
    </div>
  )
}
