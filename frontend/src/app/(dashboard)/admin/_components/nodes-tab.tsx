'use client'

import { useEffect, useMemo, useState } from 'react'
import Link from 'next/link'
import { useQuery } from '@tanstack/react-query'
import {
  ArrowUpRight,
  BookOpen,
  Key,
  ShieldCheck,
  Clock,
  Wifi,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { usePermission } from '@/hooks/use-permission'
import { formatTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import { useI18n } from '@/lib/i18n'
import {
  ActionButton,
  ConfirmModal,
  Field,
  InlineNotice,
  SelectField,
  Sightline,
  SkeletonBlock,
  StatusMark,
  Tag,
} from '@/ui'
import { useNodeSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import {
  AdminPanel,
  AdminPanelBody,
  AdminPanelFooter,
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

interface AdminNodeSummary {
  id: string
  name: string
  hostname?: string
  location?: string
  isRegistered: boolean
  isLocked: boolean
  isConnected: boolean
}

export function NodesTab({ enabled }: NodesTabProps) {
  const { intlLocale, t } = useI18n()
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
      return response.data.data as AdminNodeSummary[]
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
      { value: 'all', label: t('admin.nodes.allConnectedNodes') },
      ...connectedNodes.map((node) => ({
        value: node.id,
        label: node.hostname ? `${node.name} (${node.hostname})` : node.name,
      })),
    ],
    [connectedNodes, t],
  )

  if (isLoading) {
    return (
      <div className="space-y-4">
        <h2 className="sr-only">Node Authentication</h2>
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
        <AdminPanelHeader icon={Key} title={t('admin.nodes.registrationTitle')} />
        <AdminPanelBody className="grid gap-4 md:grid-cols-2">
          <Field
            id="registrationTokenExpiry"
            label={t('admin.nodes.tokenExpiryLabel')}
            type="number"
            min={60}
            max={86400}
            value={nodeSettings.registrationTokenExpiry ?? 3600}
            onChange={(e) => handleChange('registrationTokenExpiry', Number.parseInt(e.target.value, 10) || 3600)}
            placeholder="3600"
            hint={t('admin.nodes.tokenExpiryHint')}
          />
          <Field
            id="keyRotationDays"
            label={t('admin.nodes.keyRotationLabel')}
            type="number"
            min={7}
            max={365}
            value={nodeSettings.keyRotationDays ?? 90}
            onChange={(e) => handleChange('keyRotationDays', Number.parseInt(e.target.value, 10) || 90)}
            placeholder="90"
            hint={t('admin.nodes.keyRotationHint')}
          />
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader icon={ShieldCheck} title={t('admin.nodes.authSecurityTitle')} />
        <AdminPanelBody className="grid gap-4 md:grid-cols-2">
          <Field
            id="maxAuthFailures"
            label={t('admin.nodes.maxFailuresLabel')}
            type="number"
            min={1}
            max={20}
            value={nodeSettings.maxAuthFailures ?? 5}
            onChange={(e) => handleChange('maxAuthFailures', Number.parseInt(e.target.value, 10) || 5)}
            placeholder="5"
            hint={t('admin.nodes.maxFailuresHint')}
          />
          <Field
            id="lockoutDuration"
            label={t('admin.nodes.lockoutDurationLabel')}
            type="number"
            min={60}
            max={86400}
            value={nodeSettings.lockoutDuration ?? 900}
            onChange={(e) => handleChange('lockoutDuration', Number.parseInt(e.target.value, 10) || 900)}
            placeholder="900"
            hint={t('admin.nodes.lockoutDurationHint')}
          />
        </AdminPanelBody>
        <AdminPanelFooter className="justify-between">
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            RSA key exchange &amp; automatic rotation
          </span>
          <Link
            href="/docs/nodes/daemon"
            className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
          >
            <BookOpen size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>{t('admin.nodes.readAuthGuide')}</span>
            <ArrowUpRight size={13} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </AdminPanelFooter>
      </AdminPanel>

      {connectionInfo && (connectionInfo.connections?.length ?? 0) > 0 ? (
        <AdminPanel>
          <AdminPanelHeader icon={Wifi} title={t('admin.nodes.activeConnectionsTitle')} />
          <AdminPanelBody>
            <div className="divide-y divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)]">
              {connectionInfo.connections.map((conn) => {
                const node = allNodes?.find((n) => n.id === conn.nodeId)
                const metadata = [node?.hostname, node?.location].filter(Boolean).join(' · ')
                return (
                  <div
                    key={conn.nodeId}
                    className="ae-status-row relative flex flex-wrap items-center justify-between gap-2 py-2.5 pl-6 pr-3"
                  >
                    <Sightline orientation="status-line" tone="live" />
                    <div className="min-w-0">
                      <p className="truncate text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                        {node?.name || 'Unknown Node'}
                      </p>
                      {metadata ? (
                        <p className="truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                          {metadata}
                        </p>
                      ) : null}
                    </div>
                    <div className="flex items-center gap-1.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                      <Clock size={13} strokeWidth={1.5} aria-hidden="true" />
                      <span>
                        {t('admin.nodes.lastHeartbeat', {
                          time: formatTime(conn.lastHeartbeat, {
                            includeSeconds: true,
                            locale: intlLocale,
                          }),
                        })}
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
        <AdminPanelHeader icon={Trash2} title={t('admin.nodes.orphanCleanupTitle')} />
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
              label={t('admin.nodes.cleanupScopeLabel')}
              placeholder={t('admin.nodes.cleanupScopeLabel')}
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
              {t('admin.nodes.previewDryRun')}
            </ActionButton>

            <ActionButton
              type="button"
              variant="danger-outline"
              loading={isCleanupLoading}
              onClick={() => void runOrphanCleanup(false)}
              disabled={isCleanupLoading || !enabled || !canCleanupOrphans}
            >
              {t('admin.nodes.runCleanup')}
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
                {cleanupResult.results.map((result) => {
                  const node = allNodes?.find((n) => n.id === result.nodeId)
                  return (
                    <div
                      key={result.nodeId}
                      className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-2.5 text-[0.8125rem]"
                    >
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium text-[var(--ae-text-primary)]">
                          {node?.name || result.nodeId}
                        </span>
                        {result.success ? (
                          <Tag tone="live">OK</Tag>
                        ) : (
                          <StatusMark tone="fault" variant="tag" label="Error" />
                        )}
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
                  )
                })}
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
