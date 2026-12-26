'use client'

import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { PanelShell, PanelToolbar, PanelBody, MetricStrip } from '@/components/shell'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Separator } from '@/components/ui/separator'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Network,
  Key,
  ShieldCheck,
  Clock,
  AlertTriangle,
  Wifi,
  WifiOff,
  Trash2,
  Loader2,
} from 'lucide-react'
import { useNodeSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import { api } from '@/lib/api'
import { usePermission } from '@/hooks/use-permission'
import { toast } from 'sonner'
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog'

interface NodesTabProps {
  enabled: boolean
}

interface OrphanCleanupResult {
  nodeId: string
  success: boolean
  found: string[]
  removed: string[]
  failed: Array<{ serverId: string; error: string }>
  error?: string
}

interface OrphanCleanupResponse {
  dryRun: boolean
  nodeId: string | null
  summary: {
    nodesProcessed: number
    totalFound: number
    totalRemoved: number
    totalFailed: number
  }
  results: OrphanCleanupResult[]
}

export function NodesTab({ enabled }: NodesTabProps) {
  const { checkPermission } = usePermission()
  const canCleanupOrphans = checkPermission('servers.delete')
  const { data, isLoading, isError, refetch, isFetching } = useNodeSettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const nodeSettings = settings.nodes
  const [cleanupScope, setCleanupScope] = useState<string>('all')
  const [isCleanupLoading, setIsCleanupLoading] = useState(false)
  const [cleanupResult, setCleanupResult] = useState<OrphanCleanupResponse | null>(null)
  const [orphanConfirmOpen, setOrphanConfirmOpen] = useState(false)

  const { data: connectionInfo } = useQuery({
    queryKey: ['node-connections'],
    queryFn: async () => {
      const response = await api.get('/api/nodes/connections/status')
      return response.data.data as {
        connectedNodeIds: string[]
        connections: Array<{ nodeId: string; lastHeartbeat: Date }>
        totalConnected: number
      }
    },
    enabled,
    refetchInterval: 10000, // Refresh every 10 seconds
  })

  const { data: allNodes } = useQuery({
    queryKey: ['all-nodes'],
    queryFn: async () => {
      const response = await api.get('/api/nodes')
      return response.data.data as Array<{
        id: string
        name: string
        isRegistered: boolean
        isLocked: boolean
        isConnected: boolean
      }>
    },
    enabled,
  })

  useEffect(() => {
    if (data) {
      setOriginalSettings('nodes', data)
    }
  }, [data, setOriginalSettings])

  if (isLoading) {
    return (
      <div className="space-y-3">
        <h2 className="sr-only">Node Authentication</h2>
        <Skeleton className="h-16 w-full" />
        {[1, 2, 3].map((i) => (
          <PanelShell key={i}>
            <PanelToolbar>
              <Skeleton className="h-4 w-40" />
            </PanelToolbar>
            <PanelBody className="space-y-3">
              <div className="grid gap-3 md:grid-cols-2">
                <div className="space-y-2"><Skeleton className="h-3.5 w-36" /><Skeleton className="h-9 w-full" /></div>
                <div className="space-y-2"><Skeleton className="h-3.5 w-32" /><Skeleton className="h-9 w-full" /></div>
              </div>
            </PanelBody>
          </PanelShell>
        ))}
      </div>
    )
  }

  const handleChange = (field: string, value: string | number) => {
    updateSettings('nodes', { [field]: value })
  }

  const registeredCount = allNodes?.filter(n => n.isRegistered).length || 0
  const lockedCount = allNodes?.filter(n => n.isLocked).length || 0
  const totalNodes = allNodes?.length || 0
  const connectedNodes = allNodes?.filter((node) => connectionInfo?.connectedNodeIds?.includes(node.id)) || []

  const executeOrphanCleanup = async (dryRun: boolean) => {
    try {
      setIsCleanupLoading(true)
      const payload: { dryRun: boolean; nodeId?: string } = { dryRun }
      if (cleanupScope !== 'all') {
        payload.nodeId = cleanupScope
      }

      const response = await api.post('/api/servers/orphans/cleanup', payload)
      const result = response.data?.data as OrphanCleanupResponse
      setCleanupResult(result)

      if (dryRun) {
        toast.success(`Preview complete: found ${result.summary.totalFound} orphan directories`)
      } else {
        toast.success(`Cleanup complete: removed ${result.summary.totalRemoved} orphan directories`)
      }
    } catch (error: unknown) {
      const message =
        typeof error === 'object' &&
        error !== null &&
        'response' in error &&
        typeof (error as { response?: { data?: { error?: { message?: string } } } }).response?.data?.error?.message === 'string'
          ? (error as { response: { data: { error: { message: string } } } }).response.data.error.message
          : error instanceof Error
            ? error.message
            : 'Unknown error'

      toast.error('Failed to run orphan cleanup: ' + message)
    } finally {
      setIsCleanupLoading(false)
    }
  }

  const runOrphanCleanup = async (dryRun: boolean) => {
    if (!canCleanupOrphans) {
      toast.error('You do not have permission to cleanup orphan server data')
      return
    }

    if (!dryRun) {
      setOrphanConfirmOpen(true)
      return
    }

    await executeOrphanCleanup(true)
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Node Authentication</h2>

      {isError && (
        <BackendOfflineNotice onRetry={() => refetch()} isRetrying={isFetching} />
      )}

      <MetricStrip
        items={[
          { key: 'total', label: 'Total Nodes', value: totalNodes, icon: Network, tone: 'default' },
          { key: 'connected', label: 'Connected', value: connectionInfo?.totalConnected || 0, icon: Wifi, tone: 'success' },
          { key: 'registered', label: 'Registered', value: registeredCount, icon: ShieldCheck, tone: 'primary' },
          {
            key: 'locked',
            label: 'Locked Out',
            value: lockedCount,
            icon: AlertTriangle,
            tone: 'destructive',
            hidden: lockedCount === 0,
          },
        ]}
      />

      {lockedCount > 0 && (
        <Alert variant="destructive">
          <AlertTriangle className="h-4 w-4" />
          <AlertDescription>
            {lockedCount} node{lockedCount > 1 ? 's are' : ' is'} currently locked out due to authentication failures.
            You can unlock nodes from the Nodes page.
          </AlertDescription>
        </Alert>
      )}

      {connectionInfo && connectionInfo.totalConnected < totalNodes && totalNodes > 0 && (
        <Alert>
          <WifiOff className="h-4 w-4" />
          <AlertDescription>
            {totalNodes - connectionInfo.totalConnected} of {totalNodes} nodes are not currently connected.
            Ensure daemons are running and can reach the backend.
          </AlertDescription>
        </Alert>
      )}

      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Key className="h-4 w-4" />
            Registration Settings
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="registrationTokenExpiry">Registration Token Expiry (seconds)</Label>
              <Input
                id="registrationTokenExpiry"
                type="number"
                min={60}
                max={86400}
                value={nodeSettings.registrationTokenExpiry ?? 3600}
                onChange={(e) => handleChange('registrationTokenExpiry', Number.parseInt(e.target.value) || 3600)}
                placeholder="3600"
              />
              <p className="text-xs text-muted-foreground">
                How long registration tokens remain valid (default: 1 hour)
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="keyRotationDays">Key Rotation Period (days)</Label>
              <Input
                id="keyRotationDays"
                type="number"
                min={7}
                max={365}
                value={nodeSettings.keyRotationDays ?? 90}
                onChange={(e) => handleChange('keyRotationDays', Number.parseInt(e.target.value) || 90)}
                placeholder="90"
              />
              <p className="text-xs text-muted-foreground">
                Days until key rotation is recommended (default: 90 days)
              </p>
            </div>
          </div>
        </PanelBody>
      </PanelShell>

      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <ShieldCheck className="h-4 w-4" />
            Authentication Security
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="maxAuthFailures">Max Authentication Failures</Label>
              <Input
                id="maxAuthFailures"
                type="number"
                min={1}
                max={20}
                value={nodeSettings.maxAuthFailures ?? 5}
                onChange={(e) => handleChange('maxAuthFailures', Number.parseInt(e.target.value) || 5)}
                placeholder="5"
              />
              <p className="text-xs text-muted-foreground">
                Number of failed attempts before node is locked out
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="lockoutDuration">Lockout Duration (seconds)</Label>
              <Input
                id="lockoutDuration"
                type="number"
                min={60}
                max={86400}
                value={nodeSettings.lockoutDuration ?? 900}
                onChange={(e) => handleChange('lockoutDuration', Number.parseInt(e.target.value) || 900)}
                placeholder="900"
              />
              <p className="text-xs text-muted-foreground">
                How long nodes are locked after max failures (default: 15 minutes)
              </p>
            </div>
          </div>

          <Separator />

          <div className="rounded-lg border p-3 bg-muted/30">
            <h4 className="text-sm font-medium mb-1.5">RSA Authentication Flow</h4>
            <ol className="text-xs text-muted-foreground space-y-0.5 list-decimal list-inside">
              <li>Daemon generates 4096-bit RSA key pair locally</li>
              <li>Admin creates registration token in panel</li>
              <li>Daemon exchanges public key for backend&apos;s public key</li>
              <li>All future connections use challenge-response RSA signing</li>
              <li>Keys auto-rotate after configured period</li>
            </ol>
          </div>
        </PanelBody>
      </PanelShell>

      {connectionInfo && (connectionInfo.connections?.length ?? 0) > 0 && (
        <PanelShell>
          <PanelToolbar>
            <p className="flex items-center gap-2 text-sm font-medium">
              <Wifi className="h-4 w-4 text-success" />
              Active Connections
            </p>
          </PanelToolbar>
          <PanelBody>
            <div className="space-y-1.5">
              {connectionInfo.connections.map((conn) => {
                const node = allNodes?.find(n => n.id === conn.nodeId)
                return (
                  <div key={conn.nodeId} className="flex items-center justify-between py-2 px-2 rounded-lg bg-muted/50">
                    <div className="flex items-center gap-2.5">
                      <div className="h-2 w-2 rounded-full bg-success animate-pulse" />
                      <div>
                        <p className="text-sm font-medium">{node?.name || 'Unknown Node'}</p>
                        <p className="text-xs text-muted-foreground font-mono">{conn.nodeId}</p>
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <Clock className="h-3 w-3 text-muted-foreground" />
                      <span className="text-xs text-muted-foreground">
                        Last heartbeat: {new Date(conn.lastHeartbeat).toLocaleTimeString()}
                      </span>
                    </div>
                  </div>
                )
              })}
            </div>
          </PanelBody>
        </PanelShell>
      )}

      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Trash2 className="h-4 w-4" />
            Orphan Server Cleanup
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          {!canCleanupOrphans && (
            <Alert>
              <AlertTriangle className="h-4 w-4" />
              <AlertDescription>
                You need `servers.delete` permission to run orphan cleanup.
              </AlertDescription>
            </Alert>
          )}

          <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto_auto] md:items-end">
            <div className="space-y-2">
              <Label htmlFor="orphan-cleanup-scope">Cleanup Scope</Label>
              <Select value={cleanupScope} onValueChange={setCleanupScope}>
                <SelectTrigger id="orphan-cleanup-scope" className="w-full">
                  <SelectValue placeholder="Select cleanup scope" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All connected nodes</SelectItem>
                  {connectedNodes.map((node) => (
                    <SelectItem key={node.id} value={node.id}>
                      {node.name} ({node.id})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <Button
              type="button"
              variant="outline"
              onClick={() => void runOrphanCleanup(true)}
              disabled={isCleanupLoading || !enabled || !canCleanupOrphans}
            >
              {isCleanupLoading ? <Loader2 className="h-4 w-4 mr-2 animate-spin" /> : null}
              Preview (Dry Run)
            </Button>

            <Button
              type="button"
              variant="destructive"
              onClick={() => void runOrphanCleanup(false)}
              disabled={isCleanupLoading || !enabled || !canCleanupOrphans}
            >
              {isCleanupLoading ? <Loader2 className="h-4 w-4 mr-2 animate-spin" /> : null}
              Run Cleanup
            </Button>
          </div>

          {cleanupResult && (
            <div className="space-y-3 rounded-lg border p-3">
              <div className="flex flex-wrap items-center gap-2 text-sm">
                <Badge variant="outline">Nodes: {cleanupResult.summary.nodesProcessed}</Badge>
                <Badge variant="secondary">Found: {cleanupResult.summary.totalFound}</Badge>
                <Badge className="bg-success text-success-foreground hover:bg-success/90">Removed: {cleanupResult.summary.totalRemoved}</Badge>
                <Badge variant={cleanupResult.summary.totalFailed > 0 ? 'destructive' : 'outline'}>
                  Failed: {cleanupResult.summary.totalFailed}
                </Badge>
                <Badge variant="outline">Mode: {cleanupResult.dryRun ? 'Preview' : 'Execute'}</Badge>
              </div>

              <div className="space-y-2">
                {cleanupResult.results.map((result) => (
                  <div key={result.nodeId} className="rounded-md border p-2 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium">Node:</span>
                      <span className="font-mono text-xs">{result.nodeId}</span>
                      <Badge variant={result.success ? 'secondary' : 'destructive'}>
                        {result.success ? 'OK' : 'Error'}
                      </Badge>
                    </div>

                    {result.error && (
                      <p className="mt-2 text-destructive">{result.error}</p>
                    )}

                    {result.success && (
                      <div className="mt-2 text-muted-foreground text-xs">
                        Found: {result.found.length} | Removed: {result.removed.length} | Failed: {result.failed.length}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
        </PanelBody>
      </PanelShell>

      <ConfirmDialog
        open={orphanConfirmOpen}
        onOpenChange={setOrphanConfirmOpen}
        title="Run orphan cleanup?"
        description="This will permanently remove orphan server directories on selected daemon nodes."
        confirmLabel="Run cleanup"
        variant="destructive"
        loading={isCleanupLoading}
        onConfirm={async () => {
          setOrphanConfirmOpen(false)
          await executeOrphanCleanup(false)
        }}
      />
    </div>
  )
}
