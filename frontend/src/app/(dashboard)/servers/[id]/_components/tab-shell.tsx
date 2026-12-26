'use client'

import type { ReactNode } from 'react'
import type { LucideIcon } from 'lucide-react'
import { EmptyView, InlineNotice } from '@/ui'
import { cn } from '@/lib/utils'

/**
 * Vantage server-detail panel container primitives.
 * Zero legacy `@/components/shell` imports.
 */
export function TabShell({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div
      data-slot="tab-shell"
      className={cn(
        'overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]',
        className,
      )}
    >
      {children}
    </div>
  )
}

export function TabToolbar({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div
      data-slot="tab-toolbar"
      className={cn(
        'flex flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-4 py-2.5',
        className,
      )}
    >
      {children}
    </div>
  )
}

export function TabBody({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div data-slot="tab-body" className={cn('p-4', className)}>
      {children}
    </div>
  )
}

export function TabSectionTitle({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <h3
      className={cn(
        'text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-secondary)]',
        className,
      )}
    >
      {children}
    </h3>
  )
}

export function TabFooter({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div
      data-slot="tab-footer"
      className={cn(
        'flex flex-wrap items-center justify-between gap-2 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-4 py-2.5',
        className,
      )}
    >
      {children}
    </div>
  )
}

export function TabNotice({
  variant = 'info',
  children,
  className,
}: {
  variant?: 'info' | 'warning' | 'error'
  children: ReactNode
  className?: string
}) {
  const tone = variant === 'error' ? 'fault' : variant === 'warning' ? 'warn' : 'active'
  return <InlineNotice tone={tone} title={children} className={className} />
}

export function TabEmpty({
  icon,
  title,
  description,
  action,
  className,
}: {
  icon?: LucideIcon
  title: string
  description?: string
  action?: ReactNode
  className?: string
}) {
  return (
    <EmptyView
      icon={icon}
      title={title}
      description={description}
      action={action}
      className={cn('border-0 bg-transparent py-8', className)}
    />
  )
}
