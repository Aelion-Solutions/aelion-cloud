'use client'

import { useState, useMemo, useCallback, useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import { useSearchParams, useRouter } from 'next/navigation'
import type { ApiResponse, Server as CloudServer, ServerGroup as CloudGroup } from '@aelion/shared'
import { ServerStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { getIdempotencyKey } from '@/lib/idempotency'
import { normalizeServersFromApi, getServerDisplayStatus, type NormalizedServer } from '@/lib/server-normalize'
import {
  bulkActionDisabledReason,
  bulkSummaryToastLevel,
  capMultiConsoleIds,
  classifyBulkTargets,
  formatBulkSummaryToast,
  pruneSelectedIds,
  type BulkLifecycleAction,
} from '@/lib/server-bulk-actions'
import { PageHeader, PanelShell, PanelBody, PanelEmpty, DataTableFrame } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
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
import {
  Table,
  TableBody,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { toast } from 'sonner'
import { CreateServerDialog } from '@/components/dialogs/create-server-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { EditServerDialog } from '@/components/dialogs/edit-server-dialog'
import { DeleteServerDialog } from '@/components/dialogs/delete-server-dialog'
import { BulkDeleteServersDialog } from '@/components/dialogs/bulk-delete-servers-dialog'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { ServersLoadingSkeleton } from './_components/servers-loading-skeleton'
import { ServersBulkToolbar } from './_components/servers-bulk-toolbar'
import { ServerTableRow } from './_components/server-table-row'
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

export default function ServersPage() {
  const searchParams = useSearchParams()
  const router = useRouter()
  const groupIdFilter = searchParams.get('groupId')
  const [createOpen, setCreateOpen] = useState(false)
  const [editServer, setEditServer] = useState<CloudServer | null>(null)
  const [deleteServer, setDeleteServer] = useState<CloudServer | null>(null)
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false)
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [bulkBusy, setBulkBusy] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const [expandedGroups, setExpandedGroups] = useState<Set<string>>(new Set(['__ungrouped__', STANDALONE_PROXY_BUCKET_ID]))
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

  const { data: servers, isLoading: serversLoading, isError, error, refetch, isFetching } = useQuery({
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
      const response = await api.get<ApiResponse<ProxyRelationEdge[]>>('/api/servers/proxy-relations')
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

  // Group servers by their group, with ungrouped servers in a default section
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
      name: 'Ungrouped Servers',
      servers: [],
    })

    // Distribute servers to groups
    filtered.forEach((server) => {
      const groupId = server.groupId || '__ungrouped__'
      const group = groupMap.get(groupId)
      if (group) {
        group.servers.push(server)
      } else {
        // Server belongs to a group we don't have info about
        groupMap.get('__ungrouped__')!.servers.push(server)
      }
    })

    return Array.from(groupMap.values())
      .filter((g) => g.servers.length > 0)
      .sort((a, b) => {
        // Ungrouped always last
        if (a.id === '__ungrouped__') return 1
        if (b.id === '__ungrouped__') return -1
        return a.name.localeCompare(b.name)
      })
  }, [servers, groups, searchQuery, groupIdFilter])

  // Flat list of all filtered servers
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

  const activeBuckets: ListBucket[] = viewMode === 'by-proxy' ? proxyGroupedServers : groupedServers
  const bucketNoun = viewMode === 'by-proxy' ? 'proxies' : 'groups'

  useEffect(() => {
    setSelectedIds((prev) => pruneSelectedIds(prev, flatServers.map((server) => server.id)))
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

  const allVisibleSelected = flatServers.length > 0
    && flatServers.every((server) => selectedIds.has(server.id))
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

  const toggleGroupSelected = useCallback((groupServers: NormalizedServer<CloudServer>[], selected: boolean) => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      for (const server of groupServers) {
        if (selected) next.add(server.id)
        else next.delete(server.id)
      }
      return next
    })
  }, [])

  const handleAction = async (serverId: string, action: string) => {
    try {
      const idempotencyKey = getIdempotencyKey(`servers:action:${serverId}:${action}`)
      await api.post(`/api/servers/${serverId}/${action}`, undefined, {
        headers: {
          'Idempotency-Key': idempotencyKey,
        },
      })
      toast.success(`Server ${action} initiated`)
      void refetch()
    } catch (error: unknown) {
      toast.error(`Failed to ${action} server: ${getApiErrorMessage(error, `Failed to ${action} server`)}`)
    }
  }

  const handleBulkLifecycle = async (action: BulkLifecycleAction) => {
    const classification = classifyBulkTargets(selectedServers, action)
    if (classification.eligible.length === 0) {
      toast.message(formatBulkSummaryToast({
        action,
        succeeded: 0,
        failed: 0,
        skipped: classification.skipped,
      }))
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
      toast.message(bulkActionDisabledReason('console', consoleClassification) || 'No running servers selected')
      return
    }
    const { ids, truncated } = capMultiConsoleIds(eligibleIds)
    if (truncated > 0) {
      toast.message(`Opening Multi Console with ${ids.length} servers (${truncated} over the limit were omitted)`)
    }
    router.push(`/servers/multi-console?ids=${ids.join(',')}`)
  }

  const toggleGroup = (groupId: string) => {
    setHasAutoExpanded(true)
    setExpandedGroups((prev) => {
      const next = new Set(prev)
      if (next.has(groupId)) {
        next.delete(groupId)
      } else {
        next.add(groupId)
      }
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
    const running = group.servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.RUNNING).length
    const total = group.servers.length
    const totalPlayers = group.servers.reduce((sum, s) => sum + (s.currentPlayers || 0), 0)
    return { running, total, totalPlayers }
  }
  
  const activeExpandedGroups = !hasAutoExpanded && activeBuckets.length > 0 && activeBuckets.length <= 3
    ? new Set(activeBuckets.map((group) => group.id))
    : expandedGroups

  // Error State
  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <PageHeader
            title="Servers"
            description="Manage your Minecraft servers"
          />
          <ForbiddenState
            resource="Servers"
            requestId={getRequestIdFromError(error)}
            description="You don't have permission to view servers."
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageHeader
          title="Servers"
          description="Manage your Minecraft servers"
          actions={
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4 mr-2" />
              Create Server
            </Button>
          }
        />
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={AlertTriangle}
              title="Failed to load servers"
              description={getApiErrorMessage(error, 'Unable to connect to the server')}
              action={
                <RefreshButton onRefresh={() => refetch()} isRefreshing={isFetching} variant="outline" label="Try Again" />
              }
            />
          </PanelBody>
        </PanelShell>
        <CreateServerDialog open={createOpen} onOpenChange={setCreateOpen} />
      </div>
    )
  }

  return (
    <div className="space-y-4 page-enter">
      <PageHeader
        title="Servers"
        description={`${servers?.length || 0} servers across ${activeBuckets.length} ${bucketNoun}`}
        actions={
          <>
            <RefreshButton
              iconOnly
              onRefresh={() => refetch()}
            />
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4 mr-2" />
              Create Server
            </Button>
          </>
        }
      />

      {groupIdFilter && !serversLoading && (
        <div className="flex items-center justify-between rounded-lg border bg-muted/40 px-4 py-3 text-sm">
          <span>
            Showing servers in group <strong>{filteredGroupName || groupIdFilter}</strong>
          </span>
          <Button variant="ghost" size="sm" onClick={clearFilters}>
            Clear filter
          </Button>
        </div>
      )}

      {serversLoading ? (
        <ServersLoadingSkeleton />
      ) : (
        <>
      {/* Toolbar */}
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:flex-wrap">
        <div className="relative w-full sm:flex-1 sm:max-w-sm">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
          <Input
            placeholder="Search servers..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="pl-9"
          />
        </div>
        {hasActiveFilters && (
          <Button variant="ghost" size="sm" onClick={clearFilters}>
            Clear filters
          </Button>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant={viewMode === 'grouped' ? 'secondary' : 'ghost'}
            size="sm"
            onClick={() => setViewMode('grouped')}
          >
            <LayoutGrid className="h-4 w-4 mr-1" />
            Grouped
          </Button>
          <Button
            variant={viewMode === 'by-proxy' ? 'secondary' : 'ghost'}
            size="sm"
            onClick={() => setViewMode('by-proxy')}
          >
            <Network className="h-4 w-4 mr-1" />
            By Proxy
          </Button>
          <Button
            variant={viewMode === 'list' ? 'secondary' : 'ghost'}
            size="sm"
            onClick={() => setViewMode('list')}
          >
            <List className="h-4 w-4 mr-1" />
            List
          </Button>
        </div>
        {(viewMode === 'grouped' || viewMode === 'by-proxy') && (
          <div className="flex items-center gap-2">
            <Button variant="ghost" size="sm" onClick={expandAll}>
              Expand All
            </Button>
            <Button variant="ghost" size="sm" onClick={collapseAll}>
              Collapse All
            </Button>
          </div>
        )}
      </div>

      {selectedIds.size > 0 && (
        <ServersBulkToolbar
          selectedCount={selectedIds.size}
          busy={bulkBusy}
          disabledReasons={{
            start: bulkActionDisabledReason('start', startClassification),
            stop: bulkActionDisabledReason('stop', stopClassification),
            restart: bulkActionDisabledReason('restart', restartClassification),
            delete: bulkActionDisabledReason('delete', deleteClassification),
            console: bulkActionDisabledReason('console', consoleClassification),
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

      {/* Empty State */}
      {!servers?.length ? (
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={Server}
              title="No servers found"
              description="Create a server on an online node. If you have no nodes yet, add and register one first."
              action={
                <div className="flex flex-col items-center gap-2">
                  <Button onClick={() => setCreateOpen(true)}>
                    <Plus className="h-4 w-4 mr-2" />
                    Create your first server
                  </Button>
                  <div className="flex flex-wrap items-center justify-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                    <Link
                      href="/nodes"
                      className="underline-offset-2 hover:text-foreground hover:underline"
                    >
                      Nodes
                    </Link>
                    <Link
                      href="/docs/servers/creating"
                      className="underline-offset-2 hover:text-foreground hover:underline"
                    >
                      Creating servers
                    </Link>
                    <Link
                      href="/docs/nodes/setup"
                      className="underline-offset-2 hover:text-foreground hover:underline"
                    >
                      Adding nodes
                    </Link>
                  </div>
                </div>
              }
            />
          </PanelBody>
        </PanelShell>
      ) : flatServers.length === 0 ? (
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              title="No servers match your filters"
              action={
                <Button variant="link" onClick={clearFilters}>
                  Clear filters
                </Button>
              }
            />
          </PanelBody>
        </PanelShell>
      ) : viewMode === 'grouped' || viewMode === 'by-proxy' ? (
        /* Collapsible sections: by ServerGroup or by proxy */
        <div className="space-y-2 animate-stagger">
          {activeBuckets.map((group) => {
            const stats = getGroupStats(group)
            const isExpanded = activeExpandedGroups.has(group.id)
            const groupAllSelected = group.servers.length > 0
              && group.servers.every((server) => selectedIds.has(server.id))
            const groupSomeSelected = group.servers.some((server) => selectedIds.has(server.id))
            const mainProxyId = 'mainProxyId' in group ? group.mainProxyId : null
            const isProxyBucket = viewMode === 'by-proxy' && group.id !== STANDALONE_PROXY_BUCKET_ID

            return (
              <Collapsible
                key={group.id}
                open={isExpanded}
                onOpenChange={() => toggleGroup(group.id)}
              >
                <div className="ae-panel overflow-hidden">
                  <div className="flex w-full items-center gap-2 px-3 py-2 text-sm transition-colors hover:bg-muted/40">
                    <Checkbox
                      checked={groupAllSelected ? true : groupSomeSelected ? 'indeterminate' : false}
                      onCheckedChange={(checked) => {
                        toggleGroupSelected(group.servers, checked === true)
                      }}
                      aria-label={`Select all servers in ${group.name}`}
                      onClick={(event) => event.stopPropagation()}
                    />
                    <CollapsibleTrigger asChild>
                      <button className="flex flex-1 items-center justify-between text-left">
                        <div className="flex items-center gap-2">
                          {isExpanded ? (
                            <ChevronDown className="h-3.5 w-3.5 text-muted-foreground" />
                          ) : (
                            <ChevronRight className="h-3.5 w-3.5 text-muted-foreground" />
                          )}
                          {viewMode === 'by-proxy' ? (
                            <Network className="h-3.5 w-3.5 text-muted-foreground" />
                          ) : (
                            <Folder className="h-3.5 w-3.5 text-muted-foreground" />
                          )}
                          <span className="font-medium">{group.name}</span>
                          {isProxyBucket && (
                            <span title="Main proxy" className="inline-flex">
                              <Crown
                                className="h-3.5 w-3.5 text-warning"
                                aria-label="Main proxy"
                              />
                            </span>
                          )}
                          <Badge variant="secondary" className="ml-1 text-[10px]">
                            {stats.running}/{stats.total} running
                          </Badge>
                        </div>
                        <div className="flex items-center gap-3 text-xs text-muted-foreground">
                          <span className="flex items-center gap-1">
                            <Users className="h-3 w-3" />
                            {stats.totalPlayers} players
                          </span>
                        </div>
                      </button>
                    </CollapsibleTrigger>
                  </div>
                  <CollapsibleContent>
                    <div className="border-t border-border/60">
                      <Table>
                        <TableHeader>
                          <TableRow>
                            <TableHead className="w-10">
                              <span className="sr-only">Select</span>
                            </TableHead>
                            <TableHead className="w-10"></TableHead>
                            <TableHead>Name</TableHead>
                            <TableHead>Status</TableHead>
                            <TableHead>Port</TableHead>
                            <TableHead>Players</TableHead>
                            <TableHead>Memory</TableHead>
                            <TableHead className="text-right">Actions</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {group.servers.map((server) => (
                            <ServerTableRow
                              key={server.id}
                              server={server}
                              display={{ isMainProxy: mainProxyId === server.id }}
                              selection={{
                                selected: selectedIds.has(server.id),
                                onSelectedChange: (selected) => toggleServerSelected(server.id, selected),
                              }}
                              onAction={handleAction}
                              onEdit={() => setEditServer(server)}
                              onDelete={() => setDeleteServer(server)}
                            />
                          ))}
                        </TableBody>
                      </Table>
                    </div>
                  </CollapsibleContent>
                </div>
              </Collapsible>
            )
          })}
        </div>
      ) : (
        /* Flat List View */
        <DataTableFrame className="animate-fade-in-up">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    checked={allVisibleSelected ? true : someVisibleSelected ? 'indeterminate' : false}
                    onCheckedChange={toggleSelectAllVisible}
                    aria-label="Select all visible servers"
                  />
                </TableHead>
                <TableHead className="w-10"></TableHead>
                <TableHead>Name</TableHead>
                <TableHead>Group</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Port</TableHead>
                <TableHead>Players</TableHead>
                <TableHead>Memory</TableHead>
                <TableHead className="text-right">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {flatServers.map((server) => (
                <ServerTableRow
                  key={server.id}
                  server={server}
                  display={{ showGroup: true, groups }}
                  selection={{
                    selected: selectedIds.has(server.id),
                    onSelectedChange: (selected) => toggleServerSelected(server.id, selected),
                  }}
                  onAction={handleAction}
                  onEdit={() => setEditServer(server)}
                  onDelete={() => setDeleteServer(server)}
                />
              ))}
            </TableBody>
          </Table>
        </DataTableFrame>
      )}
        </>
      )}

      <CreateServerDialog open={createOpen} onOpenChange={setCreateOpen} />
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
