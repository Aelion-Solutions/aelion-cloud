'use client'

import Link from 'next/link'
import type { Server as CloudServer, ServerGroup as CloudGroup } from '@aelion/shared'
import { ServerStatus, ServerManagementType, formatServerStatusLabel, isProvisioningServerStatus } from '@aelion/shared'
import { getServerDisplayStatus, getServerDisplayStatusRaw, type NormalizedServer } from '@/lib/server-normalize'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Play,
  Square,
  RotateCcw,
  MoreVertical,
  Users,
  MemoryStick,
  Lock,
  Crown,
} from 'lucide-react'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  TableCell,
  TableRow,
} from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { serverStatusDotFromServer } from '@/lib/server-status-ui'

function serverStatusColor(server: NormalizedServer<CloudServer>): string {
  return serverStatusDotFromServer(server)
}

function serverStatusBadgeVariant(server: NormalizedServer<CloudServer>): 'default' | 'secondary' | 'destructive' | 'outline' {
  const displayRaw = getServerDisplayStatusRaw(server)
  if (displayRaw === 'provisioning') return 'outline'
  return statusBadgeVariants[getServerDisplayStatus(server)] || 'secondary'
}

const statusBadgeVariants: Record<number, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  [ServerStatus.RUNNING]: 'default',
  [ServerStatus.STOPPED]: 'secondary',
  [ServerStatus.STARTING]: 'outline',
  [ServerStatus.STOPPING]: 'outline',
  [ServerStatus.CRASHED]: 'destructive',
  [ServerStatus.ERROR]: 'destructive',
  [ServerStatus.RESTARTING]: 'outline',
}

export interface ServerTableRowSelection {
  selected: boolean
  onSelectedChange: (selected: boolean) => void
}

export interface ServerTableRowDisplay {
  showGroup?: boolean
  groups?: CloudGroup[]
  /** Crown marker for the main proxy in a By Proxy bucket. */
  isMainProxy?: boolean
}

export interface ServerTableRowProps {
  server: NormalizedServer<CloudServer>
  display?: ServerTableRowDisplay
  selection: ServerTableRowSelection
  onAction: (serverId: string, action: string) => void
  onEdit: () => void
  onDelete: () => void
}

export function ServerTableRow({
  server,
  display,
  selection,
  onAction,
  onEdit,
  onDelete,
}: ServerTableRowProps) {
  const { selected, onSelectedChange } = selection
  const showGroup = display?.showGroup
  const groups = display?.groups
  const isMainProxy = display?.isMainProxy
  const groupName = showGroup && server.groupId
    ? groups?.find((group) => group.id === server.groupId)?.name || 'Unknown'
    : null

  const isGroupManaged = server.managementType === ServerManagementType.GROUP
  const provisioning = isProvisioningServerStatus(server.status, server.statusRaw)
  const displayStatus = getServerDisplayStatus(server)
  const displayRaw = getServerDisplayStatusRaw(server)
  const statusLabel = formatServerStatusLabel(displayRaw ?? displayStatus)

  return (
    <TableRow className="group" data-state={selected ? 'selected' : undefined}>
      <TableCell>
        <Checkbox
          checked={selected}
          onCheckedChange={(checked) => onSelectedChange(checked === true)}
          aria-label={`Select ${server.name}`}
        />
      </TableCell>
      <TableCell>
        <div className={cn('h-2.5 w-2.5 rounded-full', serverStatusColor(server))} />
      </TableCell>
      <TableCell>
        <div className="flex items-center gap-2">
          {provisioning ? (
            <span className="font-medium text-muted-foreground" title="Server is still being deployed">
              {server.name}
            </span>
          ) : (
            <Link
              href={`/servers/${server.id}`}
              className="font-medium hover:underline"
            >
              {server.name}
            </Link>
          )}
          {isMainProxy && (
            <span title="Main proxy" className="inline-flex">
              <Crown
                className="h-3.5 w-3.5 text-warning"
                aria-label="Main proxy"
              />
            </span>
          )}
          {isGroupManaged && (
            <Badge variant="outline" className="gap-1 text-[10px]">
              <Lock className="h-2.5 w-2.5" />
              Auto
            </Badge>
          )}
        </div>
      </TableCell>
      {showGroup && (
        <TableCell className="text-muted-foreground">
          {groupName || '-'}
        </TableCell>
      )}
      <TableCell>
        <Badge variant={serverStatusBadgeVariant(server)}>
          {statusLabel}
        </Badge>
      </TableCell>
      <TableCell className="tabular-nums">{server.port}</TableCell>
      <TableCell>
        <span className="flex items-center gap-1">
          <Users className="h-3 w-3 text-muted-foreground" />
          {server.currentPlayers || 0}/{server.maxPlayers || 20}
        </span>
      </TableCell>
      <TableCell>
        <span className="flex items-center gap-1">
          <MemoryStick className="h-3 w-3 text-muted-foreground" />
          {server.memory || 1024} MB
        </span>
      </TableCell>
      <TableCell className="text-right">
        <div className="flex items-center justify-end gap-0.5">
          {!provisioning && isGroupManaged ? (
            <>
              {displayStatus === ServerStatus.RUNNING && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="h-7 w-7"
                  onClick={() => onAction(server.id, 'restart')}
                  title="Restart server"
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
              )}
              {(displayStatus === ServerStatus.CRASHED || displayStatus === ServerStatus.ERROR) && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="h-7 w-7"
                  onClick={() => onAction(server.id, 'start')}
                  title="Start server"
                >
                  <Play className="h-3.5 w-3.5" />
                </Button>
              )}
            </>
          ) : !provisioning ? (
            <>
              {(displayStatus === ServerStatus.STOPPED
                || displayStatus === ServerStatus.CRASHED
                || displayStatus === ServerStatus.ERROR) && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="h-7 w-7"
                  onClick={() => onAction(server.id, 'start')}
                  title="Start server"
                >
                  <Play className="h-3.5 w-3.5" />
                </Button>
              )}
              {displayStatus === ServerStatus.RUNNING && (
                <>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-7 w-7"
                    onClick={() => onAction(server.id, 'stop')}
                    title="Stop server"
                  >
                    <Square className="h-3.5 w-3.5" />
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-7 w-7"
                    onClick={() => onAction(server.id, 'restart')}
                    title="Restart server"
                  >
                    <RotateCcw className="h-3.5 w-3.5" />
                  </Button>
                </>
              )}
            </>
          ) : null}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="sm" className="h-7 w-7">
                <MoreVertical className="h-3.5 w-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {provisioning ? (
                <DropdownMenuItem disabled className="text-muted-foreground">
                  Deploying…
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem asChild>
                  <Link href={`/servers/${server.id}`}>View Details</Link>
                </DropdownMenuItem>
              )}
              {!isGroupManaged && (
                <DropdownMenuItem onClick={onEdit}>Edit</DropdownMenuItem>
              )}
              {!isGroupManaged && (
                <DropdownMenuItem className="text-destructive" onClick={onDelete}>
                  Delete
                </DropdownMenuItem>
              )}
              {isGroupManaged && (
                <DropdownMenuItem disabled className="text-muted-foreground">
                  <Lock className="h-3 w-3 mr-2" />
                  Managed by Group
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </TableCell>
    </TableRow>
  )
}
