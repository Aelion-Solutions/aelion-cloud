'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { User } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { ConfirmModal } from '@/ui'
import { toast } from 'sonner'

interface DeleteUserDialogProps {
  user: User | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function DeleteUserDialog({ user, open, onOpenChange }: DeleteUserDialogProps) {
  const queryClient = useQueryClient()

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!user) {
        throw new Error('No user selected')
      }

      const response = await api.delete(`/api/users/${user.id}`)
      return response.data
    },
    onSuccess: () => {
      toast.success('User deleted successfully')
      void queryClient.invalidateQueries({ queryKey: ['users'] })
      void queryClient.invalidateQueries({ queryKey: ['roles'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete user'))
    },
  })

  return (
    <ConfirmModal
      open={open}
      onOpenChange={onOpenChange}
      title="Delete User"
      description={
        <>
          Are you sure you want to delete user{' '}
          <strong className="font-medium text-[var(--ae-text-primary)]">{user?.username}</strong>?
          This action cannot be undone.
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
