'use client'

import { useState, useMemo, useCallback, useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import { useSearchParams, useRouter } from 'next/navigation'
import type { ApiResponse, Server as CloudServer, ServerGroup as CloudGroup } from '@aelion/shared'
import { ServerStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { useT } from '@/lib/i18n'
import { getIdempotencyKey } from '@/lib/idempotency'
import {
  normalizeServersFromApi,
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  type NormalizedServer,
} from '@/lib/server-normalize'
import {
  bulkActionDisabledReason,
  bulkSummaryToastLevel,
  capMultiConsoleIds,
  classifyBulkTargets,
  formatBulkSummaryToast,
  pruneSelectedIds,
  type BulkLifecycleAction,
} from '@/lib/server-bulk-actions'
import {
  ActionButton,
  CheckboxControl,
  EmptyView,
  InlineNotice,
  LedgerTable,
  PageBand,
  Tag,
} from '@/ui'
import { ForbiddenState, isForbiddenError, getRequestIdFromError } from '@/components/forbidden-state'
import {
  Plus,
  Users,
  Search,
  ChevronDown,
  ChevronRight,
  Server,
  Folder,
  LayoutGrid,
  List,
  Network,
  Crown,
  AlertTriangle,
} from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { CreateServerDialog } from '@/components/dialogs/create-server-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { EditServerDialog } from '@/components/dialogs/edit-server-dialog'
import { DeleteServerDialog } from '@/components/dialogs/delete-server-dialog'
import { BulkDeleteServersDialog } from '@/components/dialogs/bulk-delete-servers-dialog'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { usePermission } from '@/hooks/use-permission'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { ServersLoadingSkeleton } from './_components/servers-loading-skeleton'
import { ServersBulkToolbar } from './_components/servers-bulk-toolbar'
import { buildServerLedgerColumns, ServerMobileCard } from './_components/server-table-row'
import { getServerStatusVisual } from './_components/server-status-helpers'
import {
  buildProxyGroupBuckets,
  STANDALONE_PROXY_BUCKET_ID,
  type ProxyGroupBucket,
  type ProxyRelationEdge,
} from './_components/proxy-group-buckets'

interface ServerGroupBucket {
  id: string
  name: string
  servers: NormalizedServer<CloudServer>[]
}

type ListBucket = ServerGroupBucket | ProxyGroupBucket<NormalizedServer<CloudServer>>

function useIsMobileViewport(): boolean {
  const [isMobile, setIsMobile] = useState(false)

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
    const mql = window.matchMedia('(max-width: 767px)')
    setIsMobile(mql.matches)
    const onChange = (event: MediaQueryListEvent) => setIsMobile(event.matches)
    mql.addEventListener?.('change', onChange)
    return () => mql.removeEventListener?.('change', onChange)
  }, [])

  return isMobile
}

