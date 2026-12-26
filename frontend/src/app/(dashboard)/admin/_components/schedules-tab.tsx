'use client'

import { Fragment, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CalendarClock,
  ChevronDown,
  ChevronRight,
  Clock,
  Loader2,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Trash2,
} from 'lucide-react'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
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
  ScheduleActionType,
  ScheduledTask,
  ScheduledTaskPayload,
  ScheduledTaskRun,
  ScheduleTargetType,
} from '@/types/api-responses'

export const CRON_PRESETS: ReadonlyArray<{ label: string; expr: string; description: string }> = [
  { label: 'Hourly', expr: '0 * * * *', description: 'At minute 0 of every hour' },
  { label: 'Every 6h', expr: '0 */6 * * *', description: 'Every 6 hours on the hour' },
  { label: 'Daily 4 AM', expr: '0 4 * * *', description: 'Every day at 04:00' },
  { label: 'Weekly Sun 4 AM', expr: '0 4 * * 0', description: 'Every Sunday at 04:00' },
]

const COMMON_TIMEZONES = [
  'UTC',
  'America/New_York',
  'America/Chicago',
  'America/Los_Angeles',
  'Europe/London',
  'Europe/Berlin',
  'Asia/Tokyo',
  'Australia/Sydney',
]

export function describeCronExpression(expr: string): string {
  const trimmed = expr.trim()
  const preset = CRON_PRESETS.find((p) => p.expr === trimmed)
  if (preset) return preset.description
  const parts = trimmed.split(/\s+/)
  if (parts.length !== 5) return 'Standard 5-field cron (min hour day month weekday)'
  return `Cron: min=${parts[0]}, hr=${parts[1]}, dom=${parts[2]}, mon=${parts[3]}, dow=${parts[4]}`
}

function formatActionLabel(action: ScheduleActionType | string): string {
  switch (action) {
    case 'graceful_restart':
      return 'Graceful Restart'
    case 'console_command':
      return 'Console Command'
    case 'snapshot':
      return 'Snapshot'
    case 'template_rollout':
      return 'Template Rollout'
    case 'plugin_update_check':
      return 'Plugin Update Check'
    default:
      return action
  }
}

function getRunStatusBadgeClass(status: string | null | undefined): string {
  const normalized = (status ?? '').toLowerCase()
  if (normalized === 'completed' || normalized === 'success' || normalized === 'succeeded') {
    return 'border-emerald-500/35 bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
  }
  if (normalized === 'failed' || normalized === 'error') {
    return 'border-destructive/40 bg-destructive/15 text-destructive'
  }
  if (normalized === 'running' || normalized === 'processing') {
    return 'border-primary/35 bg-primary/15 text-primary'
  }
  return 'border-border bg-muted text-muted-foreground'
}

function formatTimestamp(iso?: string | null): string {
  if (!iso) return '-'
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) return iso
  return parsed.toLocaleString()
}

export function formatCompactTimestamp(iso?: string | null): string {
  if (!iso) return '-'
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) return iso
  return new Intl.DateTimeFormat('en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).format(parsed)
}

export function formatRunDuration(durationMs?: number | null): string {
  if (typeof durationMs !== 'number' || !Number.isFinite(durationMs) || durationMs < 0) {
    return '-'
  }
  if (durationMs < 1000) {
    return `${Math.round(durationMs)}ms`
  }
  if (durationMs < 60_000) {
    const seconds = durationMs / 1000
    return `${seconds.toFixed(1).replace(/\.0$/, '')}s`
  }
  const totalSeconds = Math.round(durationMs / 1000)
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  if (hours > 0) {
    return seconds > 0 ? `${hours}h ${minutes}m ${seconds}s` : `${hours}h ${minutes}m`
  }
  return seconds > 0 ? `${minutes}m ${seconds}s` : `${minutes}m`
}

export interface ScheduleTargetLookup {
  servers?: ReadonlyMap<string, string>
  groups?: ReadonlyMap<string, string>
  tags?: ReadonlyMap<string, string>
}

