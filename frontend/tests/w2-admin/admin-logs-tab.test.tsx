import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks, stubBlobDownload } from './helpers'

interface LogStreamCallbacks {
  onConnect?: () => void
  onError?: () => void
  onLog?: (log: {
    id: string
    source: string
    level: string
    message: string
    timestamp: string
    context?: Record<string, unknown>
    stackTrace?: string
  }) => void
}

const logStreamMocks = vi.hoisted(() => ({
  callbacks: null as LogStreamCallbacks | null,
  enabled: false,
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    useLogsSubscription: (callbacks: LogStreamCallbacks, enabled: boolean) => {
      logStreamMocks.callbacks = callbacks
      logStreamMocks.enabled = enabled
    },
  }
})

import { LogsTab } from '@/app/(dashboard)/admin/_components/logs-tab'

const sampleSystemLogs = [
  {
    id: 'sys-1',
    source: 'backend',
    level: 'error',
    message: 'Database pool exhausted',
    context: { retries: 3 },
    stackTrace: 'Error: pool timeout\n  at db.ts:42',
    nodeId: 'node-1',
    serverId: 'srv-1',
    timestamp: '2026-06-24T10:00:00.000Z',
  },
  {
    id: 'sys-2',
    source: 'rpc',
    level: 'info',
    message: 'Daemon subscribed',
    timestamp: '2026-06-24T09:50:00.000Z',
  },
]

const sampleAuditLogs = [
  {
    id: 'aud-1',
    userId: 'user-1',
    username: 'admin',
    action: 'create',
    resource: 'servers',
    resourceId: 'srv-1',
    details: { memory: 2048 },
    ipAddress: '203.0.113.10',
    userAgent: 'Mozilla/5.0 TestBrowser',
    timestamp: '2026-06-24T10:05:00.000Z',
  },
  {
    id: 'aud-2',
    action: 'delete',
    resource: 'nodes',
    timestamp: '2026-06-24T09:05:00.000Z',
  },
]

