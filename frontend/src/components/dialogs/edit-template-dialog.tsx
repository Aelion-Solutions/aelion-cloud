'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as PopoverPrimitive from '@radix-ui/react-popover'
import type { ApiResponse, Node, RestUpdateTemplateRequest, ServerTemplate } from '@aelion/shared'
import {
  formatMemory,
  ServerSoftware,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  supportsRemoteVersionLookup,
  templateCategoryToJSON,
} from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  SERVER_SOFTWARE_OPTIONS,
  TEMPLATE_CATEGORY_OPTIONS,
  getServerSoftwareLabel,
  getTemplateCategoryLabel,
} from '@/lib/runtime-options'
import { buildTemplateVersionOptions } from '@/lib/template-version-options'
import {
  ActionButton,
  Divider,
  Field,
  ResourceSlider,
  SelectField,
  Tag,
  TextAreaField,
  VantageModal,
  type ResourceSliderPreset,
} from '@/ui'
import { Check, Search, X } from 'lucide-react'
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

interface SoftwareVersionOption {
  version: string
  label: string
}

interface EditableTemplate extends ServerTemplate {
  allowedNodeIds: string[]
}

interface EditTemplateDialogProps {
  template: EditableTemplate | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface EditTemplateFormData {
  name: string
  description: string
  serverSoftware: string
  minecraftVersion: string
  category: string
  allowedNodeIds: string[]
  defaultMemory: number
  defaultMaxPlayers: number
  jvmArgs: string
}

function parseAllowedNodeIds(allowedNodeIds?: string[] | string): string[] {
  if (!allowedNodeIds) {
    return []
  }

  if (Array.isArray(allowedNodeIds)) {
    return allowedNodeIds
  }

  if (typeof allowedNodeIds === 'string') {
    try {
      const parsed = JSON.parse(allowedNodeIds)
      return Array.isArray(parsed) ? parsed : []
    } catch {
      return []
    }
  }

  return []
}

function getInitialTemplateFormData(template: EditableTemplate | null): EditTemplateFormData {
  return {
    name: template?.name || '',
    description: template?.description || '',
    serverSoftware:
      typeof template?.serverSoftware === 'string'
        ? template.serverSoftware
        : template?.serverSoftware != null
          ? serverSoftwareToJSON(template.serverSoftware as never)
          : serverSoftwareToJSON(ServerSoftware.PAPER),
    minecraftVersion: template?.minecraftVersion || template?.version || '',
    category:
      typeof template?.category === 'string'
        ? template.category
        : template?.category != null
          ? templateCategoryToJSON(template.category)
          : 'game',
    allowedNodeIds: parseAllowedNodeIds(template?.allowedNodeIds),
    defaultMemory: template?.defaultConfig?.memory || 1024,
    defaultMaxPlayers: template?.defaultConfig?.maxPlayers || 20,
    jvmArgs: template?.defaultConfig?.jvmArgs?.join(' ') || '',
  }
}

export function EditTemplateDialog({ template, open, onOpenChange }: EditTemplateDialogProps) {
  const dialogKey = `${template?.id ?? 'none'}-${open ? 'open' : 'closed'}`

  return (
    <EditTemplateDialogContent
      key={dialogKey}
      template={template}
      open={open}
      onOpenChange={onOpenChange}
    />
  )
}

function EditTemplateDialogContent({ template, open, onOpenChange }: EditTemplateDialogProps) {
  const queryClient = useQueryClient()
  const [formData, setFormData] = useState<EditTemplateFormData>(() =>
    getInitialTemplateFormData(template),
  )
  const [nodeSearch, setNodeSearch] = useState('')

  const { data: availableVersions, isLoading: versionsLoading } = useQuery<SoftwareVersionOption[]>(
    {
      queryKey: ['software-versions', formData.serverSoftware],
      queryFn: async () => {
        if (!supportsRemoteVersionLookup(serverSoftwareFromJSON(formData.serverSoftware))) {
          return []
        }
        const response = await api.get<ApiResponse<SoftwareVersionOption[]>>(
          `/api/software-versions/${formData.serverSoftware}`,
        )
        return Array.isArray(response.data.data) ? response.data.data : []
      },
      enabled: supportsRemoteVersionLookup(serverSoftwareFromJSON(formData.serverSoftware)),
    },
  )

  const versionOptions = buildTemplateVersionOptions(
    Array.isArray(availableVersions) ? availableVersions : [],
    formData.minecraftVersion || template?.minecraftVersion || template?.version || '',
  )
  const safeVersionOptions = Array.isArray(versionOptions) ? versionOptions : []

  const selectedMinecraftVersion =
    formData.minecraftVersion || template?.minecraftVersion || template?.version || ''

  const { data: nodes } = useQuery<Node[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<Node[]>>('/api/nodes')
      return Array.isArray(response.data.data) ? response.data.data : []
    },
  })

  const filteredNodes = (Array.isArray(nodes) ? nodes : []).filter((node) =>
    node.name.toLowerCase().includes(nodeSearch.trim().toLowerCase()),
  )

  const softwareSelectOptions = SERVER_SOFTWARE_OPTIONS.map((software) => ({
    value: serverSoftwareToJSON(software),
    label: getServerSoftwareLabel(software),
  }))

  const categorySelectOptions = TEMPLATE_CATEGORY_OPTIONS.map((category) => ({
    value: templateCategoryToJSON(category),
    label: getTemplateCategoryLabel(category),
  }))

  const versionSelectOptions = safeVersionOptions.map((v) => ({
    value: v.version,
    label: v.label,
  }))

  const updateMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      if (!template) {
        throw new Error('No template selected')
      }

      const payload: RestUpdateTemplateRequest = {
        name: data.name,
        description: data.description || undefined,
        serverSoftware: data.serverSoftware,
        minecraftVersion:
          data.minecraftVersion || template?.minecraftVersion || template?.version || '',
        category: data.category,
        allowedNodeIds: data.allowedNodeIds,
        defaultConfig: {
          memory: data.defaultMemory,
          maxPlayers: data.defaultMaxPlayers,
          jvmArgs: data.jvmArgs.split(' ').filter(Boolean),
          serverArgs: [],
          environment: {},
        },
      }
      const response = await api.put(`/api/templates/${template.id}`, payload)
      return response.data
    },
    onSuccess: () => {
      toast.success('Template updated successfully')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update template'))
    },
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    updateMutation.mutate(formData)
  }

  const toggleAllowedNode = (nodeId: string) => {
    const isSelected = formData.allowedNodeIds.includes(nodeId)
    setFormData({
      ...formData,
      allowedNodeIds: isSelected
        ? formData.allowedNodeIds.filter((id) => id !== nodeId)
        : [...formData.allowedNodeIds, nodeId],
    })
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="md"
      className="sm:max-w-[600px]"
      title="Edit Template"
      description="Update template configuration."
      footer={
        <>
          <ActionButton type="button" variant="secondary" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form="edit-template-form"
            variant="primary"
            loading={updateMutation.isPending}
          >
            {updateMutation.isPending ? 'Saving...' : 'Save Changes'}
          </ActionButton>
        </>
      }
    >
      <form id="edit-template-form" onSubmit={handleSubmit}>
        <div className="space-y-4">
          <Field
            id="name"
            label="Template Name"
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

          <div className="grid grid-cols-2 gap-4">
            <SelectField
              id="serverSoftware"
              label="Server Software"
              value={formData.serverSoftware}
              options={softwareSelectOptions}
              onValueChange={(value) => {
                setFormData({
                  ...formData,
                  serverSoftware: value,
                  minecraftVersion: value === 'bungeecord' ? 'latest' : formData.minecraftVersion,
                })
              }}
            />

            {safeVersionOptions.length > 0 ? (
              <SelectField
                id="minecraftVersion"
                label={versionsLoading ? 'Minecraft Version (loading)' : 'Minecraft Version'}
                value={selectedMinecraftVersion}
                placeholder="Select version"
                options={versionSelectOptions}
                onValueChange={(value) => setFormData({ ...formData, minecraftVersion: value })}
              />
            ) : (
              <Field
                id="minecraftVersion"
                label={versionsLoading ? 'Minecraft Version (loading)' : 'Minecraft Version'}
                value={selectedMinecraftVersion}
                onChange={(e) => setFormData({ ...formData, minecraftVersion: e.target.value })}
                placeholder="1.21.11"
                required
              />
            )}
          </div>

          <SelectField
            id="category"
            label="Category"
            value={formData.category}
            options={categorySelectOptions}
            onValueChange={(value) => setFormData({ ...formData, category: value })}
          />

          <div className="flex flex-col gap-1.5">
            <span className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]">
              Allowed Nodes
            </span>
            <p className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
              Select nodes this template can be synced to. Leave empty to allow all nodes.
            </p>
            <PopoverPrimitive.Root
              onOpenChange={(nextOpen) => {
                if (!nextOpen) setNodeSearch('')
              }}
            >
              <PopoverPrimitive.Trigger asChild>
                <ActionButton type="button" variant="outline" className="w-full justify-start">
                  {formData.allowedNodeIds.length > 0
                    ? `${formData.allowedNodeIds.length} node(s) selected`
                    : 'Select nodes'}
                </ActionButton>
              </PopoverPrimitive.Trigger>
              <PopoverPrimitive.Portal>
                <PopoverPrimitive.Content
                  align="start"
                  sideOffset={4}
                  className="z-50 w-[300px] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-2 text-[var(--ae-text-primary)] shadow-md"
                >
                  <Field
                    value={nodeSearch}
                    onChange={(e) => setNodeSearch(e.target.value)}
                    placeholder="Search nodes"
                    aria-label="Search nodes"
                    leadingAdornment={<Search size={14} strokeWidth={1.5} aria-hidden="true" />}
                  />
                  <div className="mt-2 max-h-52 overflow-y-auto">
                    {filteredNodes.length === 0 ? (
                      <p className="px-2 py-4 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                        No nodes found.
                      </p>
                    ) : (
                      <div className="space-y-0.5">
                        {filteredNodes.map((node) => {
                          const selected = formData.allowedNodeIds.includes(node.id)
                          return (
                            <button
                              key={node.id}
                              type="button"
                              onClick={() => toggleAllowedNode(node.id)}
                              className="flex w-full items-center gap-2 rounded-[var(--ae-radius-sm)] px-2 py-1.5 text-left text-[0.8125rem] text-[var(--ae-text-primary)] transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-elevated)]"
                            >
                              <Check
                                size={14}
                                strokeWidth={1.5}
                                aria-hidden="true"
                                className={
                                  selected
                                    ? 'shrink-0 text-[var(--ae-accent)] opacity-100'
                                    : 'shrink-0 opacity-0'
                                }
                              />
                              <span className="truncate">{node.name}</span>
                            </button>
                          )
                        })}
                      </div>
                    )}
                  </div>
                </PopoverPrimitive.Content>
              </PopoverPrimitive.Portal>
            </PopoverPrimitive.Root>

            {formData.allowedNodeIds.length > 0 && (
              <div className="mt-1 flex flex-wrap gap-1.5">
                {formData.allowedNodeIds.map((nodeId) => {
                  const node = nodes?.find((currentNode) => currentNode.id === nodeId)
                  return (
                    <Tag key={nodeId} data-slot="badge" tone="neutral" className="gap-1">
                      {node?.name || nodeId}
                      <X
                        size={12}
                        strokeWidth={1.5}
                        className="cursor-pointer text-[var(--ae-text-muted)] hover:text-[var(--ae-text-primary)]"
                        onClick={() => toggleAllowedNode(nodeId)}
                      />
                    </Tag>
                  )
                })}
              </div>
            )}
          </div>

          <Divider />

          <div className="space-y-4">
            <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
              Default Configuration
            </p>

            <ResourceSlider
              label="Default Memory"
              unit="MB"
              min={512}
              max={16384}
              value={formData.defaultMemory}
              onChange={(value) => setFormData({ ...formData, defaultMemory: value })}
              formatValue={formatMemory}
              presets={MEMORY_PRESETS}
              description="Default RAM for servers created from this template"
            />

            <ResourceSlider
              label="Default Max Players"
              min={1}
              max={200}
              value={formData.defaultMaxPlayers}
              onChange={(value) => setFormData({ ...formData, defaultMaxPlayers: value })}
              presets={PLAYER_PRESETS}
              description="Default max players for servers created from this template"
            />

            <Field
              id="jvmArgs"
              label="Default JVM Arguments"
              value={formData.jvmArgs}
              onChange={(e) => setFormData({ ...formData, jvmArgs: e.target.value })}
            />
          </div>
        </div>
      </form>
    </VantageModal>
  )
}
