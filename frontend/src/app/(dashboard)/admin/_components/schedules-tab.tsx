'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CalendarClock,
  ChevronDown,
  ChevronRight,
  Clock,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { cn } from '@/lib/utils'
import {
  ActionButton,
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
  type StatusTone,
} from '@/ui'
import type {
  ScheduleActionType,
  ScheduledTask,
  ScheduledTaskPayload,
  ScheduledTaskRun,
  ScheduleTargetType,
} from '@/types/api-responses'
import { AdminPanel, AdminPanelBody, AdminPanelHeader, formatAdminError } from './admin-surface'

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

const TARGET_TYPE_OPTIONS = [
  { value: 'server', label: 'Server' },
  { value: 'group', label: 'Group' },
  { value: 'tag', label: 'Tag' },
  { value: 'fleet', label: 'Entire fleet' },
] as const

const ACTION_OPTIONS = [
  { value: 'graceful_restart', label: 'Graceful Restart' },
  { value: 'console_command', label: 'Console Command' },
  { value: 'snapshot', label: 'Snapshot' },
  { value: 'template_rollout', label: 'Template Rollout' },
  { value: 'plugin_update_check', label: 'Plugin Update Check' },
] as const

const ROLLOUT_MODE_OPTIONS = [
  { value: 'gradual', label: 'Gradual (Surge and drain)' },
  { value: 'full', label: 'Full rollout' },
] as const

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

