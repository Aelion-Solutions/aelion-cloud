'use client'

import * as React from 'react'
import { RefreshCw, type LucideIcon } from 'lucide-react'
import { getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import { ActionButton, VantageTooltip } from '@/ui'

const TRANSPORT_ERROR_PATTERN =
  /unsupported content type|unexpected content-type|failed to fetch|network error|load failed|econnrefused|connection refused|econnaborted|unexpected token <|is not valid json|cross-origin|^\[[a-z_]+\]/i

/**
 * Format an admin API/RPC error using `formatError` when a structured server message
 * or transport failure is present, falling back cleanly to the caller's operator label.
 */
export function formatAdminError(error: unknown, fallback: string): string {
  const apiMessage = getApiErrorMessage(error, '')
  if (apiMessage) {
    return formatError(apiMessage, fallback)
  }
  if (error instanceof Error && TRANSPORT_ERROR_PATTERN.test(error.message)) {
    return formatError(error, fallback)
  }
  return fallback
}

export interface AdminPanelProps extends React.HTMLAttributes<HTMLElement> {
  muted?: boolean
}

export function AdminPanel({ muted = false, className, children, ...props }: AdminPanelProps) {
  return (
    <section
      className={cn(
        'overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]',
        muted ? 'opacity-60' : undefined,
        className,
      )}
      {...props}
    >
      {children}
    </section>
  )
}

export interface AdminPanelHeaderProps {
  title: React.ReactNode
  description?: React.ReactNode
  icon?: LucideIcon
  badge?: React.ReactNode
  actions?: React.ReactNode
  className?: string
}

export function AdminPanelHeader({
  title,
  description,
  icon: Icon,
  badge,
  actions,
  className,
}: AdminPanelHeaderProps) {
  return (
    <div
      className={cn(
        'flex flex-wrap items-center justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-4 py-3',
        className,
      )}
    >
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          {Icon ? (
            <span className="inline-flex h-5 w-5 shrink-0 items-center justify-center text-[var(--ae-text-secondary)]">
              <Icon size={16} strokeWidth={1.5} aria-hidden="true" />
            </span>
          ) : null}
          <h3 className="text-[0.9375rem] font-medium leading-5 text-[var(--ae-text-primary)]">
            {title}
          </h3>
          {badge}
        </div>
        {description ? (
          <p className="mt-0.5 text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
            {description}
          </p>
        ) : null}
      </div>
      {actions ? (
        <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>
      ) : null}
    </div>
  )
}

export function AdminPanelBody({
  className,
  ...props
}: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('p-4', className)} {...props} />
}

export function AdminPanelFooter({
  className,
  ...props
}: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'flex flex-wrap items-center justify-end gap-2 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-4 py-3',
        className,
      )}
      {...props}
    />
  )
}

export type AdminMetricTone = 'neutral' | 'live' | 'warn' | 'fault' | 'active'

export interface AdminMetricItem {
  key: string
  label: string
  value: React.ReactNode
  icon?: LucideIcon
  tone?: AdminMetricTone
  hidden?: boolean
}

const METRIC_ICON_TONE: Record<AdminMetricTone, string> = {
  neutral: 'text-[var(--ae-text-secondary)]',
  live: 'text-[var(--ae-status-live)]',
  warn: 'text-[var(--ae-status-warn)]',
  fault: 'text-[var(--ae-status-fault)]',
  active: 'text-[var(--ae-status-active)]',
}

export function AdminMetricRow({
  items,
  className,
}: {
  items: readonly AdminMetricItem[]
  className?: string
}) {
  const visible = items.filter((item) => !item.hidden)
  return (
    <div
      className={cn(
        'grid gap-3 sm:grid-cols-2 lg:grid-cols-4',
        className,
      )}
    >
      {visible.map((item) => {
        const Icon = item.icon
        const tone = item.tone ?? 'neutral'
        return (
          <div
            key={item.key}
            className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-4 py-3"
          >
            <div className="min-w-0 space-y-0.5">
              <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">{item.label}</p>
              <div className="text-[1.25rem] font-medium leading-6 tabular-nums text-[var(--ae-text-primary)]">
                {item.value}
              </div>
            </div>
            {Icon ? (
              <span
                className={cn(
                  'inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]',
                  METRIC_ICON_TONE[tone],
                )}
              >
                <Icon size={16} strokeWidth={1.5} aria-hidden="true" />
              </span>
            ) : null}
          </div>
        )
      })}
    </div>
  )
}

const MIN_SPIN_MS = 650

export function AdminRefreshButton({
  onRefresh,
  isRefreshing = false,
  iconOnly = false,
  label,
  className,
}: {
  onRefresh: () => void | Promise<unknown>
  isRefreshing?: boolean
  iconOnly?: boolean
  label?: string
  className?: string
}) {
  const t = useT()
  const resolvedLabel = label ?? t('common.refresh')
  const [localSpinning, setLocalSpinning] = React.useState(false)
  const timerRef = React.useRef<ReturnType<typeof setTimeout> | null>(null)
  const spinning = isRefreshing || localSpinning

  React.useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current)
    }
  }, [])

  const handleClick = async () => {
    if (spinning) return
    const startedAt = Date.now()
    setLocalSpinning(true)
    try {
      await onRefresh()
    } finally {
      const remaining = Math.max(0, MIN_SPIN_MS - (Date.now() - startedAt))
      if (remaining === 0) {
        setLocalSpinning(false)
      } else {
        timerRef.current = setTimeout(() => setLocalSpinning(false), remaining)
      }
    }
  }

  const button = (
    <ActionButton
      type="button"
      variant="outline"
      size={iconOnly ? 'icon' : 'sm'}
      aria-label={iconOnly ? resolvedLabel : undefined}
      aria-busy={spinning || undefined}
      disabled={spinning}
      className={cn(iconOnly ? 'h-8 w-8' : undefined, className)}
      onClick={() => void handleClick()}
    >
      <RefreshCw
        size={15}
        strokeWidth={1.5}
        aria-hidden="true"
        className={cn(spinning ? 'animate-spin' : undefined)}
      />
      {!iconOnly ? <span>{resolvedLabel}</span> : null}
    </ActionButton>
  )

  if (!iconOnly) return button

  return <VantageTooltip content={resolvedLabel}>{button}</VantageTooltip>
}
