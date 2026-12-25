'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import { JobStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { useJob } from '@/hooks/use-job'
import { openJobsDrawer } from '@/lib/jobs-ui'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription } from '@/components/ui/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { AlertCircle, CheckCircle, Clock, RefreshCw, AlertTriangle, CloudUpload, Boxes, Loader2 } from 'lucide-react'
import { formatRelativeTime } from '@aelion/shared'
import { toast } from 'sonner'

interface TemplateSyncStatusItem {
  nodeId: string
  nodeName: string
  nodeStatus?: string
  status: string
  syncedAt?: string | null
  checksum?: string | null
  errorMessage?: string | null
}

interface TemplateSyncStatusDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  templateId: string
  templateName: string
}

function isOutdatedStatus(status: string): boolean {
  return status === 'outdated' || status === 'error' || status === 'pending'
}

export function TemplateSyncStatusDialog({
  open,
  onOpenChange,
  templateId,
  templateName,
}: TemplateSyncStatusDialogProps) {
  const queryClient = useQueryClient()
  const [activeSyncJobId, setActiveSyncJobId] = useState<string | null>(null)

  const { data: syncStatus, isLoading, refetch, isFetching } = useQuery<TemplateSyncStatusItem[]>({
    queryKey: ['template-sync-status', templateId],
    queryFn: async () => {
      const response = await api.get(`/api/templates/${templateId}/sync-status`)
      return response.data.data
    },
    enabled: open,
    refetchInterval: open ? 5000 : false,
  })

  const outdatedNodeIds = useMemo(
    () => (syncStatus ?? []).filter((item) => isOutdatedStatus(item.status)).map((item) => item.nodeId),
    [syncStatus],
  )

  const { data: syncJob } = useJob(activeSyncJobId, !!activeSyncJobId)

  useEffect(() => {
    if (!syncJob || !activeSyncJobId) return

    if (syncJob.status === JobStatus.COMPLETED) {
      toast.success('Template sync completed')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      void queryClient.invalidateQueries({ queryKey: ['template-sync-status', templateId] })
      setActiveSyncJobId(null)
    } else if (syncJob.status === JobStatus.FAILED) {
      toast.error(syncJob.error || 'Template sync failed')
      setActiveSyncJobId(null)
    }
  }, [syncJob, activeSyncJobId, queryClient, templateId])

  const syncMutation = useMutation({
    mutationFn: async (nodeIds: string[]) => {
      const response = await api.post<ApiResponse<{ jobId: string }>>(`/api/templates/${templateId}/sync`, {
        nodeIds,
      })
      return response.data.data
    },
    onSuccess: (data) => {
      if (data?.jobId) {
        setActiveSyncJobId(data.jobId)
        toast.info('Template sync started', { description: 'This may take a second.' })
      } else {
        toast.error('Failed to queue template sync')
      }
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      void queryClient.invalidateQueries({ queryKey: ['template-sync-status', templateId] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to sync template'))
    },
  })

  const syncInFlight = !!activeSyncJobId || syncMutation.isPending

  const getStatusIcon = (status: string) => {
    switch (status) {
      case 'synced':
        return <CheckCircle className="h-4 w-4 text-success shrink-0" />
      case 'syncing':
        return <Clock className="h-4 w-4 text-primary animate-spin shrink-0" />
      case 'outdated':
        return <AlertTriangle className="h-4 w-4 text-warning shrink-0" />
      case 'error':
        return <AlertCircle className="h-4 w-4 text-destructive shrink-0" />
      default:
        return <Clock className="h-4 w-4 text-muted-foreground shrink-0" />
    }
  }

  const getStatusBadge = (status: string) => {
    switch (status) {
      case 'synced':
        return <Badge className="bg-success/10 text-success border-success/20">Synced</Badge>
      case 'syncing':
        return <Badge className="bg-primary/10 text-primary border-primary/20">Syncing</Badge>
      case 'outdated':
        return <Badge className="bg-warning/10 text-warning border-warning/20">Outdated</Badge>
      case 'error':
        return <Badge variant="destructive">Error</Badge>
      case 'pending':
        return <Badge variant="outline">Pending</Badge>
      default:
        return <Badge variant="outline">{status}</Badge>
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>Template Sync Status</DialogTitle>
          <DialogDescription>
            Sync status for &quot;{templateName}&quot; across all nodes
          </DialogDescription>
        </DialogHeader>

        {syncInFlight && (
          <div className="flex items-center gap-2 rounded-md border border-primary/30 bg-primary/10 px-3 py-2 text-sm">
            <Loader2 className="h-4 w-4 animate-spin text-primary shrink-0" />
            <span className="flex-1">Sync job in progress…</span>
            <Button variant="link" size="sm" className="h-auto p-0 text-xs" onClick={openJobsDrawer}>
              <Boxes className="h-3.5 w-3.5 mr-1" />
              Jobs drawer
            </Button>
          </div>
        )}

        <div className="max-h-[50vh] overflow-y-auto rounded-md border">
          {isLoading ? (
            <div className="flex items-center justify-center py-8">
              <Clock className="h-5 w-5 animate-spin text-muted-foreground mr-2" />
              <span className="text-muted-foreground">Loading sync status…</span>
            </div>
          ) : !syncStatus || syncStatus.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-8 text-muted-foreground">
              <AlertCircle className="h-8 w-8 mb-2" />
              <p>No nodes available</p>
            </div>
          ) : (
            <table className="w-full text-sm">
              <thead className="bg-muted/50 sticky top-0">
                <tr className="text-left text-xs text-muted-foreground">
                  <th className="px-3 py-2 font-medium">Node</th>
                  <th className="px-3 py-2 font-medium">Status</th>
                  <th className="px-3 py-2 font-medium hidden sm:table-cell">Last synced</th>
                  <th className="px-3 py-2 font-medium text-right">Action</th>
                </tr>
              </thead>
              <tbody>
                {syncStatus.map((item) => (
                  <tr key={item.nodeId} className="border-t">
                    <td className="px-3 py-2.5">
                      <div className="flex items-center gap-2">
                        {getStatusIcon(item.status)}
                        <div className="min-w-0">
                          <p className="font-medium truncate">{item.nodeName}</p>
                          {item.nodeStatus === 'offline' && (
                            <p className="text-xs text-muted-foreground">Offline</p>
                          )}
                          {item.errorMessage && (
                            <p className="text-xs text-destructive line-clamp-2 mt-0.5">
                              {item.errorMessage}
                            </p>
                          )}
                        </div>
                      </div>
                    </td>
                    <td className="px-3 py-2.5">{getStatusBadge(item.status)}</td>
                    <td className="px-3 py-2.5 hidden sm:table-cell text-muted-foreground text-xs">
                      {item.syncedAt ? formatRelativeTime(new Date(item.syncedAt)) : '-'}
                    </td>
                    <td className="px-3 py-2.5 text-right">
                      {item.status !== 'synced' && (
                        <Button
                          variant="outline"
                          size="sm"
                          className="h-7 text-xs"
                          disabled={syncInFlight}
                          onClick={() => syncMutation.mutate([item.nodeId])}
                        >
                          <CloudUpload className="h-3.5 w-3.5 mr-1" />
                          Sync
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t">
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => refetch()}
              disabled={isLoading || isFetching}
            >
              <RefreshCw className={`h-4 w-4 mr-2 ${isFetching ? 'animate-spin' : ''}`} />
              Refresh
            </Button>
            {outdatedNodeIds.length > 0 && (
              <Button
                size="sm"
                disabled={syncInFlight}
                onClick={() => syncMutation.mutate(outdatedNodeIds)}
              >
                <CloudUpload className="h-4 w-4 mr-2" />
                Sync all outdated ({outdatedNodeIds.length})
              </Button>
            )}
          </div>
          <div className="flex gap-2">
            <Button variant="ghost" size="sm" onClick={openJobsDrawer}>
              <Boxes className="h-4 w-4 mr-2" />
              Jobs
            </Button>
            <Button variant="outline" size="sm" onClick={() => onOpenChange(false)}>
              Close
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
