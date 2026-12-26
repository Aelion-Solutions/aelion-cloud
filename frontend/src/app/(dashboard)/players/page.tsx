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
  Clock,
  Gamepad2,
  Layers,
  Network,
  Search,
  Server,
  UserX,
  X,
} from 'lucide-react'
import { api, getApiErrorMessage } from '@/lib/api'
import { usePermission } from '@/hooks/use-permission'
import {
  DataTableFrame,
  MetricStrip,
  PageHeader,
  PanelBody,
  PanelEmpty,
  PanelShell,
  type MetricStripItem,
} from '@/components/shell'
import { CopyButton } from '@/components/overview'
import {
  ForbiddenState,
  getRequestIdFromError,
  isForbiddenError,
  isNotFoundError,
} from '@/components/forbidden-state'
import { RefreshButton } from '@/components/refresh-button'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { ListSkeleton } from '@/components/ui/table-skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { LivePlayer, LivePlayersResponse } from '@/types/api-responses'
import {
  computePlayerStats,
  formatConnectedDuration,
  getPingPresentation,
  getPlayerInitials,
  shortUuid,
} from './_components/player-helpers'
import { TransferPlayerDialog } from './_components/transfer-player-dialog'
import { KickPlayerDialog } from './_components/kick-player-dialog'

const ALL_FILTER = '__all__'

