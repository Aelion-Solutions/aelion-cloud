'use client'

import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { Command as CommandPrimitive } from 'cmdk'
import { Search } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Keycap } from '../primitives/keycap'
import { PlayerHead } from '../primitives/player-head'

export interface CommandDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  title?: string
  description?: string
  shouldFilter?: boolean
  children: React.ReactNode
  className?: string
}

/**
 * Vantage Command Palette dialog (`⌘K`) built on Radix Dialog + cmdk with 16px overlay framing.
 */
export function CommandDialog({
  open,
  onOpenChange,
  title = 'Command Palette',
  description = 'Search pages, servers, players, nodes, groups, templates, or actions',
  shouldFilter = true,
  children,
  className,
}: CommandDialogProps) {
  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay
          data-slot="command-dialog-overlay"
          className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]"
        />
        <DialogPrimitive.Content
          data-slot="command-dialog"
          className={cn(
            'fixed left-1/2 top-[18%] z-50 w-[calc(100vw-2rem)] max-w-xl -translate-x-1/2 overflow-hidden',
            'rounded-[var(--ae-radius-lg)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-2xl',
            className,
          )}
        >
          <DialogPrimitive.Title className="sr-only">{title}</DialogPrimitive.Title>
          <DialogPrimitive.Description className="sr-only">{description}</DialogPrimitive.Description>
          <CommandPrimitive
            shouldFilter={shouldFilter}
            className="flex h-full w-full flex-col overflow-hidden bg-transparent text-[var(--ae-text-primary)]"
          >
            {children}
          </CommandPrimitive>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}

export function CommandInput({
  className,
  placeholder = 'Search',
  ...props
}: React.ComponentProps<typeof CommandPrimitive.Input>) {
  return (
    <div
      data-slot="command-input-wrapper"
      className="flex h-12 items-center gap-2.5 border-b border-[var(--ae-border-subtle)] px-4"
    >
      <Search size={16} strokeWidth={1.5} aria-hidden="true" className="shrink-0 text-[var(--ae-text-muted)]" />
      <CommandPrimitive.Input
        data-slot="command-input"
        placeholder={placeholder}
        className={cn(
          'flex h-11 w-full border-0 bg-transparent text-[0.875rem] text-[var(--ae-text-primary)] outline-none ring-0 focus:outline-none focus:ring-0 focus-visible:outline-none focus-visible:ring-0 placeholder:text-[var(--ae-text-placeholder)] disabled:cursor-not-allowed disabled:opacity-50',
          className,
        )}
        {...props}
      />
      <Keycap>Esc</Keycap>
    </div>
  )
}

export function CommandList({
  className,
  ...props
}: React.ComponentProps<typeof CommandPrimitive.List>) {
  return (
    <CommandPrimitive.List
      data-slot="command-list"
      className={cn('max-h-[360px] overflow-y-auto overflow-x-hidden p-2', className)}
      {...props}
    />
  )
}

export function CommandEmpty({
  className,
  ...props
}: React.ComponentProps<typeof CommandPrimitive.Empty>) {
  return (
    <CommandPrimitive.Empty
      data-slot="command-empty"
      className={cn('py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]', className)}
      {...props}
    />
  )
}

export function CommandGroup({
  className,
  ...props
}: React.ComponentProps<typeof CommandPrimitive.Group>) {
  return (
    <CommandPrimitive.Group
      data-slot="command-group"
      className={cn(
        'overflow-hidden py-1 text-[var(--ae-text-primary)] [&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-[0.75rem] [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-[var(--ae-text-muted)]',
        className,
      )}
      {...props}
    />
  )
}

export function CommandSeparator({
  className,
  ...props
}: React.ComponentProps<typeof CommandPrimitive.Separator>) {
  return (
    <CommandPrimitive.Separator
      data-slot="command-separator"
      className={cn('my-1.5 h-px bg-[var(--ae-border-subtle)]', className)}
      {...props}
    />
  )
}

export function CommandItem({
  className,
  ...props
}: React.ComponentProps<typeof CommandPrimitive.Item>) {
  return (
    <CommandPrimitive.Item
      data-slot="command-item"
      className={cn(
        'relative flex cursor-pointer select-none items-center gap-2.5 rounded-[var(--ae-radius-sm)] px-2.5 py-2 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none',
        'data-[selected=true]:bg-[var(--ae-bg-elevated)] data-[disabled=true]:pointer-events-none data-[disabled=true]:opacity-45',
        className,
      )}
      {...props}
    />
  )
}

export interface CommandPlayerItemProps {
  uuid: string
  username: string
  subtitle?: string
  value: string
  onSelect: () => void
  className?: string
}

/**
 * Command palette result item rendering a crisp 20px pixelated PlayerHead voxel avatar.
 */
export function CommandPlayerItem({
  uuid,
  username,
  subtitle,
  value,
  onSelect,
  className,
}: CommandPlayerItemProps) {
  return (
    <CommandItem value={value} onSelect={onSelect} className={className}>
      <PlayerHead uuid={uuid} username={username} size="sm" />
      <span className="truncate font-medium">{username}</span>
      {subtitle ? (
        <span className="ml-auto truncate font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
          {subtitle}
        </span>
      ) : null}
    </CommandItem>
  )
}

export function CommandShortcut({
  className,
  children,
  ...props
}: React.HTMLAttributes<HTMLElement>) {
  return (
    <Keycap className={cn('ml-auto', className)} {...props}>
      {children}
    </Keycap>
  )
}
