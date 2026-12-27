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
import { useT } from '@/lib/i18n'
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
  canExecuteServers?: boolean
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
  canExecuteServers = true,
  actionBusyId,
  onServerAction,
  onRetry,
  onDeployServer,
}: DashboardServersLedgerProps) {
  const t = useT()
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
        {canExecuteServers && !provisioning && !isGroupManaged ? (
          <>
            {canStart ? (
              <ActionButton
                variant="ghost"
                size="sm"
                className="h-7 w-7 px-0"
                disabled={busy}
                title={t('dashboard.servers.action.start')}
                aria-label={`${t('dashboard.servers.action.start')} ${server.name}`}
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
                  title={t('dashboard.servers.action.stop')}
                  aria-label={`${t('dashboard.servers.action.stop')} ${server.name}`}
                  onClick={() => onServerAction(server.id, 'stop')}
                >
                  <Square size={14} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
                <ActionButton
                  variant="ghost"
                  size="sm"
                  className="h-7 w-7 px-0"
                  disabled={busy}
                  title={t('dashboard.servers.action.restart')}
                  aria-label={`${t('dashboard.servers.action.restart')} ${server.name}`}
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
          className="ae-row-action ae-hit-target inline-flex items-center px-2 py-1 text-[0.8125rem] whitespace-nowrap"
        >
          {isProblem ? t('dashboard.servers.action.inspect') : t('dashboard.servers.action.console')}
        </Link>
      </div>
    )
  }

  const columns = useMemo<LedgerColumn<NormalizedServer<CloudServer>>[]>(
    () => [
      {
        id: 'server',
        header: t('dashboard.servers.col.server'),
        render: (server) => {
          const nodeName = server.nodeId ? nodeNameById.get(server.nodeId) : undefined
          return (
            <div className="flex min-w-0 items-baseline gap-2">
              <Link
                href={`/servers/${server.id}`}
                className="truncate font-medium text-[var(--ae-text-primary)] hover:underline underline-offset-2"
              >
                {server.name}
              </Link>
              {nodeName ? (
                <span className="hidden truncate text-[0.75rem] text-[var(--ae-text-muted)] xl:inline">
                  {nodeName}
                </span>
              ) : null}
            </div>
          )
        },
      },
      {
        id: 'state',
        header: t('dashboard.servers.col.state'),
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
        header: t('dashboard.servers.col.players'),
        align: 'right',
        numeric: true,
        render: (server) => `${server.currentPlayers || 0} / ${server.maxPlayers || 0}`,
      },
      {
        id: 'memory',
        header: t('dashboard.servers.col.memory'),
        align: 'right',
        numeric: true,
        render: (server) => formatMemoryMiB(server.memory || 0),
      },
      {
        id: 'action',
        header: t('dashboard.servers.col.action'),
        align: 'right',
        render: (server) => renderRowActions(server),
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [actionBusyId, canExecuteServers, nodeNameById, onServerAction, t],
  )

  return (
    <section aria-label={t('dashboard.servers.title')} className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-baseline gap-2.5">
          <h2 className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
            {t('dashboard.servers.title')}
          </h2>
          {!isLoading && !isError ? (
            <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              {t('dashboard.servers.runningCount', { count: runningCount })}
            </span>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          {servers && servers.length > 0 ? (
            <Field
              value={filterText}
              onChange={(event) => setFilterText(event.target.value)}
              placeholder={t('dashboard.servers.filterPlaceholder')}
              aria-label={t('dashboard.servers.filterPlaceholder')}
              leadingAdornment={<Search size={14} strokeWidth={1.5} aria-hidden="true" />}
              wrapperClassName="w-44 sm:w-52"
              className="h-8 text-[0.8125rem]"
            />
          ) : null}

          <Link
            href="/servers"
            className="ae-row-action inline-flex items-center gap-1 whitespace-nowrap px-2 py-1 text-[0.8125rem]"
          >
            <span>{t('common.viewAll')}</span>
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
          title={t('dashboard.servers.loadErrorTitle')}
          description={error ? formatError(error, 'Unable to reach server inventory') : undefined}
          action={
            <ActionButton
              variant="secondary"
              size="sm"
              loading={isFetching}
              onClick={onRetry}
            >
              {t('common.retry')}
            </ActionButton>
          }
        />
      ) : !servers?.length ? (
        <EmptyView
          icon={Server}
          title={t('dashboard.servers.emptyTitle')}
          description={t('dashboard.servers.emptyDesc')}
          action={
            canCreateServers ? (
              <ActionButton variant="primary" size="sm" onClick={onDeployServer}>
                {t('dashboard.deployServer')}
              </ActionButton>
            ) : undefined
          }
        />
      ) : (
        <LedgerTable
          rows={filteredServers}
          columns={columns}
          caption={t('dashboard.servers.caption')}
          getRowKey={(server) => server.id}
          getRowStatus={mapServerStatusToLedgerStatus}
          getRowDegradedLabel={() => ''}
          emptyState={
            <EmptyView
              icon={Search}
              title={t('dashboard.servers.noMatchesTitle')}
              description={t('dashboard.servers.noMatchesDesc')}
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
                      className="block truncate text-[0.9375rem] font-medium text-[var(--ae-text-primary)]"
                    >
                      {server.name}
                    </Link>
                    {nodeName ? (
                      <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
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
                  <div className="flex items-center gap-3 text-[0.8125rem] tabular-nums text-[var(--ae-text-secondary)]">
                    <span>
                      {server.currentPlayers || 0} / {server.maxPlayers || 0}{' '}
                      {t('dashboard.servers.playersUnit')}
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
