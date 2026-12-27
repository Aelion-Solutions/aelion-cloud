'use client'

import { useCallback, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import type { ApiResponse, RestServerGroup, Server as CloudServer } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { useT } from '@/lib/i18n'
import { normalizeServersFromApi, type NormalizedServer } from '@/lib/server-normalize'
import {
  ActionButton,
  EmptyView,
  Field,
  PageBand,
  SelectField,
  SkeletonBlock,
  Tag,
  VantageTooltip,
} from '@/ui'
import {
  Plus,
  Layers,
  AlertCircle,
  Search,
  LayoutGrid,
  List,
  RefreshCw,
  ShieldX,
} from 'lucide-react'
import { CreateGroupDialog } from '@/components/dialogs/create-group-dialog'
import { EditGroupDialog } from '@/components/dialogs/edit-group-dialog'
import { DeleteGroupDialog } from '@/components/dialogs/delete-group-dialog'
import { GroupAccessDialog } from '@/components/dialogs/group-access-dialog'
import { TemplateRolloutDialog } from '@/components/dialogs/template-rollout-dialog'
import { CapacityDrainDialog } from '@/components/dialogs/capacity-drain-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { usePermission } from '@/hooks/use-permission'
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
  extractErrorRequestId,
  isForbiddenHttpError,
  normalizeGroupStatus,
  isGroupAutoscaled,
  isGroupMemberDisplayUnhealthy,
  type GroupListItem,
} from './_components'

