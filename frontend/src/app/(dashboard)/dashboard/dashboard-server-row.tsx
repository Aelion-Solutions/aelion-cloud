'use client'

import Link from 'next/link'
import {
  ServerManagementType,
  ServerStatus,
  formatServerStatusLabel,
  isProvisioningServerStatus,
} from '@aelion/shared'
import type { Server as CloudServer } from '@aelion/shared'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { TableCell, TableRow } from '@/components/ui/table'
import { MoreVertical, Play, RotateCcw, Square } from 'lucide-react'
import { cn } from '@/lib/utils'
import { formatServerConnectionAddress, serverStatusDotFromServer } from '@/lib/server-status-ui'
import { getServerDisplayStatus, getServerDisplayStatusRaw, type NormalizedServer } from '@/lib/server-normalize'

interface DashboardServerRowProps {
  server: NormalizedServer<CloudServer>
  nodeNameById: Map<string, string>
  actionBusyId: string | null
  onServerAction: (serverId: string, action: 'start' | 'stop' | 'restart') => void
}

export function DashboardServerRow({
  server,
  nodeNameById,
  actionBusyId,
  onServerAction,
}: DashboardServerRowProps) {
  const status = getServerDisplayStatus(server)
  const statusRaw = getServerDisplayStatusRaw(server)
  const provisioning = isProvisioningServerStatus(status, statusRaw)
  const isGroupManaged = server.managementType === ServerManagementType.GROUP
  const busy = actionBusyId === server.id
  const canStart =
    status === ServerStatus.STOPPED
    || status === ServerStatus.CRASHED
    || status === ServerStatus.ERROR
  const canStopOrRestart = status === ServerStatus.RUNNING

  return (
    <TableRow key={server.id} className="group">
      <TableCell>
        <span
          className={cn(
            'inline-block h-2 w-2 rounded-full',
            serverStatusDotFromServer(server),
          )}
        />
      </TableCell>
      <TableCell>
        <Link href={`/servers/${server.id}`} className="font-medium hover:underline">
          {server.name}
        </Link>
      </TableCell>
      <TableCell>
        <span className="text-muted-foreground">
          {formatServerStatusLabel(statusRaw ?? status)}
        </span>
      </TableCell>
      <TableCell className="hidden tabular-nums sm:table-cell">
        {server.currentPlayers || 0}/{server.maxPlayers || 0}
      </TableCell>
      <TableCell className="hidden tabular-nums md:table-cell">
        {server.memory || 0} MB
      </TableCell>
      <TableCell className="hidden text-muted-foreground lg:table-cell">
        {server.nodeId ? nodeNameById.get(server.nodeId) || '-' : '-'}
      </TableCell>
      <TableCell className="hidden tabular-nums text-muted-foreground xl:table-cell">
        {formatServerConnectionAddress(server)}
      </TableCell>
      <TableCell className="text-right">
        <div className="flex items-center justify-end gap-0.5 opacity-100 sm:opacity-0 sm:group-hover:opacity-100 sm:focus-within:opacity-100">
          {!provisioning && !isGroupManaged ? (
            <>
              {canStart && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="h-7 w-7"
                  disabled={busy}
                  title="Start"
                  onClick={() => void onServerAction(server.id, 'start')}
                >
                  <Play className="h-3.5 w-3.5" />
                </Button>
              )}
              {canStopOrRestart && (
                <>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-7 w-7"
                    disabled={busy}
                    title="Stop"
                    onClick={() => void onServerAction(server.id, 'stop')}
                  >
                    <Square className="h-3.5 w-3.5" />
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-7 w-7"
                    disabled={busy}
                    title="Restart"
                    onClick={() => void onServerAction(server.id, 'restart')}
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
              <DropdownMenuItem asChild>
                <Link href={`/servers/${server.id}`}>Open</Link>
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </TableCell>
    </TableRow>
  )
}
