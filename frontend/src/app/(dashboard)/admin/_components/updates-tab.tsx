'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowUpCircle,
  DownloadCloud,
  RefreshCw,
  Server,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  EmptyView,
  InlineNotice,
  KeyValueRow,
  LedgerTable,
  SelectField,
  SkeletonBlock,
  StatusMark,
  SwitchControl,
  Tag,
  VantageModal,
  VantageTooltip,
  type LedgerColumn,
  type LedgerRowStatus,
  type StatusTone,
} from '@/ui'
import type {
  NodeUpdateStatus,
  SystemUpdateStatus,
  TriggerUpdateResponse,
  UpdateChannel,
} from '@/types/api-responses'
import { AdminPanel, AdminPanelBody, AdminPanelHeader, formatAdminError } from './admin-surface'

interface UpdatesTabProps {
  enabled: boolean
  canTriggerUpdate?: boolean
}

const CHANNEL_OPTIONS = [
  { value: 'stable', label: 'Stable' },
  { value: 'rc', label: 'Release candidate' },
  { value: 'nightly', label: 'Nightly' },
] as const

const NO_RELEASE_TOOLTIP = 'No published release found for this channel'

function formatVersion(version?: string | null): string {
  if (!version) return 'Unknown'
  return version.startsWith('v') ? version : `v${version}`
}

function hasPublishedLatest(version?: string | null): boolean {
  if (!version) return false
  const normalized = version.trim().toLowerCase()
  return normalized.length > 0 && normalized !== 'unknown'
}

function isHexChar(code: number): boolean {
  return (
    (code >= 48 && code <= 57) ||
    (code >= 65 && code <= 70) ||
    (code >= 97 && code <= 102)
  )
}

function extractHexPrefix(raw: string): string | undefined {
  let start = 0
  if (raw.length > 1 && (raw[0] === 'g' || raw[0] === 'G')) {
    start = 1
  }
  let end = start
  while (end < raw.length && isHexChar(raw.charCodeAt(end))) {
    end++
  }
  const candidate = raw.slice(start, end)
  return candidate.length >= 6 ? candidate.slice(0, 7).toLowerCase() : undefined
}

interface SourceBuildMeta {
  isSourceBuild: boolean
  shortSha?: string
}

function getSourceBuildMeta(
  version?: string | null,
  isSourceFlag?: boolean,
  commitSha?: string | null,
): SourceBuildMeta {
  const normalized = (version ?? '').trim()
  const lower = normalized.toLowerCase()
  const plusIndex = normalized.indexOf('+')
  const metadata = plusIndex >= 0 ? normalized.slice(plusIndex + 1) : ''

  const hasDevMarker =
    lower === 'dev' ||
    lower === 'source' ||
    lower.includes('-dev') ||
    lower.includes('-dirty') ||
    lower.includes('-local') ||
    plusIndex >= 0

  const isSourceBuild = Boolean(isSourceFlag || hasDevMarker)
  if (!isSourceBuild) {
    return { isSourceBuild: false }
  }

  const shaFromField = commitSha ? extractHexPrefix(commitSha.trim()) : undefined
  const shaFromMeta = metadata ? extractHexPrefix(metadata.split('.')[0] ?? '') : undefined

  return {
    isSourceBuild: true,
    shortSha: shaFromField ?? shaFromMeta,
  }
}

function getNodeTone(status: string): StatusTone {
  const normalized = status.toLowerCase()
  if (normalized === 'online' || normalized === 'connected') return 'live'
  if (normalized === 'maintenance' || normalized === 'draining') return 'warn'
  return 'neutral'
}

