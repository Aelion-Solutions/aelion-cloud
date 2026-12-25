'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, Node, RestUpdateTemplateRequest, ServerTemplate } from '@aelion/shared'
import { ServerSoftware, serverSoftwareFromJSON, serverSoftwareToJSON, templateCategoryToJSON, supportsRemoteVersionLookup } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  SERVER_SOFTWARE_OPTIONS,
  TEMPLATE_CATEGORY_OPTIONS,
  getServerSoftwareLabel,
  getTemplateCategoryLabel,
} from '@/lib/runtime-options'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Badge } from '@/components/ui/badge'
import { Check, X } from 'lucide-react'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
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
import { ResourceSlider, memoryPresets, playerPresets, formatMemory } from '@/components/ui/resource-slider'
import { buildTemplateVersionOptions } from '@/lib/template-version-options'
import { toast } from 'sonner'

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
    serverSoftware: typeof template?.serverSoftware === 'string'
      ? template.serverSoftware
      : (template?.serverSoftware != null ? serverSoftwareToJSON(template.serverSoftware as never) : serverSoftwareToJSON(ServerSoftware.PAPER)),
    minecraftVersion: template?.minecraftVersion || template?.version || '',
    category: typeof template?.category === 'string'
      ? template.category
      : (template?.category != null ? templateCategoryToJSON(template.category) : 'game'),
    allowedNodeIds: parseAllowedNodeIds(template?.allowedNodeIds),
    defaultMemory: template?.defaultConfig?.memory || 1024,
    defaultMaxPlayers: template?.defaultConfig?.maxPlayers || 20,
    jvmArgs: template?.defaultConfig?.jvmArgs?.join(' ') || '',
  }
}

export function EditTemplateDialog({ template, open, onOpenChange }: EditTemplateDialogProps) {
  const dialogKey = `${template?.id ?? 'none'}-${open ? 'open' : 'closed'}`

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <EditTemplateDialogContent key={dialogKey} template={template} onOpenChange={onOpenChange} />
    </Dialog>
  )
}

