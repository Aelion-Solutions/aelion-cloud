'use client'

import { useMemo } from 'react'
import { LedgerTable, StatusMark, Tag, type LedgerColumn } from '@/ui'
import { ShieldAlert } from 'lucide-react'
import {
  formatGroupMemory,
  formatGroupScalingBounds,
  groupBadgeTone,
  groupRowStatus,
  hasNoRunningServer,
  isGroupAutoscaled,
  isGroupCapacityDraining,
  isGroupHealCircuitOpen,
  normalizeGroupStatus,
  unhealthyMembersLabel,
  type GroupListItem,
} from './group-helpers'
import { GroupRowActionsMenu, type GroupListTableOptions } from './group-list-table-row'

interface GroupListTableProps {
  groups: GroupListItem[]
  options: GroupListTableOptions
}

function capitalizeWord(word: string): string {
  if (!word) return word
  return word.charAt(0).toUpperCase() + word.slice(1)
}

export function GroupListTable({ groups, options }: GroupListTableProps) {
  const columns = useMemo<LedgerColumn<GroupListItem>[]>(
    () => [
      {
        id: 'name',
        header: 'Group',
        render: (group) => (
          <div className="min-w-0">
            <p className="truncate font-medium text-[var(--ae-text-primary)]">{group.name}</p>
            {group.description ? (
              <p className="max-w-[240px] truncate text-[0.75rem] text-[var(--ae-text-muted)]">
                {group.description}
              </p>
            ) : null}
          </div>
        ),
      },
      {
        id: 'state',
        header: 'State',
        render: (group) => {
          const status = normalizeGroupStatus(group.status)
          const draining = isGroupCapacityDraining(group)
          const noRunningServer = hasNoRunningServer(
            group,
            options.getServerCount(group.id),
            options.getRunningCount?.(group.id),
          )
          const healCircuitOpen = isGroupHealCircuitOpen(group)
          const unhealthyLabel = unhealthyMembersLabel(options.getUnhealthyCount(group.id))
          const errorMessage = status === 'error' ? group.scaling?.lastScaleEvent?.message : undefined

          // Keep row badges crisp (max 2 high-signal tags per row).
          const statusLabel = capitalizeWord(status)
          const secondaryTag = healCircuitOpen ? (
            <Tag tone="warn">
              <ShieldAlert size={12} strokeWidth={1.5} aria-hidden="true" />
              Heal circuit open
            </Tag>
          ) : draining ? (
            <Tag tone="warn">Draining</Tag>
          ) : unhealthyLabel ? (
            <Tag tone="fault">{unhealthyLabel}</Tag>
          ) : noRunningServer ? (
            <Tag tone="warn">No server running</Tag>
          ) : null

          return (
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-1.5">
                <StatusMark
                  tone={groupBadgeTone(group, options.getUnhealthyCount(group.id), noRunningServer)}
                  label={statusLabel}
                  title={errorMessage}
                />
                {secondaryTag}
              </div>
              {errorMessage ? (
                <p
                  className="max-w-[240px] line-clamp-2 text-[0.75rem] text-[var(--ae-status-fault)]"
                  title={errorMessage}
                >
                  {errorMessage}
                </p>
              ) : null}
            </div>
          )
        },
      },
      {
        id: 'mode',
        header: 'Mode',
        className: 'hidden sm:table-cell',
        render: (group) => (
          <span className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            {isGroupAutoscaled(group) ? 'Autoscaled' : 'Manual'}
          </span>
        ),
      },
      {
        id: 'template',
        header: 'Template',
        className: 'hidden md:table-cell',
        render: (group) => (
          <span
            className="block max-w-[160px] truncate text-[0.8125rem] text-[var(--ae-text-secondary)]"
            title={group.template?.name}
          >
            {group.template?.name || 'None'}
          </span>
        ),
      },
      {
        id: 'servers',
        header: 'Servers',
        align: 'right',
        numeric: true,
        render: (group) => {
          const count = options.getServerCount(group.id)
          const unhealthy = options.getUnhealthyCount(group.id)
          return (
            <span className="inline-flex items-center justify-end gap-1.5">
              <span className="font-medium text-[var(--ae-text-primary)]">{count}</span>
              {unhealthy > 0 ? (
                <span className="text-[0.75rem] text-[var(--ae-status-fault)]">
                  ({unhealthyMembersLabel(unhealthy)})
                </span>
              ) : null}
            </span>
          )
        },
      },
      {
        id: 'scaling',
        header: 'Scaling',
        align: 'right',
        numeric: true,
        className: 'hidden lg:table-cell',
        render: (group) => (
          <span className="text-[var(--ae-text-secondary)]">{formatGroupScalingBounds(group)}</span>
        ),
      },
      {
        id: 'memory',
        header: 'Memory',
        align: 'right',
        numeric: true,
        className: 'hidden xl:table-cell',
        render: (group) => (
          <span className="text-[var(--ae-text-secondary)]">{formatGroupMemory(group)}</span>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        className: 'w-14',
        render: (group) => <GroupRowActionsMenu group={group} options={options} />,
      },
    ],
    [options],
  )

  return (
    <LedgerTable
      caption="Game server groups"
      rows={groups}
      columns={columns}
      getRowKey={(group) => group.id}
      getRowStatus={(group) => 
        groupRowStatus(
          group,
          options.getUnhealthyCount(group.id),
          hasNoRunningServer(
            group,
            options.getServerCount(group.id),
            options.getRunningCount?.(group.id),
          ),
        )
      }
      getRowDegradedLabel={(group) => {
        if (normalizeGroupStatus(group.status) === 'error') return 'Fault'
        if (isGroupCapacityDraining(group)) return 'Drain'
        return undefined
      }}
    />
  )
}
