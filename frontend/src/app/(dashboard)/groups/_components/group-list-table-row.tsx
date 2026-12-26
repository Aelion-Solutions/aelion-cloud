'use client'

import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { TableCell, TableRow } from '@/components/ui/table'
import {
  MoreHorizontal,
  Users,
  Pencil,
  Trash2,
  Server,
  Pause,
  Play,
  Droplets,
  RotateCcw,
  ShieldAlert,
  XCircle,
} from 'lucide-react'
import {
  normalizeGroupStatus,
  isGroupAutoscaled,
  isGroupCapacityDraining,
  isGroupHealCircuitOpen,
  groupStatusBadgeVariant,
  unhealthyMembersLabel,
  type GroupListItem,
} from './group-helpers'

export interface GroupListTableActions {
  onAccess: (group: GroupListItem) => void
  onEdit: (group: GroupListItem) => void
  onDelete: (group: GroupListItem) => void
  onViewServers: (group: GroupListItem) => void
  onToggleScaling: (group: GroupListItem, resume: boolean) => void
  onDrainCapacity: (group: GroupListItem) => void
  onCancelDrain: (group: GroupListItem) => void
  onCancelRollout?: (group: GroupListItem) => void
  onResetHealCircuit?: (group: GroupListItem) => void
}

export interface GroupListTableOptions {
  getServerCount: (groupId: string) => number
  getUnhealthyCount: (groupId: string) => number
  canUpdate: boolean
  canDelete: boolean
  isToggleScalingPending: boolean
  isDrainPending: boolean
  isCancelRolloutPending?: boolean
  isResetHealCircuitPending?: boolean
  actions: GroupListTableActions
}

interface GroupListTableRowProps {
  group: GroupListItem
  options: GroupListTableOptions
}

