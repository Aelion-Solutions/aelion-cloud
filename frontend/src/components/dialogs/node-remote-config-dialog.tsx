'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import type { NodeRemoteConfig } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@/components/ui/tabs'
import { Badge } from '@/components/ui/badge'
import { toast } from 'sonner'
import { Settings2, Send, Loader2, Check, Wifi, WifiOff } from 'lucide-react'
import {
  ResourcesTab,
  SnapshotsTab,
  PerformanceTab,
  FeaturesTab,
  DEFAULT_NODE_REMOTE_CONFIG,
} from './node-remote-config'

interface NodeRemoteConfigDialogProps {
  node: Pick<NodeApiResponse, 'id' | 'name' | 'isConnected'>
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface RemoteConfigResponse {
  config: NodeRemoteConfig
  version: number
  pushedAt: string | null
}

export function NodeRemoteConfigDialog({ node, open, onOpenChange }: NodeRemoteConfigDialogProps) {
  const queryClient = useQueryClient()
  const [draftConfig, setDraftConfig] = useState<NodeRemoteConfig | null>(null)

  const { data, isLoading, refetch } = useQuery({
    queryKey: ['node-remote-config', node.id],
    queryFn: async () => {
      const response = await api.get<ApiResponse<RemoteConfigResponse>>(`/api/nodes/${node.id}/remote-config`)
      return response.data.data as RemoteConfigResponse
    },
    enabled: open,
  })

  const baseConfig = { ...DEFAULT_NODE_REMOTE_CONFIG, ...(data?.config ?? {}) }
  const config = draftConfig ?? baseConfig
  const hasChanges = draftConfig !== null

  const saveMutation = useMutation({
    mutationFn: async (newConfig: NodeRemoteConfig) => {
      const response = await api.put(`/api/nodes/${node.id}/remote-config`, { config: newConfig })
      return response.data.data
    },
    onSuccess: (data) => {
      toast.success(
        data.pushed 
          ? 'Configuration saved and pushed to daemon' 
          : 'Configuration saved (daemon offline)'
      )
      setDraftConfig(null)
      void refetch()
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to save configuration'))
    },
  })

  const pushMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post(`/api/nodes/${node.id}/remote-config/push`)
      return response.data.data
    },
    onSuccess: () => {
      toast.success('Configuration pushed to daemon')
      void refetch()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to push configuration'))
    },
  })

  const updateConfig = <K extends keyof NodeRemoteConfig>(
    section: K,
    field: keyof NonNullable<NodeRemoteConfig[K]>,
    value: unknown
  ) => {
    setDraftConfig((prev) => {
      const nextConfig = prev ?? baseConfig

      return {
      ...nextConfig,
      [section]: {
        ...(nextConfig[section] as object),
        [field]: value,
      },
    } as NodeRemoteConfig
    })
  }

  const configForTabs = config as NodeRemoteConfig

  const handleSave = () => {
    saveMutation.mutate(configForTabs)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent size="lg" className="flex flex-col max-h-[90vh] overflow-hidden">
        <DialogHeader className="shrink-0">
          <div className="flex items-center gap-3">
            <div className="h-10 w-10 rounded-lg bg-primary/10 flex items-center justify-center">
              <Settings2 className="h-5 w-5 text-primary" />
            </div>
            <div className="flex-1 min-w-0">
              <DialogTitle>Remote Configuration</DialogTitle>
              <DialogDescription className="flex flex-wrap items-center gap-2 mt-1">
                <span className="truncate">{node.name}</span>
                {node.isConnected ? (
                  <Badge variant="outline" className="text-success border-success/30 shrink-0">
                    <Wifi className="h-3 w-3 mr-1" />
                    Connected
                  </Badge>
                ) : (
                  <Badge variant="outline" className="text-muted-foreground shrink-0">
                    <WifiOff className="h-3 w-3 mr-1" />
                    Offline
                  </Badge>
                )}
                {data?.version !== undefined && (
                  <Badge variant="secondary" className="shrink-0">v{data.version}</Badge>
                )}
              </DialogDescription>
              {data?.pushedAt && (
                <p className="text-xs text-muted-foreground mt-1">
                  Last pushed: {new Date(data.pushedAt).toLocaleString()}
                </p>
              )}
            </div>
          </div>
        </DialogHeader>

        {isLoading ? (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        ) : (
          <Tabs defaultValue="resources" className="flex flex-col min-h-0 flex-1">
            <TabsList className="grid w-full grid-cols-4 shrink-0">
              <TabsTrigger value="resources">Resources</TabsTrigger>
              <TabsTrigger value="backups">Snapshots</TabsTrigger>
              <TabsTrigger value="performance">Performance</TabsTrigger>
              <TabsTrigger value="features">Features</TabsTrigger>
            </TabsList>

            <div className="min-h-0 flex-1 max-h-[55vh] overflow-y-auto mt-4 pr-1">
              <TabsContent value="resources" className="mt-0">
                <ResourcesTab config={configForTabs} onUpdate={updateConfig} />
              </TabsContent>

              <TabsContent value="backups" className="mt-0">
                <SnapshotsTab config={configForTabs} onUpdate={updateConfig} />
              </TabsContent>

              <TabsContent value="performance" className="mt-0">
                <PerformanceTab config={configForTabs} onUpdate={updateConfig} />
              </TabsContent>

              <TabsContent value="features" className="mt-0">
                <FeaturesTab config={configForTabs} onUpdate={updateConfig} />
              </TabsContent>
            </div>
          </Tabs>
        )}

        <DialogFooter className="shrink-0 flex items-center justify-between border-t pt-4 mt-4">
          <div className="flex items-center gap-2">
            {hasChanges && (
              <Badge variant="outline" className="text-warning">
                Unsaved changes
              </Badge>
            )}
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => pushMutation.mutate()}
              disabled={!node.isConnected || pushMutation.isPending}
            >
              {pushMutation.isPending ? (
                <Loader2 className="h-4 w-4 mr-2 animate-spin" />
              ) : (
                <Send className="h-4 w-4 mr-2" />
              )}
              Push Config
            </Button>
            <Button
              onClick={handleSave}
              disabled={saveMutation.isPending || !hasChanges}
            >
              {saveMutation.isPending ? (
                <Loader2 className="h-4 w-4 mr-2 animate-spin" />
              ) : (
                <Check className="h-4 w-4 mr-2" />
              )}
              Save
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
