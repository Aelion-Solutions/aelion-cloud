'use client'

import * as React from 'react'
import Link from 'next/link'
import { ChevronLeft, ChevronRight, type LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Sightline, type SightlineTone } from '../primitives/sightline'

export type ContextRailItemStatus = 'live' | 'warn' | 'fault' | 'active' | 'muted'

export interface ContextRailItem {
  id: string
  label: string
  href?: string
  onClick?: () => void
  active?: boolean
  meta?: string
  mono?: boolean
  icon?: LucideIcon
  status?: ContextRailItemStatus
  /** Concise non-color degraded word rendered on degraded rows ONLY (e.g. `Fault` / `Drain`). */
  degradedLabel?: string
}

export interface ContextRailSection {
  id: string
  title?: string
  items: readonly ContextRailItem[]
}

export interface ContextRailProps {
  title?: string
  sections: readonly ContextRailSection[]
  collapsed?: boolean
  defaultCollapsed?: boolean
  onCollapsedChange?: (collapsed: boolean) => void
  onNavigate?: (event: React.MouseEvent<HTMLAnchorElement>, href: string) => void
  headerSlot?: React.ReactNode
  contentSlot?: React.ReactNode
  footer?: React.ReactNode
  className?: string
}

const DEFAULT_DEGRADED_WORD: Partial<Record<ContextRailItemStatus, string>> = {
  fault: 'Fault',
  warn: 'Drain',
}

const DEGRADED_COLOR: Partial<Record<ContextRailItemStatus, string>> = {
  fault: 'text-[var(--ae-status-fault)]',
  warn: 'text-[var(--ae-status-warn)]',
}

/**
 * 224px recessed collapsible context rail for deep routes (`/servers/[id]`, `/admin`, `/docs`).
 * - Desktop collapse button >= 28px
 * - Inset left 2px status-line bars (NO redundant green/status dots!)
 * - Concise non-color degraded word (`Fault` / `Drain`) on degraded states ONLY so status is never color-only
 */
