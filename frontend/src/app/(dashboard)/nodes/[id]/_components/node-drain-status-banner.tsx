'use client'

import Link from 'next/link'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, Droplets, Loader2, ShieldAlert, Undo2 } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { api, getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
import type { NodeDrainPhase, NodeDrainStatus } from '@/types/api-responses'

interface NodeDrainStatusBannerProps {
  nodeId: string
  canUpdate: boolean
  onOpenDrainDialog: () => void
}

function getPhaseBadgeClass(phase: NodeDrainPhase): string {
  if (phase === 'drained') {
    return 'border-emerald-500/35 bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
  }
  if (phase === 'blocked') {
    return 'border-destructive/40 bg-destructive/15 text-destructive'
  }
  if (phase === 'draining') {
    return 'border-primary/35 bg-primary/15 text-primary'
  }
  return 'border-amber-500/40 bg-amber-500/15 text-amber-800 dark:text-amber-300'
}

function formatPhaseLabel(phase: NodeDrainPhase): string {
  switch (phase) {
    case 'cordoned':
      return 'Cordoned'
    case 'draining':
      return 'Draining'
    case 'blocked':
      return 'Blocked by Standalone'
    case 'drained':
      return 'Drained'
    default:
      return 'Idle'
  }
}

export function NodeDrainStatusBanner({
  nodeId,
  canUpdate,
  onOpenDrainDialog,
}: NodeDrainStatusBannerProps) {
  const queryClient = useQueryClient()

  const statusQuery = useQuery({
    queryKey: ['node-drain-status', nodeId],
    enabled: Boolean(nodeId),
    retry: false,
    refetchInterval: (query) => {
      const data = query.state.data as NodeDrainStatus | null | undefined
      return data?.isDraining ? 4000 : false
    },
    queryFn: async (): Promise<NodeDrainStatus | null> => {
      try {
        const response = await api.get(`/api/nodes/${encodeURIComponent(nodeId)}/drain-status`)
        return (response.data?.data ?? null) as NodeDrainStatus | null
      } catch {
        return null
      }
    },
  })

  const undrainMutation = useMutation({
    mutationFn: async () => {
      await api.post(`/api/nodes/${encodeURIComponent(nodeId)}/drain/stop`)
    },
    onSuccess: () => {
      toast.success('Node undrained — accepting new server placements')
      void queryClient.invalidateQueries({ queryKey: ['node', nodeId] })
      void queryClient.invalidateQueries({ queryKey: ['node-drain-status', nodeId] })
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to undrain node'))
    },
  })

  const status = statusQuery.data
  if (!status || (!status.isDraining && status.phase === 'idle')) {
    return null
  }

  const blocking = status.blockingStandalone ?? []

  return (
    <Alert
      className={cn(
        status.phase === 'drained'
          ? 'border-emerald-500/35 bg-emerald-500/10'
          : status.phase === 'blocked'
            ? 'border-destructive/40 bg-destructive/10'
            : 'border-amber-500/40 bg-amber-500/10',
      )}
    >
      {status.phase === 'drained' ? (
        <CheckCircle2 className="h-4 w-4 text-emerald-700 dark:text-emerald-300" />
      ) : status.phase === 'draining' ? (
        <Loader2 className="h-4 w-4 animate-spin text-primary" />
      ) : status.phase === 'blocked' ? (
        <ShieldAlert className="h-4 w-4 text-destructive" />
      ) : (
        <AlertTriangle className="h-4 w-4 text-amber-700 dark:text-amber-300" />
      )}

      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="space-y-1.5">
          <AlertTitle className="flex flex-wrap items-center gap-2">
            <span>Node Maintenance Active</span>
            <Badge
              variant="outline"
              className={cn('text-xs font-medium', getPhaseBadgeClass(status.phase))}
            >
              {formatPhaseLabel(status.phase)}
            </Badge>
          </AlertTitle>
          <AlertDescription className="space-y-1.5 text-xs">
            <p className="tabular-nums">
              Remaining servers: <strong className="text-foreground">{status.remainingServers}</strong>{' '}
              · Remaining players:{' '}
              <strong className="text-foreground">{status.remainingPlayers}</strong>
              {status.drainReason ? ` · Reason: ${status.drainReason}` : ''}
            </p>
            {status.error && <p className="text-destructive">Drain warning: {status.error}</p>}
            {blocking.length > 0 && (
              <div className="space-y-1 pt-1">
                <p className="font-medium text-foreground">
                  Blocking standalone servers ({blocking.length}):
                </p>
                <div className="flex flex-wrap gap-1.5">
                  {blocking.map((srv) => (
                    <Link
                      key={srv.id}
                      href={`/servers/${srv.id}`}
                      className="inline-flex items-center gap-1 rounded border border-border bg-background/80 px-2 py-0.5 text-xs hover:underline"
                    >
                      <span className="font-medium">{srv.name}</span>
                      <span className="text-muted-foreground">
                        ({srv.status}
                        {srv.currentPlayers > 0 ? ` · ${srv.currentPlayers} online` : ''})
                      </span>
                    </Link>
                  ))}
                </div>
              </div>
            )}
          </AlertDescription>
        </div>

        {canUpdate && (
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {status.phase === 'cordoned' && (
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={onOpenDrainDialog}
              >
                <Droplets className="mr-1.5 h-3.5 w-3.5" />
                Drain (Evacuate)
              </Button>
            )}
            <Button
              type="button"
              size="sm"
              variant="secondary"
              disabled={undrainMutation.isPending}
              onClick={() => undrainMutation.mutate()}
            >
              {undrainMutation.isPending ? (
                <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
              ) : (
                <Undo2 className="mr-1.5 h-3.5 w-3.5" />
              )}
              Undrain
            </Button>
          </div>
        )}
      </div>
    </Alert>
  )
}
