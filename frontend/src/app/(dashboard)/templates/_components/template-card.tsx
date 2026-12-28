'use client'

import { TemplateCategory } from '@aelion/shared'
import {
  Clock,
  CloudUpload,
  Files,
  GitCompareArrows,
  HardDrive,
  MemoryStick,
  Play,
  Server,
} from 'lucide-react'
import { formatRelativeTime } from '@/lib/format-date'
import { formatBytes, formatMemoryMiB } from '@/lib/format-memory'
import { useI18n } from '@/lib/i18n'
import { getTemplateCategoryLabel } from '@/lib/runtime-options'
import {
  ActionButton,
  Divider,
  InlineNotice,
  Sightline,
  StatusMark,
  Tag,
  VantageTooltip,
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

interface TemplateCardProps {
  template: EditableTemplate
  syncing: boolean
  actions: TemplateItemActions
}

export function TemplateCard({ template, syncing, actions }: TemplateCardProps) {
  const { intlLocale, t } = useI18n()
  const syncSummary = getSyncSummary(template.nodeSync)
  const needsSync = syncSummary.total > 0 && syncSummary.status !== 'synced'
  const isEmpty = (template.fileCount ?? 0) === 0
  const rowTone = getTemplateStatusTone(isEmpty, syncSummary)
  const allowedNodeIds = template.allowedNodeIds ?? []
  const memoryMiB = template.defaultConfig?.memory || 1024

  return (
    <article
      data-slot="template-card"
      aria-label={template.name}
      className="flex flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
    >
      {/* Header with inset 2px left status-line */}
      <div className="ae-status-row relative border-b border-[var(--ae-border-subtle)] py-3.5 pl-6 pr-4">
        <Sightline orientation="status-line" tone={rowTone} />
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="truncate text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                {template.name}
              </h2>
              {template.revision != null ? (
                <Tag tone="mono">rev {template.revision}</Tag>
              ) : null}
              {syncSummary.outdated > 0 ? (
                <StatusMark
                  variant="tag"
                  tone="warn"
                  label={t('templates.outdated', { count: syncSummary.outdated })}
                />
              ) : null}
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
              ) : null}
              {syncSummary.total > 0 &&
              syncSummary.outdated === 0 &&
              syncSummary.errors === 0 &&
              syncSummary.status === 'synced' ? (
                <StatusMark variant="tag" tone="live" label={t('templates.synced')} />
              ) : null}
            </div>
            <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
              {getTemplateCategoryLabel(template.category || TemplateCategory.GAME)}
              {template.description ? (
                <>
                  <span aria-hidden="true"> · </span>
                  <span className="text-[var(--ae-text-secondary)]">{template.description}</span>
                </>
              ) : null}
            </p>
          </div>

          <TemplateActionsMenu template={template} syncing={syncing} actions={actions} />
        </div>
      </div>

      {/* Empty-files notice */}
      {isEmpty ? (
        <div className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3">
          <InlineNotice
            tone="fault"
            title={t('templates.noFilesTitle')}
            description={t('templates.noFilesDesc')}
          />
        </div>
      ) : null}

      {/* Structured metadata grid */}
      <div className="flex flex-1 flex-col gap-3.5 px-4 py-3.5">
        <dl className="grid grid-cols-2 gap-2 text-[0.8125rem]">
          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-2">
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

          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-2">
            <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
              <MemoryStick size={12} strokeWidth={1.5} aria-hidden="true" />
              <span>{t('templates.col.memory')}</span>
            </dt>
            <dd className="mt-0.5 font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
              {formatMemoryMiB(memoryMiB)}
            </dd>
          </div>

          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-2">
            <dt className="flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
              <Files size={12} strokeWidth={1.5} aria-hidden="true" />
              <span>{t('templates.col.files')}</span>
            </dt>
            <dd className="mt-0.5 truncate font-mono tabular-nums text-[var(--ae-text-primary)]">
              {t('templates.filesCount', { count: template.fileCount || 0 })}
              {Number(template.totalSize ?? 0) > 0 ? (
                <span className="ml-1 text-[var(--ae-text-muted)]">
                  ({formatBytes(Number(template.totalSize))})
                </span>
              ) : null}
            </dd>
          </div>

          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)]/60 px-2.5 py-2">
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
            </dd>
          </div>
        </dl>

        {/* Secondary metadata strip */}
        <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-[0.75rem] text-[var(--ae-text-muted)]">
          <span className="inline-flex items-center gap-1 font-mono tabular-nums">
            <Server size={12} strokeWidth={1.5} aria-hidden="true" />
            <span>
              {allowedNodeIds.length > 0
                ? t('templates.allowedCount', { count: allowedNodeIds.length })
                : t('templates.allNodes')}
            </span>
          </span>

          {template.entryPointJar ? (
            <VantageTooltip content={template.entryPointJar}>
              <span className="inline-flex items-center gap-1 font-mono text-[var(--ae-text-secondary)]">
                <Play size={12} strokeWidth={1.5} aria-hidden="true" />
                <span className="max-w-[160px] truncate">
                  {template.entryPointJar.split('/').pop()}
                </span>
              </span>
            </VantageTooltip>
          ) : null}
        </div>

        <Divider />

        {/* Footer metadata & actions */}
        <div className="mt-auto flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[0.75rem] text-[var(--ae-text-muted)]">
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

          <div className="flex shrink-0 flex-wrap items-center gap-1.5">
            <ActionButton
              type="button"
              variant="secondary"
              size="sm"
              leadingIcon={<GitCompareArrows size={13} strokeWidth={1.5} />}
              onClick={() => actions.onCheckDrift(template)}
            >
              {t('templates.action.checkDrift')}
            </ActionButton>
            {needsSync ? (
              <ActionButton
                type="button"
                variant="primary"
                size="sm"
                loading={syncing}
                leadingIcon={<CloudUpload size={13} strokeWidth={1.5} />}
                onClick={() => actions.onSync(template.id)}
              >
                {syncing ? t('templates.action.syncing') : t('templates.action.syncNow')}
              </ActionButton>
            ) : null}
          </div>
        </div>
      </div>
    </article>
  )
}
