'use client'

import { useState } from 'react'
import Link from 'next/link'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type {
  ApiResponse,
  RestCreateGroupRequest,
  RestProxyRelationRole,
  ServerTemplate,
} from '@aelion/shared'
import {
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
import { ResourceSlider, memoryPresets, playerPresets, formatMemory } from '@/components/ui/resource-slider'
import { GroupNodeSelector } from '@/components/group-node-selector'
import {
  DEFAULT_GROUP_PROXY_ROLE,
  GroupProxyRegistrationFields,
} from '@/components/group-proxy-registration-fields'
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

interface CreateGroupDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface CreateGroupFormData {
  name: string
  description: string
  type: string
  templateId: string
  scalingEnabled: boolean
  minInstances: number
  maxInstances: number
  minNonEmpty: number
  scalingMetric: string
  scaleUpThreshold: number
  scaleDownThreshold: number
  evaluationPeriod: number
  cooldownPeriod: number
  scaleUpIncrement: number
  scaleDownIncrement: number
  memory: number
  cores: number
  maxPlayers: number
  playerDistribution: string
  preferredNodes: string[]
  excludeNodes: string[]
  proxyServerId: string
  proxyRole: RestProxyRelationRole
}

export function CreateGroupDialog({ open, onOpenChange }: CreateGroupDialogProps) {
  const queryClient = useQueryClient()
  
  const [formData, setFormData] = useState<CreateGroupFormData>({
    name: '',
    description: '',
    type: 'java',
    templateId: '',
    // Scaling config
    scalingEnabled: false,
    minInstances: 1,
    maxInstances: 5,
    minNonEmpty: 0,
    scalingMetric: 'utilization',
    scaleUpThreshold: 75,
    scaleDownThreshold: 25,
    evaluationPeriod: 60,
    cooldownPeriod: 60,
    scaleUpIncrement: 1,
    scaleDownIncrement: 1,
    playerDistribution: 'balance',
    // Server config
    memory: 1024,
    cores: 0,
    maxPlayers: 20,
    preferredNodes: [],
    excludeNodes: [],
    proxyServerId: '',
    proxyRole: DEFAULT_GROUP_PROXY_ROLE,
  })

  const { data: templates, isLoading: templatesLoading } = useQuery<ServerTemplate[]>({
    queryKey: ['templates'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerTemplate[]>>('/api/templates')
      return response.data.data || []
    },
  })

  const hasNoTemplates = !templatesLoading && (templates?.length ?? 0) === 0
  const minExceedsMax = formData.scalingEnabled && formData.minInstances > formData.maxInstances
  const thresholdsInvalid =
    formData.scalingEnabled && formData.scaleDownThreshold >= formData.scaleUpThreshold
  const hasValidationErrors = minExceedsMax || thresholdsInvalid

  const createMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      const payload: RestCreateGroupRequest = {
        name: data.name,
        description: data.description || undefined,
        type: data.type,
        templateId: data.templateId,
        scaling: {
          enabled: data.scalingEnabled,
          minInstances: data.minInstances,
          maxInstances: data.maxInstances,
          minNonEmpty: data.minNonEmpty,
          scalingMetric: data.scalingMetric,
          scaleUpThreshold: data.scaleUpThreshold,
          scaleDownThreshold: data.scaleDownThreshold,
          evaluationPeriod: data.evaluationPeriod,
          cooldownPeriod: data.cooldownPeriod,
          scaleUpIncrement: data.scaleUpIncrement,
          scaleDownIncrement: data.scaleDownIncrement,
          schedule: [],
        },
        serverConfig: {
          memory: data.memory,
          cores: data.cores,
          maxPlayers: data.maxPlayers,
          autoStart: true,
          restartOnCrash: true,
          maxRestarts: 3,
          jvmArgs: [],
          serverArgs: [],
          environment: {},
          ...(data.proxyServerId
            ? {
                proxyServerId: data.proxyServerId,
                proxyRole: data.proxyRole,
                proxyMode: true,
              }
            : {}),
        },
        nodeSelector: {
          preferredNodes: data.preferredNodes,
          excludeNodes: data.excludeNodes,
        },
        playerDistribution: data.playerDistribution,
      }
      const response = await api.post('/api/groups', payload)
      return response.data
    },
    onSuccess: () => {
      toast.success('Server group created successfully')
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      onOpenChange(false)
      resetForm()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to create group'))
    },
  })

  const resetForm = () => {
    setFormData({
      name: '',
      description: '',
      type: 'java',
      templateId: '',
      scalingEnabled: false,
      minInstances: 1,
      maxInstances: 5,
      minNonEmpty: 0,
      scalingMetric: 'utilization',
      scaleUpThreshold: 75,
      scaleDownThreshold: 25,
      evaluationPeriod: 60,
      cooldownPeriod: 60,
      scaleUpIncrement: 1,
      scaleDownIncrement: 1,
      playerDistribution: 'balance',
      memory: 1024,
      cores: 0,
      maxPlayers: 20,
      preferredNodes: [],
      excludeNodes: [],
      proxyServerId: '',
      proxyRole: DEFAULT_GROUP_PROXY_ROLE,
    })
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (hasValidationErrors || !formData.templateId) {
      return
    }
    createMutation.mutate(formData)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[620px]">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Create Server Group</DialogTitle>
            <DialogDescription>
              Create a group to organize servers with shared configuration and auto-scaling.
            </DialogDescription>
          </DialogHeader>
          
          <div className="grid gap-3 py-3 max-h-[60vh] overflow-y-auto pr-2">
            <div className="grid gap-2">
              <Label htmlFor="name">Group Name</Label>
              <Input
                id="name"
                value={formData.name}
                onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                placeholder="lobby-servers"
                required
              />
            </div>

            <div className="grid gap-2">
              <Label htmlFor="description">Description (Optional)</Label>
              <Textarea
                id="description"
                value={formData.description}
                onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                placeholder="Lobby servers for the network"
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
                  <SelectTrigger id="type">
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
                  disabled={hasNoTemplates}
                >
                  <SelectTrigger id="template">
                    <SelectValue placeholder={hasNoTemplates ? 'No templates available' : 'Select a template'} />
                  </SelectTrigger>
                  <SelectContent>
                    {templates?.map((template) => (
                      <SelectItem key={template.id} value={template.id}>
                        {template.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {hasNoTemplates ? (
                  <p className="text-xs text-warning">
                    No templates found.{' '}
                    <Link
                      href="/templates"
                      onClick={() => onOpenChange(false)}
                      className="font-medium text-primary underline underline-offset-2"
                    >
                      Create a template first
                    </Link>
                    .
                  </p>
                ) : (
                  <p className="text-xs text-muted-foreground">
                    Template inherited by all servers in this group
                  </p>
                )}
              </div>
            </div>

            <div className="border-t pt-4 mt-2">
              <Label className="text-sm font-medium">Server Configuration</Label>
              <p className="text-xs text-muted-foreground mb-4">
                Configuration for servers created in this group.
              </p>
              <div className="space-y-3">
                <ResourceSlider
                  label="Memory per Server"
                  value={formData.memory}
                  onChange={(value) => setFormData({ ...formData, memory: value })}
                  min={512}
                  max={32768}
                  step={256}
                  unit="MB"
                  formatValue={formatMemory}
                  presets={memoryPresets}
                  description="RAM allocated to each server in the group"
                />

                <ResourceSlider
                  label="CPU Cores per Server"
                  value={formData.cores}
                  onChange={(value) => setFormData({ ...formData, cores: value })}
                  min={0}
                  max={32}
                  step={0.5}
                  formatValue={(v) => (v <= 0 ? 'None (shared)' : `${v} core${v === 1 ? '' : 's'}`)}
                  description="Reserved cores per server (0 = no reservation; template default applies when unset)"
                />
                
                <ResourceSlider
                  label="Max Players per Server"
                  value={formData.maxPlayers}
                  onChange={(value) => setFormData({ ...formData, maxPlayers: value })}
                  min={1}
                  max={1000}
                  step={1}
                  presets={playerPresets}
                  description="Player capacity for each server"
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

            <div className="border-t pt-4 mt-2">
              <div className="grid gap-2 mb-4">
                <Label htmlFor="playerDistribution">Player distribution</Label>
                <Select
                  value={formData.playerDistribution}
                  onValueChange={(value) => setFormData({ ...formData, playerDistribution: value })}
                >
                  <SelectTrigger id="playerDistribution">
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

              <div className="flex items-center justify-between rounded-lg border p-3 mb-4 dark:border-border/50">
                <div className="space-y-0.5">
                  <Label htmlFor="scalingEnabled" className="cursor-pointer">
                    {formData.scalingEnabled ? 'Autoscaled group' : 'Scaling off'}
                  </Label>
                  <p className="text-xs text-muted-foreground">
                    {formData.scalingEnabled
                      ? 'Automatically creates and removes ephemeral servers based on the scaler profile.'
                      : 'Group holds configuration only; no automatic capacity changes.'}
                  </p>
                </div>
                <Switch
                  id="scalingEnabled"
                  checked={formData.scalingEnabled}
                  onCheckedChange={(checked) => setFormData({ ...formData, scalingEnabled: checked })}
                />
              </div>
              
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            minInstances: safeParseInt(e.target.value, 0),
                          })
                        }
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            maxInstances: safeParseInt(e.target.value, 1),
                          })
                        }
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
                      onChange={(e) =>
                        setFormData({
                          ...formData,
                          minNonEmpty: safeParseInt(e.target.value, 0),
                        })
                      }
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            scaleUpThreshold: safeParseInt(e.target.value, 1),
                          })
                        }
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            scaleDownThreshold: safeParseInt(e.target.value, 0),
                          })
                        }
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            evaluationPeriod: safeParseInt(e.target.value, 30),
                          })
                        }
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            cooldownPeriod: safeParseInt(e.target.value, 30),
                          })
                        }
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            scaleUpIncrement: safeParseInt(e.target.value, 1),
                          })
                        }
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
                        onChange={(e) =>
                          setFormData({
                            ...formData,
                            scaleDownIncrement: safeParseInt(e.target.value, 1),
                          })
                        }
                      />
                      <p className="text-xs text-muted-foreground">Servers to remove at once</p>
                    </div>
                  </div>
                </div>
              )}
            </div>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={createMutation.isPending || !formData.templateId || hasValidationErrors}
            >
              {createMutation.isPending ? 'Creating...' : 'Create Group'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

