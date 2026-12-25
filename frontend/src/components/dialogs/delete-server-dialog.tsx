'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Server } from '@aelion/shared'
import { formatServerStatusLabel, serverStatusToJSON, ServerStatus } from '@aelion/shared'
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

interface DeleteServerDialogProps {
  server: (Server & { liveStatusRaw?: string }) | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDeleted?: () => void
}

export function DeleteServerDialog({ server, open, onOpenChange, onDeleted }: DeleteServerDialogProps) {
  const queryClient = useQueryClient()
  const [forceDelete, setForceDelete] = useState(false)

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!server) {
        throw new Error('No server selected')
      }

      const forceSuffix = forceDelete ? '?force=true' : ''
      const response = await api.delete(`/api/servers/${server.id}${forceSuffix}`)
      return response.data
    },
    onSuccess: () => {
      toast.success('Server deleted successfully')
      void queryClient.invalidateQueries({ queryKey: ['servers'] })
      onOpenChange(false)
      onDeleted?.()
    },
    onError: (error: unknown) => {
      const code = typeof error === 'object' && error && 'response' in error
        ? (error as { response?: { data?: { error?: { code?: string } } } }).response?.data?.error?.code
        : undefined
      const message = getApiErrorMessage(error, 'Failed to delete server')

      if (code === 'SERVER_RUNNING') {
        toast.error('Server is still running. Enable Force delete to stop and remove it in one step.')
        return
      }

      if (code === 'FORCE_STOP_TIMEOUT' || code === 'FORCE_STOP_FAILED') {
        toast.error(`Force delete failed: ${message}`)
        return
      }

      toast.error(message)
    },
  })

  const statusString = (server?.liveStatusRaw ?? serverStatusToJSON(server?.status ?? ServerStatus.STOPPED)).toLowerCase()
  const isLikelyRunning = ['running', 'starting', 'restarting', 'stopping'].includes(statusString)

  return (
    <AlertDialog open={open} onOpenChange={(nextOpen) => {
      if (!nextOpen) {
        setForceDelete(false)
      }
      onOpenChange(nextOpen)
    }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete Server</AlertDialogTitle>
          <AlertDialogDescription>
            Are you sure you want to delete <strong>{server?.name}</strong>? This action cannot be undone.
            All server data will be permanently removed.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <div className="space-y-3 rounded-md border p-3">
          <div className="flex items-start justify-between gap-3">
            <div className="space-y-1">
              <Label htmlFor="force-delete-server" className="text-sm font-medium">
                Force delete
              </Label>
              <p className="text-xs text-muted-foreground">
                If enabled, the backend will stop the server first and then delete it.
              </p>
            </div>
            <Switch
              id="force-delete-server"
              checked={forceDelete}
              onCheckedChange={setForceDelete}
              disabled={deleteMutation.isPending}
              aria-label="Enable force delete"
            />
          </div>
          {isLikelyRunning && !forceDelete && (
            <p className="text-xs text-warning">
              This server is currently {formatServerStatusLabel(statusString)}. Standard delete will fail until it is stopped.
            </p>
          )}
        </div>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction
            disabled={deleteMutation.isPending}
            onClick={(event) => {
              event.preventDefault()
              if (!deleteMutation.isPending) {
                deleteMutation.mutate()
              }
            }}
            className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
          >
            {deleteMutation.isPending ? 'Deleting...' : forceDelete ? 'Force Delete' : 'Delete'}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
