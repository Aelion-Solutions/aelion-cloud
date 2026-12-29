'use client'

import { useState } from 'react'
import Link from 'next/link'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type {
  ApiResponse,
  RestCreateGroupRequest,
  RestProxyRelationRole,
  ServerTemplate,
} from '@aelion/shared'
import { serverTypeToJSON } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatMemoryMiB } from '@/lib/format-memory'
import { SERVER_TYPE_OPTIONS, getServerTypeLabel } from '@/lib/runtime-options'
import {
  ActionButton,
  Field,
  ResourceSlider,
  SelectField,
  SwitchControl,
  TextAreaField,
  VantageModal,
  type ResourceSliderPreset,
  type SelectOption,
} from '@/ui'
import { cn } from '@/lib/utils'
import { GroupNodeSelector } from '@/components/group-node-selector'
import {
  DEFAULT_GROUP_PROXY_ROLE,
  GroupProxyRegistrationFields,
} from '@/components/group-proxy-registration-fields'
import { toast } from 'sonner'

const MEMORY_PRESETS: readonly ResourceSliderPreset[] = [
  { label: '512 MB', value: 512 },
  { label: '1 GB', value: 1024 },
  { label: '2 GB', value: 2048 },
  { label: '4 GB', value: 4096 },
  { label: '8 GB', value: 8192 },
  { label: '16 GB', value: 16384 },
]

const PLAYER_PRESETS: readonly ResourceSliderPreset[] = [
  { label: '10', value: 10 },
  { label: '20', value: 20 },
  { label: '50', value: 50 },
  { label: '100', value: 100 },
  { label: '200', value: 200 },
]

const PLAYER_DISTRIBUTION_OPTIONS: readonly SelectOption[] = [
  { value: 'fill_first', label: 'Fill first' },
  { value: 'balance', label: 'Balance' },
  { value: 'random', label: 'Random' },
  { value: 'round_robin', label: 'Round robin' },
  { value: 'lowest_ping', label: 'Lowest ping (falls back to balance)' },
]

const SERVER_TYPE_SELECT_OPTIONS: readonly SelectOption[] = SERVER_TYPE_OPTIONS.map((type) => ({
  value: serverTypeToJSON(type),
  label: getServerTypeLabel(type),
}))

function safeParseInt(raw: string, fallback: number): number {
  const parsed = Number.parseInt(raw, 10)
  return Number.isNaN(parsed) ? fallback : parsed
}

