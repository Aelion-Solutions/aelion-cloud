'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type {
  ApiResponse,
  RestProxyRelationRole,
  RestServerGroup,
  RestUpdateGroupRequest,
  ServerTemplate,
} from '@aelion/shared'
import {
  groupStatusToJSON,
  PROXY_RELATION_ROLE_OPTIONS_STRINGS,
  serverTypeToJSON,
} from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { SERVER_TYPE_OPTIONS, getServerTypeLabel } from '@/lib/runtime-options'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ResourceSlider, memoryPresets, playerPresets, formatMemory } from '@/components/ui/resource-slider'
import { GroupNodeSelector } from '@/components/group-node-selector'
import {
  DEFAULT_GROUP_PROXY_ROLE,
  GroupProxyRegistrationFields,
} from '@/components/group-proxy-registration-fields'
import { buildAutoScalingSummary } from '@/components/dialogs/create-group-dialog'
import { toast } from 'sonner'

const PLAYER_DISTRIBUTION_OPTIONS = [
  { value: 'fill_first', label: 'Fill first' },
  { value: 'balance', label: 'Balance' },
  { value: 'random', label: 'Random' },
  { value: 'round_robin', label: 'Round robin' },
  { value: 'lowest_ping', label: 'Lowest ping (falls back to balance)' },
] as const

function safeParseInt(raw: string, fallback: number): number {
  const parsed = Number.parseInt(raw, 10)
  return Number.isNaN(parsed) ? fallback : parsed
}

interface EditGroupDialogProps {
  group: RestServerGroup | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface EditGroupFormData {
  name: string
  description: string
  type: string
  templateId: string
  scalingEnabled: boolean
  scalingActive: boolean
  minInstances: number
  maxInstances: number
  minNonEmpty: number
  scaleUpThreshold: number
  scaleDownThreshold: number
  evaluationPeriod: number
  cooldownPeriod: number
  scaleUpIncrement: number
  scaleDownIncrement: number
  cores: number
  memory: number
  maxPlayers: number
  minecraftVersion: string
  playerDistribution: string
  preferredNodes: string[]
  excludeNodes: string[]
  proxyServerId: string
  proxyRole: RestProxyRelationRole
}

function readNodeSelectorList(value: unknown): string[] {
  if (!Array.isArray(value)) return []
  return value.filter((entry): entry is string => typeof entry === 'string')
}

function normalizeGroupStatus(status: RestServerGroup['status'] | undefined): string {
  if (status == null) return 'paused'
  if (typeof status === 'string') return status
  return groupStatusToJSON(status)
}

function readProxyRole(value: unknown): RestProxyRelationRole {
  if (typeof value === 'string' && PROXY_RELATION_ROLE_OPTIONS_STRINGS.includes(value)) {
    return value as RestProxyRelationRole
  }
  return DEFAULT_GROUP_PROXY_ROLE
}

function readPlayerDistribution(value: unknown): string {
  if (typeof value === 'string' && PLAYER_DISTRIBUTION_OPTIONS.some((option) => option.value === value)) {
    return value
  }
  return 'fill_first'
}

function getInitialGroupFormData(group: RestServerGroup | null): EditGroupFormData {
  const nodeSelector = group?.nodeSelector as { preferredNodes?: unknown; excludeNodes?: unknown } | null | undefined
  const serverConfig = group?.serverConfig as Record<string, unknown> | undefined
  return {
    name: group?.name || '',
    description: group?.description || '',
    type: typeof group?.type === 'string'
      ? group.type
      : (group?.type != null ? serverTypeToJSON(group.type as never) : 'java'),
    templateId: group?.templateId || '',
    scalingEnabled: group?.scaling?.enabled || false,
    scalingActive: normalizeGroupStatus(group?.status) === 'active',
    minInstances: group?.scaling?.minInstances ?? 1,
    maxInstances: group?.scaling?.maxInstances ?? 5,
    minNonEmpty: group?.scaling?.minNonEmpty ?? 0,
    scaleUpThreshold: group?.scaling?.scaleUpThreshold ?? 75,
    scaleDownThreshold: group?.scaling?.scaleDownThreshold ?? 25,
    evaluationPeriod: group?.scaling?.evaluationPeriod ?? 60,
    cooldownPeriod: group?.scaling?.cooldownPeriod ?? 60,
    scaleUpIncrement: group?.scaling?.scaleUpIncrement ?? 1,
    scaleDownIncrement: group?.scaling?.scaleDownIncrement ?? 1,
    memory: group?.serverConfig?.memory || 1024,
    cores: typeof group?.serverConfig?.cores === 'number' ? group.serverConfig.cores : 0,
    maxPlayers: group?.serverConfig?.maxPlayers || 20,
    minecraftVersion: group?.serverConfig?.version || '',
    playerDistribution: readPlayerDistribution(group?.playerDistribution),
    preferredNodes: readNodeSelectorList(nodeSelector?.preferredNodes),
    excludeNodes: readNodeSelectorList(nodeSelector?.excludeNodes),
    proxyServerId:
      typeof serverConfig?.proxyServerId === 'string' ? serverConfig.proxyServerId : '',
    proxyRole: readProxyRole(serverConfig?.proxyRole),
  }
}

export function EditGroupDialog({ group, open, onOpenChange }: EditGroupDialogProps) {
  const dialogKey = `${group?.id ?? 'none'}-${open ? 'open' : 'closed'}`

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <EditGroupDialogContent key={dialogKey} group={group} onOpenChange={onOpenChange} />
    </Dialog>
  )
}

