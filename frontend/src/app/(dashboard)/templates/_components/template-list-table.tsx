'use client'

import { useMemo } from 'react'
import { TemplateCategory } from '@aelion/shared'
import { CloudUpload } from 'lucide-react'
import { formatRelativeTime } from '@/lib/format-date'
import { formatBytes, formatMemoryMiB } from '@/lib/format-memory'
import { useI18n } from '@/lib/i18n'
import { getTemplateCategoryLabel } from '@/lib/runtime-options'
import {
  ActionButton,
  LedgerTable,
  StatusMark,
  Tag,
  VantageTooltip,
  type LedgerColumn,
} from '@/ui'
import { TemplateActionsMenu } from './template-actions-menu'
import {
  formatSoftwareLabel,
  getSyncSummary,
  getTemplateStatusTone,
  normalizeUpdatedAt,
  type EditableTemplate,
  type TemplateItemActions,
} from './template-helpers'

interface TemplateListTableProps {
  templates: EditableTemplate[]
  syncingTemplateId: string | null
  actions: TemplateItemActions
}

export function TemplateListTable({
  templates,
  syncingTemplateId,
  actions,
}: TemplateListTableProps) {
  const { intlLocale, t } = useI18n()

  const columns = useMemo<LedgerColumn<EditableTemplate>[]>(
    () => [
      {
        id: 'template',
        header: t('templates.col.template'),
        render: (template) => {
          const isEmpty = (template.fileCount ?? 0) === 0
          return (
            <div className="min-w-0 space-y-0.5">
              <div className="flex flex-wrap items-center gap-2">
                <span className="truncate font-medium text-[var(--ae-text-primary)]">
                  {template.name}
                </span>
                {template.revision != null ? (
                  <Tag tone="mono">rev {template.revision}</Tag>
                ) : null}
                {isEmpty ? (
                  <StatusMark
                    variant="tag"
                    tone="fault"
                    label={t('templates.noFilesTitle')}
                  />
                ) : null}
              </div>
              {template.description ? (
                <p className="max-w-[280px] truncate text-[0.75rem] text-[var(--ae-text-muted)]">
                  {template.description}
                </p>
              ) : null}
            </div>
          )
        },
      },
      {
        id: 'software',
        header: t('templates.col.software'),
        render: (template) => (
          <div className="min-w-0">
            <span className="font-medium text-[var(--ae-text-primary)]">
              {formatSoftwareLabel(template.serverSoftware || template.type)}
            </span>{' '}
            <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-secondary)]">
              {template.minecraftVersion || template.version || '—'}
            </span>
          </div>
        ),
      },
      {
        id: 'category',
        header: t('templates.col.category'),
        className: 'hidden md:table-cell',
        render: (template) => (
          <span className="text-[var(--ae-text-secondary)]">
            {getTemplateCategoryLabel(template.category || TemplateCategory.GAME)}
          </span>
        ),
      },
      {
        id: 'files',
        header: t('templates.col.files'),
        align: 'right',
        numeric: true,
        className: 'hidden lg:table-cell',
        render: (template) => (
          <div className="text-right">
            <div className="font-mono text-[var(--ae-text-primary)]">
              {t('templates.filesCount', { count: template.fileCount || 0 })}
              {Number(template.totalSize ?? 0) > 0 ? (
                <span className="ml-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                  ({formatBytes(Number(template.totalSize))})
                </span>
              ) : null}
            </div>
            {template.usageCount &&
            template.usageCount.groups != null &&
            template.usageCount.groups > 0 ? (
              <div className="text-[0.75rem] text-[var(--ae-text-muted)]">
                {t(
                  template.usageCount.groups === 1
                    ? 'templates.usedByGroup'
                    : 'templates.usedByGroups',
                  { count: template.usageCount.groups },
                )}
              </div>
            ) : null}
          </div>
        ),
      },
      {
        id: 'memory',
        header: t('templates.col.memory'),
        align: 'right',
        numeric: true,
        className: 'hidden xl:table-cell',
        render: (template) => (
          <span className="font-mono text-[var(--ae-text-secondary)]">
            {formatMemoryMiB(template.defaultConfig?.memory || 1024)}
          </span>
        ),
      },
      {
        id: 'sync',
        header: t('templates.col.syncStatus'),
        render: (template) => {
          const syncSummary = getSyncSummary(template.nodeSync)
          return (
            <div className="flex flex-wrap items-center gap-2">
              <VantageTooltip
                content={
                  syncSummary.total > 0
                    ? `Synced to ${syncSummary.synced} of ${syncSummary.total} nodes — click for details`
                    : 'No nodes registered yet'
                }
              >
                <button
                  type="button"
                  onClick={() => actions.onOpenSyncStatus(template)}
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
              {syncSummary.errors > 0 ? (
                <StatusMark
                  variant="tag"
                  tone="fault"
                  label={t(
                    syncSummary.errors === 1
                      ? 'templates.errorSingular'
                      : 'templates.errorPlural',
                    { count: syncSummary.errors },
                  )}
                />
              ) : syncSummary.outdated > 0 ? (
                <StatusMark
                  variant="tag"
                  tone="warn"
                  label={t('templates.outdated', { count: syncSummary.outdated })}
                />
              ) : syncSummary.status === 'synced' ? (
                <StatusMark variant="tag" tone="live" label={t('templates.synced')} />
              ) : null}
              <span className="hidden font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)] 2xl:inline">
                {formatRelativeTime(normalizeUpdatedAt(template.updatedAt), {
                  locale: intlLocale,
                })}
              </span>
            </div>
          )
        },
      },
      {
        id: 'actions',
        header: t('templates.col.actions'),
        align: 'right',
        render: (template) => {
          const syncSummary = getSyncSummary(template.nodeSync)
          const needsSync = syncSummary.total > 0 && syncSummary.status !== 'synced'
          const syncing = syncingTemplateId === template.id
          return (
            <div className="inline-flex items-center justify-end gap-1.5">
              {needsSync ? (
                <ActionButton
                  type="button"
                  variant="secondary"
                  size="sm"
                  loading={syncing}
                  leadingIcon={<CloudUpload size={13} strokeWidth={1.5} />}
                  onClick={() => actions.onSync(template.id)}
                >
                  {syncing ? t('templates.action.syncing') : t('templates.action.syncNow')}
                </ActionButton>
              ) : null}
              <TemplateActionsMenu template={template} syncing={syncing} actions={actions} />
            </div>
          )
        },
      },
    ],
    [actions, intlLocale, syncingTemplateId, t],
  )

  return (
    <LedgerTable
      caption={t('templates.title')}
      rows={templates}
      columns={columns}
      getRowKey={(template) => template.id}
      getRowStatus={(template) =>
        getTemplateStatusTone((template.fileCount ?? 0) === 0, getSyncSummary(template.nodeSync))
      }
      getRowDegradedLabel={() => ''}
    />
  )
}
