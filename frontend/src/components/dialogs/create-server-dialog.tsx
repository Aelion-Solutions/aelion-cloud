'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getStartingResourcesForSoftware, defaultVersionForServerSoftware, isProxySoftware, supportsProxyMode, ServerSoftware, serverSoftwareFromJSON, serverSoftwareToJSON, type PersistedNodeStatus, type RestProxyRelationRole, type SoftwareStartingResourcesMap } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { getIdempotencyKey, clearIdempotencyKey } from '@/lib/idempotency'
import {
  SERVER_SOFTWARE_OPTIONS,
  getServerSoftwareLabel,
} from '@/lib/runtime-options'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
import { Checkbox } from '@/components/ui/checkbox'
import { Switch } from '@/components/ui/switch'
import { ResourceSlider, memoryPresets, playerPresets, formatMemory } from '@/components/ui/resource-slider'
import {
  DEFAULT_PROXY_ROLE,
  ProxyRegistrationFields,
} from '@/components/proxy-registration-fields'
import { toast } from 'sonner'
import { useConnectionStore } from '@/stores/connection'


interface CreateServerDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface FormErrors {
  name?: string
  port?: string
  memory?: string
  maxPlayers?: string
}

interface SoftwareVersionOption {
  version: string
  label: string
}

interface NodeOption {
  id: string
  name: string
  status: PersistedNodeStatus | null
  liveStatus?: string
  resources?: string | { memory?: number; cpu?: number }
  allocatedResources?: string | { memory?: number; cpu?: number }
}

interface TemplateOption {
  id: string
  name: string
}

interface ServerDefaults {
  defaultMemory?: number
  maxMemory?: number
  softwareStartingResources?: SoftwareStartingResourcesMap
}


interface CreateServerFormData {
  name: string
  software: string
  version: string
  proxyServerId: string
  proxyRole: RestProxyRelationRole
  managementType: string
  nodeId: string
  templateId: string
  customJarUrl: string
  memory: number
  port: string
  maxPlayers: number
  autoStart: boolean
  autoStartOnBoot: boolean
  restartOnCrash: boolean
}

type CreateServerPayload = Omit<CreateServerFormData, 'port' | 'managementType' | 'proxyServerId' | 'proxyRole'> & {
  port?: number
  managementType: 'standalone'
  proxyMode: boolean
  proxyServerId: string
  proxyRole: RestProxyRelationRole
}