function getNodeRowStatus(node: NodeUpdateStatus): LedgerRowStatus {
  const normalized = node.status.toLowerCase()
  const hasLatest = hasPublishedLatest(node.latestVersion)
  if (normalized === 'online' || normalized === 'connected') {
    return hasLatest && node.updateAvailable ? 'warn' : 'live'
  }
  if (normalized === 'maintenance' || normalized === 'draining') return 'warn'
  return 'muted'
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
      toast.error(formatAdminError(error, 'Failed to run panel update'))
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
      toast.error(formatAdminError(error, 'Failed to trigger daemon update'))
    },
  })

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

  const nodeColumns = useMemo<LedgerColumn<NodeUpdateStatus>[]>(
    () => [
      {
        id: 'node',
        header: 'Node',
        render: (node) => (
          <span className="font-medium text-[var(--ae-text-primary)]">
            {node.nodeName || node.nodeId}
          </span>
        ),
      },
      {
        id: 'status',
        header: 'Status',
        render: (node) => {
          const tone = getNodeTone(node.status)
          if (tone === 'live' || tone === 'neutral') {
            return <Tag tone={tone}>{node.status}</Tag>
          }
          return <StatusMark tone={tone} variant="tag" label={node.status} />
        },
      },
      {
        id: 'current',
        header: 'Current',
        numeric: true,
        render: (node) => {
          const sourceMeta = getSourceBuildMeta(
            node.currentVersion,
            node.isSourceBuild,
            node.commitSha,
          )
          return (
            <span className="inline-flex flex-wrap items-center gap-1.5">
              <span>{formatVersion(node.currentVersion)}</span>
              {sourceMeta.isSourceBuild ? (
                <Tag tone="neutral">
                  {sourceMeta.shortSha ? `Source build · ${sourceMeta.shortSha}` : 'Source build'}
                </Tag>
              ) : null}
            </span>
          )
        },
      },
      {
        id: 'latest',
        header: 'Latest',
        numeric: true,
        render: (node) => (
          <span className="text-[var(--ae-text-muted)]">
            {hasPublishedLatest(node.latestVersion) ? formatVersion(node.latestVersion) : '—'}
          </span>
        ),
      },
      {
        id: 'state',
        header: 'State',
        render: (node) => {
          if (!hasPublishedLatest(node.latestVersion)) {
            return <Tag tone="neutral">No release on channel</Tag>
          }
          if (node.updateAvailable) {
            return <StatusMark tone="warn" variant="tag" label="Update available" />
          }
          return <Tag tone="live">Up to date</Tag>
        },
      },
      {
        id: 'action',
        header: 'Action',
        align: 'right',
        render: (node) => {
          if (!canTriggerUpdate) return null
          const hasLatest = hasPublishedLatest(node.latestVersion)
          const isOnline =
            node.status.toLowerCase() === 'online' ||
            node.status.toLowerCase() === 'connected'

          if (!hasLatest) {
            return (
              <VantageTooltip content={NO_RELEASE_TOOLTIP}>
                <span className="inline-flex">
                  <ActionButton type="button" size="sm" variant="outline" disabled>
                    Update Daemon
                  </ActionButton>
                </span>
              </VantageTooltip>
            )
          }

          if (!node.updateAvailable) {
            return (
              <ActionButton type="button" size="sm" variant="outline" disabled>
                Up to date
              </ActionButton>
            )
          }

          if (!isOnline) {
            return (
              <VantageTooltip content="Node is offline">
                <span className="inline-flex">
                  <ActionButton type="button" size="sm" variant="outline" disabled>
                    Update Daemon
                  </ActionButton>
                </span>
              </VantageTooltip>
            )
          }

          return (
            <ActionButton
              type="button"
              size="sm"
              variant="primary"
              onClick={() => openNodeUpdateDialog(node)}
            >
              Update Daemon
            </ActionButton>
          )
        },
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [canTriggerUpdate, channel],
  )

  if (!enabled) {
    return null
  }

  if (statusQuery.isLoading) {
    return (
      <div className="space-y-4">
        <h2 className="sr-only">Fleet Updates</h2>
        <AdminPanel>
          <AdminPanelHeader
            title={<SkeletonBlock className="h-4 w-40" />}
            actions={<SkeletonBlock className="h-8 w-36" />}
          />
          <AdminPanelBody className="space-y-3">
            <SkeletonBlock className="h-16 w-full" />
            <SkeletonBlock className="h-24 w-full" />
          </AdminPanelBody>
        </AdminPanel>
      </div>
    )
  }

  const status = statusQuery.data
  const nodes = status?.nodes ?? []
  const panelHasLatest = hasPublishedLatest(status?.latestVersion)
  const panelSourceMeta = getSourceBuildMeta(
    status?.currentVersion,
    status?.isSourceBuild,
    status?.commitSha,
  )

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Fleet Updates</h2>

      <AdminPanel>
        <AdminPanelHeader
          icon={DownloadCloud}
          title="Panel and release channel"
          actions={
            <>
              <div className="w-44">
                <SelectField
                  aria-label="Release channel"
                  value={channel}
                  onValueChange={(v) => setChannel(v as UpdateChannel)}
                  options={CHANNEL_OPTIONS}
                />
              </div>
              <ActionButton
                type="button"
                variant="outline"
                size="sm"
                disabled={statusQuery.isFetching}
                leadingIcon={
                  <RefreshCw
                    size={14}
                    strokeWidth={1.5}
                    className={cn(statusQuery.isFetching ? 'animate-spin' : undefined)}
                  />
                }
                onClick={() => void statusQuery.refetch()}
              >
                Check Now
              </ActionButton>
            </>
          }
        />

        <AdminPanelBody className="space-y-3">
          {statusQuery.isError ? (
            <EmptyView
              icon={DownloadCloud}
              title="Update status unavailable"
              description="Unable to query release metadata from the panel"
              action={
                <ActionButton variant="outline" size="sm" onClick={() => void statusQuery.refetch()}>
                  Retry
                </ActionButton>
              }
            />
          ) : !status ? (
            <EmptyView
              icon={DownloadCloud}
              title="No update status reported"
              description="This panel build does not expose fleet update metadata yet"
            />
          ) : (
            <div className="flex flex-col gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 p-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                    Aelion Panel
                  </span>
                  <Tag tone="mono">{formatVersion(status.currentVersion)}</Tag>
                  {panelSourceMeta.isSourceBuild ? (
                    <Tag tone="neutral">
                      {panelSourceMeta.shortSha
                        ? `Source build · ${panelSourceMeta.shortSha}`
                        : 'Source build'}
                    </Tag>
                  ) : null}
                  {!panelHasLatest ? (
                    <Tag tone="neutral">No release on channel</Tag>
                  ) : status.updateAvailable ? (
                    <StatusMark
                      tone="warn"
                      variant="tag"
                      label={`Update available: ${formatVersion(status.latestVersion)}`}
                    />
                  ) : (
                    <Tag tone="live">Up to date</Tag>
                  )}
                </div>
                <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
                  Channel:{' '}
                  <span className="font-medium text-[var(--ae-text-secondary)]">
                    {status.channel || channel}
                  </span>
                  {panelHasLatest ? ` · Latest: ${formatVersion(status.latestVersion)}` : ''}
                </p>
                {status.error ? (
                  <p className="text-[0.75rem] text-[var(--ae-status-warn)]">{status.error}</p>
                ) : null}
              </div>

              {canTriggerUpdate ? (
                !panelHasLatest ? (
                  <VantageTooltip content={NO_RELEASE_TOOLTIP}>
                    <span className="inline-flex">
                      <ActionButton
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled
                        leadingIcon={<ArrowUpCircle size={15} strokeWidth={1.5} />}
                      >
                        Update Panel
                      </ActionButton>
                    </span>
                  </VantageTooltip>
                ) : !status.updateAvailable ? (
                  <ActionButton type="button" size="sm" variant="outline" disabled>
                    Up to date
                  </ActionButton>
                ) : (
                  <ActionButton
                    type="button"
                    size="sm"
                    variant="primary"
                    leadingIcon={<ArrowUpCircle size={15} strokeWidth={1.5} />}
                    onClick={openPanelUpdateDialog}
                  >
                    Update Panel
                  </ActionButton>
                )
              ) : null}
            </div>
          )}
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader
          icon={Server}
          title="Daemon fleet version matrix"
          badge={nodes.length > 0 ? <Tag tone="mono">{nodes.length}</Tag> : undefined}
        />
        <AdminPanelBody className="p-0">
          <LedgerTable
            rows={nodes}
            columns={nodeColumns}
            getRowKey={(node) => node.nodeId}
            getRowStatus={getNodeRowStatus}
            getRowDegradedLabel={() => ''}
            caption="Daemon fleet version matrix"
            className="rounded-none border-0"
            emptyState={
              <EmptyView
                icon={Server}
                title="No daemon version data available"
                description="Connected daemons appear here with their current and target versions"
                className="rounded-none border-0 py-8"
              />
            }
          />
        </AdminPanelBody>
      </AdminPanel>

      <VantageModal
        open={panelDialogOpen}
        onOpenChange={setPanelDialogOpen}
        size="md"
        title="Update Aelion Panel"
        description={`Run a pre-flight dry-run verification or apply the signed panel binary upgrade on the ${channel} channel`}
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setPanelDialogOpen(false)}>
              Cancel
            </ActionButton>
            <ActionButton
              variant="secondary"
              size="sm"
              loading={panelUpdateMutation.isPending && panelUpdateMutation.variables?.dryRun}
              disabled={panelUpdateMutation.isPending}
              onClick={() => panelUpdateMutation.mutate({ dryRun: true })}
            >
              Dry-Run Preview
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              loading={panelUpdateMutation.isPending && !panelUpdateMutation.variables?.dryRun}
              disabled={panelUpdateMutation.isPending}
              onClick={() => panelUpdateMutation.mutate({ dryRun: false })}
            >
              Confirm Update
            </ActionButton>
          </>
        }
      >
        <div className="space-y-3">
          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-3">
            <KeyValueRow label="Current version" value={formatVersion(status?.currentVersion)} mono />
            <KeyValueRow label="Target channel" value={channel} />
            {panelHasLatest ? (
              <KeyValueRow label="Latest available" value={formatVersion(status?.latestVersion)} mono />
            ) : null}
          </div>

          {panelDryRun ? (
            <InlineNotice
              tone="active"
              title="Dry-run preview"
              description={
                panelDryRun.message ||
                `Verified ${formatVersion(panelDryRun.targetVersion || panelDryRun.latestVersion)} on channel ${panelDryRun.channel || channel}`
              }
            />
          ) : null}

          <InlineNotice
            tone="warn"
            title="Brief panel restart"
            description="Applying the update restarts the panel service after verifying the Ed25519 signature and SHA256 checksum"
          />
        </div>
      </VantageModal>

      <VantageModal
        open={Boolean(nodeDialogTarget)}
        onOpenChange={(open) => {
          if (!open) setNodeDialogTarget(null)
        }}
        size="md"
        title={`Update Daemon: ${nodeDialogTarget?.nodeName ?? ''}`}
        description="Trigger a remote signed binary upgrade on this node"
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setNodeDialogTarget(null)}>
              Cancel
            </ActionButton>
            <ActionButton
              variant="secondary"
              size="sm"
              disabled={!nodeDialogTarget || nodeUpdateMutation.isPending}
              loading={nodeUpdateMutation.isPending && nodeUpdateMutation.variables?.dryRun}
              onClick={() => {
                if (!nodeDialogTarget) return
                nodeUpdateMutation.mutate({ nodeId: nodeDialogTarget.nodeId, dryRun: true })
              }}
            >
              Dry-Run Check
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              disabled={!nodeDialogTarget || nodeUpdateMutation.isPending}
              loading={nodeUpdateMutation.isPending && !nodeUpdateMutation.variables?.dryRun}
              onClick={() => {
                if (!nodeDialogTarget) return
                nodeUpdateMutation.mutate({ nodeId: nodeDialogTarget.nodeId, dryRun: false })
              }}
            >
              Start Daemon Update
            </ActionButton>
          </>
        }
      >
        <div className="space-y-4">
          <SelectField
            id="daemon-update-channel"
            label="Release channel"
            value={nodeChannel}
            onValueChange={(value) => setNodeChannel(value as UpdateChannel)}
            options={CHANNEL_OPTIONS}
          />

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
            <SwitchControl
              id="daemon-update-drain-first"
              label="Drain node before updating"
              description="Evacuates group-managed servers before restarting the daemon and automatically undrains after reconnect"
              checked={drainFirst}
              onCheckedChange={setDrainFirst}
            />
          </div>

          {nodeDryRun ? (
            <InlineNotice
              tone="active"
              title="Daemon dry-run preview"
              description={
                nodeDryRun.message ||
                `Target ${formatVersion(nodeDryRun.targetVersion || nodeDryRun.latestVersion)} verified`
              }
            />
          ) : null}
        </div>
      </VantageModal>
    </div>
  )
}
