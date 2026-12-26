'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowUpCircle,
  CheckCircle2,
  DownloadCloud,
  Loader2,
  RefreshCw,
  Server,
  ShieldAlert,
  Sparkles,
} from 'lucide-react'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Skeleton } from '@/components/ui/skeleton'
import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { api, getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
import type {
  NodeUpdateStatus,
  SystemUpdateStatus,
  TriggerUpdateResponse,
  UpdateChannel,
} from '@/types/api-responses'

interface UpdatesTabProps {
  enabled: boolean
  canTriggerUpdate?: boolean
}

function formatVersion(version?: string | null): string {
  if (!version) return 'Unknown'
  return version.startsWith('v') ? version : `v${version}`
}

function getNodeStatusBadgeClass(status: string): string {
  const normalized = status.toLowerCase()
  if (normalized === 'online' || normalized === 'connected') {
    return 'border-emerald-500/35 bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
  }
  if (normalized === 'maintenance' || normalized === 'draining') {
    return 'border-amber-500/40 bg-amber-500/15 text-amber-800 dark:text-amber-300'
  }
  return 'border-border bg-muted text-muted-foreground'
}

export function UpdatesTab({ enabled, canTriggerUpdate = true }: UpdatesTabProps) {
  const queryClient = useQueryClient()
  const [channel, setChannel] = useState<UpdateChannel>('stable')
  const [panelDialogOpen, setPanelDialogOpen] = useState(false)
  const [panelDryRun, setPanelDryRun] = useState<TriggerUpdateResponse | null>(null)
  const [nodeDialogTarget, setNodeDialogTarget] = useState<NodeUpdateStatus | null>(null)
  const [nodeChannel, setNodeChannel] = useState<UpdateChannel>('stable')
  const [drainFirst, setDrainFirst] = useState(true)
  const [nodeDryRun, setNodeDryRun] = useState<TriggerUpdateResponse | null>(null)

  const statusQuery = useQuery({
    queryKey: ['system', 'update-status', channel],
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get(`/api/system/update-status?channel=${encodeURIComponent(channel)}`)
        return (response.data?.data ?? null) as SystemUpdateStatus | null
      } catch (error: unknown) {
        const status = (error as { response?: { status?: number } })?.response?.status
        if (status === 404) return null
        throw error
      }
    },
  })

  const panelUpdateMutation = useMutation({
    mutationFn: async ({ dryRun }: { dryRun: boolean }) => {
      const response = await api.post('/api/system/update', {
        channel,
        dryRun,
      })
      return { dryRun, data: (response.data?.data ?? {}) as TriggerUpdateResponse }
    },
    onSuccess: ({ dryRun, data }) => {
      if (dryRun) {
        setPanelDryRun(data)
        toast.info(data.message || 'Dry-run pre-flight check completed')
        return
      }
      toast.success(data.message || 'Panel upgrade triggered')
      setPanelDialogOpen(false)
      setPanelDryRun(null)
      void queryClient.invalidateQueries({ queryKey: ['system', 'update-status'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to run panel update'))
    },
  })

  const nodeUpdateMutation = useMutation({
    mutationFn: async ({
      nodeId,
      dryRun,
    }: {
      nodeId: string
      dryRun: boolean
    }) => {
      const response = await api.post(`/api/nodes/${encodeURIComponent(nodeId)}/update`, {
        channel: nodeChannel,
        drainFirst,
        dryRun,
      })
      return { dryRun, data: (response.data?.data ?? {}) as TriggerUpdateResponse }
    },
    onSuccess: ({ dryRun, data }) => {
      if (dryRun) {
        setNodeDryRun(data)
        toast.info(data.message || 'Daemon dry-run check completed')
        return
      }
      toast.success(data.message || 'Daemon update triggered')
      setNodeDialogTarget(null)
      setNodeDryRun(null)
      void queryClient.invalidateQueries({ queryKey: ['system', 'update-status'] })
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to trigger daemon update'))
    },
  })

  if (!enabled) {
    return null
  }

  if (statusQuery.isLoading) {
    return (
      <div className="space-y-3">
        <h2 className="sr-only">Fleet Updates</h2>
        <PanelShell>
          <PanelToolbar>
            <Skeleton className="h-4 w-36" />
            <Skeleton className="h-8 w-36" />
          </PanelToolbar>
          <PanelBody className="space-y-2">
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-24 w-full" />
          </PanelBody>
        </PanelShell>
      </div>
    )
  }

  const status = statusQuery.data
  const nodes = status?.nodes ?? []

  const openPanelUpdateDialog = () => {
    setPanelDryRun(null)
    setPanelDialogOpen(true)
  }

  const openNodeUpdateDialog = (node: NodeUpdateStatus) => {
    setNodeDialogTarget(node)
    setNodeChannel(channel)
    setDrainFirst(true)
    setNodeDryRun(null)
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Fleet Updates</h2>

      <PanelShell>
        <PanelToolbar className="flex-wrap gap-2">
          <div className="flex items-center gap-2">
            <DownloadCloud className="h-4 w-4 text-muted-foreground" />
            <p className="text-sm font-medium">Panel &amp; Release Channel</p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="w-36">
              <Select value={channel} onValueChange={(v) => setChannel(v as UpdateChannel)}>
                <SelectTrigger aria-label="Release channel" className="h-8 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="stable">Stable</SelectItem>
                  <SelectItem value="rc">Release Candidate</SelectItem>
                  <SelectItem value="nightly">Nightly</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={statusQuery.isFetching}
              onClick={() => void statusQuery.refetch()}
            >
              <RefreshCw
                className={cn('mr-1.5 h-3.5 w-3.5', statusQuery.isFetching && 'animate-spin')}
              />
              Check Now
            </Button>
          </div>
        </PanelToolbar>

        <PanelBody className="space-y-3">
          {statusQuery.isError ? (
            <PanelEmpty
              icon={DownloadCloud}
              title="Update status unavailable"
              description="Unable to query release metadata from the panel."
              action={
                <Button variant="outline" size="sm" onClick={() => void statusQuery.refetch()}>
                  Retry
                </Button>
              }
            />
          ) : !status ? (
            <PanelEmpty
              icon={DownloadCloud}
              title="No update status reported"
              description="This panel build does not expose fleet update metadata yet."
            />
          ) : (
            <>
              <div className="flex flex-col gap-3 rounded-lg border bg-muted/20 p-4 sm:flex-row sm:items-center sm:justify-between">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-semibold">Aelion Panel</span>
                    <Badge variant="outline" className="font-mono text-xs">
                      {formatVersion(status.currentVersion)}
                    </Badge>
                    {status.updateAvailable ? (
                      <Badge
                        variant="outline"
                        className="border-amber-500/40 bg-amber-500/15 text-xs text-amber-800 dark:text-amber-300"
                      >
                        <Sparkles className="mr-1 h-3 w-3" />
                        Update available: {formatVersion(status.latestVersion)}
                      </Badge>
                    ) : (
                      <Badge
                        variant="outline"
                        className="border-emerald-500/35 bg-emerald-500/15 text-xs text-emerald-800 dark:text-emerald-300"
                      >
                        <CheckCircle2 className="mr-1 h-3 w-3" />
                        Up to date
                      </Badge>
                    )}
                  </div>
                  <p className="text-xs text-muted-foreground">
                    Channel: <span className="font-medium capitalize">{status.channel || channel}</span>
                    {status.latestVersion ? ` · Latest: ${formatVersion(status.latestVersion)}` : ''}
                  </p>
                  {status.error && (
                    <p className="text-xs text-amber-700 dark:text-amber-300">{status.error}</p>
                  )}
                </div>

                {canTriggerUpdate && (
                  <Button
                    type="button"
                    size="sm"
                    variant={status.updateAvailable ? 'default' : 'outline'}
                    onClick={openPanelUpdateDialog}
                  >
                    <ArrowUpCircle className="mr-1.5 h-4 w-4" />
                    Update Panel
                  </Button>
                )}
              </div>
            </>
          )}
        </PanelBody>
      </PanelShell>

      <PanelShell>
        <PanelToolbar>
          <div className="flex items-center gap-2">
            <Server className="h-4 w-4 text-muted-foreground" />
            <p className="text-sm font-medium">Daemon Fleet Version Matrix</p>
            {nodes.length > 0 && (
              <Badge variant="secondary" className="text-xs font-normal">
                {nodes.length}
              </Badge>
            )}
          </div>
        </PanelToolbar>
        <PanelBody className="p-0">
          {nodes.length === 0 ? (
            <PanelEmpty
              icon={Server}
              title="No daemon version data available"
              description="Connected daemons will appear here with their current and target versions."
              className="py-6"
            />
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Node</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Current</TableHead>
                    <TableHead className="hidden sm:table-cell">Latest</TableHead>
                    <TableHead>State</TableHead>
                    <TableHead className="text-right">Action</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {nodes.map((node) => {
                    const isOnline =
                      node.status.toLowerCase() === 'online' ||
                      node.status.toLowerCase() === 'connected'
                    return (
                      <TableRow key={node.nodeId}>
                        <TableCell className="align-middle font-medium">
                          {node.nodeName || node.nodeId}
                        </TableCell>
                        <TableCell className="align-middle">
                          <Badge
                            variant="outline"
                            className={cn('text-xs capitalize', getNodeStatusBadgeClass(node.status))}
                          >
                            {node.status}
                          </Badge>
                        </TableCell>
                        <TableCell className="align-middle font-mono text-xs">
                          {formatVersion(node.currentVersion)}
                        </TableCell>
                        <TableCell className="hidden align-middle font-mono text-xs text-muted-foreground sm:table-cell">
                          {formatVersion(node.latestVersion)}
                        </TableCell>
                        <TableCell className="align-middle">
                          {node.updateAvailable ? (
                            <Badge
                              variant="outline"
                              className="border-amber-500/40 bg-amber-500/15 text-xs text-amber-800 dark:text-amber-300"
                            >
                              Update available
                            </Badge>
                          ) : (
                            <Badge
                              variant="outline"
                              className="border-emerald-500/35 bg-emerald-500/15 text-xs text-emerald-800 dark:text-emerald-300"
                            >
                              Up to date
                            </Badge>
                          )}
                        </TableCell>
                        <TableCell className="align-middle text-right">
                          {canTriggerUpdate && (
                            <Button
                              type="button"
                              size="sm"
                              variant={node.updateAvailable ? 'default' : 'outline'}
                              disabled={!isOnline}
                              onClick={() => openNodeUpdateDialog(node)}
                            >
                              Update Daemon
                            </Button>
                          )}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </div>
          )}
        </PanelBody>
      </PanelShell>

      {/* Panel Update Confirmation Dialog with Dry-Run Preview */}
      <Dialog open={panelDialogOpen} onOpenChange={setPanelDialogOpen}>
        <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[500px]">
          <DialogHeader className="shrink-0">
            <DialogTitle>Update Aelion Panel</DialogTitle>
            <DialogDescription>
              Run a pre-flight dry-run verification or apply the signed panel binary upgrade on the{' '}
              <span className="font-medium">{channel}</span> channel.
            </DialogDescription>
          </DialogHeader>

          <div className="flex-1 space-y-3 overflow-y-auto py-2">
            <div className="rounded-md border bg-muted/20 p-3 text-xs space-y-1">
              <p>
                <span className="text-muted-foreground">Current version:</span>{' '}
                <span className="font-mono font-medium">
                  {formatVersion(status?.currentVersion)}
                </span>
              </p>
              <p>
                <span className="text-muted-foreground">Target channel:</span>{' '}
                <span className="font-medium capitalize">{channel}</span>
              </p>
              {status?.latestVersion && (
                <p>
                  <span className="text-muted-foreground">Latest available:</span>{' '}
                  <span className="font-mono font-medium">
                    {formatVersion(status.latestVersion)}
                  </span>
                </p>
              )}
            </div>

            {panelDryRun && (
              <Alert className="border-primary/35 bg-primary/10">
                <AlertDescription className="space-y-1 text-xs">
                  <p className="font-medium text-foreground">Dry-Run Preview</p>
                  <p className="text-muted-foreground">
                    {panelDryRun.message ||
                      `Verified ${formatVersion(panelDryRun.targetVersion || panelDryRun.latestVersion)} on channel ${panelDryRun.channel || channel}.`}
                  </p>
                </AlertDescription>
              </Alert>
            )}

            <Alert>
              <ShieldAlert className="h-4 w-4" />
              <AlertDescription className="text-xs">
                Applying the update restarts the panel service briefly after verifying the Ed25519
                signature and SHA256 checksum.
              </AlertDescription>
            </Alert>
          </div>

          <DialogFooter className="shrink-0 flex-wrap gap-2 border-t pt-3">
            <Button type="button" variant="outline" onClick={() => setPanelDialogOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={panelUpdateMutation.isPending}
              onClick={() => panelUpdateMutation.mutate({ dryRun: true })}
            >
              {panelUpdateMutation.isPending && panelUpdateMutation.variables?.dryRun ? (
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
              ) : null}
              Dry-Run Preview
            </Button>
            <Button
              type="button"
              disabled={panelUpdateMutation.isPending}
              onClick={() => panelUpdateMutation.mutate({ dryRun: false })}
            >
              {panelUpdateMutation.isPending && !panelUpdateMutation.variables?.dryRun ? (
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
              ) : null}
              Confirm Update
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Daemon Update Dialog with drainFirst Toggle */}
      <Dialog
        open={Boolean(nodeDialogTarget)}
        onOpenChange={(open) => {
          if (!open) setNodeDialogTarget(null)
        }}
      >
        <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[500px]">
          <DialogHeader className="shrink-0">
            <DialogTitle>Update Daemon: {nodeDialogTarget?.nodeName}</DialogTitle>
            <DialogDescription>
              Trigger a remote signed binary upgrade on this node.
            </DialogDescription>
          </DialogHeader>

          <div className="flex-1 space-y-4 overflow-y-auto py-2">
            <div className="grid gap-1.5">
              <Label htmlFor="daemon-update-channel">Release Channel</Label>
              <Select
                value={nodeChannel}
                onValueChange={(value) => setNodeChannel(value as UpdateChannel)}
              >
                <SelectTrigger id="daemon-update-channel" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="stable">Stable</SelectItem>
                  <SelectItem value="rc">Release Candidate</SelectItem>
                  <SelectItem value="nightly">Nightly</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
              <div>
                <Label htmlFor="daemon-update-drain-first" className="cursor-pointer text-sm">
                  Drain node before updating
                </Label>
                <p className="text-xs text-muted-foreground">
                  Evacuates group-managed servers before restarting the daemon and automatically
                  undrains after reconnect.
                </p>
              </div>
              <Switch
                id="daemon-update-drain-first"
                checked={drainFirst}
                onCheckedChange={setDrainFirst}
              />
            </div>

            {nodeDryRun && (
              <Alert className="border-primary/35 bg-primary/10">
                <AlertDescription className="space-y-1 text-xs">
                  <p className="font-medium text-foreground">Daemon Dry-Run Preview</p>
                  <p className="text-muted-foreground">
                    {nodeDryRun.message ||
                      `Target ${formatVersion(nodeDryRun.targetVersion || nodeDryRun.latestVersion)} verified.`}
                  </p>
                </AlertDescription>
              </Alert>
            )}
          </div>

          <DialogFooter className="shrink-0 flex-wrap gap-2 border-t pt-3">
            <Button type="button" variant="outline" onClick={() => setNodeDialogTarget(null)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={!nodeDialogTarget || nodeUpdateMutation.isPending}
              onClick={() => {
                if (!nodeDialogTarget) return
                nodeUpdateMutation.mutate({ nodeId: nodeDialogTarget.nodeId, dryRun: true })
              }}
            >
              Dry-Run Check
            </Button>
            <Button
              type="button"
              disabled={!nodeDialogTarget || nodeUpdateMutation.isPending}
              onClick={() => {
                if (!nodeDialogTarget) return
                nodeUpdateMutation.mutate({ nodeId: nodeDialogTarget.nodeId, dryRun: false })
              }}
            >
              {nodeUpdateMutation.isPending && !nodeUpdateMutation.variables?.dryRun ? (
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
              ) : null}
              Start Daemon Update
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