export default function GroupsPage() {
  const t = useT()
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
    const stats = new Map<string, { serverCount: number; unhealthyCount: number }>()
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

  const filterCounts = useMemo(() => {
    const counts = {
      total: 0,
      active: 0,
      paused: 0,
      scaling: 0,
      error: 0,
      autoscaled: 0,
      static: 0,
    }
    for (const group of groups ?? []) {
      counts.total += 1
      const status = normalizeGroupStatus(group.status)
      if (status === 'active') counts.active += 1
      else if (status === 'paused') counts.paused += 1
      else if (status === 'scaling') counts.scaling += 1
      else if (status === 'error') counts.error += 1

      if (isGroupAutoscaled(group)) counts.autoscaled += 1
      else counts.static += 1
    }
    return counts
  }, [groups])

  const statusOptions = useMemo(
    () => [
      { value: 'all', label: t('groups.status.all', { count: filterCounts.total }) },
      { value: 'active', label: t('groups.status.active', { count: filterCounts.active }) },
      { value: 'paused', label: t('groups.status.paused', { count: filterCounts.paused }) },
      { value: 'scaling', label: t('groups.status.scaling', { count: filterCounts.scaling }) },
      { value: 'error', label: t('groups.status.error', { count: filterCounts.error }) },
    ],
    [filterCounts, t],
  )

  const modeOptions = useMemo(
    () => [
      { value: 'all', label: t('groups.mode.all') },
      { value: 'autoscaled', label: t('groups.mode.autoscaled', { count: filterCounts.autoscaled }) },
      { value: 'static', label: t('groups.mode.manual', { count: filterCounts.static }) },
    ],
    [filterCounts.autoscaled, filterCounts.static, t],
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
      toast.error(
        formatError(
          getApiErrorMessage(mutationError, 'Failed to update scaling status'),
          'Failed to update scaling status',
        ),
      )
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
      toast.error(
        formatError(
          getApiErrorMessage(mutationError, 'Failed to cancel capacity drain'),
          'Failed to cancel capacity drain',
        ),
      )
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
      toast.error(
        formatError(
          getApiErrorMessage(mutationError, 'Failed to cancel template rollout'),
          'Failed to cancel template rollout',
        ),
      )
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
      toast.error(
        formatError(
          getApiErrorMessage(mutationError, 'Failed to reset heal circuit breaker'),
          'Failed to reset heal circuit breaker',
        ),
      )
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
        toast.info('Template sync started', { description: 'Syncing template archive to nodes' })
      } else {
        toast.success('Template sync queued')
      }
    },
    onError: (mutationError: unknown) => {
      toast.error(
        formatError(
          getApiErrorMessage(mutationError, 'Failed to sync template'),
          'Failed to sync template',
        ),
      )
    },
  })

  if (isError) {
    if (isForbiddenHttpError(error)) {
      const requestId = extractErrorRequestId(error)
      return (
        <div className="space-y-4">
          <PageBand title={t('groups.title')} className="pb-0" />
          <EmptyView
            icon={ShieldX}
            title={t('common.accessDenied')}
            description={t('groups.forbiddenDesc')}
            action={
              requestId ? <Tag tone="mono">Ref {requestId}</Tag> : undefined
            }
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageBand title={t('groups.title')} className="pb-0" />
        <EmptyView
          icon={AlertCircle}
          title={t('groups.loadErrorTitle')}
          description={formatError(error, 'Unable to load server groups')}
          action={
            <ActionButton
              variant="secondary"
              loading={isFetching}
              leadingIcon={<RefreshCw size={15} strokeWidth={1.5} />}
              onClick={() => void refetch()}
            >
              {t('common.retry')}
            </ActionButton>
          }
        />
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <PageBand
        title={t('groups.title')}
        className="pb-0"
        meta={
          groups ? (
            <Tag tone="mono">
              {t(groups.length === 1 ? 'groups.countSingular' : 'groups.countPlural', {
                count: groups.length,
              })}
            </Tag>
          ) : undefined
        }
        actions={
          <>
            <RefreshButton
              iconOnly
              label={t('common.refresh')}
              onRefresh={() => refetch()}
              isRefreshing={isFetching}
            />
            {canCreate ? (
              <ActionButton
                variant="primary"
                leadingIcon={<Plus size={15} strokeWidth={1.5} />}
                onClick={() => setCreateOpen(true)}
              >
                {t('groups.create')}
              </ActionButton>
            ) : (
              <VantageTooltip content={t('groups.noCreatePermission')}>
                <span className="inline-flex cursor-not-allowed">
                  <ActionButton
                    variant="primary"
                    disabled
                    className="pointer-events-none"
                    leadingIcon={<Plus size={15} strokeWidth={1.5} />}
                  >
                    {t('groups.create')}
                  </ActionButton>
                </span>
              </VantageTooltip>
            )}
          </>
        }
      />

      {isLoading ? (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {Array.from({ length: 6 }).map((_, idx) => (
            <div
              key={idx}
              className="space-y-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4"
            >
              <SkeletonBlock className="h-5 w-40" />
              <SkeletonBlock className="h-4 w-56" />
              <div className="grid grid-cols-3 gap-2 pt-2">
                <SkeletonBlock className="h-12 w-full" />
                <SkeletonBlock className="h-12 w-full" />
                <SkeletonBlock className="h-12 w-full" />
              </div>
            </div>
          ))}
        </div>
      ) : (
        <>
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="flex flex-col gap-2 sm:flex-1 sm:flex-row sm:flex-wrap sm:items-center">
              <Field
                wrapperClassName="max-w-md flex-1"
                leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
                placeholder={t('groups.filterPlaceholder')}
                aria-label={t('groups.filterPlaceholder')}
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
              />

              <SelectField
                aria-label={t('groups.filterByStatus')}
                className="w-full sm:w-[168px]"
                value={filterStatus}
                onValueChange={(v) => setFilterStatus(v as GroupsStatusFilter)}
                options={statusOptions}
                placeholder={t('groups.status.all', { count: filterCounts.total })}
              />

              <SelectField
                aria-label={t('groups.filterByMode')}
                className="w-full sm:w-[160px]"
                value={filterMode}
                onValueChange={(v) => setFilterMode(v as GroupsModeFilter)}
                options={modeOptions}
                placeholder={t('groups.mode.all')}
              />

              {hasActiveFilters ? (
                <ActionButton variant="ghost" size="sm" onClick={clearFilters}>
                  {t('common.clearFilters')}
                </ActionButton>
              ) : null}
            </div>

            <div className="flex items-center justify-end gap-2">
              <div
                role="group"
                aria-label={t('common.viewLayout')}
                className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
              >
                <VantageTooltip content={t('common.cardGrid')}>
                  <button
                    type="button"
                    aria-label={t('common.gridView')}
                    aria-pressed={viewMode === 'grid'}
                    onClick={() => setViewMode('grid')}
                    className={cn(
                      'ae-hit-target inline-flex h-7 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      viewMode === 'grid'
                        ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                        : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                    )}
                  >
                    <LayoutGrid size={14} strokeWidth={1.5} aria-hidden="true" />
                  </button>
                </VantageTooltip>
                <VantageTooltip content={t('common.compactLedger')}>
                  <button
                    type="button"
                    aria-label={t('common.listView')}
                    aria-pressed={viewMode === 'list'}
                    onClick={() => setViewMode('list')}
                    className={cn(
                      'ae-hit-target inline-flex h-7 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      viewMode === 'list'
                        ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                        : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                    )}
                  >
                    <List size={14} strokeWidth={1.5} aria-hidden="true" />
                  </button>
                </VantageTooltip>
              </div>
            </div>
          </div>

          {!groups?.length ? (
            <EmptyView
              icon={Layers}
              title={t('groups.emptyTitle')}
              description={
                canCreate
                  ? t('groups.emptyDescCreate')
                  : t('groups.emptyDescContact')
              }
              action={
                <ActionButton
                  variant="primary"
                  leadingIcon={<Plus size={15} strokeWidth={1.5} />}
                  onClick={() => setCreateOpen(true)}
                  disabled={!canCreate}
                >
                  {t('groups.createFirst')}
                </ActionButton>
              }
            />
          ) : filteredGroups.length === 0 ? (
            <EmptyView
              icon={Search}
              title={t('groups.noMatchesTitle')}
              action={
                <ActionButton variant="secondary" size="sm" onClick={clearFilters}>
                  {t('common.clearFilters')}
                </ActionButton>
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
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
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
      {editGroup ? (
        <EditGroupDialog
          group={editGroup}
          open={!!editGroup}
          onOpenChange={(open) => !open && setEditGroup(null)}
        />
      ) : null}
      {deleteGroup ? (
        <DeleteGroupDialog
          group={deleteGroup}
          serverCount={getServerCount(deleteGroup.id)}
          open={!!deleteGroup}
          onOpenChange={(open) => !open && setDeleteGroup(null)}
        />
      ) : null}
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
