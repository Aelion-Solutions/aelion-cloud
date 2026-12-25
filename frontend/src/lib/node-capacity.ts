/** Helpers for node allocation capacity vs host physical resources. */

export interface NodeCapacitySource {
  maxAllocatableRam?: number | null
  maxAllocatableDisk?: number | null
  reservedRam?: number | null
  reservedDisk?: number | null
  resources?: {
    memory?: number
    disk?: number
    memoryWarningThreshold?: number
    diskWarningThreshold?: number
  } | null
  hardware?: {
    memory?: {
      total?: number
      available?: number
    } | null
    storage?: {
      total?: number
      available?: number
    } | null
  } | null
}

export interface HostResourceUsage {
  total: number
  available: number | null
  used: number | null
  usedPercent: number | null
}

function computeHostUsage(
  metric: { total?: number; available?: number } | null | undefined,
): HostResourceUsage | null {
  const total = metric?.total
  if (typeof total !== 'number' || !Number.isFinite(total) || total <= 0) {
    return null
  }
  const available = metric?.available
  if (typeof available !== 'number' || !Number.isFinite(available)) {
    return {
      total,
      available: null,
      used: null,
      usedPercent: null,
    }
  }
  const clampedAvailable = Math.max(0, Math.min(total, available))
  const used = Math.max(0, total - clampedAvailable)
  return {
    total,
    available: clampedAvailable,
    used,
    usedPercent: (used / total) * 100,
  }
}

/** Server allocation ceiling in MB (not host RAM). */
export function getNodeAllocatableMemoryMb(node: NodeCapacitySource): number {
  if (typeof node.maxAllocatableRam === 'number' && node.maxAllocatableRam > 0) {
    return node.maxAllocatableRam
  }
  const total = node.resources?.memory ?? 0
  const reserved = node.reservedRam ?? 1024
  return Math.max(0, total - reserved)
}

/** Server disk allocation ceiling in MB (falls back to node resources.disk). */
export function getNodeAllocatableDiskMb(node: NodeCapacitySource): number {
  if (typeof node.maxAllocatableDisk === 'number' && node.maxAllocatableDisk > 0) {
    return node.maxAllocatableDisk
  }
  return Math.max(0, node.resources?.disk ?? 0)
}

export function getNodeHostMemory(node: NodeCapacitySource): HostResourceUsage | null {
  return computeHostUsage(node.hardware?.memory)
}

export function getNodeHostDisk(node: NodeCapacitySource): HostResourceUsage | null {
  return computeHostUsage(node.hardware?.storage)
}

export function getNodeMemoryWarningThreshold(node: NodeCapacitySource, fallback = 85): number {
  const threshold = node.resources?.memoryWarningThreshold
  return typeof threshold === 'number' && threshold > 0 ? threshold : fallback
}

export function getNodeDiskWarningThreshold(node: NodeCapacitySource, fallback = 85): number {
  const threshold = node.resources?.diskWarningThreshold
  return typeof threshold === 'number' && threshold > 0 ? threshold : fallback
}
