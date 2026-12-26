'use client'

import { useState, useMemo, useCallback } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { ForbiddenState, isForbiddenError, getRequestIdFromError } from '@/components/forbidden-state'
import { PageHeader, PanelEmpty } from '@/components/shell'
import { Plus, Search, LayoutGrid, List } from 'lucide-react'
import { CreateNodeDialog } from '@/components/dialogs/create-node-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { EditNodeDialog } from '@/components/dialogs/edit-node-dialog'
import { DeleteNodeDialog } from '@/components/dialogs/delete-node-dialog'
import { NodeAuthDialog } from '@/components/dialogs/node-auth-dialog'
import { NodeRemoteConfigDialog } from '@/components/dialogs/node-remote-config-dialog'
import { NodeResourcesDialog } from '@/components/dialogs/node-resources-dialog'
import { NodeDrainDialog, type NodeMaintenanceMode } from '@/components/dialogs/node-drain-dialog'
import { usePermission } from '@/hooks/use-permission'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { normalizeServersFromApi } from '@/lib/server-normalize'
import {
  useUIPreferencesStore,
  type NodesStatusFilter,
} from '@/stores/ui-preferences'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'
import {
  NodeStatsCards,
  NodeCard,
  NodeListTable,
  NodeInventoryDialog,
  NodesContentSkeleton,
  NodesEmptyState,
  NodesErrorState,
  type NodeData,
  type ServerData,
} from './_components'

