'use client'

import { useMemo, useState } from 'react'
import Link from 'next/link'
import {
  ArrowRight,
  Play,
  RotateCcw,
  Search,
  Server,
  Square,
} from 'lucide-react'
import {
  ServerManagementType,
  ServerStatus,
  formatServerStatusLabel,
  isProvisioningServerStatus,
  type Server as CloudServer,
} from '@aelion/shared'
import {
  ActionButton,
  EmptyView,
  Field,
  InlineNotice,
  LedgerTable,
  SkeletonBlock,
  StatusMark,
  type LedgerColumn,
} from '@/ui'
import { formatError } from '@/lib/format-error'
import { formatMemoryMiB } from '@/lib/format-memory'
import {
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  type NormalizedServer,
} from '@/lib/server-normalize'
import {
  mapServerStatusToLedgerStatus,
  mapServerStatusToTone,
  PROBLEM_SERVER_STATUSES,
  rankServerForOverview,
} from './dashboard-helpers'

export interface DashboardServersLedgerProps {
  servers?: NormalizedServer<CloudServer>[]
  runningCount: number
  nodeNameById: Map<string, string>
  isLoading: boolean
  isError: boolean
  error?: unknown
  isFetching: boolean
  canCreateServers: boolean
  actionBusyId: string | null
  onServerAction: (serverId: string, action: 'start' | 'stop' | 'restart') => void
  onRetry: () => void
  onDeployServer: () => void
}