function getRunStatusTone(status: string | null | undefined): StatusTone {
  const normalized = (status ?? '').toLowerCase()
  if (normalized === 'completed' || normalized === 'success' || normalized === 'succeeded') {
    return 'live'
  }
  if (normalized === 'failed' || normalized === 'error') {
    return 'fault'
  }
  if (normalized === 'running' || normalized === 'processing') {
    return 'active'
  }
  return 'neutral'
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
    message: 'Scheduled maintenance restart in progress',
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

function TaskRunsPanel({ taskId, taskName }: { taskId: string; taskName: string }) {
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

  const runColumns = useMemo<LedgerColumn<ScheduledTaskRun>[]>(
    () => [
      {
        id: 'status',
        header: 'Status',
        render: (run) => (
          <StatusMark tone={getRunStatusTone(run.status)} variant="tag" label={run.status} />
        ),
      },
      {
        id: 'started',
        header: 'Started',
        numeric: true,
        render: (run) => (
          <span
            title={formatDateTime(run.startedAt, { includeSeconds: true })}
            className="text-[0.75rem] text-[var(--ae-text-muted)]"
          >
            {formatCompactTimestamp(run.startedAt)}
          </span>
        ),
      },
      {
        id: 'duration',
        header: 'Duration',
        numeric: true,
        render: (run) => (
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {formatRunDuration(run.durationMs)}
          </span>
        ),
      },
      {
        id: 'output',
        header: 'Output or error',
        className: 'max-w-md',
        render: (run) =>
          run.error ? (
            <span className="block truncate text-[0.75rem] text-[var(--ae-status-fault)]">
              {run.error}
            </span>
          ) : (
            <span className="block truncate text-[0.75rem] text-[var(--ae-text-secondary)]">
              {run.output || '—'}
            </span>
          ),
      },
    ],
    [],
  )

  return (
    <AdminPanel>
      <AdminPanelHeader
        icon={Clock}
        title={`Execution history: ${taskName}`}
        description="Latest 25 runs for the selected schedule"
      />
      <AdminPanelBody className="p-0">
        {runsQuery.isLoading ? (
          <div className="space-y-2 p-4">
            <SkeletonBlock className="h-7 w-full" />
            <SkeletonBlock className="h-7 w-full" />
          </div>
        ) : (
          <LedgerTable
            rows={runsQuery.data ?? []}
            columns={runColumns}
            getRowKey={(run) => run.id}
            getRowStatus={(run): LedgerRowStatus => {
              const tone = getRunStatusTone(run.status)
              return tone === 'neutral' ? 'muted' : tone
            }}
            getRowDegradedLabel={() => undefined}
            caption={`Execution history for ${taskName}`}
            className="rounded-none border-0"
            emptyState={
              <p className="px-4 py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                No execution history recorded for this schedule yet.
              </p>
            }
          />
        )}
      </AdminPanelBody>
    </AdminPanel>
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
      toast.error(formatAdminError(error, 'Failed to save schedule'))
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
      toast.error(formatAdminError(error, 'Failed to delete schedule'))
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
      toast.error(formatAdminError(error, 'Failed to trigger schedule'))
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

  const taskColumns = useMemo<LedgerColumn<ScheduledTask>[]>(
    () => [
      {
        id: 'task',
        header: 'Task',
        render: (task) => {
          const isExpanded = expandedTaskId === task.id
          return (
            <div className="flex items-start gap-2">
              <ActionButton
                variant="ghost"
                size="icon"
                className="mt-0.5 h-6 w-6 shrink-0"
                aria-label={`${isExpanded ? 'Hide' : 'Show'} run history for ${task.name}`}
                aria-expanded={isExpanded}
                onClick={() => setExpandedTaskId(isExpanded ? null : task.id)}
              >
                {isExpanded ? (
                  <ChevronDown size={14} strokeWidth={1.5} aria-hidden="true" />
                ) : (
                  <ChevronRight size={14} strokeWidth={1.5} aria-hidden="true" />
                )}
              </ActionButton>
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="font-medium text-[var(--ae-text-primary)]">{task.name}</span>
                  <StatusMark
                    tone={task.enabled ? 'live' : 'neutral'}
                    variant="tag"
                    label={task.enabled ? 'Enabled' : 'Paused'}
                  />
                  {task.lastStatus ? (
                    <StatusMark
                      tone={getRunStatusTone(task.lastStatus)}
                      variant="tag"
                      label={task.lastStatus}
                    />
                  ) : null}
                </div>
                <div className="flex flex-wrap items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
                  <Tag tone="mono">{task.cronExpr}</Tag>
                  <span>{task.timezone || 'UTC'}</span>
                </div>
                {task.lastError ? (
                  <p
                    className="max-w-[260px] truncate text-[0.75rem] text-[var(--ae-status-fault)]"
                    title={task.lastError}
                  >
                    {task.lastError}
                  </p>
                ) : null}
              </div>
            </div>
          )
        },
      },
      {
        id: 'target',
        header: 'Target and action',
        render: (task) => {
          const targetLabel = formatScheduleTarget(task.targetType, task.targetId, targetLookup)
          return (
            <div className="space-y-1">
              <Tag tone="neutral">{formatActionLabel(task.action)}</Tag>
              <p
                className="max-w-[200px] truncate text-[0.75rem] text-[var(--ae-text-muted)]"
                title={targetLabel}
              >
                {targetLabel}
              </p>
            </div>
          )
        },
      },
      {
        id: 'schedule',
        header: 'Next / last run',
        numeric: true,
        render: (task) => (
          <div className="space-y-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            <p title={formatDateTime(task.nextRunAt, { includeSeconds: true })}>
              Next: {formatCompactTimestamp(task.nextRunAt)}
            </p>
            <p title={formatDateTime(task.lastRunAt, { includeSeconds: true })}>
              Last: {formatCompactTimestamp(task.lastRunAt)}
            </p>
          </div>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        render: (task) => {
          const isRunning = runningTaskId === task.id && runNowMutation.isPending
          return (
            <div className="inline-flex items-center justify-end gap-1">
              <ActionButton
                variant="outline"
                size="sm"
                aria-label="Run now"
                title="Run now"
                loading={isRunning}
                disabled={runNowMutation.isPending}
                leadingIcon={<Play size={13} strokeWidth={1.5} />}
                onClick={() => runNowMutation.mutate(task.id)}
              >
                Run
              </ActionButton>
              <ActionButton
                variant="ghost"
                size="icon"
                className="h-7 w-7"
                aria-label={`Edit ${task.name}`}
                onClick={() => openEditDialog(task)}
              >
                <Pencil size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
              <ActionButton
                variant="ghost"
                size="icon"
                className="h-7 w-7 hover:text-[var(--ae-status-fault)]"
                aria-label={`Delete ${task.name}`}
                onClick={() => setDeleteTarget(task)}
              >
                <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            </div>
          )
        },
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [expandedTaskId, runningTaskId, runNowMutation.isPending, targetLookup],
  )

  if (!enabled) {
    return null
  }

  if (schedulesQuery.isLoading) {
    return (
      <div className="space-y-4">
        <h2 className="sr-only">Scheduled Tasks</h2>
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

  const isEditing = Boolean(editingTask)
  const timezoneChoices = COMMON_TIMEZONES.includes(form.timezone)
    ? COMMON_TIMEZONES
    : [form.timezone, ...COMMON_TIMEZONES]
  const expandedTask = tasks.find((t) => t.id === expandedTaskId) ?? null

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Scheduled Tasks</h2>

      <AdminPanel>
        <AdminPanelHeader
          icon={CalendarClock}
          title="Scheduled tasks and cron jobs"
          badge={tasks.length > 0 ? <Tag tone="mono">{tasks.length}</Tag> : undefined}
          actions={
            <>
              <ActionButton
                variant="outline"
                size="sm"
                disabled={schedulesQuery.isFetching}
                leadingIcon={
                  <RefreshCw
                    size={14}
                    strokeWidth={1.5}
                    className={cn(schedulesQuery.isFetching ? 'animate-spin' : undefined)}
                  />
                }
                onClick={() => void schedulesQuery.refetch()}
              >
                Refresh
              </ActionButton>
              <ActionButton
                variant="primary"
                size="sm"
                leadingIcon={<Plus size={14} strokeWidth={1.5} />}
                onClick={openCreateDialog}
              >
                New Schedule
              </ActionButton>
            </>
          }
        />
        <AdminPanelBody className="p-0">
          {schedulesQuery.isError ? (
            <EmptyView
              icon={CalendarClock}
              title="Schedules unavailable"
              description="Unable to load scheduled tasks from the panel API"
              className="rounded-none border-0 py-8"
              action={
                <ActionButton
                  variant="outline"
                  size="sm"
                  onClick={() => void schedulesQuery.refetch()}
                >
                  Retry
                </ActionButton>
              }
            />
          ) : (
            <LedgerTable
              rows={tasks}
              columns={taskColumns}
              getRowKey={(task) => task.id}
              selectedRowKey={expandedTaskId}
              getRowStatus={(task): LedgerRowStatus => {
                if (task.lastStatus?.toLowerCase() === 'failed') return 'fault'
                return task.enabled ? 'live' : 'muted'
              }}
              getRowDegradedLabel={() => undefined}
              caption="Scheduled tasks"
              className="rounded-none border-0"
              emptyState={
                <EmptyView
                  icon={CalendarClock}
                  title="No scheduled tasks configured"
                  description="Automate graceful restarts, console commands, snapshots, rollouts, and plugin update checks"
                  className="rounded-none border-0 py-8"
                  action={
                    <ActionButton
                      variant="primary"
                      size="sm"
                      leadingIcon={<Plus size={14} strokeWidth={1.5} />}
                      onClick={openCreateDialog}
                    >
                      Create your first schedule
                    </ActionButton>
                  }
                />
              }
            />
          )}
        </AdminPanelBody>
      </AdminPanel>

      {expandedTask ? (
        <TaskRunsPanel taskId={expandedTask.id} taskName={expandedTask.name} />
      ) : null}

      <VantageModal
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        size="lg"
        title={isEditing ? 'Edit Scheduled Task' : 'Create Scheduled Task'}
        description="Schedule automated maintenance actions on servers, groups, tags, or the entire fleet"
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setDialogOpen(false)}>
              Cancel
            </ActionButton>
            <ActionButton
              type="submit"
              form="schedule-task-form"
              variant="primary"
              size="sm"
              loading={saveMutation.isPending}
            >
              {saveMutation.isPending
                ? 'Saving'
                : isEditing
                  ? 'Save Schedule'
                  : 'Create Schedule'}
            </ActionButton>
          </>
        }
      >
        <form id="schedule-task-form" onSubmit={handleSubmit} className="space-y-4">
          <Field
            id="schedule-name"
            label="Task Name"
            value={form.name}
            placeholder="Nightly Lobby Graceful Restart"
            onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
          />

          <div className="space-y-2">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Field
                id="schedule-cron"
                label="Cron Expression (5 fields)"
                value={form.cronExpr}
                className="font-mono"
                placeholder="0 4 * * *"
                onChange={(e) => setForm((prev) => ({ ...prev, cronExpr: e.target.value }))}
              />
              <SelectField
                id="schedule-timezone"
                label="Timezone"
                value={form.timezone}
                onValueChange={(value) => setForm((prev) => ({ ...prev, timezone: value }))}
                options={timezoneChoices.map((tz) => ({ value: tz, label: tz }))}
              />
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              <span className="inline-flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                <Clock size={12} strokeWidth={1.5} aria-hidden="true" />
                Presets:
              </span>
              {CRON_PRESETS.map((preset) => (
                <ActionButton
                  key={preset.expr}
                  type="button"
                  variant={form.cronExpr.trim() === preset.expr ? 'secondary' : 'outline'}
                  size="sm"
                  onClick={() => setForm((prev) => ({ ...prev, cronExpr: preset.expr }))}
                >
                  {preset.label}
                </ActionButton>
              ))}
            </div>
            <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
              {describeCronExpression(form.cronExpr)}
            </p>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <SelectField
              id="schedule-target-type"
              label="Target Scope"
              value={form.targetType}
              onValueChange={(value) =>
                setForm((prev) => ({
                  ...prev,
                  targetType: value as ScheduleTargetType,
                  targetId: '',
                }))
              }
              options={TARGET_TYPE_OPTIONS}
            />

            {form.targetType !== 'fleet' ? (
              targetOptions.length > 0 ? (
                <SelectField
                  id="schedule-target-id"
                  label={`Target ${form.targetType}`}
                  placeholder={`Select ${form.targetType}`}
                  value={form.targetId}
                  onValueChange={(value) => setForm((prev) => ({ ...prev, targetId: value }))}
                  options={targetOptions.map((opt) => ({ value: opt.id, label: opt.name }))}
                />
              ) : (
                <Field
                  id="schedule-target-id"
                  label={`Target ${form.targetType}`}
                  value={form.targetId}
                  placeholder={`Enter ${form.targetType} ID`}
                  onChange={(e) => setForm((prev) => ({ ...prev, targetId: e.target.value }))}
                />
              )
            ) : null}
          </div>

          <SelectField
            id="schedule-action"
            label="Action"
            value={form.action}
            onValueChange={(value) =>
              setForm((prev) => ({ ...prev, action: value as ScheduleActionType }))
            }
            options={ACTION_OPTIONS}
          />

          {form.action === 'graceful_restart' ? (
            <div className="space-y-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <Field
                  id="schedule-countdown"
                  label="Countdown (seconds)"
                  type="number"
                  min={0}
                  max={600}
                  value={form.countdownSeconds}
                  onChange={(e) =>
                    setForm((prev) => ({ ...prev, countdownSeconds: e.target.value }))
                  }
                />
                <Field
                  id="schedule-transfer-group"
                  label="Transfer Group ID (Optional)"
                  value={form.transferGroupId}
                  placeholder="Default fallback lobby"
                  onChange={(e) =>
                    setForm((prev) => ({ ...prev, transferGroupId: e.target.value }))
                  }
                />
              </div>
              <Field
                id="schedule-broadcast-msg"
                label="Broadcast Message (Optional)"
                value={form.message}
                placeholder="Server restarting shortly"
                onChange={(e) => setForm((prev) => ({ ...prev, message: e.target.value }))}
              />
            </div>
          ) : null}

          {form.action === 'console_command' ? (
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <Field
                id="schedule-console-cmd"
                label="Console Command"
                value={form.command}
                className="font-mono"
                placeholder="save-all"
                onChange={(e) => setForm((prev) => ({ ...prev, command: e.target.value }))}
              />
            </div>
          ) : null}

          {form.action === 'snapshot' ? (
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <Field
                id="schedule-snapshot-desc"
                label="Snapshot Description (Optional)"
                value={form.snapshotDescription}
                placeholder="Automated scheduled backup"
                onChange={(e) =>
                  setForm((prev) => ({ ...prev, snapshotDescription: e.target.value }))
                }
              />
            </div>
          ) : null}

          {form.action === 'template_rollout' ? (
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <SelectField
                id="schedule-rollout-mode"
                label="Rollout Strategy"
                value={form.rolloutMode}
                onValueChange={(value) =>
                  setForm((prev) => ({ ...prev, rolloutMode: value as 'gradual' | 'full' }))
                }
                options={ROLLOUT_MODE_OPTIONS}
              />
            </div>
          ) : null}

          {form.action === 'plugin_update_check' ? (
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <SwitchControl
                id="schedule-auto-prefetch"
                label="Auto-prefetch updates"
                description="Download new JAR artifacts into panel cache automatically"
                checked={form.autoPrefetch}
                onCheckedChange={(checked) =>
                  setForm((prev) => ({ ...prev, autoPrefetch: checked }))
                }
              />
            </div>
          ) : null}

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
            <SwitchControl
              id="schedule-enabled"
              label="Schedule enabled"
              description="Enable automatic execution on the configured cron cadence"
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
        title={`Delete schedule "${deleteTarget?.name ?? ''}"?`}
        description="This removes the scheduled task and stops future automated runs"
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