function EditTemplateDialogContent({ template, onOpenChange }: Pick<EditTemplateDialogProps, 'template' | 'onOpenChange'>) {
  const queryClient = useQueryClient()
  const [formData, setFormData] = useState<EditTemplateFormData>(() => getInitialTemplateFormData(template))

  const { data: availableVersions, isLoading: versionsLoading } = useQuery<SoftwareVersionOption[]>({
    queryKey: ['software-versions', formData.serverSoftware],
    queryFn: async () => {
      if (!supportsRemoteVersionLookup(serverSoftwareFromJSON(formData.serverSoftware))) {
        return []
      }
      const response = await api.get<ApiResponse<SoftwareVersionOption[]>>(`/api/software-versions/${formData.serverSoftware}`)
      return response.data.data || []
    },
    enabled: supportsRemoteVersionLookup(serverSoftwareFromJSON(formData.serverSoftware)),
  })

  const versionOptions = buildTemplateVersionOptions(
    availableVersions ?? [],
    formData.minecraftVersion || template?.minecraftVersion || template?.version || '',
  )

  const selectedMinecraftVersion = formData.minecraftVersion
    || template?.minecraftVersion
    || template?.version
    || ''

  const { data: nodes } = useQuery<Node[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<Node[]>>('/api/nodes')
      return response.data.data || []
    },
  })

  const updateMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      if (!template) {
        throw new Error('No template selected')
      }

      const payload: RestUpdateTemplateRequest = {
        name: data.name,
        description: data.description || undefined,
        serverSoftware: data.serverSoftware,
        minecraftVersion: data.minecraftVersion || template?.minecraftVersion || template?.version || '',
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

  return (
      <DialogContent className="sm:max-w-[600px] max-h-[90vh] overflow-y-auto">
        <form onSubmit={handleSubmit} className="flex flex-col">
          <DialogHeader>
            <DialogTitle>Edit Template</DialogTitle>
            <DialogDescription>
              Update template configuration.
            </DialogDescription>
          </DialogHeader>
          
          <div className="grid gap-3 py-3 pr-1">
            <div className="grid gap-2">
              <Label htmlFor="name">Template Name</Label>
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
                <Label htmlFor="serverSoftware">Server Software</Label>
                <Select
                  value={formData.serverSoftware}
                  onValueChange={(value) => {
                    setFormData({ 
                      ...formData, 
                      serverSoftware: value,
                      minecraftVersion: value === 'bungeecord' ? 'latest' : formData.minecraftVersion
                    })
                  }}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {SERVER_SOFTWARE_OPTIONS.map((software) => (
                      <SelectItem key={software} value={serverSoftwareToJSON(software)}>
                        {getServerSoftwareLabel(software)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="grid gap-2">
                <Label htmlFor="minecraftVersion">
                  Minecraft Version
                  {versionsLoading && <span className="text-xs text-muted-foreground ml-1">(loading...)</span>}
                </Label>
                {versionOptions.length > 0 ? (
                  <Select
                    value={selectedMinecraftVersion}
                    onValueChange={(value) => setFormData({ ...formData, minecraftVersion: value })}
                  >
                    <SelectTrigger>
                      <SelectValue placeholder="Select version" />
                    </SelectTrigger>
                    <SelectContent>
                      {versionOptions.map((v) => (
                        <SelectItem key={v.version} value={v.version}>
                          {v.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <Input
                    id="minecraftVersion"
                    value={selectedMinecraftVersion}
                    onChange={(e) => setFormData({ ...formData, minecraftVersion: e.target.value })}
                    placeholder="1.21.11"
                    required
                  />
                )}
              </div>
            </div>

            <div className="grid gap-2">
              <Label htmlFor="category">Category</Label>
              <Select
                value={formData.category}
                onValueChange={(value) => setFormData({ ...formData, category: value })}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {TEMPLATE_CATEGORY_OPTIONS.map((category) => (
                      <SelectItem key={category} value={templateCategoryToJSON(category)}>
                        {getTemplateCategoryLabel(category)}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
            </div>

            <div className="grid gap-2">
              <Label>Allowed Nodes</Label>
              <p className="text-sm text-muted-foreground">
                Select nodes this template can be synced to. Leave empty to allow all nodes.
              </p>
              <Popover>
                <PopoverTrigger asChild>
                  <Button variant="outline" className="justify-start">
                    {formData.allowedNodeIds.length > 0 
                      ? `${formData.allowedNodeIds.length} node(s) selected`
                      : 'Select nodes...'}
                  </Button>
                </PopoverTrigger>
                <PopoverContent className="w-[300px] p-0" align="start">
                  <Command>
                    <CommandInput placeholder="Search nodes..." />
                    <CommandList>
                      <CommandEmpty>No nodes found.</CommandEmpty>
                      <CommandGroup>
                        {nodes?.map((node) => (
                          <CommandItem
                            key={node.id}
                            onSelect={() => {
                              const isSelected = formData.allowedNodeIds.includes(node.id)
                              if (isSelected) {
                                setFormData({ 
                                  ...formData, 
                                  allowedNodeIds: formData.allowedNodeIds.filter(id => id !== node.id) 
                                })
                              } else {
                                setFormData({ 
                                  ...formData, 
                                  allowedNodeIds: [...formData.allowedNodeIds, node.id] 
                                })
                              }
                            }}
                          >
                            <Check
                              className={`mr-2 h-4 w-4 ${
                                formData.allowedNodeIds.includes(node.id) ? 'opacity-100' : 'opacity-0'
                              }`}
                            />
                            {node.name}
                          </CommandItem>
                        ))}
                      </CommandGroup>
                    </CommandList>
                  </Command>
                </PopoverContent>
              </Popover>
              {formData.allowedNodeIds.length > 0 && (
                <div className="flex flex-wrap gap-2 mt-2">
                  {formData.allowedNodeIds.map((nodeId) => {
                    const node = nodes?.find((currentNode) => currentNode.id === nodeId)
                    return (
                      <Badge key={nodeId} variant="secondary" className="gap-1">
                        {node?.name || nodeId}
                        <X
                          className="h-3 w-3 cursor-pointer"
                          onClick={() => {
                            setFormData({ 
                              ...formData, 
                              allowedNodeIds: formData.allowedNodeIds.filter(id => id !== nodeId) 
                            })
                          }}
                        />
                      </Badge>
                    )
                  })}
                </div>
              )}
            </div>

            <div className="border-t pt-4 mt-2">
              <Label className="text-sm font-medium">Default Configuration</Label>
              
              <div className="grid gap-3 mt-4">
                <ResourceSlider
                  label="Default Memory"
                  unit="MB"
                  min={512}
                  max={16384}
                  value={formData.defaultMemory}
                  onChange={(value) => setFormData({ ...formData, defaultMemory: value })}
                  formatValue={formatMemory}
                  presets={memoryPresets}
                  description="Default RAM for servers created from this template"
                />

                <ResourceSlider
                  label="Default Max Players"
                  min={1}
                  max={200}
                  value={formData.defaultMaxPlayers}
                  onChange={(value) => setFormData({ ...formData, defaultMaxPlayers: value })}
                  presets={playerPresets}
                  description="Default max players for servers created from this template"
                />
              </div>

              <div className="grid gap-2 mt-4">
                <Label htmlFor="jvmArgs">Default JVM Arguments</Label>
                <Input
                  id="jvmArgs"
                  value={formData.jvmArgs}
                  onChange={(e) => setFormData({ ...formData, jvmArgs: e.target.value })}
                />
              </div>
            </div>
          </div>

          <DialogFooter className="pt-2">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={updateMutation.isPending}>
              {updateMutation.isPending ? 'Saving...' : 'Save Changes'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
  )
}
