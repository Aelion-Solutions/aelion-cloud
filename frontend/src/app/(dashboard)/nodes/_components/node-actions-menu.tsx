'use client'

import Link from 'next/link'
import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import {
  Ban,
  Boxes,
  Cpu,
  Droplets,
  ExternalLink,
  Key,
  MoreHorizontal,
  Pencil,
  Settings2,
  Trash2,
  Undo2,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { ActionButton } from '@/ui'
import type { NodeData } from './node-card'

export interface NodeActionsMenuProps {
  node: NodeData
  canUpdate: boolean
  canDelete: boolean
  onInventory: () => void
  onEdit: () => void
  onDelete: () => void
  onAuth: () => void
  onRemoteConfig: () => void
  onResources: () => void
  onCordon?: () => void
  onDrain?: () => void
  onUndrain?: () => void
  compact?: boolean
}

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none ' +
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const DANGER_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-status-fault)] outline-none ' +
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'data-[highlighted]:bg-[var(--ae-status-fault-soft)] data-[highlighted]:text-[var(--ae-status-fault-soft-fg)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

export function NodeActionsMenu({
  node,
  canUpdate,
  canDelete,
  onInventory,
  onEdit,
  onDelete,
  onAuth,
  onRemoteConfig,
  onResources,
  onCordon,
  onDrain,
  onUndrain,
  compact = false,
}: NodeActionsMenuProps) {
  const displayStatus = node.liveStatus || (node.isConnected ? 'online' : 'offline')
  const isDrainingOrMaintenance = Boolean(node.isDraining || displayStatus === 'maintenance')

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <ActionButton
          variant="ghost"
          size="icon"
          aria-label={`Actions for ${node.name}`}
          className={cn('shrink-0', compact ? 'h-7 w-7' : 'h-8 w-8')}
        >
          <MoreHorizontal size={16} strokeWidth={1.5} aria-hidden="true" />
        </ActionButton>
      </DropdownMenu.Trigger>

      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="end"
          sideOffset={4}
          className="z-50 w-48 overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-md"
        >
          <DropdownMenu.Item asChild className={MENU_ITEM_CLASS}>
            <Link href={`/nodes/${node.id}`}>
              <ExternalLink size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
              View details
            </Link>
          </DropdownMenu.Item>
          <DropdownMenu.Item onSelect={onInventory} className={MENU_ITEM_CLASS}>
            <Boxes size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            View inventory
          </DropdownMenu.Item>
          <DropdownMenu.Item onSelect={onResources} disabled={!canUpdate} className={MENU_ITEM_CLASS}>
            <Cpu size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            Resource limits
          </DropdownMenu.Item>
          {onCordon ? (
            <DropdownMenu.Item onSelect={onCordon} disabled={!canUpdate} className={MENU_ITEM_CLASS}>
              <Ban size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
              Cordon node
            </DropdownMenu.Item>
          ) : null}
          {onDrain ? (
            <DropdownMenu.Item onSelect={onDrain} disabled={!canUpdate} className={MENU_ITEM_CLASS}>
              <Droplets size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
              Drain (evacuate)
            </DropdownMenu.Item>
          ) : null}
          {onUndrain && isDrainingOrMaintenance ? (
            <DropdownMenu.Item onSelect={onUndrain} disabled={!canUpdate} className={MENU_ITEM_CLASS}>
              <Undo2 size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
              Undrain node
            </DropdownMenu.Item>
          ) : null}

          <DropdownMenu.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />

          <DropdownMenu.Item onSelect={onRemoteConfig} disabled={!canUpdate} className={MENU_ITEM_CLASS}>
            <Settings2 size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            Remote config
          </DropdownMenu.Item>
          <DropdownMenu.Item onSelect={onAuth} disabled={!canUpdate} className={MENU_ITEM_CLASS}>
            <Key size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            Authentication
          </DropdownMenu.Item>
          <DropdownMenu.Item onSelect={onEdit} disabled={!canUpdate} className={MENU_ITEM_CLASS}>
            <Pencil size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            Edit node
          </DropdownMenu.Item>

          <DropdownMenu.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />

          <DropdownMenu.Item onSelect={onDelete} disabled={!canDelete} className={DANGER_ITEM_CLASS}>
            <Trash2 size={14} strokeWidth={1.5} className="shrink-0" aria-hidden="true" />
            Delete node
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