export function DashboardServersLedger({
  servers,
  runningCount,
  nodeNameById,
  isLoading,
  isError,
  error,
  isFetching,
  canCreateServers,
  actionBusyId,
  onServerAction,
  onRetry,
  onDeployServer,
}: DashboardServersLedgerProps) {
  const [filterText, setFilterText] = useState('')

  const filteredServers = useMemo(() => {
    if (!servers?.length) return []
    const needle = filterText.trim().toLowerCase()
    const matching = needle
      ? servers.filter((server) => {
          const nodeName = server.nodeId ? nodeNameById.get(server.nodeId) ?? '' : ''
          return (
            server.name.toLowerCase().includes(needle)
            || nodeName.toLowerCase().includes(needle)
          )
        })
      : servers

    return [...matching]
      .sort((a, b) => {
        const rankDiff = rankServerForOverview(a) - rankServerForOverview(b)
        if (rankDiff !== 0) return rankDiff
        return (b.currentPlayers || 0) - (a.currentPlayers || 0)
      })
      .slice(0, 10)
  }, [filterText, nodeNameById, servers])

  const renderRowActions = (server: NormalizedServer<CloudServer>) => {
    const status = getServerDisplayStatus(server)
    const statusRaw = getServerDisplayStatusRaw(server)
    const provisioning = isProvisioningServerStatus(status, statusRaw)
    const isGroupManaged = server.managementType === ServerManagementType.GROUP
    const busy = actionBusyId === server.id
    const isProblem = PROBLEM_SERVER_STATUSES.has(status)
    const canStart =
      status === ServerStatus.STOPPED
      || status === ServerStatus.CRASHED
      || status === ServerStatus.ERROR
    const canStopOrRestart = status === ServerStatus.RUNNING

    return (
      <div className="inline-flex items-center justify-end gap-1">
        {!provisioning && !isGroupManaged ? (
          <>
            {canStart ? (
              <ActionButton
                variant="ghost"
                size="sm"
                className="h-7 w-7 px-0"
                disabled={busy}
                title="Start"
                aria-label={`Start ${server.name}`}
                onClick={() => onServerAction(server.id, 'start')}
              >
                <Play size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            ) : null}
            {canStopOrRestart ? (
              <>
                <ActionButton
                  variant="ghost"
                  size="sm"
                  className="h-7 w-7 px-0"
                  disabled={busy}
                  title="Stop"
                  aria-label={`Stop ${server.name}`}
                  onClick={() => onServerAction(server.id, 'stop')}
                >
                  <Square size={14} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
                <ActionButton
                  variant="ghost"
                  size="sm"
                  className="h-7 w-7 px-0"
                  disabled={busy}
                  title="Restart"
                  aria-label={`Restart ${server.name}`}
                  onClick={() => onServerAction(server.id, 'restart')}
                >
                  <RotateCcw size={14} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
              </>
            ) : null}
          </>
        ) : null}

        <Link
          href={`/servers/${server.id}`}
          className="ae-row-action ae-hit-target inline-flex items-center px-2 py-1 text-[0.8125rem]"
        >
          {isProblem ? 'Inspect' : 'Console'}
        </Link>
      </div>
    )
  }

  const columns = useMemo<LedgerColumn<NormalizedServer<CloudServer>>[]>(
    () => [
      {
        id: 'server',
        header: 'Server',
        render: (server) => {
          const nodeName = server.nodeId ? nodeNameById.get(server.nodeId) : undefined
          return (
            <div className="flex min-w-0 items-baseline gap-2">
              <Link
                href={`/servers/${server.id}`}
                className="truncate font-mono font-medium text-[var(--ae-text-primary)] hover:underline underline-offset-2"
              >
                {server.name}
              </Link>
              {nodeName ? (
                <span className="hidden truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)] xl:inline">
                  {nodeName}
                </span>
              ) : null}
            </div>
          )
        },
      },
      {
        id: 'state',
        header: 'State',
        render: (server) => {
          const status = getServerDisplayStatus(server)
          const statusRaw = getServerDisplayStatusRaw(server)
          return (
            <StatusMark
              variant="tag"
              tone={mapServerStatusToTone(server)}
              label={formatServerStatusLabel(statusRaw ?? status)}
            />
          )
        },
      },
      {
        id: 'players',
        header: 'Players',
        align: 'right',
        numeric: true,
        render: (server) => `${server.currentPlayers || 0} / ${server.maxPlayers || 0}`,
      },
      {
        id: 'memory',
        header: 'Memory',
        align: 'right',
        numeric: true,
        render: (server) => formatMemoryMiB(server.memory || 0),
      },
      {
        id: 'action',
        header: 'Action',
        align: 'right',
        render: (server) => renderRowActions(server),
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [actionBusyId, nodeNameById, onServerAction],
  )

  return (
    <section aria-label="Active servers" className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-baseline gap-2.5">
          <h2 className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
            Active servers
          </h2>
          {!isLoading && !isError ? (
            <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              {runningCount} running
            </span>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          {servers && servers.length > 0 ? (
            <Field
              value={filterText}
              onChange={(event) => setFilterText(event.target.value)}
              placeholder="Filter servers"
              aria-label="Filter servers"
              leadingAdornment={<Search size={14} strokeWidth={1.5} aria-hidden="true" />}
              wrapperClassName="w-44 sm:w-52"
              className="h-8 text-[0.8125rem]"
            />
          ) : null}

          <Link
            href="/servers"
            className="ae-row-action inline-flex items-center gap-1 px-2 py-1 text-[0.8125rem]"
          >
            <span>View all</span>
            <ArrowRight size={14} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </div>
      </div>

      {isLoading ? (
        <div className="space-y-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
          <SkeletonBlock className="h-9 w-full" radius="xs" />
          <SkeletonBlock className="h-9 w-full" radius="xs" />
          <SkeletonBlock className="h-9 w-full" radius="xs" />
        </div>
      ) : isError ? (
        <InlineNotice
          tone="fault"
          title="Failed to load servers"
          description={error ? formatError(error, 'Unable to reach server inventory') : undefined}
          action={
            <ActionButton
              variant="secondary"
              size="sm"
              loading={isFetching}
              onClick={onRetry}
            >
              Retry
            </ActionButton>
          }
        />
      ) : !servers?.length ? (
        <EmptyView
          icon={Server}
          title="No servers yet"
          description="Deploy a server to start tracking live fleet telemetry"
          action={
            canCreateServers ? (
              <ActionButton variant="primary" size="sm" onClick={onDeployServer}>
                Deploy server
              </ActionButton>
            ) : undefined
          }
        />
      ) : (
        <LedgerTable
          rows={filteredServers}
          columns={columns}
          caption="Active servers overview"
          getRowKey={(server) => server.id}
          getRowStatus={mapServerStatusToLedgerStatus}
          getRowDegradedLabel={() => ''}
          emptyState={
            <EmptyView
              icon={Search}
              title="No matching servers"
              description="Adjust the filter to see active servers"
            />
          }
          renderMobileCard={(server) => {
            const status = getServerDisplayStatus(server)
            const statusRaw = getServerDisplayStatusRaw(server)
            const nodeName = server.nodeId ? nodeNameById.get(server.nodeId) : undefined
            return (
              <div className="space-y-2.5">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <Link
                      href={`/servers/${server.id}`}
                      className="block truncate font-mono text-[0.9375rem] font-medium text-[var(--ae-text-primary)]"
                    >
                      {server.name}
                    </Link>
                    {nodeName ? (
                      <p className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                        {nodeName}
                      </p>
                    ) : null}
                  </div>
                  <StatusMark
                    variant="tag"
                    tone={mapServerStatusToTone(server)}
                    label={formatServerStatusLabel(statusRaw ?? status)}
                  />
                </div>

                <div className="flex items-center justify-between gap-3">
                  <div className="flex items-center gap-3 font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-secondary)]">
                    <span>
                      {server.currentPlayers || 0} / {server.maxPlayers || 0} players
                    </span>
                    <span>{formatMemoryMiB(server.memory || 0)}</span>
                  </div>
                  {renderRowActions(server)}
                </div>
              </div>
            )
          }}
        />
      )}
    </section>
  )
}
