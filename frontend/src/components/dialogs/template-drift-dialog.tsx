'use client'

import Link from 'next/link'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  GitCompareArrows,
  Layers,
  Loader2,
  RefreshCw,
  Rocket,
  Server,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, getApiErrorMessage } from '@/lib/api'
import { isNotFoundError } from '@/components/forbidden-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type {
  RolloutStaleResponse,
  TemplateDriftGroup,
  TemplateDriftResponse,
} from '@/types/api-responses'

interface TemplateDriftDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  templateId: string
  templateName: string
}

const UP_TO_DATE_BADGE_CLASS =
  'border-emerald-600/40 bg-emerald-500/10 text-emerald-700 dark:border-emerald-400/40 dark:text-emerald-400'

const STALE_BADGE_CLASS =
  'border-amber-600/40 bg-amber-500/15 text-amber-800 dark:border-amber-400/40 dark:text-amber-300'

const ROLLING_BADGE_CLASS =
  'border-sky-600/40 bg-sky-500/10 text-sky-700 dark:border-sky-400/40 dark:text-sky-300'

function formatRev(revision: number | null | undefined): string {
  return revision != null ? `rev ${revision}` : '—'
}

function GroupDriftBadge({ group }: { group: TemplateDriftGroup }) {
  if (group.rolloutActive) {
    return (
      <Badge variant="outline" className={`text-xs ${ROLLING_BADGE_CLASS}`}>
        Rolling out
      </Badge>
    )
  }
  if (group.isStale) {
    return (
      <Badge variant="outline" className={`text-xs ${STALE_BADGE_CLASS}`}>
        Stale
      </Badge>
    )
  }
  return (
    <Badge variant="outline" className={`text-xs ${UP_TO_DATE_BADGE_CLASS}`}>
      Up to date
    </Badge>
  )
}

