'use client'

import Link from 'next/link'
import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
import type { Server as CloudServer, ServerGroup as CloudGroup } from '@aelion/shared'
import {
  ServerStatus,
  ServerManagementType,
  formatServerStatusLabel,
  isProvisioningServerStatus,
} from '@aelion/shared'
import {
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  type NormalizedServer,
} from '@/lib/server-normalize'
import { formatMemoryMiB } from '@/lib/format-memory'
import { ActionButton, CheckboxControl, StatusMark, Tag, type LedgerColumn } from '@/ui'
import { cn } from '@/lib/utils'
import { Play, Square, RotateCcw, MoreVertical, Lock, Crown } from 'lucide-react'
import { getServerStatusVisual } from './server-status-helpers'

const DROPDOWN_CONTENT_CLASS =
  'z-50 min-w-[10.5rem] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-md'

const DROPDOWN_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] outline-none ' +
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

interface ServerRowActionsProps {
  server: NormalizedServer<CloudServer>
  onAction: (serverId: string, action: string) => void
  onEdit: () => void
  onDelete: () => void
  canExecute?: boolean
  canUpdate?: boolean
  canDelete?: boolean
}

function ServerRowActions({
  server,
  onAction,
  onEdit,
  onDelete,
  canExecute = true,
  canUpdate = true,
  canDelete = true,
}: ServerRowActionsProps) {
  const isGroupManaged = server.managementType === ServerManagementType.GROUP
  const provisioning = isProvisioningServerStatus(server.status, server.statusRaw)
  const displayStatus = getServerDisplayStatus(server)

  return (
    <div className="inline-flex items-center justify-end gap-1">
      {!provisioning && (
        <>
          <Link
            href={`/servers/${server.id}?tab=console`}
            className="ae-row-action px-2 py-1 text-[0.75rem]"
          >
            Console
          </Link>
          <Link
            href={`/servers/${server.id}?tab=metrics`}
            className="ae-row-action hidden px-2 py-1 text-[0.75rem] xl:inline-flex"
          >
            Inspect
          </Link>
        </>
      )}

      {canExecute && !provisioning && isGroupManaged ? (
        <>
          {displayStatus === ServerStatus.RUNNING && (
            <ActionButton
              size="sm"
              variant="ghost"
              className="h-7 w-7 p-0"
              onClick={() => onAction(server.id, 'restart')}
              title="Restart server"
              aria-label="Restart server"
            >
              <RotateCcw size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          )}
          {(displayStatus === ServerStatus.CRASHED || displayStatus === ServerStatus.ERROR) && (
            <ActionButton
              size="sm"
              variant="ghost"
              className="h-7 w-7 p-0"
              onClick={() => onAction(server.id, 'start')}
              title="Start server"
              aria-label="Start server"
            >
              <Play size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          )}
        </>
      ) : canExecute && !provisioning ? (
        <>
          {(displayStatus === ServerStatus.STOPPED ||
            displayStatus === ServerStatus.CRASHED ||
            displayStatus === ServerStatus.ERROR) && (
            <ActionButton
              size="sm"
              variant="ghost"
              className="h-7 w-7 p-0"
              onClick={() => onAction(server.id, 'start')}
              title="Start server"
              aria-label="Start server"
            >
              <Play size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          )}
          {displayStatus === ServerStatus.RUNNING && (
            <>
              <ActionButton
                size="sm"
                variant="ghost"
                className="h-7 w-7 p-0"
                onClick={() => onAction(server.id, 'stop')}
                title="Stop server"
                aria-label="Stop server"
              >
                <Square size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
              <ActionButton
                size="sm"
                variant="ghost"
                className="h-7 w-7 p-0"
                onClick={() => onAction(server.id, 'restart')}
                title="Restart server"
                aria-label="Restart server"
              >
                <RotateCcw size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            </>
          )}
        </>
      ) : null}

      <DropdownMenuPrimitive.Root>
        <DropdownMenuPrimitive.Trigger asChild>
          <ActionButton
            variant="ghost"
            size="sm"
            className="h-7 w-7 p-0"
            aria-label={`Actions for ${server.name}`}
          >
            <MoreVertical size={14} strokeWidth={1.5} aria-hidden="true" />
          </ActionButton>
        </DropdownMenuPrimitive.Trigger>
        <DropdownMenuPrimitive.Portal>
          <DropdownMenuPrimitive.Content align="end" sideOffset={4} className={DROPDOWN_CONTENT_CLASS}>
            {provisioning ? (
              <DropdownMenuPrimitive.Item
                disabled
                className={cn(DROPDOWN_ITEM_CLASS, 'text-[var(--ae-text-muted)]')}
              >
                Deploying
              </DropdownMenuPrimitive.Item>
            ) : (
              <DropdownMenuPrimitive.Item asChild className={DROPDOWN_ITEM_CLASS}>
                <Link href={`/servers/${server.id}?tab=metrics`}>Inspect</Link>
              </DropdownMenuPrimitive.Item>
            )}
            {!isGroupManaged && canUpdate && (
              <DropdownMenuPrimitive.Item className={DROPDOWN_ITEM_CLASS} onSelect={onEdit}>
                Edit
              </DropdownMenuPrimitive.Item>
            )}
            {!isGroupManaged && canDelete && (
              <DropdownMenuPrimitive.Item
                className={cn(DROPDOWN_ITEM_CLASS, 'text-[var(--ae-status-fault)]')}
                onSelect={onDelete}
              >
                Delete
              </DropdownMenuPrimitive.Item>
            )}
            {isGroupManaged && (
              <DropdownMenuPrimitive.Item
                disabled
                className={cn(DROPDOWN_ITEM_CLASS, 'text-[var(--ae-text-muted)]')}
              >
                <Lock size={13} strokeWidth={1.5} aria-hidden="true" />
                Managed by Group
              </DropdownMenuPrimitive.Item>
            )}
          </DropdownMenuPrimitive.Content>
        </DropdownMenuPrimitive.Portal>
      </DropdownMenuPrimitive.Root>
    </div>
  )
}