export function CreateServerDialog({ open, onOpenChange }: CreateServerDialogProps) {
  const queryClient = useQueryClient()
  const connectionStatus = useConnectionStore((state) => state.status)
  const { data: serverDefaults } = useQuery<ServerDefaults>({
    queryKey: ['server-defaults'],
    queryFn: async () => {
      const response = await api.get('/api/servers/defaults')
      return response.data.data || {}
    },
  })
  const resolvedMaxMemory = serverDefaults?.maxMemory ?? 16384
  const startingOverrides = serverDefaults?.softwareStartingResources ?? null
  const defaultSoftware = serverSoftwareToJSON(ServerSoftware.PAPER)
  const paperStartingMemory = Math.min(
    getStartingResourcesForSoftware(ServerSoftware.PAPER, startingOverrides).memory,
    resolvedMaxMemory,
  )
  
  const [formData, setFormData] = useState<CreateServerFormData>({
    name: '',
    software: defaultSoftware,
    version: defaultVersionForServerSoftware(ServerSoftware.PAPER),
    proxyServerId: '',
    proxyRole: DEFAULT_PROXY_ROLE,
    managementType: 'standalone',
    nodeId: '',
    templateId: '',
    customJarUrl: '',
    memory: paperStartingMemory,
    port: '',
    maxPlayers: 20,
    autoStart: true,
    autoStartOnBoot: false,
    restartOnCrash: true,
  })
  const [useManualPort, setUseManualPort] = useState(false)
  const [memoryManuallySet, setMemoryManuallySet] = useState(false)
  
  const [errors, setErrors] = useState<FormErrors>({})

  useEffect(() => {
    if (!open || memoryManuallySet) {
      return
    }

    const recommended = Math.min(
      getStartingResourcesForSoftware(serverSoftwareFromJSON(formData.software), startingOverrides).memory,
      resolvedMaxMemory,
    )
    if (formData.memory === recommended) {
      return
    }

    setFormData((current) => ({
      ...current,
      memory: recommended,
    }))
  }, [formData.memory, formData.software, memoryManuallySet, open, resolvedMaxMemory, startingOverrides])

  const { data: nodes } = useQuery<NodeOption[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get('/api/nodes')
      return response.data.data || []
    },
  })

  const { data: templates } = useQuery<TemplateOption[]>({
    queryKey: ['templates'],
    queryFn: async () => {
      const response = await api.get('/api/templates')
      return response.data.data || []
    },
  })

  const { data: availableVersions, isLoading: versionsLoading } = useQuery<SoftwareVersionOption[]>({
    queryKey: ['software-versions', formData.software],
    queryFn: async () => {
      if (formData.software === 'custom') return []
      const response = await api.get(`/api/software-versions/${formData.software}`)
      return response.data.data || []
    },
    enabled: formData.software !== 'custom',
  })

  const selectedNode = useMemo(() => {
    if (!formData.nodeId || !nodes) return null
    const node = nodes.find((n) => n.id === formData.nodeId)
    if (!node) return null
    
    const resources = typeof node.resources === 'string' 
      ? JSON.parse(node.resources) 
      : node.resources || {}
    const allocated = typeof node.allocatedResources === 'string'
      ? JSON.parse(node.allocatedResources)
      : node.allocatedResources || {}
    
    return {
      name: node.name,
      totalMemory: resources.memory || 0,
      allocatedMemory: allocated.memory || 0,
      availableMemory: Math.max(0, (resources.memory || 0) - (allocated.memory || 0)),
      totalCores: resources.cpu || 0,
      allocatedCores: allocated.cpu || 0,
      availableCores: Math.max(0, (resources.cpu || 0) - (allocated.cpu || 0)),
    }
  }, [formData.nodeId, nodes])

  /** Soft preview of the next free port on the selected node (not reserved until create). */
  const { data: resourcePreview } = useQuery<{
    availableResources?: { ports?: number[] }
  }>({
    queryKey: ['server-resource-preview', formData.nodeId, formData.memory],
    queryFn: async () => {
      const response = await api.post('/api/servers/validate-resources', {
        nodeId: formData.nodeId,
        memory: formData.memory,
      })
      return response.data.data || {}
    },
    enabled: open && !!formData.nodeId && !useManualPort,
    staleTime: 5_000,
  })

  const estimatedPort = resourcePreview?.availableResources?.ports?.[0]

  const selectedVersion = useMemo(() => {
    if (formData.software === 'custom') return formData.version
    if (!availableVersions || availableVersions.length === 0) return formData.version
    const hasSelectedVersion = availableVersions.some((v) => v.version === formData.version)
    return hasSelectedVersion ? formData.version : availableVersions[0].version
  }, [availableVersions, formData.software, formData.version])

  const createMutation = useMutation({
    mutationFn: async (data: CreateServerPayload) => {
      const idempotencyScope = `servers:create:${data.name.trim().toLowerCase()}:${data.nodeId || 'auto'}`
      const idempotencyKey = getIdempotencyKey(idempotencyScope)
      const { proxyServerId, proxyRole, ...createBody } = data
      const response = await api.post('/api/servers', {
        ...createBody,
        nodeId: createBody.nodeId || undefined,
        templateId: createBody.templateId || undefined,
        customJarUrl: createBody.customJarUrl || undefined,
        jvmArgs: [],
        serverArgs: [],
        environment: {},
      }, {
        headers: {
          'Idempotency-Key': idempotencyKey,
        },
      })
      clearIdempotencyKey(idempotencyScope)
      const created = response.data?.data as { id?: string } | undefined
      if (proxyServerId && created?.id) {
        try {
          await api.post(`/api/servers/${proxyServerId}/proxy-children`, {
            childId: created.id,
            role: proxyRole,
          })
        } catch (attachError) {
          toast.error(
            getApiErrorMessage(
              attachError,
              'Server created, but registering under the proxy failed. Attach it from the proxy Proxy tab.',
            ),
          )
        }
      }
      return response.data
    },
    onSuccess: () => {
      toast.success('Server creation started. Track progress in Jobs.')
      void queryClient.invalidateQueries({ queryKey: ['servers'] })
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    },
    onError: (error: unknown) => {
      const message = (error as { response?: { data?: { error?: { message?: string } } } })
        ?.response?.data?.error?.message
      toast.error(message || 'Failed to create server')
    },
  })

  const resetForm = () => {
    setMemoryManuallySet(false)
    setFormData({
      name: '',
      software: serverSoftwareToJSON(ServerSoftware.PAPER),
      version: defaultVersionForServerSoftware(ServerSoftware.PAPER),
      proxyServerId: '',
      proxyRole: DEFAULT_PROXY_ROLE,
      managementType: 'standalone',
      nodeId: '',
      templateId: '',
      customJarUrl: '',
      memory: Math.min(
        getStartingResourcesForSoftware(ServerSoftware.PAPER, startingOverrides).memory,
        resolvedMaxMemory,
      ),
      port: '',
      maxPlayers: 20,
      autoStart: true,
      autoStartOnBoot: false,
      restartOnCrash: true,
    })
    setUseManualPort(false)
    setErrors({})
  }

  const validateForm = (): boolean => {
    const newErrors: FormErrors = {}
    
    if (!formData.name.trim()) {
      newErrors.name = 'Server name is required'
    } else if (formData.name.trim().length < 2) {
      newErrors.name = 'Server name must be at least 2 characters'
    } else if (formData.name.trim().length > 50) {
      newErrors.name = 'Server name must be less than 50 characters'
    } else if (!/^[a-zA-Z0-9_\- ]+$/.test(formData.name.trim())) {
      newErrors.name = 'Server name can only contain letters, numbers, spaces, hyphens, and underscores'
    }

    if (useManualPort) {
      const parsedPort = Number(formData.port)
      if (!Number.isInteger(parsedPort) || parsedPort < 1 || parsedPort > 65535) {
        newErrors.port = 'Port must be between 1 and 65535'
      } else if (parsedPort < 1024) {
        newErrors.port = 'Ports below 1024 are reserved. Use 1024-65535'
      }
    }
    
    if (Number.isNaN(formData.memory) || formData.memory < 512) {
      newErrors.memory = 'Memory must be at least 512 MB'
    } else if (formData.memory > resolvedMaxMemory) {
      newErrors.memory = `Memory cannot exceed ${resolvedMaxMemory} MB`
    }
    
    if (Number.isNaN(formData.maxPlayers) || formData.maxPlayers < 1) {
      newErrors.maxPlayers = 'Max players must be at least 1'
    } else if (formData.maxPlayers > 1000) {
      newErrors.maxPlayers = 'Max players cannot exceed 1000'
    }
    
    setErrors(newErrors)
    return Object.keys(newErrors).length === 0
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    
    if (connectionStatus !== 'connected') {
      toast.error('Cannot create server while offline. Please wait for connection to restore.')
      return
    }
    
    if (!validateForm()) {
      toast.error('Please fix the errors in the form')
      return
    }
    
    const canRegisterUnderProxy = supportsProxyMode(serverSoftwareFromJSON(formData.software))
    const payload: CreateServerPayload = {
      ...formData,
      managementType: 'standalone',
      version: selectedVersion,
      proxyMode: canRegisterUnderProxy && Boolean(formData.proxyServerId),
      proxyServerId: canRegisterUnderProxy ? formData.proxyServerId : '',
      proxyRole: formData.proxyRole,
      port: useManualPort ? Number(formData.port) : undefined,
    }

    onOpenChange(false)
    resetForm()
    createMutation.mutate(payload)
  }

  const isOffline = connectionStatus !== 'connected'

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent size="wide" className="flex flex-col max-h-[90vh] overflow-hidden p-0 gap-0">
        <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
          <DialogHeader className="shrink-0 border-b border-border/60 px-4 pt-4 pb-3">
            <DialogTitle>Create Server</DialogTitle>
            <DialogDescription>
              Create a new Minecraft server instance.
            </DialogDescription>
          </DialogHeader>
          
          <div className="min-h-0 flex-1 overflow-y-auto px-4 py-3">
          <div className="grid gap-3">
            <div className="grid gap-2">
              <Label htmlFor="name">Server Name</Label>
              <Input
                id="name"
                value={formData.name}
                onChange={(e) => {
                  setFormData({ ...formData, name: e.target.value })
                  if (errors.name) setErrors({ ...errors, name: undefined })
                }}
                placeholder="My Server"
                className={errors.name ? 'border-destructive' : ''}
              />
              {errors.name && (
                <p className="text-sm text-destructive">{errors.name}</p>
              )}
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div className="grid gap-2">
                <Label htmlFor="software">Software</Label>
                <Select
                  value={formData.software}
                  onValueChange={(value) => {
                    const software = serverSoftwareFromJSON(value)
                    const nextMemory = memoryManuallySet
                      ? formData.memory
                      : Math.min(
                          getStartingResourcesForSoftware(software, startingOverrides).memory,
                          resolvedMaxMemory,
                        )
                    setFormData({ 
                      ...formData, 
                      software: value,
                      version: defaultVersionForServerSoftware(software),
                      proxyServerId: supportsProxyMode(software) ? formData.proxyServerId : '',
                      memory: nextMemory,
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
                <Label htmlFor="version">
                  Version
                  {versionsLoading && <span className="text-xs text-muted-foreground ml-1">(loading...)</span>}
                </Label>
                {formData.software === 'custom' ? (
                  <Input
                    id="version"
                    value={formData.version}
                    onChange={(e) => setFormData({ ...formData, version: e.target.value })}
                    placeholder="custom"
                    disabled
                  />
                ) : availableVersions && availableVersions.length > 0 ? (
                  <Select
                    value={selectedVersion}
                    onValueChange={(value) => setFormData({ ...formData, version: value })}
                  >
                    <SelectTrigger className="w-full">
                      <SelectValue placeholder="Select version" />
                    </SelectTrigger>
                    <SelectContent>
                      {availableVersions.map((v) => (
                        <SelectItem key={v.version} value={v.version}>
                          {v.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <Input
                    id="version"
                    value={formData.version}
                    onChange={(e) => setFormData({ ...formData, version: e.target.value })}
                    placeholder="1.21.4"
                  />
                )}
              </div>
            </div>

            {formData.software === 'custom' && (
              <div className="grid gap-2">
                <Label htmlFor="customJarUrl">Custom JAR URL</Label>
                <Input
                  id="customJarUrl"
                  value={formData.customJarUrl}
                  onChange={(e) => setFormData({ ...formData, customJarUrl: e.target.value })}
                  placeholder="https://example.com/server.jar"
                  type="url"
                />
                <p className="text-xs text-muted-foreground">
                  Direct download URL to a custom server JAR file
                </p>
              </div>
            )}

            <div className="grid gap-2">
              <Label htmlFor="template">Template (Optional)</Label>
              <Select
                value={formData.templateId || '__none__'}
                onValueChange={(value) => setFormData({ ...formData, templateId: value === '__none__' ? '' : value })}
              >
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Custom (No Template)" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="__none__">Custom (No Template)</SelectItem>
                  {templates?.map((template) => (
                    <SelectItem key={template.id} value={template.id}>
                      {template.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <p className="text-xs text-muted-foreground">
                Copies template files into this server once. The server is not linked to the template afterward.
              </p>
            </div>

            <div className="grid gap-2 min-w-0">
              <Label htmlFor="node">Node</Label>
              <div className="w-full min-w-0 overflow-hidden">
                <Select
                  value={formData.nodeId || '__none__'}
                  onValueChange={(value) => {
                    setFormData({ ...formData, nodeId: value === '__none__' ? '' : value })
                  }}
                >
                  <SelectTrigger className="w-full max-w-full min-w-0 overflow-hidden">
                    <span
                      className="block min-w-0 max-w-full flex-1 truncate text-left"
                      title={formData.nodeId
                        ? `${nodes?.find((node) => node.id === formData.nodeId)?.name || 'Unknown node'} (${nodes?.find((node) => node.id === formData.nodeId)?.liveStatus || nodes?.find((node) => node.id === formData.nodeId)?.status || 'unknown'})`
                        : 'Auto-select'}
                    >
                      {formData.nodeId
                        ? `${nodes?.find((node) => node.id === formData.nodeId)?.name || 'Unknown node'} (${nodes?.find((node) => node.id === formData.nodeId)?.liveStatus || nodes?.find((node) => node.id === formData.nodeId)?.status || 'unknown'})`
                        : 'Auto-select'}
                    </span>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">Auto-select</SelectItem>
                    {nodes?.map((node) => (
                      <SelectItem key={node.id} value={node.id} title={`${node.name} (${node.liveStatus || 'offline'})`}>
                        <span className="block truncate">{node.name} ({node.liveStatus || 'offline'})</span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>

            {supportsProxyMode(serverSoftwareFromJSON(formData.software)) ? (
              <ProxyRegistrationFields
                value={{
                  proxyServerId: formData.proxyServerId,
                  proxyRole: formData.proxyRole,
                }}
                onChange={(next) => setFormData({ ...formData, ...next })}
              />
            ) : (
              <div className="rounded-lg border bg-muted/40 p-3 text-sm text-muted-foreground">
                {isProxySoftware(serverSoftwareFromJSON(formData.software))
                  ? 'This software provisions a proxy directly. Register backends from create/edit or the Proxy tab.'
                  : 'This server software cannot register under a Velocity/Bungee proxy.'}
              </div>
            )}

            {/* Resource Allocation */}
            <div className="space-y-3 rounded-lg border p-5">
              <h4 className="text-sm font-medium">Resource Allocation</h4>
              
              <div className="grid gap-3 lg:grid-cols-2">
              <ResourceSlider
                label="Memory"
                value={formData.memory}
                onChange={(value) => {
                  setMemoryManuallySet(true)
                  setFormData({ ...formData, memory: value })
                  if (errors.memory) setErrors({ ...errors, memory: undefined })
                }}
                min={512}
                max={resolvedMaxMemory}
                step={256}
                unit="MB"
                formatValue={formatMemory}
                presets={memoryPresets}
                showAvailable={!!selectedNode}
                available={selectedNode?.availableMemory}
                error={errors.memory}
                description="RAM allocated to the server JVM"
              />

              <ResourceSlider
                label="Max Players"
                value={formData.maxPlayers}
                onChange={(value) => {
                  setFormData({ ...formData, maxPlayers: value })
                  if (errors.maxPlayers) setErrors({ ...errors, maxPlayers: undefined })
                }}
                min={1}
                max={1000}
                step={1}
                presets={playerPresets}
                error={errors.maxPlayers}
                description="Maximum concurrent players"
              />
              </div>
            </div>

            {/* Port */}
            <div className="grid gap-3 lg:grid-cols-2">
            <div className="grid gap-2">
              <div className="flex items-center gap-3">
                <Checkbox
                  id="manual-port"
                  checked={useManualPort}
                  onCheckedChange={(checked) => {
                    const enabled = checked === true
                    setUseManualPort(enabled)
                    if (!enabled) {
                      setFormData({ ...formData, port: '' })
                      if (errors.port) setErrors({ ...errors, port: undefined })
                    }
                  }}
                />
                <Label htmlFor="manual-port" className="cursor-pointer">Set custom port</Label>
              </div>
              {useManualPort && (
                <Input
                  id="port"
                  type="number"
                  min={1024}
                  max={65535}
                  value={formData.port}
                  onChange={(e) => {
                    setFormData({ ...formData, port: e.target.value })
                    if (errors.port) setErrors({ ...errors, port: undefined })
                  }}
                  className={errors.port ? 'border-destructive' : ''}
                  placeholder="25565"
                />
              )}
              {errors.port ? (
                <p className="text-xs text-destructive">{errors.port}</p>
              ) : useManualPort ? (
                <p className="text-xs text-muted-foreground">
                  Set a fixed port between 1024 and 65535.
                </p>
              ) : (
                <p className="text-xs text-muted-foreground">
                  {!formData.nodeId
                    ? 'Select a node to preview the estimated port.'
                    : estimatedPort != null
                      ? `Estimated port: ${estimatedPort} (guessed, reserved on create).`
                      : 'No free port found in the node range right now.'}
                </p>
              )}
            </div>

            <div className="grid gap-3">
            <div className="flex items-center justify-between rounded-lg border p-4 dark:border-border/50">
              <div className="space-y-0.5">
                <Label htmlFor="autoStart" className="cursor-pointer">Start after provision</Label>
                <p className="text-xs text-muted-foreground">
                  Start the server when provisioning finishes
                </p>
              </div>
              <Switch
                id="autoStart"
                checked={formData.autoStart}
                onCheckedChange={(checked) => setFormData({ ...formData, autoStart: checked })}
              />
            </div>

            <div className="flex items-center justify-between rounded-lg border p-4 dark:border-border/50">
              <div className="space-y-0.5">
                <Label htmlFor="autoStartOnBoot" className="cursor-pointer">Auto-start on daemon boot</Label>
                <p className="text-xs text-muted-foreground">
                  Start again when the daemon reconnects (if the server is stopped)
                </p>
              </div>
              <Switch
                id="autoStartOnBoot"
                checked={formData.autoStartOnBoot}
                onCheckedChange={(checked) => setFormData({ ...formData, autoStartOnBoot: checked })}
              />
            </div>

            <div className="flex items-center justify-between rounded-lg border p-4 dark:border-border/50">
              <div className="space-y-0.5">
                <Label htmlFor="restartOnCrash" className="cursor-pointer">Restart on crash</Label>
                <p className="text-xs text-muted-foreground">Automatically restart the server if it crashes</p>
              </div>
              <Switch
                id="restartOnCrash"
                checked={formData.restartOnCrash}
                onCheckedChange={(checked) => setFormData({ ...formData, restartOnCrash: checked })}
              />
            </div>
            </div>
            </div>
          </div>
          </div>

          <DialogFooter className="shrink-0 px-4 py-3 gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
            >
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={createMutation.isPending || isOffline}
            >
              {createMutation.isPending
                ? 'Creating...'
                : isOffline
                  ? 'Offline'
                  : 'Create Server'}
            </Button>
          </DialogFooter>
          
          {isOffline && (
            <p className="shrink-0 pb-3 px-4 text-sm text-center text-muted-foreground">
              Server creation is disabled while the API is offline.
            </p>
          )}
        </form>
      </DialogContent>
    </Dialog>
  )
}