function PlayersPageSkeleton() {
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div className="space-y-2">
          <Skeleton className="h-7 w-32" />
          <Skeleton className="h-4 w-64" />
        </div>
        <Skeleton className="h-9 w-9" />
      </div>
      <ListSkeleton items={5} showAvatar showBadge />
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

  const metricItems = useMemo<MetricStripItem[]>(
    () => [
      {
        key: 'online',
        label: hasActiveFilters ? 'matching' : 'online',
        value: stats.totalOnline,
        icon: Gamepad2,
        tone: stats.totalOnline > 0 ? 'success' : 'default',
      },
      {
        key: 'servers',
        label: 'active servers',
        value: stats.activeServers,
        icon: Server,
        tone: 'default',
      },
      {
        key: 'groups',
        label: 'active groups',
        value: stats.activeGroups,
        icon: Layers,
        tone: 'default',
      },
      {
        key: 'ping',
        label: 'avg ping',
        value: stats.averagePingMs != null ? `${stats.averagePingMs}ms` : '—',
        icon: Activity,
        tone:
          stats.averagePingMs == null
            ? 'default'
            : stats.averagePingMs < 60
              ? 'success'
              : stats.averagePingMs <= 150
                ? 'warning'
                : 'destructive',
      },
    ],
    [stats, hasActiveFilters],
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
        <PageHeader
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
    <div className="space-y-4 page-enter">
      <PageHeader
        title="Players"
        description="Live player directory across connected Aero proxies and servers"
        actions={
          <div className="flex items-center gap-2">
            <Badge
              variant="outline"
              className={
                stats.totalOnline > 0
                  ? 'gap-1.5 border-emerald-600/40 bg-emerald-500/10 text-emerald-700 dark:border-emerald-400/40 dark:text-emerald-400'
                  : 'gap-1.5 border-border bg-muted/40 text-muted-foreground'
              }
            >
              <Activity className="h-3 w-3" />
              {stats.totalOnline} online
            </Badge>
            <RefreshButton
              iconOnly
              onRefresh={() => refetch()}
              isRefreshing={isFetching}
            />
          </div>
        }
      />

      <MetricStrip items={metricItems} />

      {/* Filters toolbar */}
      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
        <div className="relative flex-1 min-w-0 sm:min-w-[220px] sm:max-w-xs">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
          <Input
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Search by username or UUID…"
            aria-label="Search players"
            className="pl-8 pr-8"
          />
          {searchQuery && (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Clear player search"
              className="absolute right-1 top-1/2 -translate-y-1/2 h-6 w-6"
              onClick={() => setSearchQuery('')}
            >
              <X className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>

        <div className="grid grid-cols-1 gap-2 sm:flex sm:items-center">
          <Select value={serverFilter} onValueChange={setServerFilter}>
            <SelectTrigger aria-label="Filter by server" className="w-full sm:w-[190px]">
              <SelectValue placeholder="All servers" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL_FILTER}>All servers</SelectItem>
              {servers.map((srv) => (
                <SelectItem key={srv.id} value={srv.id}>
                  {srv.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>

          <Select value={groupFilter} onValueChange={setGroupFilter}>
            <SelectTrigger aria-label="Filter by group" className="w-full sm:w-[190px]">
              <SelectValue placeholder="All groups" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL_FILTER}>All groups</SelectItem>
              {groups.map((grp) => (
                <SelectItem key={grp.id} value={grp.id}>
                  {grp.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>

          {hasActiveFilters && (
            <Button type="button" variant="ghost" size="sm" onClick={clearFilters}>
              Clear filters
            </Button>
          )}
        </div>
      </div>

      {isLoading ? (
        <PanelShell>
          <PanelBody>
            <ListSkeleton items={5} showAvatar showBadge />
          </PanelBody>
        </PanelShell>
      ) : isError ? (
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={AlertCircle}
              title="Failed to load players"
              description={getApiErrorMessage(error, 'Unable to fetch online players right now.')}
              action={
                <RefreshButton
                  onRefresh={() => refetch()}
                  isRefreshing={isFetching}
                  variant="outline"
                  label="Retry"
                />
              }
            />
          </PanelBody>
        </PanelShell>
      ) : players.length === 0 ? (
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={Gamepad2}
              title={hasActiveFilters ? 'No matching players' : 'No players online'}
              description={
                hasActiveFilters
                  ? 'No online players match your active search or filters.'
                  : 'Players connected through Aero proxies or backends will appear here automatically.'
              }
              action={
                hasActiveFilters ? (
                  <Button type="button" variant="outline" onClick={clearFilters}>
                    Clear filters
                  </Button>
                ) : undefined
              }
            />
          </PanelBody>
        </PanelShell>
      ) : (
        <>
          {/* Desktop / Tablet Table (0px overflow at 1440x900) */}
          <div className="hidden md:block">
            <DataTableFrame>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Player</TableHead>
                    <TableHead>Server &amp; Group</TableHead>
                    <TableHead>Proxy</TableHead>
                    <TableHead>Ping</TableHead>
                    <TableHead>Connected</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {players.map((player) => {
                    const ping = getPingPresentation(player.pingMs)
                    const duration = formatConnectedDuration(player.connectedAt)
                    return (
                      <TableRow key={player.uuid}>
                        <TableCell className="min-w-0">
                          <div className="flex items-center gap-2.5 min-w-0">
                            <Avatar className="h-8 w-8 shrink-0">
                              <AvatarFallback className="bg-primary/10 text-primary text-xs font-semibold">
                                {getPlayerInitials(player.username)}
                              </AvatarFallback>
                            </Avatar>
                            <div className="min-w-0">
                              <p className="font-medium text-sm truncate">{player.username}</p>
                              <div className="flex items-center gap-1 text-xs text-muted-foreground">
                                <code className="font-mono text-[11px]">{shortUuid(player.uuid)}</code>
                                <CopyButton
                                  value={player.uuid}
                                  label={`Copy UUID for ${player.username}`}
                                  className="h-5 w-5"
                                />
                              </div>
                            </div>
                          </div>
                        </TableCell>

                        <TableCell>
                          <div className="flex flex-wrap items-center gap-1.5">
                            {player.serverId ? (
                              <Link
                                href={`/servers/${player.serverId}`}
                                className="inline-flex items-center gap-1 text-sm font-medium text-primary hover:underline"
                              >
                                <Server className="h-3.5 w-3.5 shrink-0" />
                                <span className="truncate max-w-[180px]">
                                  {player.serverName || player.serverId}
                                </span>
                              </Link>
                            ) : (
                              <span className="text-sm text-muted-foreground">
                                {player.serverName || '—'}
                              </span>
                            )}
                            {player.groupName && (
                              <Badge variant="secondary" className="gap-1 text-xs font-normal">
                                <Layers className="h-3 w-3" />
                                {player.groupName}
                              </Badge>
                            )}
                          </div>
                        </TableCell>

                        <TableCell>
                          {player.proxyServerName ? (
                            player.proxyServerId ? (
                              <Link href={`/servers/${player.proxyServerId}`}>
                                <Badge variant="outline" className="gap-1 text-xs font-normal hover:bg-muted">
                                  <Network className="h-3 w-3" />
                                  {player.proxyServerName}
                                </Badge>
                              </Link>
                            ) : (
                              <Badge variant="outline" className="gap-1 text-xs font-normal">
                                <Network className="h-3 w-3" />
                                {player.proxyServerName}
                              </Badge>
                            )
                          ) : (
                            <span className="text-xs text-muted-foreground">—</span>
                          )}
                        </TableCell>

                        <TableCell>
                          {ping.available ? (
                            <Badge variant="outline" className={`tabular-nums text-xs ${ping.className}`}>
                              {ping.label}
                            </Badge>
                          ) : (
                            <span className="text-xs text-muted-foreground">—</span>
                          )}
                        </TableCell>

                        <TableCell>
                          <span className="inline-flex items-center gap-1 text-xs text-muted-foreground tabular-nums">
                            <Clock className="h-3 w-3 shrink-0" />
                            {duration}
                          </span>
                        </TableCell>

                        <TableCell className="text-right">
                          <div className="inline-flex items-center justify-end gap-1.5">
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              className="h-7 px-2.5 text-xs"
                              disabled={!canControlPlayers}
                              onClick={() => setTransferPlayer(player)}
                            >
                              <ArrowRightLeft className="h-3.5 w-3.5 mr-1" />
                              Transfer
                            </Button>
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              className="h-7 px-2.5 text-xs text-destructive hover:text-destructive hover:bg-destructive/10"
                              disabled={!canControlPlayers}
                              onClick={() => setKickPlayer(player)}
                            >
                              <UserX className="h-3.5 w-3.5 mr-1" />
                              Kick
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </DataTableFrame>
          </div>

          {/* Mobile Card Stack (clean 390x844 layout) */}
          <div className="space-y-3 md:hidden">
            {players.map((player) => {
              const ping = getPingPresentation(player.pingMs)
              const duration = formatConnectedDuration(player.connectedAt)
              return (
                <PanelShell key={player.uuid}>
                  <PanelBody className="space-y-3">
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex items-center gap-2.5 min-w-0">
                        <Avatar className="h-9 w-9 shrink-0">
                          <AvatarFallback className="bg-primary/10 text-primary text-xs font-semibold">
                            {getPlayerInitials(player.username)}
                          </AvatarFallback>
                        </Avatar>
                        <div className="min-w-0">
                          <p className="font-medium text-sm truncate">{player.username}</p>
                          <div className="flex items-center gap-1 text-xs text-muted-foreground">
                            <code className="font-mono text-[11px]">{shortUuid(player.uuid)}</code>
                            <CopyButton
                              value={player.uuid}
                              label={`Copy UUID for ${player.username}`}
                              className="h-5 w-5"
                            />
                          </div>
                        </div>
                      </div>
                      {ping.available ? (
                        <Badge variant="outline" className={`shrink-0 tabular-nums text-xs ${ping.className}`}>
                          {ping.label}
                        </Badge>
                      ) : (
                        <span className="text-xs text-muted-foreground shrink-0">—</span>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5 text-xs">
                      {player.serverId ? (
                        <Link
                          href={`/servers/${player.serverId}`}
                          className="inline-flex items-center gap-1 font-medium text-primary hover:underline"
                        >
                          <Server className="h-3.5 w-3.5 shrink-0" />
                          {player.serverName || player.serverId}
                        </Link>
                      ) : (
                        <span className="text-muted-foreground">{player.serverName || '—'}</span>
                      )}
                      {player.groupName && (
                        <Badge variant="secondary" className="gap-1 text-xs font-normal">
                          <Layers className="h-3 w-3" />
                          {player.groupName}
                        </Badge>
                      )}
                      {player.proxyServerName && (
                        <Badge variant="outline" className="gap-1 text-xs font-normal">
                          <Network className="h-3 w-3" />
                          {player.proxyServerName}
                        </Badge>
                      )}
                      <span className="ml-auto inline-flex items-center gap-1 text-muted-foreground tabular-nums">
                        <Clock className="h-3 w-3" />
                        {duration}
                      </span>
                    </div>

                    <div className="grid grid-cols-2 gap-2 pt-1 border-t border-border/60">
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="h-8 text-xs"
                        disabled={!canControlPlayers}
                        onClick={() => setTransferPlayer(player)}
                      >
                        <ArrowRightLeft className="h-3.5 w-3.5 mr-1.5" />
                        Transfer
                      </Button>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="h-8 text-xs text-destructive hover:text-destructive hover:bg-destructive/10"
                        disabled={!canControlPlayers}
                        onClick={() => setKickPlayer(player)}
                      >
                        <UserX className="h-3.5 w-3.5 mr-1.5" />
                        Kick
                      </Button>
                    </div>
                  </PanelBody>
                </PanelShell>
              )
            })}
          </div>
        </>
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
