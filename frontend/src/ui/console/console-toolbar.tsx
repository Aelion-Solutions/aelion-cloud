'use client'

import * as React from 'react'
import { Check, Megaphone, MoreHorizontal, Search } from 'lucide-react'
import { cn } from '@/lib/utils'
import { ActionButton } from '../primitives/action-button'
import { Divider } from '../primitives/divider'
import { SwitchControl } from '../primitives/switch-control'

export type ConsoleLevelFilter = 'all' | 'warn' | 'error'

export interface ConsoleToolbarProps {
  levelFilter: ConsoleLevelFilter
  onLevelFilterChange: (level: ConsoleLevelFilter) => void
  searchQuery: string
  onSearchQueryChange: (query: string) => void
  showTimestamps: boolean
  onShowTimestampsChange: (value: boolean) => void
  wrapLines: boolean
  onWrapLinesChange: (value: boolean) => void
  autoScroll: boolean
  onAutoScrollChange: (value: boolean) => void
  onBroadcast?: () => void
  darkConsole?: boolean
  onDarkConsoleChange?: (value: boolean) => void
  extraActions?: React.ReactNode
  className?: string
}

const LEVEL_OPTIONS: ReadonlyArray<{ id: ConsoleLevelFilter; label: string }> = [
  { id: 'all', label: 'All' },
  { id: 'warn', label: 'Warn' },
  { id: 'error', label: 'Error' },
]

function ToggleChip({
  pressed,
  label,
  onClick,
}: {
  pressed: boolean
  label: string
  onClick: () => void
}) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      className={cn(
        'ae-hit-target inline-flex h-7 items-center gap-1 rounded-[var(--ae-radius-sm)] border px-2 text-[0.75rem] font-medium whitespace-nowrap',
        'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
        pressed
          ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]'
          : 'border-[var(--ae-border-subtle)] bg-transparent text-[var(--ae-text-secondary)] hover:border-[var(--ae-border-control)] hover:text-[var(--ae-text-primary)]',
      )}
    >
      {pressed ? <Check size={12} strokeWidth={1.75} aria-hidden="true" /> : null}
      <span>{label}</span>
    </button>
  )
}

/**
 * Single 36px Console Instrument toolbar: level filters, log search, subtle vertical divider,
 * Broadcast secondary action, consistently bordered view toggles, optional Dark console switch,
 * and mobile overflow menu.
 */
