'use client'

import * as React from 'react'
import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
import { Moon, Sun, Monitor, Check } from 'lucide-react'
import { useTheme } from 'next-themes'
import { ActionButton } from '@/ui'
import { useMounted } from '@/hooks'
import { useT, type MessageKey } from '@/lib/i18n'
import { cn } from '@/lib/utils'

export interface ThemeToggleProps {
  variant?: 'dropdown' | 'segmented'
  className?: string
}

const THEME_OPTIONS: ReadonlyArray<{ id: 'light' | 'dark' | 'system'; labelKey: MessageKey; icon: typeof Sun }> = [
  { id: 'light', labelKey: 'nav.theme.light', icon: Sun },
  { id: 'dark', labelKey: 'nav.theme.dark', icon: Moon },
  { id: 'system', labelKey: 'nav.theme.system', icon: Monitor },
] as const

export function ThemeToggle({ variant = 'dropdown', className }: ThemeToggleProps = {}) {
  const { theme, setTheme } = useTheme()
  const mounted = useMounted()
  const t = useT()
  const activeTheme = mounted ? (theme ?? 'system') : 'system'

  if (variant === 'segmented') {
    return (
      <div
        role="group"
        aria-label={t('nav.theme.groupLabel')}
        data-slot="theme-toggle-segmented"
        className={cn(
          'inline-flex w-full items-center gap-0.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-0.5',
          className,
        )}
      >
        {THEME_OPTIONS.map((opt) => {
          const Icon = opt.icon
          const active = activeTheme === opt.id
          return (
            <button
              key={opt.id}
              type="button"
              aria-pressed={active}
              onClick={() => setTheme(opt.id)}
              className={cn(
                'flex h-7 flex-1 items-center justify-center gap-1.5 rounded-[var(--ae-radius-xs)] px-2 text-[0.75rem] font-medium whitespace-nowrap',
                'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                active
                  ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                  : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              <Icon size={13} strokeWidth={1.5} aria-hidden="true" className="shrink-0" />
              <span className="truncate">{t(opt.labelKey)}</span>
            </button>
          )
        })}
      </div>
    )
  }

  if (!mounted) {
    return (
      <ActionButton variant="ghost" size="icon" disabled className={className}>
        <Sun size={16} strokeWidth={1.5} aria-hidden="true" />
        <span className="sr-only">{t('nav.theme.toggleLabel')}</span>
      </ActionButton>
    )
  }

  return (
    <DropdownMenuPrimitive.Root>
      <DropdownMenuPrimitive.Trigger asChild>
        <ActionButton variant="ghost" size="icon" className={cn('relative', className)}>
          <Sun
            size={16}
            strokeWidth={1.5}
            aria-hidden="true"
            className="rotate-0 scale-100 transition-[transform,opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] dark:-rotate-90 dark:scale-0"
          />
          <Moon
            size={16}
            strokeWidth={1.5}
            aria-hidden="true"
            className="absolute rotate-90 scale-0 transition-[transform,opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] dark:rotate-0 dark:scale-100"
          />
          <span className="sr-only">{t('nav.theme.toggleLabel')}</span>
        </ActionButton>
      </DropdownMenuPrimitive.Trigger>
      <DropdownMenuPrimitive.Portal>
        <DropdownMenuPrimitive.Content
          align="end"
          sideOffset={6}
          className="z-50 min-w-[140px] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-md"
        >
          {THEME_OPTIONS.map((opt) => {
            const Icon = opt.icon
            const active = activeTheme === opt.id
            return (
              <DropdownMenuPrimitive.Item
                key={opt.id}
                onSelect={() => setTheme(opt.id)}
                className={cn(
                  'flex cursor-pointer items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] font-medium outline-none',
                  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  'focus:bg-[var(--ae-bg-elevated)] hover:bg-[var(--ae-bg-elevated)]',
                )}
              >
                <span className="inline-flex items-center gap-2">
                  <Icon
                    size={15}
                    strokeWidth={1.5}
                    className="text-[var(--ae-text-secondary)]"
                    aria-hidden="true"
                  />
                  <span>{t(opt.labelKey)}</span>
                </span>
                {active ? (
                  <Check
                    size={14}
                    strokeWidth={1.5}
                    className="text-[var(--ae-accent)]"
                    aria-hidden="true"
                  />
                ) : null}
              </DropdownMenuPrimitive.Item>
            )
          })}
        </DropdownMenuPrimitive.Content>
      </DropdownMenuPrimitive.Portal>
    </DropdownMenuPrimitive.Root>
  )
}
