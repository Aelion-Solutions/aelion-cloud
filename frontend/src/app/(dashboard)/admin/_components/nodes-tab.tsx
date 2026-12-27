'use client'

import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  Network,
  Key,
  ShieldCheck,
  Clock,
  AlertTriangle,
  Wifi,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { usePermission } from '@/hooks/use-permission'
import { formatTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import {
  ActionButton,
  ConfirmModal,
  Divider,
  Field,
  InlineNotice,
  SelectField,
  SkeletonBlock,
  StatusMark,
  Tag,
} from '@/ui'
import { useNodeSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import {
  AdminMetricRow,
  AdminPanel,
  AdminPanelBody,
  AdminPanelHeader,
} from './admin-surface'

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
    refetchInterval: 10000,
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

  const connectedNodes = useMemo(
    () =>
      allNodes?.filter((node) => connectionInfo?.connectedNodeIds?.includes(node.id)) ?? [],
    [allNodes, connectionInfo?.connectedNodeIds],
  )

  const scopeOptions = useMemo(
    () => [
      { value: 'all', label: 'All connected nodes' },
      ...connectedNodes.map((node) => ({
        value: node.id,
        label: `${node.name} (${node.id})`,
      })),
    ],
    [connectedNodes],
  )

  if (isLoading) {
    return (
      <div className="space-y-4">
        <h2 className="sr-only">Node Authentication</h2>
        <SkeletonBlock className="h-[72px] w-full" radius="md" />
        {[1, 2, 3].map((i) => (
          <AdminPanel key={i}>
            <AdminPanelHeader title={<SkeletonBlock className="h-4 w-40" />} />
            <AdminPanelBody className="grid gap-3 md:grid-cols-2">
              <SkeletonBlock className="h-14 w-full" />
              <SkeletonBlock className="h-14 w-full" />
            </AdminPanelBody>
          </AdminPanel>
        ))}
      </div>
    )
  }

  const handleChange = (field: string, value: string | number) => {
    updateSettings('nodes', { [field]: value })
  }

  const registeredCount = allNodes?.filter((n) => n.isRegistered).length || 0
  const lockedCount = allNodes?.filter((n) => n.isLocked).length || 0
  const totalNodes = allNodes?.length || 0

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
      toast.error(`Failed to run orphan cleanup: ${formatError(error, 'Unknown error')}`)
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
    <div className="space-y-4">
      <h2 className="sr-only">Node Authentication</h2>

      {isError ? (
        <BackendOfflineNotice onRetry={() => void refetch()} isRetrying={isFetching} />
      ) : null}

      <AdminMetricRow
        items={[
          { key: 'total', label: 'Total nodes', value: totalNodes, icon: Network, tone: 'neutral' },
          { key: 'connected', label: 'Connected', value: connectionInfo?.totalConnected || 0, icon: Wifi, tone: 'live' },
          { key: 'registered', label: 'Registered', value: registeredCount, icon: ShieldCheck, tone: 'neutral' },
          {
            key: 'locked',
            label: 'Locked out',
            value: lockedCount,
            icon: AlertTriangle,
            tone: 'fault',
            hidden: lockedCount === 0,
          },
        ]}
      />

      {lockedCount > 0 ? (
        <InlineNotice
          tone="fault"
          title={`${lockedCount} node${lockedCount > 1 ? 's are' : ' is'} currently locked out`}
          description="Locked due to repeated authentication failures — unlock affected nodes from the Nodes page"
        />
      ) : null}

      {connectionInfo && connectionInfo.totalConnected < totalNodes && totalNodes > 0 ? (
        <InlineNotice
          tone="warn"
          title={`${totalNodes - connectionInfo.totalConnected} of ${totalNodes} nodes are not currently connected`}
          description="Verify daemons are running and able to reach the control plane"
        />
      ) : null}

      <AdminPanel>
        <AdminPanelHeader icon={Key} title="Registration Settings" />
        <AdminPanelBody className="grid gap-4 md:grid-cols-2">
          <Field
            id="registrationTokenExpiry"
            label="Registration Token Expiry (seconds)"
            type="number"
            min={60}
            max={86400}
            value={nodeSettings.registrationTokenExpiry ?? 3600}
            onChange={(e) => handleChange('registrationTokenExpiry', Number.parseInt(e.target.value, 10) || 3600)}
            placeholder="3600"
            hint="How long registration tokens remain valid (default: 1 hour)"
          />
          <Field
            id="keyRotationDays"
            label="Key Rotation Period (days)"
            type="number"
            min={7}
            max={365}
            value={nodeSettings.keyRotationDays ?? 90}
            onChange={(e) => handleChange('keyRotationDays', Number.parseInt(e.target.value, 10) || 90)}
            placeholder="90"
            hint="Days until key rotation is recommended (default: 90 days)"
          />
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader icon={ShieldCheck} title="Authentication security" />
        <AdminPanelBody className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="maxAuthFailures"
              label="Max Authentication Failures"
              type="number"
              min={1}
              max={20}
              value={nodeSettings.maxAuthFailures ?? 5}
              onChange={(e) => handleChange('maxAuthFailures', Number.parseInt(e.target.value, 10) || 5)}
              placeholder="5"
              hint="Failed attempts before a node is locked out"
            />
            <Field
              id="lockoutDuration"
              label="Lockout Duration (seconds)"
              type="number"
              min={60}
              max={86400}
              value={nodeSettings.lockoutDuration ?? 900}
              onChange={(e) => handleChange('lockoutDuration', Number.parseInt(e.target.value, 10) || 900)}
              placeholder="900"
              hint="Lockout window after max failures (default: 15 minutes)"
            />
          </div>

          <Divider />

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 p-3">
            <h4 className="mb-1.5 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
              RSA authentication flow
            </h4>
            <ol className="list-inside list-decimal space-y-1 text-[0.75rem] text-[var(--ae-text-secondary)]">
              <li>Daemon generates a 4096-bit RSA key pair locally</li>
              <li>Administrator creates a registration token in the panel</li>
              <li>Daemon exchanges its public key for the control plane public key</li>
              <li>All subsequent connections use challenge-response RSA signing</li>
              <li>Keys rotate automatically after the configured interval</li>
            </ol>
          </div>
        </AdminPanelBody>
      </AdminPanel>

      {connectionInfo && (connectionInfo.connections?.length ?? 0) > 0 ? (
        <AdminPanel>
          <AdminPanelHeader icon={Wifi} title="Active Connections" />
          <AdminPanelBody>
            <div className="divide-y divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)]">
              {connectionInfo.connections.map((conn) => {
                const node = allNodes?.find((n) => n.id === conn.nodeId)
                return (
                  <div
                    key={conn.nodeId}
                    className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5"
                  >
                    <div className="flex items-center gap-2.5">
                      <StatusMark tone="live" />
                      <div>
                        <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                          {node?.name || 'Unknown Node'}
                        </p>
                        <p className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                          {conn.nodeId}
                        </p>
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                      <Clock size={13} strokeWidth={1.5} aria-hidden="true" />
                      <span>
                        Last heartbeat: {formatTime(conn.lastHeartbeat, { includeSeconds: true })}
                      </span>
                    </div>
                  </div>
                )
              })}
            </div>
          </AdminPanelBody>
        </AdminPanel>
      ) : null}

      <AdminPanel>
        <AdminPanelHeader icon={Trash2} title="Orphan server cleanup" />
        <AdminPanelBody className="space-y-4">
          {!canCleanupOrphans ? (
            <InlineNotice
              tone="warn"
              title="Missing permission"
              description="You need `servers.delete` permission to run orphan cleanup"
            />
          ) : null}

          <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto_auto] md:items-end">
            <SelectField
              id="orphan-cleanup-scope"
              label="Cleanup scope"
              placeholder="Select cleanup scope"
              value={cleanupScope}
              onValueChange={setCleanupScope}
              options={scopeOptions}
            />

            <ActionButton
              type="button"
              variant="outline"
              loading={isCleanupLoading}
              onClick={() => void runOrphanCleanup(true)}
              disabled={isCleanupLoading || !enabled || !canCleanupOrphans}
            >
              Preview (Dry Run)
            </ActionButton>

            <ActionButton
              type="button"
              variant="danger-outline"
              loading={isCleanupLoading}
              onClick={() => void runOrphanCleanup(false)}
              disabled={isCleanupLoading || !enabled || !canCleanupOrphans}
            >
              Run Cleanup
            </ActionButton>
          </div>

          {cleanupResult ? (
            <div className="space-y-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <div className="flex flex-wrap items-center gap-2">
                <Tag tone="neutral">Nodes: {cleanupResult.summary.nodesProcessed}</Tag>
                <Tag tone="mono">Found: {cleanupResult.summary.totalFound}</Tag>
                <Tag tone="live">Removed: {cleanupResult.summary.totalRemoved}</Tag>
                <Tag tone={cleanupResult.summary.totalFailed > 0 ? 'fault' : 'neutral'}>
                  Failed: {cleanupResult.summary.totalFailed}
                </Tag>
                <Tag tone="neutral">Mode: {cleanupResult.dryRun ? 'Preview' : 'Execute'}</Tag>
              </div>

              <div className="space-y-2">
                {cleanupResult.results.map((result) => (
                  <div
                    key={result.nodeId}
                    className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-2.5 text-[0.8125rem]"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-[var(--ae-text-primary)]">Node:</span>
                      <span className="font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
                        {result.nodeId}
                      </span>
                      <StatusMark
                        tone={result.success ? 'live' : 'fault'}
                        variant="tag"
                        label={result.success ? 'OK' : 'Error'}
                      />
                    </div>

                    {result.error ? (
                      <p className="mt-1.5 text-[0.75rem] text-[var(--ae-status-fault)]">
                        {result.error}
                      </p>
                    ) : null}

                    {result.success ? (
                      <p className="mt-1.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        Found: {result.found.length} · Removed: {result.removed.length} · Failed: {result.failed.length}
                      </p>
                    ) : null}
                  </div>
                ))}
              </div>
            </div>
          ) : null}
        </AdminPanelBody>
      </AdminPanel>

      <ConfirmModal
        open={orphanConfirmOpen}
        onOpenChange={setOrphanConfirmOpen}
        title="Run orphan cleanup?"
        description="This will permanently remove orphan server directories on selected daemon nodes"
        confirmLabel="Run cleanup"
        destructive
        loading={isCleanupLoading}
        onConfirm={async () => {
          setOrphanConfirmOpen(false)
          await executeOrphanCleanup(false)
        }}
      />
    </div>
  )
}
