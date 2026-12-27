import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { NotificationsTab } from '@/app/(dashboard)/admin/_components/notifications-tab'
import {
  SchedulesTab,
  describeCronExpression,
  formatCompactTimestamp,
  formatRunDuration,
  formatScheduleTarget,
} from '@/app/(dashboard)/admin/_components/schedules-tab'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks } from '../w2-admin/helpers'

describe('F1 — Admin NotificationsTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('returns null when disabled and renders graceful empty state on 404', async () => {
    const { unmount } = renderWithProviders(<NotificationsTab enabled={false} />)
    expect(screen.queryByRole('heading', { name: 'Notification Channels' })).not.toBeInTheDocument()
    unmount()

    apiMocks.get.mockRejectedValue({ response: { status: 404 } })
    renderWithProviders(<NotificationsTab enabled />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('No notification channels configured')).toBeInTheDocument()
    expect(screen.getByText('No deliveries recorded yet')).toBeInTheDocument()
  })

  it('renders error retry state when channels API fails with 500', async () => {
    apiMocks.get.mockRejectedValue({ response: { status: 500 } })
    renderWithProviders(<NotificationsTab enabled />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Notification channels unavailable')).toBeInTheDocument()
  })

  it('lists channels & deliveries, creates, edits, sends test (success & fail), and deletes channels', async () => {
    const sampleChannels = [
      {
        id: 'ch-1',
        name: 'Ops Discord',
        type: 'discord',
        urlMasked: 'https://discord.com/api/webhooks/123/***',
        hasSecret: false,
        events: ['node.offline', 'server.crashed', 'backup.failed', 'group.heal_circuit_open'],
        enabled: true,
        minSeverity: 'warning',
        cooldownSec: 60,
      },
      {
        id: 'ch-2',
        name: 'Signed Webhook',
        type: 'webhook',
        urlMasked: 'https://hooks.example.com/***',
        hasSecret: true,
        events: ['server.crash_loop_open'],
        enabled: false,
        minSeverity: 'critical',
        cooldownSec: 120,
      },
    ]

    const sampleDeliveries = [
      {
        id: 'del-1',
        channelId: 'ch-1',
        event: 'node.offline',
        statusCode: 204,
        delivered: true,
        resourceId: 'node-1',
        createdAt: '2026-07-01T10:00:00.000Z',
      },
      {
        id: 'del-2',
        channelId: 'ch-2',
        channelName: 'Signed Webhook',
        event: 'backup.failed',
        statusCode: 502,
        delivered: false,
        error: 'upstream timeout',
        createdAt: '2026-07-01T09:55:00.000Z',
      },
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/notifications/channels') return { data: { data: sampleChannels } }
      if (url.startsWith('/api/notifications/deliveries')) return { data: { data: sampleDeliveries } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockImplementation(async (url: string) => {
      if (url === '/api/notifications/channels/ch-1/test') {
        return { data: { data: { delivered: true, statusCode: 204 } } }
      }
      if (url === '/api/notifications/channels/ch-2/test') {
        return { data: { data: { delivered: false, statusCode: 500, error: 'HTTP 500' } } }
      }
      return { data: { data: { id: 'ch-3' } } }
    })
    apiMocks.patch.mockResolvedValue({ data: { data: { id: 'ch-2' } } })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<NotificationsTab enabled />, { queryClient: createFastQueryClient() })

    const tables = await screen.findAllByRole('table')
    const channelsTable = tables[0]!
    const deliveriesTable = tables[1]!
    expect(within(channelsTable).getByText('Ops Discord')).toBeInTheDocument()
    expect(within(channelsTable).getByText('+1 more')).toBeInTheDocument()
    expect(within(channelsTable).getByText('HMAC')).toBeInTheDocument()
    expect(within(channelsTable).getByText('Disabled')).toBeInTheDocument()
    expect(within(deliveriesTable).getByText('OK · 204')).toBeInTheDocument()
    expect(within(deliveriesTable).getByText('Failed · 502')).toBeInTheDocument()
    expect(within(deliveriesTable).getByText('upstream timeout')).toBeInTheDocument()

    // Send test (delivered)
    const ch1Row = within(channelsTable).getByText('Ops Discord').closest('tr')!
    fireEvent.click(within(ch1Row).getByRole('button', { name: /Send Test/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/notifications/channels/ch-1/test')
      expect(within(channelsTable).getByText(/Delivered \(204\)/)).toBeInTheDocument()
    })

    // Send test (failed response)
    const ch2Row = within(channelsTable).getByText('Signed Webhook').closest('tr')!
    fireEvent.click(within(ch2Row).getByRole('button', { name: /Send Test/i }))
    await waitFor(() => {
      expect(within(channelsTable).getByText(/Failed \(500\)/)).toBeInTheDocument()
      expect(within(channelsTable).getByText('HTTP 500')).toBeInTheDocument()
    })

    // Create channel dialog + validation
    fireEvent.click(screen.getByRole('button', { name: /Add Channel/i }))
    fireEvent.click(screen.getByRole('button', { name: 'Create Channel' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Channel name is required.')

    fireEvent.change(screen.getByLabelText('Channel Name'), { target: { value: 'Slack Alerts' } })
    fireEvent.change(screen.getByLabelText('Webhook URL'), { target: { value: 'not-a-url' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create Channel' }))
    expect(screen.getByRole('alert')).toHaveTextContent('valid http(s) webhook URL')

    fireEvent.change(screen.getByLabelText('Webhook URL'), {
      target: { value: 'https://hooks.slack.com/services/T00/B00/XXX' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    fireEvent.click(screen.getByRole('button', { name: 'Create Channel' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Select at least one event')

    fireEvent.click(screen.getByRole('button', { name: 'Select all' }))
    fireEvent.change(screen.getByLabelText(/HMAC Signing Secret/i), {
      target: { value: 'test-hmac-secret' },
    })
    fireEvent.change(screen.getByLabelText(/Deduplication Cooldown/i), {
      target: { value: '30' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Create Channel' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/notifications/channels',
        expect.objectContaining({
          name: 'Slack Alerts',
          url: 'https://hooks.slack.com/services/T00/B00/XXX',
          secret: 'test-hmac-secret',
          cooldownSec: 30,
          enabled: true,
        }),
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Notification channel created')
    })

    // Edit existing channel & clear secret
    fireEvent.click(within(channelsTable).getByRole('button', { name: 'Edit Signed Webhook' }))
    expect(await screen.findByText('Edit Notification Channel')).toBeInTheDocument()
    fireEvent.click(screen.getByLabelText(/Clear saved HMAC secret/i))
    fireEvent.click(screen.getByRole('button', { name: 'Save Channel' }))
    await waitFor(() => {
      expect(apiMocks.patch).toHaveBeenCalledWith(
        '/api/notifications/channels/ch-2',
        expect.objectContaining({ name: 'Signed Webhook', clearSecret: true }),
      )
    })

    // Delete channel
    fireEvent.click(within(channelsTable).getByRole('button', { name: 'Delete Ops Discord' }))
    const alertDialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(alertDialog).getByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/notifications/channels/ch-1')
      expect(toastMocks.success).toHaveBeenCalledWith('Notification channel deleted')
    })

    // Exercise refresh buttons & error paths (send test network error, delete error)
    const refreshBtns = screen.getAllByRole('button', { name: /Refresh/i })
    fireEvent.click(refreshBtns[0]!)
    fireEvent.click(refreshBtns[1]!)

    apiMocks.post.mockRejectedValueOnce(new Error('network fail'))
    fireEvent.click(within(ch1Row).getByRole('button', { name: /Send Test/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to send test notification')
    })
  })
})

describe('F3 — Admin SchedulesTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('describes cron expressions, formats durations/targets cleanly, and handles disabled / 404 / error states', async () => {
    expect(describeCronExpression('0 4 * * *')).toBe('Every day at 04:00')
    expect(describeCronExpression('*/15 * * * *')).toContain('min=*/15')
    expect(describeCronExpression('bad')).toContain('5-field cron')

    expect(formatRunDuration(null)).toBe('-')
    expect(formatRunDuration(undefined)).toBe('-')
    expect(formatRunDuration(-5)).toBe('-')
    expect(formatRunDuration(0)).toBe('0ms')
    expect(formatRunDuration(450)).toBe('450ms')
    expect(formatRunDuration(5000)).toBe('5s')
    expect(formatRunDuration(12400)).toBe('12.4s')
    expect(formatRunDuration(92400)).toBe('1m 32s')
    expect(formatRunDuration(120000)).toBe('2m')
    expect(formatRunDuration(3665000)).toBe('1h 1m 5s')
    expect(formatRunDuration(3660000)).toBe('1h 1m')

    expect(formatCompactTimestamp(null)).toBe('-')
    expect(formatCompactTimestamp('not-a-date')).toBe('not-a-date')
    expect(formatCompactTimestamp('2026-12-26T13:36:00.000Z')).toMatch(/[A-Z][a-z]{2}\s+\d{1,2},\s+\d{2}:\d{2}/)

    const lookup = {
      groups: new Map([['grp-lobby', 'Lobby Fleet']]),
      servers: new Map([['srv-survival-1', 'survival-alpha']]),
      tags: new Map([['tag-1', 'eu-west']]),
    }
    expect(formatScheduleTarget('fleet', null, lookup)).toBe('Fleet')
    expect(formatScheduleTarget('group', 'grp-lobby', lookup)).toBe('Group: Lobby Fleet')
    expect(formatScheduleTarget('server', 'srv-survival-1', lookup)).toBe('Server: survival-alpha')
    expect(formatScheduleTarget('tag', 'tag-1', lookup)).toBe('Tag: eu-west')
    expect(formatScheduleTarget('group', 'grp-unknown', lookup)).toBe('Group: grp-unknown')
    expect(formatScheduleTarget('group', null, lookup)).toBe('Group')

    const { unmount } = renderWithProviders(<SchedulesTab enabled={false} />)
    expect(screen.queryByRole('heading', { name: 'Scheduled Tasks' })).not.toBeInTheDocument()
    unmount()

    apiMocks.get.mockRejectedValueOnce({ response: { status: 404 } })
    const emptyView = renderWithProviders(<SchedulesTab enabled />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('No scheduled tasks configured')).toBeInTheDocument()
    emptyView.unmount()

    apiMocks.get.mockRejectedValueOnce({ response: { status: 500 } })
    renderWithProviders(<SchedulesTab enabled />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Schedules unavailable')).toBeInTheDocument()
  })

  it('lists tasks, expands run history, triggers Run Now, creates, edits, and deletes schedules', async () => {
    const sampleTasks = [
      {
        id: 'task-1',
        name: 'Nightly Lobby Restart',
        cronExpr: '0 4 * * *',
        timezone: 'UTC',
        targetType: 'group',
        targetId: 'grp-1',
        action: 'graceful_restart',
        payload: { countdownSeconds: 30, message: 'Restarting' },
        enabled: true,
        nextRunAt: '2026-07-02T04:00:00.000Z',
        lastRunAt: '2026-07-01T04:00:00.000Z',
        lastStatus: 'completed',
      },
      {
        id: 'task-2',
        name: 'Save All',
        cronExpr: '0 * * * *',
        timezone: 'Europe/Berlin',
        targetType: 'fleet',
        action: 'console_command',
        payload: { command: 'save-all' },
        enabled: false,
        lastStatus: 'failed',
        lastError: 'Node disconnected',
      },
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/schedules') return { data: { data: sampleTasks } }
      if (url.startsWith('/api/schedules/task-1/runs')) {
        return {
          data: {
            data: [
              {
                id: 'run-1',
                taskId: 'task-1',
                status: 'completed',
                startedAt: '2026-07-01T04:00:00.000Z',
                durationMs: 1240,
                output: 'Restarted 2 servers',
              },
              {
                id: 'run-2',
                taskId: 'task-1',
                status: 'failed',
                startedAt: '2026-06-30T04:00:00.000Z',
                error: 'Timeout draining',
              },
            ],
          },
        }
      }
      if (url === '/api/groups') return { data: { data: [{ id: 'grp-1', name: 'Lobby Pool' }] } }
      if (url === '/api/servers') return { data: { data: [{ id: 'srv-1', name: 'Lobby-01' }] } }
      if (url === '/api/tags') return { data: { data: [{ id: 'tag-1', name: 'lobby' }] } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: { id: 'task-3' } } })
    apiMocks.patch.mockResolvedValue({ data: { data: { id: 'task-2' } } })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<SchedulesTab enabled />, { queryClient: createFastQueryClient() })

    const tasksTable = await screen.findByRole('table', { name: 'Scheduled tasks' })
    expect(within(tasksTable).getByText('Nightly Lobby Restart')).toBeInTheDocument()
    expect(within(tasksTable).getByText('Graceful Restart')).toBeInTheDocument()
    expect(within(tasksTable).getByText('Node disconnected')).toBeInTheDocument()
    expect(await within(tasksTable).findByText('Group: Lobby Pool')).toBeInTheDocument()

    // Expand run history
    fireEvent.click(within(tasksTable).getByRole('button', { name: 'Show run history for Nightly Lobby Restart' }))
    const runsTable = await screen.findByRole('table', { name: /Execution history for Nightly Lobby Restart/i })
    expect(await within(runsTable).findByText('Restarted 2 servers')).toBeInTheDocument()
    expect(within(runsTable).getByText('1.2s')).toBeInTheDocument()
    expect(within(runsTable).getByText('Timeout draining')).toBeInTheDocument()

    // Trigger Run Now
    const row1 = within(tasksTable).getByText('Nightly Lobby Restart').closest('tr')!
    fireEvent.click(within(row1).getByRole('button', { name: /Run Now/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/schedules/task-1/run')
      expect(toastMocks.success).toHaveBeenCalledWith('Scheduled task triggered')
    })

    // Create new schedule dialog with presets & validation
    fireEvent.click(screen.getByRole('button', { name: /New Schedule/i }))
    fireEvent.click(screen.getByRole('button', { name: 'Create Schedule' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Task name is required.')

    fireEvent.change(screen.getByLabelText('Task Name'), { target: { value: 'Every 6h Restart' } })
    fireEvent.change(screen.getByLabelText(/Cron Expression/i), { target: { value: 'bad' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create Schedule' }))
    expect(screen.getByRole('alert')).toHaveTextContent('5 space-separated fields')

    fireEvent.click(screen.getByRole('button', { name: 'Every 6h' }))
    expect(screen.getByLabelText(/Cron Expression/i)).toHaveValue('0 */6 * * *')

    // Edit existing fleet task (Save All) to exercise console_command + PATCH
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.click(within(tasksTable).getByRole('button', { name: 'Edit Save All' }))
    expect(await screen.findByText('Edit Scheduled Task')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Console Command'), { target: { value: 'save-all flush' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save Schedule' }))
    await waitFor(() => {
      expect(apiMocks.patch).toHaveBeenCalledWith(
        '/api/schedules/task-2',
        expect.objectContaining({
          name: 'Save All',
          action: 'console_command',
          payload: { command: 'save-all flush' },
        }),
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Schedule updated')
    })

    // Delete schedule
    fireEvent.click(within(tasksTable).getByRole('button', { name: 'Delete Nightly Lobby Restart' }))
    const confirmDialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(confirmDialog).getByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/schedules/task-1')
      expect(toastMocks.success).toHaveBeenCalledWith('Schedule deleted')
    })
  })

  it('supports snapshot, template_rollout, plugin_update_check actions and empty run history', async () => {
    const tasks = [
      {
        id: 't-snap',
        name: 'Daily Snapshot',
        cronExpr: '0 4 * * *',
        timezone: 'UTC',
        targetType: 'server',
        targetId: 'srv-1',
        action: 'snapshot',
        payload: { description: 'Nightly backup' },
        enabled: true,
        lastStatus: 'running',
      },
      {
        id: 't-roll',
        name: 'Weekly Rollout',
        cronExpr: '0 4 * * 0',
        timezone: 'UTC',
        targetType: 'group',
        targetId: 'grp-1',
        action: 'template_rollout',
        payload: { mode: 'gradual' },
        enabled: true,
      },
      {
        id: 't-plug',
        name: 'Plugin Check',
        cronExpr: '0 */6 * * *',
        timezone: 'UTC',
        targetType: 'fleet',
        action: 'plugin_update_check',
        payload: { autoPrefetch: true },
        enabled: true,
      },
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/schedules') return { data: { data: tasks } }
      if (url.includes('/runs')) return { data: { data: [] } }
      return { data: { data: [] } }
    })
    apiMocks.patch.mockResolvedValue({ data: { data: {} } })

    renderWithProviders(<SchedulesTab enabled />, { queryClient: createFastQueryClient() })

    const tasksTable = await screen.findByRole('table', { name: 'Scheduled tasks' })
    expect(within(tasksTable).getByText('Daily Snapshot')).toBeInTheDocument()
    expect(within(tasksTable).getByText('Snapshot')).toBeInTheDocument()
    expect(within(tasksTable).getByText('Template Rollout')).toBeInTheDocument()
    expect(within(tasksTable).getByText('Plugin Update Check')).toBeInTheDocument()

    // Empty run history message
    fireEvent.click(within(tasksTable).getByRole('button', { name: 'Show run history for Daily Snapshot' }))
    expect(
      await screen.findByText('No execution history recorded for this schedule yet.'),
    ).toBeInTheDocument()

    // Edit each of the 3 action types to exercise their payload editors & builders
    fireEvent.click(within(tasksTable).getByRole('button', { name: 'Edit Daily Snapshot' }))
    fireEvent.change(screen.getByLabelText(/Snapshot Description/i), {
      target: { value: 'Updated backup' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save Schedule' }))
    await waitFor(() => {
      expect(apiMocks.patch).toHaveBeenCalledWith(
        '/api/schedules/t-snap',
        expect.objectContaining({ action: 'snapshot', payload: { description: 'Updated backup' } }),
      )
    })

    fireEvent.click(within(tasksTable).getByRole('button', { name: 'Edit Weekly Rollout' }))
    fireEvent.click(screen.getByRole('button', { name: 'Save Schedule' }))
    await waitFor(() => {
      expect(apiMocks.patch).toHaveBeenCalledWith(
        '/api/schedules/t-roll',
        expect.objectContaining({ action: 'template_rollout', payload: { mode: 'gradual' } }),
      )
    })

    fireEvent.click(within(tasksTable).getByRole('button', { name: 'Edit Plugin Check' }))
    fireEvent.click(screen.getByLabelText(/Auto-prefetch updates/i))
    fireEvent.click(screen.getByRole('button', { name: 'Save Schedule' }))
    await waitFor(() => {
      expect(apiMocks.patch).toHaveBeenCalledWith(
        '/api/schedules/t-plug',
        expect.objectContaining({ action: 'plugin_update_check', payload: { autoPrefetch: false } }),
      )
    })
  })
})