export function ConsoleToolbar({
  levelFilter,
  onLevelFilterChange,
  searchQuery,
  onSearchQueryChange,
  showTimestamps,
  onShowTimestampsChange,
  wrapLines,
  onWrapLinesChange,
  autoScroll,
  onAutoScrollChange,
  onBroadcast,
  darkConsole,
  onDarkConsoleChange,
  extraActions,
  className,
}: ConsoleToolbarProps) {
  const [overflowOpen, setOverflowOpen] = React.useState(false)
  const overflowContainerRef = React.useRef<HTMLDivElement>(null)

  React.useEffect(() => {
    if (!overflowOpen) return
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOverflowOpen(false)
      }
    }
    const handlePointerDown = (event: PointerEvent) => {
      const container = overflowContainerRef.current
      if (container && event.target instanceof Node && !container.contains(event.target)) {
        setOverflowOpen(false)
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    document.addEventListener('pointerdown', handlePointerDown)
    return () => {
      document.removeEventListener('keydown', handleKeyDown)
      document.removeEventListener('pointerdown', handlePointerDown)
    }
  }, [overflowOpen])

  return (
    <div
      data-slot="console-toolbar"
      className={cn(
        'relative flex min-h-9 flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-1.5',
        className,
      )}
    >
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <div
          role="group"
          aria-label="Filter log level"
          className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-0.5"
        >
          {LEVEL_OPTIONS.map((option) => {
            const active = levelFilter === option.id
            return (
              <button
                key={option.id}
                type="button"
                aria-pressed={active}
                onClick={() => onLevelFilterChange(option.id)}
                className={cn(
                  'h-6 rounded-[var(--ae-radius-xs)] px-2 text-[0.75rem] font-medium transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  active
                    ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {option.label}
              </button>
            )
          })}
        </div>

        <div className="relative flex min-w-[140px] max-w-[240px] flex-1 items-center">
          <Search
            size={14}
            strokeWidth={1.5}
            aria-hidden="true"
            className="pointer-events-none absolute left-2 text-[var(--ae-text-muted)]"
          />
          <input
            type="search"
            value={searchQuery}
            onChange={(event) => onSearchQueryChange(event.target.value)}
            placeholder="Filter logs"
            aria-label="Filter logs"
            className="h-7 w-full rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] pl-7 pr-2 text-[0.75rem] text-[var(--ae-text-primary)] placeholder:text-[var(--ae-text-placeholder)]"
          />
        </div>
      </div>

      <div className="flex items-center gap-2">
        {onBroadcast ? (
          <>
            <Divider orientation="vertical" className="hidden h-4 md:block" />
            <ActionButton
              variant="secondary"
              size="sm"
              leadingIcon={<Megaphone size={14} strokeWidth={1.5} />}
              onClick={onBroadcast}
            >
              Broadcast
            </ActionButton>
          </>
        ) : null}

        <Divider orientation="vertical" className="hidden h-4 md:block" />

        <div className="hidden items-center gap-1.5 md:flex">
          <ToggleChip
            pressed={showTimestamps}
            label="Timestamps"
            onClick={() => onShowTimestampsChange(!showTimestamps)}
          />
          <ToggleChip
            pressed={wrapLines}
            label="Wrap"
            onClick={() => onWrapLinesChange(!wrapLines)}
          />
          <ToggleChip
            pressed={autoScroll}
            label="Auto-scroll"
            onClick={() => onAutoScrollChange(!autoScroll)}
          />
        </div>

        {onDarkConsoleChange !== undefined ? (
          <div className="hidden items-center gap-2 border-l border-[var(--ae-border-subtle)] pl-2 lg:flex">
            <SwitchControl
              aria-label="Dark console"
              checked={Boolean(darkConsole)}
              onCheckedChange={onDarkConsoleChange}
            />
            <span className="text-[0.75rem] text-[var(--ae-text-secondary)]">Dark console</span>
          </div>
        ) : null}

        {extraActions}

        <div ref={overflowContainerRef} className="relative md:hidden">
          <ActionButton
            variant="secondary"
            size="sm"
            aria-label="Console view options"
            aria-expanded={overflowOpen}
            aria-haspopup="dialog"
            onClick={() => setOverflowOpen((prev) => !prev)}
          >
            <MoreHorizontal size={16} strokeWidth={1.5} aria-hidden="true" />
          </ActionButton>

          {overflowOpen ? (
            <div
              role="dialog"
              aria-label="Console display options"
              className="absolute right-0 top-full z-30 mt-1.5 flex w-48 flex-col gap-1.5 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-2 shadow-lg"
            >
              <ToggleChip
                pressed={showTimestamps}
                label="Timestamps"
                onClick={() => onShowTimestampsChange(!showTimestamps)}
              />
              <ToggleChip
                pressed={wrapLines}
                label="Wrap"
                onClick={() => onWrapLinesChange(!wrapLines)}
              />
              <ToggleChip
                pressed={autoScroll}
                label="Auto-scroll"
                onClick={() => onAutoScrollChange(!autoScroll)}
              />
              {onDarkConsoleChange !== undefined ? (
                <div className="flex items-center justify-between border-t border-[var(--ae-border-subtle)] pt-1.5 text-[0.75rem] text-[var(--ae-text-secondary)]">
                  <span>Dark console</span>
                  <SwitchControl
                    aria-label="Dark console"
                    checked={Boolean(darkConsole)}
                    onCheckedChange={onDarkConsoleChange}
                  />
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      </div>
    </div>
  )
}
