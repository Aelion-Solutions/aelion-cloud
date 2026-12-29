'use client'

import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
import { ActionButton } from '@/ui'
import {
  MoreHorizontal,
  Users,
  Pencil,
  Trash2,
  Server,
  Pause,
  Play,
  Puzzle,
  Droplets,
  RotateCcw,
  XCircle,
} from 'lucide-react'
import {
  normalizeGroupStatus,
  isGroupAutoscaled,
  isGroupCapacityDraining,
  isGroupHealCircuitOpen,
  type GroupListItem,
} from './group-helpers'

export interface GroupListTableActions {
  onAccess: (group: GroupListItem) => void
  onModules: (group: GroupListItem) => void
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
  /** Undefined until the server list is loaded. */
  getRunningCount?: (groupId: string) => number | undefined
  getUnhealthyCount: (groupId: string) => number
  canUpdate: boolean
  canDelete: boolean
  isToggleScalingPending: boolean
  isDrainPending: boolean
  isCancelRolloutPending?: boolean
  isResetHealCircuitPending?: boolean
  actions: GroupListTableActions
}

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const MENU_DANGER_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-status-fault)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-status-fault-soft)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

export function GroupRowActionsMenu({
  group,
  options,
}: {
  group: GroupListItem
  options: GroupListTableOptions
}) {
  const {
    getServerCount,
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
  const canPauseResume = autoscaled && canUpdate
  const showResume = status === 'paused' || group.scaling?.enabled === false
  const canDrain = canUpdate && status === 'paused' && !draining && serverCount > 0

  return (
    <DropdownMenuPrimitive.Root>
      <DropdownMenuPrimitive.Trigger asChild>
        <ActionButton
          variant="ghost"
          size="icon"
          aria-label="Actions"
          className="h-8 w-8"
        >
          <MoreHorizontal size={15} strokeWidth={1.5} aria-hidden="true" />
        </ActionButton>
      </DropdownMenuPrimitive.Trigger>
      <DropdownMenuPrimitive.Portal>
        <DropdownMenuPrimitive.Content
          align="end"
          sideOffset={4}
          className="z-50 min-w-[180px] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-lg outline-none"
        >
          <DropdownMenuPrimitive.Item
            className={MENU_ITEM_CLASS}
            onSelect={() => actions.onAccess(group)}
          >
            <Users size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <span>Members</span>
          </DropdownMenuPrimitive.Item>
          <DropdownMenuPrimitive.Item
            className={MENU_ITEM_CLASS}
            onSelect={() => actions.onModules(group)}
          >
            <Puzzle size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <span>Modules</span>
          </DropdownMenuPrimitive.Item>
          <DropdownMenuPrimitive.Item
            className={MENU_ITEM_CLASS}
            onSelect={() => actions.onViewServers(group)}
          >
            <Server size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <span>View servers</span>
          </DropdownMenuPrimitive.Item>

          {canPauseResume ? (
            <DropdownMenuPrimitive.Item
              className={MENU_ITEM_CLASS}
              disabled={isToggleScalingPending || (showResume && draining)}
              onSelect={() => actions.onToggleScaling(group, showResume)}
            >
              {showResume ? (
                <>
                  <Play size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
                  <span>Resume scaling</span>
                </>
              ) : (
                <>
                  <Pause size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
                  <span>Pause scaling</span>
                </>
              )}
            </DropdownMenuPrimitive.Item>
          ) : null}

          {canDrain ? (
            <DropdownMenuPrimitive.Item
              className={MENU_ITEM_CLASS}
              disabled={isDrainPending}
              onSelect={() => actions.onDrainCapacity(group)}
            >
              <Droplets size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
              <span>Drain capacity</span>
            </DropdownMenuPrimitive.Item>
          ) : null}

          {draining && canUpdate ? (
            <DropdownMenuPrimitive.Item
              className={MENU_ITEM_CLASS}
              disabled={isDrainPending}
              onSelect={() => actions.onCancelDrain(group)}
            >
              <Droplets size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
              <span>Cancel drain</span>
            </DropdownMenuPrimitive.Item>
          ) : null}

          {rolloutActive && canUpdate && actions.onCancelRollout ? (
            <DropdownMenuPrimitive.Item
              className={MENU_DANGER_CLASS}
              disabled={isCancelRolloutPending}
              onSelect={() => actions.onCancelRollout?.(group)}
            >
              <XCircle size={14} strokeWidth={1.5} aria-hidden="true" />
              <span>Cancel rollout</span>
            </DropdownMenuPrimitive.Item>
          ) : null}

          {healCircuitOpen && canUpdate && actions.onResetHealCircuit ? (
            <DropdownMenuPrimitive.Item
              className={MENU_ITEM_CLASS}
              disabled={isResetHealCircuitPending}
              onSelect={() => actions.onResetHealCircuit?.(group)}
            >
              <RotateCcw size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
              <span>Reset heal circuit</span>
            </DropdownMenuPrimitive.Item>
          ) : null}

          <DropdownMenuPrimitive.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />

          <DropdownMenuPrimitive.Item
            className={MENU_ITEM_CLASS}
            disabled={!canUpdate}
            onSelect={() => actions.onEdit(group)}
          >
            <Pencil size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
            <span>Edit</span>
            {!canUpdate ? (
              <span className="ml-auto text-[0.75rem] text-[var(--ae-text-muted)]">No access</span>
            ) : null}
          </DropdownMenuPrimitive.Item>
          <DropdownMenuPrimitive.Item
            className={MENU_DANGER_CLASS}
            disabled={!canDelete}
            onSelect={() => actions.onDelete(group)}
          >
            <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>Delete</span>
            {!canDelete ? (
              <span className="ml-auto text-[0.75rem] text-[var(--ae-text-muted)]">No access</span>
            ) : null}
          </DropdownMenuPrimitive.Item>
        </DropdownMenuPrimitive.Content>
      </DropdownMenuPrimitive.Portal>
    </DropdownMenuPrimitive.Root>
  )
}
