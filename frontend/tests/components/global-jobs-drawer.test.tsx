import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { JobStatus } from '@aelion/shared'
import { getTestMocks } from '../vitest.mocks'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { renderWithProviders } from '../utils/render'
import { jobManagerUser, makeJob, testAdmin, testUser } from '../utils/fixtures'
import { recentJobsQueryKey } from '@/lib/jobs-panel-cache'
import { GlobalJobsDrawer } from '@/components/layout/global-jobs-drawer'

const { apiMocks, toastMocks } = getTestMocks()

function mockJobsList(jobs: ReturnType<typeof makeJob>[]) {
  apiMocks.get.mockImplementation((url: string) => {
    if (url.startsWith('/api/jobs')) {
      return Promise.resolve({ data: { data: jobs } })
    }
    return Promise.reject(new Error(`unmocked GET ${url}`))
  })
}

describe('GlobalJobsDrawer', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    resetAuthStore()
    apiMocks.get.mockReset()
    apiMocks.post.mockReset()
  })

  it('renders nothing for users without jobs.read', () => {
    seedAuthUser({
      ...testUser,
      permissions: ['servers.read'],
    })

    renderWithProviders(<GlobalJobsDrawer />)

    expect(screen.queryByRole('button', { name: /jobs/i })).not.toBeInTheDocument()
    expect(apiMocks.get).not.toHaveBeenCalled()
  })

  it('loads the signed-in user jobs and opens the drawer', async () => {
    seedAuthUser(testUser)
    mockJobsList([makeJob()])

    renderWithProviders(<GlobalJobsDrawer />)

    expect(await screen.findByRole('button', { name: /jobs/i })).toBeInTheDocument()

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(
        expect.stringContaining('/api/jobs?'),
      )
      const url = String(apiMocks.get.mock.calls[0]?.[0])
      expect(url).toContain('createdBy=user-1')
    })

    fireEvent.click(screen.getByRole('button', { name: /jobs/i }))

    expect(await screen.findByText('Background jobs')).toBeInTheDocument()
    expect(screen.getByText('Live activity for jobs you created.')).toBeInTheDocument()
    expect(screen.getByText('Start Server')).toBeInTheDocument()
    expect(screen.getByText(/server: srv-1/)).toBeInTheDocument()
  })

  it('reflects pushed job updates from the react-query cache', async () => {
    seedAuthUser(testUser)
    mockJobsList([])

    const { queryClient } = renderWithProviders(<GlobalJobsDrawer />)

    await waitFor(() => expect(apiMocks.get).toHaveBeenCalled())

    queryClient.setQueryData(
      recentJobsQueryKey(false, testUser.id),
      [makeJob({ id: 'job-live', progress: 75 })],
    )

    fireEvent.click(await screen.findByRole('button', { name: /jobs/i }))

    expect(await screen.findByText('75%')).toBeInTheDocument()
  })

  it('lets admins load all jobs and skip createdBy filtering', async () => {
    seedAuthUser(testAdmin)
    mockJobsList([makeJob({ createdBy: 'other-user' })])

    renderWithProviders(<GlobalJobsDrawer />)

    await waitFor(() => {
      const url = String(apiMocks.get.mock.calls[0]?.[0])
      expect(url).not.toContain('createdBy=')
    })

    fireEvent.click(await screen.findByRole('button', { name: /jobs/i }))

    expect(await screen.findByText('Live activity for all recent jobs.')).toBeInTheDocument()
    expect(screen.getByText('Start Server')).toBeInTheDocument()
  })

  it('announces terminal job failures via toast', async () => {
    seedAuthUser(testUser)
    mockJobsList([])

    const { queryClient } = renderWithProviders(<GlobalJobsDrawer />)

    // Wait until the initial empty fetch has seeded (no toast for existing terminals).
    await waitFor(() => expect(apiMocks.get).toHaveBeenCalled())
    await waitFor(() => {
      expect(queryClient.getQueryState(recentJobsQueryKey(false, testUser.id))?.status).toBe('success')
    })

    queryClient.setQueryData(
      recentJobsQueryKey(false, testUser.id),
      [
        makeJob({
          id: 'job-failed',
          status: JobStatus.FAILED,
          progress: 100,
          error: 'Node unavailable for start',
        }),
      ],
    )

    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(
        'Job failed: Start Server',
        expect.objectContaining({
          description: 'Node unavailable for start',
        }),
      )
    })
  })

  it('clears terminal jobs when maintenance is allowed', async () => {
    seedAuthUser(jobManagerUser)
    mockJobsList([
      makeJob({ id: 'active', status: JobStatus.PROCESSING }),
      makeJob({ id: 'done', status: JobStatus.COMPLETED, progress: 100 }),
    ])
    apiMocks.post.mockResolvedValue({ data: { data: { cleared: 1 } } })

    renderWithProviders(<GlobalJobsDrawer />)

    fireEvent.click(await screen.findByRole('button', { name: /jobs/i }))

    const clearButton = await screen.findByRole('button', { name: /clear done/i })
    fireEvent.click(clearButton)

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/jobs/maintenance', {
        action: 'clear-terminal',
      })
    })

    const drawer = screen.getByRole('dialog')
    expect(within(drawer).getByText('Start Server')).toBeInTheDocument()
    expect(within(drawer).queryByText('100%')).not.toBeInTheDocument()
  })
})
