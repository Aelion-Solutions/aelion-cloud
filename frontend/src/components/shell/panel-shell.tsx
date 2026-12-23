'use client'

import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { AlertTriangle, Info } from 'lucide-react'

export function PanelShell({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div className={cn('ae-panel', className)}>
      {children}
    </div>
  )
}

export function PanelToolbar({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        'flex flex-wrap items-center justify-between gap-2 border-b border-border/60 px-3 py-2',
        className,
      )}
    >
      {children}
    </div>
  )
}

export function PanelBody({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return <div className={cn('px-4 py-3', className)}>{children}</div>
}

export function PanelSectionTitle({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div className={cn('border-b border-border/60 pb-1.5', className)}>
      <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
        {children}
      </h3>
    </div>
  )
}

export function PanelFooter({
  children,
  className,
}: {
  children: ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        'flex flex-wrap items-center justify-between gap-3 border-t border-border/60 px-4 py-3',
        className,
      )}
    >
      {children}
    </div>
  )
}

export function PanelNotice({
  variant = 'info',
  children,
  className,
}: {
  variant?: 'warning' | 'info'
  children: ReactNode
  className?: string
}) {
  const Icon = variant === 'warning' ? AlertTriangle : Info
  return (
    <div
      className={cn(
        'flex items-start gap-2 rounded-md border px-3 py-2 text-xs leading-relaxed',
        variant === 'warning'
          ? 'border-warning/35 bg-warning/10 text-warning'
          : 'border-border/70 bg-muted/40 text-muted-foreground',
        className,
      )}
    >
      <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0" />
      <div className="min-w-0">{children}</div>
    </div>
  )
}

export function PanelEmpty({
  icon: Icon,
  title,
  description,
  action,
  className,
}: {
  icon?: React.ComponentType<{ className?: string }>
  title: string
  description?: string
  action?: ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        'flex flex-col items-center justify-center gap-1.5 py-5 text-center text-muted-foreground',
        className,
      )}
    >
      {Icon ? <Icon className="mb-1 h-6 w-6 opacity-70" /> : null}
      <p className="text-sm font-medium text-foreground">{title}</p>
      {description ? <p className="max-w-sm text-xs">{description}</p> : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </div>
  )
}
