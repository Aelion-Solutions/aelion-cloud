'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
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
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { toast } from 'sonner'
import { bulkSummaryToastLevel, formatBulkSummaryToast, type BulkSkip } from '@/lib/server-bulk-actions'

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
      void queryClient.invalidateQueries({ queryKey: ['servers'] })
      onDeleted?.(succeeded)
      onOpenChange(false)
      setForceDelete(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete servers'))
    },
  })

  return (
    <AlertDialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) setForceDelete(false)
        onOpenChange(nextOpen)
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            Delete {servers.length} server{servers.length === 1 ? '' : 's'}
          </AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-2 text-sm text-muted-foreground">
              <p>
                This action cannot be undone. Group-managed servers are never included.
              </p>
              <ul className="list-disc pl-5 space-y-0.5">
                {previewServers.map((server) => (
                  <li key={server.id}>{server.name}</li>
                ))}
                {overflowCount > 0 && (
                  <li key="__overflow">and {overflowCount} more</li>
                )}
              </ul>
              {skipped.length > 0 && (
                <p>
                  {skipped.length} selected server{skipped.length === 1 ? '' : 's'} will be skipped
                  (group-managed or ineligible).
                </p>
              )}
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <div className="space-y-3 rounded-md border p-3">
          <div className="flex items-start justify-between gap-3">
            <div className="space-y-1">
              <Label htmlFor="force-delete-servers" className="text-sm font-medium">
                Force delete
              </Label>
              <p className="text-xs text-muted-foreground">
                If enabled, the backend will stop each server first and then delete it.
              </p>
            </div>
            <Switch
              id="force-delete-servers"
              checked={forceDelete}
              onCheckedChange={setForceDelete}
              disabled={deleteMutation.isPending}
              aria-label="Enable force delete"
            />
          </div>
        </div>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={deleteMutation.isPending}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            disabled={deleteMutation.isPending || servers.length === 0}
            onClick={(event) => {
              event.preventDefault()
              if (!deleteMutation.isPending && servers.length > 0) {
                deleteMutation.mutate()
              }
            }}
            className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
          >
            {deleteMutation.isPending
              ? 'Deleting...'
              : forceDelete
                ? `Force Delete ${servers.length}`
                : `Delete ${servers.length}`}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
