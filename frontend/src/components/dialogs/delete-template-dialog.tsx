'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { ServerTemplate } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { ConfirmModal } from '@/ui'
import { toast } from 'sonner'

interface DeleteTemplateDialogProps {
  template: ServerTemplate | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function DeleteTemplateDialog({
  template,
  open,
  onOpenChange,
}: DeleteTemplateDialogProps) {
  const queryClient = useQueryClient()

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!template) {
        throw new Error('No template selected')
      }

      const response = await api.delete(`/api/templates/${template.id}`)
      return response.data
    },
    onSuccess: () => {
      toast.success('Template deleted successfully')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete template'))
    },
  })

  return (
    <ConfirmModal
      open={open}
      onOpenChange={onOpenChange}
      title="Delete Template"
      description={
        <>
          Are you sure you want to delete the template &quot;
          <span className="font-medium text-[var(--ae-text-primary)]">{template?.name}</span>
          &quot;? This action cannot be undone. Servers using this template may be affected.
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
