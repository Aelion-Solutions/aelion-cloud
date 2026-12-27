'use client'

import * as React from 'react'
import Link from 'next/link'
import { X, type LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface MobileNavSheetItem {
  id: string
  label: string
  href?: string
  icon?: LucideIcon
  active?: boolean
  onClick?: () => void
  tone?: 'default' | 'fault'
}

export interface MobileNavSheetSection {
  id: string
  title?: string
  items: readonly MobileNavSheetItem[]
}

export interface MobileNavSheetProps {
  id?: string
  open: boolean
  onClose: () => void
  title?: React.ReactNode
  sections: readonly MobileNavSheetSection[]
  onNavigate?: (event: React.MouseEvent<HTMLAnchorElement>, href: string) => void
  footer?: React.ReactNode
  secondaryNavLabel?: string
  closeOverlayLabel?: string
  closeMenuLabel?: string
}

/**
 * Slide-over secondary navigation drawer triggered from the 44x44px menu button
 * in the 56px mobile header. Houses Groups, Templates, Users, Administration, Docs,
 * Jobs, Account, and Theme controls.
 */
export function MobileNavSheet({
  id = 'ae-mobile-nav-sheet',
  open,
  onClose,
  title = 'Navigation',
  sections,
  onNavigate,
  footer,
  secondaryNavLabel = 'Secondary navigation',
  closeOverlayLabel = 'Close navigation menu',
  closeMenuLabel = 'Close menu',
}: MobileNavSheetProps) {
  const dialogRef = React.useRef<HTMLDivElement>(null)
  const previouslyFocusedRef = React.useRef<HTMLElement | null>(null)

  React.useEffect(() => {
    if (!open) return

    previouslyFocusedRef.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    const focusTimer = requestAnimationFrame(() => {
      const dialog = dialogRef.current
      if (!dialog) return
      const firstFocusable = dialog.querySelector<HTMLElement>(
        'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      )
      ;(firstFocusable ?? dialog).focus()
    })

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onClose()
        return
      }
      if (event.key === 'Tab' && dialogRef.current) {
        const focusables = Array.from(
          dialogRef.current.querySelectorAll<HTMLElement>(
            'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
          ),
        )
        if (focusables.length === 0) return
        const first = focusables[0]
        const last = focusables[focusables.length - 1]
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault()
          last.focus()
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault()
          first.focus()
        }
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      cancelAnimationFrame(focusTimer)
      document.removeEventListener('keydown', handleKeyDown)
      document.body.style.overflow = previousOverflow
      previouslyFocusedRef.current?.focus()
    }
  }, [open, onClose])

  if (!open) return null

  return (
    <div data-slot="mobile-nav-sheet" className="fixed inset-0 z-40 lg:hidden">
      <button
        type="button"
        tabIndex={-1}
        aria-label={closeOverlayLabel}
        onClick={onClose}
        className="fixed inset-0 border-0 bg-black/50 p-0 cursor-default"
      />

      <div
        ref={dialogRef}
        id={id}
        role="dialog"
        aria-modal="true"
        aria-label={secondaryNavLabel}
        tabIndex={-1}
        className="fixed inset-y-0 left-0 z-50 flex w-[280px] max-w-[85vw] flex-col border-r border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-xl outline-none"
      >
        <div className="flex h-14 shrink-0 items-center justify-between border-b border-[var(--ae-border-subtle)] px-4">
          <div className="min-w-0 truncate text-[0.9375rem] font-medium">{title}</div>
          <button
            type="button"
            aria-label={closeMenuLabel}
            onClick={onClose}
            className="ae-hit-target inline-flex h-11 w-11 items-center justify-center rounded-[var(--ae-radius-sm)] text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
          >
            <X size={18} strokeWidth={1.5} aria-hidden="true" />
          </button>
        </div>

        <nav className="min-h-0 flex-1 space-y-4 overflow-y-auto px-3 py-4">
          {sections.map((section) => {
            if (section.items.length === 0) return null
            return (
              <div key={section.id} className="space-y-1">
                {section.title ? (
                  <p className="px-2.5 pb-1 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                    {section.title}
                  </p>
                ) : null}
                {section.items.map((item) => {
                  const Icon = item.icon
                  const itemClass = cn(
                    'ae-hit-target flex min-h-11 w-full items-center gap-2.5 rounded-[var(--ae-radius-sm)] px-2.5 text-[0.9375rem] font-medium',
                    'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    item.tone === 'fault'
                      ? 'text-[var(--ae-status-fault)] hover:bg-[var(--ae-status-fault-soft)]'
                      : item.active
                        ? 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]'
                        : 'text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
                  )

                  if (item.href) {
                    return (
                      <Link
                        key={item.id}
                        href={item.href}
                        aria-current={item.active ? 'page' : undefined}
                        onClick={(event) => {
                          onNavigate?.(event, item.href!)
                          if (!event.defaultPrevented) {
                            onClose()
                          }
                        }}
                        className={itemClass}
                      >
                        {Icon ? <Icon size={16} strokeWidth={1.5} aria-hidden="true" /> : null}
                        <span className="truncate">{item.label}</span>
                      </Link>
                    )
                  }

                  return (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => {
                        item.onClick?.()
                        onClose()
                      }}
                      className={itemClass}
                    >
                      {Icon ? <Icon size={16} strokeWidth={1.5} aria-hidden="true" /> : null}
                      <span className="truncate">{item.label}</span>
                    </button>
                  )
                })}
              </div>
            )
          })}
        </nav>

        {footer ? (
          <div className="shrink-0 border-t border-[var(--ae-border-subtle)] p-3">{footer}</div>
        ) : null}
      </div>
    </div>
  )
}
