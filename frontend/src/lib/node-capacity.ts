/** Helpers for node allocation capacity vs host physical memory. */

export interface NodeCapacitySource {
  maxAllocatableRam?: number | null
  reservedRam?: number | null
  resources?: {
    memory?: number
    memoryWarningThreshold?: number
  } | null
  hardware?: {
    memory?: {
      total?: number
      available?: number
    } | null
  } | null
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

export function getNodeHostMemory(node: NodeCapacitySource): {
  total: number
  available: number | null
  used: number | null
  usedPercent: number | null
} | null {
  const total = node.hardware?.memory?.total
  if (typeof total !== 'number' || total <= 0) {
    return null
  }
  const available = node.hardware?.memory?.available
  if (typeof available !== 'number' || !Number.isFinite(available)) {
    return {
      total,
      available: null,
      used: null,
      usedPercent: null,
    }
  }
  const used = Math.max(0, total - available)
  return {
    total,
    available,
    used,
    usedPercent: (used / total) * 100,
  }
}

export function getNodeMemoryWarningThreshold(node: NodeCapacitySource, fallback = 85): number {
  const threshold = node.resources?.memoryWarningThreshold
  return typeof threshold === 'number' && threshold > 0 ? threshold : fallback
}
