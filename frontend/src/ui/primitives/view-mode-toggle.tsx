'use client'

import * as React from 'react'
import { LayoutGrid, List } from 'lucide-react'
import { useMounted } from '@/hooks/use-mounted'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'

export type ViewMode = 'list' | 'cards'

export interface ViewModeToggleProps {
  value: ViewMode
  onChange: (mode: ViewMode) => void
  /** Optional localStorage key for post-mount persistence when controlled locally. */
  storageKey?: string
  /** Optional accessible label for the segmented group. */
  ariaLabel?: string
  /** Hide visible text labels on compact viewports while keeping full accessible names. */
  compactLabels?: boolean
  className?: string
}

function isViewMode(value: unknown): value is ViewMode {
  return value === 'list' || value === 'cards'
}

/**
 * Hydration-safe view mode preference persisted in localStorage after client mount.
 * Always renders `defaultMode` during SSR and the initial hydration pass so React
 * never emits hydration mismatches (#418).
 */
export function useViewMode(
  storageKey: string,
  defaultMode: ViewMode = 'cards',
): [ViewMode, (mode: ViewMode) => void] {
  const mounted = useMounted()
  const [storedMode, setStoredMode] = React.useState<ViewMode | null>(null)

  React.useEffect(() => {
    if (!mounted) return
    try {
      const saved = window.localStorage.getItem(storageKey)
      if (isViewMode(saved)) {
        setStoredMode(saved)
      }
    } catch {
      // Ignore storage access errors in private/restricted browsers
    }
  }, [mounted, storageKey])

  const setMode = React.useCallback(
    (next: ViewMode) => {
      setStoredMode(next)
      try {
        window.localStorage.setItem(storageKey, next)
      } catch {
        // Ignore storage write errors
      }
    },
    [storageKey],
  )

  return [mounted && storedMode ? storedMode : defaultMode, setMode]
}

/**
 * AWS-style segmented control switching between dense tabular List view and Cards view.
 */
export function ViewModeToggle({
  value,
  onChange,
  storageKey,
  ariaLabel,
  compactLabels = false,
  className,
}: ViewModeToggleProps) {
  const t = useT()
  const mounted = useMounted()
  const onChangeRef = React.useRef(onChange)

  React.useEffect(() => {
    onChangeRef.current = onChange
  }, [onChange])

  React.useEffect(() => {
    if (!mounted || !storageKey) return
    try {
      const saved = window.localStorage.getItem(storageKey)
      if (isViewMode(saved)) {
        onChangeRef.current(saved)
      }
    } catch {
      // Ignore storage access errors
    }
  }, [mounted, storageKey])

  const handleSelect = React.useCallback(
    (next: ViewMode) => {
      if (storageKey) {
        try {
          window.localStorage.setItem(storageKey, next)
        } catch {
          // Ignore storage write errors
        }
      }
      onChange(next)
    },
    [onChange, storageKey],
  )

  return (
    <div
      role="group"
      data-slot="view-mode-toggle"
      aria-label={ariaLabel ?? t('common.viewMode')}
      className={cn(
        'inline-flex shrink-0 items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-0.5',
        className,
      )}
    >
      <button
        type="button"
        aria-label={t('common.listView')}
        aria-pressed={value === 'list'}
        onClick={() => handleSelect('list')}
        className={cn(
          'ae-hit-target inline-flex h-7 items-center justify-center gap-1.5 rounded-[var(--ae-radius-sm)] px-2.5 text-[0.75rem] font-medium whitespace-nowrap',
          'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
          value === 'list'
            ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
            : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
        )}
      >
        <List size={14} strokeWidth={1.5} aria-hidden="true" />
        <span className={compactLabels ? 'hidden sm:inline' : undefined}>
          {t('common.viewList')}
        </span>
      </button>

      <button
        type="button"
        aria-label={t('common.gridView')}
        aria-pressed={value === 'cards'}
        onClick={() => handleSelect('cards')}
        className={cn(
          'ae-hit-target inline-flex h-7 items-center justify-center gap-1.5 rounded-[var(--ae-radius-sm)] px-2.5 text-[0.75rem] font-medium whitespace-nowrap',
          'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
          value === 'cards'
            ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
            : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
        )}
      >
        <LayoutGrid size={14} strokeWidth={1.5} aria-hidden="true" />
        <span className={compactLabels ? 'hidden sm:inline' : undefined}>
          {t('common.viewCards')}
        </span>
      </button>
    </div>
  )
}
