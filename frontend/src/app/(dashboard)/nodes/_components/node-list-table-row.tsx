'use client'

import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { TableCell, TableRow } from '@/components/ui/table'
import {
  MoreHorizontal,
  Wifi,
  WifiOff,
  Shield,
  ShieldCheck,
  ShieldAlert,
  Key,
  Pencil,
  Trash2,
  ExternalLink,
  Settings2,
  Boxes,
  Cpu,
  Ban,
  Droplets,
  Undo2,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { formatMemory, ServerStatus } from '@aelion/shared'
import { getNodeAllocatableMemoryMb } from '@/lib/node-capacity'
import { getServerDisplayStatus } from '@/lib/server-normalize'
import type { NodeData, ServerData } from './node-card'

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

function AuthIcon({ node }: { node: NodeData }) {
  if (node.isLocked) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span className="inline-flex">
            <ShieldAlert className="h-3.5 w-3.5 text-destructive" />
          </span>
        </TooltipTrigger>
        <TooltipContent>Locked ({node.authFailures} failures)</TooltipContent>
      </Tooltip>
    )
  }
  if (node.isRegistered) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span className="inline-flex">
            <ShieldCheck className="h-3.5 w-3.5 text-success" />
          </span>
        </TooltipTrigger>
        <TooltipContent>Registered</TooltipContent>
      </Tooltip>
    )
  }
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="inline-flex">
          <Shield className="h-3.5 w-3.5 text-warning" />
        </span>
      </TooltipTrigger>
      <TooltipContent>Awaiting registration</TooltipContent>
    </Tooltip>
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

  return (
    <TableRow key={node.id} className="group">
      <TableCell>
        <div
          className={cn(
            'flex h-6 w-6 items-center justify-center rounded-md',
            node.isConnected ? 'bg-success/10 text-success' : 'bg-muted text-muted-foreground',
          )}
          title={node.isConnected ? 'Connected' : 'Disconnected'}
        >
          {node.isConnected ? (
            <Wifi className="h-3.5 w-3.5" />
          ) : (
            <WifiOff className="h-3.5 w-3.5" />
          )}
        </div>
      </TableCell>
      <TableCell>
        <div className="min-w-0">
          <Link href={`/nodes/${node.id}`} className="font-medium hover:underline">
            {node.name}
          </Link>
          {node.location ? (
            <p className="truncate text-[10px] text-muted-foreground md:hidden">
              {node.hostname} · {node.location}
            </p>
          ) : (
            <p className="truncate font-mono text-[10px] text-muted-foreground md:hidden">
              {node.hostname}
            </p>
          )}
        </div>
      </TableCell>
      <TableCell className="hidden max-w-[14rem] md:table-cell">
        <div className="min-w-0">
          <p className="truncate font-mono text-muted-foreground">{node.hostname}</p>
          {node.location ? (
            <p className="truncate text-[10px] text-muted-foreground">{node.location}</p>
          ) : null}
        </div>
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap items-center gap-1">
          <Badge variant={node.isConnected ? 'default' : 'secondary'} className="text-[10px] capitalize">
            {displayStatus}
          </Badge>
          {(node.isDraining || displayStatus === 'maintenance') && (
            <Badge
              variant="outline"
              className="border-amber-500/40 bg-amber-500/15 text-[10px] text-amber-800 dark:text-amber-300"
            >
              Draining
            </Badge>
          )}
        </div>
      </TableCell>
      <TableCell className="hidden sm:table-cell">
        <span className="tabular-nums">
          <span className={running > 0 ? 'text-success font-medium' : 'text-muted-foreground'}>
            {running}
          </span>
          <span className="text-muted-foreground">/{servers.length}</span>
        </span>
      </TableCell>
      <TableCell className="hidden lg:table-cell">
        {memoryTotal > 0 ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <span className="tabular-nums text-muted-foreground">
                {memoryPercent}%
                <span className="ml-1 text-[10px]">
                  ({formatMemory(memoryUsed, true)}/{formatMemory(memoryTotal, true)})
                </span>
              </span>
            </TooltipTrigger>
            <TooltipContent>
              Allocated {formatMemory(memoryUsed)} of {formatMemory(memoryTotal)}
            </TooltipContent>
          </Tooltip>
        ) : (
          <span className="text-muted-foreground">-</span>
        )}
      </TableCell>
      <TableCell className="hidden sm:table-cell">
        <AuthIcon node={node} />
      </TableCell>
      <TableCell className="text-right">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" className="h-7 w-7">
              <MoreHorizontal className="h-3.5 w-3.5" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-48">
            <DropdownMenuItem asChild>
              <Link href={`/nodes/${node.id}`}>
                <ExternalLink className="mr-2 h-4 w-4" />
                View Details
              </Link>
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => actions.onInventory(node)}>
              <Boxes className="mr-2 h-4 w-4" />
              View Inventory
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => actions.onResources(node)} disabled={!canUpdate}>
              <Cpu className="mr-2 h-4 w-4" />
              Resource Limits
            </DropdownMenuItem>
            {actions.onCordon && (
              <DropdownMenuItem onClick={() => actions.onCordon?.(node)} disabled={!canUpdate}>
                <Ban className="mr-2 h-4 w-4" />
                Cordon Node
              </DropdownMenuItem>
            )}
            {actions.onDrain && (
              <DropdownMenuItem onClick={() => actions.onDrain?.(node)} disabled={!canUpdate}>
                <Droplets className="mr-2 h-4 w-4" />
                Drain (Evacuate)
              </DropdownMenuItem>
            )}
            {actions.onUndrain && (node.isDraining || displayStatus === 'maintenance') && (
              <DropdownMenuItem onClick={() => actions.onUndrain?.(node)} disabled={!canUpdate}>
                <Undo2 className="mr-2 h-4 w-4" />
                Undrain Node
              </DropdownMenuItem>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => actions.onRemoteConfig(node)} disabled={!canUpdate}>
              <Settings2 className="mr-2 h-4 w-4" />
              Remote Config
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => actions.onAuth(node)} disabled={!canUpdate}>
              <Key className="mr-2 h-4 w-4" />
              Authentication
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => actions.onEdit(node)} disabled={!canUpdate}>
              <Pencil className="mr-2 h-4 w-4" />
              Edit Node
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onClick={() => actions.onDelete(node)}
              disabled={!canDelete}
              className="text-destructive focus:text-destructive"
            >
              <Trash2 className="mr-2 h-4 w-4" />
              Delete Node
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </TableCell>
    </TableRow>
  )
}