export function buildAutoScalingSummary(params: {
  enabled: boolean
  active?: boolean
  minInstances: number
  maxInstances: number
  minNonEmpty: number
  scaleUpThreshold: number
  scaleDownThreshold: number
  evaluationPeriod: number
  cooldownPeriod: number
  scaleUpIncrement: number
  scaleDownIncrement: number
}): string {
  if (!params.enabled) {
    return 'Auto-scaling is off. Servers in this group share configuration without automatic capacity changes.'
  }
  const rangeText =
    params.minInstances === params.maxInstances
      ? `Maintains ${params.minInstances} ${params.minInstances === 1 ? 'instance' : 'instances'}`
      : `Maintains ${params.minInstances}–${params.maxInstances} instances`
  const core =
    `${rangeText}; adds ${params.scaleUpIncrement} when player utilization exceeds ${params.scaleUpThreshold}% for ${params.evaluationPeriod}s; ` +
    `scales down by ${params.scaleDownIncrement} below ${params.scaleDownThreshold}% with ${params.cooldownPeriod}s cooldown.`
  const nonEmptySuffix =
    params.minNonEmpty > 0
      ? ` Keeps at least ${params.minNonEmpty} ${params.minNonEmpty === 1 ? 'server' : 'servers'} with active players.`
      : ''
  const prefix = params.active === false ? 'Paused — ' : ''
  return `${prefix}${core}${nonEmptySuffix}`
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

const TAB_TRIGGER_CLASS = cn(
  'inline-flex h-8 flex-1 items-center justify-center gap-1.5 rounded-[var(--ae-radius-sm)] px-2.5 text-[0.8125rem] font-medium',
  'text-[var(--ae-text-secondary)] transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
  'hover:text-[var(--ae-text-primary)]',
  'data-[state=active]:bg-[var(--ae-bg-surface)] data-[state=active]:text-[var(--ae-text-primary)] data-[state=active]:shadow-xs',
)

export function CreateGroupDialog({ open, onOpenChange }: CreateGroupDialogProps) {
  const queryClient = useQueryClient()
  const [activeTab, setActiveTab] = useState<'general' | 'resources' | 'scaling'>('general')

  const [formData, setFormData] = useState<CreateGroupFormData>({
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

  const templateOptions: SelectOption[] = (templates ?? []).map((template) => ({
    value: template.id,
    label: template.name,
  }))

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
    setActiveTab('general')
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
    if (!formData.name.trim() || !formData.templateId) {
      setActiveTab('general')
      return
    }
    if (hasValidationErrors) {
      setActiveTab('scaling')
      return
    }
    createMutation.mutate(formData)
  }

  const scalingSummary = hasValidationErrors
    ? 'Fix the validation errors below before saving auto-scaling rules.'
    : buildAutoScalingSummary({
        enabled: formData.scalingEnabled,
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

  const formId = 'create-group-form'

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Create Server Group"
      description="Create a group to organize servers with shared configuration and auto-scaling."
      footer={
        <>
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form={formId}
            variant="primary"
            loading={createMutation.isPending}
            disabled={!formData.templateId || hasValidationErrors}
          >
            {createMutation.isPending ? 'Creating' : 'Create Group'}
          </ActionButton>
        </>
      }
    >
      <form id={formId} onSubmit={handleSubmit}>
        <TabsPrimitive.Root
          value={activeTab}
          onValueChange={(value) => setActiveTab(value as 'general' | 'resources' | 'scaling')}
          className="space-y-4"
        >
          <TabsPrimitive.List className="grid w-full grid-cols-3 gap-1 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1">
            <TabsPrimitive.Trigger value="general" className={TAB_TRIGGER_CLASS}>
              General &amp; Template
            </TabsPrimitive.Trigger>
            <TabsPrimitive.Trigger value="resources" className={TAB_TRIGGER_CLASS}>
              Resources &amp; Placement
            </TabsPrimitive.Trigger>
            <TabsPrimitive.Trigger value="scaling" className={TAB_TRIGGER_CLASS}>
              <span>Auto-Scaling</span>
              {hasValidationErrors && (
                <span
                  aria-label="Validation error"
                  className="h-2 w-2 rounded-full bg-[var(--ae-status-fault)]"
                />
              )}
            </TabsPrimitive.Trigger>
          </TabsPrimitive.List>

          <TabsPrimitive.Content
            value="general"
            forceMount
            className="space-y-4 data-[state=inactive]:hidden"
          >
            <Field
              id="name"
              label="Group Name"
              value={formData.name}
              onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              placeholder="lobby-servers"
              required
            />

            <TextAreaField
              id="description"
              label="Description (Optional)"
              value={formData.description}
              onChange={(e) => setFormData({ ...formData, description: e.target.value })}
              placeholder="Lobby servers for the network"
              rows={2}
            />

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <SelectField
                id="type"
                label="Server Type"
                value={formData.type}
                onValueChange={(value) => setFormData({ ...formData, type: value })}
                options={SERVER_TYPE_SELECT_OPTIONS}
              />

              <div className="space-y-1.5">
                <SelectField
                  id="template"
                  label="Template"
                  required
                  value={formData.templateId}
                  onValueChange={(value) => setFormData({ ...formData, templateId: value })}
                  disabled={hasNoTemplates}
                  placeholder={hasNoTemplates ? 'No templates available' : 'Select a template'}
                  options={templateOptions}
                  hint={hasNoTemplates ? undefined : 'Template inherited by all servers in this group'}
                />
                {hasNoTemplates && (
                  <p className="text-[0.75rem] leading-4 text-[var(--ae-status-warn)]">
                    No templates found.{' '}
                    <Link
                      href="/templates"
                      onClick={() => onOpenChange(false)}
                      className="font-medium text-[var(--ae-accent)] underline underline-offset-2"
                    >
                      Create a template first
                    </Link>
                    .
                  </p>
                )}
              </div>
            </div>
          </TabsPrimitive.Content>

          <TabsPrimitive.Content
            value="resources"
            forceMount
            className="space-y-4 data-[state=inactive]:hidden"
          >
            <div className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
              <div>
                <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Server Configuration
                </h4>
                <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
                  Configuration for servers created in this group.
                </p>
              </div>

              <div className="space-y-4">
                <ResourceSlider
                  label="Memory per Server"
                  value={formData.memory}
                  onChange={(value) => setFormData({ ...formData, memory: value })}
                  min={512}
                  max={32768}
                  step={256}
                  unit="MB"
                  formatValue={(v) => formatMemoryMiB(v)}
                  presets={MEMORY_PRESETS}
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
                  presets={PLAYER_PRESETS}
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
              onChange={(nodeSelector) =>
                setFormData({
                  ...formData,
                  preferredNodes: nodeSelector.preferredNodes,
                  excludeNodes: nodeSelector.excludeNodes,
                })
              }
            />
          </TabsPrimitive.Content>

          <TabsPrimitive.Content
            value="scaling"
            forceMount
            className="space-y-4 data-[state=inactive]:hidden"
          >
            <div
              role="status"
              data-testid="autoscaling-summary"
              className={cn(
                'rounded-[var(--ae-radius-sm)] border px-3 py-2.5 text-[0.75rem] leading-5',
                hasValidationErrors
                  ? 'border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault-soft-fg)]'
                  : formData.scalingEnabled
                    ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]'
                    : 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] text-[var(--ae-text-muted)]',
              )}
            >
              {scalingSummary}
            </div>

            <SelectField
              id="playerDistribution"
              label="Player distribution"
              value={formData.playerDistribution}
              onValueChange={(value) => setFormData({ ...formData, playerDistribution: value })}
              options={PLAYER_DISTRIBUTION_OPTIONS}
            />

            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3">
              <SwitchControl
                id="scalingEnabled"
                label={formData.scalingEnabled ? 'Autoscaled group' : 'Scaling off'}
                description={
                  formData.scalingEnabled
                    ? 'Automatically creates and removes ephemeral servers based on the scaler profile.'
                    : 'Group holds configuration only; no automatic capacity changes.'
                }
                checked={formData.scalingEnabled}
                onCheckedChange={(checked) => setFormData({ ...formData, scalingEnabled: checked })}
              />
            </div>

            {formData.scalingEnabled && (
              <div className="space-y-4">
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <Field
                    id="minInstances"
                    label="Min Instances"
                    type="number"
                    min={0}
                    value={formData.minInstances}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        minInstances: safeParseInt(e.target.value, 0),
                      })
                    }
                    hint="Never scale below this"
                  />
                  <Field
                    id="maxInstances"
                    label="Max Instances"
                    type="number"
                    min={1}
                    max={1000}
                    value={formData.maxInstances}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        maxInstances: safeParseInt(e.target.value, 1),
                      })
                    }
                    hint="Never scale above this"
                  />
                </div>
                {minExceedsMax && (
                  <p role="alert" className="text-[0.75rem] font-medium text-[var(--ae-status-fault)]">
                    Min instances cannot exceed max instances.
                  </p>
                )}

                <Field
                  id="minNonEmpty"
                  label="Min Servers With Players"
                  type="number"
                  min={0}
                  value={formData.minNonEmpty}
                  onChange={(e) =>
                    setFormData({
                      ...formData,
                      minNonEmpty: safeParseInt(e.target.value, 0),
                    })
                  }
                  hint="Keep at least this many servers with active players"
                />

                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <Field
                    id="scaleUpThreshold"
                    label="Scale Up Threshold (%)"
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
                    hint="Add servers above this %"
                  />
                  <Field
                    id="scaleDownThreshold"
                    label="Scale Down Threshold (%)"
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
                    hint="Remove servers below this %"
                  />
                </div>
                {thresholdsInvalid && (
                  <p role="alert" className="text-[0.75rem] font-medium text-[var(--ae-status-fault)]">
                    Scale down threshold must be lower than scale up threshold.
                  </p>
                )}

                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <Field
                    id="evaluationPeriod"
                    label="Evaluation Period (sec)"
                    type="number"
                    min={30}
                    value={formData.evaluationPeriod}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        evaluationPeriod: safeParseInt(e.target.value, 30),
                      })
                    }
                    hint="Time before scaling decision"
                  />
                  <Field
                    id="cooldownPeriod"
                    label="Cooldown Period (sec)"
                    type="number"
                    min={30}
                    value={formData.cooldownPeriod}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        cooldownPeriod: safeParseInt(e.target.value, 30),
                      })
                    }
                    hint="Wait between scale actions"
                  />
                </div>

                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <Field
                    id="scaleUpIncrement"
                    label="Scale Up By"
                    type="number"
                    min={1}
                    value={formData.scaleUpIncrement}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        scaleUpIncrement: safeParseInt(e.target.value, 1),
                      })
                    }
                    hint="Servers to add at once"
                  />
                  <Field
                    id="scaleDownIncrement"
                    label="Scale Down By"
                    type="number"
                    min={1}
                    value={formData.scaleDownIncrement}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        scaleDownIncrement: safeParseInt(e.target.value, 1),
                      })
                    }
                    hint="Servers to remove at once"
                  />
                </div>
              </div>
            )}
          </TabsPrimitive.Content>
        </TabsPrimitive.Root>
      </form>
    </VantageModal>
  )
}
