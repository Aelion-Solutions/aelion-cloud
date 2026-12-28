'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Server } from '@aelion/shared'
import { formatServerStatusLabel, serverStatusToJSON, ServerStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { ConfirmModal, InlineNotice, SwitchControl } from '@/ui'
import { toast } from 'sonner'

interface DeleteServerDialogProps {
  server: (Server & { liveStatusRaw?: string }) | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDeleted?: () => void
}

export function DeleteServerDialog({
  server,
  open,
  onOpenChange,
  onDeleted,
}: DeleteServerDialogProps) {
  const queryClient = useQueryClient()
  const [forceDelete, setForceDelete] = useState(false)

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!server) {
        throw new Error('No server selected')
      }

      const deletedServerId = server.id
      const forceSuffix = forceDelete ? '?force=true' : ''
      const response = await api.delete(`/api/servers/${deletedServerId}${forceSuffix}`)
      return { data: response.data, deletedServerId }
    },
    onSuccess: async ({ deletedServerId }) => {
      toast.success('Server deleted successfully')
      await Promise.all([
        queryClient.cancelQueries({ queryKey: ['server', deletedServerId] }),
        queryClient.cancelQueries({ queryKey: ['servers', deletedServerId] }),
        queryClient.cancelQueries({ queryKey: ['proxy-parents', deletedServerId] }),
      ])
      onOpenChange(false)
      onDeleted?.()
      queryClient.removeQueries({ queryKey: ['server', deletedServerId], type: 'inactive' })
      queryClient.removeQueries({ queryKey: ['servers', deletedServerId], type: 'inactive' })
      queryClient.removeQueries({ queryKey: ['proxy-parents', deletedServerId], type: 'inactive' })
      void queryClient.invalidateQueries({ queryKey: ['servers'], exact: true })
    },
    onError: (error: unknown) => {
      const code =
        typeof error === 'object' && error && 'response' in error
          ? (error as { response?: { data?: { error?: { code?: string } } } }).response?.data
              ?.error?.code
          : undefined
      const message = getApiErrorMessage(error, 'Failed to delete server')

      if (code === 'SERVER_RUNNING') {
        toast.error(
          'Server is still running. Enable Force delete to stop and remove it in one step.',
        )
        return
      }

      if (code === 'FORCE_STOP_TIMEOUT' || code === 'FORCE_STOP_FAILED') {
        toast.error(`Force delete failed: ${message}`)
        return
      }

      toast.error(message)
    },
  })

  const statusString = (
    server?.liveStatusRaw ?? serverStatusToJSON(server?.status ?? ServerStatus.STOPPED)
  ).toLowerCase()
  const isLikelyRunning = ['running', 'starting', 'restarting', 'stopping'].includes(statusString)

  return (
    <ConfirmModal
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          setForceDelete(false)
        }
        onOpenChange(nextOpen)
      }}
      title="Delete Server"
      description={
        <>
          Are you sure you want to delete{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">{server?.name}</strong>?
          This action cannot be undone. All server data will be permanently removed.
        </>
      }
      confirmLabel={forceDelete ? 'Force Delete' : 'Delete'}
      destructive
      loading={deleteMutation.isPending}
      onConfirm={() => {
        if (!deleteMutation.isPending) {
          deleteMutation.mutate()
        }
      }}
    >
      <div className="space-y-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-3">
        <SwitchControl
          id="force-delete-server"
          label="Force delete"
          description="If enabled, the backend will stop the server first and then delete it"
          checked={forceDelete}
          onCheckedChange={setForceDelete}
          disabled={deleteMutation.isPending}
          aria-label="Enable force delete"
        />
        {isLikelyRunning && !forceDelete ? (
          <InlineNotice
            tone="warn"
            title={`This server is currently ${formatServerStatusLabel(statusString)}. Standard delete will fail until it is stopped.`}
          />
        ) : null}
      </div>
    </ConfirmModal>
  )
}
