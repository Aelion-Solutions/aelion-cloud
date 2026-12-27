'use client'

import * as React from 'react'
import Link from 'next/link'
import { Menu, Search, Settings, X } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Keycap } from '../primitives/keycap'
import { Sightline } from '../primitives/sightline'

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
  className?: string
}

/**
 * 52px translucent desktop flight-deck bezel + 56px mobile header bar.
 * - Recessed segmented domain switcher with hover-expanding Sightline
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
  className,
}: HorizonBarProps) {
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
              aria-label="Primary navigation"
              className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-[3px]"
            >
              {items.map((item) => (
                <Link
                  key={item.id}
                  href={item.href}
                  aria-current={item.active ? 'page' : undefined}
                  onClick={(event) => onNavigate?.(event, item.href)}
                  className={cn(
                    'ae-sightline-host relative inline-flex h-[30px] items-center justify-center rounded-[var(--ae-radius-sm)] px-2.5 text-[0.8125rem] font-medium whitespace-nowrap xl:px-3',
                    'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    item.active
                      ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                      : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                  )}
                >
                  <span>{item.label}</span>
                  {item.active ? (
                    <span className="pointer-events-none absolute inset-x-0 bottom-0 flex justify-center">
                      <Sightline orientation="horizontal" tone="accent" />
                    </span>
                  ) : null}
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
              aria-label="Search (Cmd+K)"
              className={cn(
                'inline-flex h-8 w-[76px] items-center justify-between gap-1.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] px-2 text-[0.8125rem] text-[var(--ae-text-placeholder)] xl:w-[144px] xl:px-2.5',
                'transition-[border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                'hover:border-[var(--ae-border-control-hover)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              <span className="inline-flex items-center gap-1.5 min-w-0">
                <Search size={14} strokeWidth={1.5} aria-hidden="true" className="shrink-0" />
                <span className="hidden truncate xl:inline">Search</span>
              </span>
              <Keycap>⌘K</Keycap>
            </button>
          ) : null}

          {vigilSlot}

          {adminHref ? (
            <Link
              href={adminHref}
              aria-label="Administration"
              aria-current={adminActive ? 'page' : undefined}
              onClick={(event) => onNavigate?.(event, adminHref)}
              title="Administration"
              className={cn(
                'ae-sightline-host relative inline-flex h-8 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] border',
                'transition-[background-color,color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                adminActive
                  ? 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)]'
                  : 'border-transparent text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              <Settings size={16} strokeWidth={1.5} aria-hidden="true" />
              {adminActive ? (
                <span className="pointer-events-none absolute inset-x-0 bottom-0 flex justify-center">
                  <Sightline orientation="horizontal" tone="accent" />
                </span>
              ) : null}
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
              aria-label="Open search"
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
