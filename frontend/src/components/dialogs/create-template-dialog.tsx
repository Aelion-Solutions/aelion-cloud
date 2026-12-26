'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as PopoverPrimitive from '@radix-ui/react-popover'
import type {
  ApiResponse,
  Node,
  RestCreateTemplateRequest,
  SoftwareStartingResourcesMap,
  SoftwareVersionOption,
} from '@aelion/shared'
import {
  formatMemory,
  getStartingResourcesForSoftware,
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

interface CreateTemplateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface CreateTemplateFormData {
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

export function CreateTemplateDialog({ open, onOpenChange }: CreateTemplateDialogProps) {
  const queryClient = useQueryClient()
  const { data: serverDefaults } = useQuery<{
    softwareStartingResources?: SoftwareStartingResourcesMap
  }>({
    queryKey: ['server-defaults'],
    queryFn: async () => {
      const response = await api.get('/api/servers/defaults')
      return response.data.data || {}
    },
  })
  const startingOverrides = serverDefaults?.softwareStartingResources ?? null
  const defaultSoftware = serverSoftwareToJSON(ServerSoftware.PAPER)
  const paperStartingMemory = getStartingResourcesForSoftware(
    ServerSoftware.PAPER,
    startingOverrides,
  ).memory

  const [formData, setFormData] = useState<CreateTemplateFormData>({
    name: '',
    description: '',
    serverSoftware: defaultSoftware,
    minecraftVersion: '',
    category: 'game',
    allowedNodeIds: [] as string[],
    defaultMemory: paperStartingMemory,
    defaultMaxPlayers: 20,
    jvmArgs: '-XX:+UseG1GC -XX:+ParallelRefProcEnabled',
  })
  const [memoryManuallySet, setMemoryManuallySet] = useState(false)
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
    formData.minecraftVersion,
  )
  const safeVersionOptions = Array.isArray(versionOptions) ? versionOptions : []
  const selectedMinecraftVersion = formData.minecraftVersion || safeVersionOptions[0]?.version || ''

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

  const createMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      const payload: RestCreateTemplateRequest = {
        name: data.name,
        description: data.description || undefined,
        serverSoftware: data.serverSoftware,
        minecraftVersion: data.minecraftVersion,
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
      const response = await api.post('/api/templates', payload)
      return response.data
    },
    onSuccess: () => {
      toast.success('Template created successfully')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      onOpenChange(false)
      resetForm()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to create template'))
    },
  })

  const resetForm = () => {
    setMemoryManuallySet(false)
    setNodeSearch('')
    setFormData({
      name: '',
      description: '',
      serverSoftware: serverSoftwareToJSON(ServerSoftware.PAPER),
      minecraftVersion: '',
      category: 'game',
      allowedNodeIds: [],
      defaultMemory: getStartingResourcesForSoftware(
        ServerSoftware.PAPER,
        startingOverrides,
      ).memory,
      defaultMaxPlayers: 20,
      jvmArgs: '-XX:+UseG1GC -XX:+ParallelRefProcEnabled',
    })
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    createMutation.mutate({
      ...formData,
      minecraftVersion: formData.minecraftVersion || selectedMinecraftVersion,
    })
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
      title="Create Template"
      description="Create a server template for quick deployment."
      footer={
        <>
          <ActionButton type="button" variant="secondary" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form="create-template-form"
            variant="primary"
            loading={createMutation.isPending}
          >
            {createMutation.isPending ? 'Creating...' : 'Create Template'}
          </ActionButton>
        </>
      }
    >
      <form id="create-template-form" onSubmit={handleSubmit}>
        <div className="space-y-4">
          <Field
            id="name"
            label="Template Name"
            value={formData.name}
            onChange={(e) => setFormData({ ...formData, name: e.target.value })}
            placeholder="Paper 1.20.4"
            required
          />

          <TextAreaField
            id="description"
            label="Description (Optional)"
            value={formData.description}
            onChange={(e) => setFormData({ ...formData, description: e.target.value })}
            placeholder="Paper server with essential plugins"
            rows={2}
          />

          <div className="grid grid-cols-2 gap-4">
            <SelectField
              id="serverSoftware"
              label="Server Software"
              value={formData.serverSoftware}
              options={softwareSelectOptions}
              onValueChange={(value) => {
                const software = serverSoftwareFromJSON(value)
                setFormData({
                  ...formData,
                  serverSoftware: value,
                  minecraftVersion: '',
                  defaultMemory: memoryManuallySet
                    ? formData.defaultMemory
                    : getStartingResourcesForSoftware(software, startingOverrides).memory,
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
                value={formData.minecraftVersion}
                onChange={(e) => setFormData({ ...formData, minecraftVersion: e.target.value })}
                placeholder="1.21.4"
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
            <div>
              <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                Default Configuration
              </p>
              <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
                These values will be used when creating servers from this template.
              </p>
            </div>

            <ResourceSlider
              label="Default Memory"
              value={formData.defaultMemory}
              onChange={(value) => {
                setMemoryManuallySet(true)
                setFormData({ ...formData, defaultMemory: value })
              }}
              min={512}
              max={32768}
              step={256}
              unit="MB"
              formatValue={formatMemory}
              presets={MEMORY_PRESETS}
              description="RAM allocated by default to servers using this template"
            />

            <ResourceSlider
              label="Default Max Players"
              value={formData.defaultMaxPlayers}
              onChange={(value) => setFormData({ ...formData, defaultMaxPlayers: value })}
              min={1}
              max={1000}
              step={1}
              presets={PLAYER_PRESETS}
              description="Maximum concurrent players by default"
            />

            <Field
              id="jvmArgs"
              label="Default JVM Arguments"
              value={formData.jvmArgs}
              onChange={(e) => setFormData({ ...formData, jvmArgs: e.target.value })}
              placeholder="-XX:+UseG1GC"
            />
          </div>
        </div>
      </form>
    </VantageModal>
  )
}
