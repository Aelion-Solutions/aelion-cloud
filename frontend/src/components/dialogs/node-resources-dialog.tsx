'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { NodeApiResponse } from '@/types/api-responses'
import { api, getApiErrorMessage } from '@/lib/api'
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
import { Badge } from '@/components/ui/badge'
import { Progress } from '@/components/ui/progress'
import { Separator } from '@/components/ui/separator'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Switch } from '@/components/ui/switch'
import { ResourceSlider, formatMemory } from '@/components/ui/resource-slider'
import { toast } from 'sonner'
import { Cpu, MemoryStick, HardDrive, Network, AlertCircle, Info } from 'lucide-react'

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

export function NodeResourcesDialog({ node, open, onOpenChange }: NodeResourcesDialogProps) {
  const dialogKey = `${node.id}-${open ? 'open' : 'closed'}`

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <NodeResourcesDialogContent key={dialogKey} node={node} onOpenChange={onOpenChange} />
    </Dialog>
  )
}

function NodeResourcesDialogContent({ node, onOpenChange }: Pick<NodeResourcesDialogProps, 'node' | 'onOpenChange'>) {
  const queryClient = useQueryClient()
  const [formData, setFormData] = useState<NodeResourcesFormData>(() => getInitialNodeResourcesFormData(node))

  const nodeResources = node.resources || { cpu: 0, memory: 0, disk: 0 }
  const hardwareMemory = toPositiveFiniteNumber(node.hardware?.memory?.total, toFiniteNumber(nodeResources.memory, 0))
  const hardwareCores = toPositiveFiniteNumber(node.hardware?.cpu?.cores, toFiniteNumber(nodeResources.cpu, 0))
  const hardwareDisk = toPositiveFiniteNumber(node.hardware?.storage?.total, toFiniteNumber(nodeResources.disk, 0))

  const reservedRam = toFiniteNumber(formData.reservedRam, 0)
  const reservedDisk = toFiniteNumber(formData.reservedDisk, 0)
  const reservedCores = toFiniteNumber(formData.reservedCores, 0)

  const allocatableRamCap = Math.max(0, hardwareMemory - reservedRam)
  const allocatableDiskCap = Math.max(0, hardwareDisk - reservedDisk)
  const allocatableCoresCap = Math.max(0, hardwareCores - reservedCores)

  const effectiveMaxRam = formData.maxAllocatableRam > 0
    ? toFiniteNumber(formData.maxAllocatableRam, allocatableRamCap)
    : allocatableRamCap
  const effectiveMaxDisk = formData.maxAllocatableDisk > 0
    ? toFiniteNumber(formData.maxAllocatableDisk, allocatableDiskCap)
    : allocatableDiskCap
  const effectiveMaxCores = formData.maxAllocatableCores > 0
    ? toFiniteNumber(formData.maxAllocatableCores, allocatableCoresCap)
    : allocatableCoresCap

  const allocatedRes = node.allocatedResources || { cpu: 0, memory: 0, disk: 0 }
  const ramUtilization = effectiveMaxRam > 0 ? Math.min(100, (allocatedRes.memory / effectiveMaxRam) * 100) : 0
  const diskUtilization = effectiveMaxDisk > 0 ? Math.min(100, (allocatedRes.disk / effectiveMaxDisk) * 100) : 0
  const coresUtilization = effectiveMaxCores > 0 ? Math.min(100, (allocatedRes.cpu / effectiveMaxCores) * 100) : 0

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
      <DialogContent className="sm:max-w-[600px]">
        <form onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Resource Limits - {node.name}</DialogTitle>
            <DialogDescription>
              Configure how much of this node&apos;s hardware can be allocated to servers.
            </DialogDescription>
          </DialogHeader>

          <Tabs defaultValue="limits" className="mt-4">
            <TabsList className="grid w-full grid-cols-3">
              <TabsTrigger value="limits">Resource Limits</TabsTrigger>
              <TabsTrigger value="reserves">System Reserves</TabsTrigger>
              <TabsTrigger value="network">Network</TabsTrigger>
            </TabsList>

            <TabsContent value="limits" className="space-y-3 pt-4">
              <div className="rounded-lg border p-4 bg-muted/30">
                <div className="flex items-center gap-2 text-sm mb-3">
                  <Info className="h-4 w-4 text-muted-foreground" />
                  <span className="text-muted-foreground">
                    Maximum resources that can be allocated to servers on this node.
                  </span>
                </div>

                <div className="space-y-3">
                  <div className="space-y-2">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-2">
                        <MemoryStick className="h-4 w-4 text-accent" />
                        <Label>Max Allocatable RAM</Label>
                      </div>
                      <span className="text-sm text-muted-foreground">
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
                    <Progress value={ramUtilization} className="h-1.5" />
                    {!canReduceAllocatable('ram') && (
                      <p className="text-xs text-destructive flex items-center gap-1">
                        <AlertCircle className="h-3 w-3" />
                        Cannot set below currently allocated amount
                      </p>
                    )}
                  </div>

                  <div className="space-y-2">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-2">
                        <HardDrive className="h-4 w-4 text-primary" />
                        <Label>Max Allocatable Disk</Label>
                      </div>
                      <span className="text-sm text-muted-foreground">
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
                    <Progress value={diskUtilization} className="h-1.5" />
                  </div>

                  <div className="space-y-2">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-2">
                        <Cpu className="h-4 w-4 text-success" />
                        <Label>Max Allocatable CPU Cores</Label>
                      </div>
                      <span className="text-sm text-muted-foreground">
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
                    <Progress value={coresUtilization} className="h-1.5" />
                  </div>

                  <Separator />

                  <div className="space-y-3">
                    <div className="flex items-center justify-between gap-4">
                      <div className="space-y-1">
                        <Label htmlFor="allowCpuOverallocation">Allow overallocating CPU cores</Label>
                        <p className="text-xs text-muted-foreground">
                          Book more cores than physical capacity. CPUs time-slice; enabled by default.
                        </p>
                      </div>
                      <Switch
                        id="allowCpuOverallocation"
                        checked={formData.allowCpuOverallocation}
                        onCheckedChange={(checked) => setFormData({ ...formData, allowCpuOverallocation: checked })}
                      />
                    </div>
                    <div className="flex items-center justify-between gap-4">
                      <div className="space-y-1">
                        <Label htmlFor="allowMemoryOverallocation">Allow overallocating RAM</Label>
                        <p className="text-xs text-muted-foreground">
                          Book more RAM than capacity. Off by default to avoid host OOM.
                        </p>
                      </div>
                      <Switch
                        id="allowMemoryOverallocation"
                        checked={formData.allowMemoryOverallocation}
                        onCheckedChange={(checked) => setFormData({ ...formData, allowMemoryOverallocation: checked })}
                      />
                    </div>
                  </div>
                </div>
              </div>
            </TabsContent>

            <TabsContent value="reserves" className="space-y-3 pt-4">
              <div className="rounded-lg border p-4 bg-muted/30">
                <div className="flex items-center gap-2 text-sm mb-3">
                  <Info className="h-4 w-4 text-muted-foreground" />
                  <span className="text-muted-foreground">
                    Resources reserved for the operating system and daemon. These are subtracted from allocatable limits.
                  </span>
                </div>

                <div className="grid gap-3">
                  <div className="grid gap-2">
                    <Label htmlFor="reservedRam">Reserved RAM (MB)</Label>
                    <Input
                      id="reservedRam"
                      type="number"
                      min={256}
                      max={8192}
                      value={formData.reservedRam}
                      onChange={(e) => setFormData({ ...formData, reservedRam: Number.parseInt(e.target.value, 10) || 1024 })}
                    />
                    <p className="text-xs text-muted-foreground">Recommended: 1024 MB (1 GB) minimum for OS</p>
                  </div>

                  <div className="grid gap-2">
                    <Label htmlFor="reservedDisk">Reserved Disk (MB)</Label>
                    <Input
                      id="reservedDisk"
                      type="number"
                      min={1024}
                      max={102400}
                      value={formData.reservedDisk}
                      onChange={(e) => setFormData({ ...formData, reservedDisk: Number.parseInt(e.target.value, 10) || 10240 })}
                    />
                    <p className="text-xs text-muted-foreground">Recommended: 10240 MB (10 GB) minimum for OS and daemon</p>
                  </div>

                  <div className="grid gap-2">
                    <Label htmlFor="reservedCores">Reserved CPU Cores</Label>
                    <Input
                      id="reservedCores"
                      type="number"
                      min={0.5}
                      max={4}
                      step={0.5}
                      value={formData.reservedCores}
                      onChange={(e) => setFormData({ ...formData, reservedCores: Number.parseFloat(e.target.value) || 1 })}
                    />
                    <p className="text-xs text-muted-foreground">Recommended: 1 core minimum for OS operations</p>
                  </div>
                </div>
              </div>
            </TabsContent>

            <TabsContent value="network" className="space-y-3 pt-4">
              <div className="rounded-lg border p-4 bg-muted/30">
                <div className="flex items-center gap-2 text-sm mb-3">
                  <Network className="h-4 w-4 text-muted-foreground" />
                  <span className="text-muted-foreground">
                    Configure the port range available for Minecraft servers on this node.
                  </span>
                </div>

                <div className="grid gap-3">
                  <div className="grid grid-cols-2 gap-4">
                    <div className="grid gap-2">
                      <Label htmlFor="portRangeStart">Port Range Start</Label>
                      <Input
                        id="portRangeStart"
                        type="number"
                        min={1024}
                        max={65535}
                        value={formData.portRangeStart}
                        onChange={(e) => setFormData({ ...formData, portRangeStart: Number.parseInt(e.target.value, 10) || 25565 })}
                      />
                    </div>
                    <div className="grid gap-2">
                      <Label htmlFor="portRangeEnd">Port Range End</Label>
                      <Input
                        id="portRangeEnd"
                        type="number"
                        min={1024}
                        max={65535}
                        value={formData.portRangeEnd}
                        onChange={(e) => setFormData({ ...formData, portRangeEnd: Number.parseInt(e.target.value, 10) || 25665 })}
                      />
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge variant="secondary">{portCount} ports available</Badge>
                    {formData.portRangeStart > formData.portRangeEnd && (
                      <Badge variant="destructive">Invalid range</Badge>
                    )}
                  </div>

                  <Separator />

                  <div className="grid gap-2">
                    <Label htmlFor="reservedPorts">Reserved Ports</Label>
                    <Input
                      id="reservedPorts"
                      value={formData.reservedPorts}
                      onChange={(e) => setFormData({ ...formData, reservedPorts: e.target.value })}
                      placeholder="e.g., 25565, 25566, 25567"
                    />
                    <p className="text-xs text-muted-foreground">
                      Comma-separated list of ports that cannot be assigned to servers.
                      {reservedPortsArray.length > 0 && (
                        <span className="ml-1">({reservedPortsArray.length} ports reserved)</span>
                      )}
                    </p>
                  </div>
                </div>
              </div>
            </TabsContent>
          </Tabs>

          <DialogFooter className="mt-6">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button 
              type="submit" 
              disabled={updateMutation.isPending || !canReduceAllocatable('ram')}
            >
              {updateMutation.isPending ? 'Saving...' : 'Save Changes'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
  )
}
