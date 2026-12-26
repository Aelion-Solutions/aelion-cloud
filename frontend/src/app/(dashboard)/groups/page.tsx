'use client'

import { useCallback, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import type { ApiResponse, RestServerGroup, Server as CloudServer } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { normalizeServersFromApi, type NormalizedServer } from '@/lib/server-normalize'
import { PageHeader, PanelShell, PanelBody, PanelEmpty } from '@/components/shell'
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
import { Plus, Layers, AlertCircle, Search, LayoutGrid, List } from 'lucide-react'
import { CreateGroupDialog } from '@/components/dialogs/create-group-dialog'
import { EditGroupDialog } from '@/components/dialogs/edit-group-dialog'
import { DeleteGroupDialog } from '@/components/dialogs/delete-group-dialog'
import { GroupAccessDialog } from '@/components/dialogs/group-access-dialog'
import { TemplateRolloutDialog } from '@/components/dialogs/template-rollout-dialog'
import { CapacityDrainDialog } from '@/components/dialogs/capacity-drain-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { ResourceCardGridSkeleton } from '@/components/ui/table-skeleton'
import { usePermission } from '@/hooks/use-permission'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import {
  useUIPreferencesStore,
  type GroupsStatusFilter,
  type GroupsModeFilter,
} from '@/stores/ui-preferences'
import {
  GroupCard,
  GroupListTable,
  normalizeGroupStatus,
  isGroupAutoscaled,
  isGroupMemberDisplayUnhealthy,
  type GroupListItem,
} from './_components'

export default function GroupsPage() {
  const router = useRouter()
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  const [editGroup, setEditGroup] = useState<GroupListItem | null>(null)
  const [deleteGroup, setDeleteGroup] = useState<GroupListItem | null>(null)
  const [rolloutGroup, setRolloutGroup] = useState<GroupListItem | null>(null)
  const [rolloutMode, setRolloutMode] = useState<'gradual' | 'full' | null>(null)
  const [drainGroup, setDrainGroup] = useState<GroupListItem | null>(null)
  const [accessGroup, setAccessGroup] = useState<GroupListItem | null>(null)
  const [searchQuery, setSearchQuery] = useState('')

  const viewMode = useUIPreferencesStore((s) => s.groupsViewMode)
  const setViewMode = useUIPreferencesStore((s) => s.setGroupsViewMode)
  const filterStatus = useUIPreferencesStore((s) => s.groupsStatusFilter)
  const setFilterStatus = useUIPreferencesStore((s) => s.setGroupsStatusFilter)
  const filterMode = useUIPreferencesStore((s) => s.groupsModeFilter)
  const setFilterMode = useUIPreferencesStore((s) => s.setGroupsModeFilter)
  const resetGroupsFilters = useUIPreferencesStore((s) => s.resetGroupsFilters)

  const clearFilters = useCallback(() => {
    setSearchQuery('')
    resetGroupsFilters()
  }, [resetGroupsFilters])

  const hasActiveFilters =
    filterStatus !== 'all' || filterMode !== 'all' || searchQuery.length > 0

  const { checkPermission } = usePermission()
  const canCreate = checkPermission('server_groups.create')
  const canUpdate = checkPermission('server_groups.update')
  const canDelete = checkPermission('server_groups.delete')

  const { data: groups, isLoading, isError, error, refetch, isFetching } = useQuery<GroupListItem[]>({
    queryKey: ['groups'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<GroupListItem[]>>('/api/groups')
      return response.data.data || []
    },
    staleTime: Infinity,
  })

  // Live membership comes from the servers cache (panel create/delete/status), not the
  // frozen group.servers snapshot which only updates on group* events.
  const { data: servers } = useQuery({
    queryKey: ['servers'],
    queryFn: async (): Promise<NormalizedServer<CloudServer>[]> => {
      const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers')
      return normalizeServersFromApi(response.data.data)
    },
    staleTime: Infinity,
  })

  const groupLiveStats = useMemo(() => {
    const stats = new Map<
      string,
      { serverCount: number; unhealthyCount: number }
    >()
    for (const server of servers ?? []) {
      if (!server.groupId) continue
      const entry = stats.get(server.groupId) ?? {
        serverCount: 0,
        unhealthyCount: 0,
      }
      entry.serverCount += 1
      if (isGroupMemberDisplayUnhealthy(server)) {
        entry.unhealthyCount += 1
      }
      stats.set(server.groupId, entry)
    }
    return stats
  }, [servers])

  const getServerCount = useCallback(
    (groupId: string) => {
      const live = groupLiveStats.get(groupId)
      if (servers) return live?.serverCount ?? 0
      const group = groups?.find((item) => item.id === groupId)
      return group?.servers?.length ?? 0
    },
    [groupLiveStats, servers, groups],
  )

  const getUnhealthyCount = useCallback(
    (groupId: string) => groupLiveStats.get(groupId)?.unhealthyCount ?? 0,
    [groupLiveStats],
  )

  const filteredGroups = useMemo(() => {
    if (!groups) return []
    const query = searchQuery.trim().toLowerCase()

    return groups.filter((group) => {
      const status = normalizeGroupStatus(group.status)
      if (filterStatus !== 'all' && status !== filterStatus) return false

      const autoscaled = isGroupAutoscaled(group)
      if (filterMode === 'autoscaled' && !autoscaled) return false
      if (filterMode === 'static' && autoscaled) return false

      if (!query) return true
      const haystack = [group.name, group.description, group.template?.name]
        .filter(Boolean)
        .join(' ')
        .toLowerCase()
      return haystack.includes(query)
    })
  }, [groups, searchQuery, filterStatus, filterMode])

  const toggleScalingMutation = useMutation({
    mutationFn: async ({ groupId, resume }: { groupId: string; resume: boolean }) => {
      await api.put(`/api/groups/${groupId}`, { status: resume ? 'active' : 'paused' })
    },
    onSuccess: (_data, variables) => {
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      toast.success(variables.resume ? 'Scaling resumed' : 'Scaling paused')
    },
    onError: (mutationError: unknown) => {
      toast.error(getApiErrorMessage(mutationError, 'Failed to update scaling status'))
    },
  })

  const cancelDrainMutation = useMutation({
    mutationFn: async (groupId: string) => {
      const response = await api.post<ApiResponse<RestServerGroup>>(
        `/api/groups/${groupId}/drain-capacity/cancel`,
      )
      return response.data.data
    },
    onSuccess: (updated) => {
      if (updated) {
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) => {
          if (!Array.isArray(current)) return current
          return current.map((item) => (item.id === updated.id ? { ...item, ...updated } : item))
        })
      }
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      void queryClient.invalidateQueries({ queryKey: ['servers'] })
      toast.success('Capacity drain cancelled')
    },
    onError: (mutationError: unknown) => {
      toast.error(getApiErrorMessage(mutationError, 'Failed to cancel capacity drain'))
    },
  })

  const cancelRolloutMutation = useMutation({
    mutationFn: async (groupId: string) => {
      const response = await api.post<ApiResponse<RestServerGroup>>(
        `/api/groups/${groupId}/template-rollout/cancel`,
      )
      return response.data.data
    },
    onSuccess: (updated) => {
      if (updated) {
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) => {
          if (!Array.isArray(current)) return current
          return current.map((item) => (item.id === updated.id ? { ...item, ...updated } : item))
        })
      }
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      toast.success('Template rollout cancelled')
    },
    onError: (mutationError: unknown) => {
      toast.error(getApiErrorMessage(mutationError, 'Failed to cancel template rollout'))
    },
  })

  const resetHealCircuitMutation = useMutation({
    mutationFn: async (groupId: string) => {
      const response = await api.post<ApiResponse<RestServerGroup>>(
        `/api/groups/${groupId}/heal-circuit/reset`,
      )
      return response.data.data
    },
    onSuccess: (updated) => {
      if (updated) {
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) => {
          if (!Array.isArray(current)) return current
          return current.map((item) => (item.id === updated.id ? { ...item, ...updated } : item))
        })
      }
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      toast.success('Heal circuit breaker reset')
    },
    onError: (mutationError: unknown) => {
      toast.error(getApiErrorMessage(mutationError, 'Failed to reset heal circuit breaker'))
    },
  })

  const syncTemplateMutation = useMutation({
    mutationFn: async ({ templateId, nodeIds }: { templateId: string; nodeIds: string[] }) => {
      const response = await api.post<ApiResponse<{ jobId: string }>>(
        `/api/templates/${templateId}/sync`,
        { nodeIds },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      if (data?.jobId) {
        toast.info('Template sync started', { description: 'This may take a second.' })
      } else {
        toast.success('Template sync queued')
      }
    },
    onError: (mutationError: unknown) => {
      toast.error(getApiErrorMessage(mutationError, 'Failed to sync template'))
    },
  })

  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <PageHeader
            title="Game Server Groups"
            description="Organize and manage server groups with auto-scaling"
          />
          <ForbiddenState
            resource="Game Server Groups"
            requestId={getRequestIdFromError(error)}
            description="You don't have permission to view server groups."
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageHeader
          title="Game Server Groups"
          description="Organize and manage server groups with auto-scaling"
        />
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={AlertCircle}
              title="Failed to load groups"
              description={error instanceof Error ? error.message : 'An unexpected error occurred'}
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
      </div>
    )
  }

  return (
    <div className="space-y-4 page-enter">
      <PageHeader
        title="Game Server Groups"
        description="Organize and manage server groups with auto-scaling"
        actions={
          <>
            <RefreshButton iconOnly onRefresh={() => refetch()} />
            {canCreate ? (
              <Button onClick={() => setCreateOpen(true)}>
                <Plus className="h-4 w-4 mr-2" />
                Create Group
              </Button>
            ) : (
              <Tooltip>
                <TooltipTrigger asChild>
                  <span className="inline-flex cursor-not-allowed">
                    <Button disabled className="pointer-events-none">
                      <Plus className="h-4 w-4 mr-2" />
                      Create Group
                    </Button>
                  </span>
                </TooltipTrigger>
                <TooltipContent>
                  <p>You don&apos;t have permission to create groups</p>
                </TooltipContent>
              </Tooltip>
            )}
          </>
        }
      />

      {isLoading ? (
        <ResourceCardGridSkeleton cards={6} variant="group" />
      ) : (
        <>
          <div className="flex flex-col gap-3 sm:flex-row">
            <div className="relative max-w-md flex-1">
              <Search className="absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                placeholder="Search groups..."
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-9"
              />
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <Select
                value={filterStatus}
                onValueChange={(v) => setFilterStatus(v as GroupsStatusFilter)}
              >
                <SelectTrigger className="w-[140px]">
                  <SelectValue placeholder="Status" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All statuses</SelectItem>
                  <SelectItem value="active">Active</SelectItem>
                  <SelectItem value="paused">Paused</SelectItem>
                  <SelectItem value="scaling">Scaling</SelectItem>
                  <SelectItem value="error">Error</SelectItem>
                </SelectContent>
              </Select>

              <Select
                value={filterMode}
                onValueChange={(v) => setFilterMode(v as GroupsModeFilter)}
              >
                <SelectTrigger className="w-[140px]">
                  <SelectValue placeholder="Mode" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All modes</SelectItem>
                  <SelectItem value="autoscaled">Autoscaled</SelectItem>
                  <SelectItem value="static">Manual</SelectItem>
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

          {!groups?.length ? (
            <PanelShell>
              <PanelBody>
                <PanelEmpty
                  icon={Layers}
                  title="No server groups created"
                  action={
                    <>
                      <Button onClick={() => setCreateOpen(true)} disabled={!canCreate}>
                        <Plus className="h-4 w-4 mr-2" />
                        Create your first group
                      </Button>
                      {!canCreate && (
                        <p className="text-xs text-muted-foreground mt-2">
                          Contact an Administrator to create groups
                        </p>
                      )}
                    </>
                  }
                />
              </PanelBody>
            </PanelShell>
          ) : filteredGroups.length === 0 ? (
            <PanelEmpty
              title="No groups match your filters"
              action={
                <Button variant="link" onClick={clearFilters}>
                  Clear filters
                </Button>
              }
            />
          ) : viewMode === 'list' ? (
            <GroupListTable
              groups={filteredGroups}
              options={{
                getServerCount,
                getUnhealthyCount,
                canUpdate,
                canDelete,
                isToggleScalingPending: toggleScalingMutation.isPending,
                isDrainPending: cancelDrainMutation.isPending,
                isCancelRolloutPending: cancelRolloutMutation.isPending,
                isResetHealCircuitPending: resetHealCircuitMutation.isPending,
                actions: {
                  onAccess: setAccessGroup,
                  onEdit: setEditGroup,
                  onDelete: setDeleteGroup,
                  onViewServers: (group) => router.push(`/servers?groupId=${group.id}`),
                  onToggleScaling: (group, resume) =>
                    toggleScalingMutation.mutate({ groupId: group.id, resume }),
                  onDrainCapacity: setDrainGroup,
                  onCancelDrain: (group) => cancelDrainMutation.mutate(group.id),
                  onCancelRollout: (group) => cancelRolloutMutation.mutate(group.id),
                  onResetHealCircuit: (group) => resetHealCircuitMutation.mutate(group.id),
                },
              }}
            />
          ) : (
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3 animate-stagger">
              {filteredGroups.map((group) => (
                <GroupCard
                  key={group.id}
                  group={group}
                  options={{
                    serverCount: getServerCount(group.id),
                    unhealthyCount: getUnhealthyCount(group.id),
                    canUpdate,
                    canDelete,
                    isToggleScalingPending: toggleScalingMutation.isPending,
                    isSyncTemplatePending: syncTemplateMutation.isPending,
                    isDrainPending: cancelDrainMutation.isPending,
                    isCancelRolloutPending: cancelRolloutMutation.isPending,
                    isResetHealCircuitPending: resetHealCircuitMutation.isPending,
                    actions: {
                      onAccess: () => setAccessGroup(group),
                      onEdit: () => setEditGroup(group),
                      onDelete: () => setDeleteGroup(group),
                      onViewServers: () => router.push(`/servers?groupId=${group.id}`),
                      onToggleScaling: (resume) =>
                        toggleScalingMutation.mutate({ groupId: group.id, resume }),
                      onSyncTemplate: () => {
                        if (!group.templateSync) return
                        syncTemplateMutation.mutate({
                          templateId: group.templateId,
                          nodeIds: group.templateSync.requiredNodeIds,
                        })
                      },
                      onRollout: (mode) => {
                        setRolloutGroup(group)
                        setRolloutMode(mode)
                      },
                      onCancelRollout: () => cancelRolloutMutation.mutate(group.id),
                      onResetHealCircuit: () => resetHealCircuitMutation.mutate(group.id),
                      onDrainCapacity: () => setDrainGroup(group),
                      onCancelDrain: () => cancelDrainMutation.mutate(group.id),
                    },
                  }}
                />
              ))}
            </div>
          )}
        </>
      )}

      <CreateGroupDialog open={createOpen} onOpenChange={setCreateOpen} />
      {editGroup && (
        <EditGroupDialog
          group={editGroup}
          open={!!editGroup}
          onOpenChange={(open) => !open && setEditGroup(null)}
        />
      )}
      {deleteGroup && (
        <DeleteGroupDialog
          group={deleteGroup}
          serverCount={getServerCount(deleteGroup.id)}
          open={!!deleteGroup}
          onOpenChange={(open) => !open && setDeleteGroup(null)}
        />
      )}
      <TemplateRolloutDialog
        group={rolloutGroup}
        mode={rolloutMode}
        open={!!rolloutGroup && !!rolloutMode}
        onOpenChange={(open) => {
          if (!open) {
            setRolloutGroup(null)
            setRolloutMode(null)
          }
        }}
      />
      <CapacityDrainDialog
        group={drainGroup}
        open={!!drainGroup}
        onOpenChange={(open) => {
          if (!open) {
            setDrainGroup(null)
          }
        }}
      />
      <GroupAccessDialog
        groupId={accessGroup?.id ?? null}
        groupName={accessGroup?.name ?? ''}
        open={!!accessGroup}
        onOpenChange={(open) => !open && setAccessGroup(null)}
      />
    </div>
  )
}