interface BuildServerColumnsOptions {
  selectedIds: ReadonlySet<string>
  onToggleSelected: (serverId: string, selected: boolean) => void
  onAction: (serverId: string, action: string) => void
  onEdit: (server: NormalizedServer<CloudServer>) => void
  onDelete: (server: NormalizedServer<CloudServer>) => void
  showGroup?: boolean
  groups?: CloudGroup[]
  mainProxyId?: string | null
  selectAllControl?: React.ReactNode
  canExecute?: boolean
  canUpdate?: boolean
  canDelete?: boolean
}

export function buildServerLedgerColumns({
  selectedIds,
  onToggleSelected,
  onAction,
  onEdit,
  onDelete,
  showGroup = false,
  groups,
  mainProxyId = null,
  canExecute = true,
  canUpdate = true,
  canDelete = true,
}: BuildServerColumnsOptions): LedgerColumn<NormalizedServer<CloudServer>>[] {
  const columns: LedgerColumn<NormalizedServer<CloudServer>>[] = [
    {
      id: 'name',
      header: 'Server',
      render: (server) => {
        const provisioning = isProvisioningServerStatus(server.status, server.statusRaw)
        const isGroupManaged = server.managementType === ServerManagementType.GROUP
        const isMainProxy = mainProxyId === server.id

        return (
          <div className="inline-flex min-w-0 items-center gap-2.5">
            <CheckboxControl
              checked={selectedIds.has(server.id)}
              onCheckedChange={(checked) => onToggleSelected(server.id, checked === true)}
              aria-label={`Select ${server.name}`}
              onClick={(event) => event.stopPropagation()}
            />
            {provisioning ? (
              <span
                className="truncate font-medium text-[var(--ae-text-muted)]"
                title="Server is still being deployed"
              >
                {server.name}
              </span>
            ) : (
              <Link
                href={`/servers/${server.id}`}
                className="truncate font-medium text-[var(--ae-text-primary)] hover:text-[var(--ae-accent)]"
              >
                {server.name}
              </Link>
            )}
            {isMainProxy && (
              <span title="Main proxy" className="inline-flex shrink-0">
                <Crown
                  size={14}
                  strokeWidth={1.5}
                  className="text-[var(--ae-status-warn)]"
                  aria-label="Main proxy"
                />
              </span>
            )}
            {isGroupManaged && (
              <Tag tone="neutral" className="shrink-0">
                <Lock size={11} strokeWidth={1.5} aria-hidden="true" />
                Auto
              </Tag>
            )}
          </div>
        )
      },
    },
  ]

  if (showGroup) {
    columns.push({
      id: 'group',
      header: 'Group',
      render: (server) => {
        const groupName = server.groupId
          ? groups?.find((group) => group.id === server.groupId)?.name || 'Unknown'
          : '—'
        return <span className="text-[var(--ae-text-secondary)]">{groupName}</span>
      },
    })
  }

  columns.push(
    {
      id: 'state',
      header: 'State',
      render: (server) => {
        const displayStatus = getServerDisplayStatus(server)
        const displayRaw = getServerDisplayStatusRaw(server)
        const statusLabel = formatServerStatusLabel(displayRaw ?? displayStatus)
        const visual = getServerStatusVisual(displayStatus, displayRaw)
        return <StatusMark variant="tag" tone={visual.markTone} label={statusLabel} />
      },
    },
    {
      id: 'port',
      header: 'Port',
      align: 'right',
      numeric: true,
      render: (server) => <span className="text-[var(--ae-text-secondary)]">{server.port}</span>,
    },
    {
      id: 'players',
      header: 'Players',
      align: 'right',
      numeric: true,
      render: (server) => (
        <span className="text-[var(--ae-text-primary)]">
          {server.currentPlayers || 0} / {server.maxPlayers || 20}
        </span>
      ),
    },
    {
      id: 'memory',
      header: 'Memory',
      align: 'right',
      numeric: true,
      render: (server) => (
        <span className="text-[var(--ae-text-secondary)]">
          {formatMemoryMiB(server.memory || 1024)}
        </span>
      ),
    },
    {
      id: 'actions',
      header: 'Actions',
      align: 'right',
      render: (server) => (
        <ServerRowActions
          server={server}
          onAction={onAction}
          onEdit={() => onEdit(server)}
          onDelete={() => onDelete(server)}
          canExecute={canExecute}
          canUpdate={canUpdate}
          canDelete={canDelete}
        />
      ),
    },
  )

  return columns
}

