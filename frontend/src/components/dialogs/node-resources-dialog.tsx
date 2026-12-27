'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import { formatMemory } from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  Divider,
  Field,
  ProgressMeter,
  ResourceSlider,
  SwitchControl,
  Tag,
  VantageModal,
} from '@/ui'
import { toast } from 'sonner'
import { AlertCircle, Cpu, HardDrive, Info, MemoryStick, Network } from 'lucide-react'

type NodeResourcesDialogNode = NodeApiResponse

interface NodeResourcesDialogProps {
  node: NodeResourcesDialogNode
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface NodeResourcesFormData {
  maxAllocatableRam: number
  maxAllocatableDisk: number
  maxAllocatableCores: number
  reservedRam: number
  reservedDisk: number
  reservedCores: number
  allowCpuOverallocation: boolean
  allowMemoryOverallocation: boolean
  portRangeStart: number
  portRangeEnd: number
  reservedPorts: string
}

function toFiniteNumber(value: number | undefined, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback
}

function toPositiveFiniteNumber(value: number | undefined, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : fallback
}

export interface ResourceSliderBounds {
  min: number
  max: number
}

/**
 * Computes safe slider bounds (`min <= max`) that respect existing overcommit values
 * and expose overcommit headroom when enabled instead of wedging the slider.
 */
export function computeResourceSliderBounds(params: {
  allocated: number
  minFloor: number
  physicalCap: number
  hardwareTotal: number
  effectiveMax: number
  allowOvercommit: boolean
  overcommitMultiplier?: number
}): ResourceSliderBounds {
  const {
    allocated,
    minFloor,
    physicalCap,
    hardwareTotal,
    effectiveMax,
    allowOvercommit,
    overcommitMultiplier = 4,
  } = params
  const min = allocated > 0 ? allocated : minFloor
  const baseCap = allowOvercommit
    ? Math.max(physicalCap, hardwareTotal) * overcommitMultiplier
    : physicalCap
  const max = Math.max(min, baseCap, effectiveMax)
  return { min, max }
}

function getInitialNodeResourcesFormData(node: NodeResourcesDialogNode): NodeResourcesFormData {
  const resources = node.resources || { cpu: 0, memory: 0, disk: 0 }
  const reservedRam = node.reservedRam ?? 1024
  const reservedDisk = node.reservedDisk ?? 10240
  const reservedCores = node.reservedCores ?? 1
  return {
    maxAllocatableRam: node.maxAllocatableRam ?? Math.max(0, resources.memory - reservedRam),
    maxAllocatableDisk: node.maxAllocatableDisk ?? Math.max(0, resources.disk - reservedDisk),
    maxAllocatableCores: node.maxAllocatableCores ?? Math.max(0, resources.cpu - reservedCores),
    reservedRam,
    reservedDisk,
    reservedCores,
    allowCpuOverallocation: node.allowCpuOverallocation !== false,
    allowMemoryOverallocation: node.allowMemoryOverallocation === true,
    portRangeStart: node.portRangeStart ?? 25565,
    portRangeEnd: node.portRangeEnd ?? 25665,
    reservedPorts: (node.reservedPorts ?? []).join(', '),
  }
}

const TAB_TRIGGER_CLASS = cn(
  'inline-flex h-8 flex-1 items-center justify-center rounded-[var(--ae-radius-sm)] px-3 text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]',
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
  'hover:text-[var(--ae-text-primary)]',
  'data-[state=active]:bg-[var(--ae-bg-surface)] data-[state=active]:text-[var(--ae-text-primary)] data-[state=active]:shadow-xs',
)

export function NodeResourcesDialog({ node, open, onOpenChange }: NodeResourcesDialogProps) {
  const dialogKey = `${node.id}-${open ? 'open' : 'closed'}`

  return (
    <NodeResourcesDialogContent
      key={dialogKey}
      node={node}
      open={open}
      onOpenChange={onOpenChange}
    />
  )
}

function NodeResourcesDialogContent({ node, open, onOpenChange }: NodeResourcesDialogProps) {
  const queryClient = useQueryClient()
  const [formData, setFormData] = useState<NodeResourcesFormData>(() =>
    getInitialNodeResourcesFormData(node),
  )

  const nodeResources = node.resources || { cpu: 0, memory: 0, disk: 0 }
  const hardwareMemory = toPositiveFiniteNumber(
    node.hardware?.memory?.total,
    toFiniteNumber(nodeResources.memory, 0),
  )
  const hardwareCores = toPositiveFiniteNumber(
    node.hardware?.cpu?.cores,
    toFiniteNumber(nodeResources.cpu, 0),
  )
  const hardwareDisk = toPositiveFiniteNumber(
    node.hardware?.storage?.total,
    toFiniteNumber(nodeResources.disk, 0),
  )

  const reservedRam = toFiniteNumber(formData.reservedRam, 0)
  const reservedDisk = toFiniteNumber(formData.reservedDisk, 0)
  const reservedCores = toFiniteNumber(formData.reservedCores, 0)

  const allocatableRamCap = Math.max(0, hardwareMemory - reservedRam)
  const allocatableDiskCap = Math.max(0, hardwareDisk - reservedDisk)
  const allocatableCoresCap = Math.max(0, hardwareCores - reservedCores)

  const effectiveMaxRam =
    formData.maxAllocatableRam > 0
      ? toFiniteNumber(formData.maxAllocatableRam, allocatableRamCap)
      : allocatableRamCap
  const effectiveMaxDisk =
    formData.maxAllocatableDisk > 0
      ? toFiniteNumber(formData.maxAllocatableDisk, allocatableDiskCap)
      : allocatableDiskCap
  const effectiveMaxCores =
    formData.maxAllocatableCores > 0
      ? toFiniteNumber(formData.maxAllocatableCores, allocatableCoresCap)
      : allocatableCoresCap

  const allocatedRes = node.allocatedResources || { cpu: 0, memory: 0, disk: 0 }
  const ramUtilization =
    effectiveMaxRam > 0 ? Math.min(100, (allocatedRes.memory / effectiveMaxRam) * 100) : 0
  const diskUtilization =
    effectiveMaxDisk > 0 ? Math.min(100, (allocatedRes.disk / effectiveMaxDisk) * 100) : 0
  const coresUtilization =
    effectiveMaxCores > 0 ? Math.min(100, (allocatedRes.cpu / effectiveMaxCores) * 100) : 0

  const ramBounds = computeResourceSliderBounds({
    allocated: allocatedRes.memory,
    minFloor: 512,
    physicalCap: allocatableRamCap,
    hardwareTotal: hardwareMemory,
    effectiveMax: effectiveMaxRam,
    allowOvercommit: formData.allowMemoryOverallocation,
    overcommitMultiplier: 2,
  })
  const diskBounds = computeResourceSliderBounds({
    allocated: allocatedRes.disk,
    minFloor: 1024,
    physicalCap: allocatableDiskCap,
    hardwareTotal: hardwareDisk,
    effectiveMax: effectiveMaxDisk,
    allowOvercommit: true,
    overcommitMultiplier: 4,
  })
  const coresBounds = computeResourceSliderBounds({
    allocated: allocatedRes.cpu,
    minFloor: 0.5,
    physicalCap: allocatableCoresCap,
    hardwareTotal: hardwareCores,
    effectiveMax: effectiveMaxCores,
    allowOvercommit: formData.allowCpuOverallocation,
    overcommitMultiplier: 4,
  })

  const portCount = formData.portRangeEnd - formData.portRangeStart + 1
  const reservedPortsArray = formData.reservedPorts
    .split(',')
    .map((p) => Number.parseInt(p.trim(), 10))
    .filter((p) => !Number.isNaN(p))

  const updateMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      const payload = {
        maxAllocatableRam: data.maxAllocatableRam || undefined,
        maxAllocatableDisk: data.maxAllocatableDisk || undefined,
        maxAllocatableCores: data.maxAllocatableCores || undefined,
        reservedRam: data.reservedRam,
        reservedDisk: data.reservedDisk,
        reservedCores: data.reservedCores,
        allowCpuOverallocation: data.allowCpuOverallocation,
        allowMemoryOverallocation: data.allowMemoryOverallocation,
        portRangeStart: data.portRangeStart,
        portRangeEnd: data.portRangeEnd,
        reservedPorts: reservedPortsArray,
        tags: node.tags,
      }
      const response = await api.put(`/api/nodes/${node.id}`, payload)
      return response.data
    },
    onSuccess: () => {
      toast.success('Node resources updated')
      void queryClient.invalidateQueries({ queryKey: ['node', node.id] })
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to update resources'))
    },
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (formData.portRangeStart > formData.portRangeEnd) {
      toast.error('Port range start must be less than or equal to end')
      return
    }
    updateMutation.mutate(formData)
  }

  const canReduceAllocatable = (type: 'ram' | 'disk' | 'cores') => {
    if (type === 'ram') return formData.maxAllocatableRam >= allocatedRes.memory
    if (type === 'disk') return formData.maxAllocatableDisk >= allocatedRes.disk
    return formData.maxAllocatableCores >= allocatedRes.cpu
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="md"
      className="sm:max-w-[600px]"
      title={`Resource Limits - ${node.name}`}
      description="Configure how much of this node's hardware can be allocated to servers."
      footer={
        <>
          <ActionButton type="button" variant="secondary" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form="node-resources-form"
            variant="primary"
            loading={updateMutation.isPending}
            disabled={!canReduceAllocatable('ram')}
          >
            {updateMutation.isPending ? 'Saving...' : 'Save Changes'}
          </ActionButton>
        </>
      }
    >
      <form id="node-resources-form" onSubmit={handleSubmit}>
        <TabsPrimitive.Root defaultValue="limits" className="w-full">
          <TabsPrimitive.List className="grid w-full grid-cols-3 gap-1 rounded-[var(--ae-radius-seg)] bg-[var(--ae-bg-recessed)] p-1">
            <TabsPrimitive.Trigger value="limits" className={TAB_TRIGGER_CLASS}>
              Resource Limits
            </TabsPrimitive.Trigger>
            <TabsPrimitive.Trigger value="reserves" className={TAB_TRIGGER_CLASS}>
              System Reserves
            </TabsPrimitive.Trigger>
            <TabsPrimitive.Trigger value="network" className={TAB_TRIGGER_CLASS}>
              Network
            </TabsPrimitive.Trigger>
          </TabsPrimitive.List>

          <TabsPrimitive.Content value="limits" className="mt-4 space-y-4">
            <div className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4">
              <div className="flex items-center gap-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                <Info
                  size={15}
                  strokeWidth={1.5}
                  className="shrink-0 text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
                <span>Maximum resources that can be allocated to servers on this node.</span>
              </div>

              <div className="space-y-4">
                <div className="space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <MemoryStick
                        size={15}
                        strokeWidth={1.5}
                        className="text-[var(--ae-accent)]"
                        aria-hidden="true"
                      />
                      <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                        Max Allocatable RAM
                      </span>
                    </div>
                    <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                      {formatMemory(allocatedRes.memory)} used of {formatMemory(effectiveMaxRam)}
                    </span>
                  </div>
                  <ResourceSlider
                    label="Max RAM"
                    min={ramBounds.min}
                    max={ramBounds.max}
                    value={effectiveMaxRam}
                    onChange={(value) => setFormData({ ...formData, maxAllocatableRam: value })}
                    formatValue={formatMemory}
                    unit="MB"
                    showAvailable={allocatableRamCap > 0 && ramBounds.max > allocatableRamCap}
                    available={allocatableRamCap}
                  />
                  <ProgressMeter
                    value={ramUtilization}
                    tone={ramUtilization >= 90 ? 'fault' : ramUtilization >= 70 ? 'warn' : 'live'}
                    size="sm"
                  />
                  {!canReduceAllocatable('ram') && (
                    <p className="flex items-center gap-1 text-[0.75rem] font-medium text-[var(--ae-status-fault)]">
                      <AlertCircle size={12} strokeWidth={1.5} aria-hidden="true" />
                      Cannot set below currently allocated amount
                    </p>
                  )}
                </div>

                <div className="space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <HardDrive
                        size={15}
                        strokeWidth={1.5}
                        className="text-[var(--ae-status-active)]"
                        aria-hidden="true"
                      />
                      <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                        Max Allocatable Disk
                      </span>
                    </div>
                    <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                      {formatMemory(allocatedRes.disk)} used of {formatMemory(effectiveMaxDisk)}
                    </span>
                  </div>
                  <ResourceSlider
                    label="Max Disk"
                    min={diskBounds.min}
                    max={diskBounds.max}
                    value={effectiveMaxDisk}
                    onChange={(value) => setFormData({ ...formData, maxAllocatableDisk: value })}
                    formatValue={formatMemory}
                    unit="MB"
                    showAvailable={allocatableDiskCap > 0 && diskBounds.max > allocatableDiskCap}
                    available={allocatableDiskCap}
                  />
                  <ProgressMeter
                    value={diskUtilization}
                    tone={diskUtilization >= 90 ? 'fault' : diskUtilization >= 70 ? 'warn' : 'live'}
                    size="sm"
                  />
                </div>

                <div className="space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <Cpu
                        size={15}
                        strokeWidth={1.5}
                        className="text-[var(--ae-status-live)]"
                        aria-hidden="true"
                      />
                      <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                        Max Allocatable CPU Cores
                      </span>
                    </div>
                    <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                      {allocatedRes.cpu.toFixed(1)} used of {effectiveMaxCores.toFixed(1)}
                    </span>
                  </div>
                  <ResourceSlider
                    label="Max CPU"
                    min={coresBounds.min}
                    max={coresBounds.max}
                    value={effectiveMaxCores}
                    onChange={(value) => setFormData({ ...formData, maxAllocatableCores: value })}
                    formatValue={(v) => `${v.toFixed(1)} cores`}
                    step={0.5}
                    showAvailable={allocatableCoresCap > 0 && coresBounds.max > allocatableCoresCap}
                    available={allocatableCoresCap}
                  />
                  <ProgressMeter
                    value={coresUtilization}
                    tone={coresUtilization >= 90 ? 'fault' : coresUtilization >= 70 ? 'warn' : 'live'}
                    size="sm"
                  />
                </div>

                <Divider />

                <div className="space-y-3">
                  <SwitchControl
                    id="allowCpuOverallocation"
                    label="Allow overallocating CPU cores"
                    description="Book more cores than physical capacity. CPUs time-slice; enabled by default."
                    checked={formData.allowCpuOverallocation}
                    onCheckedChange={(checked) =>
                      setFormData({ ...formData, allowCpuOverallocation: checked })
                    }
                  />
                  <SwitchControl
                    id="allowMemoryOverallocation"
                    label="Allow overallocating RAM"
                    description="Book more RAM than capacity. Off by default to avoid host OOM."
                    checked={formData.allowMemoryOverallocation}
                    onCheckedChange={(checked) =>
                      setFormData({ ...formData, allowMemoryOverallocation: checked })
                    }
                  />
                </div>
              </div>
            </div>
          </TabsPrimitive.Content>

          <TabsPrimitive.Content value="reserves" className="mt-4 space-y-4">
            <div className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4">
              <div className="flex items-center gap-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                <Info
                  size={15}
                  strokeWidth={1.5}
                  className="shrink-0 text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
                <span>
                  Resources reserved for the operating system and daemon. These are subtracted from
                  allocatable limits.
                </span>
              </div>

              <div className="space-y-3">
                <Field
                  id="reservedRam"
                  label="Reserved RAM (MB)"
                  type="number"
                  min={256}
                  max={8192}
                  value={formData.reservedRam}
                  onChange={(e) =>
                    setFormData({
                      ...formData,
                      reservedRam: Number.parseInt(e.target.value, 10) || 1024,
                    })
                  }
                  hint="Recommended: 1024 MB (1 GB) minimum for OS"
                />

                <Field
                  id="reservedDisk"
                  label="Reserved Disk (MB)"
                  type="number"
                  min={1024}
                  max={102400}
                  value={formData.reservedDisk}
                  onChange={(e) =>
                    setFormData({
                      ...formData,
                      reservedDisk: Number.parseInt(e.target.value, 10) || 10240,
                    })
                  }
                  hint="Recommended: 10240 MB (10 GB) minimum for OS and daemon"
                />

                <Field
                  id="reservedCores"
                  label="Reserved CPU Cores"
                  type="number"
                  min={0.5}
                  max={4}
                  step={0.5}
                  value={formData.reservedCores}
                  onChange={(e) =>
                    setFormData({
                      ...formData,
                      reservedCores: Number.parseFloat(e.target.value) || 1,
                    })
                  }
                  hint="Recommended: 1 core minimum for OS operations"
                />
              </div>
            </div>
          </TabsPrimitive.Content>

          <TabsPrimitive.Content value="network" className="mt-4 space-y-4">
            <div className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4">
              <div className="flex items-center gap-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                <Network
                  size={15}
                  strokeWidth={1.5}
                  className="shrink-0 text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
                <span>Configure the port range available for Minecraft servers on this node.</span>
              </div>

              <div className="space-y-3">
                <div className="grid grid-cols-2 gap-4">
                  <Field
                    id="portRangeStart"
                    label="Port Range Start"
                    type="number"
                    min={1024}
                    max={65535}
                    value={formData.portRangeStart}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        portRangeStart: Number.parseInt(e.target.value, 10) || 25565,
                      })
                    }
                  />
                  <Field
                    id="portRangeEnd"
                    label="Port Range End"
                    type="number"
                    min={1024}
                    max={65535}
                    value={formData.portRangeEnd}
                    onChange={(e) =>
                      setFormData({
                        ...formData,
                        portRangeEnd: Number.parseInt(e.target.value, 10) || 25665,
                      })
                    }
                  />
                </div>

                <div className="flex items-center gap-2">
                  <Tag tone="neutral" className="tabular-nums">
                    {portCount} ports available
                  </Tag>
                  {formData.portRangeStart > formData.portRangeEnd && (
                    <Tag tone="fault">Invalid range</Tag>
                  )}
                </div>

                <Divider />

                <Field
                  id="reservedPorts"
                  label="Reserved Ports"
                  value={formData.reservedPorts}
                  onChange={(e) => setFormData({ ...formData, reservedPorts: e.target.value })}
                  placeholder="e.g., 25565, 25566, 25567"
                  hint={`Comma-separated list of ports that cannot be assigned to servers.${
                    reservedPortsArray.length > 0
                      ? ` (${reservedPortsArray.length} ports reserved)`
                      : ''
                  }`}
                />
              </div>
            </div>
          </TabsPrimitive.Content>
        </TabsPrimitive.Root>
      </form>
    </VantageModal>
  )
}
