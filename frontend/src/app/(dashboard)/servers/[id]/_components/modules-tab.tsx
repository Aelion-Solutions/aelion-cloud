'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Puzzle, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { ModulePicker } from '@/components/modules/module-picker'
import { usePermission } from '@/hooks/use-permission'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { useT, type MessageKey } from '@/lib/i18n'
import {
  fetchModules,
  moduleQueryKeys,
  moduleStatusDisplay,
  sameModuleList,
  type ModuleEntry,
  type ServerModule,
  type ServerModules,
} from '@/lib/modules'
import { cn } from '@/lib/utils'
import { ActionButton, Tag } from '@/ui'
import { TabBody, TabEmpty, TabNotice, TabSectionTitle, TabShell, TabToolbar } from './tab-shell'

const REFRESH_INTERVAL_MS = 15_000

const ORIGIN_LABELS: Record<string, MessageKey> = {
  template: 'modules.origin.template',
  group: 'modules.origin.group',
  server: 'modules.origin.server',
  scope: 'modules.origin.scope',
  local: 'modules.origin.local',
}

const HEAD_CLASS = 'px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]'

function ModuleRow({ module }: { module: ServerModule }) {
  const t = useT()
  const status = moduleStatusDisplay(module.status)
  const originKey = ORIGIN_LABELS[module.origin]
  return (
    <tr className="align-top">
      <td className="px-4 py-2.5 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
        {module.name}
        {module.required ? (
          <Tag className="ml-2" tone="accent">
            {t('modules.required')}
          </Tag>
        ) : null}
      </td>
      <td className="px-4 py-2.5 font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
        {module.version || '—'}
      </td>
      <td className="px-4 py-2.5 font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
        {module.runningVersion || '—'}
      </td>
      <td className="px-4 py-2.5 text-[0.8125rem] text-[var(--ae-text-secondary)]">
        {originKey ? t(originKey) : '—'}
      </td>
      <td className="px-4 py-2.5">
        <Tag tone={status.tone}>{t(status.label)}</Tag>
        {module.reason ? (
          <p className="mt-1 max-w-md text-[0.75rem] text-[var(--ae-text-muted)]">
            {module.reason}
          </p>
        ) : null}
      </td>
    </tr>
  )
}

function ModuleTable({ modules }: { modules: ServerModule[] }) {
  const t = useT()
  return (
    <div className="overflow-x-auto rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)]">
      <table className="w-full border-collapse text-left">
        <thead>
          <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
            <th className={HEAD_CLASS}>{t('modules.col.module')}</th>
            <th className={HEAD_CLASS}>{t('modules.col.chosen')}</th>
            <th className={HEAD_CLASS}>{t('modules.col.onServer')}</th>
            <th className={HEAD_CLASS}>{t('modules.col.origin')}</th>
            <th className={HEAD_CLASS}>{t('modules.col.status')}</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--ae-border-subtle)]">
          {modules.map((module) => (
            <ModuleRow key={module.id} module={module} />
          ))}
        </tbody>
      </table>
    </div>
  )
}

function ModuleListEditor({ serverId, stored }: { serverId: string; stored: ModuleEntry[] | null }) {
  const t = useT()
  const queryClient = useQueryClient()
  const { checkPermission } = usePermission()
  const canUpdate = checkPermission('servers.update')
  const [draft, setDraft] = useState<ModuleEntry[] | null | undefined>(undefined)

  const saveMutation = useMutation({
    mutationFn: async (modules: ModuleEntry[] | null) => {
      await api.put(`/api/servers/${serverId}/modules`, { modules })
    },
    onSuccess: async () => {
      toast.success(t('modules.saved'))
      await queryClient.invalidateQueries({ queryKey: moduleQueryKeys.server(serverId) })
      setDraft(undefined)
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('modules.saveFailed')))
    },
  })

  const list = draft === undefined ? stored : draft
  const changed = !sameModuleList(list, stored)

  return (
    <section className="space-y-3">
      <TabSectionTitle>{t('modules.listTitle')}</TabSectionTitle>
      {list === null ? (
        <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
          {t('modules.noListServer')}
        </p>
      ) : (
        <>
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">{t('modules.listHint')}</p>
          <ModulePicker value={list} onChange={setDraft} disabled={!canUpdate} />
        </>
      )}
      {canUpdate ? (
        <div className="flex flex-wrap justify-end gap-2">
          <ActionButton
            variant="ghost"
            size="sm"
            className="mr-auto"
            onClick={() => setDraft(list === null ? [] : null)}
          >
            {list === null ? t('modules.createList') : t('modules.removeList')}
          </ActionButton>
          {changed ? (
            <>
              <ActionButton variant="outline" size="sm" onClick={() => setDraft(undefined)}>
                {t('common.cancel')}
              </ActionButton>
              <ActionButton
                variant="primary"
                size="sm"
                loading={saveMutation.isPending}
                onClick={() => saveMutation.mutate(list)}
              >
                {t('common.saveChanges')}
              </ActionButton>
            </>
          ) : null}
        </div>
      ) : null}
    </section>
  )
}

export function ModulesTab({ serverId }: { serverId: string }) {
  const t = useT()
  const { data, isError, error, isFetching, refetch } = useQuery({
    queryKey: moduleQueryKeys.server(serverId),
    queryFn: () => fetchModules<ServerModules>('servers', serverId),
    refetchInterval: REFRESH_INTERVAL_MS,
  })

  return (
    <TabShell>
      <TabToolbar>
        <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
          {data?.report?.aeroVersion
            ? t('modules.aeroVersion', { version: data.report.aeroVersion })
            : t('modules.noReport')}
          {data?.syncedAt
            ? ` · ${t('modules.syncedAt', { time: formatDateTime(data.syncedAt) })}`
            : ''}
        </p>
        <ActionButton
          variant="secondary"
          size="sm"
          leadingIcon={
            <RefreshCw size={14} strokeWidth={1.5} className={cn(isFetching && 'animate-spin')} />
          }
          onClick={() => void refetch()}
        >
          {t('modules.refresh')}
        </ActionButton>
      </TabToolbar>
      <TabBody className="space-y-5">
        {isError ? (
          <TabNotice variant="error">
            {getApiErrorMessage(error, t('modules.loadFailed'))}
          </TabNotice>
        ) : null}
        {!data ? (
          isError ? null : (
            <p className="py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
              {t('modules.loading')}
            </p>
          )
        ) : (
          <>
            {data.error ? (
              <TabNotice variant="error">{t('modules.syncError', { error: data.error })}</TabNotice>
            ) : null}
            {data.report?.error ? (
              <TabNotice variant="error">
                {t('modules.aeroError', { error: data.report.error })}
              </TabNotice>
            ) : null}
            {data.pending ? <TabNotice>{t('modules.pendingNotice')}</TabNotice> : null}
            {data.modules.length > 0 ? (
              <ModuleTable modules={data.modules} />
            ) : (
              <TabEmpty
                icon={Puzzle}
                title={t('modules.emptyTitle')}
                description={t(data.managed ? 'modules.emptyList' : 'modules.emptyUnmanaged')}
              />
            )}
            {data.groupId === null ? (
              <ModuleListEditor serverId={serverId} stored={data.list} />
            ) : (
              <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
                {t('modules.fromGroup')}
              </p>
            )}
          </>
        )}
      </TabBody>
    </TabShell>
  )
}
