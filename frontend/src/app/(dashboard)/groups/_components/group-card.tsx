'use client'

import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
import {
  ActionButton,
  Divider,
  InlineNotice,
  Sightline,
  Tag,
  VantageTooltip,
  type TagTone,
} from '@/ui'
import { ResourceTagEditor } from '@/components/tags/resource-tag-editor'
import { usePermission } from '@/hooks/use-permission'
import {
  MoreVertical,
  Server,
  ArrowUpDown,
  FileBox,
  Gauge,
  Clock,
  Pause,
  Play,
  Puzzle,
  Activity,
  CloudUpload,
  Users,
  Droplets,
  RotateCcw,
  ShieldAlert,
  XCircle,
  MemoryStick,
} from 'lucide-react'
import {
  formatGroupMemory,
  formatGroupScalingBounds,
  formatScaleEventTime,
  formatScalingMetric,
  getLastScaleEvent,
  groupBadgeTone,
  groupRowStatus,
  hasNoRunningServer,
  isGroupAutoscaled,
  isGroupCapacityDraining,
  isGroupHealCircuitOpen,
  normalizeGroupStatus,
  scaleActionLabel,
  unhealthyMembersLabel,
  type GroupListItem,
} from './group-helpers'

function nodeSyncTone(status: string): TagTone {
  switch (status) {
    case 'synced':
      return 'live'
    case 'syncing':
      return 'active'
    case 'outdated':
      return 'warn'
    case 'error':
      return 'fault'
    default:
      return 'neutral'
  }
}

function capitalizeWord(word: string): string {
  if (!word) return word
  return word.charAt(0).toUpperCase() + word.slice(1)
}

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const MENU_DANGER_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-status-fault)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-status-fault-soft)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

export interface GroupCardActions {
  onAccess: () => void
  onModules: () => void
  onEdit: () => void
  onDelete: () => void
  onViewServers: () => void
  onToggleScaling: (resume: boolean) => void
  onSyncTemplate: () => void
  onRollout: (mode: 'gradual' | 'full') => void
  onCancelRollout?: () => void
  onResetHealCircuit?: () => void
  onDrainCapacity: () => void
  onCancelDrain: () => void
}

export interface GroupCardOptions {
  serverCount: number
  unhealthyCount: number
  /** Undefined until the server list is loaded. */
  runningCount?: number
  canUpdate: boolean
  canDelete: boolean
  isToggleScalingPending: boolean
  isSyncTemplatePending: boolean
  isDrainPending: boolean
  isCancelRolloutPending?: boolean
  isResetHealCircuitPending?: boolean
  actions: GroupCardActions
}

export interface GroupCardProps {
  group: GroupListItem
  options: GroupCardOptions
}

