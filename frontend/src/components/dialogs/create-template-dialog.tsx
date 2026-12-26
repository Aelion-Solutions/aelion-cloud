'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type {
  ApiResponse,
  Node,
  RestCreateTemplateRequest,
  SoftwareStartingResourcesMap,
  SoftwareVersionOption,
} from '@aelion/shared'
import { getStartingResourcesForSoftware, ServerSoftware, serverSoftwareFromJSON, serverSoftwareToJSON, templateCategoryToJSON, supportsRemoteVersionLookup } from '@aelion/shared'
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
  const { data: serverDefaults } = useQuery<{ softwareStartingResources?: SoftwareStartingResourcesMap }>({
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

  const versionOptions = buildTemplateVersionOptions(availableVersions ?? [], formData.minecraftVersion)
  const selectedMinecraftVersion = formData.minecraftVersion || versionOptions[0]?.version || ''

  const { data: nodes } = useQuery<Node[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<Node[]>>('/api/nodes')
      return response.data.data || []
    },
  })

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

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[600px] flex flex-col max-h-[90vh] overflow-hidden p-0 gap-0">
        <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
          <DialogHeader className="shrink-0 border-b border-border/60 px-4 pt-4 pb-3">
            <DialogTitle>Create Template</DialogTitle>
            <DialogDescription>
              Create a server template for quick deployment.
            </DialogDescription>
          </DialogHeader>
          
          <div className="min-h-0 flex-1 overflow-y-auto px-4 py-3">
          <div className="grid gap-3">
            <div className="grid gap-2">
              <Label htmlFor="name">Template Name</Label>
              <Input
                id="name"
                value={formData.name}
                onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                placeholder="Paper 1.20.4"
                required
              />
            </div>

            <div className="grid gap-2">
              <Label htmlFor="description">Description (Optional)</Label>
              <Textarea
                id="description"
                value={formData.description}
                onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                placeholder="Paper server with essential plugins"
                rows={2}
              />
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <Label htmlFor="serverSoftware">Server Software</Label>
                <Select
                  value={formData.serverSoftware}
                  onValueChange={(value) => {
                    const software = serverSoftwareFromJSON(value)
                    setFormData({ 
                      ...formData, 
                      serverSoftware: value,
                      minecraftVersion: '', // Will be set by query onSuccess
                      defaultMemory: memoryManuallySet
                        ? formData.defaultMemory
                        : getStartingResourcesForSoftware(software, startingOverrides).memory,
                    })
                  }}
                >
                  <SelectTrigger className="w-full">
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
                    <SelectTrigger className="w-full">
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
                    value={formData.minecraftVersion}
                    onChange={(e) => setFormData({ ...formData, minecraftVersion: e.target.value })}
                    placeholder="1.21.4"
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
                <SelectTrigger className="w-full">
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
              <p className="text-xs text-muted-foreground mb-4">
                These values will be used when creating servers from this template.
              </p>
              
              <div className="space-y-3">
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
                  presets={memoryPresets}
                  description="RAM allocated by default to servers using this template"
                />

                <ResourceSlider
                  label="Default Max Players"
                  value={formData.defaultMaxPlayers}
                  onChange={(value) => setFormData({ ...formData, defaultMaxPlayers: value })}
                  min={1}
                  max={1000}
                  step={1}
                  presets={playerPresets}
                  description="Maximum concurrent players by default"
                />
              </div>

              <div className="grid gap-2 mt-4">
                <Label htmlFor="jvmArgs">Default JVM Arguments</Label>
                <Input
                  id="jvmArgs"
                  value={formData.jvmArgs}
                  onChange={(e) => setFormData({ ...formData, jvmArgs: e.target.value })}
                  placeholder="-XX:+UseG1GC"
                />
              </div>
            </div>
          </div>
          </div>

          <DialogFooter className="shrink-0 px-4 py-3">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={createMutation.isPending}>
              {createMutation.isPending ? 'Creating...' : 'Create Template'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
