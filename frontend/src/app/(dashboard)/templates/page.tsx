'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, ServerTemplate, TemplateSyncStatus } from '@aelion/shared'
import { JobStatus, TemplateCategory, templateCategoryToJSON } from '@aelion/shared'
import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt'
import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import { formatBytes, formatMemoryMiB } from '@/lib/format-memory'
import { useI18n } from '@/lib/i18n'
import { useJob } from '@/hooks/use-job'
import { toast } from 'sonner'
import {
  ActionButton,
  EmptyView,
  Field,
  InlineNotice,
  PageBand,
  SelectField,
  Sightline,
  SkeletonBlock,
  Tag,
  VantageTooltip,
  type SightlineTone,
} from '@/ui'
import {
  Plus,
  FileCode,
  MoreVertical,
  MemoryStick,
  AlertCircle,
  HardDrive,
  FolderOpen,
  CloudUpload,
  Files,
  Clock,
  Play,
  Filter,
  Server,
  GitCompareArrows,
  RefreshCw,
  Search,
  ShieldX,
} from 'lucide-react'
import { CreateTemplateDialog } from '@/components/dialogs/create-template-dialog'
import { EditTemplateDialog } from '@/components/dialogs/edit-template-dialog'
import { DeleteTemplateDialog } from '@/components/dialogs/delete-template-dialog'
import { TemplateFileManagerDialog } from '@/components/dialogs/template-file-manager-dialog'
import { TemplateSyncStatusDialog } from '@/components/dialogs/template-sync-status-dialog'
import { TemplateDriftDialog } from '@/components/dialogs/template-drift-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { TEMPLATE_CATEGORY_OPTIONS, getTemplateCategoryLabel } from '@/lib/runtime-options'

interface EditableTemplate extends ServerTemplate {
  allowedNodeIds: string[]
  revision?: number
}

interface TemplateSyncJobResponse {
  jobId: string
}

interface SyncSummary {
  synced: number
  total: number
  outdated: number
  errors: number
  status: 'synced' | 'partial' | 'none'
}

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const MENU_DANGER_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-status-fault)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-status-fault-soft)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

function getSyncSummary(nodeSync?: TemplateSyncStatus[]): SyncSummary {
  if (!nodeSync || nodeSync.length === 0) {
    return { synced: 0, total: 0, outdated: 0, errors: 0, status: 'none' }
  }
  const synced = nodeSync.filter((ns) => (ns.status as unknown as string) === 'synced').length
  const outdated = nodeSync.filter((ns) => (ns.status as unknown as string) === 'outdated').length
  const errors = nodeSync.filter((ns) => (ns.status as unknown as string) === 'error').length
  const total = nodeSync.length
  return {
    synced,
    total,
    outdated,
    errors,
    status: synced === total ? 'synced' : synced > 0 ? 'partial' : 'none',
  }
}

function getTemplateStatusTone(isEmpty: boolean, sync: SyncSummary): SightlineTone {
  if (isEmpty || sync.errors > 0) return 'fault'
  if (sync.outdated > 0 || sync.status === 'partial') return 'warn'
  if (sync.status === 'synced') return 'live'
  return 'muted'
}

function isForbiddenHttpError(error: unknown): boolean {
  if (!error || typeof error !== 'object') return false
  if ('response' in error) {
    return (error as { response?: { status?: number } }).response?.status === 403
  }
  if ('status' in error) {
    return (error as { status?: number }).status === 403
  }
  return false
}

function extractRequestId(error: unknown): string | undefined {
  if (!error || typeof error !== 'object') return undefined
  return (error as { response?: { data?: { error?: { requestId?: string } } } }).response?.data
    ?.error?.requestId
}

function normalizeUpdatedAt(
  value: string | Date | Timestamp | null | undefined,
): string | Date | null | undefined {
  if (value == null) return value
  if (value instanceof Date || typeof value === 'string') return value
  if (typeof value === 'object' && 'seconds' in value) {
    return timestampDate(value as Timestamp)
  }
  return undefined
}

function formatSoftwareLabel(value: string | number | undefined): string {
  if (value == null) return 'Unknown'
  const text = String(value).replace(/_/g, ' ').trim()
  if (!text) return 'Unknown'
  return text.charAt(0).toUpperCase() + text.slice(1)
}