export function formatScheduleTarget(
  targetType: ScheduleTargetType | string,
  targetId: string | null | undefined,
  lookup: ScheduleTargetLookup = {},
): string {
  if (targetType === 'fleet') return 'Fleet'
  const prefix =
    targetType === 'group'
      ? 'Group'
      : targetType === 'server'
        ? 'Server'
        : targetType === 'tag'
          ? 'Tag'
          : targetType
  if (!targetId) return prefix
  const resolved =
    targetType === 'group'
      ? lookup.groups?.get(targetId)
      : targetType === 'server'
        ? lookup.servers?.get(targetId)
        : targetType === 'tag'
          ? lookup.tags?.get(targetId)
          : undefined
  return `${prefix}: ${resolved || targetId}`
}

interface ScheduleFormState {
  name: string
  cronExpr: string
  timezone: string
  targetType: ScheduleTargetType
  targetId: string
  action: ScheduleActionType
  countdownSeconds: string
  message: string
  transferGroupId: string
  command: string
  snapshotDescription: string
  rolloutMode: 'gradual' | 'full'
  autoPrefetch: boolean
  enabled: boolean
}

function createEmptyScheduleForm(): ScheduleFormState {
  return {
    name: '',
    cronExpr: '0 4 * * *',
    timezone: 'UTC',
    targetType: 'group',
    targetId: '',
    action: 'graceful_restart',
    countdownSeconds: '30',
    message: 'Scheduled maintenance restart in progress.',
    transferGroupId: '',
    command: '',
    snapshotDescription: 'Scheduled snapshot',
    rolloutMode: 'gradual',
    autoPrefetch: false,
    enabled: true,
  }
}

function formFromTask(task: ScheduledTask): ScheduleFormState {
  const payload = (task.payload ?? {}) as Record<string, unknown>
  return {
    name: task.name ?? '',
    cronExpr: task.cronExpr ?? '0 4 * * *',
    timezone: task.timezone || 'UTC',
    targetType: task.targetType ?? 'fleet',
    targetId: task.targetId ?? '',
    action: task.action ?? 'graceful_restart',
    countdownSeconds: String(payload.countdownSeconds ?? 30),
    message: typeof payload.message === 'string' ? payload.message : '',
    transferGroupId: typeof payload.transferGroupId === 'string' ? payload.transferGroupId : '',
    command: typeof payload.command === 'string' ? payload.command : '',
    snapshotDescription: typeof payload.description === 'string' ? payload.description : '',
    rolloutMode: payload.mode === 'full' ? 'full' : 'gradual',
    autoPrefetch: Boolean(payload.autoPrefetch),
    enabled: task.enabled ?? true,
  }
}

function buildActionPayload(form: ScheduleFormState): Record<string, unknown> {
  switch (form.action) {
    case 'graceful_restart': {
      const countdown = Math.max(0, Math.round(Number(form.countdownSeconds) || 30))
      const out: Record<string, unknown> = { countdownSeconds: countdown }
      if (form.message.trim()) out.message = form.message.trim()
      if (form.transferGroupId.trim()) out.transferGroupId = form.transferGroupId.trim()
      return out
    }
    case 'console_command':
      return { command: form.command.trim() }
    case 'snapshot':
      return form.snapshotDescription.trim()
        ? { description: form.snapshotDescription.trim() }
        : {}
    case 'template_rollout':
      return { mode: form.rolloutMode }
    case 'plugin_update_check':
      return { autoPrefetch: form.autoPrefetch }
    default:
      return {}
  }
}

interface EntityOption {
  id: string
  name: string
}

