'use client'

import { Suspense, useMemo, useState } from 'react'
import Link from 'next/link'
import { useSearchParams } from 'next/navigation'
import { useQuery } from '@tanstack/react-query'
import type { ApiResponse, Server as CloudServer, ServerGroup as CloudGroup } from '@aelion/shared'
import {
  Activity,
  AlertCircle,
  ArrowRightLeft,
  Check,
  Clock,
  Copy,
  Gamepad2,
  Layers,
  Network,
  Search,
  Server,
  UserX,
  X,
} from 'lucide-react'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { usePermission } from '@/hooks/use-permission'
import {
  ForbiddenState,
  getRequestIdFromError,
  isForbiddenError,
  isNotFoundError,
} from '@/components/forbidden-state'
import { RefreshButton } from '@/components/refresh-button'
import {
  ActionButton,
  EmptyView,
  Field,
  LedgerTable,
  PageBand,
  PlayerHead,
  SelectField,
  SkeletonBlock,
  StatusMark,
  Tag,
  type LedgerColumn,
} from '@/ui'
import type { LivePlayer, LivePlayersResponse } from '@/types/api-responses'
import {
  computePlayerStats,
  formatConnectedDuration,
  getPingPresentation,
  shortUuid,
} from './_components/player-helpers'
import { TransferPlayerDialog } from './_components/transfer-player-dialog'
import { KickPlayerDialog } from './_components/kick-player-dialog'

const ALL_FILTER = '__all__'

function CopyUuidButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState(false)

  const handleCopy = async () => {
    if (typeof navigator === 'undefined' || !navigator.clipboard) return
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      // Clipboard unavailable in restricted contexts
    }
  }

  return (
    <button
      type="button"
      onClick={() => void handleCopy()}
      aria-label={label}
      className="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-muted)] transition-[color,background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
    >
      {copied ? (
        <Check size={12} strokeWidth={1.5} aria-hidden="true" />
      ) : (
        <Copy size={12} strokeWidth={1.5} aria-hidden="true" />
      )}
    </button>
  )
}

function PlayersPageSkeleton() {
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <div className="space-y-2">
          <SkeletonBlock className="h-7 w-32" />
          <SkeletonBlock className="h-4 w-64" />
        </div>
        <SkeletonBlock className="h-9 w-9" />
      </div>
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[1, 2, 3, 4].map((i) => (
          <SkeletonBlock key={i} radius="md" className="h-16 w-full" />
        ))}
      </div>
      <div className="space-y-2">
        {[1, 2, 3, 4, 5].map((i) => (
          <SkeletonBlock key={i} radius="md" className="h-14 w-full" />
        ))}
      </div>
    </div>
  )
}

function buildPlayersQueryUrl(search: string, serverId: string, groupId: string): string {
  const params = new URLSearchParams()
  const trimmed = search.trim()
  if (trimmed) params.set('search', trimmed)
  if (serverId !== ALL_FILTER) params.set('serverId', serverId)
  if (groupId !== ALL_FILTER) params.set('groupId', groupId)
  const qs = params.toString()
  return qs ? `/api/players?${qs}` : '/api/players'
}

