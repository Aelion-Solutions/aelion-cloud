'use client'

import { useState, useMemo, useEffect } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, ServerTemplate, TemplateSyncStatus } from '@aelion/shared'
import { JobStatus } from '@aelion/shared'
import { TemplateCategory, templateCategoryToJSON } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { useJob } from '@/hooks/use-job'
import { toast } from 'sonner'
import { PageHeader, PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { ForbiddenState, isForbiddenError, getRequestIdFromError } from '@/components/forbidden-state'
import { Plus, FileCode, MoreVertical, MemoryStick, AlertCircle, HardDrive, FolderOpen, CloudUpload, Files, Clock, Play, Filter, Server, AlertTriangle, GitCompareArrows } from 'lucide-react'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { CreateTemplateDialog } from '@/components/dialogs/create-template-dialog'
import { EditTemplateDialog } from '@/components/dialogs/edit-template-dialog'
import { DeleteTemplateDialog } from '@/components/dialogs/delete-template-dialog'
import { TemplateFileManagerDialog } from '@/components/dialogs/template-file-manager-dialog'
import { TemplateSyncStatusDialog } from '@/components/dialogs/template-sync-status-dialog'
import { TemplateDriftDialog } from '@/components/dialogs/template-drift-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { ResourceCardGridSkeleton } from '@/components/ui/table-skeleton'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { TEMPLATE_CATEGORY_OPTIONS, getTemplateCategoryLabel } from '@/lib/runtime-options'
import { formatBytes, formatRelativeTime } from '@aelion/shared'

interface EditableTemplate extends ServerTemplate {
  allowedNodeIds: string[]
  revision?: number
}

interface TemplateSyncJobResponse {
  jobId: string
}

interface SyncSummary {
  synced: number
  total: number
  outdated: number
  errors: number
  status: 'synced' | 'partial' | 'none'
}

/**
 * Get sync status summary
 */
function getSyncSummary(nodeSync?: TemplateSyncStatus[]): SyncSummary {
  if (!nodeSync || nodeSync.length === 0) {
    return { synced: 0, total: 0, outdated: 0, errors: 0, status: 'none' };
  }
  const synced = nodeSync.filter(ns => (ns.status as unknown as string) === 'synced').length;
  const outdated = nodeSync.filter(ns => (ns.status as unknown as string) === 'outdated').length;
  const errors = nodeSync.filter(ns => (ns.status as unknown as string) === 'error').length;
  const total = nodeSync.length;
  return {
    synced,
    total,
    outdated,
    errors,
    status: synced === total ? 'synced' : synced > 0 ? 'partial' : 'none'
  };
}

export default function TemplatesPage() {
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  const [editTemplate, setEditTemplate] = useState<EditableTemplate | null>(null)
  const [deleteTemplate, setDeleteTemplate] = useState<EditableTemplate | null>(null)
  const [fileManagerTemplateId, setFileManagerTemplateId] = useState<string | null>(null)
  const [categoryFilter, setCategoryFilter] = useState<string>('all')
  const [syncingTemplate, setSyncingTemplate] = useState<string | null>(null)
  const [activeSyncJobId, setActiveSyncJobId] = useState<string | null>(null)
  const [syncStatusDialogOpen, setSyncStatusDialogOpen] = useState(false)
  const [selectedTemplateForSync, setSelectedTemplateForSync] = useState<EditableTemplate | null>(null)
  const [selectedTemplateForDrift, setSelectedTemplateForDrift] = useState<EditableTemplate | null>(null)

  const { data: templates, isLoading, isError, error, refetch, isFetching } = useQuery<EditableTemplate[]>({
    queryKey: ['templates'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<EditableTemplate[]>>('/api/templates')
      return response.data.data || []
    },
  })

  const { data: syncJob } = useJob(activeSyncJobId, !!activeSyncJobId)

  useEffect(() => {
    if (!syncJob || !activeSyncJobId) return

    if (syncJob.status === JobStatus.COMPLETED) {
      toast.success('Template sync completed')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      setSyncingTemplate(null)
      setActiveSyncJobId(null)
    } else if (syncJob.status === JobStatus.FAILED) {
      toast.error(syncJob.error || 'Template sync failed')
      setSyncingTemplate(null)
      setActiveSyncJobId(null)
    }
  }, [syncJob, activeSyncJobId, queryClient])

  const syncMutation = useMutation({
    mutationFn: async (templateId: string) => {
      const response = await api.post<ApiResponse<TemplateSyncJobResponse>>(`/api/templates/${templateId}/sync`, { syncAll: true })
      return response.data.data
    },
    onSuccess: (data) => {
      if (data?.jobId) {
        setActiveSyncJobId(data.jobId)
        toast.info('Template sync started', { description: 'This may take a second.' })
      } else {
        toast.error('Failed to queue template sync')
        setSyncingTemplate(null)
      }
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to sync template'))
      setSyncingTemplate(null)
    },
  })

  const handleSync = (templateId: string) => {
    setSyncingTemplate(templateId)
    syncMutation.mutate(templateId)
  }

  // Filter templates by category
  const filteredTemplates = useMemo(() => {
    if (!templates) return []
    if (categoryFilter === 'all') return templates
    return templates.filter((template) => (template.category as unknown as string) === categoryFilter)
  }, [templates, categoryFilter])
  
  const fileManagerTemplate = fileManagerTemplateId 
    ? templates?.find((template) => template.id === fileManagerTemplateId) 
    : null

  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <PageHeader
            title="Templates"
            description="Server templates for quick deployment"
          />
          <ForbiddenState
            resource="Templates"
            requestId={getRequestIdFromError(error)}
            description="You don't have permission to view server templates."
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <PageHeader
          title="Templates"
          description="Server templates for quick deployment"
        />
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={AlertCircle}
              title="Failed to load templates"
              description={error instanceof Error ? error.message : 'An unexpected error occurred'}
              action={
                <RefreshButton onRefresh={() => refetch()} isRefreshing={isFetching} variant="outline" label="Retry" />
              }
            />
          </PanelBody>
        </PanelShell>
      </div>
    )
  }

  return (
    <div className="space-y-4 page-enter">
      <PageHeader
        title="Templates"
        description="Server templates for quick deployment"
        actions={
          <>
            <RefreshButton
              iconOnly
              onRefresh={() => refetch()}
            />
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4 mr-2" />
              Create Template
            </Button>
          </>
        }
      />

      {/* Category Filter */}
      {isLoading ? (
        <div className="flex items-center gap-2">
          <Filter className="h-4 w-4 text-muted-foreground" />
          <Skeleton className="h-10 w-[200px]" />
        </div>
      ) : (
        <div className="flex items-center gap-2">
          <Filter className="h-4 w-4 text-muted-foreground" />
          <Select value={categoryFilter} onValueChange={setCategoryFilter}>
            <SelectTrigger className="w-[200px]">
              <SelectValue placeholder="Filter by category" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All Categories</SelectItem>
              {TEMPLATE_CATEGORY_OPTIONS.map((category) => (
                <SelectItem key={category} value={templateCategoryToJSON(category)}>
                  {getTemplateCategoryLabel(category)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {categoryFilter !== 'all' && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setCategoryFilter('all')}
            >
              Clear
            </Button>
          )}
        </div>
      )}

      {isLoading ? (
        <ResourceCardGridSkeleton cards={6} variant="template" />
      ) : !templates?.length ? (
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={FileCode}
              title="No templates created"
              action={
                <Button onClick={() => setCreateOpen(true)}>
                  <Plus className="h-4 w-4 mr-2" />
                  Create your first template
                </Button>
              }
            />
          </PanelBody>
        </PanelShell>
      ) : !filteredTemplates?.length ? (
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={Filter}
              title="No templates found"
              description="No templates match the selected category"
              action={
                <Button onClick={() => setCategoryFilter('all')} variant="outline">
                  Clear Filter
                </Button>
              }
            />
          </PanelBody>
        </PanelShell>
      ) : (
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3 animate-stagger">
          {filteredTemplates?.map((template) => {
            const syncSummary = getSyncSummary(template.nodeSync);
            const needsSync = syncSummary.total > 0 && syncSummary.status !== 'synced';
            const isEmpty = (template.fileCount ?? 0) === 0;
            return (
              <PanelShell key={template.id} className="hover-subtle">
                <PanelToolbar>
                  <div className="flex items-center justify-between w-full gap-2">
                    <div className="flex items-center gap-2 min-w-0">
                      <p className="text-sm font-medium truncate">{template.name}</p>
                      {template.revision != null && (
                        <Badge variant="outline" className="text-xs shrink-0">
                          rev {template.revision}
                        </Badge>
                      )}
                    </div>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="ghost" size="icon">
                          <MoreVertical className="h-4 w-4" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onClick={() => setEditTemplate(template)}>
                          Edit
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setFileManagerTemplateId(template.id)}>
                          <FolderOpen className="h-4 w-4 mr-2" />
                          Manage Files
                        </DropdownMenuItem>
                        <DropdownMenuItem 
                          onClick={() => handleSync(template.id)}
                          disabled={syncingTemplate === template.id}
                        >
                          <CloudUpload className="h-4 w-4 mr-2" />
                          {syncingTemplate === template.id ? 'Syncing...' : 'Sync to Nodes'}
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setSelectedTemplateForDrift(template)}>
                          <GitCompareArrows className="h-4 w-4 mr-2" />
                          Check Drift
                        </DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem 
                          className="text-destructive"
                          onClick={() => setDeleteTemplate(template)}
                        >
                          Delete
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </div>
                </PanelToolbar>
                <PanelBody className="space-y-3">
                  {isEmpty && (
                    <Alert variant="destructive" className="py-2">
                      <AlertTriangle className="h-4 w-4" />
                      <AlertDescription className="text-xs">
                        No files uploaded - add files before deploying or rolling out.
                      </AlertDescription>
                    </Alert>
                  )}
                  {template.description && (
                    <p className="text-sm text-muted-foreground line-clamp-2">{template.description}</p>
                  )}
                  
                  <div className="flex items-center justify-between text-sm">
                    <span className="text-muted-foreground">Software</span>
                    <Badge variant="outline" className="capitalize">
                      {template.serverSoftware || template.type}
                    </Badge>
                  </div>

                  <div className="flex items-center justify-between text-sm">
                    <span className="text-muted-foreground">Minecraft</span>
                    <span>{template.minecraftVersion || template.version}</span>
                  </div>

                  <div className="flex items-center justify-between text-sm">
                    <span className="text-muted-foreground">Category</span>
                    <Badge variant="secondary" className="capitalize">
                      {getTemplateCategoryLabel(template.category || TemplateCategory.GAME)}
                    </Badge>
                  </div>

                  <div className="flex items-center justify-between text-sm">
                    <span className="text-muted-foreground flex items-center gap-1">
                      <Server className="h-3.5 w-3.5" /> Nodes
                    </span>
                    <span>
                      {(() => {
                        const allowedNodeIds = template.allowedNodeIds ?? []
                        return allowedNodeIds.length > 0 
                          ? `${allowedNodeIds.length} allowed` 
                          : 'All nodes'
                      })()}
                    </span>
                  </div>

                  <div className="flex items-center justify-between text-sm">
                    <span className="text-muted-foreground flex items-center gap-1">
                      <Files className="h-3.5 w-3.5" /> Files
                    </span>
                    <span>
                      {template.fileCount || 0} files
                      {template.totalSize > 0 && (
                        <span className="text-muted-foreground ml-1">
                          ({formatBytes(template.totalSize)})
                        </span>
                      )}
                    </span>
                  </div>

                  {template.entryPointJar && (
                    <div className="flex items-center justify-between text-sm">
                      <span className="text-muted-foreground flex items-center gap-1">
                        <Play className="h-3.5 w-3.5" /> Entry Point
                      </span>
                      <Tooltip>
                        <TooltipTrigger>
                          <span className="max-w-32 truncate font-mono text-xs text-success">
                            {template.entryPointJar.split('/').pop()}
                          </span>
                        </TooltipTrigger>
                        <TooltipContent>
                          {template.entryPointJar}
                        </TooltipContent>
                      </Tooltip>
                    </div>
                  )}

                  <div className="flex items-center justify-between text-sm">
                    <span className="text-muted-foreground flex items-center gap-1">
                      <HardDrive className="h-3.5 w-3.5" /> Synced
                    </span>
                    <div className="flex items-center gap-1.5">
                      {(syncSummary.outdated > 0 || syncSummary.errors > 0) && (
                        <span className="text-xs">
                          {syncSummary.outdated > 0 && (
                            <Badge variant="secondary" className="bg-warning/10 text-warning text-xs">
                              {syncSummary.outdated} outdated
                            </Badge>
                          )}
                          {syncSummary.errors > 0 && (
                            <Badge variant="destructive" className="text-xs ml-1">
                              {syncSummary.errors} error{syncSummary.errors > 1 ? 's' : ''}
                            </Badge>
                          )}
                        </span>
                      )}
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <Button
                            variant="ghost"
                            size="sm"
                            className="h-auto p-0 text-xs"
                            onClick={() => {
                              setSelectedTemplateForSync(template)
                              setSyncStatusDialogOpen(true)
                            }}
                          >
                            <Badge 
                              variant={
                                syncSummary.status === 'synced' ? 'default' :
                                syncSummary.status === 'partial' ? 'secondary' : 'outline'
                              }
                              className="cursor-pointer hover:opacity-80"
                            >
                              {syncSummary.total > 0 
                                ? `${syncSummary.synced}/${syncSummary.total} nodes`
                                : 'No nodes'
                              }
                            </Badge>
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>
                          {syncSummary.total > 0 
                            ? `Template synced to ${syncSummary.synced} of ${syncSummary.total} nodes. Click for details.`
                            : 'No nodes registered yet'
                          }
                        </TooltipContent>
                      </Tooltip>
                    </div>
                  </div>

                  <div className="flex items-center justify-between text-sm">
                    <span className="text-muted-foreground flex items-center gap-1">
                      <GitCompareArrows className="h-3.5 w-3.5" /> Fleet Drift
                    </span>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-6 px-2 text-xs"
                      onClick={() => setSelectedTemplateForDrift(template)}
                    >
                      <GitCompareArrows className="h-3 w-3 mr-1" />
                      Check Drift
                    </Button>
                  </div>

                  {needsSync && (
                    <Button
                      size="sm"
                      className="w-full"
                      disabled={syncingTemplate === template.id}
                      onClick={() => handleSync(template.id)}
                    >
                      <CloudUpload className="h-4 w-4 mr-2" />
                      {syncingTemplate === template.id ? 'Syncing…' : 'Sync now'}
                    </Button>
                  )}

                  <div className="flex items-center gap-4 pt-2 text-sm text-muted-foreground border-t">
                    <span className="flex items-center gap-1">
                      <MemoryStick className="h-4 w-4" />
                      {template.defaultConfig?.memory || 1024} MB
                    </span>
                    <span className="flex items-center gap-1">
                      <Clock className="h-3.5 w-3.5" />
                      {formatRelativeTime(template.updatedAt ?? '')}
                    </span>
                    {template.usageCount && template.usageCount.groups != null && template.usageCount.groups > 0 && (
                      <span className="ml-auto text-xs">
                        Used by {template.usageCount.groups} group{template.usageCount.groups > 1 ? 's' : ''}
                      </span>
                    )}
                  </div>
                </PanelBody>
              </PanelShell>
            );
          })}
        </div>
      )}

      <CreateTemplateDialog open={createOpen} onOpenChange={setCreateOpen} />
      {editTemplate && (
        <EditTemplateDialog 
          template={editTemplate} 
          open={!!editTemplate} 
          onOpenChange={(open) => !open && setEditTemplate(null)} 
        />
      )}
      {deleteTemplate && (
        <DeleteTemplateDialog 
          template={deleteTemplate} 
          open={!!deleteTemplate} 
          onOpenChange={(open) => !open && setDeleteTemplate(null)} 
        />
      )}
      {fileManagerTemplate && (
        <TemplateFileManagerDialog
          template={fileManagerTemplate}
          open={!!fileManagerTemplateId}
          onOpenChange={(open) => !open && setFileManagerTemplateId(null)}
        />
      )}
      {selectedTemplateForSync && (
        <TemplateSyncStatusDialog
          open={syncStatusDialogOpen}
          onOpenChange={setSyncStatusDialogOpen}
          templateId={selectedTemplateForSync.id}
          templateName={selectedTemplateForSync.name}
        />
      )}
      {selectedTemplateForDrift && (
        <TemplateDriftDialog
          open={!!selectedTemplateForDrift}
          onOpenChange={(open) => !open && setSelectedTemplateForDrift(null)}
          templateId={selectedTemplateForDrift.id}
          templateName={selectedTemplateForDrift.name}
        />
      )}
    </div>
  )
}

