'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import type { ApiResponse, NodeRemoteConfig } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import {
  ActionButton,
  SkeletonBlock,
  StatusMark,
  Tag,
  VantageDrawer,
} from '@/ui'
import { toast } from 'sonner'
import { Check, Send } from 'lucide-react'
import { cn } from '@/lib/utils'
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

const TAB_ITEMS = [
  { value: 'resources', label: 'Resources' },
  { value: 'backups', label: 'Snapshots' },
  { value: 'performance', label: 'Performance' },
  { value: 'features', label: 'Features' },
] as const

export function NodeRemoteConfigDialog({ node, open, onOpenChange }: NodeRemoteConfigDialogProps) {
  const queryClient = useQueryClient()
  const [draftConfig, setDraftConfig] = useState<NodeRemoteConfig | null>(null)

  const { data, isLoading, refetch } = useQuery({
    queryKey: ['node-remote-config', node.id],
    queryFn: async () => {
      const response = await api.get<ApiResponse<RemoteConfigResponse>>(
        `/api/nodes/${node.id}/remote-config`,
      )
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
    onSuccess: (result) => {
      toast.success(
        result.pushed
          ? 'Configuration saved and pushed to daemon'
          : 'Configuration saved (daemon offline)',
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
    value: unknown,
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
    <VantageDrawer
      open={open}
      onOpenChange={onOpenChange}
      size="2xl"
      title="Remote Configuration"
      description={
        <span className="flex flex-wrap items-center gap-2">
          <span className="truncate font-medium text-[var(--ae-text-primary)]">{node.name}</span>
          <StatusMark
            tone={node.isConnected ? 'live' : 'neutral'}
            label={node.isConnected ? 'Connected' : 'Offline'}
            variant="tag"
          />
          {data?.version !== undefined ? <Tag tone="mono">v{data.version}</Tag> : null}
          {data?.pushedAt ? (
            <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              Last pushed: {formatDateTime(data.pushedAt)}
            </span>
          ) : null}
        </span>
      }
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            {hasChanges ? <Tag tone="warn">Unsaved changes</Tag> : null}
          </div>
          <div className="flex items-center gap-2">
            <ActionButton
              variant="outline"
              size="sm"
              loading={pushMutation.isPending}
              leadingIcon={<Send size={14} strokeWidth={1.5} />}
              onClick={() => pushMutation.mutate()}
              disabled={!node.isConnected || pushMutation.isPending}
            >
              Push Config
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              loading={saveMutation.isPending}
              leadingIcon={<Check size={14} strokeWidth={1.5} />}
              onClick={handleSave}
              disabled={saveMutation.isPending || !hasChanges}
            >
              Save
            </ActionButton>
          </div>
        </div>
      }
    >
      {isLoading ? (
        <div className="space-y-3 py-2">
          <SkeletonBlock className="h-9 w-full" />
          <SkeletonBlock className="h-32 w-full" />
          <SkeletonBlock className="h-24 w-full" />
        </div>
      ) : (
        <TabsPrimitive.Root defaultValue="resources" className="flex flex-col gap-4">
          <TabsPrimitive.List
            aria-label="Remote configuration sections"
            className="grid w-full grid-cols-4 gap-1 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
          >
            {TAB_ITEMS.map((tab) => (
              <TabsPrimitive.Trigger
                key={tab.value}
                value={tab.value}
                className={cn(
                  'ae-hit-target inline-flex h-8 items-center justify-center rounded-[var(--ae-radius-sm)] px-2.5 text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]',
                  'transition-[color,background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  'hover:text-[var(--ae-text-primary)]',
                  'data-[state=active]:bg-[var(--ae-bg-surface)] data-[state=active]:text-[var(--ae-text-primary)] data-[state=active]:shadow-xs',
                )}
              >
                {tab.label}
              </TabsPrimitive.Trigger>
            ))}
          </TabsPrimitive.List>

          <TabsPrimitive.Content value="resources" className="outline-none">
            <ResourcesTab config={configForTabs} onUpdate={updateConfig} />
          </TabsPrimitive.Content>

          <TabsPrimitive.Content value="backups" className="outline-none">
            <SnapshotsTab config={configForTabs} onUpdate={updateConfig} />
          </TabsPrimitive.Content>

          <TabsPrimitive.Content value="performance" className="outline-none">
            <PerformanceTab config={configForTabs} onUpdate={updateConfig} />
          </TabsPrimitive.Content>

          <TabsPrimitive.Content value="features" className="outline-none">
            <FeaturesTab config={configForTabs} onUpdate={updateConfig} />
          </TabsPrimitive.Content>
        </TabsPrimitive.Root>
      )}
    </VantageDrawer>
  )
}
