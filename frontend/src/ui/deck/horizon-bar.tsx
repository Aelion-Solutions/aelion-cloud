'use client'

import * as React from 'react'
import Link from 'next/link'
import { Menu, Search, Settings, X } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Keycap } from '../primitives/keycap'

export interface HorizonNavItem {
  id: string
  label: string
  href: string
  active?: boolean
}

export interface HorizonBarProps {
  brand: React.ReactNode
  mobileBrand?: React.ReactNode
  items: readonly HorizonNavItem[]
  onNavigate?: (event: React.MouseEvent<HTMLAnchorElement>, href: string) => void
  onOpenCommand?: () => void
  vigilSlot?: React.ReactNode
  adminHref?: string | null
  adminActive?: boolean
  jobsSlot?: React.ReactNode
  accountSlot?: React.ReactNode
  mobileMenuOpen?: boolean
  onMobileMenuToggle?: () => void
  mobileMenuControlsId?: string
  mobileMenuLabel?: string
  mobileActionsSlot?: React.ReactNode
  primaryNavLabel?: string
  searchLabel?: string
  searchAriaLabel?: string
  openSearchLabel?: string
  adminLabel?: string
  className?: string
}

const useIsomorphicLayoutEffect =
  typeof window !== 'undefined' ? React.useLayoutEffect : React.useEffect

/**
 * 52px translucent desktop flight-deck bezel + 56px mobile header bar.
 * - Recessed segmented domain switcher with GPU-composited sliding active pill
 * - Compact [⌕ ⌘K] trigger keeping desktop min width <= 860px (zero overflow at 1024px)
 * - 44x44px hit targets on mobile (<1024px)
 */
