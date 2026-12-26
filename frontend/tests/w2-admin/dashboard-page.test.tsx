import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { JobStatus, JobType, ServerManagementType, ServerStatus } from '@aelion/shared'
import DashboardPage from '@/app/(dashboard)/dashboard/page'
import { formatMemoryRatio } from '@/lib/format-memory'
import { useConnectionStore } from '@/stores/connection'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks, makeDetailedNode, makeNodeServer } from './helpers'

describe('DashboardPage & DashboardContent', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    useConnectionStore.setState({ status: 'connected', consecutiveFailures: 0, errorMessage: null })
  })

  it('renders Vantage V2 overview, unified VigilStrip, Capacity ledger, Active servers, jobs, activity, and server actions', async () => {
    const nodes = [
      makeDetailedNode({
        id: 'node-1',
        name: 'EU-01',
        isConnected: true,
        isLocked: false,
      }),
      makeDetailedNode({
        id: 'node-2',
        name: 'US-01',
        isConnected: false,
        isLocked: true,
        hardware: undefined,
      }),
    ]
    const servers = [
      makeNodeServer({
        id: 'srv-run',
        name: 'Survival-Main',
        status: ServerStatus.RUNNING,
        liveStatus: 'running',
        nodeId: 'node-1',
        currentPlayers: 18,
        maxPlayers: 50,
        memory: 4096,
      }),
      makeNodeServer({
        id: 'srv-stop',
        name: 'Creative-Plot',
        status: ServerStatus.STOPPED,
        liveStatus: 'stopped',
        nodeId: 'node-1',
        currentPlayers: 0,
        maxPlayers: 20,
        memory: 2048,
      }),
      makeNodeServer({
        id: 'srv-crash',
        name: 'Minigame-01',
        status: ServerStatus.CRASHED,
        liveStatus: 'crashed',
        nodeId: 'node-2',
        currentPlayers: 0,
        maxPlayers: 30,
        memory: 2048,
      }),
      makeNodeServer({
        id: 'srv-group',
        name: 'Lobby-Auto-1',
        status: ServerStatus.STARTING,
        liveStatus: 'starting',
        managementType: ServerManagementType.GROUP,
        nodeId: 'node-1',
        currentPlayers: 0,
        maxPlayers: 40,
        memory: 1024,
      }),
    ]
    const jobs = [
      {
        id: 'j-proc',
        type: JobType.SERVER_START,
        status: JobStatus.PROCESSING,
        progress: 65,
        createdAt: '2026-06-24T10:00:00.000Z',
      },
      {
        id: 'j-pend',
        type: JobType.TEMPLATE_SYNC,
        status: JobStatus.PENDING,
        progress: 0,
        createdAt: '2026-06-24T10:01:00.000Z',
      },
      {
        id: 'j-fail',
        type: JobType.SERVER_RESTART,
        status: JobStatus.FAILED,
        progress: 20,
        createdAt: '2026-06-24T09:50:00.000Z',
        completedAt: '2026-06-24T09:51:00.000Z',
      },
    ]
    const auditRows = [
      {
        id: 'a-1',
        username: 'admin',
        action: 'start',
        resource: 'servers',
        resourceId: 'srv-run',
        createdAt: '2026-06-24T10:00:00.000Z',
      },
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers') return { data: { data: servers } }
      if (url === '/api/nodes') return { data: { data: nodes } }
      if (url === '/api/groups') {
        return { data: { data: [{ id: 'g-1', name: 'Lobbies', status: 'error' }] } }
      }
      if (url.startsWith('/api/jobs/stats')) {
        return { data: { data: { processing: 1, pending: 1, failed: 1 } } }
      }
      if (url.startsWith('/api/jobs')) return { data: { data: jobs } }
      if (url.startsWith('/api/logs/audit')) return { data: { data: auditRows } }
      return { data: { data: [] } }
    })
    apiMocks.post
      .mockResolvedValueOnce({ data: { success: true } })
      .mockRejectedValueOnce(new Error('stop failed'))

    renderWithProviders(<DashboardPage />, { queryClient: createFastQueryClient() })

    expect(screen.getByRole('heading', { name: 'Dashboard' })).toBeInTheDocument()
    expect(screen.getByText('Fleet health, capacity, and live telemetry')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Deploy server/i })).toBeInTheDocument()

    expect((await screen.findAllByText('Survival-Main')).length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Creative-Plot').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Minigame-01').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Lobby-Auto-1').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('Capacity')).toBeInTheDocument()
    expect(screen.getByText('Recent activity')).toBeInTheDocument()
    expect(screen.getByText('Jobs')).toBeInTheDocument()
    expect(screen.getByText('65%')).toBeInTheDocument()
    expect(screen.queryByText('Needs attention')).not.toBeInTheDocument()

    // Start stopped server -> success toast
    const startButtons = screen.getAllByTitle('Start')
    fireEvent.click(startButtons[0]!)
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        expect.stringMatching(/^\/api\/servers\/.+\/start$/),
        undefined,
        expect.objectContaining({ headers: expect.any(Object) }),
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Server start requested')
    })

    // Stop running server -> formatted error toast
    const stopButtons = screen.getAllByTitle('Stop')
    fireEvent.click(stopButtons[0]!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Stop failed')
    })

    // Click Recent activity View all link -> writes sessionStorage tab
    const viewAllLinks = screen.getAllByRole('link', { name: /View all/i })
    const auditLink = viewAllLinks.find((el) => el.getAttribute('href') === '/admin')
    expect(auditLink).toBeDefined()
    fireEvent.click(auditLink!)
    expect(sessionStorage.getItem('settings-tab')).toBe('logs')

    // Click Refresh button
    fireEvent.click(screen.getByRole('button', { name: /Refresh/i }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/servers')
    })
  })

  it('handles offline connection, empty/healthy states, restricted permissions, and query errors', async () => {
    // Offline banner + restricted user (only servers.read & jobs.read)
    useConnectionStore.setState({ status: 'disconnected' })
    seedAuthUser({ ...testUser, permissions: ['servers.read', 'jobs.read'] })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers') return { data: { data: [] } }
      if (url.startsWith('/api/jobs/stats')) return { data: { data: { processing: 0, pending: 0, failed: 0 } } }
      if (url.startsWith('/api/jobs')) {
        return {
          data: {
            data: [
              {
                id: 'j-done',
                type: JobType.SERVER_BACKUP,
                status: JobStatus.COMPLETED,
                progress: 100,
                createdAt: '2026-06-24T09:00:00.000Z',
                completedAt: '2026-06-24T09:02:00.000Z',
              },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })

    const { unmount } = renderWithProviders(<DashboardPage />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('Backend unavailable')).toBeInTheDocument()
    expect(await screen.findByText('No servers yet')).toBeInTheDocument()
    expect(screen.getByText('Node capacity requires nodes.read')).toBeInTheDocument()
    expect(await screen.findByText(/No active jobs/i)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Deploy server/i })).not.toBeInTheDocument()
    unmount()

    // Online admin with API errors across endpoints
    useConnectionStore.setState({ status: 'connected' })
    seedAuthUser(testAdmin)
    apiMocks.get.mockRejectedValue(new Error('backend fail'))

    renderWithProviders(<DashboardPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Failed to load servers')).toBeInTheDocument()
    expect(screen.getByText('Failed to load activity')).toBeInTheDocument()
    expect(screen.getByText('Failed to load capacity data')).toBeInTheDocument()
    expect(screen.getByText('Failed to load jobs')).toBeInTheDocument()
  })

  it('computes dashboard Disk allocated against maxAllocatableDisk in binary GiB', async () => {
    const nodes = [
      makeDetailedNode({
        id: 'node-1',
        name: 'EU-01',
        resources: { cpu: 16, memory: 32768, disk: 200_000 },
        maxAllocatableDisk: 160_000,
        allocatedResources: { cpu: 8, memory: 12288, disk: 80_000 },
      }),
    ]
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') return { data: { data: nodes } }
      return { data: { data: [] } }
    })

    renderWithProviders(<DashboardPage />, { queryClient: createFastQueryClient() })

    expect(await screen.findByText('Disk allocated')).toBeInTheDocument()
    expect(
      screen.getByText(`${formatMemoryRatio(80_000, 160_000)} allocatable`),
    ).toBeInTheDocument()
  })

  it('unwraps paginated { logs: [...] } payload for Dashboard Recent activity', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/logs/audit')) {
        return {
          data: {
            data: {
              logs: [
                {
                  id: 'audit-wrapped-1',
                  username: 'admin',
                  action: 'restart',
                  resource: 'servers',
                  resourceId: 'srv-main',
                  details: { serverName: 'Lobby-01' },
                  timestamp: '2026-06-24T10:00:00.000Z',
                },
              ],
              total: 1,
              limit: 12,
              offset: 0,
              hasMore: false,
            },
          },
        }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<DashboardPage />, { queryClient: createFastQueryClient() })

    expect(await screen.findByText('restart: Lobby-01')).toBeInTheDocument()
    expect(screen.queryByText('No recent audit events')).not.toBeInTheDocument()
  })
})