export default function ServersPage() {
  const t = useT()
  const { checkPermission } = usePermission()
  const canCreateServers = checkPermission('servers.create')
  const canExecuteServers = checkPermission('servers.execute')
  const canUpdateServers = checkPermission('servers.update')
  const canDeleteServers = checkPermission('servers.delete')
  const canUseConsole = checkPermission('servers.console')
  const searchParams = useSearchParams()
  const router = useRouter()
  const isMobileViewport = useIsMobileViewport()
  const groupIdFilter = searchParams.get('groupId')
  const [createOpen, setCreateOpen] = useState(false)
  const [editServer, setEditServer] = useState<CloudServer | null>(null)
  const [deleteServer, setDeleteServer] = useState<CloudServer | null>(null)
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false)
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [bulkBusy, setBulkBusy] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const [expandedGroups, setExpandedGroups] = useState<Set<string>>(
    new Set(['__ungrouped__', STANDALONE_PROXY_BUCKET_ID]),
  )
  const [hasAutoExpanded, setHasAutoExpanded] = useState(false)
  const viewMode = useUIPreferencesStore((s) => s.serversViewMode)
  const setViewMode = useUIPreferencesStore((s) => s.setServersViewMode)

  const hasActiveFilters = Boolean(groupIdFilter) || searchQuery.length > 0

  const clearFilters = useCallback(() => {
    setSearchQuery('')
    if (groupIdFilter) {
      router.push('/servers')
    }
  }, [groupIdFilter, router])

  const {
    data: servers,
    isLoading: serversLoading,
    isError,
    error,
    refetch,
    isFetching,
  } = useQuery({
    queryKey: ['servers'],
    queryFn: async (): Promise<NormalizedServer<CloudServer>[]> => {
      const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers', {
        headers: createDebugHeaders('servers-page'),
      })
      return normalizeServersFromApi(response.data.data) as NormalizedServer<CloudServer>[]
    },
    retry: 1,
    staleTime: Infinity,
  })

  const { data: groups } = useQuery<CloudGroup[]>({
    queryKey: ['groups'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<CloudGroup[]>>('/api/groups')
      return response.data.data || []
    },
    staleTime: Infinity,
  })

  const { data: proxyRelations = [] } = useQuery({
    queryKey: ['servers', 'proxy-relations'],
    queryFn: async (): Promise<ProxyRelationEdge[]> => {
      const response = await api.get<ApiResponse<ProxyRelationEdge[]>>(
        '/api/servers/proxy-relations',
      )
      return response.data.data || []
    },
    staleTime: Infinity,
    enabled: viewMode === 'by-proxy',
  })

  const filteredGroupName = groups?.find((group) => group.id === groupIdFilter)?.name

  useEffect(() => {
    if (groupIdFilter) {
      setExpandedGroups(new Set([groupIdFilter]))
      setHasAutoExpanded(true)
    }
  }, [groupIdFilter])

  const groupedServers = useMemo(() => {
    if (!servers) return []

    const filtered = servers.filter((server) => {
      const matchesSearch = server.name.toLowerCase().includes(searchQuery.toLowerCase())
      const matchesGroup = !groupIdFilter || server.groupId === groupIdFilter
      return matchesSearch && matchesGroup
    })

    const groupMap = new Map<string, ServerGroupBucket>()

    groups?.forEach((group) => {
      groupMap.set(group.id, {
        id: group.id,
        name: group.name,
        servers: [],
      })
    })

    groupMap.set('__ungrouped__', {
      id: '__ungrouped__',
      name: t('servers.ungrouped'),
      servers: [],
    })

    filtered.forEach((server) => {
      const groupId = server.groupId || '__ungrouped__'
      const group = groupMap.get(groupId)
      if (group) {
        group.servers.push(server)
      } else {
        groupMap.get('__ungrouped__')!.servers.push(server)
      }
    })

    return Array.from(groupMap.values())
      .filter((g) => g.servers.length > 0)
      .sort((a, b) => {
        if (a.id === '__ungrouped__') return 1
        if (b.id === '__ungrouped__') return -1
        return a.name.localeCompare(b.name)
      })
  }, [servers, groups, searchQuery, groupIdFilter, t])

  const flatServers = useMemo(() => {
    if (!servers) return []
    return servers
      .filter((server) => {
        const matchesSearch = server.name.toLowerCase().includes(searchQuery.toLowerCase())
        const matchesGroup = !groupIdFilter || server.groupId === groupIdFilter
        return matchesSearch && matchesGroup
      })
      .sort((a, b) => a.name.localeCompare(b.name))
  }, [servers, searchQuery, groupIdFilter])

  const proxyGroupedServers = useMemo(() => {
    return buildProxyGroupBuckets(flatServers, proxyRelations)
  }, [flatServers, proxyRelations])

  const activeBuckets: ListBucket[] =
    viewMode === 'by-proxy' ? proxyGroupedServers : groupedServers
  const bucketNoun =
    viewMode === 'by-proxy' ? t('servers.unit.proxies') : t('servers.unit.groups')

  useEffect(() => {
    setSelectedIds((prev) =>
      pruneSelectedIds(
        prev,
        flatServers.map((server) => server.id),
      ),
    )
  }, [flatServers])

  const selectedServers = useMemo(
    () => flatServers.filter((server) => selectedIds.has(server.id)),
    [flatServers, selectedIds],
  )

  const startClassification = useMemo(
    () => classifyBulkTargets(selectedServers, 'start'),
    [selectedServers],
  )
  const stopClassification = useMemo(
    () => classifyBulkTargets(selectedServers, 'stop'),
    [selectedServers],
  )
  const restartClassification = useMemo(
    () => classifyBulkTargets(selectedServers, 'restart'),
    [selectedServers],
  )
  const deleteClassification = useMemo(
    () => classifyBulkTargets(selectedServers, 'delete'),
    [selectedServers],
  )
  const consoleClassification = useMemo(
    () => classifyBulkTargets(selectedServers, 'console'),
    [selectedServers],
  )

  const allVisibleSelected =
    flatServers.length > 0 && flatServers.every((server) => selectedIds.has(server.id))
  const someVisibleSelected = flatServers.some((server) => selectedIds.has(server.id))

  const toggleSelectAllVisible = useCallback(() => {
    setSelectedIds((prev) => {
      if (flatServers.length === 0) return prev
      if (flatServers.every((server) => prev.has(server.id))) {
        return new Set()
      }
      return new Set(flatServers.map((server) => server.id))
    })
  }, [flatServers])

  const toggleServerSelected = useCallback((serverId: string, selected: boolean) => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (selected) next.add(serverId)
      else next.delete(serverId)
      return next
    })
  }, [])

  const toggleGroupSelected = useCallback(
    (groupServers: NormalizedServer<CloudServer>[], selected: boolean) => {
      setSelectedIds((prev) => {
        const next = new Set(prev)
        for (const server of groupServers) {
          if (selected) next.add(server.id)
          else next.delete(server.id)
        }
        return next
      })
    },
    [],
  )

  const handleAction = useCallback(
    async (serverId: string, action: string) => {
      try {
        const idempotencyKey = getIdempotencyKey(`servers:action:${serverId}:${action}`)
        await api.post(`/api/servers/${serverId}/${action}`, undefined, {
          headers: {
            'Idempotency-Key': idempotencyKey,
          },
        })
        toast.success(`Server ${action} initiated`)
        void refetch()
      } catch (err: unknown) {
        toast.error(
          `Failed to ${action} server: ${formatError(getApiErrorMessage(err, `Failed to ${action} server`))}`,
        )
      }
    },
    [refetch],
  )

  const handleBulkLifecycle = async (action: BulkLifecycleAction) => {
    const classification = classifyBulkTargets(selectedServers, action)
    if (classification.eligible.length === 0) {
      toast.message(
        formatBulkSummaryToast({
          action,
          succeeded: 0,
          failed: 0,
          skipped: classification.skipped,
        }),
      )
      return
    }

    setBulkBusy(true)
    try {
      const results = await Promise.allSettled(
        classification.eligible.map(async (server) => {
          const idempotencyKey = getIdempotencyKey(`servers:action:${server.id}:${action}`)
          await api.post(`/api/servers/${server.id}/${action}`, undefined, {
            headers: { 'Idempotency-Key': idempotencyKey },
          })
          return server.id
        }),
      )
      const succeeded = results.filter((result) => result.status === 'fulfilled').length
      const failed = results.filter((result) => result.status === 'rejected').length
      const summary = formatBulkSummaryToast({
        action,
        succeeded,
        failed,
        skipped: classification.skipped,
      })
      const level = bulkSummaryToastLevel({ succeeded, failed })
      if (level === 'error') toast.error(summary)
      else if (level === 'message') toast.message(summary)
      else toast.success(summary)
      void refetch()
    } finally {
      setBulkBusy(false)
    }
  }

  const handleOpenMultiConsole = () => {
    const eligibleIds = consoleClassification.eligible.map((server) => server.id)
    if (eligibleIds.length === 0) {
      toast.message(
        bulkActionDisabledReason('console', consoleClassification) || 'No running servers selected',
      )
      return
    }
    const { ids, truncated } = capMultiConsoleIds(eligibleIds)
    if (truncated > 0) {
      toast.message(
        `Opening Multi Console with ${ids.length} servers (${truncated} over the limit were omitted)`,
      )
    }
    router.push(`/servers/multi-console?ids=${ids.join(',')}`)
  }

  const toggleGroup = (groupId: string) => {
    setHasAutoExpanded(true)
    setExpandedGroups((prev) => {
      const next = new Set(prev)
      if (next.has(groupId)) next.delete(groupId)
      else next.add(groupId)
      return next
    })
  }

  const expandAll = () => {
    setHasAutoExpanded(true)
    setExpandedGroups(new Set(activeBuckets.map((g) => g.id)))
  }

  const collapseAll = () => {
    setHasAutoExpanded(true)
    setExpandedGroups(new Set())
  }

  const getGroupStats = (group: ListBucket) => {
    const running = group.servers.filter(
      (s) => getServerDisplayStatus(s) === ServerStatus.RUNNING,
    ).length
    const total = group.servers.length
    const totalPlayers = group.servers.reduce((sum, s) => sum + (s.currentPlayers || 0), 0)
    return { running, total, totalPlayers }
  }

  const activeExpandedGroups =
    !hasAutoExpanded && activeBuckets.length > 0 && activeBuckets.length <= 3
      ? new Set(activeBuckets.map((group) => group.id))
      : expandedGroups

  const listColumns = useMemo(
    () =>
      buildServerLedgerColumns({
        selectedIds,
        onToggleSelected: toggleServerSelected,
        onAction: (id, act) => void handleAction(id, act),
        onEdit: (srv) => setEditServer(srv),
        onDelete: (srv) => setDeleteServer(srv),
        showGroup: true,
        groups,
        canExecute: canExecuteServers,
        canUpdate: canUpdateServers,
        canDelete: canDeleteServers,
      }),
    [
      selectedIds,
      toggleServerSelected,
      handleAction,
      groups,
      canExecuteServers,
      canUpdateServers,
      canDeleteServers,
    ],
  )

  const renderMobileRow = useCallback(
    (server: NormalizedServer<CloudServer>) => {
      if (!isMobileViewport) return null
      const groupName = server.groupId
        ? groups?.find((group) => group.id === server.groupId)?.name
        : null
      return (
        <ServerMobileCard
          server={server}
          selected={selectedIds.has(server.id)}
          onToggleSelected={(checked) => toggleServerSelected(server.id, checked)}
          groupName={groupName}
          onAction={(id, act) => void handleAction(id, act)}
          canExecute={canExecuteServers}
        />
      )
    },
    [isMobileViewport, groups, selectedIds, toggleServerSelected, handleAction, canExecuteServers],
  )

  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <PageBand title={t('servers.title')} description={t('servers.description')} />
          <ForbiddenState
            resource={t('servers.title')}
            requestId={getRequestIdFromError(error)}
            description={t('servers.forbiddenDesc')}
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageBand
          title={t('servers.title')}
          description={t('servers.description')}
          actions={
            canCreateServers ? (
              <ActionButton
                variant="primary"
                size="md"
                leadingIcon={<Plus size={16} strokeWidth={1.5} />}
                onClick={() => setCreateOpen(true)}
              >
                {t('servers.create')}
              </ActionButton>
            ) : undefined
          }
        />
        <EmptyView
          icon={AlertTriangle}
          title={t('servers.loadErrorTitle')}
          description={formatError(
            getApiErrorMessage(error, 'Unable to connect to the server'),
            'Unable to connect to the server',
          )}
          action={
            <RefreshButton
              onRefresh={() => refetch()}
              isRefreshing={isFetching}
              variant="outline"
              label={t('common.tryAgainTitle')}
            />
          }
        />
        {canCreateServers ? (
          <CreateServerDialog open={createOpen} onOpenChange={setCreateOpen} />
        ) : null}
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <PageBand
        title={t('servers.title')}
        description={t('servers.countSummary', {
          count: servers?.length || 0,
          buckets: activeBuckets.length,
          unit: bucketNoun,
        })}
        actions={
          <>
            <RefreshButton iconOnly label={t('common.refresh')} onRefresh={() => refetch()} />
            {canCreateServers ? (
              <ActionButton
                variant="primary"
                size="md"
                leadingIcon={<Plus size={16} strokeWidth={1.5} />}
                onClick={() => setCreateOpen(true)}
              >
                {t('servers.create')}
              </ActionButton>
            ) : null}
          </>
        }
      />

      {groupIdFilter && !serversLoading && (
        <InlineNotice
          tone="active"
          title={
            <span>
              {t('servers.showingInGroup')}{' '}
              <span className="font-mono">{filteredGroupName || groupIdFilter}</span>
            </span>
          }
          action={
            <ActionButton variant="ghost" size="sm" onClick={clearFilters}>
              {t('common.clearFilter')}
            </ActionButton>
          }
        />
      )}

      {serversLoading ? (
        <ServersLoadingSkeleton />
      ) : (
        <>
          {/* Toolbar */}
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
            <div className="relative w-full sm:max-w-xs sm:flex-1">
              <Search
                size={15}
                strokeWidth={1.5}
                aria-hidden="true"
                className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[var(--ae-text-muted)]"
              />
              <input
                type="search"
                placeholder={t('servers.filterPlaceholder')}
                aria-label={t('servers.filterPlaceholder')}
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="ae-hit-target h-9 w-full rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] pl-9 pr-3 text-[var(--ae-type-body)] text-[var(--ae-text-primary)] placeholder:text-[var(--ae-text-placeholder)]"
              />
            </div>

            {hasActiveFilters && (
              <ActionButton variant="ghost" size="sm" onClick={clearFilters}>
                {t('common.clearFilters')}
              </ActionButton>
            )}

            <div
              role="group"
              aria-label={t('servers.viewModeLabel')}
              className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
            >
              {(
                [
                  { id: 'grouped', label: t('servers.view.grouped'), icon: LayoutGrid },
                  { id: 'by-proxy', label: t('servers.view.byProxy'), icon: Network },
                  { id: 'list', label: t('servers.view.list'), icon: List },
                ] as const
              ).map(({ id, label, icon: Icon }) => {
                const active = viewMode === id
                return (
                  <button
                    key={id}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setViewMode(id)}
                    className={cn(
                      'ae-hit-target inline-flex h-7 items-center gap-1.5 rounded-[var(--ae-radius-sm)] px-2.5 text-[0.8125rem] font-medium whitespace-nowrap',
                      'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      active
                        ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                        : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                    )}
                  >
                    <Icon size={14} strokeWidth={1.5} aria-hidden="true" className="shrink-0" />
                    <span>{label}</span>
                  </button>
                )
              })}
            </div>

            {(viewMode === 'grouped' || viewMode === 'by-proxy') && (
              <div className="flex flex-wrap items-center gap-1.5">
                <ActionButton variant="ghost" size="sm" onClick={expandAll}>
                  {t('servers.expandAll')}
                </ActionButton>
                <ActionButton variant="ghost" size="sm" onClick={collapseAll}>
                  {t('servers.collapseAll')}
                </ActionButton>
              </div>
            )}

            {viewMode === 'list' && flatServers.length > 0 && (
              <div className="ml-auto flex items-center gap-2">
                <CheckboxControl
                  checked={
                    allVisibleSelected ? true : someVisibleSelected ? 'indeterminate' : false
                  }
                  onCheckedChange={toggleSelectAllVisible}
                  aria-label={t('servers.selectAllLabel')}
                  label={t('servers.selectAll')}
                />
              </div>
            )}
          </div>

          {selectedIds.size > 0 && (
            <ServersBulkToolbar
              selectedCount={selectedIds.size}
              busy={bulkBusy}
              disabledReasons={{
                start: !canExecuteServers
                  ? 'Requires servers.execute permission'
                  : bulkActionDisabledReason('start', startClassification),
                stop: !canExecuteServers
                  ? 'Requires servers.execute permission'
                  : bulkActionDisabledReason('stop', stopClassification),
                restart: !canExecuteServers
                  ? 'Requires servers.execute permission'
                  : bulkActionDisabledReason('restart', restartClassification),
                delete: !canDeleteServers
                  ? 'Requires servers.delete permission'
                  : bulkActionDisabledReason('delete', deleteClassification),
                console: !canUseConsole
                  ? 'Requires servers.console permission'
                  : bulkActionDisabledReason('console', consoleClassification),
              }}
              handlers={{
                onStart: () => void handleBulkLifecycle('start'),
                onStop: () => void handleBulkLifecycle('stop'),
                onRestart: () => void handleBulkLifecycle('restart'),
                onDelete: () => setBulkDeleteOpen(true),
                onMultiConsole: handleOpenMultiConsole,
                onClear: () => setSelectedIds(new Set()),
              }}
            />
          )}

          {!servers?.length ? (
            <EmptyView
              icon={Server}
              title={t('servers.emptyTitle')}
              description={t('servers.emptyDesc')}
              action={
                <div className="flex flex-col items-center gap-2.5">
                  {canCreateServers ? (
                    <ActionButton
                      variant="primary"
                      leadingIcon={<Plus size={16} strokeWidth={1.5} />}
                      onClick={() => setCreateOpen(true)}
                    >
                      {t('servers.createFirst')}
                    </ActionButton>
                  ) : null}
                  <div className="flex flex-wrap items-center justify-center gap-x-3 gap-y-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                    <Link
                      href="/nodes"
                      className="underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline"
                    >
                      {t('nav.nodes')}
                    </Link>
                    <Link
                      href="/docs/servers/creating"
                      className="underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline"
                    >
                      Creating servers
                    </Link>
                    <Link
                      href="/docs/nodes/setup"
                      className="underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline"
                    >
                      Adding nodes
                    </Link>
                  </div>
                </div>
              }
            />
          ) : flatServers.length === 0 ? (
            <EmptyView
              title={t('servers.noMatchesTitle')}
              action={
                <ActionButton variant="secondary" size="sm" onClick={clearFilters}>
                  {t('common.clearFilters')}
                </ActionButton>
              }
            />
          ) : viewMode === 'grouped' || viewMode === 'by-proxy' ? (
            <div className="space-y-3">
              {activeBuckets.map((group) => {
                const stats = getGroupStats(group)
                const isExpanded = activeExpandedGroups.has(group.id)
                const groupAllSelected =
                  group.servers.length > 0 &&
                  group.servers.every((server) => selectedIds.has(server.id))
                const groupSomeSelected = group.servers.some((server) =>
                  selectedIds.has(server.id),
                )
                const mainProxyId = 'mainProxyId' in group ? group.mainProxyId : null
                const isProxyBucket =
                  viewMode === 'by-proxy' && group.id !== STANDALONE_PROXY_BUCKET_ID

                const bucketColumns = buildServerLedgerColumns({
                  selectedIds,
                  onToggleSelected: toggleServerSelected,
                  onAction: (id, act) => void handleAction(id, act),
                  onEdit: (srv) => setEditServer(srv),
                  onDelete: (srv) => setDeleteServer(srv),
                  mainProxyId,
                  canExecute: canExecuteServers,
                  canUpdate: canUpdateServers,
                  canDelete: canDeleteServers,
                })

                return (
                  <section
                    key={group.id}
                    className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
                  >
                    <div className="flex w-full items-center gap-2.5 bg-[var(--ae-bg-recessed)] px-3.5 py-2.5 text-[0.875rem]">
                      <CheckboxControl
                        checked={
                          groupAllSelected ? true : groupSomeSelected ? 'indeterminate' : false
                        }
                        onCheckedChange={(checked) =>
                          toggleGroupSelected(group.servers, checked === true)
                        }
                        aria-label={`Select all servers in ${group.name}`}
                        onClick={(event) => event.stopPropagation()}
                      />
                      <button
                        type="button"
                        aria-expanded={isExpanded}
                        onClick={() => toggleGroup(group.id)}
                        className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-2 gap-y-1 text-left sm:flex-nowrap"
                      >
                        <div className="flex min-w-0 max-w-full items-center gap-2">
                          {isExpanded ? (
                            <ChevronDown
                              size={15}
                              strokeWidth={1.5}
                              className="shrink-0 text-[var(--ae-text-muted)]"
                              aria-hidden="true"
                            />
                          ) : (
                            <ChevronRight
                              size={15}
                              strokeWidth={1.5}
                              className="shrink-0 text-[var(--ae-text-muted)]"
                              aria-hidden="true"
                            />
                          )}
                          {viewMode === 'by-proxy' ? (
                            <Network
                              size={15}
                              strokeWidth={1.5}
                              className="shrink-0 text-[var(--ae-text-muted)]"
                              aria-hidden="true"
                            />
                          ) : (
                            <Folder
                              size={15}
                              strokeWidth={1.5}
                              className="shrink-0 text-[var(--ae-text-muted)]"
                              aria-hidden="true"
                            />
                          )}
                          <span className="truncate font-medium text-[var(--ae-text-primary)]">
                            {group.name}
                          </span>
                          {isProxyBucket && (
                            <span title={t('servers.mainProxy')} className="inline-flex shrink-0">
                              <Crown
                                size={14}
                                strokeWidth={1.5}
                                className="text-[var(--ae-status-warn)]"
                                aria-label={t('servers.mainProxy')}
                              />
                            </span>
                          )}
                          <Tag tone="neutral" className="ml-0.5 shrink-0 whitespace-nowrap tabular-nums">
                            {t('servers.runningRatio', {
                              running: stats.running,
                              total: stats.total,
                            })}
                          </Tag>
                        </div>
                        <div className="flex shrink-0 items-center gap-1.5 whitespace-nowrap text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                          <Users size={13} strokeWidth={1.5} aria-hidden="true" />
                          <span>{t('servers.playersCount', { count: stats.totalPlayers })}</span>
                        </div>
                      </button>
                    </div>

                    {isExpanded && (
                      <LedgerTable
                        rows={group.servers}
                        columns={bucketColumns}
                        getRowKey={(srv) => srv.id}
                        getRowStatus={(srv) =>
                          getServerStatusVisual(
                            getServerDisplayStatus(srv),
                            getServerDisplayStatusRaw(srv),
                          ).rowStatus
                        }
                        getRowDegradedLabel={(srv) =>
                          getServerStatusVisual(
                            getServerDisplayStatus(srv),
                            getServerDisplayStatusRaw(srv),
                          ).degradedLabel
                        }
                        renderMobileCard={renderMobileRow}
                        className="rounded-none border-0 border-t border-[var(--ae-border-subtle)]"
                      />
                    )}
                  </section>
                )
              })}
            </div>
          ) : (
            <LedgerTable
              caption={t('servers.caption')}
              rows={flatServers}
              columns={listColumns}
              getRowKey={(srv) => srv.id}
              getRowStatus={(srv) =>
                getServerStatusVisual(
                  getServerDisplayStatus(srv),
                  getServerDisplayStatusRaw(srv),
                ).rowStatus
              }
              getRowDegradedLabel={(srv) =>
                getServerStatusVisual(
                  getServerDisplayStatus(srv),
                  getServerDisplayStatusRaw(srv),
                ).degradedLabel
              }
              renderMobileCard={renderMobileRow}
            />
          )}
        </>
      )}

      {canCreateServers ? (
        <CreateServerDialog open={createOpen} onOpenChange={setCreateOpen} />
      ) : null}
      {editServer && (
        <EditServerDialog
          server={editServer}
          open={!!editServer}
          onOpenChange={(open) => !open && setEditServer(null)}
        />
      )}
      {deleteServer && (
        <DeleteServerDialog
          server={deleteServer}
          open={!!deleteServer}
          onOpenChange={(open) => !open && setDeleteServer(null)}
        />
      )}
      <BulkDeleteServersDialog
        open={bulkDeleteOpen}
        onOpenChange={setBulkDeleteOpen}
        servers={deleteClassification.eligible.map((server) => ({
          id: server.id,
          name: server.name,
        }))}
        skipped={deleteClassification.skipped}
        onDeleted={(deletedIds) => {
          setSelectedIds((prev) => {
            const next = new Set(prev)
            for (const id of deletedIds) next.delete(id)
            return next
          })
        }}
      />
    </div>
  )
}