export function HorizonBar({
  brand,
  mobileBrand,
  items,
  onNavigate,
  onOpenCommand,
  vigilSlot,
  adminHref,
  adminActive = false,
  jobsSlot,
  accountSlot,
  mobileMenuOpen = false,
  onMobileMenuToggle,
  mobileMenuControlsId = 'ae-mobile-nav-sheet',
  mobileMenuLabel = 'Toggle navigation menu',
  mobileActionsSlot,
  primaryNavLabel = 'Primary navigation',
  searchLabel = 'Search',
  searchAriaLabel = 'Search (Cmd+K)',
  openSearchLabel = 'Open search',
  adminLabel = 'Administration',
  className,
}: HorizonBarProps) {
  const navRef = React.useRef<HTMLElement>(null)
  const pillRef = React.useRef<HTMLSpanElement>(null)
  const itemRefs = React.useRef<Map<string, HTMLAnchorElement>>(new Map())
  const hasMeasuredRef = React.useRef(false)
  const lastMetricsRef = React.useRef<{ left: number; width: number } | null>(null)

  const activeId = items.find((item) => item.active)?.id ?? null

  const syncPill = React.useCallback(
    (animate: boolean) => {
      const navEl = navRef.current
      const pillEl = pillRef.current
      if (!navEl || !pillEl) return

      const activeEl = activeId ? itemRefs.current.get(activeId) : null
      if (!activeEl || activeEl.offsetWidth <= 0) {
        pillEl.dataset.ready = 'false'
        pillEl.dataset.animate = 'false'
        navEl.dataset.pillReady = 'false'
        lastMetricsRef.current = null
        if (!activeId) {
          hasMeasuredRef.current = false
        }
        return
      }

      const nextLeft = activeEl.offsetLeft
      const nextWidth = activeEl.offsetWidth
      const prev = lastMetricsRef.current

      // Skip no-op resize/font-load passes so an in-flight glide transition is never cancelled.
      if (
        !animate
        && prev !== null
        && prev.left === nextLeft
        && prev.width === nextWidth
        && pillEl.dataset.ready === 'true'
      ) {
        return
      }

      const shouldAnimate = animate && hasMeasuredRef.current
      pillEl.dataset.animate = shouldAnimate ? 'true' : 'false'
      pillEl.style.width = `${nextWidth}px`
      pillEl.style.transform = `translate3d(${nextLeft}px, 0, 0)`
      pillEl.dataset.ready = 'true'
      navEl.dataset.pillReady = 'true'
      hasMeasuredRef.current = true
      lastMetricsRef.current = { left: nextLeft, width: nextWidth }
    },
    [activeId],
  )

  const syncPillRef = React.useRef(syncPill)
  useIsomorphicLayoutEffect(() => {
    syncPillRef.current = syncPill
    syncPill(true)
  }, [syncPill, items, activeId])

  useIsomorphicLayoutEffect(() => {
    const navEl = navRef.current
    if (!navEl) return

    let observer: ResizeObserver | undefined
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(() => {
        syncPillRef.current(false)
      })
      observer.observe(navEl)
    }

    let cancelled = false
    const fontSet = typeof document !== 'undefined' ? document.fonts : undefined
    if (fontSet && typeof fontSet.ready?.then === 'function') {
      void fontSet.ready.then(() => {
        if (!cancelled) {
          syncPillRef.current(false)
        }
      })
    }

    return () => {
      cancelled = true
      observer?.disconnect()
    }
  }, [])

  return (
    <header
      data-slot="horizon-bar"
      className={cn(
        'ae-chrome-surface sticky top-0 z-30 border-b border-[var(--ae-border-subtle)]',
        className,
      )}
    >
      {/* Desktop Horizon Bar (52px, >=1024px) */}
      <div className="mx-auto hidden h-[52px] w-full max-w-[1440px] items-center justify-between gap-3 px-4 lg:flex xl:px-6">
        <div className="flex min-w-0 items-center gap-3 xl:gap-4">
          <div className="shrink-0">{brand}</div>

          {items.length > 0 ? (
            <nav
              ref={navRef}
              aria-label={primaryNavLabel}
              data-pill-ready="false"
              className="group/nav relative inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-[3px]"
            >
              <span
                ref={pillRef}
                data-slot="horizon-pill"
                data-ready="false"
                data-animate="false"
                aria-hidden="true"
                className="ae-horizon-pill border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] dark:bg-[var(--ae-bg-elevated)]"
              />
              {items.map((item) => (
                <Link
                  key={item.id}
                  ref={(node) => {
                    if (node) {
                      itemRefs.current.set(item.id, node)
                    } else {
                      itemRefs.current.delete(item.id)
                    }
                  }}
                  href={item.href}
                  aria-current={item.active ? 'page' : undefined}
                  onClick={(event) => onNavigate?.(event, item.href)}
                  className={cn(
                    'relative z-10 inline-flex h-[30px] items-center justify-center rounded-[var(--ae-radius-sm)] border border-transparent px-2.5 text-[0.8125rem] font-medium whitespace-nowrap xl:px-3',
                    'transition-[background-color,color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    item.active
                      ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs dark:bg-[var(--ae-bg-elevated)] group-data-[pill-ready=true]/nav:border-transparent group-data-[pill-ready=true]/nav:bg-transparent group-data-[pill-ready=true]/nav:shadow-none dark:group-data-[pill-ready=true]/nav:bg-transparent'
                      : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                  )}
                >
                  <span>{item.label}</span>
                </Link>
              ))}
            </nav>
          ) : null}
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {onOpenCommand ? (
            <button
              type="button"
              onClick={onOpenCommand}
              aria-label={searchAriaLabel}
              className={cn(
                'inline-flex h-8 w-[76px] items-center justify-between gap-1.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] px-2 text-[0.8125rem] text-[var(--ae-text-placeholder)] xl:w-[144px] xl:px-2.5',
                'transition-[border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                'hover:border-[var(--ae-border-control-hover)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              <span className="inline-flex items-center gap-1.5 min-w-0">
                <Search size={14} strokeWidth={1.5} aria-hidden="true" className="shrink-0" />
                <span className="hidden truncate xl:inline">{searchLabel}</span>
              </span>
              <Keycap>⌘K</Keycap>
            </button>
          ) : null}

          {vigilSlot}

          {adminHref ? (
            <Link
              href={adminHref}
              aria-label={adminLabel}
              aria-current={adminActive ? 'page' : undefined}
              onClick={(event) => onNavigate?.(event, adminHref)}
              title={adminLabel}
              className={cn(
                'relative inline-flex h-8 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] border',
                'transition-[background-color,color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                adminActive
                  ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs dark:bg-[var(--ae-bg-elevated)]'
                  : 'border-transparent text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              <Settings size={16} strokeWidth={1.5} aria-hidden="true" />
            </Link>
          ) : null}

          {jobsSlot}
          {accountSlot}
        </div>
      </div>

      {/* Mobile Top Bar (56px, <1024px) */}
      <div className="flex h-14 items-center justify-between gap-2 px-3 lg:hidden">
        <div className="flex min-w-0 items-center gap-2">
          {onMobileMenuToggle ? (
            <button
              type="button"
              aria-label={mobileMenuLabel}
              aria-expanded={mobileMenuOpen}
              aria-controls={mobileMenuControlsId}
              onClick={onMobileMenuToggle}
              className="ae-hit-target inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)]"
            >
              {mobileMenuOpen ? (
                <X size={18} strokeWidth={1.5} aria-hidden="true" />
              ) : (
                <Menu size={18} strokeWidth={1.5} aria-hidden="true" />
              )}
            </button>
          ) : null}

          <div className="min-w-0 truncate">{mobileBrand ?? brand}</div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {onOpenCommand ? (
            <button
              type="button"
              onClick={onOpenCommand}
              aria-label={openSearchLabel}
              className="ae-hit-target inline-flex h-11 w-11 items-center justify-center rounded-[var(--ae-radius-sm)] text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
            >
              <Search size={18} strokeWidth={1.5} aria-hidden="true" />
            </button>
          ) : null}
          {mobileActionsSlot}
        </div>
      </div>
    </header>
  )
}
