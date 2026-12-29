'use client'

import { useCallback, useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import { JobStatus, TemplateCategory, templateCategoryToJSON } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { useI18n } from '@/lib/i18n'
import { useJob } from '@/hooks/use-job'
import { usePermission } from '@/hooks/use-permission'
import { toast } from 'sonner'
import {
  ActionButton,
  EmptyView,
  Field,
  PageBand,
  SelectField,
  SkeletonBlock,
  Tag,
  ViewModeToggle,
  useViewMode,
} from '@/ui'
import {
  Plus,
  FileCode,
  AlertCircle,
  Filter,
  RefreshCw,
  Search,
  ShieldX,
} from 'lucide-react'
import { CreateTemplateDialog } from '@/components/dialogs/create-template-dialog'
import { EditTemplateDialog } from '@/components/dialogs/edit-template-dialog'
import { DeleteTemplateDialog } from '@/components/dialogs/delete-template-dialog'
import { TemplateFileManagerDialog } from '@/components/dialogs/template-file-manager-dialog'
import { TemplateModulesDialog } from '@/components/dialogs/template-modules-dialog'
import { TemplateSyncStatusDialog } from '@/components/dialogs/template-sync-status-dialog'
import { TemplateDriftDialog } from '@/components/dialogs/template-drift-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { TEMPLATE_CATEGORY_OPTIONS, getTemplateCategoryLabel } from '@/lib/runtime-options'
import { TemplateCard } from './_components/template-card'
import {
  extractRequestId,
  isForbiddenHttpError,
  type EditableTemplate,
  type TemplateItemActions,
} from './_components/template-helpers'
import { TemplateListTable } from './_components/template-list-table'

interface TemplateSyncJobResponse {
  jobId: string
}

export default function TemplatesPage() {
  const { t } = useI18n()
  const { checkPermission } = usePermission()
  const canCreateTemplates = checkPermission('templates.create')
  const canUpdateTemplates = checkPermission('templates.update')
  const canDeleteTemplates = checkPermission('templates.delete')
  const queryClient = useQueryClient()
  const [viewMode, setViewMode] = useViewMode('aelion-templates-view-mode', 'cards')
  const [createOpen, setCreateOpen] = useState(false)
  const [editTemplate, setEditTemplate] = useState<EditableTemplate | null>(null)
  const [modulesTemplate, setModulesTemplate] = useState<EditableTemplate | null>(null)
  const [deleteTemplate, setDeleteTemplate] = useState<EditableTemplate | null>(null)
  const [fileManagerTemplateId, setFileManagerTemplateId] = useState<string | null>(null)
  const [categoryFilter, setCategoryFilter] = useState<string>('all')
  const [searchQuery, setSearchQuery] = useState<string>('')
  const [syncingTemplate, setSyncingTemplate] = useState<string | null>(null)
  const [activeSyncJobId, setActiveSyncJobId] = useState<string | null>(null)
  const [syncStatusDialogOpen, setSyncStatusDialogOpen] = useState(false)
  const [selectedTemplateForSync, setSelectedTemplateForSync] = useState<EditableTemplate | null>(null)
  const [selectedTemplateForDrift, setSelectedTemplateForDrift] = useState<EditableTemplate | null>(null)

  const { data: templates, isLoading, isError, error, refetch, isFetching } = useQuery<
    EditableTemplate[]
  >({
    queryKey: ['templates'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<EditableTemplate[]>>('/api/templates')
      return response.data.data || []
    },
    refetchInterval: (query) =>
      query.state.data?.some((item) => item.nodeSync?.some((node) => (node.status as unknown as string) === 'syncing'))
        ? 3000
        : false,
  })

  const { data: syncJob } = useJob(activeSyncJobId, !!activeSyncJobId)

  useEffect(() => {
    if (!syncJob || !activeSyncJobId) return

    if (syncJob.status === JobStatus.COMPLETED) {
      toast.success('Template sync completed')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      setSyncingTemplate(null)
      setActiveSyncJobId(null)
    } else if (syncJob.status === JobStatus.FAILED) {
      toast.error(formatError(syncJob.error, 'Template sync failed'))
      setSyncingTemplate(null)
      setActiveSyncJobId(null)
    }
  }, [syncJob, activeSyncJobId, queryClient])

  const syncMutation = useMutation({
    mutationFn: async (templateId: string) => {
      const response = await api.post<ApiResponse<TemplateSyncJobResponse>>(
        `/api/templates/${templateId}/sync`,
        { syncAll: true },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      if (data?.jobId) {
        setActiveSyncJobId(data.jobId)
        toast.info('Template sync started', { description: 'Syncing template archive to nodes' })
      } else {
        toast.error('Failed to queue template sync')
        setSyncingTemplate(null)
      }
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
    },
    onError: (mutationError: unknown) => {
      toast.error(
        formatError(
          getApiErrorMessage(mutationError, 'Failed to sync template'),
          'Failed to sync template',
        ),
      )
      setSyncingTemplate(null)
    },
  })

  const handleSync = useCallback(
    (templateId: string) => {
      setSyncingTemplate(templateId)
      syncMutation.mutate(templateId)
    },
    [syncMutation],
  )

  const itemActions = useMemo<TemplateItemActions>(
    () => ({
      onEdit: setEditTemplate,
      onManageFiles: (template) => setFileManagerTemplateId(template.id),
      onModules: setModulesTemplate,
      onSync: handleSync,
      onOpenSyncStatus: (template) => {
        setSelectedTemplateForSync(template)
        setSyncStatusDialogOpen(true)
      },
      onCheckDrift: setSelectedTemplateForDrift,
      onDelete: setDeleteTemplate,
      canUpdate: canUpdateTemplates,
      canDelete: canDeleteTemplates,
    }),
    [handleSync, canUpdateTemplates, canDeleteTemplates],
  )

  const categoryOptions = useMemo(
    () => [
      { value: 'all', label: t('templates.allCategories', { count: templates?.length ?? 0 }) },
      ...TEMPLATE_CATEGORY_OPTIONS.map((category) => ({
        value: templateCategoryToJSON(category),
        label: getTemplateCategoryLabel(category),
      })),
    ],
    [templates?.length, t],
  )

  const filteredTemplates = useMemo(() => {
    if (!templates) return []
    const query = searchQuery.trim().toLowerCase()
    return templates.filter((template) => {
      if (categoryFilter !== 'all') {
        const rawCat = template.category as unknown
        const normalizedCat =
          typeof rawCat === 'number'
            ? templateCategoryToJSON(rawCat as TemplateCategory)
            : String(rawCat ?? '').toLowerCase()
        if (normalizedCat !== categoryFilter) {
          return false
        }
      }
      if (!query) return true
      const haystack = [
        template.name,
        template.description,
        template.serverSoftware,
        template.minecraftVersion,
      ]
        .filter(Boolean)
        .join(' ')
        .toLowerCase()
      return haystack.includes(query)
    })
  }, [templates, categoryFilter, searchQuery])

  const fileManagerTemplate = fileManagerTemplateId
    ? templates?.find((template) => template.id === fileManagerTemplateId)
    : null

  const hasFilters = categoryFilter !== 'all' || searchQuery.trim().length > 0

  if (isError) {
    if (isForbiddenHttpError(error)) {
      const requestId = extractRequestId(error)
      return (
        <div className="space-y-4">
          <PageBand title={t('templates.title')} className="pb-0" />
          <EmptyView
            icon={ShieldX}
            title={t('common.accessDenied')}
            description={t('templates.forbiddenDesc')}
            action={requestId ? <Tag tone="mono">Ref {requestId}</Tag> : undefined}
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageBand title={t('templates.title')} className="pb-0" />
        <EmptyView
          icon={AlertCircle}
          title={t('templates.loadErrorTitle')}
          description={formatError(error, 'Unable to load templates')}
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
        title={t('templates.title')}
        className="pb-0"
        meta={
          templates ? (
            <Tag tone="mono">
              {t(templates.length === 1 ? 'templates.countSingular' : 'templates.countPlural', {
                count: templates.length,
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
            {canCreateTemplates ? (
              <ActionButton
                variant="primary"
                leadingIcon={<Plus size={15} strokeWidth={1.5} />}
                onClick={() => setCreateOpen(true)}
              >
                {t('templates.create')}
              </ActionButton>
            ) : null}
          </>
        }
      />

      {/* Filter Bar & View Toggle */}
      {isLoading ? (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <SkeletonBlock className="h-9 w-64" />
            <SkeletonBlock className="h-9 w-48" />
          </div>
          <SkeletonBlock className="h-9 w-36" />
        </div>
      ) : (
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-col gap-2 sm:flex-1 sm:flex-row sm:flex-wrap sm:items-center">
            <Field
              wrapperClassName="max-w-md flex-1"
              leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
              placeholder={t('templates.filterPlaceholder')}
              aria-label={t('templates.filterPlaceholder')}
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
            <div className="flex flex-wrap items-center gap-2">
              <SelectField
                aria-label={t('templates.filterByCategory')}
                className="w-full sm:w-[196px]"
                value={categoryFilter}
                onValueChange={setCategoryFilter}
                options={categoryOptions}
                placeholder={t('templates.allCategories', { count: templates?.length ?? 0 })}
              />
              {hasFilters ? (
                <ActionButton
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setCategoryFilter('all')
                    setSearchQuery('')
                  }}
                >
                  {t('common.clear')}
                </ActionButton>
              ) : null}
            </div>
          </div>

          <div className="flex items-center justify-end gap-2">
            <ViewModeToggle
              value={viewMode}
              onChange={setViewMode}
              ariaLabel={t('common.viewLayout')}
            />
          </div>
        </div>
      )}

      {isLoading ? (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {Array.from({ length: 6 }).map((_, idx) => (
            <div
              key={idx}
              className="space-y-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4"
            >
              <div className="flex items-center justify-between gap-4">
                <SkeletonBlock className="h-5 w-40" />
                <SkeletonBlock className="h-7 w-7" />
              </div>
              <div className="grid grid-cols-2 gap-2">
                <SkeletonBlock className="h-12 w-full" />
                <SkeletonBlock className="h-12 w-full" />
                <SkeletonBlock className="h-12 w-full" />
                <SkeletonBlock className="h-12 w-full" />
              </div>
            </div>
          ))}
        </div>
      ) : !templates?.length ? (
        <EmptyView
          icon={FileCode}
          title={t('templates.emptyTitle')}
          description={t('templates.emptyDesc')}
          action={
            canCreateTemplates ? (
              <ActionButton
                variant="primary"
                leadingIcon={<Plus size={15} strokeWidth={1.5} />}
                onClick={() => setCreateOpen(true)}
              >
                {t('templates.createFirst')}
              </ActionButton>
            ) : undefined
          }
        />
      ) : !filteredTemplates.length ? (
        <EmptyView
          icon={Filter}
          title={t('templates.noMatchesTitle')}
          description={t('templates.noMatchesDesc')}
          action={
            <ActionButton
              variant="secondary"
              size="sm"
              onClick={() => {
                setCategoryFilter('all')
                setSearchQuery('')
              }}
            >
              {t('common.clearFilter')}
            </ActionButton>
          }
        />
      ) : viewMode === 'list' ? (
        <TemplateListTable
          templates={filteredTemplates}
          syncingTemplateId={syncingTemplate}
          actions={itemActions}
        />
      ) : (
        <div
          data-slot="templates-grid"
          className="grid gap-3 md:grid-cols-2 xl:grid-cols-3"
        >
          {filteredTemplates.map((template) => (
            <TemplateCard
              key={template.id}
              template={template}
              syncing={syncingTemplate === template.id}
              actions={itemActions}
            />
          ))}
        </div>
      )}

      <CreateTemplateDialog open={createOpen} onOpenChange={setCreateOpen} />
      {editTemplate ? (
        <EditTemplateDialog
          template={editTemplate}
          open={!!editTemplate}
          onOpenChange={(open) => !open && setEditTemplate(null)}
        />
      ) : null}
      {deleteTemplate ? (
        <DeleteTemplateDialog
          template={deleteTemplate}
          open={!!deleteTemplate}
          onOpenChange={(open) => !open && setDeleteTemplate(null)}
        />
      ) : null}
      {modulesTemplate ? (
        <TemplateModulesDialog
          templateId={modulesTemplate.id}
          templateName={modulesTemplate.name}
          open={!!modulesTemplate}
          onOpenChange={(open) => !open && setModulesTemplate(null)}
        />
      ) : null}
      {fileManagerTemplate ? (
        <TemplateFileManagerDialog
          template={fileManagerTemplate}
          open={!!fileManagerTemplateId}
          onOpenChange={(open) => !open && setFileManagerTemplateId(null)}
        />
      ) : null}
      {selectedTemplateForSync ? (
        <TemplateSyncStatusDialog
          open={syncStatusDialogOpen}
          onOpenChange={setSyncStatusDialogOpen}
          templateId={selectedTemplateForSync.id}
          templateName={selectedTemplateForSync.name}
        />
      ) : null}
      {selectedTemplateForDrift ? (
        <TemplateDriftDialog
          open={!!selectedTemplateForDrift}
          onOpenChange={(open) => !open && setSelectedTemplateForDrift(null)}
          templateId={selectedTemplateForDrift.id}
          templateName={selectedTemplateForDrift.name}
        />
      ) : null}
    </div>
  )
}
