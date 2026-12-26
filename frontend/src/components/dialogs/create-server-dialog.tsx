'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  getStartingResourcesForSoftware,
  defaultVersionForServerSoftware,
  isProxySoftware,
  supportsProxyMode,
  ServerSoftware,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  type PersistedNodeStatus,
  type RestProxyRelationRole,
  type SoftwareStartingResourcesMap,
} from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatMemoryMiB } from '@/lib/format-memory'
import { getIdempotencyKey, clearIdempotencyKey } from '@/lib/idempotency'
import {
  SERVER_SOFTWARE_OPTIONS,
  getServerSoftwareLabel,
} from '@/lib/runtime-options'
import {
  ActionButton,
  CheckboxControl,
  Field,
  InlineNotice,
  ResourceSlider,
  SelectField,
  SwitchControl,
  VantageDrawer,
} from '@/ui'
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

type CreateServerPayload = Omit<
  CreateServerFormData,
  'port' | 'managementType' | 'proxyServerId' | 'proxyRole'
> & {
  port?: number
  managementType: 'standalone'
  proxyMode: boolean
  proxyServerId: string
  proxyRole: RestProxyRelationRole
}

const MEMORY_PRESETS = [
  { label: '512 MiB', value: 512 },
  { label: '1 GiB', value: 1024 },
  { label: '2 GiB', value: 2048 },
  { label: '4 GiB', value: 4096 },
  { label: '8 GiB', value: 8192 },
  { label: '16 GiB', value: 16384 },
] as const

const PLAYER_PRESETS = [
  { label: '10', value: 10 },
  { label: '20', value: 20 },
  { label: '50', value: 50 },
  { label: '100', value: 100 },
  { label: '200', value: 200 },
] as const

