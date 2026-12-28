'use client'

import Link from 'next/link'
import {
  Activity,
  Boxes,
  Clock,
  Cpu,
  ExternalLink,
  HardDrive,
  MemoryStick,
  MonitorSmartphone,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Wifi,
  WifiOff,
} from 'lucide-react'
import { ServerStatus } from '@aelion/shared'
import { formatDateTime, formatTime } from '@/lib/format-date'
import { formatMemoryMiB } from '@/lib/format-memory'
import { useI18n } from '@/lib/i18n'
import { formatNodeSessionUptime } from '@/lib/node-session'
import {
  getNodeAllocatableDiskMb,
  getNodeAllocatableMemoryMb,
  getNodeDiskWarningThreshold,
  getNodeHostDisk,
  getNodeHostMemory,
  getNodeMemoryWarningThreshold,
} from '@/lib/node-capacity'
import { getServerDisplayStatus } from '@/lib/server-normalize'
import { cn } from '@/lib/utils'
import {
  InlineNotice,
  ProgressMeter,
  Sightline,
  StatusMark,
  Tag,
  VantageTooltip,
  type ProgressMeterTone,
  type SightlineTone,
  type TagTone,
} from '@/ui'
import type { NodeCardApiData, ServerCardApiData } from '@/types'
import { NodeActionsMenu } from './node-actions-menu'

type NodeData = NodeCardApiData
type ServerData = ServerCardApiData
export type { NodeCardApiData as NodeData, ServerCardApiData as ServerData }

interface NodeCardProps {
  node: NodeData
  servers: ServerData[]
  canUpdate: boolean
  canDelete: boolean
  onInventory: () => void
  onEdit: () => void
  onDelete: () => void
  onAuth: () => void
  onRemoteConfig: () => void
  onResources: () => void
  onCordon?: () => void
  onDrain?: () => void
  onUndrain?: () => void
}

function getServerStatusTone(status: number): SightlineTone {
  if (status === ServerStatus.RUNNING) return 'live'
  if (status === ServerStatus.CRASHED || status === ServerStatus.ERROR) return 'fault'
  if (
    status === ServerStatus.STARTING ||
    status === ServerStatus.STOPPING ||
    status === ServerStatus.RESTARTING
  ) {
    return 'warn'
  }
  return 'muted'
}

function getNodeStatusTone(displayStatus: string, isConnected: boolean): TagTone {
  const normalized = displayStatus.toLowerCase()
  if (normalized === 'maintenance') return 'warn'
  if (normalized === 'online' || isConnected) return 'live'
  return 'neutral'
}

function getMeterTone(percent: number | null | undefined, warningAt: number): ProgressMeterTone {
  if (percent == null) return 'neutral'
  if (percent >= warningAt + 10) return 'fault'
  if (percent >= warningAt) return 'warn'
  return 'neutral'
}

function formatNodeStatusLabel(status: string): string {
  const trimmed = status.trim()
  if (!trimmed) return 'Offline'
  return `${trimmed.charAt(0).toUpperCase()}${trimmed.slice(1).toLowerCase()}`
}