export default function NodesPage() {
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
      toast.error(getApiErrorMessage(err, 'Failed to undrain node'))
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

  // Permission checks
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

  // Filter and search nodes
  const filteredNodes = useMemo(() => {
    if (!nodes) return []
    
    return nodes.filter((node) => {
      // Search filter
      const matchesSearch = 
        node.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
        node.hostname.toLowerCase().includes(searchQuery.toLowerCase()) ||
        node.location?.toLowerCase().includes(searchQuery.toLowerCase())
      
      if (!matchesSearch) return false
      
      // Status filter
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

  const getNodeServers = useCallback((nodeId: string) => {
    if (!servers) return []
    return servers.filter((server) => server.nodeId === nodeId)
  }, [servers])

  // Stats
  const stats = useMemo(() => {
    if (!nodes) return { total: 0, connected: 0, registered: 0, locked: 0 }
    return {
      total: nodes.length,
      connected: nodes.filter(n => n.isConnected).length,
      registered: nodes.filter(n => n.isRegistered).length,
      locked: nodes.filter(n => n.isLocked).length,
    }
  }, [nodes])

  // Error state
  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <PageHeader
            title="Nodes"
            description="Manage your server infrastructure"
          />
          <ForbiddenState
            resource="Nodes"
            requestId={getRequestIdFromError(error)}
            description="You don't have permission to view nodes."
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageHeader
          title="Nodes"
          description="Manage your server infrastructure"
        />
        <NodesErrorState error={error as Error} onRetry={() => refetch()} isRetrying={isFetching} />
      </div>
    )
  }

  return (
    <div className="space-y-4 page-enter">
      <PageHeader
        title="Nodes"
        description={`${stats.connected} of ${stats.total} nodes connected`}
        actions={
          <div className="flex items-center gap-2">
            <RefreshButton
              iconOnly
              onRefresh={() => refetch()}
            />
            
            {canCreate ? (
              <Button onClick={() => setCreateOpen(true)} size="sm">
                <Plus className="mr-1.5 h-3.5 w-3.5" />
                Add Node
              </Button>
            ) : (
              <Tooltip>
                <TooltipTrigger asChild>
                  <span className="inline-flex cursor-not-allowed">
                    <Button disabled className="pointer-events-none" size="sm">
                      <Plus className="mr-1.5 h-3.5 w-3.5" />
                      Add Node
                    </Button>
                  </span>
                </TooltipTrigger>
                <TooltipContent>You don&apos;t have permission to create nodes</TooltipContent>
              </Tooltip>
            )}
          </div>
        }
      />

      {isLoading ? (
        <NodesContentSkeleton />
      ) : (
        <>
      {/* Stats Cards */}
      <NodeStatsCards
        total={stats.total}
        connected={stats.connected}
        registered={stats.registered}
        locked={stats.locked}
      />

      {/* Filters & Search */}
      <div className="flex flex-col gap-3 sm:flex-row">
        <div className="relative max-w-md flex-1">
          <Search className="absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            placeholder="Search nodes..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="pl-9"
          />
        </div>
        
        <div className="flex items-center gap-2">
          <Select value={filterStatus} onValueChange={(v) => setFilterStatus(v as NodesStatusFilter)}>
            <SelectTrigger className="w-[140px]">
              <SelectValue placeholder="Filter" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All Nodes</SelectItem>
              <SelectItem value="connected">Connected</SelectItem>
              <SelectItem value="disconnected">Disconnected</SelectItem>
              <SelectItem value="locked">Locked</SelectItem>
            </SelectContent>
          </Select>

          {hasActiveFilters && (
            <Button variant="ghost" size="sm" onClick={clearFilters}>
              Clear filters
            </Button>
          )}

          <div className="flex items-center rounded-md border border-border/70">
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className={cn('h-8 w-8 rounded-r-none', viewMode === 'grid' && 'bg-muted')}
                  onClick={() => setViewMode('grid')}
                  aria-label="Grid view"
                >
                  <LayoutGrid className="h-3.5 w-3.5" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Card grid</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className={cn('h-8 w-8 rounded-l-none', viewMode === 'list' && 'bg-muted')}
                  onClick={() => setViewMode('list')}
                  aria-label="List view"
                >
                  <List className="h-3.5 w-3.5" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Compact list</TooltipContent>
            </Tooltip>
          </div>
        </div>
      </div>

      {/* Empty State */}
      {!nodes?.length ? (
        <NodesEmptyState canCreate={canCreate} onCreateClick={() => setCreateOpen(true)} />
      ) : filteredNodes.length === 0 ? (
        <PanelEmpty
          title="No nodes match your filters"
          action={
            <Button variant="link" onClick={clearFilters}>
              Clear filters
            </Button>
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
        <div className="grid gap-3 animate-stagger md:grid-cols-2 xl:grid-cols-3">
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
        open={!!inventoryNode}
        onOpenChange={(open) => !open && setInventoryNode(null)}
      />
      {resourcesNode && (
        <NodeResourcesDialog
          node={resourcesNode}
          open={!!resourcesNode}
          onOpenChange={(open) => !open && setResourcesNode(null)}
        />
      )}
      {editNode && (
        <EditNodeDialog 
          node={editNode} 
          open={!!editNode} 
          onOpenChange={(open) => !open && setEditNode(null)} 
        />
      )}
      {deleteNode && (
        <DeleteNodeDialog 
          node={deleteNode} 
          open={!!deleteNode} 
          onOpenChange={(open) => !open && setDeleteNode(null)} 
        />
      )}
      {authNode && (
        <NodeAuthDialog 
          node={authNode} 
          open={!!authNode} 
          onOpenChange={(open: boolean) => !open && setAuthNode(null)} 
        />
      )}
      {remoteConfigNode && (
        <NodeRemoteConfigDialog 
          node={remoteConfigNode} 
          open={!!remoteConfigNode} 
          onOpenChange={(open: boolean) => !open && setRemoteConfigNode(null)} 
        />
      )}
      <NodeDrainDialog
        node={maintenanceTarget ? { id: maintenanceTarget.node.id, name: maintenanceTarget.node.name } : null}
        mode={maintenanceTarget?.mode ?? 'cordon'}
        open={Boolean(maintenanceTarget)}
        onOpenChange={(open) => {
          if (!open) setMaintenanceTarget(null)
        }}
      />
    </div>
  )
}
