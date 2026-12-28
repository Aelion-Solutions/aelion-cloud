'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { serverSoftwareFromJSON } from '@aelion/shared'
import { toast } from 'sonner'
import { usePermission } from '@/hooks/use-permission'
import { api, getApiErrorMessage } from '@/lib/api'
import { useT } from '@/lib/i18n'
import {
  fetchModuleOptions,
  moduleQueryKeys,
  sameModuleEntry,
  type ModuleEntry,
  type ModuleOption,
} from '@/lib/modules'
import { getServerSoftwareLabel } from '@/lib/runtime-options'
import { ActionButton, CheckboxControl, InlineNotice, Tag } from '@/ui'

interface ModulePickerProps {
  value: ModuleEntry[]
  onChange: (value: ModuleEntry[]) => void
  disabled?: boolean
  /** The template's list. Set for groups, to mark what differs from it. */
  base?: ModuleEntry[]
}

function withUnknownEntries(options: ModuleOption[], entries: ModuleEntry[]): ModuleOption[] {
  const known = new Set(options.map((option) => option.id))
  const missing = [...new Set(entries.map((entry) => entry.id))].filter((id) => !known.has(id))
  return [
    ...options,
    ...missing.map((id) => ({
      id,
      name: id,
      description: '',
      custom: true,
      softwares: [],
      approvedVersion: '',
      latestVersion: '',
      updateAvailable: false,
    })),
  ]
}

/** Tick list of everything a server can get next to Aero. */
export function ModulePicker({ value, onChange, disabled = false, base }: ModulePickerProps) {
  const t = useT()
  const queryClient = useQueryClient()
  const { checkPermission } = usePermission()
  const canApprove = checkPermission('settings.update')

  const { data: options, isError, error, refetch } = useQuery({
    queryKey: moduleQueryKeys.options,
    queryFn: fetchModuleOptions,
  })

  const approveMutation = useMutation({
    mutationFn: async (option: ModuleOption) => {
      await api.put(`/api/plugins/modules/${encodeURIComponent(option.id)}/version`, {
        version: option.latestVersion,
      })
    },
    onSuccess: (_data, option) => {
      toast.success(
        t('modules.approved', { module: option.name, version: option.latestVersion }),
      )
      void queryClient.invalidateQueries({ queryKey: moduleQueryKeys.options })
      void queryClient.invalidateQueries({ queryKey: ['server-modules'] })
      void queryClient.invalidateQueries({ queryKey: ['group-modules'] })
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('modules.approveFailed')))
    },
  })

  if (isError) {
    return (
      <InlineNotice
        tone="fault"
        title={getApiErrorMessage(error, t('modules.loadFailed'))}
        action={
          <ActionButton variant="secondary" size="sm" onClick={() => void refetch()}>
            {t('common.retry')}
          </ActionButton>
        }
      />
    )
  }
  if (!options) {
    return (
      <p className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
        {t('modules.loading')}
      </p>
    )
  }

  const toggle = (id: string, checked: boolean) => {
    if (!checked) {
      onChange(value.filter((entry) => entry.id !== id))
      return
    }
    // Ticking a template module again brings back the template's own settings.
    const original = base?.find((entry) => entry.id === id)
    onChange([...value, original ?? { id, required: false }])
  }

  return (
    <ul className="divide-y divide-[var(--ae-border-subtle)] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
      {withUnknownEntries(options, [...value, ...(base ?? [])]).map((option) => {
        const entry = value.find((item) => item.id === option.id)
        const baseEntry = base?.find((item) => item.id === option.id)
        const version = entry?.version || option.approvedVersion
        return (
          <li key={option.id} className="flex flex-wrap items-start gap-x-4 gap-y-2 px-4 py-3">
            <div className="min-w-[220px] flex-1">
              <CheckboxControl
                label={option.name}
                description={option.description || undefined}
                checked={Boolean(entry)}
                disabled={disabled}
                onCheckedChange={(checked) => toggle(option.id, checked === true)}
              />
              <div className="mt-1.5 flex flex-wrap items-center gap-1.5 pl-6">
                {option.softwares.map((software) => (
                  <Tag key={software}>
                    {getServerSoftwareLabel(serverSoftwareFromJSON(software))}
                  </Tag>
                ))}
                {version ? <Tag tone="mono">{version}</Tag> : null}
                {base && entry && !(baseEntry && sameModuleEntry(baseEntry, entry)) ? (
                  <Tag tone="accent">{t('modules.addedInGroup')}</Tag>
                ) : null}
                {!entry && baseEntry ? (
                  <Tag tone="warn">{t('modules.removedInGroup')}</Tag>
                ) : null}
              </div>
            </div>
            <div className="flex items-center gap-3">
              {option.updateAvailable && canApprove && !entry?.version ? (
                <ActionButton
                  type="button"
                  variant="secondary"
                  size="sm"
                  title={t('modules.approveHint')}
                  loading={approveMutation.isPending && approveMutation.variables?.id === option.id}
                  disabled={approveMutation.isPending}
                  onClick={() => approveMutation.mutate(option)}
                >
                  {t('modules.approve', { version: option.latestVersion })}
                </ActionButton>
              ) : null}
              {entry ? (
                <CheckboxControl
                  label={t('modules.required')}
                  aria-label={t('modules.requiredFor', { module: option.name })}
                  checked={entry.required}
                  disabled={disabled}
                  onCheckedChange={(checked) =>
                    onChange(
                      value.map((item) =>
                        item.id === option.id ? { ...item, required: checked === true } : item,
                      ),
                    )
                  }
                />
              ) : null}
            </div>
          </li>
        )
      })}
    </ul>
  )
}
