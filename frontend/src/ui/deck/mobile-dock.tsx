'use client'

import * as React from 'react'
import Link from 'next/link'
import type { LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Sightline } from '../primitives/sightline'

export interface MobileDockItem {
  id: string
  label: string
  href: string
  icon: LucideIcon
  active?: boolean
}

export interface MobileDockProps {
  items: readonly MobileDockItem[]
  onNavigate?: (event: React.MouseEvent<HTMLAnchorElement>, href: string) => void
  className?: string
}

/**
 * 60px + safe-area bottom navigation dock for mobile viewports (<1024px).
 * Holds strictly up to 4 pure primary navigation tabs (Overview, Servers, Players, Nodes) —
 * ZERO "More" overflow action tab per Apple HIG tab-bars guidance.
 */
export function MobileDock({ items, onNavigate, className }: MobileDockProps) {
  const dockItems = items.slice(0, 4)
  if (dockItems.length === 0) return null

  return (
    <nav
      aria-label="Mobile navigation"
      data-slot="mobile-dock"
      className={cn(
        'ae-chrome-surface fixed inset-x-0 bottom-0 z-30 border-t border-[var(--ae-border-subtle)] pb-[env(safe-area-inset-bottom)] lg:hidden',
        className,
      )}
    >
      <div
        className="grid h-[60px] items-center"
        style={{ gridTemplateColumns: `repeat(${dockItems.length}, minmax(0, 1fr))` }}
      >
        {dockItems.map((item) => {
          const Icon = item.icon
          return (
            <Link
              key={item.id}
              href={item.href}
              aria-current={item.active ? 'page' : undefined}
              onClick={(event) => onNavigate?.(event, item.href)}
              className={cn(
                'ae-hit-target ae-sightline-host relative flex h-full flex-col items-center justify-center gap-1 px-2 text-[0.75rem] font-medium',
                'transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                item.active
                  ? 'text-[var(--ae-text-primary)]'
                  : 'text-[var(--ae-text-muted)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              {item.active ? (
                <span className="pointer-events-none absolute inset-x-0 top-0 flex justify-center">
                  <Sightline orientation="horizontal" tone="accent" />
                </span>
              ) : null}
              <Icon size={18} strokeWidth={1.5} aria-hidden="true" />
              <span className="truncate">{item.label}</span>
            </Link>
          )
        })}
      </div>
    </nav>
  )
}
