'use client'

import { useCallback, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LayoutGrid, List, Plus, Search } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { formatError } from '@/lib/format-error'
import { useT } from '@/lib/i18n'
import { normalizeServersFromApi } from '@/lib/server-normalize'
import { cn } from '@/lib/utils'
import { usePermission } from '@/hooks/use-permission'
import {
  useUIPreferencesStore,
  type NodesStatusFilter,
} from '@/stores/ui-preferences'
import { ForbiddenState, getRequestIdFromError, isForbiddenError } from '@/components/forbidden-state'
import { RefreshButton } from '@/components/refresh-button'
import { CreateNodeDialog } from '@/components/dialogs/create-node-dialog'
import { EditNodeDialog } from '@/components/dialogs/edit-node-dialog'
import { DeleteNodeDialog } from '@/components/dialogs/delete-node-dialog'
import { NodeAuthDialog } from '@/components/dialogs/node-auth-dialog'
import { NodeRemoteConfigDialog } from '@/components/dialogs/node-remote-config-dialog'
import { NodeResourcesDialog } from '@/components/dialogs/node-resources-dialog'
import { NodeDrainDialog, type NodeMaintenanceMode } from '@/components/dialogs/node-drain-dialog'
import {
  ActionButton,
  EmptyView,
  Field,
  PageBand,
  SelectField,
  Tag,
  VantageTooltip,
} from '@/ui'
import {
  NodeCard,
  NodeInventoryDialog,
  NodeListTable,
  NodesContentSkeleton,
  NodesEmptyState,
  NodesErrorState,
  type NodeData,
  type ServerData,
} from './_components'