export function ServerMobileCard({
  server,
  selected,
  onToggleSelected,
  groupName,
  onAction,
  canExecute = true,
}: {
  server: NormalizedServer<CloudServer>
  selected: boolean
  onToggleSelected: (selected: boolean) => void
  groupName?: string | null
  onAction: (serverId: string, action: string) => void
  canExecute?: boolean
}) {
  const provisioning = isProvisioningServerStatus(server.status, server.statusRaw)
  const displayStatus = getServerDisplayStatus(server)
  const displayRaw = getServerDisplayStatusRaw(server)
  const statusLabel = formatServerStatusLabel(displayRaw ?? displayStatus)
  const visual = getServerStatusVisual(displayStatus, displayRaw)

  return (
    <div className="space-y-3">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <CheckboxControl
            checked={selected}
            onCheckedChange={(checked) => onToggleSelected(checked === true)}
            aria-label={`Select ${server.name}`}
          />
          <div className="min-w-0">
            {provisioning ? (
              <span className="block truncate text-[0.9375rem] font-medium text-[var(--ae-text-muted)]">
                {server.name}
              </span>
            ) : (
              <Link
                href={`/servers/${server.id}`}
                className="block truncate text-[0.9375rem] font-medium text-[var(--ae-text-primary)]"
              >
                {server.name}
              </Link>
            )}
            {groupName ? (
              <span className="text-[0.75rem] text-[var(--ae-text-muted)]">{groupName}</span>
            ) : null}
          </div>
        </div>
        <StatusMark variant="tag" tone={visual.markTone} label={statusLabel} />
      </div>

      <dl className="grid grid-cols-3 gap-2 text-[0.8125rem] tabular-nums">
        <div>
          <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">Players</dt>
          <dd className="text-[var(--ae-text-primary)]">
            {server.currentPlayers || 0}/{server.maxPlayers || 20}
          </dd>
        </div>
        <div>
          <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">Memory</dt>
          <dd className="text-[var(--ae-text-primary)]">
            {formatMemoryMiB(server.memory || 1024)}
          </dd>
        </div>
        <div>
          <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">Port</dt>
          <dd className="font-mono text-[var(--ae-text-secondary)]">{server.port}</dd>
        </div>
      </dl>

      {!provisioning && (
        <div className="flex items-center gap-2 pt-1">
          <ActionButton variant="secondary" size="sm" className="ae-hit-target flex-1" asChild>
            <Link href={`/servers/${server.id}?tab=console`}>Console</Link>
          </ActionButton>
          {canExecute &&
            (displayStatus === ServerStatus.RUNNING ? (
              <ActionButton
                variant="outline"
                size="sm"
                className="ae-hit-target flex-1"
                onClick={() => onAction(server.id, 'restart')}
              >
                Restart
              </ActionButton>
            ) : (
              <ActionButton
                variant="outline"
                size="sm"
                className="ae-hit-target flex-1"
                onClick={() => onAction(server.id, 'start')}
              >
                Start
              </ActionButton>
            ))}
        </div>
      )}
    </div>
  )
}
