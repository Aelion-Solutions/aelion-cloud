'use client'

import { useState } from 'react'
import * as TabsPrimitive from '@radix-ui/react-tabs'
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
import { buildAutoScalingSummary } from '@/components/dialogs/create-group-dialog'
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

const TAB_TRIGGER_CLASS = cn(
  'inline-flex h-8 flex-1 items-center justify-center gap-1.5 rounded-[var(--ae-radius-sm)] px-2.5 text-[0.8125rem] font-medium',
  'text-[var(--ae-text-secondary)] transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
  'hover:text-[var(--ae-text-primary)]',
  'data-[state=active]:bg-[var(--ae-bg-surface)] data-[state=active]:text-[var(--ae-text-primary)] data-[state=active]:shadow-xs',
)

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
  if (
    typeof value === 'string' &&
    PLAYER_DISTRIBUTION_OPTIONS.some((option) => option.value === value)
  ) {
    return value
  }
  return 'fill_first'
}

function getInitialGroupFormData(group: RestServerGroup | null): EditGroupFormData {
  const nodeSelector = group?.nodeSelector as
    | { preferredNodes?: unknown; excludeNodes?: unknown }
    | null
    | undefined
  const serverConfig = group?.serverConfig as Record<string, unknown> | undefined
  return {
    name: group?.name || '',
    description: group?.description || '',
    type:
      typeof group?.type === 'string'
        ? group.type
        : group?.type != null
          ? serverTypeToJSON(group.type as never)
          : 'java',
    templateId: group?.templateId || '',
    scalingEnabled: group?.scaling?.enabled || false,
    // A group counts as active unless it is explicitly paused. Transient states
    // such as "error" or "scaling" still have scaling running, so editing a
    // group in one of them must not quietly save it as paused.
    scalingActive: normalizeGroupStatus(group?.status) !== 'paused',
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
    <EditGroupDialogContent
      key={dialogKey}
      group={group}
      open={open}
      onOpenChange={onOpenChange}
    />
  )
}

function EditGroupDialogContent({ group, open, onOpenChange }: EditGroupDialogProps) {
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

  const templateOptions: SelectOption[] = (templates ?? []).map((template) => ({
    value: template.id,
    label: template.name,
  }))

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
      }
      const trimmedVersion = data.minecraftVersion.trim()
      if (trimmedVersion) {
        nextServerConfig.version = trimmedVersion
      } else {
        delete nextServerConfig.version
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

  const formId = `edit-group-form-${group?.id ?? 'none'}`

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Edit Server Group"
      description="Update group configuration and scaling settings."
      footer={
        <>
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form={formId}
            variant="primary"
            loading={updateMutation.isPending}
            disabled={hasValidationErrors}
          >
            {updateMutation.isPending ? 'Saving' : 'Save Changes'}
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
              required
            />

            <TextAreaField
              id="description"
              label="Description"
              value={formData.description}
              onChange={(e) => setFormData({ ...formData, description: e.target.value })}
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

              <SelectField
                id="template"
                label="Template"
                required
                value={formData.templateId}
                onValueChange={(value) => setFormData({ ...formData, templateId: value })}
                placeholder="Select a template"
                options={templateOptions}
                hint="Template inherited by all servers in this group"
              />
            </div>

            <Field
              id="minecraftVersion"
              label="Minecraft Version Override"
              value={formData.minecraftVersion}
              onChange={(e) => setFormData({ ...formData, minecraftVersion: e.target.value })}
              placeholder="Inherit from template / instance defaults"
              hint="Optional. Overrides template version for new group servers (group → template → defaults)."
            />
          </TabsPrimitive.Content>

          <TabsPrimitive.Content
            value="resources"
            forceMount
            className="space-y-4 data-[state=inactive]:hidden"
          >
            <div className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
              <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                Server Configuration
              </h4>
              <div className="space-y-4">
                <ResourceSlider
                  label="Memory"
                  unit="MB"
                  min={512}
                  max={8192}
                  value={formData.memory}
                  onChange={(value) => setFormData({ ...formData, memory: value })}
                  formatValue={(v) => formatMemoryMiB(v)}
                  presets={MEMORY_PRESETS}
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
                  presets={PLAYER_PRESETS}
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
                    ? 'Scaler creates ephemeral servers'
                    : 'Group holds configuration only; no automatic capacity changes'
                }
                checked={formData.scalingEnabled}
                onCheckedChange={(checked) =>
                  setFormData({
                    ...formData,
                    scalingEnabled: checked,
                    scalingActive: checked ? formData.scalingActive : false,
                  })
                }
              />
            </div>

            {formData.scalingEnabled && (
              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3">
                <SwitchControl
                  id="scalingActive"
                  label="Resume Scaling"
                  description="Pause to stop automatic scale actions without disabling config"
                  checked={formData.scalingActive}
                  onCheckedChange={(checked) =>
                    setFormData({ ...formData, scalingActive: checked })
                  }
                />
              </div>
            )}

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
                      setFormData({ ...formData, minInstances: safeParseInt(e.target.value, 0) })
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
                      setFormData({ ...formData, maxInstances: safeParseInt(e.target.value, 1) })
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
                    setFormData({ ...formData, minNonEmpty: safeParseInt(e.target.value, 0) })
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