export function GroupListTableRow({ group, options }: GroupListTableRowProps) {
  const {
    getServerCount,
    getUnhealthyCount,
    canUpdate,
    canDelete,
    isToggleScalingPending,
    isDrainPending,
    isCancelRolloutPending = false,
    isResetHealCircuitPending = false,
    actions,
  } = options
  const status = normalizeGroupStatus(group.status)
  const autoscaled = isGroupAutoscaled(group)
  const draining = isGroupCapacityDraining(group)
  const healCircuitOpen = isGroupHealCircuitOpen(group)
  const rolloutActive = Boolean(group.templateDrift?.rolloutActive)
  const serverCount = getServerCount(group.id)
  const unhealthyCount = getUnhealthyCount(group.id)
  const unhealthyLabel = unhealthyMembersLabel(unhealthyCount)
  const canPauseResume = autoscaled && canUpdate
  const showResume = status === 'paused' || group.scaling?.enabled === false
  const canDrain = canUpdate && status === 'paused' && !draining && serverCount > 0

  return (
    <TableRow className="hover-subtle">
      <TableCell>
        <div className="min-w-0">
          <p className="font-medium truncate">{group.name}</p>
          {group.description && (
            <p className="text-xs text-muted-foreground truncate max-w-[220px]">
              {group.description}
            </p>
          )}
        </div>
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap items-center gap-1">
          <Badge
            variant={groupStatusBadgeVariant(status)}
            className="text-xs capitalize"
            title={
              status === 'error' && group.scaling?.lastScaleEvent?.message
                ? group.scaling.lastScaleEvent.message
                : undefined
            }
          >
            {status}
          </Badge>
          {draining && (
            <Badge variant="secondary" className="bg-warning/10 text-warning text-xs">
              Draining
            </Badge>
          )}
          {healCircuitOpen && (
            <Badge
              variant="outline"
              className="border-amber-500/40 bg-amber-500/15 text-amber-800 dark:text-amber-300 text-xs"
            >
              <ShieldAlert className="h-3 w-3 mr-1" />
              Heal circuit open
            </Badge>
          )}
          {unhealthyLabel && (
            <Badge variant="destructive" className="text-xs">
              {unhealthyLabel}
            </Badge>
          )}
        </div>
        {status === 'error' && group.scaling?.lastScaleEvent?.message && (
          <p
            className="mt-1 text-xs text-destructive line-clamp-2 max-w-[240px]"
            title={group.scaling.lastScaleEvent.message}
          >
            {group.scaling.lastScaleEvent.message}
          </p>
        )}
      </TableCell>
      <TableCell className="hidden sm:table-cell">
        <Badge variant="outline" className="text-xs text-muted-foreground">
          {autoscaled ? 'Autoscaled' : 'Manual'}
        </Badge>
      </TableCell>
      <TableCell className="hidden md:table-cell">
        <span className="truncate block max-w-[160px]" title={group.template?.name}>
          {group.template?.name || (
            <span className="italic text-muted-foreground">No template</span>
          )}
        </span>
      </TableCell>
      <TableCell>
        <span className="font-medium">{serverCount}</span>
        {unhealthyCount > 0 && (
          <span className="text-xs text-destructive ml-1">({unhealthyLabel})</span>
        )}
      </TableCell>
      <TableCell className="hidden lg:table-cell text-muted-foreground">
        {group.scaling?.enabled
          ? typeof group.scaling.minInstances === 'number' ||
            typeof group.scaling.maxInstances === 'number'
            ? `${group.scaling.minInstances ?? '—'} – ${group.scaling.maxInstances ?? '—'}`
            : '—'
          : 'Off'}
      </TableCell>
      <TableCell className="text-right">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon" className="h-8 w-8">
              <MoreHorizontal className="h-4 w-4" />
              <span className="sr-only">Actions</span>
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => actions.onAccess(group)}>
              <Users className="h-4 w-4 mr-2" />
              Members
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => actions.onViewServers(group)}>
              <Server className="h-4 w-4 mr-2" />
              View Servers
            </DropdownMenuItem>
            {canPauseResume && (
              <DropdownMenuItem
                disabled={isToggleScalingPending || (showResume && draining)}
                onClick={() => actions.onToggleScaling(group, showResume)}
              >
                {showResume ? (
                  <>
                    <Play className="h-4 w-4 mr-2" />
                    Resume scaling
                  </>
                ) : (
                  <>
                    <Pause className="h-4 w-4 mr-2" />
                    Pause scaling
                  </>
                )}
              </DropdownMenuItem>
            )}
            {canDrain && (
              <DropdownMenuItem
                disabled={isDrainPending}
                onClick={() => actions.onDrainCapacity(group)}
              >
                <Droplets className="h-4 w-4 mr-2" />
                Drain capacity
              </DropdownMenuItem>
            )}
            {draining && canUpdate && (
              <DropdownMenuItem
                disabled={isDrainPending}
                onClick={() => actions.onCancelDrain(group)}
              >
                <Droplets className="h-4 w-4 mr-2" />
                Cancel drain
              </DropdownMenuItem>
            )}
            {rolloutActive && canUpdate && actions.onCancelRollout && (
              <DropdownMenuItem
                disabled={isCancelRolloutPending}
                className="text-destructive focus:text-destructive"
                onClick={() => actions.onCancelRollout?.(group)}
              >
                <XCircle className="h-4 w-4 mr-2" />
                Cancel Rollout
              </DropdownMenuItem>
            )}
            {healCircuitOpen && canUpdate && actions.onResetHealCircuit && (
              <DropdownMenuItem
                disabled={isResetHealCircuitPending}
                onClick={() => actions.onResetHealCircuit?.(group)}
              >
                <RotateCcw className="h-4 w-4 mr-2" />
                Reset Heal Circuit
              </DropdownMenuItem>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => actions.onEdit(group)} disabled={!canUpdate}>
              <Pencil className="h-4 w-4 mr-2" />
              Edit
              {!canUpdate && (
                <span className="ml-auto text-xs text-muted-foreground">No access</span>
              )}
            </DropdownMenuItem>
            <DropdownMenuItem
              className="text-destructive"
              onClick={() => actions.onDelete(group)}
              disabled={!canDelete}
            >
              <Trash2 className="h-4 w-4 mr-2" />
              Delete
              {!canDelete && (
                <span className="ml-auto text-xs text-muted-foreground">No access</span>
              )}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </TableCell>
    </TableRow>
  )
}