function PlayersPageContent() {
  const searchParams = useSearchParams()
  const initialSearch = searchParams.get('search') ?? ''
  const initialServerId = searchParams.get('serverId') ?? ALL_FILTER
  const initialGroupId = searchParams.get('groupId') ?? ALL_FILTER

  const [searchQuery, setSearchQuery] = useState(initialSearch)
  const [serverFilter, setServerFilter] = useState(initialServerId)
  const [groupFilter, setGroupFilter] = useState(initialGroupId)
  const [transferPlayer, setTransferPlayer] = useState<LivePlayer | null>(null)
  const [kickPlayer, setKickPlayer] = useState<LivePlayer | null>(null)

  const { hasAccess, isLoading: permissionLoading, checkPermission } = usePermission({
    requiredPermission: 'servers.read',
    redirectOnFail: false,
  })
  const canControlPlayers = checkPermission('servers.execute')

  const hasActiveFilters =
    searchQuery.trim().length > 0 ||
    serverFilter !== ALL_FILTER ||
    groupFilter !== ALL_FILTER

  const playersQueryKey = hasActiveFilters
    ? (['players', { search: searchQuery.trim(), serverId: serverFilter, groupId: groupFilter }] as const)
    : (['players'] as const)

  const {
    data: playersData,
    isLoading,
    isError,
    error,
    refetch,
    isFetching,
  } = useQuery<LivePlayersResponse>({
    queryKey: playersQueryKey,
    enabled: hasAccess,
    refetchInterval: 5000,
    retry: false,
    queryFn: async () => {
      try {
        const url = buildPlayersQueryUrl(searchQuery, serverFilter, groupFilter)
        const response = await api.get<ApiResponse<LivePlayersResponse>>(url)
        const payload = response.data?.data
        if (payload && Array.isArray(payload.players)) {
          return payload
        }
        return { total: 0, players: [] }
      } catch (err: unknown) {
        if (isNotFoundError(err)) {
          return { total: 0, players: [] }
        }
        throw err
      }
    },
  })

  const { data: servers = [] } = useQuery<Array<{ id: string; name: string }>>({
    queryKey: ['servers'],
    enabled: hasAccess,
    staleTime: 30_000,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers')
        return (response.data?.data ?? []).map((srv) => ({ id: srv.id, name: srv.name }))
      } catch {
        return []
      }
    },
  })

  const { data: groups = [] } = useQuery<Array<{ id: string; name: string }>>({
    queryKey: ['groups'],
    enabled: hasAccess,
    staleTime: 30_000,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get<ApiResponse<CloudGroup[]>>('/api/groups')
        return (response.data?.data ?? []).map((grp) => ({ id: grp.id, name: grp.name }))
      } catch {
        return []
      }
    },
  })

  const players = useMemo(() => playersData?.players ?? [], [playersData])

  const stats = useMemo(
    () => computePlayerStats(players, playersData?.total),
    [players, playersData?.total],
  )

  const avgPing = useMemo(
    () => getPingPresentation(stats.averagePingMs),
    [stats.averagePingMs],
  )

  const serverOptions = useMemo(
    () => [
      { value: ALL_FILTER, label: 'All servers' },
      ...servers.map((srv) => ({ value: srv.id, label: srv.name })),
    ],
    [servers],
  )

  const groupOptions = useMemo(
    () => [
      { value: ALL_FILTER, label: 'All groups' },
      ...groups.map((grp) => ({ value: grp.id, label: grp.name })),
    ],
    [groups],
  )

  const columns = useMemo<LedgerColumn<LivePlayer>[]>(
    () => [
      {
        id: 'player',
        header: 'Player',
        render: (player) => (
          <div className="flex min-w-0 items-center gap-2.5">
            <PlayerHead uuid={player.uuid} username={player.username} size="md" />
            <div className="min-w-0">
              <p className="truncate text-[0.875rem] font-medium leading-5 text-[var(--ae-text-primary)]">
                {player.username}
              </p>
              <div className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                <code className="font-mono text-[0.75rem]">{shortUuid(player.uuid)}</code>
                <CopyUuidButton
                  value={player.uuid}
                  label={`Copy UUID for ${player.username}`}
                />
              </div>
            </div>
          </div>
        ),
      },
      {
        id: 'server',
        header: 'Server & group',
        render: (player) => (
          <div className="flex flex-wrap items-center gap-1.5">
            {player.serverId ? (
              <Link
                href={`/servers/${player.serverId}`}
                className="inline-flex items-center gap-1.5 text-[0.8125rem] font-medium text-[var(--ae-text-primary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-accent)] hover:underline underline-offset-2"
              >
                <Server size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                <span className="max-w-[180px] truncate">
                  {player.serverName || player.serverId}
                </span>
              </Link>
            ) : (
              <span className="text-[0.8125rem] text-[var(--ae-text-muted)]">
                {player.serverName || '—'}
              </span>
            )}
            {player.groupName ? (
              <Tag tone="neutral">
                <Layers size={12} strokeWidth={1.5} aria-hidden="true" />
                {player.groupName}
              </Tag>
            ) : null}
          </div>
        ),
      },
      {
        id: 'proxy',
        header: 'Proxy',
        render: (player) =>
          player.proxyServerName ? (
            player.proxyServerId ? (
              <Link href={`/servers/${player.proxyServerId}`} className="inline-flex">
                <Tag tone="neutral" className="hover:border-[var(--ae-border-control)]">
                  <Network size={12} strokeWidth={1.5} aria-hidden="true" />
                  {player.proxyServerName}
                </Tag>
              </Link>
            ) : (
              <Tag tone="neutral">
                <Network size={12} strokeWidth={1.5} aria-hidden="true" />
                {player.proxyServerName}
              </Tag>
            )
          ) : (
            <span className="text-[0.8125rem] text-[var(--ae-text-muted)]">—</span>
          ),
      },
      {
        id: 'ping',
        header: 'Latency',
        numeric: true,
        render: (player) => {
          const ping = getPingPresentation(player.pingMs)
          return ping.available ? (
            <StatusMark
              tone={ping.tone}
              label={ping.label}
              className="font-mono text-[0.75rem] tabular-nums"
            />
          ) : (
            <span className="text-[0.8125rem] text-[var(--ae-text-muted)]">—</span>
          )
        },
      },
      {
        id: 'connected',
        header: 'Connected',
        numeric: true,
        render: (player) => (
          <span className="inline-flex items-center gap-1.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-secondary)]">
            <Clock size={12} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            {formatConnectedDuration(player.connectedAt)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        render: (player) => (
          <div className="inline-flex items-center justify-end gap-1.5">
            <ActionButton
              variant="outline"
              size="sm"
              disabled={!canControlPlayers}
              onClick={() => setTransferPlayer(player)}
              leadingIcon={<ArrowRightLeft size={14} strokeWidth={1.5} />}
            >
              Transfer
            </ActionButton>
            <ActionButton
              variant="outline"
              size="sm"
              disabled={!canControlPlayers}
              onClick={() => setKickPlayer(player)}
              leadingIcon={<UserX size={14} strokeWidth={1.5} />}
            >
              Kick
            </ActionButton>
          </div>
        ),
      },
    ],
    [canControlPlayers],
  )

  const clearFilters = () => {
    setSearchQuery('')
    setServerFilter(ALL_FILTER)
    setGroupFilter(ALL_FILTER)
  }

  if (permissionLoading) {
    return <PlayersPageSkeleton />
  }

  if (!hasAccess || (isError && isForbiddenError(error))) {
    return (
      <div className="space-y-4">
        <PageBand
          title="Players"
          description="Live player directory across connected Aero proxies and servers"
        />
        <ForbiddenState
          resource="Players"
          requestId={isError ? getRequestIdFromError(error) : undefined}
          description="You don't have permission to view online players."
        />
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <PageBand
        title="Players"
        description="Live player directory across connected Aero proxies and servers"
        meta={
          <StatusMark
            variant="tag"
            tone={stats.totalOnline > 0 ? 'live' : 'neutral'}
            label={`${stats.totalOnline} online`}
          />
        }
        actions={
          <RefreshButton
            iconOnly
            onRefresh={() => refetch()}
            isRefreshing={isFetching}
          />
        }
      />

      {/* Tabular summary strip */}
      <dl className="grid grid-cols-2 gap-px overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-border-subtle)] lg:grid-cols-4">
        <div className="flex items-center justify-between gap-2 bg-[var(--ae-bg-surface)] px-4 py-3">
          <div>
            <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">
              {hasActiveFilters ? 'Matching' : 'Online'}
            </dt>
            <dd className="mt-0.5 font-mono text-[1.125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
              {stats.totalOnline}
            </dd>
          </div>
          <Gamepad2 size={16} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
        </div>

        <div className="flex items-center justify-between gap-2 bg-[var(--ae-bg-surface)] px-4 py-3">
          <div>
            <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">Active servers</dt>
            <dd className="mt-0.5 font-mono text-[1.125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
              {stats.activeServers}
            </dd>
          </div>
          <Server size={16} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
        </div>

        <div className="flex items-center justify-between gap-2 bg-[var(--ae-bg-surface)] px-4 py-3">
          <div>
            <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">Active groups</dt>
            <dd className="mt-0.5 font-mono text-[1.125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
              {stats.activeGroups}
            </dd>
          </div>
          <Layers size={16} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
        </div>

        <div className="flex items-center justify-between gap-2 bg-[var(--ae-bg-surface)] px-4 py-3">
          <div>
            <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">Avg latency</dt>
            <dd className="mt-0.5 font-mono text-[1.125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
              {avgPing.available ? (
                <StatusMark tone={avgPing.tone} label={avgPing.label} className="font-mono text-[0.9375rem] tabular-nums" />
              ) : (
                '—'
              )}
            </dd>
          </div>
          <Activity size={16} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
        </div>
      </dl>

      {/* Filters toolbar */}
      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
        <div className="min-w-0 flex-1 sm:min-w-[220px] sm:max-w-xs">
          <Field
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Filter players"
            aria-label="Search players"
            leadingAdornment={<Search size={16} strokeWidth={1.5} aria-hidden="true" />}
            trailingAdornment={
              searchQuery ? (
                <button
                  type="button"
                  aria-label="Clear player search"
                  onClick={() => setSearchQuery('')}
                  className="inline-flex h-6 w-6 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-muted)] hover:bg-[var(--ae-bg-surface)] hover:text-[var(--ae-text-primary)]"
                >
                  <X size={14} strokeWidth={1.5} aria-hidden="true" />
                </button>
              ) : undefined
            }
          />
        </div>

        <div className="grid grid-cols-1 gap-2 sm:flex sm:items-center">
          <div className="w-full sm:w-[190px]">
            <SelectField
              aria-label="Filter by server"
              value={serverFilter}
              onValueChange={setServerFilter}
              placeholder="All servers"
              options={serverOptions}
            />
          </div>

          <div className="w-full sm:w-[190px]">
            <SelectField
              aria-label="Filter by group"
              value={groupFilter}
              onValueChange={setGroupFilter}
              placeholder="All groups"
              options={groupOptions}
            />
          </div>

          {hasActiveFilters ? (
            <ActionButton type="button" variant="ghost" size="sm" onClick={clearFilters}>
              Clear filters
            </ActionButton>
          ) : null}
        </div>
      </div>

      {isLoading ? (
        <div className="space-y-2">
          {[1, 2, 3, 4, 5].map((i) => (
            <SkeletonBlock key={i} radius="md" className="h-14 w-full" />
          ))}
        </div>
      ) : isError ? (
        <EmptyView
          icon={AlertCircle}
          title="Failed to load players"
          description={formatError(error, 'Unable to fetch online players right now')}
          action={
            <RefreshButton
              onRefresh={() => refetch()}
              isRefreshing={isFetching}
              variant="outline"
              label="Retry"
            />
          }
        />
      ) : players.length === 0 ? (
        <EmptyView
          icon={Gamepad2}
          title={hasActiveFilters ? 'No matching players' : 'No players online'}
          description={
            hasActiveFilters
              ? 'No online players match your active search or filters'
              : 'Players connected through Aero proxies or backends will appear here automatically'
          }
          action={
            hasActiveFilters ? (
              <ActionButton type="button" variant="outline" size="sm" onClick={clearFilters}>
                Clear filters
              </ActionButton>
            ) : undefined
          }
        />
      ) : (
        <LedgerTable
          rows={players}
          columns={columns}
          getRowKey={(player) => player.uuid}
          caption="Online players across the fleet"
          renderMobileCard={(player) => {
            const ping = getPingPresentation(player.pingMs)
            const duration = formatConnectedDuration(player.connectedAt)
            return (
              <div className="-ml-2 space-y-3">
                <div className="flex items-start justify-between gap-3">
                  <div className="flex min-w-0 items-center gap-3">
                    <PlayerHead
                      uuid={player.uuid}
                      username={player.username}
                      size="lg"
                      className="shrink-0"
                    />
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <p className="truncate text-[0.9375rem] font-medium leading-5 text-[var(--ae-text-primary)]">
                          {player.username}
                        </p>
                        {ping.available ? (
                          <StatusMark
                            tone={ping.tone}
                            label={ping.label}
                            className="shrink-0 font-mono text-[0.75rem] tabular-nums"
                          />
                        ) : (
                          <span className="shrink-0 font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                            —
                          </span>
                        )}
                      </div>
                      <div className="mt-0.5 flex items-center gap-1.5 font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                        <span>{shortUuid(player.uuid)}</span>
                        <CopyUuidButton
                          value={player.uuid}
                          label={`Copy UUID for ${player.username}`}
                        />
                      </div>
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5 text-[0.8125rem]">
                  {player.serverId ? (
                    <Link
                      href={`/servers/${player.serverId}`}
                      className="inline-flex items-center gap-1 font-mono text-[0.75rem] text-[var(--ae-text-secondary)] hover:text-[var(--ae-accent)] hover:underline underline-offset-2"
                    >
                      <Server size={12} strokeWidth={1.5} className="shrink-0" aria-hidden="true" />
                      {player.serverName || player.serverId}
                    </Link>
                  ) : (
                    <span className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                      {player.serverName || '—'}
                    </span>
                  )}
                  {player.groupName ? (
                    <Tag tone="neutral">
                      <Layers size={12} strokeWidth={1.5} aria-hidden="true" />
                      {player.groupName}
                    </Tag>
                  ) : null}
                  {player.proxyServerName ? (
                    <Tag tone="neutral">
                      <Network size={12} strokeWidth={1.5} aria-hidden="true" />
                      {player.proxyServerName}
                    </Tag>
                  ) : null}
                  <span className="ml-auto inline-flex items-center gap-1 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                    <Clock size={12} strokeWidth={1.5} aria-hidden="true" />
                    {duration}
                  </span>
                </div>

                <div className="grid grid-cols-2 gap-2 pt-1">
                  <ActionButton
                    variant="outline"
                    size="md"
                    className="min-h-11 w-full"
                    disabled={!canControlPlayers}
                    onClick={() => setTransferPlayer(player)}
                    leadingIcon={<ArrowRightLeft size={14} strokeWidth={1.5} />}
                  >
                    Transfer
                  </ActionButton>
                  <ActionButton
                    variant="outline"
                    size="md"
                    className="min-h-11 w-full"
                    disabled={!canControlPlayers}
                    onClick={() => setKickPlayer(player)}
                    leadingIcon={<UserX size={14} strokeWidth={1.5} />}
                  >
                    Kick
                  </ActionButton>
                </div>
              </div>
            )
          }}
        />
      )}

      <TransferPlayerDialog
        open={transferPlayer !== null}
        onOpenChange={(open) => {
          if (!open) setTransferPlayer(null)
        }}
        player={transferPlayer}
        servers={servers}
        groups={groups}
      />

      <KickPlayerDialog
        open={kickPlayer !== null}
        onOpenChange={(open) => {
          if (!open) setKickPlayer(null)
        }}
        player={kickPlayer}
      />
    </div>
  )
}

export default function PlayersPage() {
  return (
    <Suspense fallback={<PlayersPageSkeleton />}>
      <PlayersPageContent />
    </Suspense>
  )
}