export function TemplateDriftDialog({
  open,
  onOpenChange,
  templateId,
  templateName,
}: TemplateDriftDialogProps) {
  const queryClient = useQueryClient()

  const {
    data: drift,
    isLoading,
    isError,
    error,
    refetch,
    isFetching,
  } = useQuery<TemplateDriftResponse | null>({
    queryKey: ['template-drift', templateId],
    enabled: open && Boolean(templateId),
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get<ApiResponse<TemplateDriftResponse>>(
          `/api/templates/${encodeURIComponent(templateId)}/drift`,
        )
        return response.data?.data ?? null
      } catch (err: unknown) {
        if (isNotFoundError(err)) {
          return null
        }
        throw err
      }
    },
  })

  const rolloutMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post<ApiResponse<RolloutStaleResponse>>(
        `/api/templates/${encodeURIComponent(templateId)}/rollout-stale`,
        { mode: 'gradual' },
      )
      return response.data?.data
    },
    onSuccess: (result) => {
      const triggeredCount = result?.triggeredGroups?.length ?? 0
      const skippedCount = result?.skippedGroups?.length ?? 0
      if (triggeredCount > 0) {
        toast.success(
          `Started gradual rollout for ${triggeredCount} stale group${triggeredCount === 1 ? '' : 's'}`,
          skippedCount > 0
            ? { description: `${skippedCount} group${skippedCount === 1 ? '' : 's'} skipped (already rolling out).` }
            : undefined,
        )
      } else if (skippedCount > 0) {
        toast.info('All stale groups already have an active rollout in progress')
      } else {
        toast.info('All groups are already up to date')
      }
      void queryClient.invalidateQueries({ queryKey: ['template-drift', templateId] })
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, 'Failed to start stale group rollout'))
    },
  })

  const actionableStaleGroups = (drift?.groups ?? []).filter(
    (g) => g.isStale && !g.rolloutActive,
  ).length

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-2xl">
        <DialogHeader className="shrink-0">
          <DialogTitle className="flex items-center gap-2">
            <GitCompareArrows className="h-4 w-4 text-primary" />
            Template Drift — {drift?.templateName || templateName}
          </DialogTitle>
          <DialogDescription>
            Compare deployed group and server revisions against the latest template revision.
          </DialogDescription>
        </DialogHeader>

        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto py-2 pr-1">
          {isLoading ? (
            <div className="flex items-center justify-center py-10 text-sm text-muted-foreground">
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              Checking fleet template drift…
            </div>
          ) : isError ? (
            <div className="flex flex-col items-center justify-center gap-2 rounded-md border border-destructive/30 bg-destructive/5 py-8 px-4 text-center">
              <AlertCircle className="h-6 w-6 text-destructive" />
              <p className="text-sm font-medium">Failed to check template drift</p>
              <p className="text-xs text-muted-foreground">
                {getApiErrorMessage(error, 'Unable to load drift status.')}
              </p>
              <Button variant="outline" size="sm" onClick={() => refetch()}>
                Retry
              </Button>
            </div>
          ) : !drift ? (
            <div className="flex flex-col items-center justify-center gap-2 rounded-md border py-8 px-4 text-center text-muted-foreground">
              <GitCompareArrows className="h-6 w-6" />
              <p className="text-sm font-medium text-foreground">No drift data available</p>
              <p className="text-xs">
                Drift tracking is not available for this template yet.
              </p>
            </div>
          ) : (
            <>
              {/* Summary Strip */}
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <div className="rounded-md border bg-muted/20 px-3 py-2">
                  <p className="text-[11px] text-muted-foreground">Latest Rev</p>
                  <p className="text-sm font-semibold tabular-nums">
                    {formatRev(drift.latestRevision)}
                  </p>
                </div>
                <div className="rounded-md border bg-muted/20 px-3 py-2">
                  <p className="text-[11px] text-muted-foreground">Total Groups</p>
                  <p className="text-sm font-semibold tabular-nums">{drift.totalGroups}</p>
                </div>
                <div className="rounded-md border bg-muted/20 px-3 py-2">
                  <p className="text-[11px] text-muted-foreground">Stale Groups</p>
                  <p className="text-sm font-semibold tabular-nums">
                    {drift.staleGroups > 0 ? (
                      <span className="text-amber-700 dark:text-amber-300">{drift.staleGroups}</span>
                    ) : (
                      <span className="text-emerald-700 dark:text-emerald-400">0</span>
                    )}
                  </p>
                </div>
                <div className="rounded-md border bg-muted/20 px-3 py-2">
                  <p className="text-[11px] text-muted-foreground">Stale Servers</p>
                  <p className="text-sm font-semibold tabular-nums">
                    {drift.staleServers > 0 ? (
                      <span className="text-amber-700 dark:text-amber-300">{drift.staleServers}</span>
                    ) : (
                      <span className="text-emerald-700 dark:text-emerald-400">0</span>
                    )}
                  </p>
                </div>
              </div>

              {drift.groups.length === 0 ? (
                <div className="flex flex-col items-center justify-center gap-2 rounded-md border py-8 px-4 text-center text-muted-foreground">
                  <CheckCircle2 className="h-6 w-6 text-emerald-600 dark:text-emerald-400" />
                  <p className="text-sm font-medium text-foreground">No groups use this template</p>
                  <p className="text-xs">
                    Assign this template to a server group to track revision drift.
                  </p>
                </div>
              ) : (
                <div className="space-y-3">
                  {drift.groups.map((group) => (
                    <div
                      key={group.groupId}
                      className="rounded-md border border-border/70 bg-card overflow-hidden"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2 bg-muted/30 px-3 py-2.5 border-b border-border/60">
                        <div className="flex items-center gap-2 min-w-0">
                          <Layers className="h-4 w-4 text-muted-foreground shrink-0" />
                          <span className="text-sm font-medium truncate">{group.groupName}</span>
                          <GroupDriftBadge group={group} />
                        </div>
                        <div className="flex items-center gap-3 text-xs text-muted-foreground tabular-nums">
                          <span>
                            Current:{' '}
                            <strong className="text-foreground">
                              {formatRev(group.currentRevision)}
                            </strong>
                          </span>
                          <span>
                            Latest:{' '}
                            <strong className="text-foreground">
                              {formatRev(group.latestRevision)}
                            </strong>
                          </span>
                        </div>
                      </div>

                      {group.servers.length === 0 ? (
                        <p className="px-3 py-2 text-xs text-muted-foreground">
                          No servers currently provisioned in this group.
                        </p>
                      ) : (
                        <div className="divide-y divide-border/50">
                          {group.servers.map((server) => (
                            <div
                              key={server.serverId}
                              className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                            >
                              <div className="flex items-center gap-2 min-w-0">
                                <Server className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                                <Link
                                  href={`/servers/${server.serverId}`}
                                  onClick={() => onOpenChange(false)}
                                  className="font-medium text-primary hover:underline truncate"
                                >
                                  {server.serverName}
                                </Link>
                                {server.status && (
                                  <span className="text-muted-foreground capitalize">
                                    ({server.status})
                                  </span>
                                )}
                              </div>
                              <div className="flex items-center gap-2 tabular-nums">
                                <span className="text-muted-foreground">
                                  {formatRev(server.revision)} / {formatRev(group.latestRevision)}
                                </span>
                                {server.isStale ? (
                                  <Badge variant="outline" className={`text-[11px] ${STALE_BADGE_CLASS}`}>
                                    <AlertTriangle className="h-3 w-3 mr-1" />
                                    Stale
                                  </Badge>
                                ) : (
                                  <Badge variant="outline" className={`text-[11px] ${UP_TO_DATE_BADGE_CLASS}`}>
                                    <CheckCircle2 className="h-3 w-3 mr-1" />
                                    Up to date
                                  </Badge>
                                )}
                              </div>
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
        </div>

        <DialogFooter className="shrink-0 flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
          <div className="flex w-full flex-col-reverse gap-2 sm:w-auto sm:flex-row sm:flex-wrap sm:items-center">
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="w-full sm:w-auto"
              onClick={() => refetch()}
              disabled={isLoading || isFetching}
            >
              <RefreshCw className={`h-3.5 w-3.5 mr-1.5 ${isFetching ? 'animate-spin' : ''}`} />
              Refresh
            </Button>
            {drift && drift.staleGroups > 0 && (
              <Button
                type="button"
                size="sm"
                className="w-full sm:w-auto"
                disabled={rolloutMutation.isPending || actionableStaleGroups === 0}
                onClick={() => rolloutMutation.mutate()}
              >
                {rolloutMutation.isPending ? (
                  <>
                    <Loader2 className="h-3.5 w-3.5 mr-1.5 animate-spin" />
                    Rolling out…
                  </>
                ) : (
                  <>
                    <Rocket className="h-3.5 w-3.5 mr-1.5" />
                    Rollout All Stale Groups (Gradual)
                  </>
                )}
              </Button>
            )}
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="w-full sm:w-auto"
            onClick={() => onOpenChange(false)}
          >
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
