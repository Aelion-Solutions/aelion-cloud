'use client'

import Link from 'next/link'
import { type ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { CopyButton } from '@/components/overview/copy-button'

interface DetailGridProps {
  children: ReactNode
  className?: string
  compact?: boolean
}

export function DetailGrid({ children, className, compact }: DetailGridProps) {
  return (
    <div
      className={cn(
        'grid',
        compact
          ? 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-x-4 gap-y-2'
          : 'grid-cols-2 gap-4',
        className,
      )}
    >
      {children}
    </div>
  )
}

interface DetailItemProps {
  label: string
  value: ReactNode
  mono?: boolean
  copyable?: string
  href?: string
  className?: string
  compact?: boolean
}

export function DetailItem({ label, value, mono, copyable, href, className, compact }: DetailItemProps) {
  const valueContent = href ? (
    <Link
      href={href}
      className={cn(
        'font-medium text-primary hover:underline',
        mono && 'font-mono',
        compact ? 'text-sm' : undefined,
      )}
    >
      {value}
    </Link>
  ) : (
    <span className={cn('font-medium', mono && 'font-mono text-sm', compact && 'text-sm')}>{value}</span>
  )

  return (
    <div className={cn(compact ? 'space-y-0.5' : 'space-y-1', className)}>
      <p className={cn('text-muted-foreground', compact ? 'text-xs' : 'text-sm')}>{label}</p>
      <div className="flex items-center gap-1 min-w-0">
        {valueContent}
        {copyable ? <CopyButton value={copyable} label={`Copy ${label}`} /> : null}
      </div>
    </div>
  )
}
