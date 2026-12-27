import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { JobStatus, JobType } from '@aelion/shared'
import { JobsTab } from '@/app/(dashboard)/admin/_components/jobs-tab'
import { HealthTab } from '@/app/(dashboard)/admin/_components/health-tab'
import { BackupTab } from '@/app/(dashboard)/admin/_components/backup-tab'
import {
  DEFAULT_BRANDING,
  DEFAULT_MAIL,
  DEFAULT_SECURITY,
  DEFAULT_SERVER_DEFAULTS,
} from '@/app/(dashboard)/admin/_components/types'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

describe('Admin JobsTab, HealthTab, and BackupTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubGlobal('URL', {
      createObjectURL: vi.fn(() => 'blob:backup'),
      revokeObjectURL: vi.fn(),
    })
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('JobsTab handles disabled access, renders jobs, inspects details, cancels, recovers stale, and cleans up', async () => {
    const { unmount } = renderWithProviders(<JobsTab enabled={false} />)
    expect(screen.getByText('Access denied')).toBeInTheDocument()
    unmount()

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/jobs/stats') {
        return { data: { data: { total: 5, pending: 1, processing: 1, completed: 2, failed: 1 } } }
      }
      if (url.startsWith('/api/jobs')) {
        return {
          data: {
            data: [
              {
                id: 'job-1',
                type: JobType.SERVER_START,
                status: JobStatus.PENDING,
                priority: 5,
                progress: 10,
                attempts: 1,
                maxAttempts: 3,
                queueName: 'default',
                payload: { serverId: 'srv-1' },
                createdAt: '2026-06-24T10:00:00.000Z',
              },
              {
                id: 'job-2',
                type: JobType.TEMPLATE_SYNC,
                status: JobStatus.FAILED,
                priority: 1,
                progress: 50,
                attempts: 3,
                maxAttempts: 3,
                queueName: 'default',
                payload: {},
                error: 'Node offline',
                result: { ok: false },
                createdAt: '2026-06-24T09:00:00.000Z',
                startedAt: '2026-06-24T09:00:05.000Z',
                completedAt: '2026-06-24T09:00:35.000Z',
              },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })
    apiMocks.post.mockResolvedValue({ data: { data: { recovered: 2, processingRecovered: 1 } } })

    renderWithProviders(<JobsTab enabled />)

    const jobsTable = await screen.findByRole('table')
    expect(within(jobsTable).getByText('server.start')).toBeInTheDocument()
    expect(within(jobsTable).getByText('template.sync')).toBeInTheDocument()

    // Search filters list
    fireEvent.change(screen.getByPlaceholderText('Filter job type'), {
      target: { value: 'server' },
    })
    expect(within(jobsTable).queryByText('template.sync')).not.toBeInTheDocument()
    fireEvent.change(screen.getByPlaceholderText('Filter job type'), { target: { value: '' } })

    // Open job details dialog for failed job
    const rows = within(jobsTable).getAllByRole('row')
    const failedRowBtns = rows[2]!.querySelectorAll('button')
    fireEvent.click(failedRowBtns[0]!)
    expect(await screen.findByText('Job Details')).toBeInTheDocument()
    expect(screen.getByText('Node offline')).toBeInTheDocument()

    // Close dialog via Escape
    fireEvent.keyDown(document.body, { key: 'Escape' })

    // Cancel pending job
    const cancelBtn = within(jobsTable).getByTitle('Cancel job')
    fireEvent.click(cancelBtn)
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/jobs/job-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Job cancelled successfully')

    // Recover stale & cleanup
    fireEvent.click(screen.getByRole('button', { name: /Recover Stale/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Recovered 3 stale job(s)')
    })

    fireEvent.click(screen.getByRole('button', { name: /Clean Old Jobs/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Old jobs cleaned up successfully')
    })
  })

  it('HealthTab renders client health metrics, breakdown, endpoints, events, and offline fallback', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          period: '24h',
          summary: {
            totalEvents: 10,
            errorEvents: 2,
            warningEvents: 3,
            uniqueClients: 4,
            serverErrors: 2,
            clientErrors: 3,
            errorRate: 5,
            serverErrorRate: 2,
          },
          statusCodeBreakdown: [
            { statusCode: 500, count: 2 },
            { statusCode: 404, count: 3 },
          ],
          topErrorEndpoints: [{ endpoint: '/api/servers', count: 2 }],
          recentEvents: [
            {
              id: 'ev-1',
              eventType: 'error',
              statusCode: 500,
              endpoint: '/api/servers',
              errorMessage: 'Internal failure',
              duration: 120,
              timestamp: '2026-06-24T10:00:00.000Z',
            },
            {
              id: 'ev-2',
              eventType: 'warning',
              statusCode: 429,
              timestamp: '2026-06-24T09:50:00.000Z',
            },
          ],
          hourlyTrend: [],
        },
      },
    })

    const { unmount } = renderWithProviders(<HealthTab enabled />)

    expect(await screen.findByText('Health Score')).toBeInTheDocument()
    expect(screen.getByText('Internal failure')).toBeInTheDocument()
    expect(screen.getByText('120ms')).toBeInTheDocument()
    unmount()

    // Offline notice when request has no response
    apiMocks.get.mockRejectedValueOnce(new Error('network'))
    renderWithProviders(<HealthTab enabled />)
    expect(await screen.findByRole('button', { name: /Retry/i })).toBeInTheDocument()
  })

  it('BackupTab downloads backup, validates uploaded backup JSON, toggles restore options, and restores', async () => {
    apiMocks.get.mockResolvedValueOnce({ data: { data: { version: 1, settings: {} } } })
    apiMocks.post
      .mockResolvedValueOnce({
        data: {
          data: {
            valid: true,
            errors: [],
            warnings: ['Minor version difference'],
            exportedAt: '2026-06-24T10:00:00.000Z',
            exportedBy: 'admin',
            productVersion: '0.8.0',
            version: 1,
            counts: { settings: 10, roles: 2, nodes: 1, templates: 3, groups: 1 },
          },
        },
      })
      .mockResolvedValueOnce({ data: { data: { restored: true } } })

    const { container } = renderWithProviders(
      <BackupTab
        branding={DEFAULT_BRANDING}
        mail={DEFAULT_MAIL}
        security={DEFAULT_SECURITY}
        serverDefaults={DEFAULT_SERVER_DEFAULTS}
        onImport={vi.fn()}
      />,
    )

    // Backup guide link replaces stacked static Important notes warning boxes
    expect(screen.queryByText('Important notes')).not.toBeInTheDocument()
    expect(screen.queryByText('Security boundary')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Read backup guide/i })).toHaveAttribute(
      'href',
      '/docs/backups',
    )

    // Download full backup
    fireEvent.click(screen.getByRole('button', { name: /Download Backup/i }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/backup/full')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Backup created and downloaded successfully')

    // Upload a valid backup JSON file
    const fileInput = container.querySelector('#restore-file') as HTMLInputElement
    const backupFile = new File([JSON.stringify({ version: 1 })], 'test.aebak', {
      type: 'application/json',
    })
    Object.defineProperty(backupFile, 'text', {
      value: async () => JSON.stringify({ version: 1 }),
    })
    fireEvent.change(fileInput, { target: { files: [backupFile] } })

    expect(await screen.findByText('Backup Information')).toBeInTheDocument()
    expect(screen.getByText('Minor version difference')).toBeInTheDocument()

    // Restore selected data
    fireEvent.click(screen.getByRole('button', { name: /Restore Selected Data/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/backup/restore', expect.any(Object))
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Backup restored successfully')
    expect(toastMocks.info).toHaveBeenCalledWith(
      'Settings imported — refresh the page to see changes',
    )

    // Invalid JSON file triggers parse error toast
    const badFile = new File(['{bad'], 'bad.aebak')
    Object.defineProperty(badFile, 'text', { value: async () => '{bad' })
    fireEvent.change(fileInput, { target: { files: [badFile] } })
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to parse backup file')
    })
  })
})
