'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Bell,
  CheckCircle2,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Send,
  ShieldCheck,
  Trash2,
  XCircle,
} from 'lucide-react'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Checkbox } from '@/components/ui/checkbox'
import { Skeleton } from '@/components/ui/skeleton'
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
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog'
import { api, getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
import type {
  NotificationChannel,
  NotificationChannelPayload,
  NotificationChannelType,
  NotificationDelivery,
  NotificationSeverity,
  NotificationTestResult,
} from '@/types/api-responses'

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
  return 'Generic Webhook'
}

function getChannelTypeBadgeClass(type: NotificationChannelType | string): string {
  if (type === 'discord') {
    return 'border-indigo-500/35 bg-indigo-500/15 text-indigo-800 dark:text-indigo-300'
  }
  if (type === 'slack') {
    return 'border-emerald-500/35 bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
  }
  return 'border-sky-500/35 bg-sky-500/15 text-sky-800 dark:text-sky-300'
}

function getSeverityBadgeClass(severity: string | undefined): string {
  if (severity === 'critical') {
    return 'border-destructive/40 bg-destructive/15 text-destructive'
  }
  if (severity === 'warning') {
    return 'border-amber-500/40 bg-amber-500/15 text-amber-800 dark:text-amber-300'
  }
  return 'border-primary/30 bg-primary/15 text-primary'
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

function formatTimestamp(iso?: string | null): string {
  if (!iso) return '-'
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) return iso
  return parsed.toLocaleString()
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
      toast.error(getApiErrorMessage(error, 'Failed to save notification channel'))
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
      toast.error(getApiErrorMessage(error, 'Failed to delete notification channel'))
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
      const message = getApiErrorMessage(error, 'Failed to send test notification')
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

  if (!enabled) {
    return null
  }

  if (channelsQuery.isLoading) {
    return (
      <div className="space-y-3">
        <h2 className="sr-only">Notification Channels</h2>
        <PanelShell>
          <PanelToolbar>
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-8 w-28" />
          </PanelToolbar>
          <PanelBody className="space-y-2">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </PanelBody>
        </PanelShell>
      </div>
    )
  }

  const isEditing = Boolean(editingChannel)

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Notification Channels</h2>

      <PanelShell>
        <PanelToolbar className="flex-wrap gap-2">
          <div className="flex items-center gap-2">
            <Bell className="h-4 w-4 text-muted-foreground" />
            <p className="text-sm font-medium">Alerting &amp; Webhook Channels</p>
            {channels.length > 0 && (
              <Badge variant="secondary" className="text-xs font-normal">
                {channels.length}
              </Badge>
            )}
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={channelsQuery.isFetching}
              onClick={() => void channelsQuery.refetch()}
            >
              <RefreshCw
                className={cn('mr-1.5 h-3.5 w-3.5', channelsQuery.isFetching && 'animate-spin')}
              />
              Refresh
            </Button>
            <Button type="button" size="sm" onClick={openCreateDialog}>
              <Plus className="mr-1.5 h-3.5 w-3.5" />
              Add Channel
            </Button>
          </div>
        </PanelToolbar>
        <PanelBody className="p-0">
          {channelsQuery.isError ? (
            <PanelEmpty
              icon={Bell}
              title="Notification channels unavailable"
              description="Unable to load notification channels from the panel API."
              action={
                <Button variant="outline" size="sm" onClick={() => void channelsQuery.refetch()}>
                  Retry
                </Button>
              }
            />
          ) : channels.length === 0 ? (
            <PanelEmpty
              icon={Bell}
              title="No notification channels configured"
              description="Route node, crash-loop, rollout, and backup alerts to Discord, Slack, or HMAC-signed webhooks."
              action={
                <Button size="sm" onClick={openCreateDialog}>
                  <Plus className="mr-1.5 h-3.5 w-3.5" />
                  Add your first channel
                </Button>
              }
            />
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="px-2.5">Channel</TableHead>
                    <TableHead className="hidden px-2.5 2xl:table-cell">Type</TableHead>
                    <TableHead className="hidden px-2.5 md:table-cell">Subscriptions</TableHead>
                    <TableHead className="hidden px-2.5 sm:table-cell">Severity &amp; Cooldown</TableHead>
                    <TableHead className="px-2.5 text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {channels.map((channel) => {
                    const testResult = testResults[channel.id]
                    const isTesting = testingChannelId === channel.id && testMutation.isPending
                    const maskedUrl = channel.urlMasked || channel.urlDisplay || channel.url
                    return (
                      <TableRow key={channel.id}>
                        <TableCell className="h-auto whitespace-normal px-2.5 py-2.5 align-middle">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="text-sm font-medium">{channel.name}</span>
                            <Badge
                              variant="outline"
                              className={cn(
                                'text-[11px] 2xl:hidden',
                                getChannelTypeBadgeClass(channel.type),
                              )}
                            >
                              {getChannelTypeLabel(channel.type)}
                            </Badge>
                            {!channel.enabled && (
                              <Badge variant="secondary" className="text-[11px]">
                                Disabled
                              </Badge>
                            )}
                            {channel.hasSecret && (
                              <Badge
                                variant="outline"
                                className="border-emerald-500/30 bg-emerald-500/10 text-[11px] text-emerald-800 dark:text-emerald-300"
                              >
                                <ShieldCheck className="mr-1 h-3 w-3" />
                                HMAC
                              </Badge>
                            )}
                            {testResult && (
                              <Badge
                                variant="outline"
                                className={cn(
                                  'text-[11px]',
                                  testResult.delivered
                                    ? 'border-emerald-500/35 bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
                                    : 'border-destructive/40 bg-destructive/15 text-destructive',
                                )}
                              >
                                {testResult.delivered ? (
                                  <>
                                    <CheckCircle2 className="mr-1 h-3 w-3" />
                                    Delivered
                                    {testResult.statusCode ? ` (${testResult.statusCode})` : ''}
                                  </>
                                ) : (
                                  <>
                                    <XCircle className="mr-1 h-3 w-3" />
                                    Failed
                                    {testResult.statusCode ? ` (${testResult.statusCode})` : ''}
                                  </>
                                )}
                              </Badge>
                            )}
                          </div>
                          {maskedUrl && (
                            <p
                              className="mt-0.5 max-w-[190px] truncate font-mono text-xs text-muted-foreground"
                              title={maskedUrl}
                            >
                              {maskedUrl}
                            </p>
                          )}
                          {testResult && !testResult.delivered && testResult.error && (
                            <p className="mt-0.5 text-xs text-destructive">{testResult.error}</p>
                          )}
                        </TableCell>
                        <TableCell className="hidden px-2.5 align-middle 2xl:table-cell">
                          <Badge
                            variant="outline"
                            className={cn('text-xs', getChannelTypeBadgeClass(channel.type))}
                          >
                            {getChannelTypeLabel(channel.type)}
                          </Badge>
                        </TableCell>
                        <TableCell className="hidden h-auto max-w-[240px] whitespace-normal px-2.5 align-middle md:table-cell">
                          <div className="flex flex-wrap gap-1">
                            {(channel.events ?? []).slice(0, 3).map((ev) => (
                              <Badge key={ev} variant="outline" className="font-mono text-[11px]">
                                {ev}
                              </Badge>
                            ))}
                            {(channel.events?.length ?? 0) > 3 && (
                              <Badge variant="secondary" className="text-[11px]">
                                +{(channel.events?.length ?? 0) - 3} more
                              </Badge>
                            )}
                          </div>
                        </TableCell>
                        <TableCell className="hidden px-2.5 align-middle sm:table-cell">
                          <div className="flex flex-col gap-1">
                            <Badge
                              variant="outline"
                              className={cn(
                                'w-fit text-[11px] capitalize',
                                getSeverityBadgeClass(channel.minSeverity),
                              )}
                            >
                              {channel.minSeverity || 'info'}
                            </Badge>
                            <span className="text-xs text-muted-foreground tabular-nums">
                              {channel.cooldownSec ?? 0}s cooldown
                            </span>
                          </div>
                        </TableCell>
                        <TableCell className="px-2.5 align-middle text-right">
                          <div className="flex items-center justify-end gap-1">
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              className="h-7 px-2.5 text-xs"
                              aria-label="Send test notification"
                              title="Send test notification"
                              disabled={testMutation.isPending}
                              onClick={() => testMutation.mutate(channel.id)}
                            >
                              {isTesting ? (
                                <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" />
                              ) : (
                                <Send className="mr-1 h-3.5 w-3.5" />
                              )}
                              Test
                            </Button>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon"
                              className="h-7 w-7"
                              aria-label={`Edit ${channel.name}`}
                              onClick={() => openEditDialog(channel)}
                            >
                              <Pencil className="h-3.5 w-3.5" />
                            </Button>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon"
                              className="h-7 w-7 text-destructive hover:text-destructive"
                              aria-label={`Delete ${channel.name}`}
                              onClick={() => setDeleteTarget(channel)}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </Button>
                          </div>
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

      <PanelShell>
        <PanelToolbar className="flex-wrap gap-2">
          <div>
            <p className="text-sm font-medium">Recent Deliveries</p>
            <p className="text-xs text-muted-foreground">
              Last 50 webhook dispatch attempts and HTTP status codes
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={deliveriesQuery.isFetching}
            onClick={() => void deliveriesQuery.refetch()}
          >
            <RefreshCw
              className={cn('mr-1.5 h-3.5 w-3.5', deliveriesQuery.isFetching && 'animate-spin')}
            />
            Refresh
          </Button>
        </PanelToolbar>
        <PanelBody className="p-0">
          {deliveriesQuery.isLoading ? (
            <div className="space-y-2 p-4">
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
            </div>
          ) : deliveries.length === 0 ? (
            <PanelEmpty
              icon={Send}
              title="No deliveries recorded yet"
              description="Send a test alert or wait for a subscribed event to fire."
              className="py-6"
            />
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Status</TableHead>
                    <TableHead>Event</TableHead>
                    <TableHead className="hidden sm:table-cell">Channel</TableHead>
                    <TableHead className="hidden md:table-cell">Details</TableHead>
                    <TableHead className="text-right">Time</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {deliveries.map((delivery) => {
                    const ok =
                      delivery.delivered ??
                      delivery.success ??
                      (typeof delivery.statusCode === 'number' &&
                        delivery.statusCode >= 200 &&
                        delivery.statusCode < 300)
                    return (
                      <TableRow key={delivery.id}>
                        <TableCell className="align-middle">
                          <Badge
                            variant="outline"
                            className={cn(
                              'text-xs tabular-nums',
                              ok
                                ? 'border-emerald-500/35 bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
                                : 'border-destructive/40 bg-destructive/15 text-destructive',
                            )}
                          >
                            {ok ? 'OK' : 'Failed'}
                            {delivery.statusCode ? ` · ${delivery.statusCode}` : ''}
                          </Badge>
                        </TableCell>
                        <TableCell className="align-middle font-mono text-xs">
                          {delivery.event}
                        </TableCell>
                        <TableCell className="hidden align-middle text-xs sm:table-cell">
                          {delivery.channelName || channelNameById.get(delivery.channelId) || delivery.channelId}
                        </TableCell>
                        <TableCell className="hidden max-w-xs truncate align-middle text-xs text-muted-foreground md:table-cell">
                          {delivery.error ? (
                            <span className="text-destructive">{delivery.error}</span>
                          ) : delivery.resourceId ? (
                            <span className="font-mono">{delivery.resourceId}</span>
                          ) : (
                            '-'
                          )}
                        </TableCell>
                        <TableCell className="align-middle text-right text-xs text-muted-foreground tabular-nums">
                          {formatTimestamp(delivery.createdAt)}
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

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[600px]">
          <DialogHeader className="shrink-0">
            <DialogTitle>
              {isEditing ? 'Edit Notification Channel' : 'Create Notification Channel'}
            </DialogTitle>
            <DialogDescription>
              Configure a Discord, Slack, or generic HMAC-signed webhook endpoint for panel alerts.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSubmit} noValidate className="flex min-h-0 flex-1 flex-col overflow-hidden">
            <div className="flex-1 space-y-4 overflow-y-auto py-3 pr-2">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="grid gap-1.5">
                  <Label htmlFor="notif-channel-name">Channel Name</Label>
                  <Input
                    id="notif-channel-name"
                    value={form.name}
                    placeholder="Ops Discord Alerts"
                    onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="notif-channel-type">Channel Type</Label>
                  <Select
                    value={form.type}
                    onValueChange={(value) =>
                      setForm((prev) => ({ ...prev, type: value as NotificationChannelType }))
                    }
                  >
                    <SelectTrigger id="notif-channel-type" className="w-full">
                      <SelectValue placeholder="Select type" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="discord">Discord Webhook</SelectItem>
                      <SelectItem value="slack">Slack Webhook</SelectItem>
                      <SelectItem value="webhook">Generic Webhook</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </div>

              <div className="grid gap-1.5">
                <Label htmlFor="notif-channel-url">Webhook URL</Label>
                <Input
                  id="notif-channel-url"
                  type="url"
                  value={form.url}
                  placeholder={
                    isEditing
                      ? 'Leave blank to keep existing webhook URL'
                      : 'https://discord.com/api/webhooks/...'
                  }
                  onChange={(e) => setForm((prev) => ({ ...prev, url: e.target.value }))}
                />
              </div>

              <div className="grid gap-1.5">
                <Label htmlFor="notif-channel-secret">HMAC Signing Secret (Optional)</Label>
                <Input
                  id="notif-channel-secret"
                  type="password"
                  value={form.secret}
                  placeholder={
                    isEditing && editingChannel?.hasSecret
                      ? 'Saved (leave blank to keep existing secret)'
                      : 'Optional shared secret for X-Aelion-Signature-256'
                  }
                  onChange={(e) => setForm((prev) => ({ ...prev, secret: e.target.value }))}
                />
                {isEditing && editingChannel?.hasSecret && !form.secret && (
                  <label className="flex items-center gap-2 text-xs text-muted-foreground">
                    <Checkbox
                      checked={form.clearSecret}
                      onCheckedChange={(checked) =>
                        setForm((prev) => ({ ...prev, clearSecret: checked === true }))
                      }
                    />
                    Clear saved HMAC secret
                  </label>
                )}
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="grid gap-1.5">
                  <Label htmlFor="notif-min-severity">Minimum Severity</Label>
                  <Select
                    value={form.minSeverity}
                    onValueChange={(value) =>
                      setForm((prev) => ({ ...prev, minSeverity: value as NotificationSeverity }))
                    }
                  >
                    <SelectTrigger id="notif-min-severity" className="w-full">
                      <SelectValue placeholder="Select severity" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="info">Info (All alerts)</SelectItem>
                      <SelectItem value="warning">Warning &amp; Critical</SelectItem>
                      <SelectItem value="critical">Critical Only</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="notif-cooldown">Deduplication Cooldown (sec)</Label>
                  <Input
                    id="notif-cooldown"
                    type="number"
                    min={0}
                    max={86400}
                    value={form.cooldownSec}
                    onChange={(e) => setForm((prev) => ({ ...prev, cooldownSec: e.target.value }))}
                  />
                </div>
              </div>

              <div className="space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <Label>Subscribed Events ({form.events.length})</Label>
                  <div className="flex items-center gap-1.5">
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="h-7 px-2 text-xs"
                      onClick={() =>
                        setForm((prev) => ({
                          ...prev,
                          events: NOTIFICATION_EVENTS.map((ev) => ev.id),
                        }))
                      }
                    >
                      Select all
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="h-7 px-2 text-xs"
                      onClick={() => setForm((prev) => ({ ...prev, events: [] }))}
                    >
                      Clear
                    </Button>
                  </div>
                </div>
                <div className="grid grid-cols-1 gap-2 rounded-md border p-3 sm:grid-cols-2">
                  {NOTIFICATION_EVENTS.map((ev) => {
                    const checked = form.events.includes(ev.id)
                    return (
                      <label
                        key={ev.id}
                        className="flex cursor-pointer items-start gap-2 text-xs"
                      >
                        <Checkbox
                          checked={checked}
                          onCheckedChange={(next) => toggleEvent(ev.id, next === true)}
                        />
                        <span className="leading-tight">
                          <span className="font-medium text-foreground">{ev.label}</span>
                          <span className="block font-mono text-[10px] text-muted-foreground">
                            {ev.id}
                          </span>
                        </span>
                      </label>
                    )
                  })}
                </div>
              </div>

              <div className="flex items-center justify-between rounded-lg border p-3">
                <div>
                  <Label htmlFor="notif-channel-enabled" className="cursor-pointer text-sm">
                    Channel Enabled
                  </Label>
                  <p className="text-xs text-muted-foreground">
                    Pause alert delivery without deleting this channel
                  </p>
                </div>
                <Switch
                  id="notif-channel-enabled"
                  checked={form.enabled}
                  onCheckedChange={(checked) => setForm((prev) => ({ ...prev, enabled: checked }))}
                />
              </div>

              {formError && (
                <p role="alert" className="text-xs text-destructive">
                  {formError}
                </p>
              )}
            </div>

            <DialogFooter className="shrink-0 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={saveMutation.isPending}>
                {saveMutation.isPending ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    Saving...
                  </>
                ) : isEditing ? (
                  'Save Channel'
                ) : (
                  'Create Channel'
                )}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
        title={`Delete channel "${deleteTarget?.name ?? ''}"?`}
        description="Alerts will no longer be delivered to this webhook endpoint."
        confirmLabel="Delete"
        variant="destructive"
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (!deleteTarget) return
          deleteMutation.mutate(deleteTarget.id)
        }}
      />
    </div>
  )
}