function TaskRunsPanel({ taskId }: { taskId: string }) {
  const runsQuery = useQuery({
    queryKey: ['schedules', taskId, 'runs'],
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get(`/api/schedules/${encodeURIComponent(taskId)}/runs?limit=25`)
        const raw = response.data?.data
        return Array.isArray(raw) ? (raw as ScheduledTaskRun[]) : []
      } catch (error: unknown) {
        const status = (error as { response?: { status?: number } })?.response?.status
        if (status === 404) return []
        throw error
      }
    },
  })

  if (runsQuery.isLoading) {
    return (
      <div className="space-y-1.5 p-3">
        <Skeleton className="h-6 w-full" />
        <Skeleton className="h-6 w-full" />
      </div>
    )
  }

  const runs = runsQuery.data ?? []
  if (runs.length === 0) {
    return (
      <p className="px-4 py-3 text-xs text-muted-foreground">
        No execution history recorded for this schedule yet.
      </p>
    )
  }

  return (
    <div className="overflow-x-auto px-4 py-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Status</TableHead>
            <TableHead>Started</TableHead>
            <TableHead className="hidden sm:table-cell">Duration</TableHead>
            <TableHead>Output / Error</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {runs.map((run) => (
            <TableRow key={run.id}>
              <TableCell className="py-2 align-middle">
                <Badge
                  variant="outline"
                  className={cn('text-[11px] capitalize', getRunStatusBadgeClass(run.status))}
                >
                  {run.status}
                </Badge>
              </TableCell>
              <TableCell
                className="py-2 align-middle text-xs text-muted-foreground tabular-nums"
                title={formatTimestamp(run.startedAt)}
              >
                {formatCompactTimestamp(run.startedAt)}
              </TableCell>
              <TableCell className="hidden py-2 align-middle text-xs text-muted-foreground tabular-nums sm:table-cell">
                {formatRunDuration(run.durationMs)}
              </TableCell>
              <TableCell className="max-w-md truncate py-2 align-middle text-xs">
                {run.error ? (
                  <span className="text-destructive">{run.error}</span>
                ) : (
                  <span className="text-muted-foreground">{run.output || '-'}</span>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

interface SchedulesTabProps {
  enabled: boolean
}

export function SchedulesTab({ enabled }: SchedulesTabProps) {
  const queryClient = useQueryClient()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingTask, setEditingTask] = useState<ScheduledTask | null>(null)
  const [form, setForm] = useState<ScheduleFormState>(() => createEmptyScheduleForm())
  const [formError, setFormError] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<ScheduledTask | null>(null)
  const [expandedTaskId, setExpandedTaskId] = useState<string | null>(null)
  const [runningTaskId, setRunningTaskId] = useState<string | null>(null)

  const schedulesQuery = useQuery({
    queryKey: ['schedules'],
    enabled,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get('/api/schedules')
        const raw = response.data?.data
        return Array.isArray(raw) ? (raw as ScheduledTask[]) : []
      } catch (error: unknown) {
        const status = (error as { response?: { status?: number } })?.response?.status
        if (status === 404) return []
        throw error
      }
    },
  })

  const tasks = useMemo(() => schedulesQuery.data ?? [], [schedulesQuery.data])
  const needsServers =
    dialogOpen || tasks.some((task) => task.targetType === 'server' && Boolean(task.targetId))
  const needsGroups =
    dialogOpen || tasks.some((task) => task.targetType === 'group' && Boolean(task.targetId))
  const needsTags =
    dialogOpen || tasks.some((task) => task.targetType === 'tag' && Boolean(task.targetId))

  const serversQuery = useQuery({
    queryKey: ['servers', 'schedule-targets'],
    enabled: enabled && needsServers,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get('/api/servers')
        const raw = response.data?.data
        return Array.isArray(raw) ? (raw as EntityOption[]) : []
      } catch {
        return []
      }
    },
  })

  const groupsQuery = useQuery({
    queryKey: ['groups', 'schedule-targets'],
    enabled: enabled && needsGroups,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get('/api/groups')
        const raw = response.data?.data
        return Array.isArray(raw) ? (raw as EntityOption[]) : []
      } catch {
        return []
      }
    },
  })

  const tagsQuery = useQuery({
    queryKey: ['tags', 'schedule-targets'],
    enabled: enabled && needsTags,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get('/api/tags')
        const raw = response.data?.data
        return Array.isArray(raw) ? (raw as EntityOption[]) : []
      } catch {
        return []
      }
    },
  })

  const targetLookup = useMemo<ScheduleTargetLookup>(() => {
    const toMap = (items?: EntityOption[]) => {
      const map = new Map<string, string>()
      for (const item of items ?? []) {
        if (item.id && item.name) map.set(item.id, item.name)
      }
      return map
    }
    return {
      servers: toMap(serversQuery.data),
      groups: toMap(groupsQuery.data),
      tags: toMap(tagsQuery.data),
    }
  }, [serversQuery.data, groupsQuery.data, tagsQuery.data])

  const saveMutation = useMutation({
    mutationFn: async ({
      id,
      payload,
    }: {
      id: string | null
      payload: ScheduledTaskPayload
    }) => {
      if (id) {
        const response = await api.patch(`/api/schedules/${encodeURIComponent(id)}`, payload)
        return response.data?.data as ScheduledTask
      }
      const response = await api.post('/api/schedules', payload)
      return response.data?.data as ScheduledTask
    },
    onSuccess: (_data, variables) => {
      toast.success(variables.id ? 'Schedule updated' : 'Schedule created')
      setDialogOpen(false)
      setEditingTask(null)
      setFormError(null)
      void queryClient.invalidateQueries({ queryKey: ['schedules'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to save schedule'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: async (taskId: string) => {
      await api.delete(`/api/schedules/${encodeURIComponent(taskId)}`)
    },
    onSuccess: (_data, taskId) => {
      toast.success('Schedule deleted')
      setDeleteTarget(null)
      if (expandedTaskId === taskId) setExpandedTaskId(null)
      void queryClient.invalidateQueries({ queryKey: ['schedules'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete schedule'))
    },
  })

  const runNowMutation = useMutation({
    mutationFn: async (taskId: string) => {
      setRunningTaskId(taskId)
      const response = await api.post(`/api/schedules/${encodeURIComponent(taskId)}/run`)
      return response.data?.data
    },
    onSuccess: (_data, taskId) => {
      toast.success('Scheduled task triggered')
      setExpandedTaskId(taskId)
      void queryClient.invalidateQueries({ queryKey: ['schedules'] })
      void queryClient.invalidateQueries({ queryKey: ['schedules', taskId, 'runs'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to trigger schedule'))
    },
    onSettled: () => {
      setRunningTaskId(null)
    },
  })

  const targetOptions = useMemo(() => {
    if (form.targetType === 'server') return serversQuery.data ?? []
    if (form.targetType === 'group') return groupsQuery.data ?? []
    if (form.targetType === 'tag') return tagsQuery.data ?? []
    return []
  }, [form.targetType, serversQuery.data, groupsQuery.data, tagsQuery.data])

  const openCreateDialog = () => {
    setEditingTask(null)
    setForm(createEmptyScheduleForm())
    setFormError(null)
    setDialogOpen(true)
  }

  const openEditDialog = (task: ScheduledTask) => {
    setEditingTask(task)
    setForm(formFromTask(task))
    setFormError(null)
    setDialogOpen(true)
  }

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!form.name.trim()) {
      setFormError('Task name is required.')
      return
    }
    const cronFields = form.cronExpr.trim().split(/\s+/)
    if (cronFields.length !== 5) {
      setFormError('Cron expression must have 5 space-separated fields (e.g. "0 4 * * *").')
      return
    }
    if (form.targetType !== 'fleet' && !form.targetId.trim()) {
      setFormError(`Select or enter a target ${form.targetType}.`)
      return
    }
    if (form.action === 'console_command' && !form.command.trim()) {
      setFormError('Console command is required.')
      return
    }

    const payload: ScheduledTaskPayload = {
      name: form.name.trim(),
      cronExpr: form.cronExpr.trim(),
      timezone: form.timezone.trim() || 'UTC',
      targetType: form.targetType,
      targetId: form.targetType === 'fleet' ? null : form.targetId.trim(),
      action: form.action,
      payload: buildActionPayload(form),
      enabled: form.enabled,
    }
    setFormError(null)
    saveMutation.mutate({ id: editingTask?.id ?? null, payload })
  }

  if (!enabled) {
    return null
  }

  if (schedulesQuery.isLoading) {
    return (
      <div className="space-y-3">
        <h2 className="sr-only">Scheduled Tasks</h2>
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

  const isEditing = Boolean(editingTask)
  const timezoneChoices = COMMON_TIMEZONES.includes(form.timezone)
    ? COMMON_TIMEZONES
    : [form.timezone, ...COMMON_TIMEZONES]

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Scheduled Tasks</h2>

      <PanelShell>
        <PanelToolbar className="flex-wrap gap-2">
          <div className="flex items-center gap-2">
            <CalendarClock className="h-4 w-4 text-muted-foreground" />
            <p className="text-sm font-medium">Scheduled Tasks &amp; Cron Jobs</p>
            {tasks.length > 0 && (
              <Badge variant="secondary" className="text-xs font-normal">
                {tasks.length}
              </Badge>
            )}
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={schedulesQuery.isFetching}
              onClick={() => void schedulesQuery.refetch()}
            >
              <RefreshCw
                className={cn('mr-1.5 h-3.5 w-3.5', schedulesQuery.isFetching && 'animate-spin')}
              />
              Refresh
            </Button>
            <Button type="button" size="sm" onClick={openCreateDialog}>
              <Plus className="mr-1.5 h-3.5 w-3.5" />
              New Schedule
            </Button>
          </div>
        </PanelToolbar>
        <PanelBody className="p-0">
          {schedulesQuery.isError ? (
            <PanelEmpty
              icon={CalendarClock}
              title="Schedules unavailable"
              description="Unable to load scheduled tasks from the panel API."
              action={
                <Button variant="outline" size="sm" onClick={() => void schedulesQuery.refetch()}>
                  Retry
                </Button>
              }
            />
          ) : tasks.length === 0 ? (
            <PanelEmpty
              icon={CalendarClock}
              title="No scheduled tasks configured"
              description="Automate graceful restarts, console commands, snapshots, rollouts, and plugin update checks."
              action={
                <Button size="sm" onClick={openCreateDialog}>
                  <Plus className="mr-1.5 h-3.5 w-3.5" />
                  Create your first schedule
                </Button>
              }
            />
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-8 px-1.5"></TableHead>
                    <TableHead className="px-2.5">Task</TableHead>
                    <TableHead className="hidden px-2.5 2xl:table-cell">Cron &amp; Timezone</TableHead>
                    <TableHead className="hidden px-2.5 md:table-cell">Target &amp; Action</TableHead>
                    <TableHead className="hidden px-2.5 sm:table-cell">Last / Next Run</TableHead>
                    <TableHead className="px-2.5 text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {tasks.map((task) => {
                    const isExpanded = expandedTaskId === task.id
                    const isRunning = runningTaskId === task.id && runNowMutation.isPending
                    const targetLabel = formatScheduleTarget(
                      task.targetType,
                      task.targetId,
                      targetLookup,
                    )
                    return (
                      <Fragment key={task.id}>
                        <TableRow>
                          <TableCell className="px-1.5 align-middle">
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon"
                              className="h-7 w-7"
                              aria-label={`${isExpanded ? 'Hide' : 'Show'} run history for ${task.name}`}
                              onClick={() => setExpandedTaskId(isExpanded ? null : task.id)}
                            >
                              {isExpanded ? (
                                <ChevronDown className="h-4 w-4" />
                              ) : (
                                <ChevronRight className="h-4 w-4" />
                              )}
                            </Button>
                          </TableCell>
                          <TableCell className="h-auto whitespace-normal px-2.5 py-2.5 align-middle">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="text-sm font-medium">{task.name}</span>
                              <Badge
                                variant="outline"
                                className={cn(
                                  'text-[11px]',
                                  task.enabled
                                    ? 'border-emerald-500/35 bg-emerald-500/15 text-emerald-800 dark:text-emerald-300'
                                    : 'border-border bg-muted text-muted-foreground',
                                )}
                              >
                                {task.enabled ? 'Enabled' : 'Paused'}
                              </Badge>
                              {task.lastStatus && (
                                <Badge
                                  variant="outline"
                                  className={cn(
                                    'text-[11px] capitalize',
                                    getRunStatusBadgeClass(task.lastStatus),
                                  )}
                                >
                                  {task.lastStatus}
                                </Badge>
                              )}
                            </div>
                            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] text-muted-foreground 2xl:hidden">
                              <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px] text-foreground">
                                {task.cronExpr}
                              </code>
                              <span>{task.timezone || 'UTC'}</span>
                            </div>
                            {task.lastError && (
                              <p className="mt-0.5 max-w-[220px] truncate text-xs text-destructive" title={task.lastError}>
                                {task.lastError}
                              </p>
                            )}
                          </TableCell>
                          <TableCell className="hidden px-2.5 align-middle 2xl:table-cell">
                            <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">
                              {task.cronExpr}
                            </code>
                            <p className="mt-0.5 text-[11px] text-muted-foreground">
                              {task.timezone || 'UTC'}
                            </p>
                          </TableCell>
                          <TableCell className="hidden px-2.5 align-middle md:table-cell">
                            <div className="space-y-1">
                              <Badge variant="outline" className="text-xs">
                                {formatActionLabel(task.action)}
                              </Badge>
                              <p
                                className="max-w-[180px] truncate text-xs text-muted-foreground"
                                title={targetLabel}
                              >
                                {targetLabel}
                              </p>
                            </div>
                          </TableCell>
                          <TableCell className="hidden px-2.5 align-middle text-xs text-muted-foreground sm:table-cell">
                            <div className="space-y-0.5 tabular-nums">
                              <p title={formatTimestamp(task.nextRunAt)}>
                                Next: {formatCompactTimestamp(task.nextRunAt)}
                              </p>
                              <p title={formatTimestamp(task.lastRunAt)}>
                                Last: {formatCompactTimestamp(task.lastRunAt)}
                              </p>
                            </div>
                          </TableCell>
                          <TableCell className="px-2.5 align-middle text-right">
                            <div className="flex items-center justify-end gap-1">
                              <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                className="h-7 px-2.5 text-xs"
                                aria-label="Run now"
                                title="Run now"
                                disabled={runNowMutation.isPending}
                                onClick={() => runNowMutation.mutate(task.id)}
                              >
                                {isRunning ? (
                                  <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" />
                                ) : (
                                  <Play className="mr-1 h-3.5 w-3.5" />
                                )}
                                Run
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                className="h-7 w-7"
                                aria-label={`Edit ${task.name}`}
                                onClick={() => openEditDialog(task)}
                              >
                                <Pencil className="h-3.5 w-3.5" />
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                className="h-7 w-7 text-destructive hover:text-destructive"
                                aria-label={`Delete ${task.name}`}
                                onClick={() => setDeleteTarget(task)}
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                              </Button>
                            </div>
                          </TableCell>
                        </TableRow>
                        {isExpanded && (
                          <TableRow className="bg-muted/20 hover:bg-muted/20">
                            <TableCell colSpan={6} className="p-0">
                              <TaskRunsPanel taskId={task.id} />
                            </TableCell>
                          </TableRow>
                        )}
                      </Fragment>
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
            <DialogTitle>{isEditing ? 'Edit Scheduled Task' : 'Create Scheduled Task'}</DialogTitle>
            <DialogDescription>
              Schedule automated maintenance actions on servers, groups, tags, or the entire fleet.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
            <div className="flex-1 space-y-4 overflow-y-auto py-3 pr-2">
              <div className="grid gap-1.5">
                <Label htmlFor="schedule-name">Task Name</Label>
                <Input
                  id="schedule-name"
                  value={form.name}
                  placeholder="Nightly Lobby Graceful Restart"
                  onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                />
              </div>

              <div className="space-y-2">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div className="grid gap-1.5">
                    <Label htmlFor="schedule-cron">Cron Expression (5 fields)</Label>
                    <Input
                      id="schedule-cron"
                      value={form.cronExpr}
                      className="font-mono"
                      placeholder="0 4 * * *"
                      onChange={(e) => setForm((prev) => ({ ...prev, cronExpr: e.target.value }))}
                    />
                  </div>
                  <div className="grid gap-1.5">
                    <Label htmlFor="schedule-timezone">Timezone</Label>
                    <Select
                      value={form.timezone}
                      onValueChange={(value) => setForm((prev) => ({ ...prev, timezone: value }))}
                    >
                      <SelectTrigger id="schedule-timezone" className="w-full">
                        <SelectValue placeholder="Select timezone" />
                      </SelectTrigger>
                      <SelectContent>
                        {timezoneChoices.map((tz) => (
                          <SelectItem key={tz} value={tz}>
                            {tz}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                    <Clock className="h-3 w-3" />
                    Presets:
                  </span>
                  {CRON_PRESETS.map((preset) => (
                    <Button
                      key={preset.expr}
                      type="button"
                      variant={form.cronExpr.trim() === preset.expr ? 'secondary' : 'outline'}
                      size="sm"
                      className="h-6 px-2 text-xs"
                      onClick={() => setForm((prev) => ({ ...prev, cronExpr: preset.expr }))}
                    >
                      {preset.label}
                    </Button>
                  ))}
                </div>
                <p className="text-xs text-muted-foreground">
                  {describeCronExpression(form.cronExpr)}
                </p>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="grid gap-1.5">
                  <Label htmlFor="schedule-target-type">Target Scope</Label>
                  <Select
                    value={form.targetType}
                    onValueChange={(value) =>
                      setForm((prev) => ({
                        ...prev,
                        targetType: value as ScheduleTargetType,
                        targetId: '',
                      }))
                    }
                  >
                    <SelectTrigger id="schedule-target-type" className="w-full">
                      <SelectValue placeholder="Select target type" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="server">Server</SelectItem>
                      <SelectItem value="group">Group</SelectItem>
                      <SelectItem value="tag">Tag</SelectItem>
                      <SelectItem value="fleet">Entire Fleet</SelectItem>
                    </SelectContent>
                  </Select>
                </div>

                {form.targetType !== 'fleet' && (
                  <div className="grid gap-1.5">
                    <Label htmlFor="schedule-target-id" className="capitalize">
                      Target {form.targetType}
                    </Label>
                    {targetOptions.length > 0 ? (
                      <Select
                        value={form.targetId}
                        onValueChange={(value) => setForm((prev) => ({ ...prev, targetId: value }))}
                      >
                        <SelectTrigger id="schedule-target-id" className="w-full">
                          <SelectValue placeholder={`Select ${form.targetType}`} />
                        </SelectTrigger>
                        <SelectContent>
                          {targetOptions.map((opt) => (
                            <SelectItem key={opt.id} value={opt.id}>
                              {opt.name}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    ) : (
                      <Input
                        id="schedule-target-id"
                        value={form.targetId}
                        placeholder={`Enter ${form.targetType} ID`}
                        onChange={(e) => setForm((prev) => ({ ...prev, targetId: e.target.value }))}
                      />
                    )}
                  </div>
                )}
              </div>

              <div className="grid gap-1.5">
                <Label htmlFor="schedule-action">Action</Label>
                <Select
                  value={form.action}
                  onValueChange={(value) =>
                    setForm((prev) => ({ ...prev, action: value as ScheduleActionType }))
                  }
                >
                  <SelectTrigger id="schedule-action" className="w-full">
                    <SelectValue placeholder="Select action" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="graceful_restart">Graceful Restart</SelectItem>
                    <SelectItem value="console_command">Console Command</SelectItem>
                    <SelectItem value="snapshot">Snapshot</SelectItem>
                    <SelectItem value="template_rollout">Template Rollout</SelectItem>
                    <SelectItem value="plugin_update_check">Plugin Update Check</SelectItem>
                  </SelectContent>
                </Select>
              </div>

              {form.action === 'graceful_restart' && (
                <div className="space-y-3 rounded-md border bg-muted/20 p-3">
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div className="grid gap-1.5">
                      <Label htmlFor="schedule-countdown">Countdown (seconds)</Label>
                      <Input
                        id="schedule-countdown"
                        type="number"
                        min={0}
                        max={600}
                        value={form.countdownSeconds}
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, countdownSeconds: e.target.value }))
                        }
                      />
                    </div>
                    <div className="grid gap-1.5">
                      <Label htmlFor="schedule-transfer-group">Transfer Group ID (Optional)</Label>
                      <Input
                        id="schedule-transfer-group"
                        value={form.transferGroupId}
                        placeholder="Default fallback lobby"
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, transferGroupId: e.target.value }))
                        }
                      />
                    </div>
                  </div>
                  <div className="grid gap-1.5">
                    <Label htmlFor="schedule-broadcast-msg">Broadcast Message (Optional)</Label>
                    <Input
                      id="schedule-broadcast-msg"
                      value={form.message}
                      placeholder="Server restarting shortly..."
                      onChange={(e) => setForm((prev) => ({ ...prev, message: e.target.value }))}
                    />
                  </div>
                </div>
              )}

              {form.action === 'console_command' && (
                <div className="grid gap-1.5 rounded-md border bg-muted/20 p-3">
                  <Label htmlFor="schedule-console-cmd">Console Command</Label>
                  <Input
                    id="schedule-console-cmd"
                    value={form.command}
                    className="font-mono"
                    placeholder="save-all"
                    onChange={(e) => setForm((prev) => ({ ...prev, command: e.target.value }))}
                  />
                </div>
              )}

              {form.action === 'snapshot' && (
                <div className="grid gap-1.5 rounded-md border bg-muted/20 p-3">
                  <Label htmlFor="schedule-snapshot-desc">Snapshot Description (Optional)</Label>
                  <Input
                    id="schedule-snapshot-desc"
                    value={form.snapshotDescription}
                    placeholder="Automated scheduled backup"
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, snapshotDescription: e.target.value }))
                    }
                  />
                </div>
              )}

              {form.action === 'template_rollout' && (
                <div className="grid gap-1.5 rounded-md border bg-muted/20 p-3">
                  <Label htmlFor="schedule-rollout-mode">Rollout Strategy</Label>
                  <Select
                    value={form.rolloutMode}
                    onValueChange={(value) =>
                      setForm((prev) => ({ ...prev, rolloutMode: value as 'gradual' | 'full' }))
                    }
                  >
                    <SelectTrigger id="schedule-rollout-mode" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="gradual">Gradual (Surge &amp; Drain)</SelectItem>
                      <SelectItem value="full">Full Rollout</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              )}

              {form.action === 'plugin_update_check' && (
                <div className="flex items-center justify-between rounded-md border bg-muted/20 p-3">
                  <div>
                    <Label htmlFor="schedule-auto-prefetch" className="cursor-pointer text-xs">
                      Auto-prefetch updates
                    </Label>
                    <p className="text-xs text-muted-foreground">
                      Download new JAR artifacts into panel cache automatically
                    </p>
                  </div>
                  <Switch
                    id="schedule-auto-prefetch"
                    checked={form.autoPrefetch}
                    onCheckedChange={(checked) =>
                      setForm((prev) => ({ ...prev, autoPrefetch: checked }))
                    }
                  />
                </div>
              )}

              <div className="flex items-center justify-between rounded-lg border p-3">
                <div>
                  <Label htmlFor="schedule-enabled" className="cursor-pointer text-sm">
                    Schedule Enabled
                  </Label>
                  <p className="text-xs text-muted-foreground">
                    Enable automatic execution on the configured cron cadence
                  </p>
                </div>
                <Switch
                  id="schedule-enabled"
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
                  'Save Schedule'
                ) : (
                  'Create Schedule'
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
        title={`Delete schedule "${deleteTarget?.name ?? ''}"?`}
        description="This removes the scheduled task and stops future automated runs."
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