export default function NodesPage() {
  const t = useT()
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  const [editNode, setEditNode] = useState<NodeData | null>(null)
  const [deleteNode, setDeleteNode] = useState<NodeData | null>(null)
  const [authNode, setAuthNode] = useState<NodeData | null>(null)
  const [remoteConfigNode, setRemoteConfigNode] = useState<NodeData | null>(null)
  const [inventoryNode, setInventoryNode] = useState<NodeData | null>(null)
  const [resourcesNode, setResourcesNode] = useState<NodeData | null>(null)
  const [maintenanceTarget, setMaintenanceTarget] = useState<{
    node: NodeData
    mode: NodeMaintenanceMode
  } | null>(null)
  const [searchQuery, setSearchQuery] = useState('')

  const undrainMutation = useMutation({
    mutationFn: async (nodeId: string) => {
      await api.post(`/api/nodes/${encodeURIComponent(nodeId)}/drain/stop`)
    },
    onSuccess: () => {
      toast.success('Node undrained — accepting new server placements')
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
    },
    onError: (err) => {
      toast.error(formatError(err, 'Failed to undrain node'))
    },
  })

  const viewMode = useUIPreferencesStore((s) => s.nodesViewMode)
  const setViewMode = useUIPreferencesStore((s) => s.setNodesViewMode)
  const filterStatus = useUIPreferencesStore((s) => s.nodesStatusFilter)
  const setFilterStatus = useUIPreferencesStore((s) => s.setNodesStatusFilter)
  const resetNodesFilters = useUIPreferencesStore((s) => s.resetNodesFilters)

  const clearFilters = useCallback(() => {
    setSearchQuery('')
    resetNodesFilters()
  }, [resetNodesFilters])

  const hasActiveFilters = filterStatus !== 'all' || searchQuery.length > 0

  const { checkPermission } = usePermission()
  const canCreate = checkPermission('nodes.create')
  const canUpdate = checkPermission('nodes.update')
  const canDelete = checkPermission('nodes.delete')

  const { data: nodes, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get('/api/nodes', {
        headers: createDebugHeaders('nodes-page'),
      })
      return response.data.data as NodeData[]
    },
    staleTime: Infinity,
  })

  const { data: servers } = useQuery({
    queryKey: ['servers'],
    queryFn: async () => {
      const response = await api.get('/api/servers', {
        headers: createDebugHeaders('nodes-page'),
      })
      return normalizeServersFromApi(response.data.data as ServerData[])
    },
    staleTime: Infinity,
  })

  const filteredNodes = useMemo(() => {
    if (!nodes) return []

    const query = searchQuery.toLowerCase()
    return nodes.filter((node) => {
      const matchesSearch =
        node.name.toLowerCase().includes(query) ||
        node.hostname.toLowerCase().includes(query) ||
        node.location?.toLowerCase().includes(query)

      if (!matchesSearch) return false

      switch (filterStatus) {
        case 'connected':
          return node.isConnected
        case 'disconnected':
          return !node.isConnected
        case 'locked':
          return node.isLocked
        default:
          return true
      }
    })
  }, [nodes, searchQuery, filterStatus])

  const getNodeServers = useCallback(
    (nodeId: string) => {
      if (!servers) return []
      return servers.filter((server) => server.nodeId === nodeId)
    },
    [servers],
  )

  const stats = useMemo(() => {
    if (!nodes) return { total: 0, connected: 0, disconnected: 0, registered: 0, locked: 0 }
    const connected = nodes.filter((n) => n.isConnected).length
    return {
      total: nodes.length,
      connected,
      disconnected: nodes.length - connected,
      registered: nodes.filter((n) => n.isRegistered).length,
      locked: nodes.filter((n) => n.isLocked).length,
    }
  }, [nodes])

  const statusFilterOptions = useMemo(
    () => [
      { value: 'all', label: t('nodes.status.all', { count: stats.total }) },
      { value: 'connected', label: t('nodes.status.connected', { count: stats.connected }) },
      { value: 'disconnected', label: t('nodes.status.disconnected', { count: stats.disconnected }) },
      { value: 'locked', label: t('nodes.status.locked', { count: stats.locked }) },
    ],
    [stats.total, stats.connected, stats.disconnected, stats.locked, t],
  )

  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <PageBand title={t('nodes.title')} className="pb-0" />
          <ForbiddenState
            resource={t('nodes.title')}
            requestId={getRequestIdFromError(error)}
            description={t('nodes.forbiddenDesc')}
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageBand title={t('nodes.title')} className="pb-0" />
        <NodesErrorState error={error as Error} onRetry={() => refetch()} isRetrying={isFetching} />
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <PageBand
        title={t('nodes.title')}
        className="pb-0"
        meta={
          nodes ? (
            <>
              <Tag tone={stats.connected > 0 ? 'live' : 'neutral'}>
                {t('nodes.onlineCount', { count: stats.connected })}
              </Tag>
              {stats.locked > 0 ? (
                <Tag tone="fault">{t('nodes.lockedCount', { count: stats.locked })}</Tag>
              ) : null}
            </>
          ) : undefined
        }
        actions={
          <div className="flex items-center gap-2">
            <RefreshButton
              iconOnly
              label={t('common.refresh')}
              onRefresh={() => refetch()}
              isRefreshing={isFetching}
            />

            {canCreate ? (
              <ActionButton
                variant="primary"
                onClick={() => setCreateOpen(true)}
                leadingIcon={<Plus size={15} strokeWidth={1.5} />}
              >
                {t('nodes.addNode')}
              </ActionButton>
            ) : (
              <VantageTooltip content={t('nodes.noCreatePermission')}>
                <span className="inline-flex cursor-not-allowed">
                  <ActionButton
                    variant="primary"
                    disabled
                    className="pointer-events-none"
                    leadingIcon={<Plus size={15} strokeWidth={1.5} />}
                  >
                    {t('nodes.addNode')}
                  </ActionButton>
                </span>
              </VantageTooltip>
            )}
          </div>
        }
      />

      {isLoading ? (
        <NodesContentSkeleton />
      ) : (
        <>
          {/* Filters & search */}
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="flex flex-col gap-2 sm:flex-1 sm:flex-row sm:items-center">
              <div className="max-w-md flex-1">
                <Field
                  placeholder={t('nodes.filterPlaceholder')}
                  aria-label={t('nodes.filterPlaceholder')}
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
                />
              </div>

              <div className="w-full sm:w-[170px]">
                <SelectField
                  aria-label={t('nodes.filterByStatus')}
                  value={filterStatus}
                  onValueChange={(v) => setFilterStatus(v as NodesStatusFilter)}
                  placeholder={t('nodes.status.all', { count: stats.total })}
                  options={statusFilterOptions}
                />
              </div>

              {hasActiveFilters ? (
                <ActionButton variant="ghost" size="sm" onClick={clearFilters}>
                  {t('common.clearFilters')}
                </ActionButton>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2">
              <div
                role="group"
                aria-label={t('common.viewMode')}
                className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
              >
                <VantageTooltip content={t('common.cardGrid')}>
                  <button
                    type="button"
                    aria-label={t('common.gridView')}
                    aria-pressed={viewMode === 'grid'}
                    onClick={() => setViewMode('grid')}
                    className={cn(
                      'ae-hit-target inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-sm)]',
                      'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      viewMode === 'grid'
                        ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                        : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                    )}
                  >
                    <LayoutGrid size={15} strokeWidth={1.5} aria-hidden="true" />
                  </button>
                </VantageTooltip>
                <VantageTooltip content={t('common.compactList')}>
                  <button
                    type="button"
                    aria-label={t('common.listView')}
                    aria-pressed={viewMode === 'list'}
                    onClick={() => setViewMode('list')}
                    className={cn(
                      'ae-hit-target inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-sm)]',
                      'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      viewMode === 'list'
                        ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                        : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                    )}
                  >
                    <List size={15} strokeWidth={1.5} aria-hidden="true" />
                  </button>
                </VantageTooltip>
              </div>
            </div>
          </div>

          {!nodes?.length ? (
            <NodesEmptyState canCreate={canCreate} onCreateClick={() => setCreateOpen(true)} />
          ) : filteredNodes.length === 0 ? (
            <EmptyView
              title={t('nodes.noMatchesTitle')}
              action={
                <ActionButton variant="outline" size="sm" onClick={clearFilters}>
                  {t('common.clearFilters')}
                </ActionButton>
              }
            />
          ) : viewMode === 'list' ? (
            <NodeListTable
              nodes={filteredNodes}
              options={{
                getServers: getNodeServers,
                canUpdate,
                canDelete,
                actions: {
                  onInventory: setInventoryNode,
                  onEdit: setEditNode,
                  onDelete: setDeleteNode,
                  onAuth: setAuthNode,
                  onRemoteConfig: setRemoteConfigNode,
                  onResources: setResourcesNode,
                  onCordon: (node) => setMaintenanceTarget({ node, mode: 'cordon' }),
                  onDrain: (node) => setMaintenanceTarget({ node, mode: 'drain' }),
                  onUndrain: (node) => undrainMutation.mutate(node.id),
                },
              }}
            />
          ) : (
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
              {filteredNodes.map((node) => (
                <NodeCard
                  key={node.id}
                  node={node}
                  servers={getNodeServers(node.id)}
                  canUpdate={canUpdate}
                  canDelete={canDelete}
                  onInventory={() => setInventoryNode(node)}
                  onEdit={() => setEditNode(node)}
                  onDelete={() => setDeleteNode(node)}
                  onAuth={() => setAuthNode(node)}
                  onRemoteConfig={() => setRemoteConfigNode(node)}
                  onResources={() => setResourcesNode(node)}
                  onCordon={() => setMaintenanceTarget({ node, mode: 'cordon' })}
                  onDrain={() => setMaintenanceTarget({ node, mode: 'drain' })}
                  onUndrain={() => undrainMutation.mutate(node.id)}
                />
              ))}
            </div>
          )}
        </>
      )}

      {/* Dialogs */}
      <CreateNodeDialog open={createOpen} onOpenChange={setCreateOpen} />
      <NodeInventoryDialog
        node={inventoryNode}
        open={Boolean(inventoryNode)}
        onOpenChange={(open) => !open && setInventoryNode(null)}
      />
      {resourcesNode ? (
        <NodeResourcesDialog
          node={resourcesNode}
          open={Boolean(resourcesNode)}
          onOpenChange={(open) => !open && setResourcesNode(null)}
        />
      ) : null}
      {editNode ? (
        <EditNodeDialog
          node={editNode}
          open={Boolean(editNode)}
          onOpenChange={(open) => !open && setEditNode(null)}
        />
      ) : null}
      {deleteNode ? (
        <DeleteNodeDialog
          node={deleteNode}
          open={Boolean(deleteNode)}
          onOpenChange={(open) => !open && setDeleteNode(null)}
        />
      ) : null}
      {authNode ? (
        <NodeAuthDialog
          node={authNode}
          open={Boolean(authNode)}
          onOpenChange={(open: boolean) => !open && setAuthNode(null)}
        />
      ) : null}
      {remoteConfigNode ? (
        <NodeRemoteConfigDialog
          node={remoteConfigNode}
          open={Boolean(remoteConfigNode)}
          onOpenChange={(open: boolean) => !open && setRemoteConfigNode(null)}
        />
      ) : null}
      <NodeDrainDialog
        node={
          maintenanceTarget
            ? { id: maintenanceTarget.node.id, name: maintenanceTarget.node.name }
            : null
        }
        mode={maintenanceTarget?.mode ?? 'cordon'}
        open={Boolean(maintenanceTarget)}
        onOpenChange={(open) => {
          if (!open) setMaintenanceTarget(null)
        }}
      />
    </div>
  )
}
