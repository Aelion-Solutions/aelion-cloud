'use client'

import * as React from 'react'
import { Moon, Sun, Monitor } from 'lucide-react'
import { useTheme } from 'next-themes'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { ActionButton } from '@/ui'
import { useMounted } from '@/hooks'
import { cn } from '@/lib/utils'

export interface ThemeToggleProps {
  variant?: 'dropdown' | 'segmented'
  className?: string
}

const THEME_OPTIONS = [
  { id: 'light', label: 'Light', icon: Sun },
  { id: 'dark', label: 'Dark', icon: Moon },
  { id: 'system', label: 'System', icon: Monitor },
] as const

export function ThemeToggle({ variant = 'dropdown', className }: ThemeToggleProps = {}) {
  const { theme, setTheme } = useTheme()
  const mounted = useMounted()

  if (variant === 'segmented') {
    const activeTheme = mounted ? (theme ?? 'system') : 'system'
    return (
      <div
        role="group"
        aria-label="Appearance theme"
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
                'flex h-7 flex-1 items-center justify-center gap-1.5 rounded-[var(--ae-radius-xs)] px-2 text-[0.75rem] font-medium',
                'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                active
                  ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                  : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              <Icon size={13} strokeWidth={1.5} aria-hidden="true" />
              <span>{opt.label}</span>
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
        <span className="sr-only">Toggle theme</span>
      </ActionButton>
    )
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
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
          <span className="sr-only">Toggle theme</span>
        </ActionButton>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onClick={() => setTheme('light')}>
          <Sun size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
          Light
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => setTheme('dark')}>
          <Moon size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
          Dark
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => setTheme('system')}>
          <Monitor size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
          System
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
