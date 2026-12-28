'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import { toast } from 'sonner'
import { ModulePicker } from '@/components/modules/module-picker'
import { usePermission } from '@/hooks/use-permission'
import { api, getApiErrorMessage } from '@/lib/api'
import { useT } from '@/lib/i18n'
import {
  applyModuleOverrides,
  diffModuleOverrides,
  fetchModules,
  moduleQueryKeys,
  sameModuleList,
  sameModuleOverrides,
  type GroupModules,
  type GroupModuleServer,
  type ModuleEntry,
  type ModuleOverrides,
} from '@/lib/modules'
import { ActionButton, InlineNotice, Tag, VantageModal } from '@/ui'

interface GroupModulesDialogProps {
  groupId: string
  groupName: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

function GroupServerRow({ server }: { server: GroupModuleServer }) {
  const t = useT()
  const hasProblem = Boolean(server.error) || server.problems.length > 0
  return (
    <li className="flex flex-wrap items-center gap-2 px-4 py-2.5 text-[0.8125rem]">
      <Link
        href={`/servers/${server.id}?tab=modules`}
        className="font-medium text-[var(--ae-text-primary)] hover:underline"
      >
        {server.name}
      </Link>
      {hasProblem ? (
        <span className="min-w-0 flex-1 text-[var(--ae-text-muted)]">
          {server.error || t('modules.problemsWith', { modules: server.problems.join(', ') })}
        </span>
      ) : null}
      <Tag tone={hasProblem ? 'fault' : server.pending ? 'active' : 'live'} className="ml-auto">
        {hasProblem
          ? t('modules.group.problem')
          : server.pending
            ? t('modules.status.pending')
            : t('modules.group.upToDate')}
      </Tag>
    </li>
  )
}

export function GroupModulesDialog({
  groupId,
  groupName,
  open,
  onOpenChange,
}: GroupModulesDialogProps) {
  const t = useT()
  const queryClient = useQueryClient()
  const { checkPermission } = usePermission()
  const canUpdate = checkPermission('server_groups.update')
  const [draft, setDraft] = useState<ModuleEntry[] | undefined>(undefined)

  const { data, isError, error } = useQuery({
    queryKey: moduleQueryKeys.group(groupId),
    queryFn: () => fetchModules<GroupModules>('groups', groupId),
    enabled: open,
  })

  const saveMutation = useMutation({
    mutationFn: async (overrides: ModuleOverrides | null) => {
      await api.put(`/api/groups/${groupId}/modules`, { overrides })
    },
    onSuccess: () => {
      toast.success(t('modules.saved'))
      void queryClient.invalidateQueries({ queryKey: moduleQueryKeys.group(groupId) })
      void queryClient.invalidateQueries({ queryKey: ['server-modules'] })
      onOpenChange(false)
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('modules.saveFailed')))
    },
  })

  const base = data?.base ?? []
  const selection = draft ?? applyModuleOverrides(base, data?.overrides ?? null)
  const overrides = diffModuleOverrides(base, selection)
  // Compares what would be stored: the template may have caught up with a difference.
  const changed = Boolean(data) && !sameModuleOverrides(overrides, data?.overrides ?? null)

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('modules.dialogTitle', { name: groupName })}
      description={t('modules.groupDesc')}
      footer={
        <>
          {canUpdate && !sameModuleList(selection, base) ? (
            <ActionButton
              type="button"
              variant="ghost"
              className="mr-auto"
              onClick={() => setDraft(base)}
            >
              {t('modules.resetToTemplate')}
            </ActionButton>
          ) : null}
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </ActionButton>
          <ActionButton
            type="button"
            variant="primary"
            disabled={!canUpdate || !changed}
            loading={saveMutation.isPending}
            onClick={() => saveMutation.mutate(overrides)}
          >
            {t('common.saveChanges')}
          </ActionButton>
        </>
      }
    >
      {isError ? (
        <InlineNotice tone="fault" title={getApiErrorMessage(error, t('modules.loadFailed'))} />
      ) : !data ? (
        <p className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
          {t('modules.loading')}
        </p>
      ) : (
        <div className="space-y-4">
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            {data.templateModules
              ? t('modules.groupFollows', { template: data.templateName ?? '' })
              : t('modules.noListGroup')}
          </p>
          <ModulePicker value={selection} onChange={setDraft} disabled={!canUpdate} base={base} />
          {data.managed && data.servers.length > 0 ? (
            <section aria-label={t('modules.group.servers')} className="space-y-2">
              <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                {t('modules.group.servers')}
              </h3>
              <ul className="divide-y divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)]">
                {data.servers.map((server) => (
                  <GroupServerRow key={server.id} server={server} />
                ))}
              </ul>
            </section>
          ) : null}
        </div>
      )}
    </VantageModal>
  )
}