export default function TemplatesPage() {
  const { intlLocale, t } = useI18n()
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  const [editTemplate, setEditTemplate] = useState<EditableTemplate | null>(null)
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

  const handleSync = (templateId: string) => {
    setSyncingTemplate(templateId)
    syncMutation.mutate(templateId)
  }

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
            <ActionButton
              variant="primary"
              leadingIcon={<Plus size={15} strokeWidth={1.5} />}
              onClick={() => setCreateOpen(true)}
            >
              {t('templates.create')}
            </ActionButton>
          </>
        }
      />

      {/* Filter Bar */}
      {isLoading ? (
        <div className="flex flex-wrap items-center gap-3">
          <SkeletonBlock className="h-9 w-64" />
          <SkeletonBlock className="h-9 w-48" />
        </div>
      ) : (
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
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
      )}

      {isLoading ? (
        <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] divide-y divide-[var(--ae-border-subtle)]">
          {Array.from({ length: 4 }).map((_, idx) => (
            <div key={idx} className="space-y-3 p-4 pl-6">
              <div className="flex items-center justify-between gap-4">
                <SkeletonBlock className="h-5 w-48" />
                <SkeletonBlock className="h-8 w-28" />
              </div>
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <SkeletonBlock className="h-10 w-full" />
                <SkeletonBlock className="h-10 w-full" />
                <SkeletonBlock className="h-10 w-full" />
                <SkeletonBlock className="h-10 w-full" />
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
            <ActionButton
              variant="primary"
              leadingIcon={<Plus size={15} strokeWidth={1.5} />}
              onClick={() => setCreateOpen(true)}
            >
              {t('templates.createFirst')}
            </ActionButton>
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
      ) : (
        <div
          data-slot="templates-ledger"
          className="divide-y divide-[var(--ae-border-subtle)] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
        >
          {filteredTemplates.map((template) => {
            const syncSummary = getSyncSummary(template.nodeSync)
            const needsSync = syncSummary.total > 0 && syncSummary.status !== 'synced'
            const isEmpty = (template.fileCount ?? 0) === 0
            const rowTone = getTemplateStatusTone(isEmpty, syncSummary)
            const allowedNodeIds = template.allowedNodeIds ?? []
            const memoryMiB = template.defaultConfig?.memory || 1024

            return (
              <section
                key={template.id}
                aria-label={template.name}
                className="ae-status-row relative space-y-3 py-4 pl-6 pr-4 transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
              >
                <Sightline orientation="status-line" tone={rowTone} />

                {/* Row Header */}
                <div className="space-y-1.5">
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
                      <p className="truncate text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                        {template.name}
                      </p>
                      {template.revision != null ? (
                        <Tag tone="mono">rev {template.revision}</Tag>
                      ) : null}
                      {syncSummary.outdated > 0 ? (
                        <Tag tone="warn">
                          {t('templates.outdated', { count: syncSummary.outdated })}
                        </Tag>
                      ) : null}
                      {syncSummary.errors > 0 ? (
                        <Tag tone="fault">
                          {t(
                            syncSummary.errors === 1
                              ? 'templates.errorSingular'
                              : 'templates.errorPlural',
                            { count: syncSummary.errors },
                          )}
                        </Tag>
                      ) : null}
                    </div>

                    <DropdownMenuPrimitive.Root>
                      <DropdownMenuPrimitive.Trigger asChild>
                        <ActionButton
                          variant="ghost"
                          size="icon"
                          aria-label={`Actions for ${template.name}`}
                          className="h-8 w-8 shrink-0"
                        >
                          <MoreVertical size={15} strokeWidth={1.5} aria-hidden="true" />
                        </ActionButton>
                      </DropdownMenuPrimitive.Trigger>
                      <DropdownMenuPrimitive.Portal>
                        <DropdownMenuPrimitive.Content
                          align="end"
                          sideOffset={4}
                          className="z-50 min-w-[172px] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-lg outline-none"
                        >
                          <DropdownMenuPrimitive.Item
                            className={MENU_ITEM_CLASS}
                            onSelect={() => setEditTemplate(template)}
                          >
                            <span>{t('common.edit')}</span>
                          </DropdownMenuPrimitive.Item>
                          <DropdownMenuPrimitive.Item
                            className={MENU_ITEM_CLASS}
                            onSelect={() => setFileManagerTemplateId(template.id)}
                          >
                            <FolderOpen
                              size={14}
                              strokeWidth={1.5}
                              className="text-[var(--ae-text-secondary)]"
                              aria-hidden="true"
                            />
                            <span>{t('templates.action.manageFiles')}</span>
                          </DropdownMenuPrimitive.Item>
                          <DropdownMenuPrimitive.Item
                            className={MENU_ITEM_CLASS}
                            disabled={syncingTemplate === template.id}
                            onSelect={() => handleSync(template.id)}
                          >
                            <CloudUpload
                              size={14}
                              strokeWidth={1.5}
                              className="text-[var(--ae-text-secondary)]"
                              aria-hidden="true"
                            />
                            <span>
                              {syncingTemplate === template.id
                                ? t('templates.action.syncing')
                                : t('templates.action.syncToNodes')}
                            </span>
                          </DropdownMenuPrimitive.Item>
                          <DropdownMenuPrimitive.Item
                            className={MENU_ITEM_CLASS}
                            onSelect={() => setSelectedTemplateForDrift(template)}
                          >
                            <GitCompareArrows
                              size={14}
                              strokeWidth={1.5}
                              className="text-[var(--ae-text-secondary)]"
                              aria-hidden="true"
                            />
                            <span>{t('templates.action.checkDrift')}</span>
                          </DropdownMenuPrimitive.Item>
                          <DropdownMenuPrimitive.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />
                          <DropdownMenuPrimitive.Item
                            className={MENU_DANGER_CLASS}
                            onSelect={() => setDeleteTemplate(template)}
                          >
                            <span>{t('common.delete')}</span>
                          </DropdownMenuPrimitive.Item>
                        </DropdownMenuPrimitive.Content>
                      </DropdownMenuPrimitive.Portal>
                    </DropdownMenuPrimitive.Root>
                  </div>

                  {template.description ? (
                    <p className="line-clamp-2 text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
                      {template.description}
                    </p>
                  ) : null}
                </div>

                {isEmpty ? (
                  <InlineNotice
                    tone="fault"
                    title={t('templates.noFilesTitle')}
                    description={t('templates.noFilesDesc')}
                  />
                ) : null}

                {/* Tabular Metadata Strip */}
                <dl className="grid grid-cols-2 gap-x-4 gap-y-2.5 text-[0.8125rem] sm:grid-cols-3 lg:grid-cols-6">
                  <div className="min-w-0">
                    <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">
                      {t('templates.col.software')}
                    </dt>
                    <dd className="mt-0.5 truncate font-medium text-[var(--ae-text-primary)]">
                      {formatSoftwareLabel(template.serverSoftware || template.type)}{' '}
                      <span className="font-mono tabular-nums text-[var(--ae-text-secondary)]">
                        {template.minecraftVersion || template.version || '—'}
                      </span>
                    </dd>
                  </div>

                  <div className="min-w-0">
                    <dt className="text-[0.75rem] text-[var(--ae-text-muted)]">
                      {t('templates.col.category')}
                    </dt>
                    <dd className="mt-0.5 truncate text-[var(--ae-text-primary)]">
                      {getTemplateCategoryLabel(template.category || TemplateCategory.GAME)}
                    </dd>
                  </div>

                  <div className="min-w-0">
                    <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                      <Files size={12} strokeWidth={1.5} aria-hidden="true" />
                      <span>{t('templates.col.files')}</span>
                    </dt>
                    <dd className="mt-0.5 font-mono tabular-nums text-[var(--ae-text-primary)]">
                      {t('templates.filesCount', { count: template.fileCount || 0 })}
                      {Number(template.totalSize ?? 0) > 0 ? (
                        <span className="ml-1 text-[var(--ae-text-muted)]">
                          ({formatBytes(Number(template.totalSize))})
                        </span>
                      ) : null}
                    </dd>
                  </div>

                  <div className="min-w-0">
                    <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                      <MemoryStick size={12} strokeWidth={1.5} aria-hidden="true" />
                      <span>{t('templates.col.memory')}</span>
                    </dt>
                    <dd className="mt-0.5 font-mono tabular-nums text-[var(--ae-text-primary)]">
                      {formatMemoryMiB(memoryMiB)}
                    </dd>
                  </div>

                  <div className="min-w-0">
                    <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                      <Server size={12} strokeWidth={1.5} aria-hidden="true" />
                      <span>{t('templates.col.allowedNodes')}</span>
                    </dt>
                    <dd className="mt-0.5 font-mono tabular-nums text-[var(--ae-text-primary)]">
                      {allowedNodeIds.length > 0
                        ? t('templates.allowedCount', { count: allowedNodeIds.length })
                        : t('templates.allNodes')}
                    </dd>
                  </div>

                  <div className="min-w-0">
                    <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                      <HardDrive size={12} strokeWidth={1.5} aria-hidden="true" />
                      <span>{t('templates.col.syncStatus')}</span>
                    </dt>
                    <dd className="mt-0.5">
                      <VantageTooltip
                        content={
                          syncSummary.total > 0
                            ? `Synced to ${syncSummary.synced} of ${syncSummary.total} nodes — click for details`
                            : 'No nodes registered yet'
                        }
                      >
                        <button
                          type="button"
                          onClick={() => {
                            setSelectedTemplateForSync(template)
                            setSyncStatusDialogOpen(true)
                          }}
                          className="ae-row-action inline-flex items-center rounded-[var(--ae-radius-xs)] px-1.5 py-0.5 font-mono text-[0.75rem] tabular-nums"
                        >
                          {syncSummary.total > 0
                            ? t('templates.syncedNodes', {
                                synced: syncSummary.synced,
                                total: syncSummary.total,
                              })
                            : t('templates.noNodes')}
                        </button>
                      </VantageTooltip>
                    </dd>
                  </div>
                </dl>

                {/* Subtle Footer Metadata & Row Actions */}
                <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                    {template.entryPointJar ? (
                      <VantageTooltip content={template.entryPointJar}>
                        <span className="inline-flex items-center gap-1 font-mono text-[var(--ae-text-secondary)]">
                          <Play size={12} strokeWidth={1.5} aria-hidden="true" />
                          <span className="max-w-[200px] truncate">
                            {template.entryPointJar.split('/').pop()}
                          </span>
                        </span>
                      </VantageTooltip>
                    ) : null}

                    <span className="inline-flex items-center gap-1 font-mono tabular-nums">
                      <Clock size={12} strokeWidth={1.5} aria-hidden="true" />
                      <span>
                        {t('templates.updated', {
                          time: formatRelativeTime(normalizeUpdatedAt(template.updatedAt), {
                            locale: intlLocale,
                          }),
                        })}
                      </span>
                    </span>

                    {template.usageCount &&
                    template.usageCount.groups != null &&
                    template.usageCount.groups > 0 ? (
                      <span className="font-mono tabular-nums text-[var(--ae-text-secondary)]">
                        {t(
                          template.usageCount.groups === 1
                            ? 'templates.usedByGroup'
                            : 'templates.usedByGroups',
                          { count: template.usageCount.groups },
                        )}
                      </span>
                    ) : null}
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-2">
                    <ActionButton
                      type="button"
                      variant="secondary"
                      size="sm"
                      leadingIcon={<GitCompareArrows size={13} strokeWidth={1.5} />}
                      onClick={() => setSelectedTemplateForDrift(template)}
                    >
                      {t('templates.action.checkDrift')}
                    </ActionButton>

                    {needsSync ? (
                      <ActionButton
                        type="button"
                        variant="primary"
                        size="sm"
                        loading={syncingTemplate === template.id}
                        leadingIcon={<CloudUpload size={13} strokeWidth={1.5} />}
                        onClick={() => handleSync(template.id)}
                      >
                        {syncingTemplate === template.id
                          ? t('templates.action.syncing')
                          : t('templates.action.syncNow')}
                      </ActionButton>
                    ) : null}
                  </div>
                </div>
              </section>
            )
          })}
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
