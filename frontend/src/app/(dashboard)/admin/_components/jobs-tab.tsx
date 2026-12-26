'use client'

import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, JobData, JobStats } from '@aelion/shared'
import { JobStatus, jobStatusToJSON, jobTypeToJSON } from '@aelion/shared'
import { normalizeJobStatus } from '@/lib/jobs-ui'
import { api } from '@/lib/api'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty, MetricStrip } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { 
  Boxes,
  RefreshCw,
  X,
  Clock,
  CheckCircle2,
  XCircle,
  Loader2,
  Search,
  Trash2,
  Eye,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
import { Skeleton } from '@/components/ui/skeleton'
import { RefreshButton } from '@/components/refresh-button'
import { BackendOfflineNotice } from './backend-offline-notice'

interface JobsTabProps {
  enabled: boolean
}

const statusConfig: Record<number, { 
  color: string
  badgeClass: string
  variant: 'default' | 'secondary' | 'destructive' | 'outline'
  icon: React.ElementType
}> = {
  [JobStatus.PENDING]: {
    color: 'text-warning',
    badgeClass: 'border-warning/30 bg-warning/10 text-warning',
    variant: 'outline',
    icon: Clock,
  },
  [JobStatus.PROCESSING]: {
    color: 'text-primary',
    badgeClass: 'border-primary/30 bg-primary/15 text-primary',
    variant: 'outline',
    icon: Loader2,
  },
  [JobStatus.COMPLETED]: {
    color: 'text-success',
    badgeClass: 'border-success/30 bg-success/15 text-success',
    variant: 'outline',
    icon: CheckCircle2,
  },
  [JobStatus.FAILED]: {
    color: 'text-current',
    badgeClass: '',
    variant: 'destructive',
    icon: XCircle,
  },
  [JobStatus.CANCELLED]: {
    color: 'text-muted-foreground',
    badgeClass: '',
    variant: 'secondary',
    icon: X,
  },
}

export function JobsTab({ enabled }: JobsTabProps) {
  const queryClient = useQueryClient()
  const [selectedJob, setSelectedJob] = useState<JobData | null>(null)
  const [filterStatus, setFilterStatus] = useState<string>('all')
  const [filterType, setFilterType] = useState<string>('all')
  const [searchQuery, setSearchQuery] = useState('')

  const { data: stats, isLoading: statsLoading } = useQuery<JobStats>({
    queryKey: ['job-stats'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<JobStats>>('/api/jobs/stats')
      return response.data.data as JobStats
    },
    enabled,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })

  const { data: jobs, isLoading: jobsLoading, isError, refetch, isFetching } = useQuery<JobData[]>({
    queryKey: ['jobs', filterStatus, filterType],
    queryFn: async () => {
      const params = new URLSearchParams()
      if (filterStatus !== 'all') params.append('status', filterStatus)
      if (filterType !== 'all') params.append('type', filterType)
      params.append('limit', '50')
      
      const response = await api.get<ApiResponse<JobData[]>>(`/api/jobs?${params.toString()}`)
      return response.data.data || []
    },
    enabled,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })

  const cancelJobMutation = useMutation({
    mutationFn: async (jobId: string) => {
      await api.delete(`/api/jobs/${jobId}`)
    },
    onSuccess: () => {
      toast.success('Job cancelled successfully')
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
      void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
    },
    onError: () => {
      toast.error('Failed to cancel job')
    },
  })

  const cleanupMutation = useMutation({
    mutationFn: async () => {
      await api.post('/api/jobs/cleanup')
    },
    onSuccess: () => {
      toast.success('Old jobs cleaned up successfully')
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
      void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
    },
    onError: () => {
      toast.error('Failed to cleanup jobs')
    },
  })

  const recoverStaleMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post<ApiResponse<{ recovered?: number; processingRecovered?: number }>>(
        '/api/jobs/maintenance',
        { action: 'recover-stale', staleMinutes: 35 },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      const total = (data?.recovered ?? 0) + (data?.processingRecovered ?? 0)
      toast.success(total > 0 ? `Recovered ${total} stale job(s)` : 'No stale jobs found')
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
      void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
    },
    onError: () => {
      toast.error('Failed to recover stale jobs')
    },
  })

  if (!enabled) {
    return (
      <PanelShell>
        <PanelBody>
          <PanelEmpty title="Access denied" description="You don't have permission to view jobs." />
        </PanelBody>
      </PanelShell>
    )
  }

  const filteredJobs = jobs?.filter((job) => {
    const typeLabel = typeof job.type === 'string' ? job.type : jobTypeToJSON(job.type)
    if (searchQuery && !typeLabel.toLowerCase().includes(searchQuery.toLowerCase())) {
      return false
    }
    return true
  })

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Background Jobs</h2>

      {isError && (
        <BackendOfflineNotice onRetry={() => refetch()} isRetrying={isFetching} />
      )}

      {statsLoading ? (
        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-16 w-full rounded-lg" />
          ))}
        </div>
      ) : (
        <MetricStrip
          items={[
            { key: 'total', label: 'Total Jobs', value: stats?.total || 0, icon: Boxes, tone: 'default' },
            { key: 'pending', label: 'Pending', value: stats?.pending || 0, icon: Clock, tone: 'warning' },
            {
              key: 'processing',
              label: 'Processing',
              value: stats?.processing || 0,
              icon: ({ className }) => <Loader2 className={cn(className, 'animate-spin')} />,
              tone: 'primary',
            },
            { key: 'completed', label: 'Completed', value: stats?.completed || 0, icon: CheckCircle2, tone: 'success' },
          ]}
        />
      )}

      <PanelShell>
        <PanelToolbar>
          <div className="flex flex-1 flex-wrap items-center gap-2">
            <div className="relative flex-1 max-w-sm">
              <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder="Search job type..."
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-9 h-8"
              />
            </div>
            
            <Select value={filterStatus} onValueChange={setFilterStatus}>
              <SelectTrigger className="w-40 h-8">
                <SelectValue placeholder="Status" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All Status</SelectItem>
                <SelectItem value="pending">Pending</SelectItem>
                <SelectItem value="processing">Processing</SelectItem>
                <SelectItem value="completed">Completed</SelectItem>
                <SelectItem value="failed">Failed</SelectItem>
                <SelectItem value="cancelled">Cancelled</SelectItem>
              </SelectContent>
            </Select>

            <Select value={filterType} onValueChange={setFilterType}>
              <SelectTrigger className="w-48 h-8">
                <SelectValue placeholder="Type" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All Types</SelectItem>
                <SelectItem value="server.start">Server Start</SelectItem>
                <SelectItem value="server.stop">Server Stop</SelectItem>
                <SelectItem value="server.restart">Server Restart</SelectItem>
                <SelectItem value="server.backup">Server Backup</SelectItem>
                <SelectItem value="system.cleanup">System Cleanup</SelectItem>
                <SelectItem value="template.sync">Template Sync</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              className="h-7 text-xs"
              onClick={() => recoverStaleMutation.mutate()}
              disabled={recoverStaleMutation.isPending}
            >
              <RefreshCw className={cn('h-3.5 w-3.5 mr-1.5', recoverStaleMutation.isPending && 'animate-spin')} />
              Recover Stale
            </Button>
            <Button
              variant="outline"
              size="sm"
              className="h-7 text-xs"
              onClick={() => cleanupMutation.mutate()}
              disabled={cleanupMutation.isPending}
            >
              {cleanupMutation.isPending ? (
                <Loader2 className="h-3.5 w-3.5 mr-1.5 animate-spin" />
              ) : (
                <Trash2 className="h-3.5 w-3.5 mr-1.5" />
              )}
              Clean Old Jobs
            </Button>
            <RefreshButton
              onRefresh={() => refetch()}
              isRefreshing={isFetching}
              iconOnly
              size="sm"
              className="h-7 w-7"
            />
          </div>
        </PanelToolbar>
        <PanelBody className="p-0">
          {jobsLoading ? (
            <div className="space-y-2 p-3">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-10 w-full" />
              ))}
            </div>
          ) : !filteredJobs?.length ? (
            <PanelEmpty icon={Boxes} title="No jobs found" className="py-4" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Type</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Progress</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead>Duration</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredJobs.map((job) => {
                  const jobStatus = normalizeJobStatus(job.status)
                  const config = statusConfig[jobStatus] || statusConfig[JobStatus.PENDING]
                  const Icon = config.icon
                  const typeLabel = typeof job.type === 'string' ? job.type : jobTypeToJSON(job.type)
                  const duration = job.completedAt
                    ? new Date(job.completedAt ?? '').getTime() - new Date(job.createdAt ?? '').getTime()
                    : null
                  const durationLabel = duration
                    ? `${Math.floor(duration / 1000)}s`
                    : job.startedAt
                      ? 'In progress'
                      : '-'

                  return (
                    <TableRow key={job.id}>
                      <TableCell className="font-medium">{typeLabel}</TableCell>
                      <TableCell>
                        <Badge variant={config.variant} className={cn('gap-1', config.badgeClass)}>
                          <Icon className={cn("h-3 w-3", config.color, jobStatus === JobStatus.PROCESSING && "animate-spin")} />
                          {jobStatusToJSON(jobStatus)}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-2">
                          <div className="w-24 h-2 bg-muted rounded-full overflow-hidden">
                            <div 
                              className={cn(
                                "h-full transition-all",
                                jobStatus === JobStatus.COMPLETED && "bg-success",
                                jobStatus === JobStatus.PROCESSING && "bg-primary",
                                jobStatus === JobStatus.FAILED && "bg-destructive",
                                jobStatus === JobStatus.CANCELLED && "bg-gray-500",
                              )}
                              style={{ width: `${job.progress}%` }}
                            />
                          </div>
                          <span className="text-xs text-muted-foreground">{job.progress}%</span>
                        </div>
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {new Date(job.createdAt ?? '').toLocaleString()}
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {durationLabel}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex items-center justify-end gap-1">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7"
                            onClick={() => setSelectedJob(job)}
                          >
                            <Eye className="h-4 w-4" />
                          </Button>
                          {(jobStatus === JobStatus.PENDING || jobStatus === JobStatus.PROCESSING) && (
                            <Button
                              variant="ghost"
                              size="icon"
                              className="h-7 w-7"
                              onClick={() => cancelJobMutation.mutate(job.id)}
                              disabled={cancelJobMutation.isPending}
                              title="Cancel job"
                            >
                              <X className="h-4 w-4" />
                            </Button>
                          )}
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          )}
        </PanelBody>
      </PanelShell>

      {/* Job Details Dialog */}
      <Dialog open={!!selectedJob} onOpenChange={(open) => !open && setSelectedJob(null)}>
        <DialogContent className="max-w-2xl max-h-[80vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Job Details</DialogTitle>
            <DialogDescription>ID: {selectedJob?.id}</DialogDescription>
          </DialogHeader>
          {selectedJob && (
            <div className="space-y-4">
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Type</p>
                  <p className="text-sm">
                    {typeof selectedJob.type === 'string' ? selectedJob.type : jobTypeToJSON(selectedJob.type)}
                  </p>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Status</p>
                  <Badge
                    variant={statusConfig[normalizeJobStatus(selectedJob.status)]?.variant}
                    className={statusConfig[normalizeJobStatus(selectedJob.status)]?.badgeClass}
                  >
                    {jobStatusToJSON(normalizeJobStatus(selectedJob.status))}
                  </Badge>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Priority</p>
                  <p className="text-sm">{selectedJob.priority}</p>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Progress</p>
                  <p className="text-sm">{selectedJob.progress}%</p>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Attempts</p>
                  <p className="text-sm">{selectedJob.attempts} / {selectedJob.maxAttempts}</p>
                </div>
                <div>
                  <p className="text-sm font-medium text-muted-foreground">Queue</p>
                  <p className="text-sm">{selectedJob.queueName}</p>
                </div>
              </div>

              <div>
                <p className="text-sm font-medium text-muted-foreground mb-2">Payload</p>
                <pre className="text-xs bg-muted p-3 rounded-md overflow-x-auto">
                  {JSON.stringify(selectedJob.payload, null, 2)}
                </pre>
              </div>

              {selectedJob.result !== undefined && (
                <div>
                  <p className="text-sm font-medium text-muted-foreground mb-2">Result</p>
                  <pre className="text-xs bg-muted p-3 rounded-md overflow-x-auto">
                    {JSON.stringify(selectedJob.result, null, 2)}
                  </pre>
                </div>
              )}

              {selectedJob.error && (
                <div>
                  <p className="text-sm font-medium text-destructive mb-2">Error</p>
                  <pre className="text-xs bg-destructive/10 text-destructive p-3 rounded-md overflow-x-auto">
                    {selectedJob.error}
                  </pre>
                </div>
              )}

              <div className="grid grid-cols-2 gap-4 text-xs text-muted-foreground">
                <div>
                  <p className="font-medium">Created</p>
                  <p>{new Date(selectedJob.createdAt ?? '').toLocaleString()}</p>
                </div>
                {selectedJob.startedAt && (
                  <div>
                    <p className="font-medium">Started</p>
                    <p>{new Date(selectedJob.startedAt ?? '').toLocaleString()}</p>
                  </div>
                )}
                {selectedJob.completedAt && (
                  <div>
                    <p className="font-medium">Completed</p>
                    <p>{new Date(selectedJob.completedAt ?? '').toLocaleString()}</p>
                  </div>
                )}
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}

