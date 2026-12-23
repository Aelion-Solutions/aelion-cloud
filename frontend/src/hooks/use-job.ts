'use client'

import { useQuery } from '@tanstack/react-query'
import type { ApiResponse, JobData } from '@aelion/shared'
import { api } from '@/lib/api'

export function useJob(jobId: string | null | undefined, enabled = true) {
  return useQuery<JobData>({
    queryKey: ['job', jobId],
    queryFn: async () => {
      const response = await api.get<ApiResponse<JobData>>(`/api/jobs/${jobId}`)
      return response.data.data as JobData
    },
    enabled: enabled && Boolean(jobId),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })
}
