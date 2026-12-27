'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Bell,
  Pencil,
  Plus,
  RefreshCw,
  Send,
  ShieldCheck,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  CheckboxControl,
  ConfirmModal,
  EmptyView,
  Field,
  LedgerTable,
  SelectField,
  SkeletonBlock,
  StatusMark,
  SwitchControl,
  Tag,
  VantageModal,
  type LedgerColumn,
  type LedgerRowStatus,
  type TagTone,
} from '@/ui'
import type {
  NotificationChannel,
  NotificationChannelPayload,
  NotificationChannelType,
  NotificationDelivery,
  NotificationSeverity,
  NotificationTestResult,
} from '@/types/api-responses'
import { AdminPanel, AdminPanelBody, AdminPanelHeader, formatAdminError } from './admin-surface'

export const NOTIFICATION_EVENTS: ReadonlyArray<{
  id: string
  label: string
  group: string
}> = [
  { id: 'node.offline', label: 'Node Offline', group: 'Nodes' },
  { id: 'node.online', label: 'Node Online', group: 'Nodes' },
  { id: 'node.resource_threshold', label: 'Node Resource Threshold', group: 'Nodes' },
  { id: 'server.crashed', label: 'Server Crashed', group: 'Servers' },
  { id: 'server.crash_loop_open', label: 'Crash-Loop Circuit Open', group: 'Servers' },
  { id: 'group.capacity_degraded', label: 'Group Capacity Degraded', group: 'Groups' },
  { id: 'group.heal_circuit_open', label: 'Heal Circuit Open', group: 'Groups' },
  { id: 'group.rollout_completed', label: 'Rollout Completed', group: 'Groups' },
  { id: 'group.rollout_failed', label: 'Rollout Failed', group: 'Groups' },
  { id: 'backup.failed', label: 'Backup Failed', group: 'Backups' },
  { id: 'backup.offsite_failed', label: 'Offsite Backup Failed', group: 'Backups' },
  { id: 'plugin.update_available', label: 'Plugin Update Available', group: 'Updates' },
  { id: 'system.update_available', label: 'System Update Available', group: 'Updates' },
]

const CHANNEL_TYPE_OPTIONS = [
  { value: 'discord', label: 'Discord webhook' },
  { value: 'slack', label: 'Slack webhook' },
  { value: 'webhook', label: 'Generic webhook' },
] as const

const SEVERITY_OPTIONS = [
  { value: 'info', label: 'Info (All alerts)' },
  { value: 'warning', label: 'Warning and critical' },
  { value: 'critical', label: 'Critical only' },
] as const

interface NotificationsTabProps {
  enabled: boolean
}

interface ChannelFormState {
  name: string
  type: NotificationChannelType
  url: string
  secret: string
  clearSecret: boolean
  events: string[]
  minSeverity: NotificationSeverity
  cooldownSec: string
  enabled: boolean
}

function createEmptyChannelForm(): ChannelFormState {
  return {
    name: '',
    type: 'discord',
    url: '',
    secret: '',
    clearSecret: false,
    events: ['node.offline', 'server.crashed', 'server.crash_loop_open', 'backup.failed'],
    minSeverity: 'warning',
    cooldownSec: '60',
    enabled: true,
  }
}

function formFromChannel(channel: NotificationChannel): ChannelFormState {
  return {
    name: channel.name ?? '',
    type: channel.type ?? 'webhook',
    url: '',
    secret: '',
    clearSecret: false,
    events: Array.isArray(channel.events) ? [...channel.events] : [],
    minSeverity: channel.minSeverity ?? 'info',
    cooldownSec: String(channel.cooldownSec ?? 60),
    enabled: channel.enabled ?? true,
  }
}

function getChannelTypeLabel(type: NotificationChannelType | string): string {
  if (type === 'discord') return 'Discord'
  if (type === 'slack') return 'Slack'
  return 'Generic webhook'
}

function getChannelTypeTone(type: NotificationChannelType | string): TagTone {
  if (type === 'discord') return 'accent'
  if (type === 'slack') return 'live'
  return 'active'
}

function getSeverityTone(severity: string | undefined): TagTone {
  if (severity === 'critical') return 'fault'
  if (severity === 'warning') return 'warn'
  return 'active'
}