export function NodeCard({
  node,
  servers,
  canUpdate,
  canDelete,
  onInventory,
  onEdit,
  onDelete,
  onAuth,
  onRemoteConfig,
  onResources,
  onCordon,
  onDrain,
  onUndrain,
}: NodeCardProps) {
  const { intlLocale, t } = useI18n()
  const runningServers = servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.RUNNING).length
  const sessionUptimeLabel = formatNodeSessionUptime(node)

  const memoryUsed = node.allocatedResources?.memory || 0
  const memoryTotal = getNodeAllocatableMemoryMb(node)
  const memoryPercent = memoryTotal > 0 ? (memoryUsed / memoryTotal) * 100 : 0
  const hostMemory = getNodeHostMemory(node)
  const memoryWarningAt = getNodeMemoryWarningThreshold(node)

  const diskUsed = node.allocatedResources?.disk || 0
  const diskTotal = getNodeAllocatableDiskMb(node)
  const diskPercent = diskTotal > 0 ? (diskUsed / diskTotal) * 100 : 0
  const hostDisk = getNodeHostDisk(node)
  const diskWarningAt = getNodeDiskWarningThreshold(node)

  const cpuCores = node.resources?.cpu || node.hardware?.cpu?.cores || 0
  const displayStatus = node.liveStatus || (node.isConnected ? 'online' : 'offline')
  const statusTone = getNodeStatusTone(String(displayStatus), Boolean(node.isConnected))

  const authTooltip = node.isLocked
    ? `Locked (${node.authFailures} failures)`
    : node.isRegistered
      ? 'Registered & authenticated'
      : 'Awaiting registration'

  return (
    <article className="flex flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
      {/* Header */}
      <div className="flex items-start justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-4 py-3.5">
        <div className="flex min-w-0 flex-1 items-start gap-3">
          <div
            className={cn(
              'flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)]',
              node.isConnected
                ? 'bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]'
                : 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-muted)]',
            )}
          >
            {node.isConnected ? (
              <Wifi size={18} strokeWidth={1.5} aria-hidden="true" />
            ) : (
              <WifiOff size={18} strokeWidth={1.5} aria-hidden="true" />
            )}
          </div>

          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <Link
                href={`/nodes/${node.id}`}
                className="truncate text-[0.9375rem] font-medium leading-5 text-[var(--ae-text-primary)] hover:text-[var(--ae-accent)] hover:underline underline-offset-2"
              >
                {node.name}
              </Link>
              <Tag tone={statusTone}>{formatNodeStatusLabel(String(displayStatus))}</Tag>
              {node.isDraining || displayStatus === 'maintenance' ? (
                <StatusMark variant="tag" tone="warn" label={t('nodes.card.draining')} />
              ) : null}

              <VantageTooltip content={authTooltip}>
                <span className="inline-flex shrink-0">
                  {node.isLocked ? (
                    <ShieldAlert
                      size={16}
                      strokeWidth={1.5}
                      className="lucide-shield-alert text-[var(--ae-status-fault)]"
                      aria-label={authTooltip}
                    />
                  ) : node.isRegistered ? (
                    <ShieldCheck
                      size={16}
                      strokeWidth={1.5}
                      className="text-[var(--ae-status-live)]"
                      aria-label={authTooltip}
                    />
                  ) : (
                    <Shield
                      size={16}
                      strokeWidth={1.5}
                      className="text-[var(--ae-status-warn)]"
                      aria-label={authTooltip}
                    />
                  )}
                </span>
              </VantageTooltip>
            </div>

            <p className="mt-0.5 truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
              {node.hostname}
              {node.location ? <span> · {node.location}</span> : null}
            </p>

            {node.lastHeartbeat || (node.missedHeartbeats ?? 0) > 0 ? (
              <div className="mt-2 flex flex-wrap items-center gap-1.5">
                {node.lastHeartbeat ? (
                  <Tag tone="mono">
                    {t('nodes.card.lastSeen', {
                      time: formatTime(node.lastHeartbeat, { includeSeconds: true, locale: intlLocale }),
                    })}
                  </Tag>
                ) : null}
                {(node.missedHeartbeats ?? 0) > 0 ? (
                  <Tag tone="fault">
                    {t('nodes.card.missed', { count: node.missedHeartbeats ?? 0 })}
                  </Tag>
                ) : null}
              </div>
            ) : null}
          </div>
        </div>

        <NodeActionsMenu
          node={node}
          canUpdate={canUpdate}
          canDelete={canDelete}
          onInventory={onInventory}
          onEdit={onEdit}
          onDelete={onDelete}
          onAuth={onAuth}
          onRemoteConfig={onRemoteConfig}
          onResources={onResources}
          onCordon={onCordon}
          onDrain={onDrain}
          onUndrain={onUndrain}
        />
      </div>

      {/* Body */}
      <div className="flex flex-1 flex-col gap-4 p-4">
        {/* Resource summary grid */}
        <div className="grid grid-cols-4 gap-2">
          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)] px-1.5 py-2 text-center">
            <Cpu size={14} strokeWidth={1.5} className="mx-auto mb-1 text-[var(--ae-text-muted)]" aria-hidden="true" />
            <p className="truncate font-mono text-[0.8125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
              {cpuCores}
            </p>
            <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
              {t('nodes.card.cores')}
            </p>
          </div>

          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)] px-1.5 py-2 text-center">
            <MemoryStick size={14} strokeWidth={1.5} className="mx-auto mb-1 text-[var(--ae-text-muted)]" aria-hidden="true" />
            <p className="truncate font-mono text-[0.8125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
              {formatMemoryMiB(memoryTotal)}
            </p>
            <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
              {t('nodes.card.alloc')}
            </p>
          </div>

          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)] px-1.5 py-2 text-center">
            <HardDrive size={14} strokeWidth={1.5} className="mx-auto mb-1 text-[var(--ae-text-muted)]" aria-hidden="true" />
            <p className="truncate font-mono text-[0.8125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
              {formatMemoryMiB(diskTotal)}
            </p>
            <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
              {t('nodes.card.disk')}
            </p>
          </div>

          <div className="min-w-0 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)] px-1.5 py-2 text-center">
            <Server size={14} strokeWidth={1.5} className="mx-auto mb-1 text-[var(--ae-text-muted)]" aria-hidden="true" />
            <p className="truncate font-mono text-[0.8125rem] font-medium tabular-nums">
              <span className="text-[var(--ae-status-live)]">{runningServers}</span>
              <span className="text-[var(--ae-text-muted)]">/{servers.length}</span>
            </p>
            <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
              {t('nodes.card.servers')}
            </p>
          </div>
        </div>

        {/* Neutral graphite capacity meters */}
        <div className="space-y-2.5">
          <ProgressMeter
            label={t('nodes.card.alloc')}
            value={Math.min(100, memoryPercent)}
            valueLabel={`${memoryPercent.toFixed(0)}%`}
            tone={getMeterTone(memoryPercent, memoryWarningAt)}
            size="sm"
          />
          {hostMemory ? (
            <ProgressMeter
              label={t('nodes.card.host')}
              value={Math.min(100, hostMemory.usedPercent ?? 0)}
              valueLabel={
                hostMemory.usedPercent != null ? `${hostMemory.usedPercent.toFixed(0)}%` : '-'
              }
              tone={getMeterTone(hostMemory.usedPercent, memoryWarningAt)}
              size="sm"
            />
          ) : null}
          <ProgressMeter
            label={t('nodes.card.disk')}
            value={Math.min(100, diskPercent)}
            valueLabel={`${diskPercent.toFixed(0)}%`}
            tone={getMeterTone(diskPercent, diskWarningAt)}
            size="sm"
          />
          {hostDisk ? (
            <ProgressMeter
              label={t('nodes.card.hostDisk')}
              value={Math.min(100, hostDisk.usedPercent ?? 0)}
              valueLabel={
                hostDisk.usedPercent != null ? `${hostDisk.usedPercent.toFixed(0)}%` : '-'
              }
              tone={getMeterTone(hostDisk.usedPercent, diskWarningAt)}
              size="sm"
            />
          ) : null}
        </div>

        {/* Live system details when connected */}
        {node.isConnected ? (
          <div className="grid grid-cols-2 gap-x-4 gap-y-2 rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-recessed)] px-3 py-2.5 text-[0.75rem]">
            {sessionUptimeLabel ? (
              <div className="flex items-center gap-1.5">
                <Clock size={12} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                <span className="text-[var(--ae-text-muted)]">{t('nodes.card.session')}</span>
                <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                  {sessionUptimeLabel}
                </span>
              </div>
            ) : null}
            {node.hardware?.system?.os ? (
              <div className="flex min-w-0 items-center gap-1.5">
                <MonitorSmartphone size={12} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                <span
                  className="truncate text-[var(--ae-text-secondary)]"
                  title={node.hardware.system.os}
                >
                  {node.hardware.system.os.split(' ').slice(0, 2).join(' ')}
                </span>
              </div>
            ) : null}
            {node.hardware?.memory ? (
              <div className="flex items-center gap-1.5">
                <Activity size={12} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                <span className="text-[var(--ae-text-muted)]">{t('nodes.card.free')}</span>
                <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                  {formatMemoryMiB(node.hardware.memory.available)}
                </span>
              </div>
            ) : null}
            {hostDisk?.available != null ? (
              <div className="flex items-center gap-1.5">
                <HardDrive size={12} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                <span className="text-[var(--ae-text-muted)]">{t('nodes.card.diskFree')}</span>
                <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                  {formatMemoryMiB(hostDisk.available)}
                </span>
              </div>
            ) : null}
            {node.hardware?.java && node.hardware.java.length > 0 ? (
              <div className="flex items-center gap-1.5">
                <Boxes size={12} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                <span className="text-[var(--ae-text-muted)]">Java:</span>
                <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                  {node.hardware.java.find((j: { isDefault: boolean }) => j.isDefault)?.version ||
                    node.hardware.java[0].version}
                </span>
              </div>
            ) : null}
          </div>
        ) : null}

        {/* Offline notice */}
        {!node.isConnected ? (
          <InlineNotice
            tone="warn"
            title={t('nodes.card.daemonOffline')}
            description={
              node.lastHeartbeat
                ? t('nodes.card.lastSeen', {
                    time: formatDateTime(node.lastHeartbeat, { locale: intlLocale }),
                  })
                : undefined
            }
          />
        ) : null}

        {/* Quick server list with left status-line indicator (no redundant green dots) */}
        {servers.length > 0 ? (
          <div>
            <div className="mb-2 flex items-center justify-between">
              <span className="text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                {t('nodes.card.serversCount', { count: servers.length })}
              </span>
            </div>
            <div className="overflow-hidden rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] divide-y divide-[var(--ae-border-subtle)]">
              {servers.slice(0, 3).map((server) => {
                const statusToneForServer = getServerStatusTone(getServerDisplayStatus(server))
                return (
                  <Link
                    key={server.id}
                    href={`/servers/${server.id}`}
                    className="ae-status-row group relative flex items-center justify-between py-2 pl-6 pr-3 transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                  >
                    <Sightline orientation="status-line" tone={statusToneForServer} />
                    <span className="truncate text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                      {server.name}
                    </span>
                    <div className="flex shrink-0 items-center gap-2 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                      <span>
                        {server.currentPlayers ?? server.onlinePlayers ?? 0}/{server.maxPlayers}
                      </span>
                      <ExternalLink
                        size={12}
                        strokeWidth={1.5}
                        className="opacity-0 transition-[opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:opacity-100"
                        aria-hidden="true"
                      />
                    </div>
                  </Link>
                )
              })}
            </div>
            {servers.length > 3 ? (
              <p className="mt-1.5 text-center text-[0.75rem] text-[var(--ae-text-muted)]">
                {t('nodes.card.moreServers', { count: servers.length - 3 })}
              </p>
            ) : null}
          </div>
        ) : null}
      </div>
    </article>
  )
}
