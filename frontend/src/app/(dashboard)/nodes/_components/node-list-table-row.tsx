'use client'

import Link from 'next/link'
import { Shield, ShieldAlert, ShieldCheck, Wifi, WifiOff } from 'lucide-react'
import { ServerStatus } from '@aelion/shared'
import { formatMemoryMiB, formatMemoryRatio } from '@/lib/format-memory'
import { getNodeAllocatableMemoryMb } from '@/lib/node-capacity'
import { getServerDisplayStatus } from '@/lib/server-normalize'
import { cn } from '@/lib/utils'
import {
  Sightline,
  StatusMark,
  VantageTooltip,
  type SightlineTone,
  type StatusTone,
} from '@/ui'
import type { NodeData, ServerData } from './node-card'
import { NodeActionsMenu } from './node-actions-menu'

export interface NodeListTableActions {
  onInventory: (node: NodeData) => void
  onEdit: (node: NodeData) => void
  onDelete: (node: NodeData) => void
  onAuth: (node: NodeData) => void
  onRemoteConfig: (node: NodeData) => void
  onResources: (node: NodeData) => void
  onCordon?: (node: NodeData) => void
  onDrain?: (node: NodeData) => void
  onUndrain?: (node: NodeData) => void
}

export interface NodeListTableOptions {
  getServers: (nodeId: string) => ServerData[]
  canUpdate: boolean
  canDelete: boolean
  actions: NodeListTableActions
}

function formatStatusLabel(status: string): string {
  const trimmed = status.trim()
  if (!trimmed) return 'Offline'
  return `${trimmed.charAt(0).toUpperCase()}${trimmed.slice(1).toLowerCase()}`
}

function AuthIcon({ node }: { node: NodeData }) {
  if (node.isLocked) {
    return (
      <VantageTooltip content={`Locked (${node.authFailures} failures)`}>
        <span className="inline-flex">
          <ShieldAlert size={15} strokeWidth={1.5} className="text-[var(--ae-status-fault)]" aria-label="Locked" />
        </span>
      </VantageTooltip>
    )
  }
  if (node.isRegistered) {
    return (
      <VantageTooltip content="Registered">
        <span className="inline-flex">
          <ShieldCheck size={15} strokeWidth={1.5} className="text-[var(--ae-status-live)]" aria-label="Registered" />
        </span>
      </VantageTooltip>
    )
  }
  return (
    <VantageTooltip content="Awaiting registration">
      <span className="inline-flex">
        <Shield size={15} strokeWidth={1.5} className="text-[var(--ae-status-warn)]" aria-label="Awaiting registration" />
      </span>
    </VantageTooltip>
  )
}

interface NodeListTableRowProps {
  node: NodeData
  options: NodeListTableOptions
}

export function NodeListTableRow({ node, options }: NodeListTableRowProps) {
  const { getServers, canUpdate, canDelete, actions } = options
  const servers = getServers(node.id)
  const running = servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.RUNNING).length
  const memoryUsed = node.allocatedResources?.memory || 0
  const memoryTotal = getNodeAllocatableMemoryMb(node)
  const memoryPercent = memoryTotal > 0 ? Math.round((memoryUsed / memoryTotal) * 100) : 0
  const displayStatus = node.liveStatus || (node.isConnected ? 'online' : 'offline')
  const isDraining = Boolean(node.isDraining || displayStatus === 'maintenance')

  const rowLineTone: SightlineTone = node.isLocked
    ? 'fault'
    : isDraining
      ? 'warn'
      : node.isConnected
        ? 'live'
        : 'muted'

  const statusTone: StatusTone =
    displayStatus === 'maintenance' ? 'warn' : node.isConnected ? 'live' : 'neutral'

  return (
    <tr className="ae-status-row transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]">
      <td className="relative py-2.5 pl-6 pr-2 align-middle">
        <Sightline orientation="status-line" tone={rowLineTone} />
        <div
          className={cn(
            'flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-sm)]',
            node.isConnected
              ? 'bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]'
              : 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-muted)]',
          )}
          title={node.isConnected ? 'Connected' : 'Disconnected'}
        >
          {node.isConnected ? (
            <Wifi size={14} strokeWidth={1.5} aria-hidden="true" />
          ) : (
            <WifiOff size={14} strokeWidth={1.5} aria-hidden="true" />
          )}
        </div>
      </td>

      <td className="px-3 py-2.5 align-middle">
        <div className="min-w-0">
          <Link
            href={`/nodes/${node.id}`}
            className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)] hover:text-[var(--ae-accent)] hover:underline underline-offset-2"
          >
            {node.name}
          </Link>
          <p className="truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)] md:hidden">
            {node.hostname}
            {node.location ? ` · ${node.location}` : ''}
          </p>
        </div>
      </td>

      <td className="hidden max-w-[14rem] px-3 py-2.5 align-middle md:table-cell">
        <div className="min-w-0">
          <p className="truncate font-mono text-[0.8125rem] text-[var(--ae-text-secondary)]">
            {node.hostname}
          </p>
          {node.location ? (
            <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">{node.location}</p>
          ) : null}
        </div>
      </td>

      <td className="px-3 py-2.5 align-middle">
        <div className="flex flex-wrap items-center gap-1.5">
          <StatusMark variant="tag" tone={statusTone} label={formatStatusLabel(String(displayStatus))} />
          {isDraining ? <StatusMark variant="tag" tone="warn" label="Draining" /> : null}
        </div>
      </td>

      <td className="hidden px-3 py-2.5 align-middle font-mono text-[0.8125rem] tabular-nums sm:table-cell">
        <span className={running > 0 ? 'font-medium text-[var(--ae-status-live)]' : 'text-[var(--ae-text-muted)]'}>
          {running}
        </span>
        <span className="text-[var(--ae-text-muted)]">/{servers.length}</span>
      </td>

      <td className="hidden px-3 py-2.5 align-middle font-mono text-[0.8125rem] tabular-nums lg:table-cell">
        {memoryTotal > 0 ? (
          <VantageTooltip
            content={`Allocated ${formatMemoryMiB(memoryUsed)} of ${formatMemoryMiB(memoryTotal)}`}
          >
            <span className="text-[var(--ae-text-secondary)]">
              {memoryPercent}%
              <span className="ml-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
                ({formatMemoryRatio(memoryUsed, memoryTotal)})
              </span>
            </span>
          </VantageTooltip>
        ) : (
          <span className="text-[var(--ae-text-muted)]">—</span>
        )}
      </td>

      <td className="hidden px-3 py-2.5 align-middle sm:table-cell">
        <AuthIcon node={node} />
      </td>

      <td className="py-2.5 pl-3 pr-4 text-right align-middle">
        <NodeActionsMenu
          node={node}
          canUpdate={canUpdate}
          canDelete={canDelete}
          compact
          onInventory={() => actions.onInventory(node)}
          onEdit={() => actions.onEdit(node)}
          onDelete={() => actions.onDelete(node)}
          onAuth={() => actions.onAuth(node)}
          onRemoteConfig={() => actions.onRemoteConfig(node)}
          onResources={() => actions.onResources(node)}
          onCordon={actions.onCordon ? () => actions.onCordon?.(node) : undefined}
          onDrain={actions.onDrain ? () => actions.onDrain?.(node) : undefined}
          onUndrain={actions.onUndrain ? () => actions.onUndrain?.(node) : undefined}
        />
      </td>
    </tr>
  )
}
