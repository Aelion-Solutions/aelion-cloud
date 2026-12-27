'use client'

import { useQueryClient } from '@tanstack/react-query'
import { JobStatus } from '@aelion/shared'
import type { JobData } from '@aelion/shared'
import { usePanelSubscription, type PanelJobUpdate } from '@/lib/rpc'
import {
  canReadAllJobs,
  canReadJobs,
  normalizeJobStatus,
} from '@/lib/jobs-ui'
import {
  panelJobToJobData,
  patchJobsListCache,
  patchRecentJobsList,
  recentJobsQueryKey,
} from '@/lib/jobs-panel-cache'
import { useAuthStore } from '@/stores/auth'

export function useJobsPanelSync(enabled = true): void {
  const queryClient = useQueryClient()
  const user = useAuthStore((state) => state.user)
  const showAllJobs = canReadAllJobs(user)
  const canSyncJobs = canReadJobs(user)

  usePanelSubscription(
    {
      enabled: enabled && canSyncJobs && Boolean(user?.id),
      includeJobs: true,
      includeAllJobs: showAllJobs,
    },
    {
      onConnect: () => {
        void queryClient.invalidateQueries({ queryKey: ['jobs'] })
        void queryClient.invalidateQueries({ queryKey: ['job'] })
        void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
      },
      onJobUpdated: (job) => {
        if (!user?.id) return
        if (!showAllJobs && job.createdBy !== user.id) return

        queryClient.setQueryData<JobData | undefined>(['job', job.id], (current) =>
          panelJobToJobData(job, current),
        )

        queryClient.setQueryData<PanelJobUpdate[]>(
          recentJobsQueryKey(showAllJobs, user.id),
          (current) => patchRecentJobsList(current, job),
        )

        queryClient.setQueriesData<JobData[]>(
          {
            predicate: (query) =>
              query.queryKey[0] === 'jobs'
              && query.queryKey[1] !== 'recent',
          },
          (current) => patchJobsListCache(current, job),
        )

        const status = normalizeJobStatus(job.status)
        if (
          status === JobStatus.COMPLETED
          || status === JobStatus.FAILED
          || status === JobStatus.CANCELLED
        ) {
          void queryClient.invalidateQueries({ queryKey: ['job-stats'] })

          // Belt-and-suspenders: deploy/lifecycle jobs may finish before/without a
          // status push the UI already applied - refresh server caches from REST.
          const serverJob =
            job.type === 'server.deploy'
            || job.type === 'server.start'
            || job.type === 'server.stop'
            || job.type === 'server.restart'
            || job.type === 'server.backup'
            || job.type === 'server.restore'
          if (serverJob) {
            void queryClient.invalidateQueries({ queryKey: ['servers'] })
            if (job.resourceId) {
              void queryClient.invalidateQueries({ queryKey: ['server', job.resourceId] })
            }
          }
          if (
            job.type === 'template.sync'
            || job.type === 'template.deploy'
            || job.type === 'group.template_rollout'
          ) {
            void queryClient.invalidateQueries({ queryKey: ['templates'] })
            void queryClient.invalidateQueries({ queryKey: ['groups'] })
          }
        }
      },
    },
  )
}