function isValidWebhookUrl(raw: string): boolean {
  const value = raw.trim()
  if (!value) return false
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'https:' || parsed.protocol === 'http:'
  } catch {
    return false
  }
}

function extractArray<T>(raw: unknown, key?: string): T[] {
  if (Array.isArray(raw)) return raw as T[]
  if (raw && typeof raw === 'object' && key && Array.isArray((raw as Record<string, unknown>)[key])) {
    return (raw as Record<string, unknown>)[key] as T[]
  }
  return []
}

export function NotificationsTab({ enabled }: NotificationsTabProps) {
  const queryClient = useQueryClient()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingChannel, setEditingChannel] = useState<NotificationChannel | null>(null)
  const [form, setForm] = useState<ChannelFormState>(() => createEmptyChannelForm())
  const [formError, setFormError] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<NotificationChannel | null>(null)
  const [testResults, setTestResults] = useState<Record<string, NotificationTestResult>>({})
  const [testingChannelId, setTestingChannelId] = useState<string | null>(null)

  const channelsQuery = useQuery({
    queryKey: ['notifications', 'channels'],
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get('/api/notifications/channels')
        return extractArray<NotificationChannel>(response.data?.data, 'channels')
      } catch (error: unknown) {
        const status = (error as { response?: { status?: number } })?.response?.status
        if (status === 404) return []
        throw error
      }
    },
  })

  const deliveriesQuery = useQuery({
    queryKey: ['notifications', 'deliveries'],
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get('/api/notifications/deliveries?limit=50')
        return extractArray<NotificationDelivery>(response.data?.data, 'deliveries')
      } catch (error: unknown) {
        const status = (error as { response?: { status?: number } })?.response?.status
        if (status === 404) return []
        throw error
      }
    },
  })

  const saveMutation = useMutation({
    mutationFn: async ({
      id,
      payload,
    }: {
      id: string | null
      payload: NotificationChannelPayload
    }) => {
      if (id) {
        const response = await api.patch(`/api/notifications/channels/${encodeURIComponent(id)}`, payload)
        return response.data?.data as NotificationChannel
      }
      const response = await api.post('/api/notifications/channels', payload)
      return response.data?.data as NotificationChannel
    },
    onSuccess: (_data, variables) => {
      toast.success(variables.id ? 'Notification channel updated' : 'Notification channel created')
      setDialogOpen(false)
      setEditingChannel(null)
      setFormError(null)
      void queryClient.invalidateQueries({ queryKey: ['notifications', 'channels'] })
    },
    onError: (error) => {
      toast.error(formatAdminError(error, 'Failed to save notification channel'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: async (channelId: string) => {
      await api.delete(`/api/notifications/channels/${encodeURIComponent(channelId)}`)
    },
    onSuccess: () => {
      toast.success('Notification channel deleted')
      setDeleteTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['notifications', 'channels'] })
      void queryClient.invalidateQueries({ queryKey: ['notifications', 'deliveries'] })
    },
    onError: (error) => {
      toast.error(formatAdminError(error, 'Failed to delete notification channel'))
    },
  })

  const testMutation = useMutation({
    mutationFn: async (channelId: string) => {
      setTestingChannelId(channelId)
      const response = await api.post(`/api/notifications/channels/${encodeURIComponent(channelId)}/test`)
      const result = (response.data?.data ?? { delivered: true }) as NotificationTestResult
      return { channelId, result }
    },
    onSuccess: ({ channelId, result }) => {
      setTestResults((prev) => ({ ...prev, [channelId]: result }))
      if (result.delivered) {
        toast.success(
          result.statusCode
            ? `Test notification delivered (HTTP ${result.statusCode})`
            : 'Test notification delivered',
        )
      } else {
        toast.error(result.error || 'Test notification delivery failed')
      }
      void queryClient.invalidateQueries({ queryKey: ['notifications', 'deliveries'] })
    },
    onError: (error, channelId) => {
      const message = formatAdminError(error, 'Failed to send test notification')
      setTestResults((prev) => ({
        ...prev,
        [channelId]: { delivered: false, error: message },
      }))
      toast.error(message)
    },
    onSettled: () => {
      setTestingChannelId(null)
    },
  })

  const channels = useMemo(() => channelsQuery.data ?? [], [channelsQuery.data])
  const deliveries = deliveriesQuery.data ?? []

  const channelNameById = useMemo(() => {
    const map = new Map<string, string>()
    for (const ch of channels) {
      map.set(ch.id, ch.name)
    }
    return map
  }, [channels])

  const openCreateDialog = () => {
    setEditingChannel(null)
    setForm(createEmptyChannelForm())
    setFormError(null)
    setDialogOpen(true)
  }

  const openEditDialog = (channel: NotificationChannel) => {
    setEditingChannel(channel)
    setForm(formFromChannel(channel))
    setFormError(null)
    setDialogOpen(true)
  }

  const toggleEvent = (eventId: string, checked: boolean) => {
    setForm((prev) => {
      const next = checked
        ? Array.from(new Set([...prev.events, eventId]))
        : prev.events.filter((item) => item !== eventId)
      return { ...prev, events: next }
    })
  }

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    const trimmedName = form.name.trim()
    if (!trimmedName) {
      setFormError('Channel name is required.')
      return
    }
    const isEditing = Boolean(editingChannel)
    const trimmedUrl = form.url.trim()
    if (!isEditing && !isValidWebhookUrl(trimmedUrl)) {
      setFormError('A valid http(s) webhook URL is required.')
      return
    }
    if (isEditing && trimmedUrl.length > 0 && !isValidWebhookUrl(trimmedUrl)) {
      setFormError('Webhook URL must be a valid http(s) URL.')
      return
    }
    if (form.events.length === 0) {
      setFormError('Select at least one event subscription.')
      return
    }
    const cooldownNum = Number(form.cooldownSec)
    if (!Number.isFinite(cooldownNum) || cooldownNum < 0) {
      setFormError('Cooldown must be 0 or greater.')
      return
    }

    const payload: NotificationChannelPayload = {
      name: trimmedName,
      type: form.type,
      events: form.events,
      enabled: form.enabled,
      minSeverity: form.minSeverity,
      cooldownSec: Math.round(cooldownNum),
    }
    if (trimmedUrl) {
      payload.url = trimmedUrl
    }
    if (form.secret.trim()) {
      payload.secret = form.secret.trim()
    } else if (isEditing && form.clearSecret) {
      payload.clearSecret = true
    }

    setFormError(null)
    saveMutation.mutate({ id: editingChannel?.id ?? null, payload })
  }

  const channelColumns = useMemo<LedgerColumn<NotificationChannel>[]>(
    () => [
      {
        id: 'channel',
        header: 'Channel',
        render: (channel) => {
          const testResult = testResults[channel.id]
          const maskedUrl = channel.urlMasked || channel.urlDisplay || channel.url
          return (
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="font-medium text-[var(--ae-text-primary)]">{channel.name}</span>
                <Tag tone={getChannelTypeTone(channel.type)}>
                  {getChannelTypeLabel(channel.type)}
                </Tag>
                {!channel.enabled ? <Tag tone="neutral">Disabled</Tag> : null}
                {channel.hasSecret ? (
                  <Tag tone="live">
                    <ShieldCheck size={12} strokeWidth={1.5} aria-hidden="true" />
                    HMAC
                  </Tag>
                ) : null}
                {testResult ? (
                  <StatusMark
                    tone={testResult.delivered ? 'live' : 'fault'}
                    variant="tag"
                    label={
                      testResult.delivered
                        ? `Delivered${testResult.statusCode ? ` (${testResult.statusCode})` : ''}`
                        : `Failed${testResult.statusCode ? ` (${testResult.statusCode})` : ''}`
                    }
                  />
                ) : null}
              </div>
              {maskedUrl ? (
                <p
                  className="max-w-[260px] truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]"
                  title={maskedUrl}
                >
                  {maskedUrl}
                </p>
              ) : null}
              {testResult && !testResult.delivered && testResult.error ? (
                <p className="text-[0.75rem] text-[var(--ae-status-fault)]">{testResult.error}</p>
              ) : null}
            </div>
          )
        },
      },
      {
        id: 'subscriptions',
        header: 'Subscriptions',
        className: 'max-w-[260px]',
        render: (channel) => (
          <div className="flex flex-wrap gap-1">
            {(channel.events ?? []).slice(0, 3).map((ev) => (
              <Tag key={ev} tone="mono">
                {ev}
              </Tag>
            ))}
            {(channel.events?.length ?? 0) > 3 ? (
              <Tag tone="neutral">+{(channel.events?.length ?? 0) - 3} more</Tag>
            ) : null}
          </div>
        ),
      },
      {
        id: 'policy',
        header: 'Severity and cooldown',
        render: (channel) => (
          <div className="flex flex-col gap-1">
            <Tag tone={getSeverityTone(channel.minSeverity)} className="w-fit capitalize">
              {channel.minSeverity || 'info'}
            </Tag>
            <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              {channel.cooldownSec ?? 0}s cooldown
            </span>
          </div>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        render: (channel) => {
          const isTesting = testingChannelId === channel.id && testMutation.isPending
          return (
            <div className="inline-flex items-center justify-end gap-1">
              <ActionButton
                variant="outline"
                size="sm"
                aria-label="Send test notification"
                title="Send test notification"
                loading={isTesting}
                disabled={testMutation.isPending}
                leadingIcon={<Send size={13} strokeWidth={1.5} />}
                onClick={() => testMutation.mutate(channel.id)}
              >
                Test
              </ActionButton>
              <ActionButton
                variant="ghost"
                size="icon"
                className="h-7 w-7"
                aria-label={`Edit ${channel.name}`}
                onClick={() => openEditDialog(channel)}
              >
                <Pencil size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
              <ActionButton
                variant="ghost"
                size="icon"
                className="h-7 w-7 hover:text-[var(--ae-status-fault)]"
                aria-label={`Delete ${channel.name}`}
                onClick={() => setDeleteTarget(channel)}
              >
                <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            </div>
          )
        },
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [testResults, testingChannelId, testMutation.isPending],
  )

  const deliveryColumns = useMemo<LedgerColumn<NotificationDelivery>[]>(
    () => [
      {
        id: 'status',
        header: 'Status',
        render: (delivery) => {
          const ok =
            delivery.delivered ??
            delivery.success ??
            (typeof delivery.statusCode === 'number' &&
              delivery.statusCode >= 200 &&
              delivery.statusCode < 300)
          return (
            <StatusMark
              tone={ok ? 'live' : 'fault'}
              variant="tag"
              label={`${ok ? 'OK' : 'Failed'}${delivery.statusCode ? ` · ${delivery.statusCode}` : ''}`}
            />
          )
        },
      },
      {
        id: 'event',
        header: 'Event',
        numeric: true,
        render: (delivery) => <span className="font-mono text-[0.75rem]">{delivery.event}</span>,
      },
      {
        id: 'channel',
        header: 'Channel',
        render: (delivery) => (
          <span className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            {delivery.channelName || channelNameById.get(delivery.channelId) || delivery.channelId}
          </span>
        ),
      },
      {
        id: 'details',
        header: 'Details',
        className: 'max-w-[260px]',
        render: (delivery) =>
          delivery.error ? (
            <span className="block truncate text-[0.75rem] text-[var(--ae-status-fault)]">
              {delivery.error}
            </span>
          ) : delivery.resourceId ? (
            <span className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
              {delivery.resourceId}
            </span>
          ) : (
            <span className="text-[var(--ae-text-muted)]">—</span>
          ),
      },
      {
        id: 'time',
        header: 'Time',
        align: 'right',
        numeric: true,
        render: (delivery) => (
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {formatDateTime(delivery.createdAt, { includeSeconds: true })}
          </span>
        ),
      },
    ],
    [channelNameById],
  )

  if (!enabled) {
    return null
  }

  if (channelsQuery.isLoading) {
    return (
      <div className="space-y-4">
        <h2 className="sr-only">Notification Channels</h2>
        <AdminPanel>
          <AdminPanelHeader
            title={<SkeletonBlock className="h-4 w-40" />}
            actions={<SkeletonBlock className="h-8 w-28" />}
          />
          <AdminPanelBody className="space-y-2">
            <SkeletonBlock className="h-10 w-full" />
            <SkeletonBlock className="h-10 w-full" />
          </AdminPanelBody>
        </AdminPanel>
      </div>
    )
  }

  const isEditing = Boolean(editingChannel)

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Notification Channels</h2>

      <AdminPanel>
        <AdminPanelHeader
          icon={Bell}
          title="Alerting and webhook channels"
          badge={channels.length > 0 ? <Tag tone="mono">{channels.length}</Tag> : undefined}
          actions={
            <>
              <ActionButton
                variant="outline"
                size="sm"
                disabled={channelsQuery.isFetching}
                leadingIcon={
                  <RefreshCw
                    size={14}
                    strokeWidth={1.5}
                    className={cn(channelsQuery.isFetching ? 'animate-spin' : undefined)}
                  />
                }
                onClick={() => void channelsQuery.refetch()}
              >
                Refresh
              </ActionButton>
              <ActionButton
                variant="primary"
                size="sm"
                leadingIcon={<Plus size={14} strokeWidth={1.5} />}
                onClick={openCreateDialog}
              >
                Add Channel
              </ActionButton>
            </>
          }
        />
        <AdminPanelBody className="p-0">
          {channelsQuery.isError ? (
            <EmptyView
              icon={Bell}
              title="Notification channels unavailable"
              description="Unable to load notification channels from the panel API"
              className="rounded-none border-0 py-8"
              action={
                <ActionButton
                  variant="outline"
                  size="sm"
                  onClick={() => void channelsQuery.refetch()}
                >
                  Retry
                </ActionButton>
              }
            />
          ) : (
            <LedgerTable
              rows={channels}
              columns={channelColumns}
              getRowKey={(ch) => ch.id}
              getRowStatus={(ch): LedgerRowStatus => {
                const res = testResults[ch.id]
                if (res && !res.delivered) return 'fault'
                return ch.enabled ? 'live' : 'muted'
              }}
              getRowDegradedLabel={(ch) => {
                const res = testResults[ch.id]
                if (res && !res.delivered) return 'Failed'
                return undefined
              }}
              caption="Notification channels"
              className="rounded-none border-0"
              emptyState={
                <EmptyView
                  icon={Bell}
                  title="No notification channels configured"
                  description="Route node, crash-loop, rollout, and backup alerts to Discord, Slack, or HMAC-signed webhooks"
                  className="rounded-none border-0 py-8"
                  action={
                    <ActionButton
                      variant="primary"
                      size="sm"
                      leadingIcon={<Plus size={14} strokeWidth={1.5} />}
                      onClick={openCreateDialog}
                    >
                      Add your first channel
                    </ActionButton>
                  }
                />
              }
            />
          )}
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader
          title="Recent deliveries"
          description="Last 50 webhook dispatch attempts and HTTP status codes"
          actions={
            <ActionButton
              variant="outline"
              size="sm"
              disabled={deliveriesQuery.isFetching}
              leadingIcon={
                <RefreshCw
                  size={14}
                  strokeWidth={1.5}
                  className={cn(deliveriesQuery.isFetching ? 'animate-spin' : undefined)}
                />
              }
              onClick={() => void deliveriesQuery.refetch()}
            >
              Refresh
            </ActionButton>
          }
        />
        <AdminPanelBody className="p-0">
          {deliveriesQuery.isLoading ? (
            <div className="space-y-2 p-4">
              <SkeletonBlock className="h-8 w-full" />
              <SkeletonBlock className="h-8 w-full" />
            </div>
          ) : (
            <LedgerTable
              rows={deliveries}
              columns={deliveryColumns}
              getRowKey={(d) => d.id}
              getRowStatus={(d) => {
                const ok =
                  d.delivered ??
                  d.success ??
                  (typeof d.statusCode === 'number' && d.statusCode >= 200 && d.statusCode < 300)
                return ok ? 'live' : 'fault'
              }}
              getRowDegradedLabel={() => undefined}
              caption="Recent webhook deliveries"
              className="rounded-none border-0"
              emptyState={
                <EmptyView
                  icon={Send}
                  title="No deliveries recorded yet"
                  description="Send a test alert or wait for a subscribed event to fire"
                  className="rounded-none border-0 py-8"
                />
              }
            />
          )}
        </AdminPanelBody>
      </AdminPanel>

      <VantageModal
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        size="lg"
        title={isEditing ? 'Edit Notification Channel' : 'Create Notification Channel'}
        description="Configure a Discord, Slack, or generic HMAC-signed webhook endpoint for panel alerts"
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setDialogOpen(false)}>
              Cancel
            </ActionButton>
            <ActionButton
              type="submit"
              form="notification-channel-form"
              variant="primary"
              size="sm"
              loading={saveMutation.isPending}
            >
              {saveMutation.isPending
                ? 'Saving'
                : isEditing
                  ? 'Save Channel'
                  : 'Create Channel'}
            </ActionButton>
          </>
        }
      >
        <form id="notification-channel-form" onSubmit={handleSubmit} noValidate className="space-y-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field
              id="notif-channel-name"
              label="Channel Name"
              value={form.name}
              placeholder="Ops Discord Alerts"
              onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
            />
            <SelectField
              id="notif-channel-type"
              label="Channel Type"
              value={form.type}
              onValueChange={(value) =>
                setForm((prev) => ({ ...prev, type: value as NotificationChannelType }))
              }
              options={CHANNEL_TYPE_OPTIONS}
            />
          </div>

          <Field
            id="notif-channel-url"
            label="Webhook URL"
            type="url"
            value={form.url}
            placeholder={
              isEditing
                ? 'Leave blank to keep existing webhook URL'
                : 'https://discord.com/api/webhooks/123456/token'
            }
            onChange={(e) => setForm((prev) => ({ ...prev, url: e.target.value }))}
          />

          <div className="space-y-2">
            <Field
              id="notif-channel-secret"
              label="HMAC Signing Secret (Optional)"
              type="password"
              value={form.secret}
              placeholder={
                isEditing && editingChannel?.hasSecret
                  ? 'Saved (leave blank to keep existing secret)'
                  : 'Shared secret for X-Aelion-Signature-256'
              }
              onChange={(e) => setForm((prev) => ({ ...prev, secret: e.target.value }))}
            />
            {isEditing && editingChannel?.hasSecret && !form.secret ? (
              <CheckboxControl
                id="notif-clear-secret"
                label="Clear saved HMAC secret"
                checked={form.clearSecret}
                onCheckedChange={(checked) =>
                  setForm((prev) => ({ ...prev, clearSecret: checked === true }))
                }
              />
            ) : null}
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <SelectField
              id="notif-min-severity"
              label="Minimum Severity"
              value={form.minSeverity}
              onValueChange={(value) =>
                setForm((prev) => ({ ...prev, minSeverity: value as NotificationSeverity }))
              }
              options={SEVERITY_OPTIONS}
            />
            <Field
              id="notif-cooldown"
              label="Deduplication Cooldown (sec)"
              type="number"
              min={0}
              max={86400}
              value={form.cooldownSec}
              onChange={(e) => setForm((prev) => ({ ...prev, cooldownSec: e.target.value }))}
            />
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                Subscribed Events ({form.events.length})
              </span>
              <div className="flex items-center gap-1.5">
                <ActionButton
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    setForm((prev) => ({
                      ...prev,
                      events: NOTIFICATION_EVENTS.map((ev) => ev.id),
                    }))
                  }
                >
                  Select all
                </ActionButton>
                <ActionButton
                  variant="ghost"
                  size="sm"
                  onClick={() => setForm((prev) => ({ ...prev, events: [] }))}
                >
                  Clear
                </ActionButton>
              </div>
            </div>
            <div className="grid grid-cols-1 gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3 sm:grid-cols-2">
              {NOTIFICATION_EVENTS.map((ev) => (
                <CheckboxControl
                  key={ev.id}
                  id={`notif-ev-${ev.id}`}
                  label={ev.label}
                  description={ev.id}
                  checked={form.events.includes(ev.id)}
                  onCheckedChange={(next) => toggleEvent(ev.id, next === true)}
                />
              ))}
            </div>
          </div>

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
            <SwitchControl
              id="notif-channel-enabled"
              label="Channel enabled"
              description="Pause alert delivery without deleting this channel"
              checked={form.enabled}
              onCheckedChange={(checked) => setForm((prev) => ({ ...prev, enabled: checked }))}
            />
          </div>

          {formError ? (
            <p role="alert" className="text-[0.75rem] font-medium text-[var(--ae-status-fault)]">
              {formError}
            </p>
          ) : null}
        </form>
      </VantageModal>

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
        title={`Delete channel "${deleteTarget?.name ?? ''}"?`}
        description="Alerts will no longer be delivered to this webhook endpoint"
        confirmLabel="Delete"
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (!deleteTarget) return
          deleteMutation.mutate(deleteTarget.id)
        }}
      />
    </div>
  )
}
