'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { ModulePicker } from '@/components/modules/module-picker'
import { usePermission } from '@/hooks/use-permission'
import { api, getApiErrorMessage } from '@/lib/api'
import { useT } from '@/lib/i18n'
import {
  fetchModules,
  moduleQueryKeys,
  sameModuleList,
  type ModuleEntry,
  type TemplateModules,
} from '@/lib/modules'
import { ActionButton, InlineNotice, VantageModal } from '@/ui'

interface TemplateModulesDialogProps {
  templateId: string
  templateName: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function TemplateModulesDialog({
  templateId,
  templateName,
  open,
  onOpenChange,
}: TemplateModulesDialogProps) {
  const t = useT()
  const queryClient = useQueryClient()
  const { checkPermission } = usePermission()
  const canUpdate = checkPermission('templates.update')
  const [draft, setDraft] = useState<ModuleEntry[] | null | undefined>(undefined)

  const { data, isError, error } = useQuery({
    queryKey: moduleQueryKeys.template(templateId),
    queryFn: () => fetchModules<TemplateModules>('templates', templateId),
    enabled: open,
  })

  const saveMutation = useMutation({
    mutationFn: async (modules: ModuleEntry[] | null) => {
      await api.put(`/api/templates/${templateId}/modules`, { modules })
    },
    onSuccess: () => {
      toast.success(t('modules.saved'))
      void queryClient.invalidateQueries({ queryKey: moduleQueryKeys.template(templateId) })
      void queryClient.invalidateQueries({ queryKey: ['group-modules'] })
      void queryClient.invalidateQueries({ queryKey: ['server-modules'] })
      onOpenChange(false)
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('modules.saveFailed')))
    },
  })

  const stored = data?.modules ?? null
  const list = draft === undefined ? stored : draft
  const changed = Boolean(data) && !sameModuleList(list, stored)

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('modules.dialogTitle', { name: templateName })}
      description={t('modules.templateDesc')}
      footer={
        <>
          {canUpdate && list !== null ? (
            <ActionButton
              type="button"
              variant="ghost"
              className="mr-auto"
              onClick={() => setDraft(null)}
            >
              {t('modules.removeList')}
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
            onClick={() => saveMutation.mutate(list)}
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
      ) : list === null ? (
        <div className="space-y-3 text-[0.8125rem] text-[var(--ae-text-secondary)]">
          <p>{t('modules.noListTemplate')}</p>
          {canUpdate ? (
            <ActionButton type="button" variant="secondary" size="sm" onClick={() => setDraft([])}>
              {t('modules.createList')}
            </ActionButton>
          ) : null}
        </div>
      ) : (
        <div className="space-y-3">
          <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">{t('modules.listHint')}</p>
          <ModulePicker value={list} onChange={setDraft} disabled={!canUpdate} />
        </div>
      )}
    </VantageModal>
  )
}
