'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import type { RestServerGroup } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { toast } from 'sonner'

interface DeleteGroupDialogProps {
  group: RestServerGroup | null
  serverCount: number
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function DeleteGroupDialog({ group, serverCount, open, onOpenChange }: DeleteGroupDialogProps) {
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
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete Server Group</AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-3 text-sm text-muted-foreground">
              {hasServers ? (
                <>
                  <p>
                    <strong>{group?.name}</strong> still has {serverCount} server{serverCount === 1 ? '' : 's'} assigned.
                    Release them before deleting this group.
                  </p>
                  <p>Released servers become standalone and keep running on their nodes.</p>
                </>
              ) : (
                <p>
                  Are you sure you want to delete <strong>{group?.name}</strong>? This action cannot be undone.
                </p>
              )}
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter className="flex-col gap-2 sm:flex-row sm:justify-end">
          {hasServers && (
            <>
              <Button variant="outline" asChild>
                <Link href={`/servers?groupId=${group?.id}`}>View servers</Link>
              </Button>
              <Button
                variant="secondary"
                onClick={() => releaseMutation.mutate()}
                disabled={releaseMutation.isPending}
              >
                {releaseMutation.isPending ? 'Releasing...' : 'Release all servers'}
              </Button>
            </>
          )}
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <Button
            variant="destructive"
            onClick={() => deleteMutation.mutate()}
            disabled={hasServers || deleteMutation.isPending}
          >
            {deleteMutation.isPending ? 'Deleting...' : 'Delete'}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
