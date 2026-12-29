'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import type { RestServerGroup } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { ActionButton, ConfirmModal, InlineNotice } from '@/ui'
import { toast } from 'sonner'

interface DeleteGroupDialogProps {
  group: RestServerGroup | null
  serverCount: number
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function DeleteGroupDialog({
  group,
  serverCount,
  open,
  onOpenChange,
}: DeleteGroupDialogProps) {
  const queryClient = useQueryClient()
  const hasServers = serverCount > 0

  const releaseMutation = useMutation({
    mutationFn: async () => {
      if (!group) {
        throw new Error('No group selected')
      }
      const response = await api.post(`/api/groups/${group.id}/release-servers`)
      return response.data
    },
    onSuccess: async () => {
      toast.success('Servers released from group')
      await queryClient.refetchQueries({ queryKey: ['servers'] })
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to release servers'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!group) {
        throw new Error('No group selected')
      }

      const response = await api.delete(`/api/groups/${group.id}`)
      return response.data
    },
    onSuccess: () => {
      toast.success('Server group deleted successfully')
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete group'))
    },
  })

  return (
    <ConfirmModal
      open={open}
      onOpenChange={onOpenChange}
      title="Delete Server Group"
      description={
        hasServers ? (
          <div className="space-y-2">
            <p>
              <strong className="font-medium text-[var(--ae-text-primary)]">{group?.name}</strong>{' '}
              still has {serverCount} server{serverCount === 1 ? '' : 's'} assigned. Release them
              before deleting this group.
            </p>
            <p>
              Released servers become standalone and keep running on their nodes. This also pauses
              scaling and ends a running template rollout.
            </p>
          </div>
        ) : (
          <p>
            Are you sure you want to delete{' '}
            <strong className="font-medium text-[var(--ae-text-primary)]">{group?.name}</strong>?
            This action cannot be undone.
          </p>
        )
      }
      confirmLabel="Delete"
      destructive
      loading={deleteMutation.isPending}
      disabled={hasServers}
      onConfirm={() => {
        if (!hasServers && !deleteMutation.isPending) {
          deleteMutation.mutate()
        }
      }}
    >
      {hasServers ? (
        <InlineNotice
          tone="warn"
          title="Group cannot be deleted while servers are assigned"
          action={
            <div className="flex flex-wrap items-center gap-2">
              <ActionButton variant="outline" size="sm" asChild>
                <Link href={`/servers?groupId=${group?.id}`}>View servers</Link>
              </ActionButton>
              <ActionButton
                variant="secondary"
                size="sm"
                loading={releaseMutation.isPending}
                onClick={() => releaseMutation.mutate()}
                disabled={releaseMutation.isPending}
              >
                {releaseMutation.isPending ? 'Releasing' : 'Release all servers'}
              </ActionButton>
            </div>
          }
        />
      ) : null}
    </ConfirmModal>
  )
}