export function GroupCard({ group, options }: GroupCardProps) {
  const { checkPermission } = usePermission()
  const canEditTags = checkPermission('tags.update')
  const {
    serverCount,
    unhealthyCount,
    runningCount,
    canUpdate,
    canDelete,
    isToggleScalingPending,
    isSyncTemplatePending,
    isDrainPending,
    isCancelRolloutPending = false,
    isResetHealCircuitPending = false,
    actions: {
      onAccess,
      onModules,
      onEdit,
      onDelete,
      onViewServers,
      onToggleScaling,
      onSyncTemplate,
      onRollout,
      onCancelRollout,
      onResetHealCircuit,
      onDrainCapacity,
      onCancelDrain,
    },
  } = options

  const status = normalizeGroupStatus(group.status)
  const noRunningServer = hasNoRunningServer(group, serverCount, runningCount)
  const rowStatus = groupRowStatus(group, unhealthyCount, noRunningServer)
  const autoscaled = isGroupAutoscaled(group)
  const draining = isGroupCapacityDraining(group)
  const healCircuitOpen = isGroupHealCircuitOpen(group)
  const rolloutStopped = healCircuitOpen && group.templateDrift?.rolloutMode === 'gradual'
  const lastScaleEvent = getLastScaleEvent(group)
  const unhealthyLabel = unhealthyMembersLabel(unhealthyCount)
  const noOldServers = serverCount > 0 && group.templateDrift?.staleServerCount === 0
  const canDrain = canUpdate && status === 'paused' && !draining && serverCount > 0
  const showResume = status === 'paused' || group.scaling?.enabled === false

  const primaryBadgeTone: TagTone = groupBadgeTone(group, unhealthyCount, noRunningServer)

  // Max 2 concise semantic tags in the header to prevent pill overload.
  const secondaryBadge = healCircuitOpen ? (
    <Tag tone="warn">
      <ShieldAlert size={12} strokeWidth={1.5} aria-hidden="true" />
      Heal circuit open
    </Tag>
  ) : draining ? (
    <Tag tone="warn">
      <Droplets size={12} strokeWidth={1.5} aria-hidden="true" />
      Draining capacity
    </Tag>
  ) : unhealthyLabel ? (
    <Tag tone="fault">{unhealthyLabel}</Tag>
  ) : noRunningServer ? (
    <Tag tone="warn">No server running</Tag>
  ) : null

  return (
    <article
      data-slot="group-card"
      className="flex flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
    >
      {/* Header row with inset left 2px status-colored indicator bar */}
      <div className="ae-status-row relative border-b border-[var(--ae-border-subtle)] py-3.5 pl-6 pr-4">
        <Sightline orientation="status-line" tone={rowStatus} />
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="truncate text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                {group.name}
              </h2>
              <Tag
                tone={primaryBadgeTone}
                title={
                  status === 'error' && lastScaleEvent?.message
                    ? lastScaleEvent.message
                    : undefined
                }
              >
                {capitalizeWord(status)}
              </Tag>
              {secondaryBadge}
            </div>
            <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[0.75rem] text-[var(--ae-text-muted)]">
              <span>{autoscaled ? 'Autoscaled' : 'Manual'}</span>
              {group.description ? (
                <>
                  <span aria-hidden="true">·</span>
                  <span className="truncate text-[var(--ae-text-secondary)]">{group.description}</span>
                </>
              ) : null}
            </div>
          </div>

          <DropdownMenuPrimitive.Root>
            <DropdownMenuPrimitive.Trigger asChild>
              <ActionButton
                variant="ghost"
                size="icon"
                aria-label="Group actions"
                className="h-8 w-8 shrink-0"
              >
                <MoreVertical size={15} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            </DropdownMenuPrimitive.Trigger>
            <DropdownMenuPrimitive.Portal>
              <DropdownMenuPrimitive.Content
                align="end"
                sideOffset={4}
                className="z-50 min-w-[168px] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-lg outline-none"
              >
                <DropdownMenuPrimitive.Item className={MENU_ITEM_CLASS} onSelect={onAccess}>
                  <Users size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
                  <span>Members</span>
                </DropdownMenuPrimitive.Item>
                <DropdownMenuPrimitive.Item className={MENU_ITEM_CLASS} onSelect={onModules}>
                  <Puzzle size={14} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
                  <span>Modules</span>
                </DropdownMenuPrimitive.Item>
                <DropdownMenuPrimitive.Item
                  className={MENU_ITEM_CLASS}
                  disabled={!canUpdate}
                  onSelect={onEdit}
                >
                  <span>Edit</span>
                  {!canUpdate ? (
                    <span className="ml-auto text-[0.75rem] text-[var(--ae-text-muted)]">
                      No access
                    </span>
                  ) : null}
                </DropdownMenuPrimitive.Item>
                <DropdownMenuPrimitive.Item className={MENU_ITEM_CLASS} onSelect={onViewServers}>
                  <span>View servers</span>
                </DropdownMenuPrimitive.Item>
                <DropdownMenuPrimitive.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />
                <DropdownMenuPrimitive.Item
                  className={MENU_DANGER_CLASS}
                  disabled={!canDelete}
                  onSelect={onDelete}
                >
                  <span>Delete</span>
                  {!canDelete ? (
                    <span className="ml-auto text-[0.75rem] text-[var(--ae-text-muted)]">
                      No access
                    </span>
                  ) : null}
                </DropdownMenuPrimitive.Item>
              </DropdownMenuPrimitive.Content>
            </DropdownMenuPrimitive.Portal>
          </DropdownMenuPrimitive.Root>
        </div>

        <div className="mt-2.5">
          <ResourceTagEditor resourceType="groups" resourceId={group.id} canEdit={canEditTags} />
        </div>
      </div>

      {/* Operational notices (surfaced only when degraded / active) */}
      {(group.templateDrift?.templateEmpty ||
        (group.templateSync && !group.templateSync.ready) ||
        (group.templateDrift?.detected && !group.templateDrift.rolloutActive) ||
        healCircuitOpen ||
        group.templateDrift?.rolloutActive) ? (
        <div className="space-y-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3">
          {group.templateDrift?.templateEmpty ? (
            <InlineNotice
              tone="fault"
              title="Template has no files"
              description="Upload files before rollout or provisioning"
            />
          ) : null}

          {group.templateSync && !group.templateSync.ready ? (
            <div className="space-y-2">
              <InlineNotice
                tone="active"
                title={`Template must be synced to ${group.templateSync.requiredNodeIds.length} node(s) before rollout`}
                action={
                  canUpdate ? (
                    <ActionButton
                      variant="secondary"
                      size="sm"
                      loading={isSyncTemplatePending}
                      leadingIcon={<CloudUpload size={13} strokeWidth={1.5} />}
                      onClick={onSyncTemplate}
                    >
                      Sync template to nodes
                    </ActionButton>
                  ) : undefined
                }
              />
              {group.templateSync.nodes.length > 0 ? (
                <div className="overflow-x-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
                  <table className="w-full border-collapse text-left text-[0.75rem]">
                    <thead>
                      <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] text-[var(--ae-text-muted)]">
                        <th className="px-2.5 py-1.5 font-medium">Node</th>
                        <th className="px-2.5 py-1.5 font-medium">Status</th>
                        <th className="hidden px-2.5 py-1.5 text-right font-medium sm:table-cell">
                          Progress
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--ae-border-subtle)]">
                      {group.templateSync.nodes.map((node) => (
                        <tr key={node.nodeId}>
                          <td className="px-2.5 py-1.5 text-[var(--ae-text-primary)]">
                            <span className="font-medium">{node.nodeName}</span>
                            {node.error ? (
                              <p className="mt-0.5 line-clamp-2 text-[var(--ae-status-fault)]">
                                {node.error}
                              </p>
                            ) : null}
                          </td>
                          <td className="px-2.5 py-1.5">
                            <Tag tone={nodeSyncTone(node.status)}>
                              {capitalizeWord(node.status)}
                            </Tag>
                          </td>
                          <td className="hidden px-2.5 py-1.5 text-right font-mono tabular-nums text-[var(--ae-text-muted)] sm:table-cell">
                            {node.status === 'syncing' && node.progress != null
                              ? `${node.progress}%`
                              : '—'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : null}
            </div>
          ) : null}

          {group.templateDrift?.detected && !group.templateDrift.rolloutActive ? (
            <InlineNotice
              tone="warn"
              title={`Template updated (rev ${group.templateDrift.deployedRevision} → ${group.templateDrift.currentRevision})`}
              description={
                noOldServers
                  ? 'No server runs an older version. Roll out so that new servers use it too'
                  : 'Choose a rollout strategy'
              }
              action={
                canUpdate ? (
                  <div className="flex flex-wrap gap-1.5">
                    <ActionButton
                      variant="secondary"
                      size="sm"
                      disabled={group.templateSync != null && !group.templateSync.ready}
                      onClick={() => onRollout('gradual')}
                    >
                      Gradual rollout
                    </ActionButton>
                    {noOldServers ? null : (
                      <ActionButton
                        variant="danger-outline"
                        size="sm"
                        disabled={group.templateSync != null && !group.templateSync.ready}
                        onClick={() => onRollout('full')}
                      >
                        Full rollout
                      </ActionButton>
                    )}
                  </div>
                ) : undefined
              }
            />
          ) : null}

          {healCircuitOpen ? (
            <InlineNotice
              tone="warn"
              title="Automatic replacement stopped"
              description={
                lastScaleEvent?.action === 'error'
                  ? lastScaleEvent.message
                  : 'New servers kept failing. Fix the template or plugins, then reset'
              }
              action={
                canUpdate && onResetHealCircuit ? (
                  <ActionButton
                    variant="secondary"
                    size="sm"
                    loading={isResetHealCircuitPending}
                    leadingIcon={<RotateCcw size={13} strokeWidth={1.5} />}
                    onClick={onResetHealCircuit}
                  >
                    Reset heal circuit
                  </ActionButton>
                ) : undefined
              }
            />
          ) : null}

          {group.templateDrift?.rolloutActive ? (
            <InlineNotice
              tone={rolloutStopped ? 'warn' : 'active'}
              title={
                rolloutStopped
                  ? `Template rollout stopped (${group.templateDrift.rolloutMode})`
                  : `Template rollout in progress (${group.templateDrift.rolloutMode})`
              }
              description={`${group.templateDrift.staleServerCount} server(s) still on the old version`}
              action={
                <div className="flex flex-wrap items-center gap-1.5">
                  <ActionButton variant="ghost" size="sm" onClick={onViewServers}>
                    View servers
                  </ActionButton>
                  {canUpdate && onCancelRollout ? (
                    <ActionButton
                      variant="danger-outline"
                      size="sm"
                      loading={isCancelRolloutPending}
                      leadingIcon={<XCircle size={13} strokeWidth={1.5} />}
                      onClick={onCancelRollout}
                    >
                      Cancel rollout
                    </ActionButton>
                  ) : null}
                </div>
              }
            />
          ) : null}
        </div>
      ) : null}

      {/* Core tabular metrics */}
      <div className="flex flex-1 flex-col gap-3.5 px-4 py-3.5">
        {group.templateDrift ? (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-border-subtle)] pb-2.5 text-[0.75rem]">
            <span className="text-[var(--ae-text-muted)]">Template revision</span>
            <div className="flex flex-wrap items-center gap-2 font-mono tabular-nums text-[var(--ae-text-secondary)]">
              <span>
                rev {group.templateDrift.deployedRevision}
                {group.templateDrift.deployedRevision !== group.templateDrift.currentRevision
                  ? ` → ${group.templateDrift.currentRevision}`
                  : ''}
              </span>
              {group.templateSync ? (
                <span
                  className={
                    group.templateSync.ready
                      ? 'text-[var(--ae-status-live)]'
                      : 'text-[var(--ae-status-warn)]'
                  }
                >
                  {group.templateSync.ready ? 'Nodes synced' : 'Sync pending'}
                </span>
              ) : null}
              {(group.templateDrift.staleServerCount ?? 0) > 0 ? (
                <span className="text-[var(--ae-status-warn)]">
                  {group.templateDrift.staleServerCount} on an old version
                </span>
              ) : null}
            </div>
          </div>
        ) : null}

        <dl className="grid grid-cols-3 gap-2 text-[0.8125rem]">
          <div className="rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-2">
            <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
              <Server size={12} strokeWidth={1.5} aria-hidden="true" />
              <span>Servers</span>
            </dt>
            <dd className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
              {runningCount !== undefined && runningCount !== serverCount
                ? `${runningCount}/${serverCount} running`
                : serverCount}
              {unhealthyCount > 0 ? (
                <span className="ml-1 text-[0.75rem] text-[var(--ae-status-fault)]">
                  ({unhealthyLabel})
                </span>
              ) : null}
            </dd>
          </div>

          <div className="rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-2">
            <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
              <MemoryStick size={12} strokeWidth={1.5} aria-hidden="true" />
              <span>Memory</span>
            </dt>
            <dd className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
              {formatGroupMemory(group)}
            </dd>
          </div>

          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-2">
            <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
              <FileBox size={12} strokeWidth={1.5} aria-hidden="true" />
              <span>Template</span>
            </dt>
            <dd
              className="mt-0.5 truncate font-medium text-[var(--ae-text-primary)]"
              title={group.template?.name}
            >
              {group.template?.name || 'None'}
            </dd>
          </div>
        </dl>

        <Divider />

        {group.scaling?.enabled ? (
          <div className="space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                Auto-scaling
              </span>
              {canUpdate ? (
                <div className="flex items-center gap-1.5">
                  {draining ? (
                    <ActionButton
                      variant="secondary"
                      size="sm"
                      loading={isDrainPending}
                      leadingIcon={<Droplets size={13} strokeWidth={1.5} />}
                      onClick={onCancelDrain}
                    >
                      Cancel drain
                    </ActionButton>
                  ) : canDrain ? (
                    <ActionButton
                      variant="secondary"
                      size="sm"
                      disabled={isDrainPending}
                      leadingIcon={<Droplets size={13} strokeWidth={1.5} />}
                      onClick={onDrainCapacity}
                    >
                      Drain capacity
                    </ActionButton>
                  ) : null}

                  {showResume && draining ? (
                    <VantageTooltip content="Cancel capacity drain before resuming">
                      <span className="inline-flex">
                        <ActionButton
                          variant="secondary"
                          size="sm"
                          disabled
                          leadingIcon={<Play size={13} strokeWidth={1.5} />}
                        >
                          Resume
                        </ActionButton>
                      </span>
                    </VantageTooltip>
                  ) : (
                    <ActionButton
                      variant="secondary"
                      size="sm"
                      disabled={isToggleScalingPending || (showResume && draining)}
                      leadingIcon={
                        showResume ? (
                          <Play size={13} strokeWidth={1.5} />
                        ) : (
                          <Pause size={13} strokeWidth={1.5} />
                        )
                      }
                      onClick={() => onToggleScaling(showResume)}
                    >
                      {showResume ? 'Resume' : 'Pause'}
                    </ActionButton>
                  )}
                </div>
              ) : null}
            </div>

            <div className="space-y-1.5 text-[0.8125rem]">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-1.5 text-[var(--ae-text-muted)]">
                  <ArrowUpDown size={13} strokeWidth={1.5} aria-hidden="true" />
                  <span>Instances</span>
                </span>
                <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                  {formatGroupScalingBounds(group)}
                </span>
              </div>

              <div className="flex items-center justify-between">
                <span className="flex items-center gap-1.5 text-[var(--ae-text-muted)]">
                  <Gauge size={13} strokeWidth={1.5} aria-hidden="true" />
                  <span>Metric</span>
                </span>
                <span className="capitalize text-[var(--ae-text-primary)]">
                  {formatScalingMetric(group.scaling?.scalingMetric)}
                </span>
              </div>
            </div>

            <div className="grid grid-cols-2 gap-2 text-[0.75rem]">
              <div className="flex items-center justify-between rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-1.5">
                <span className="text-[var(--ae-text-muted)]">Scale up</span>
                <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                  {group.scaling.scaleUpThreshold ?? 80}%
                </span>
              </div>
              <div className="flex items-center justify-between rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-1.5">
                <span className="text-[var(--ae-text-muted)]">Scale down</span>
                <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                  {group.scaling.scaleDownThreshold ?? 20}%
                </span>
              </div>
            </div>

            <div className="flex items-center justify-between font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              <span className="flex items-center gap-1">
                <Clock size={12} strokeWidth={1.5} aria-hidden="true" />
                <span>Eval {group.scaling.evaluationPeriod ?? 120}s</span>
              </span>
              <span>Cooldown {group.scaling.cooldownPeriod ?? 300}s</span>
            </div>

            {lastScaleEvent ? (
              <div
                className={
                  lastScaleEvent.action === 'error'
                    ? 'space-y-1 rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] p-2.5 text-[0.75rem]'
                    : 'space-y-1 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/60 p-2.5 text-[0.75rem]'
                }
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="flex items-center gap-1.5 font-medium capitalize text-[var(--ae-text-primary)]">
                    <Activity size={12} strokeWidth={1.5} aria-hidden="true" />
                    <span>{scaleActionLabel(lastScaleEvent.action)}</span>
                  </span>
                  <span className="shrink-0 font-mono tabular-nums text-[var(--ae-text-muted)]">
                    {formatScaleEventTime(lastScaleEvent.at)}
                  </span>
                </div>
                <p className="leading-relaxed text-[var(--ae-text-secondary)]">
                  {lastScaleEvent.message}
                </p>
                {(lastScaleEvent.currentInstances != null ||
                  lastScaleEvent.utilization != null) ? (
                  <div className="flex flex-wrap gap-x-3 gap-y-1 font-mono tabular-nums text-[var(--ae-text-muted)]">
                    {lastScaleEvent.utilization != null ? (
                      <span>Utilization {lastScaleEvent.utilization}%</span>
                    ) : null}
                    {lastScaleEvent.currentInstances != null ? (
                      <span>
                        Instances {lastScaleEvent.currentInstances}
                        {lastScaleEvent.desiredInstances != null
                          ? ` → ${lastScaleEvent.desiredInstances}`
                          : ''}
                      </span>
                    ) : null}
                  </div>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : (
          <div className="flex items-center justify-between gap-2 text-[0.8125rem] text-[var(--ae-text-muted)]">
            <span className="flex items-center gap-1.5">
              <ArrowUpDown size={13} strokeWidth={1.5} aria-hidden="true" />
              <span>Auto-scaling disabled</span>
            </span>
            {canUpdate && (draining || canDrain) ? (
              <ActionButton
                variant="secondary"
                size="sm"
                loading={isDrainPending}
                leadingIcon={<Droplets size={13} strokeWidth={1.5} />}
                onClick={draining ? onCancelDrain : onDrainCapacity}
              >
                {draining ? 'Cancel drain' : 'Drain capacity'}
              </ActionButton>
            ) : null}
          </div>
        )}
      </div>
    </article>
  )
}