function EditGroupDialogContent({ group, onOpenChange }: Pick<EditGroupDialogProps, 'group' | 'onOpenChange'>) {
  const queryClient = useQueryClient()
  const [activeTab, setActiveTab] = useState<'general' | 'resources' | 'scaling'>('general')
  const [formData, setFormData] = useState<EditGroupFormData>(() => getInitialGroupFormData(group))

  const minExceedsMax = formData.scalingEnabled && formData.minInstances > formData.maxInstances
  const thresholdsInvalid =
    formData.scalingEnabled && formData.scaleDownThreshold >= formData.scaleUpThreshold
  const hasValidationErrors = minExceedsMax || thresholdsInvalid

  const { data: templates } = useQuery<ServerTemplate[]>({
    queryKey: ['templates'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerTemplate[]>>('/api/templates')
      return response.data.data || []
    },
  })

  const updateMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      if (!group) {
        throw new Error('No group selected')
      }

      const nextServerConfig: RestUpdateGroupRequest['serverConfig'] = {
        ...(group?.serverConfig ?? {}),
        memory: data.memory,
        cores: data.cores,
        maxPlayers: data.maxPlayers,
        autoStart: group?.serverConfig?.autoStart ?? true,
        restartOnCrash: group?.serverConfig?.restartOnCrash ?? true,
        maxRestarts: group?.serverConfig?.maxRestarts ?? 3,
        jvmArgs: group?.serverConfig?.jvmArgs ?? [],
        serverArgs: group?.serverConfig?.serverArgs ?? [],
        environment: group?.serverConfig?.environment ?? {},
      };
      const trimmedVersion = data.minecraftVersion.trim();
      if (trimmedVersion) {
        nextServerConfig.version = trimmedVersion;
      } else {
        delete nextServerConfig.version;
      }

      if (data.proxyServerId) {
        nextServerConfig.proxyServerId = data.proxyServerId
        nextServerConfig.proxyRole = data.proxyRole
        nextServerConfig.proxyMode = true
      } else {
        delete nextServerConfig.proxyServerId
        delete nextServerConfig.proxyRole
      }

      const payload: RestUpdateGroupRequest = {
        name: data.name,
        description: data.description || undefined,
        type: data.type,
        templateId: data.templateId || undefined,
        scaling: {
          enabled: data.scalingEnabled,
          minInstances: data.minInstances,
          maxInstances: data.maxInstances,
          minNonEmpty: data.minNonEmpty,
          scalingMetric: 'utilization',
          scaleUpThreshold: data.scaleUpThreshold,
          scaleDownThreshold: data.scaleDownThreshold,
          evaluationPeriod: data.evaluationPeriod,
          cooldownPeriod: data.cooldownPeriod,
          scaleUpIncrement: data.scaleUpIncrement,
          scaleDownIncrement: data.scaleDownIncrement,
          schedule: [],
        },
        serverConfig: nextServerConfig,
        nodeSelector: {
          preferredNodes: data.preferredNodes,
          excludeNodes: data.excludeNodes,
        },
        status: data.scalingEnabled && data.scalingActive ? 'active' : 'paused',
        playerDistribution: data.playerDistribution,
      }
      const response = await api.put(`/api/groups/${group.id}`, payload)
      return response.data
    },
    onSuccess: () => {
      toast.success('Server group updated successfully')
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update group'))
    },
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!formData.name.trim()) {
      setActiveTab('general')
      return
    }
    if (hasValidationErrors) {
      setActiveTab('scaling')
      return
    }
    updateMutation.mutate(formData)
  }

  const scalingSummary = hasValidationErrors
    ? 'Fix the validation errors below before saving auto-scaling rules.'
    : buildAutoScalingSummary({
        enabled: formData.scalingEnabled,
        active: formData.scalingActive,
        minInstances: formData.minInstances,
        maxInstances: formData.maxInstances,
        minNonEmpty: formData.minNonEmpty,
        scaleUpThreshold: formData.scaleUpThreshold,
        scaleDownThreshold: formData.scaleDownThreshold,
        evaluationPeriod: formData.evaluationPeriod,
        cooldownPeriod: formData.cooldownPeriod,
        scaleUpIncrement: formData.scaleUpIncrement,
        scaleDownIncrement: formData.scaleDownIncrement,
      })

  return (
      <DialogContent className="sm:max-w-[640px]">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Edit Server Group</DialogTitle>
            <DialogDescription>
              Update group configuration and scaling settings.
            </DialogDescription>
          </DialogHeader>

          <Tabs
            value={activeTab}
            onValueChange={(value) => setActiveTab(value as 'general' | 'resources' | 'scaling')}
            className="mt-3"
          >
            <TabsList className="grid w-full grid-cols-3">
              <TabsTrigger value="general">General &amp; Template</TabsTrigger>
              <TabsTrigger value="resources">Resources &amp; Placement</TabsTrigger>
              <TabsTrigger value="scaling" className="gap-1.5">
                Auto-Scaling
                {hasValidationErrors && (
                  <span
                    aria-label="Validation error"
                    className="h-2 w-2 rounded-full bg-destructive"
                  />
                )}
              </TabsTrigger>
            </TabsList>

            <div className="max-h-[56vh] overflow-y-auto py-3 pr-2">
              <TabsContent
                value="general"
                forceMount
                className="mt-0 grid gap-3 data-[state=inactive]:hidden"
              >
                <div className="grid gap-2">
                  <Label htmlFor="name">Group Name</Label>
                  <Input
                    id="name"
                    value={formData.name}
                    onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                    required
                  />
                </div>

                <div className="grid gap-2">
                  <Label htmlFor="description">Description</Label>
                  <Textarea
                    id="description"
                    value={formData.description}
                    onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                    rows={2}
                  />
                </div>

                <div className="grid grid-cols-2 gap-4">
                  <div className="grid gap-2">
                    <Label htmlFor="type">Server Type</Label>
                    <Select
                      value={formData.type}
                      onValueChange={(value) => setFormData({ ...formData, type: value })}
                    >
                      <SelectTrigger className="w-full">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {SERVER_TYPE_OPTIONS.map((type) => (
                          <SelectItem key={type} value={serverTypeToJSON(type)}>
                            {getServerTypeLabel(type)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>

                  <div className="grid gap-2">
                    <Label htmlFor="template">Template <span className="text-destructive">*</span></Label>
                    <Select
                      value={formData.templateId}
                      onValueChange={(value) => setFormData({ ...formData, templateId: value })}
                    >
                      <SelectTrigger className="w-full">
                        <SelectValue placeholder="Select a template" />
                      </SelectTrigger>
                      <SelectContent>
                        {templates?.map((template) => (
                          <SelectItem key={template.id} value={template.id}>
                            {template.name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <p className="text-xs text-muted-foreground">
                      Template inherited by all servers in this group
                    </p>
                  </div>
                </div>

                <div className="space-y-2">
                  <Label htmlFor="minecraftVersion">Minecraft Version Override</Label>
                  <Input
                    id="minecraftVersion"
                    value={formData.minecraftVersion}
                    onChange={(e) => setFormData({ ...formData, minecraftVersion: e.target.value })}
                    placeholder="Inherit from template / instance defaults"
                  />
                  <p className="text-xs text-muted-foreground">
                    Optional. Overrides template version for new group servers (group → template → defaults).
                  </p>
                </div>
              </TabsContent>

              <TabsContent
                value="resources"
                forceMount
                className="mt-0 grid gap-4 data-[state=inactive]:hidden"
              >
                <div>
                  <Label className="text-sm font-medium">Server Configuration</Label>
                  <div className="grid gap-3 mt-3">
                    <ResourceSlider
                      label="Memory"
                      unit="MB"
                      min={512}
                      max={8192}
                      value={formData.memory}
                      onChange={(value) => setFormData({ ...formData, memory: value })}
                      formatValue={formatMemory}
                      presets={memoryPresets}
                      description="RAM allocated to each server in this group"
                    />
                    <ResourceSlider
                      label="CPU Cores"
                      min={0}
                      max={32}
                      step={0.5}
                      value={formData.cores}
                      onChange={(value) => setFormData({ ...formData, cores: value })}
                      formatValue={(v) => (v <= 0 ? 'None (shared)' : `${v} core${v === 1 ? '' : 's'}`)}
                      description="Reserved CPU cores per server (0 = no reservation, allows overcommit on the node)"
                    />
                    <ResourceSlider
                      label="Max Players"
                      min={1}
                      max={200}
                      value={formData.maxPlayers}
                      onChange={(value) => setFormData({ ...formData, maxPlayers: value })}
                      presets={playerPresets}
                      description="Maximum concurrent players per server"
                    />
                  </div>
                </div>

                <GroupProxyRegistrationFields
                  value={{
                    proxyServerId: formData.proxyServerId,
                    proxyRole: formData.proxyRole,
                  }}
                  onChange={(next) => setFormData({ ...formData, ...next })}
                  description="Optional. When members become running, they are added to this Velocity/Bungee server's backend list. Create the proxy as a normal server first."
                />

                <GroupNodeSelector
                  value={{
                    preferredNodes: formData.preferredNodes,
                    excludeNodes: formData.excludeNodes,
                  }}
                  onChange={(nodeSelector) => setFormData({
                    ...formData,
                    preferredNodes: nodeSelector.preferredNodes,
                    excludeNodes: nodeSelector.excludeNodes,
                  })}
                />
              </TabsContent>

              <TabsContent
                value="scaling"
                forceMount
                className="mt-0 grid gap-3 data-[state=inactive]:hidden"
              >
                <div
                  role="status"
                  data-testid="autoscaling-summary"
                  className={
                    hasValidationErrors
                      ? 'rounded-lg border border-destructive/40 bg-destructive/5 px-3 py-2.5 text-xs text-destructive'
                      : formData.scalingEnabled
                        ? 'rounded-lg border border-primary/30 bg-primary/5 px-3 py-2.5 text-xs text-foreground'
                        : 'rounded-lg border bg-muted/40 px-3 py-2.5 text-xs text-muted-foreground'
                  }
                >
                  {scalingSummary}
                </div>

                <div className="grid gap-2">
                  <Label htmlFor="playerDistribution">Player distribution</Label>
                  <Select
                    value={formData.playerDistribution}
                    onValueChange={(value) => setFormData({ ...formData, playerDistribution: value })}
                  >
                    <SelectTrigger className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {PLAYER_DISTRIBUTION_OPTIONS.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                          {option.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className="flex items-center justify-between rounded-lg border p-3 dark:border-border/50">
                  <div className="space-y-0.5">
                    <Label htmlFor="scalingEnabled" className="cursor-pointer">
                      {formData.scalingEnabled ? 'Autoscaled group' : 'Scaling off'}
                    </Label>
                    <p className="text-xs text-muted-foreground">
                      {formData.scalingEnabled
                        ? 'Scaler creates ephemeral servers'
                        : 'Group holds configuration only; no automatic capacity changes'}
                    </p>
                  </div>
                  <Switch
                    id="scalingEnabled"
                    checked={formData.scalingEnabled}
                    onCheckedChange={(checked) => setFormData({
                      ...formData,
                      scalingEnabled: checked,
                      scalingActive: checked ? formData.scalingActive : false,
                    })}
                  />
                </div>

                {formData.scalingEnabled && (
                  <div className="flex items-center justify-between rounded-lg border p-3 dark:border-border/50">
                    <div className="space-y-0.5">
                      <Label htmlFor="scalingActive" className="cursor-pointer">Resume Scaling</Label>
                      <p className="text-xs text-muted-foreground">Pause to stop automatic scale actions without disabling config</p>
                    </div>
                    <Switch
                      id="scalingActive"
                      checked={formData.scalingActive}
                      onCheckedChange={(checked) => setFormData({ ...formData, scalingActive: checked })}
                    />
                  </div>
                )}

                {formData.scalingEnabled && (
                  <div className="space-y-3">
                    <div className="grid grid-cols-2 gap-4">
                      <div className="grid gap-2">
                        <Label htmlFor="minInstances">Min Instances</Label>
                        <Input
                          id="minInstances"
                          type="number"
                          min={0}
                          value={formData.minInstances}
                          onChange={(e) => setFormData({ ...formData, minInstances: safeParseInt(e.target.value, 0) })}
                        />
                        <p className="text-xs text-muted-foreground">Never scale below this</p>
                      </div>
                      <div className="grid gap-2">
                        <Label htmlFor="maxInstances">Max Instances</Label>
                        <Input
                          id="maxInstances"
                          type="number"
                          min={1}
                          value={formData.maxInstances}
                          onChange={(e) => setFormData({ ...formData, maxInstances: safeParseInt(e.target.value, 1) })}
                        />
                        <p className="text-xs text-muted-foreground">Never scale above this</p>
                      </div>
                    </div>
                    {minExceedsMax && (
                      <p role="alert" className="text-xs text-destructive">
                        Min instances cannot exceed max instances.
                      </p>
                    )}

                    <div className="grid gap-2">
                      <Label htmlFor="minNonEmpty">Min Servers With Players</Label>
                      <Input
                        id="minNonEmpty"
                        type="number"
                        min={0}
                        value={formData.minNonEmpty}
                        onChange={(e) => setFormData({ ...formData, minNonEmpty: safeParseInt(e.target.value, 0) })}
                      />
                      <p className="text-xs text-muted-foreground">Keep at least this many servers with active players</p>
                    </div>

                    <div className="grid grid-cols-2 gap-4">
                      <div className="grid gap-2">
                        <Label htmlFor="scaleUpThreshold">Scale Up Threshold (%)</Label>
                        <Input
                          id="scaleUpThreshold"
                          type="number"
                          min={1}
                          max={100}
                          value={formData.scaleUpThreshold}
                          onChange={(e) => setFormData({ ...formData, scaleUpThreshold: safeParseInt(e.target.value, 1) })}
                        />
                        <p className="text-xs text-muted-foreground">Add servers above this %</p>
                      </div>
                      <div className="grid gap-2">
                        <Label htmlFor="scaleDownThreshold">Scale Down Threshold (%)</Label>
                        <Input
                          id="scaleDownThreshold"
                          type="number"
                          min={0}
                          max={99}
                          value={formData.scaleDownThreshold}
                          onChange={(e) => setFormData({ ...formData, scaleDownThreshold: safeParseInt(e.target.value, 0) })}
                        />
                        <p className="text-xs text-muted-foreground">Remove servers below this %</p>
                      </div>
                    </div>
                    {thresholdsInvalid && (
                      <p role="alert" className="text-xs text-destructive">
                        Scale down threshold must be lower than scale up threshold.
                      </p>
                    )}

                    <div className="grid grid-cols-2 gap-4">
                      <div className="grid gap-2">
                        <Label htmlFor="evaluationPeriod">Evaluation Period (sec)</Label>
                        <Input
                          id="evaluationPeriod"
                          type="number"
                          min={30}
                          value={formData.evaluationPeriod}
                          onChange={(e) => setFormData({ ...formData, evaluationPeriod: safeParseInt(e.target.value, 30) })}
                        />
                        <p className="text-xs text-muted-foreground">Time before scaling decision</p>
                      </div>
                      <div className="grid gap-2">
                        <Label htmlFor="cooldownPeriod">Cooldown Period (sec)</Label>
                        <Input
                          id="cooldownPeriod"
                          type="number"
                          min={30}
                          value={formData.cooldownPeriod}
                          onChange={(e) => setFormData({ ...formData, cooldownPeriod: safeParseInt(e.target.value, 30) })}
                        />
                        <p className="text-xs text-muted-foreground">Wait between scale actions</p>
                      </div>
                    </div>

                    <div className="grid grid-cols-2 gap-4">
                      <div className="grid gap-2">
                        <Label htmlFor="scaleUpIncrement">Scale Up By</Label>
                        <Input
                          id="scaleUpIncrement"
                          type="number"
                          min={1}
                          value={formData.scaleUpIncrement}
                          onChange={(e) => setFormData({ ...formData, scaleUpIncrement: safeParseInt(e.target.value, 1) })}
                        />
                        <p className="text-xs text-muted-foreground">Servers to add at once</p>
                      </div>
                      <div className="grid gap-2">
                        <Label htmlFor="scaleDownIncrement">Scale Down By</Label>
                        <Input
                          id="scaleDownIncrement"
                          type="number"
                          min={1}
                          value={formData.scaleDownIncrement}
                          onChange={(e) => setFormData({ ...formData, scaleDownIncrement: safeParseInt(e.target.value, 1) })}
                        />
                        <p className="text-xs text-muted-foreground">Servers to remove at once</p>
                      </div>
                    </div>
                  </div>
                )}
              </TabsContent>
            </div>
          </Tabs>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={updateMutation.isPending || hasValidationErrors}>
              {updateMutation.isPending ? 'Saving...' : 'Save Changes'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
  )
}