const CREATE_SERVER_FORM_ID = 'create-server-drawer-form'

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
      getStartingResourcesForSoftware(serverSoftwareFromJSON(formData.software), startingOverrides)
        .memory,
      resolvedMaxMemory,
    )
    if (formData.memory === recommended) {
      return
    }

    // eslint-disable-next-line react-hooks/set-state-in-effect
    setFormData((current) => ({
      ...current,
      memory: recommended,
    }))
  }, [
    formData.memory,
    formData.software,
    memoryManuallySet,
    open,
    resolvedMaxMemory,
    startingOverrides,
  ])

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

    const resources =
      typeof node.resources === 'string' ? JSON.parse(node.resources) : node.resources || {}
    const allocated =
      typeof node.allocatedResources === 'string'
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

  const softwareOptions = useMemo(
    () =>
      SERVER_SOFTWARE_OPTIONS.map((software) => ({
        value: serverSoftwareToJSON(software),
        label: getServerSoftwareLabel(software),
      })),
    [],
  )

  const versionOptions = useMemo(
    () =>
      (availableVersions ?? []).map((v) => ({
        value: v.version,
        label: v.label,
      })),
    [availableVersions],
  )

  const templateOptions = useMemo(
    () => [
      { value: '__none__', label: 'Custom (No Template)' },
      ...(templates ?? []).map((template) => ({
        value: template.id,
        label: template.name,
      })),
    ],
    [templates],
  )

  const nodeOptions = useMemo(
    () => [
      { value: '__none__', label: 'Auto-select' },
      ...(nodes ?? []).map((node) => ({
        value: node.id,
        label: `${node.name} (${node.liveStatus || node.status || 'offline'})`,
      })),
    ],
    [nodes],
  )

  const createMutation = useMutation({
    mutationFn: async (data: CreateServerPayload) => {
      const idempotencyScope = `servers:create:${data.name.trim().toLowerCase()}:${data.nodeId || 'auto'}`
      const idempotencyKey = getIdempotencyKey(idempotencyScope)
      const { proxyServerId, proxyRole, ...createBody } = data
      const response = await api.post(
        '/api/servers',
        {
          ...createBody,
          nodeId: createBody.nodeId || undefined,
          templateId: createBody.templateId || undefined,
          customJarUrl: createBody.customJarUrl || undefined,
          jvmArgs: [],
          serverArgs: [],
          environment: {},
        },
        {
          headers: {
            'Idempotency-Key': idempotencyKey,
          },
        },
      )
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
      newErrors.name =
        'Server name can only contain letters, numbers, spaces, hyphens, and underscores'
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
      newErrors.memory = 'Memory must be at least 512 MiB'
    } else if (formData.memory > resolvedMaxMemory) {
      newErrors.memory = `Memory cannot exceed ${formatMemoryMiB(resolvedMaxMemory)}`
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
    <VantageDrawer
      open={open}
      onOpenChange={onOpenChange}
      size="2xl"
      title="Create Server"
      description="Create a new Minecraft server instance"
      footer={
        <div className="flex w-full flex-col gap-2">
          <div className="flex items-center justify-end gap-2">
            <ActionButton variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </ActionButton>
            <ActionButton
              type="submit"
              form={CREATE_SERVER_FORM_ID}
              variant="primary"
              loading={createMutation.isPending}
              disabled={createMutation.isPending || isOffline}
            >
              {createMutation.isPending ? 'Creating' : isOffline ? 'Offline' : 'Create Server'}
            </ActionButton>
          </div>
          {isOffline ? (
            <InlineNotice
              tone="warn"
              title="Server creation is disabled while the API is offline."
            />
          ) : null}
        </div>
      }
    >
      <form id={CREATE_SERVER_FORM_ID} onSubmit={handleSubmit} className="space-y-4">
        <Field
          id="name"
          label="Server Name"
          value={formData.name}
          onChange={(e) => {
            setFormData({ ...formData, name: e.target.value })
            if (errors.name) setErrors({ ...errors, name: undefined })
          }}
          placeholder="My Server"
          error={errors.name}
        />

        <div className="grid gap-3 sm:grid-cols-2">
          <SelectField
            id="software"
            label="Software"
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
            options={softwareOptions}
          />

          {formData.software === 'custom' ? (
            <Field
              id="version"
              label="Version"
              value={formData.version}
              onChange={(e) => setFormData({ ...formData, version: e.target.value })}
              placeholder="custom"
              disabled
            />
          ) : versionOptions.length > 0 ? (
            <SelectField
              id="version"
              label={versionsLoading ? 'Version (loading)' : 'Version'}
              placeholder="Select version"
              value={selectedVersion}
              onValueChange={(value) => setFormData({ ...formData, version: value })}
              options={versionOptions}
            />
          ) : (
            <Field
              id="version"
              label={versionsLoading ? 'Version (loading)' : 'Version'}
              value={formData.version}
              onChange={(e) => setFormData({ ...formData, version: e.target.value })}
              placeholder="1.21.4"
            />
          )}
        </div>

        {formData.software === 'custom' ? (
          <Field
            id="customJarUrl"
            label="Custom JAR URL"
            hint="Direct download URL to a custom server JAR file"
            value={formData.customJarUrl}
            onChange={(e) => setFormData({ ...formData, customJarUrl: e.target.value })}
            placeholder="https://example.com/server.jar"
            type="url"
          />
        ) : null}

        <SelectField
          id="template"
          label="Template (Optional)"
          hint="Copies template files into this server once. The server is not linked to the template afterward"
          placeholder="Custom (No Template)"
          value={formData.templateId || '__none__'}
          onValueChange={(value) =>
            setFormData({ ...formData, templateId: value === '__none__' ? '' : value })
          }
          options={templateOptions}
        />

        <SelectField
          id="node"
          label="Node"
          placeholder="Auto-select"
          value={formData.nodeId || '__none__'}
          onValueChange={(value) =>
            setFormData({ ...formData, nodeId: value === '__none__' ? '' : value })
          }
          options={nodeOptions}
        />

        {supportsProxyMode(serverSoftwareFromJSON(formData.software)) ? (
          <ProxyRegistrationFields
            value={{
              proxyServerId: formData.proxyServerId,
              proxyRole: formData.proxyRole,
            }}
            onChange={(next) => setFormData({ ...formData, ...next })}
          />
        ) : (
          <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3 text-[0.8125rem] text-[var(--ae-text-secondary)]">
            {isProxySoftware(serverSoftwareFromJSON(formData.software))
              ? 'This software provisions a proxy directly. Register backends from create/edit or the Proxy tab.'
              : 'This server software cannot register under a Velocity/Bungee proxy.'}
          </div>
        )}

        <section className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
          <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
            Resource Allocation
          </h4>

          <div className="grid gap-4 lg:grid-cols-2">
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
              unit="MiB"
              formatValue={(val) => formatMemoryMiB(val)}
              presets={MEMORY_PRESETS}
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
              presets={PLAYER_PRESETS}
              error={errors.maxPlayers}
              description="Maximum concurrent players"
            />
          </div>
        </section>

        <div className="grid gap-4 lg:grid-cols-2">
          <div className="space-y-2.5 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
            <CheckboxControl
              id="manual-port"
              label="Set custom port"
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

            {useManualPort ? (
              <Field
                id="port"
                type="number"
                min={1024}
                max={65535}
                value={formData.port}
                onChange={(e) => {
                  setFormData({ ...formData, port: e.target.value })
                  if (errors.port) setErrors({ ...errors, port: undefined })
                }}
                error={errors.port}
                hint={!errors.port ? 'Set a fixed port between 1024 and 65535' : undefined}
                placeholder="25565"
              />
            ) : (
              <p className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
                {!formData.nodeId
                  ? 'Select a node to preview the estimated port'
                  : estimatedPort != null
                    ? `Estimated port: ${estimatedPort} (guessed, reserved on create)`
                    : 'No free port found in the node range right now'}
              </p>
            )}
          </div>

          <div className="space-y-2.5">
            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
              <SwitchControl
                id="autoStart"
                label="Start after provision"
                description="Start the server when provisioning finishes"
                checked={formData.autoStart}
                onCheckedChange={(checked) => setFormData({ ...formData, autoStart: checked })}
              />
            </div>

            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
              <SwitchControl
                id="autoStartOnBoot"
                label="Auto-start on daemon boot"
                description="Start again when the daemon reconnects (if the server is stopped)"
                checked={formData.autoStartOnBoot}
                onCheckedChange={(checked) =>
                  setFormData({ ...formData, autoStartOnBoot: checked })
                }
              />
            </div>

            <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
              <SwitchControl
                id="restartOnCrash"
                label="Restart on crash"
                description="Automatically restart the server if it crashes"
                checked={formData.restartOnCrash}
                onCheckedChange={(checked) =>
                  setFormData({ ...formData, restartOnCrash: checked })
                }
              />
            </div>
          </div>
        </div>
      </form>
    </VantageDrawer>
  )
}