export function ContextRail({
  title,
  sections,
  collapsed: controlledCollapsed,
  defaultCollapsed = false,
  onCollapsedChange,
  onNavigate,
  headerSlot,
  contentSlot,
  footer,
  className,
}: ContextRailProps) {
  const [internalCollapsed, setInternalCollapsed] = React.useState(defaultCollapsed)
  const isCollapsed = controlledCollapsed ?? internalCollapsed

  const toggleCollapsed = () => {
    const next = !isCollapsed
    if (controlledCollapsed === undefined) {
      setInternalCollapsed(next)
    }
    onCollapsedChange?.(next)
  }

  return (
    <aside
      aria-label={title ?? 'Context navigation'}
      data-slot="context-rail"
      data-collapsed={isCollapsed ? 'true' : 'false'}
      className={cn(
        'flex shrink-0 flex-col border-r border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]',
        'transition-[width] duration-[var(--ae-duration-base)] ease-[var(--ae-ease)]',
        isCollapsed ? 'w-12' : 'w-[224px]',
        className,
      )}
    >
      <div className="flex h-11 shrink-0 items-center justify-between gap-2 border-b border-[var(--ae-border-subtle)] px-2.5">
        {!isCollapsed && title ? (
          <span className="truncate pl-1 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
            {title}
          </span>
        ) : (
          <span />
        )}
        <button
          type="button"
          onClick={toggleCollapsed}
          aria-label={isCollapsed ? 'Expand context rail' : 'Collapse context rail'}
          aria-expanded={!isCollapsed}
          className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
        >
          {isCollapsed ? (
            <ChevronRight size={15} strokeWidth={1.5} aria-hidden="true" />
          ) : (
            <ChevronLeft size={15} strokeWidth={1.5} aria-hidden="true" />
          )}
        </button>
      </div>

      {headerSlot && !isCollapsed ? (
        <div className="shrink-0 border-b border-[var(--ae-border-subtle)] p-2">{headerSlot}</div>
      ) : null}

      {contentSlot && !isCollapsed ? (
        <div className="min-h-0 flex-1 overflow-y-auto px-2 py-3">{contentSlot}</div>
      ) : (
        <nav
          aria-label={title ?? 'Context navigation'}
          className="min-h-0 flex-1 space-y-4 overflow-y-auto px-2 py-3"
        >
          {sections.map((section) => {
          if (section.items.length === 0) return null
          return (
            <div key={section.id} className="space-y-0.5">
              {!isCollapsed && section.title ? (
                <p className="px-2 pb-1 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  {section.title}
                </p>
              ) : null}

              {section.items.map((item) => {
                const Icon = item.icon
                const hasStatus = item.status !== undefined
                const degradedWord =
                  item.degradedLabel ?? (item.status ? DEFAULT_DEGRADED_WORD[item.status] : undefined)

                const rowClass = cn(
                  'ae-status-row relative flex h-8 w-full items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] border text-[0.8125rem]',
                  'transition-[background-color,color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  isCollapsed
                    ? 'justify-center px-0'
                    : hasStatus
                      ? 'pl-5 pr-2'
                      : item.active
                        ? 'pl-5 pr-2.5'
                        : 'px-2.5',
                  item.active
                    ? 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                    : 'border-transparent text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-hover)] hover:text-[var(--ae-text-primary)]',
                )

                const content = (
                  <>
                    {hasStatus ? (
                      <Sightline
                        orientation="status-line"
                        tone={item.status as SightlineTone}
                      />
                    ) : item.active && !isCollapsed ? (
                      <Sightline orientation="status-line" tone="accent" />
                    ) : null}

                    {isCollapsed ? (
                      Icon ? (
                        <Icon size={16} strokeWidth={1.5} aria-hidden="true" />
                      ) : (
                        <span className="font-mono text-[0.75rem] font-medium">
                          {item.label.slice(0, 2)}
                        </span>
                      )
                    ) : (
                      <>
                        <span className="flex min-w-0 items-center gap-2">
                          {Icon ? <Icon size={15} strokeWidth={1.5} aria-hidden="true" className="shrink-0" /> : null}
                          <span
                            className={cn(
                              'truncate',
                              item.mono ? 'font-mono text-[0.75rem]' : undefined,
                            )}
                          >
                            {item.label}
                          </span>
                        </span>

                        <span className="flex shrink-0 items-center gap-1.5">
                          {degradedWord ? (
                            <span
                              className={cn(
                                'font-mono text-[0.75rem] font-medium',
                                (item.status && DEGRADED_COLOR[item.status]) ??
                                  'text-[var(--ae-text-secondary)]',
                              )}
                            >
                              {degradedWord}
                            </span>
                          ) : item.meta ? (
                            <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                              {item.meta}
                            </span>
                          ) : null}
                        </span>
                      </>
                    )}
                  </>
                )

                if (item.href) {
                  return (
                    <Link
                      key={item.id}
                      href={item.href}
                      title={isCollapsed ? item.label : undefined}
                      aria-label={isCollapsed ? item.label : undefined}
                      aria-current={item.active ? 'page' : undefined}
                      data-active={item.active ? 'true' : undefined}
                      onClick={(event) => onNavigate?.(event, item.href!)}
                      className={rowClass}
                    >
                      {content}
                    </Link>
                  )
                }

                return (
                  <button
                    key={item.id}
                    type="button"
                    title={isCollapsed ? item.label : undefined}
                    aria-label={isCollapsed ? item.label : undefined}
                    data-active={item.active ? 'true' : undefined}
                    onClick={item.onClick}
                    className={rowClass}
                  >
                    {content}
                  </button>
                )
              })}
            </div>
          )
        })}
        </nav>
      )}

      {footer && !isCollapsed ? (
        <div className="shrink-0 border-t border-[var(--ae-border-subtle)] p-2.5">{footer}</div>
      ) : null}
    </aside>
  )
}
