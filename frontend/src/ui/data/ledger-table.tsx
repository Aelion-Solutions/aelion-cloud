'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'
import { Sightline, type SightlineTone } from '../primitives/sightline'

export type LedgerRowStatus = 'live' | 'warn' | 'fault' | 'active' | 'muted'

export interface LedgerColumn<T> {
  id: string
  header: string
  align?: 'left' | 'right'
  numeric?: boolean
  className?: string
  render: (row: T) => React.ReactNode
}

export interface LedgerTableProps<T> {
  rows: readonly T[]
  columns: readonly LedgerColumn<T>[]
  getRowKey: (row: T) => string
  getRowStatus?: (row: T) => LedgerRowStatus | undefined
  /** Concise non-color degraded word rendered on degraded rows (e.g. `Fault` / `Drain`). */
  getRowDegradedLabel?: (row: T) => string | undefined
  selectedRowKey?: string | null
  onRowClick?: (row: T) => void
  renderMobileCard?: (row: T) => React.ReactNode
  emptyState?: React.ReactNode
  caption?: string
  className?: string
}

const DEGRADED_DEFAULT_LABEL: Partial<Record<LedgerRowStatus, string>> = {
  fault: 'Fault',
  warn: 'Drain',
}

const DEGRADED_TEXT_CLASS: Partial<Record<LedgerRowStatus, string>> = {
  fault: 'text-[var(--ae-status-fault)]',
  warn: 'text-[var(--ae-status-warn)]',
}

function isInteractiveRowChild(target: EventTarget | null, row: HTMLElement): boolean {
  if (!(target instanceof HTMLElement)) return false
  const interactive = target.closest('a, button, input, select, textarea, [role="button"], [role="menuitem"]')
  return Boolean(interactive && interactive !== row)
}

/**
 * Operational ledger table:
 * - Sentence-case column headers
 * - Inset left 2px status-colored vertical indicator line (NO redundant status dots!)
 * - Concise non-color degraded text word (`Fault` / `Drain`) on degraded rows only
 * - Crisp tabular numerics and responsive mobile card fallback
 */
