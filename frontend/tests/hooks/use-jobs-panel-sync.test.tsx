import { beforeEach, describe, expect, it, vi } from 'vitest'
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { JobStatus } from '@aelion/shared'
import '../utils/rpc-subscription-mock'
import { getRpcSubscriptionMocks } from '../utils/rpc-subscription-mock'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { makeJob, testAdmin, testUser } from '../utils/fixtures'
import { recentJobsQueryKey } from '@/lib/jobs-panel-cache'
import { useJobsPanelSync } from '@/hooks/use-jobs-panel-sync'

const { rpcMocks } = { rpcMocks: getRpcSubscriptionMocks() }

function createTestQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  })
}

function renderJobsPanelSync(queryClient = createTestQueryClient()) {
  function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  }

  const hook = renderHook(() => useJobsPanelSync(true), { wrapper: Wrapper })
  return { ...hook, queryClient }
}

describe('useJobsPanelSync', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    resetAuthStore()
    rpcMocks.lastOptions = null
    rpcMocks.lastCallbacks = null
  })

  it('subscribes to RPC job updates for the current user only', async () => {
    seedAuthUser(testUser)

    renderJobsPanelSync()

    await waitFor(() => {
      expect(rpcMocks.lastOptions).toMatchObject({
        enabled: true,
        includeJobs: true,
        includeAllJobs: false,
      })
    })
  })

  it('lets admins subscribe to all jobs', async () => {
    seedAuthUser(testAdmin)

    renderJobsPanelSync()

    await waitFor(() => {
      expect(rpcMocks.lastOptions).toMatchObject({
        includeAllJobs: true,
      })
    })
  })

  it('patches react-query caches when a job update arrives', async () => {
    seedAuthUser(testUser)

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 60_000 } },
    })
    queryClient.setQueryData(recentJobsQueryKey(false, testUser.id), [])
    renderJobsPanelSync(queryClient)

    await waitFor(() => expect(rpcMocks.lastCallbacks).not.toBeNull())

    rpcMocks.lastCallbacks?.onJobUpdated?.(
      makeJob({ id: 'job-live', progress: 75 }),
    )

    await waitFor(() => {
      expect(
        queryClient.getQueryData(recentJobsQueryKey(false, testUser.id)),
      ).toEqual([
        expect.objectContaining({ id: 'job-live', progress: 75 }),
      ])
      expect(queryClient.getQueryData(['job', 'job-live'])).toEqual(
        expect.objectContaining({ id: 'job-live', progress: 75 }),
      )
    })
  })

  it('ignores other users job updates unless jobs.read.all is granted', async () => {
    seedAuthUser(testUser)

    const queryClient = createTestQueryClient()
    renderJobsPanelSync(queryClient)

    await waitFor(() => expect(rpcMocks.lastCallbacks).not.toBeNull())

    rpcMocks.lastCallbacks?.onJobUpdated?.(
      makeJob({ id: 'foreign-job', createdBy: 'someone-else', progress: 99 }),
    )

    expect(queryClient.getQueryData(recentJobsQueryKey(false, testUser.id))).toBeUndefined()
    expect(queryClient.getQueryData(['job', 'foreign-job'])).toBeUndefined()
  })

  it('invalidates job stats when a job reaches a terminal state', async () => {
    seedAuthUser(testUser)

    const queryClient = createTestQueryClient()
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
    renderJobsPanelSync(queryClient)

    await waitFor(() => expect(rpcMocks.lastCallbacks).not.toBeNull())

    rpcMocks.lastCallbacks?.onJobUpdated?.(
      makeJob({
        id: 'job-failed',
        status: JobStatus.FAILED,
        progress: 100,
        error: 'Node unavailable for start',
      }),
    )

    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['job-stats'] })
    })
  })
})
