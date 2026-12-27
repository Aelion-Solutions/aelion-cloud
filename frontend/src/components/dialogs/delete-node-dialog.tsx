'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Node } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { ConfirmModal } from '@/ui'
import { toast } from 'sonner'

interface DeleteNodeDialogProps {
  node: Pick<Node, 'id' | 'name'> | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDeleted?: () => void
}

export function DeleteNodeDialog({ node, open, onOpenChange, onDeleted }: DeleteNodeDialogProps) {
  const queryClient = useQueryClient()

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!node) {
        throw new Error('No node selected')
      }

      const response = await api.delete(`/api/nodes/${node.id}`)
      return response.data
    },
    onSuccess: () => {
      toast.success('Node deleted successfully')
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      onOpenChange(false)
      onDeleted?.()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete node'))
    },
  })

  return (
    <ConfirmModal
      open={open}
      onOpenChange={onOpenChange}
      title="Delete Node"
      description={
        <>
          Are you sure you want to delete{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">{node?.name}</strong>? All
          servers on this node must be migrated or deleted first.
        </>
      }
      confirmLabel="Delete"
      destructive
      loading={deleteMutation.isPending}
      onConfirm={() => {
        if (!deleteMutation.isPending) {
          deleteMutation.mutate()
        }
      }}
    />
  )
}
