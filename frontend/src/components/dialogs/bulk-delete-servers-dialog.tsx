'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { ConfirmModal, InlineNotice, SwitchControl } from '@/ui'
import { toast } from 'sonner'
import {
  bulkSummaryToastLevel,
  formatBulkSummaryToast,
  type BulkSkip,
} from '@/lib/server-bulk-actions'

const PREVIEW_LIMIT = 8

interface BulkDeleteServersDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  servers: Array<{ id: string; name: string }>
  skipped: BulkSkip[]
  onDeleted?: (deletedIds: string[]) => void
}

export function BulkDeleteServersDialog({
  open,
  onOpenChange,
  servers,
  skipped,
  onDeleted,
}: BulkDeleteServersDialogProps) {
  const queryClient = useQueryClient()
  const [forceDelete, setForceDelete] = useState(false)

  const previewServers = useMemo(() => servers.slice(0, PREVIEW_LIMIT), [servers])
  const overflowCount = Math.max(0, servers.length - PREVIEW_LIMIT)

  const deleteMutation = useMutation({
    mutationFn: async () => {
      const forceSuffix = forceDelete ? '?force=true' : ''
      const results = await Promise.allSettled(
        servers.map(async (server) => {
          await api.delete(`/api/servers/${server.id}${forceSuffix}`)
          return server.id
        }),
      )

      const succeeded: string[] = []
      let failed = 0
      for (const result of results) {
        if (result.status === 'fulfilled') {
          succeeded.push(result.value)
        } else {
          failed += 1
        }
      }

      return { succeeded, failed }
    },
    onSuccess: ({ succeeded, failed }) => {
      const summary = formatBulkSummaryToast({
        action: 'delete',
        succeeded: succeeded.length,
        failed,
        skipped,
      })
      const level = bulkSummaryToastLevel({ succeeded: succeeded.length, failed })
      if (level === 'error') toast.error(summary)
      else if (level === 'message') toast.message(summary)
      else toast.success(summary)
      for (const deletedId of succeeded) {
        void queryClient.cancelQueries({ queryKey: ['server', deletedId] })
        void queryClient.cancelQueries({ queryKey: ['servers', deletedId] })
        queryClient.removeQueries({ queryKey: ['server', deletedId], type: 'inactive' })
        queryClient.removeQueries({ queryKey: ['servers', deletedId], type: 'inactive' })
      }
      void queryClient.invalidateQueries({ queryKey: ['servers'], exact: true })
      onDeleted?.(succeeded)
      onOpenChange(false)
      setForceDelete(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete servers'))
    },
  })

  return (
    <ConfirmModal
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) setForceDelete(false)
        onOpenChange(nextOpen)
      }}
      title={`Delete ${servers.length} server${servers.length === 1 ? '' : 's'}`}
      description={
        <div className="space-y-2">
          <p>This action cannot be undone. Group-managed servers are never included.</p>
          <ul className="list-disc space-y-0.5 pl-5 font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
            {previewServers.map((server) => (
              <li key={server.id}>{server.name}</li>
            ))}
            {overflowCount > 0 ? (
              <li key="__overflow" className="font-sans text-[var(--ae-text-muted)]">
                and {overflowCount} more
              </li>
            ) : null}
          </ul>
          {skipped.length > 0 ? (
            <InlineNotice
              tone="warn"
              title={`${skipped.length} selected server${skipped.length === 1 ? '' : 's'} will be skipped (group-managed or ineligible)`}
            />
          ) : null}
        </div>
      }
      confirmLabel={forceDelete ? `Force Delete ${servers.length}` : `Delete ${servers.length}`}
      destructive
      loading={deleteMutation.isPending}
      disabled={servers.length === 0}
      onConfirm={() => {
        if (!deleteMutation.isPending && servers.length > 0) {
          deleteMutation.mutate()
        }
      }}
    >
      <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-3">
        <SwitchControl
          id="force-delete-servers"
          label="Force delete"
          description="If enabled, the backend will stop each server first and then delete it"
          checked={forceDelete}
          onCheckedChange={setForceDelete}
          disabled={deleteMutation.isPending}
          aria-label="Enable force delete"
        />
      </div>
    </ConfirmModal>
  )
}
