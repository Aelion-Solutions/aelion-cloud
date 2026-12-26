/**
 * Consistent binary IEC memory and storage formatters (`B`, `KiB`, `MiB`, `GiB`, `TiB`).
 * Eliminates mixed `GiB`/`GB`/`MB` unit drift across fleet tables and capacity ledgers.
 */

const BYTE_UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB'] as const
const KIB = 1024
const MIB = KIB * 1024

export interface FormatMemoryOptions {
  decimals?: number
  forceUnit?: 'MiB' | 'GiB'
}

/**
 * Format a byte count using binary IEC units (`0 B`, `512 KiB`, `256 MiB`, `4.0 GiB`).
 */
export function formatBytes(bytes: number | null | undefined, decimals = 1): string {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) {
    return '—'
  }
  if (bytes === 0) return '0 B'

  let unitIndex = 0
  let value = bytes
  while (value >= KIB && unitIndex < BYTE_UNITS.length - 1) {
    value /= KIB
    unitIndex++
  }

  if (unitIndex === 0) {
    return `${Math.round(value)} B`
  }
  if (unitIndex <= 2 && Math.abs(value - Math.round(value)) < 0.05) {
    return `${Math.round(value)} ${BYTE_UNITS[unitIndex]}`
  }
  return `${value.toFixed(decimals)} ${BYTE_UNITS[unitIndex]}`
}

/**
 * Format memory stored in MiB (standard Aelion server allocation unit)
 * into clean binary `MiB` or `GiB` strings (`512 MiB`, `2.0 GiB`, `1.5 GiB`).
 */
export function formatMemoryMiB(
  mib: number | null | undefined,
  options?: FormatMemoryOptions,
): string {
  if (mib === null || mib === undefined || !Number.isFinite(mib) || mib < 0) {
    return '—'
  }

  const decimals = options?.decimals ?? 1
  if (options?.forceUnit === 'MiB') {
    return `${Math.round(mib)} MiB`
  }
  if (options?.forceUnit === 'GiB' || mib >= KIB) {
    return `${(mib / KIB).toFixed(decimals)} GiB`
  }
  return `${Math.round(mib)} MiB`
}

/**
 * Format a used / total memory pair in MiB using a single shared unit for tabular alignment
 * (e.g. `1.8 / 4.0 GiB` or `512 / 768 MiB`).
 */
export function formatMemoryRatio(
  usedMiB: number | null | undefined,
  totalMiB: number | null | undefined,
  decimals = 1,
): string {
  if (
    usedMiB === null ||
    usedMiB === undefined ||
    totalMiB === null ||
    totalMiB === undefined ||
    !Number.isFinite(usedMiB) ||
    !Number.isFinite(totalMiB) ||
    usedMiB < 0 ||
    totalMiB < 0
  ) {
    return '—'
  }

  const maxMiB = Math.max(usedMiB, totalMiB)
  if (maxMiB >= KIB) {
    return `${(usedMiB / KIB).toFixed(decimals)} / ${(totalMiB / KIB).toFixed(decimals)} GiB`
  }
  return `${Math.round(usedMiB)} / ${Math.round(totalMiB)} MiB`
}

/**
 * Format a used / total byte pair using a single shared binary IEC unit (`36.0 / 84.0 GiB`).
 */
export function formatBytesRatio(
  usedBytes: number | null | undefined,
  totalBytes: number | null | undefined,
  decimals = 1,
): string {
  if (
    usedBytes === null ||
    usedBytes === undefined ||
    totalBytes === null ||
    totalBytes === undefined ||
    !Number.isFinite(usedBytes) ||
    !Number.isFinite(totalBytes) ||
    usedBytes < 0 ||
    totalBytes < 0
  ) {
    return '—'
  }

  const maxBytes = Math.max(usedBytes, totalBytes)
  if (maxBytes === 0) return '0 / 0 B'

  let unitIndex = 0
  let scale = 1
  while (maxBytes / scale >= KIB && unitIndex < BYTE_UNITS.length - 1) {
    scale *= KIB
    unitIndex++
  }

  if (unitIndex === 0) {
    return `${Math.round(usedBytes)} / ${Math.round(totalBytes)} B`
  }
  if (unitIndex === 2 && scale === MIB && maxBytes < KIB * MIB) {
    return `${Math.round(usedBytes / scale)} / ${Math.round(totalBytes / scale)} MiB`
  }
  return `${(usedBytes / scale).toFixed(decimals)} / ${(totalBytes / scale).toFixed(decimals)} ${BYTE_UNITS[unitIndex]}`
}

/**
 * Format a percentage for tabular telemetry displays (`42.9%`).
 */
export function formatPercent(
  value: number | null | undefined,
  total?: number | null,
  decimals = 1,
): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return '—'
  }
  let pct = value
  if (total !== undefined && total !== null) {
    if (!Number.isFinite(total) || total <= 0) return '0.0%'
    pct = (value / total) * 100
  }
  const clamped = Math.max(0, Math.min(100, pct))
  return `${clamped.toFixed(decimals)}%`
}
