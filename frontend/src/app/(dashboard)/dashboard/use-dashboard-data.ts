import { useQuery } from '@tanstack/react-query'
import type { ApiResponse, JobData, JobStats, Server as CloudServer, RestServerGroup, User } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import { api } from '@/lib/api'
import { getNodeAllocatableDiskMb, getNodeAllocatableMemoryMb } from '@/lib/node-capacity'
import { normalizeServersFromApi, getServerDisplayStatus, type NormalizedServer } from '@/lib/server-normalize'
import { JobStatus, ServerStatus } from '@aelion/shared'
import { useMemo } from 'react'
import {
  computeHostDisk,
  computeHostMemory,
  getMemoryThresholds,
  getPlatformStatus,
  PROBLEM_SERVER_STATUSES,
} from './dashboard-helpers'
import { countErrorGroups } from '@/lib/workload-health'

export interface DashboardPermissions {
  canReadServers: boolean
  canCreateServers: boolean
  canReadNodes: boolean
  canCreateNodes: boolean
  canReadGroups: boolean
  canReadTemplates: boolean
  canCreateTemplates: boolean
  canReadUsers: boolean
  canReadJobs: boolean
  canReadAudit: boolean
}

export function useDashboardData(permissions: DashboardPermissions) {
  const serversQuery = useQuery<NormalizedServer<CloudServer>[]>({
    queryKey: ['servers'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers')
      return normalizeServersFromApi(response.data.data)
    },
    enabled: permissions.canReadServers,
  })

  const nodesQuery = useQuery<NodeApiResponse[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<NodeApiResponse[]>>('/api/nodes')
      return response.data.data || []
    },
    enabled: permissions.canReadNodes,
  })

  const groupsQuery = useQuery<RestServerGroup[]>({
    queryKey: ['groups'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<RestServerGroup[]>>('/api/groups')
      return response.data.data || []
    },
    enabled: permissions.canReadGroups,
  })

  const usersQuery = useQuery<User[]>({
    queryKey: ['users'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<User[]>>('/api/users')
      return response.data.data || []
    },
    enabled: permissions.canReadUsers,
  })

  const jobsQuery = useQuery<JobData[]>({
    queryKey: ['dashboard-jobs'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<JobData[]>>('/api/jobs?limit=40')
      return response.data.data || []
    },
    enabled: permissions.canReadJobs,
    refetchInterval: 15_000,
  })

  const jobStatsQuery = useQuery<JobStats>({
    queryKey: ['job-stats'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<JobStats>>('/api/jobs/stats')
      return response.data.data as JobStats
    },
    enabled: permissions.canReadJobs,
    refetchInterval: 15_000,
  })

  const activityQuery = useQuery({
    queryKey: ['dashboard-audit'],
    queryFn: async () => {
      const response = await api.get<{
        data?:
          | import('./dashboard-helpers').AuditLogRow[]
          | { logs?: import('./dashboard-helpers').AuditLogRow[] }
      }>('/api/logs/audit?limit=12&offset=0')
      const payload = response.data.data
      return Array.isArray(payload) ? payload : (payload?.logs ?? [])
    },
    enabled: permissions.canReadAudit,
    refetchInterval: 30_000,
  })

  const servers = serversQuery.data
  const nodes = nodesQuery.data
  const groups = groupsQuery.data

  const metrics = useMemo(() => {
    const runningServers = servers?.filter((s) => getServerDisplayStatus(s) === ServerStatus.RUNNING).length ?? 0
    const stoppedServers = servers?.filter((s) => getServerDisplayStatus(s) === ServerStatus.STOPPED).length ?? 0
    const startingServers =
      servers?.filter((s) => {
        const st = getServerDisplayStatus(s)
        return st === ServerStatus.STARTING || st === ServerStatus.RESTARTING || st === ServerStatus.STOPPING
      }).length ?? 0
    const crashedServers = servers?.filter((s) => PROBLEM_SERVER_STATUSES.has(getServerDisplayStatus(s))).length ?? 0
    const errorGroups = permissions.canReadGroups ? countErrorGroups(groups) : 0
    const onlineNodes = nodes?.filter((n) => n.isConnected).length ?? 0
    const lockedNodes = nodes?.filter((n) => n.isLocked).length ?? 0
    const allocatableMemory = nodes?.reduce((t, n) => t + getNodeAllocatableMemoryMb(n), 0) ?? 0
    const allocatedMemory = nodes?.reduce((t, n) => t + (n.allocatedResources?.memory || 0), 0) ?? 0
    const memoryPercent = allocatableMemory > 0 ? (allocatedMemory / allocatableMemory) * 100 : 0
    const { memoryWarningAt, memoryCriticalAt } = getMemoryThresholds(nodes)
    const hostMemory = computeHostMemory(nodes)
    const hostDisk = computeHostDisk(nodes)
    const totalDisk = nodes?.reduce((t, n) => t + getNodeAllocatableDiskMb(n), 0) ?? 0
    const allocatedDisk = nodes?.reduce((t, n) => t + (n.allocatedResources?.disk || 0), 0) ?? 0
    const diskPercent = totalDisk > 0 ? (allocatedDisk / totalDisk) * 100 : 0
    const totalPlayers = servers?.reduce((t, s) => t + (s.currentPlayers || 0), 0) ?? 0
    const playerCapacity = servers?.reduce((t, s) => t + (s.maxPlayers || 0), 0) ?? 0
    const playerPercent = playerCapacity > 0 ? (totalPlayers / playerCapacity) * 100 : 0
    const nodeOnlinePercent = nodes?.length ? (onlineNodes / nodes.length) * 100 : 0
    const serversRunningPercent = servers?.length ? (runningServers / servers.length) * 100 : 0

    const platformStatus = getPlatformStatus({
      onlineNodes,
      totalNodes: nodes?.length ?? 0,
      memoryPercent,
      hostMemoryPercent: hostMemory?.usedPercent ?? null,
      memoryWarningAt,
      memoryCriticalAt,
      crashedCount: crashedServers,
      errorGroupCount: errorGroups,
      hasNodeData: permissions.canReadNodes && !nodesQuery.isLoading && !nodesQuery.isError,
    })

    return {
      runningServers,
      stoppedServers,
      startingServers,
      crashedServers,
      errorGroups,
      onlineNodes,
      lockedNodes,
      allocatableMemory,
      allocatedMemory,
      memoryPercent,
      memoryWarningAt,
      memoryCriticalAt,
      hostMemory,
      hostDisk,
      totalDisk,
      allocatedDisk,
      diskPercent,
      totalPlayers,
      playerCapacity,
      playerPercent,
      nodeOnlinePercent,
      serversRunningPercent,
      platformStatus,
    }
  }, [
    servers,
    nodes,
    groups,
    nodesQuery.isLoading,
    nodesQuery.isError,
    permissions.canReadNodes,
    permissions.canReadGroups,
  ])

  const activeJobs = useMemo(
    () =>
      jobsQuery.data?.filter(
        (j) => j.status === JobStatus.PENDING || j.status === JobStatus.PROCESSING,
      ) ?? [],
    [jobsQuery.data],
  )

  const recentFailedJobs = useMemo(
    () => jobsQuery.data?.filter((j) => j.status === JobStatus.FAILED).slice(0, 3) ?? [],
    [jobsQuery.data],
  )

  const lastCompletedJob = useMemo(
    () =>
      jobsQuery.data
        ?.filter((j) => j.status === JobStatus.COMPLETED)
        .sort((a, b) => {
          const at = new Date(a.completedAt || a.createdAt).getTime()
          const bt = new Date(b.completedAt || b.createdAt).getTime()
          return bt - at
        })[0],
    [jobsQuery.data],
  )

  const platformLoading =
    (permissions.canReadNodes && nodesQuery.isLoading)
    || (permissions.canReadServers && serversQuery.isLoading)
    || (permissions.canReadGroups && groupsQuery.isLoading)

  const isRefreshing =
    serversQuery.isFetching
    || nodesQuery.isFetching
    || groupsQuery.isFetching
    || usersQuery.isFetching
    || jobsQuery.isFetching
    || activityQuery.isFetching

  const refreshAll = () => {
    if (permissions.canReadServers) void serversQuery.refetch()
    if (permissions.canReadNodes) void nodesQuery.refetch()
    if (permissions.canReadGroups) void groupsQuery.refetch()
    if (permissions.canReadUsers) void usersQuery.refetch()
    if (permissions.canReadJobs) {
      void jobsQuery.refetch()
      void jobStatsQuery.refetch()
    }
    if (permissions.canReadAudit) void activityQuery.refetch()
  }

  return {
    serversQuery,
    nodesQuery,
    groupsQuery,
    usersQuery,
    jobsQuery,
    jobStatsQuery,
    activityQuery,
    servers,
    nodes,
    groups: groupsQuery.data,
    users: usersQuery.data,
    jobs: jobsQuery.data,
    metrics,
    activeJobs,
    recentFailedJobs,
    lastCompletedJob,
    platformLoading,
    isRefreshing,
    refreshAll,
  }
}