describe('Admin LogsTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    logStreamMocks.callbacks = null
    logStreamMocks.enabled = false
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/logs/system/stats') {
        return {
          data: {
            data: { totalLogs: 120, recentErrors: 4, recentWarnings: 7, byLevel: {}, bySource: {} },
          },
        }
      }
      if (url === '/api/logs/audit/stats') {
        return {
          data: {
            data: { totalActions: 45, recentActions: 12, byAction: {}, byUser: [] },
          },
        }
      }
      if (url.startsWith('/api/logs/system/export') || url.startsWith('/api/logs/audit/export')) {
        return { data: JSON.stringify([{ id: 'export-1' }]) }
      }
      if (url.startsWith('/api/logs/system')) {
        return { data: { data: { logs: sampleSystemLogs, total: 105 } } }
      }
      if (url.startsWith('/api/logs/audit')) {
        return { data: { data: { logs: sampleAuditLogs, total: 75 } } }
      }
      return { data: { data: {} } }
    })
    apiMocks.delete.mockResolvedValue({ data: { data: { deletedSystem: 14, deletedAudit: 9 } } })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('renders system logs, stats, live stream updates, pause/resume/disconnect, details modal, and pagination', async () => {
    renderWithProviders(<LogsTab enabled />)

    const sysTable = await screen.findByRole('table')
    expect(within(sysTable).getByText('Database pool exhausted')).toBeInTheDocument()
    expect(within(sysTable).getByText('Daemon subscribed')).toBeInTheDocument()
    expect(screen.getByText('Page 1 of 3')).toBeInTheDocument()
    expect(logStreamMocks.enabled).toBe(true)

    // Connect stream & receive info, warn, error, and duplicate events
    act(() => {
      logStreamMocks.callbacks?.onConnect?.()
    })
    expect(screen.getByText('Live')).toBeInTheDocument()

    act(() => {
      logStreamMocks.callbacks?.onLog?.({
        id: 'sys-live-err',
        source: 'daemon',
        level: 'error',
        message: 'Live daemon crash',
        timestamp: new Date().toISOString(),
      })
      logStreamMocks.callbacks?.onLog?.({
        id: 'sys-live-warn',
        source: 'socket',
        level: 'warn',
        message: 'Slow heartbeat',
        timestamp: new Date().toISOString(),
      })
      logStreamMocks.callbacks?.onLog?.({
        id: 'sys-live-info',
        source: 'api',
        level: 'info',
        message: 'Health probe ok',
        timestamp: new Date().toISOString(),
      })
      // Duplicate id ignored
      logStreamMocks.callbacks?.onLog?.({
        id: 'sys-live-info',
        source: 'api',
        level: 'info',
        message: 'Duplicate ignored',
        timestamp: new Date().toISOString(),
      })
    })

    expect(within(sysTable).getByText('Live daemon crash')).toBeInTheDocument()
    expect(within(sysTable).getByText('Slow heartbeat')).toBeInTheDocument()
    expect(within(sysTable).getByText('Health probe ok')).toBeInTheDocument()
    expect(within(sysTable).queryByText('Duplicate ignored')).not.toBeInTheDocument()

    // Pause stream -> incoming logs ignored
    fireEvent.click(screen.getByTitle('Pause stream'))
    expect(screen.getByText('Paused')).toBeInTheDocument()
    act(() => {
      logStreamMocks.callbacks?.onLog?.({
        id: 'sys-paused',
        source: 'api',
        level: 'info',
        message: 'Should be skipped while paused',
        timestamp: new Date().toISOString(),
      })
    })
    expect(screen.queryByText('Should be skipped while paused')).not.toBeInTheDocument()

    // Toggle stream off and back on, plus stream error handler
    fireEvent.click(screen.getByTitle('Disable real-time updates'))
    expect(screen.getByText('Stream')).toBeInTheDocument()
    fireEvent.click(screen.getByTitle('Enable real-time updates'))
    act(() => {
      logStreamMocks.callbacks?.onError?.()
    })
    expect(toastMocks.error).toHaveBeenCalledWith(
      'Log stream disconnected. Reconnecting automatically...',
    )

    // Open system log details dialog
    fireEvent.click(within(sysTable).getByText('Database pool exhausted'))
    expect(await screen.findByText('Log Details')).toBeInTheDocument()
    expect(screen.getByText('node-1')).toBeInTheDocument()
    expect(screen.getByText('srv-1')).toBeInTheDocument()
    expect(screen.getByText(/pool timeout/)).toBeInTheDocument()
    fireEvent.keyDown(document.body, { key: 'Escape' })

    // Pagination next and previous
    const paginationButtons = screen.getByText('Page 1 of 3').parentElement!.querySelectorAll('button')
    fireEvent.click(paginationButtons[1]!)
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(expect.stringContaining('offset=50'))
    })
    fireEvent.click(paginationButtons[0]!)
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(expect.stringContaining('offset=0'))
    })
  })

  it('filters system logs, exports, cleans up, switches to audit trail, inspects audit details, and handles errors', async () => {
    const { clickSpy } = stubBlobDownload()
    renderWithProviders(<LogsTab enabled />)
    const sysTable = await screen.findByRole('table')
    expect(within(sysTable).getByText('Database pool exhausted')).toBeInTheDocument()

    // Search filters incoming streamed log and triggers query
    const searchInput = screen.getByPlaceholderText('Filter logs')
    fireEvent.change(searchInput, { target: { value: 'pool' } })
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(expect.stringContaining('search=pool'))
    })
    act(() => {
      logStreamMocks.callbacks?.onLog?.({
        id: 'sys-mismatch',
        source: 'api',
        level: 'info',
        message: 'Unrelated line',
        timestamp: new Date().toISOString(),
      })
    })
    expect(screen.queryByText('Unrelated line')).not.toBeInTheDocument()

    // Export system logs
    fireEvent.click(screen.getByRole('button', { name: /Export/i }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(
        expect.stringContaining('/api/logs/system/export'),
        { responseType: 'blob' },
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Logs exported successfully')
      expect(clickSpy).toHaveBeenCalled()
    })

    // Cleanup system logs via ConfirmDialog
    fireEvent.click(screen.getByRole('button', { name: /Cleanup/i }))
    expect(await screen.findByText('Delete old logs?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Delete logs' }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/logs/cleanup?type=system')
      expect(toastMocks.success).toHaveBeenCalledWith('Cleaned up 14 logs')
    })

    // Switch to Audit Trail tab
    const auditTab = screen.getByRole('tab', { name: /Audit Trail/i })
    fireEvent.mouseDown(auditTab)
    fireEvent.click(auditTab)

    const auditTable = await screen.findByRole('table', { name: /Audit trail/i })
    expect(within(auditTable).getByText('203.0.113.10')).toBeInTheDocument()
    expect(within(auditTable).getByText('System')).toBeInTheDocument()

    // Filter by resourceId
    fireEvent.change(screen.getByPlaceholderText('Resource ID'), { target: { value: 'srv-1' } })
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(expect.stringContaining('resourceId=srv-1'))
    })

    // Open audit log details dialog
    const refreshedAuditTable = await screen.findByRole('table', { name: /Audit trail/i })
    fireEvent.click(within(refreshedAuditTable).getByText('203.0.113.10'))
    expect(await screen.findByText('Mozilla/5.0 TestBrowser')).toBeInTheDocument()
    expect(screen.getByText(/"memory": 2048/)).toBeInTheDocument()
    fireEvent.keyDown(document.body, { key: 'Escape' })

    // Export audit logs
    const exportBtns = screen.getAllByRole('button', { name: /Export/i })
    fireEvent.click(exportBtns[exportBtns.length - 1]!)
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(
        expect.stringContaining('/api/logs/audit/export'),
        { responseType: 'blob' },
      )
    })

    // Cleanup audit logs error path
    apiMocks.delete.mockRejectedValueOnce(new Error('cleanup failed'))
    const cleanupBtns = screen.getAllByRole('button', { name: /Cleanup/i })
    fireEvent.click(cleanupBtns[cleanupBtns.length - 1]!)
    fireEvent.click(await screen.findByRole('button', { name: 'Delete logs' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to cleanup logs')
    })
  })

  it('handles disabled state, empty lists, and fetch/export errors gracefully', async () => {
    const { unmount } = renderWithProviders(<LogsTab enabled={false} />)
    expect(apiMocks.get).not.toHaveBeenCalled()
    unmount()

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/logs/system/export')) throw new Error('export boom')
      if (url.startsWith('/api/logs/system?')) throw new Error('sys boom')
      if (url.startsWith('/api/logs/audit?')) {
        return { data: { data: { logs: [], total: 0 } } }
      }
      return { data: { data: null } }
    })

    renderWithProviders(<LogsTab enabled />)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to fetch system logs')
    })
    expect(screen.getByText('No logs found')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Export/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to export logs')
    })

    const auditTab = screen.getByRole('tab', { name: /Audit Trail/i })
    fireEvent.mouseDown(auditTab)
    fireEvent.click(auditTab)
    expect(await screen.findByText('No audit logs found')).toBeInTheDocument()
  })
})