export function LedgerTable<T>({
  rows,
  columns,
  getRowKey,
  getRowStatus,
  getRowDegradedLabel,
  selectedRowKey,
  onRowClick,
  renderMobileCard,
  emptyState,
  caption,
  className,
}: LedgerTableProps<T>) {
  if (rows.length === 0) {
    return (
      <div data-slot="ledger-table-empty" className={className}>
        {emptyState ?? (
          <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-5 py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
            No records available
          </div>
        )}
      </div>
    )
  }

  return (
    <div
      data-slot="ledger-table"
      className={cn(
        'overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]',
        className,
      )}
    >
      {/* Desktop / tablet table */}
      <div className="hidden overflow-x-auto md:block">
        <table className="w-full border-collapse text-left">
          {caption ? <caption className="sr-only">{caption}</caption> : null}
          <thead>
            <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
              {columns.map((col, colIdx) => (
                <th
                  key={col.id}
                  scope="col"
                  className={cn(
                    'py-2.5 text-[0.75rem] font-medium leading-4 text-[var(--ae-text-muted)] whitespace-nowrap',
                    colIdx === 0 ? 'pl-6 pr-3' : 'px-3',
                    colIdx === columns.length - 1 ? 'pr-4' : undefined,
                    col.align === 'right' ? 'text-right' : 'text-left',
                    col.className,
                  )}
                >
                  {col.header}
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--ae-border-subtle)]">
            {rows.map((row) => {
              const key = getRowKey(row)
              const status = getRowStatus?.(row)
              const isSelected = selectedRowKey === key
              const degradedLabel =
                getRowDegradedLabel?.(row) ?? (status ? DEGRADED_DEFAULT_LABEL[status] : undefined)

              return (
                <tr
                  key={key}
                  data-active={isSelected ? 'true' : undefined}
                  tabIndex={onRowClick ? 0 : undefined}
                  onClick={
                    onRowClick
                      ? (event) => {
                          if (isInteractiveRowChild(event.target, event.currentTarget)) return
                          onRowClick(row)
                        }
                      : undefined
                  }
                  onKeyDown={
                    onRowClick
                      ? (event) => {
                          if (event.key !== 'Enter' && event.key !== ' ') return
                          if (isInteractiveRowChild(event.target, event.currentTarget)) return
                          event.preventDefault()
                          onRowClick(row)
                        }
                      : undefined
                  }
                  className={cn(
                    'ae-status-row transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    onRowClick
                      ? 'cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-[var(--ae-accent)]'
                      : undefined,
                    isSelected
                      ? 'bg-[var(--ae-bg-elevated)]'
                      : 'hover:bg-[var(--ae-bg-hover)]',
                  )}
                >
                  {columns.map((col, colIdx) => (
                    <td
                      key={col.id}
                      className={cn(
                        'py-2.5 text-[0.8125rem] leading-5 text-[var(--ae-text-primary)] align-middle',
                        colIdx === 0 ? 'relative pl-6 pr-3' : 'px-3',
                        colIdx === columns.length - 1 ? 'pr-4' : undefined,
                        col.align === 'right' ? 'text-right' : 'text-left',
                        col.numeric ? 'tabular-nums' : undefined,
                        col.className,
                      )}
                    >
                      {colIdx === 0 && status ? (
                        <Sightline
                          orientation="status-line"
                          tone={status as SightlineTone}
                        />
                      ) : null}

                      {colIdx === 0 && degradedLabel ? (
                        <span className="inline-flex items-center gap-2">
                          <span>{col.render(row)}</span>
                          <span
                            className={cn(
                              'text-[0.75rem] font-medium',
                              (status && DEGRADED_TEXT_CLASS[status]) ??
                                'text-[var(--ae-text-secondary)]',
                            )}
                          >
                            {degradedLabel}
                          </span>
                        </span>
                      ) : (
                        col.render(row)
                      )}
                    </td>
                  ))}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>

      {/* Mobile responsive card fallback */}
      <div className="divide-y divide-[var(--ae-border-subtle)] md:hidden">
        {rows.map((row) => {
          const key = getRowKey(row)
          const status = getRowStatus?.(row)
          const isSelected = selectedRowKey === key
          const degradedLabel =
            getRowDegradedLabel?.(row) ?? (status ? DEGRADED_DEFAULT_LABEL[status] : undefined)

          if (renderMobileCard) {
            return (
              <div
                key={key}
                data-active={isSelected ? 'true' : undefined}
                className={cn(
                  'ae-status-row relative py-3 pl-6 pr-4',
                  isSelected ? 'bg-[var(--ae-bg-elevated)]' : undefined,
                )}
              >
                {status ? (
                  <Sightline orientation="status-line" tone={status as SightlineTone} />
                ) : null}
                {onRowClick ? (
                  <button
                    type="button"
                    aria-label="Select row"
                    onClick={() => onRowClick(row)}
                    className="absolute inset-0 z-0 cursor-pointer rounded-none border-0 bg-transparent p-0"
                  />
                ) : null}
                <div
                  className={cn(
                    onRowClick
                      ? 'relative z-10 pointer-events-none [&_a]:pointer-events-auto [&_button]:pointer-events-auto [&_input]:pointer-events-auto'
                      : undefined,
                  )}
                >
                  {renderMobileCard(row)}
                </div>
              </div>
            )
          }

          return (
            <div
              key={key}
              data-active={isSelected ? 'true' : undefined}
              className={cn(
                'ae-status-row relative space-y-2 py-3 pl-6 pr-4',
                isSelected ? 'bg-[var(--ae-bg-elevated)]' : undefined,
              )}
            >
              {status ? (
                <Sightline orientation="status-line" tone={status as SightlineTone} />
              ) : null}
              <div className="flex items-center justify-between gap-2">
                {onRowClick ? (
                  <button
                    type="button"
                    onClick={() => onRowClick(row)}
                    className="cursor-pointer border-0 bg-transparent p-0 text-left font-medium text-[var(--ae-text-primary)] after:absolute after:inset-0 after:content-['']"
                  >
                    {columns[0]?.render(row)}
                  </button>
                ) : (
                  <div className="font-medium text-[var(--ae-text-primary)]">
                    {columns[0]?.render(row)}
                  </div>
                )}
                {degradedLabel ? (
                  <span
                    className={cn(
                      'font-mono text-[0.75rem] font-medium',
                      (status && DEGRADED_TEXT_CLASS[status]) ??
                        'text-[var(--ae-text-secondary)]',
                    )}
                  >
                    {degradedLabel}
                  </span>
                ) : null}
              </div>
              <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 text-[0.8125rem] [&_a]:relative [&_a]:z-10 [&_button]:relative [&_button]:z-10 [&_input]:relative [&_input]:z-10">
                {columns.slice(1).map((col) => (
                  <div key={col.id} className="min-w-0">
                    <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">{col.header}</dt>
                    <dd
                      className={cn(
                        'truncate text-[var(--ae-text-primary)]',
                        col.numeric ? 'tabular-nums' : undefined,
                      )}
                    >
                      {col.render(row)}
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
          )
        })}
      </div>
    </div>
  )
}
