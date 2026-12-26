'use client'

import { useState } from 'react'
import Link from 'next/link'
import { useMutation } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import {
  PROXY_RELATION_ROLE_OPTIONS_STRINGS,
  formatServerStatusLabel,
  serverStatusFromJSON,
} from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { ActionButton, Field, SelectField, StatusMark } from '@/ui'
import { Save, Unlink } from 'lucide-react'
import { toast } from 'sonner'
import { getServerStatusVisual } from '../../_components/server-status-helpers'
import type { ProxyRole, ProxySyncResult, ServerRelationRow } from './proxy-tab-types'

const ROLE_OPTIONS = PROXY_RELATION_ROLE_OPTIONS_STRINGS.map((option) => ({
  value: option,
  label: option,
}))

interface RelationEditRowProps {
  row: ServerRelationRow
  proxyId: string
  onSaved: (result?: ProxySyncResult) => void
  onDetach: () => void
  detachPending: boolean
}

export function RelationEditRow({
  row,
  proxyId,
  onSaved,
  onDetach,
  detachPending,
}: RelationEditRowProps) {
  const [role, setRole] = useState<ProxyRole>(row.role)
  const [configName, setConfigName] = useState(row.configName ?? '')

  const dirty = role !== row.role || (configName.trim() || null) !== (row.configName ?? null)

  const saveMutation = useMutation({
    mutationFn: async () => {
      const response = await api.patch<ApiResponse<ProxySyncResult>>(
        `/api/servers/${proxyId}/proxy-children/${row.childId}`,
        {
          role,
          configName: configName.trim() || null,
        },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      onSaved(data)
    },
    onError: (error) => {
      toast.error(
        formatError(
          getApiErrorMessage(error, 'Failed to update backend'),
          'Failed to update backend',
        ),
      )
    },
  })

  const visual = getServerStatusVisual(serverStatusFromJSON(row.childStatus), row.childStatus)

  return (
    <tr className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]">
      <td className="px-4 py-2.5">
        <Link
          href={`/servers/${row.childId}`}
          className="font-mono text-[0.8125rem] font-medium text-[var(--ae-accent)] hover:underline"
        >
          {row.childName}
        </Link>
      </td>
      <td className="px-4 py-2.5">
        <Field
          aria-label={`Config name for ${row.childName}`}
          value={configName}
          placeholder={row.childName}
          wrapperClassName="w-40"
          className="h-8 font-mono text-[0.75rem]"
          onChange={(e) => setConfigName(e.target.value)}
        />
      </td>
      <td className="px-4 py-2.5">
        <SelectField
          aria-label={`Role for ${row.childName}`}
          value={role}
          onValueChange={(v) => setRole(v as ProxyRole)}
          options={ROLE_OPTIONS}
          className="w-28"
          triggerClassName="h-8 text-[0.8125rem]"
        />
      </td>
      <td className="px-4 py-2.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-secondary)]">
        {row.address}
      </td>
      <td className="px-4 py-2.5">
        <StatusMark
          variant="tag"
          tone={visual.markTone}
          label={formatServerStatusLabel(row.childStatus)}
        />
      </td>
      <td className="px-4 py-2.5 text-right">
        <div className="inline-flex items-center justify-end gap-1">
          <ActionButton
            variant="ghost"
            size="sm"
            leadingIcon={<Save size={13} strokeWidth={1.5} />}
            disabled={!dirty || saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            Save
          </ActionButton>
          <ActionButton
            variant="ghost"
            size="sm"
            leadingIcon={<Unlink size={13} strokeWidth={1.5} />}
            disabled={detachPending}
            onClick={onDetach}
          >
            Detach
          </ActionButton>
        </div>
      </td>
    </tr>
  )
}
