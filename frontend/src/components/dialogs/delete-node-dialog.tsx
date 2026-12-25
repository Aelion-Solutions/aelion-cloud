'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Node } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { toast } from 'sonner'

interface DeleteNodeDialogProps {
  node: Pick<Node, 'id' | 'name'> | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function DeleteNodeDialog({ node, open, onOpenChange }: DeleteNodeDialogProps) {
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
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete node'))
    },
  })

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete Node</AlertDialogTitle>
          <AlertDialogDescription>
            Are you sure you want to delete <strong>{node?.name}</strong>? 
            All servers on this node must be migrated or deleted first.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction
            onClick={() => deleteMutation.mutate()}
            className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
          >
            {deleteMutation.isPending ? 'Deleting...' : 'Delete'}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
