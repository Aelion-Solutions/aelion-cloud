/**
 * Common utility functions shared across frontend, backend, and daemon
 */

import type { Timestamp } from '@bufbuild/protobuf/wkt'
import { timestampDate } from '@bufbuild/protobuf/wkt'

/**
 * Format bytes to human readable size
 */
export function formatBytes(bytes: number | bigint): string {
  const value = typeof bytes === 'bigint' ? Number(bytes) : bytes
  if (value === 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(value) / Math.log(k))
  return Number.parseFloat((value / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
}

/**
 * Format megabytes to human readable size (MB or GB)
 * @param mb - Size in megabytes
 * @param short - Use short format (e.g., "4G" instead of "4.0 GB")
 */
export function formatMemory(mb: number, short = false): string {
  if (mb < 1024) return short ? `${mb}M` : `${mb} MB`
  const gb = mb / 1024
  return short ? `${gb.toFixed(gb < 10 ? 1 : 0)}G` : `${gb.toFixed(1)} GB`
}

/**
 * Format megabytes to disk size (MB, GB, or TB)
 */
export function formatDisk(mb: number): string {
  if (mb >= 1024 * 1024) {
    const tb = mb / (1024 * 1024)
    return `${tb.toFixed(1)} TB`
  }
  if (mb >= 1024) {
    const gb = mb / 1024
    return gb % 1 === 0 ? `${gb} GB` : `${gb.toFixed(1)} GB`
  }
  return `${mb} MB`
}

/**
 * Format seconds to human readable duration (e.g., "5m", "2h 30m", "3d 5h")
 */
export function formatDuration(seconds: number): string {
  if (seconds < 60) return `${seconds}s`
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`
  if (seconds < 86400) {
    const h = Math.floor(seconds / 3600)
    const m = Math.floor((seconds % 3600) / 60)
    return m > 0 ? `${h}h ${m}m` : `${h}h`
  }
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  return h > 0 ? `${d}d ${h}h` : `${d}d`
}

/**
 * Format uptime in seconds to human readable (e.g., "3d 5h 30m")
 */
export function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  
  if (days > 0) return `${days}d ${hours}h ${minutes}m`
  if (hours > 0) return `${hours}h ${minutes}m`
  return `${minutes}m`
}

/**
 * Format a date string to relative time (e.g., "5m ago", "2h ago", "in 3 days")
 * Handles both past and future dates
 */
export function formatRelativeTime(dateStr: string | Date | Timestamp | null | undefined): string {
  if (!dateStr) return ''
  const date =
    dateStr instanceof Date
      ? dateStr
      : typeof dateStr === 'string'
        ? new Date(dateStr)
        : timestampDate(dateStr)
  const now = new Date()
  const diffMs = now.getTime() - date.getTime()
  
  if (diffMs >= 0) {
    const diffMins = Math.floor(diffMs / 60000)
    const diffHours = Math.floor(diffMs / 3600000)
    const diffDays = Math.floor(diffMs / 86400000)
    
    if (diffMins < 1) return 'just now'
    if (diffMins < 60) return `${diffMins}m ago`
    if (diffHours < 24) return `${diffHours}h ago`
    if (diffDays < 7) return `${diffDays}d ago`
    return date.toLocaleDateString()
  } else {
    const futureDiff = Math.abs(diffMs)
    const futureMins = Math.floor(futureDiff / 60000)
    const futureHours = Math.floor(futureDiff / 3600000)
    const futureDays = Math.floor(futureDiff / 86400000)
    
    if (futureMins < 1) return 'in a moment'
    if (futureMins < 60) return `in ${futureMins}m`
    if (futureHours < 24) return `in ${futureHours}h`
    if (futureDays < 7) return `in ${futureDays}d`
    return date.toLocaleDateString()
  }
}

/**
 * Common editable file extensions for config files
 */
export const EDITABLE_EXTENSIONS = [
  '.yml', '.yaml', '.json', '.properties', '.xml', '.toml',
  '.ini', '.conf', '.cfg', '.sh', '.bat', '.cmd', '.txt', '.md'
] as const

/**
 * Check if a file is editable based on its extension
 */
export function isFileEditable(filename: string): boolean {
  const ext = filename.substring(filename.lastIndexOf('.')).toLowerCase()
  return EDITABLE_EXTENSIONS.includes(ext as typeof EDITABLE_EXTENSIONS[number])
}

/**
 * Get file extension category for icon selection
 */
import { FileCategory } from './generated/aelion/cloud/v2/types/file_pb.js';

export function getFileCategory(filename: string): FileCategory {
  const ext = filename.split('.').pop()?.toLowerCase()
  switch (ext) {
    case 'jar':
      return FileCategory.JAR
    case 'yml':
    case 'yaml':
    case 'json':
    case 'properties':
    case 'toml':
    case 'xml':
    case 'conf':
    case 'cfg':
    case 'ini':
      return FileCategory.CONFIG
    case 'zip':
    case 'tar':
    case 'gz':
    case 'rar':
    case '7z':
      return FileCategory.ARCHIVE
    case 'png':
    case 'jpg':
    case 'jpeg':
    case 'gif':
    case 'ico':
    case 'webp':
    case 'svg':
      return FileCategory.IMAGE
    case 'sh':
    case 'bat':
    case 'cmd':
    case 'ps1':
      return FileCategory.SCRIPT
    default:
      return FileCategory.OTHER
  }
}

/**
 * Sanitize a filename by removing invalid characters
 */
export function sanitizeFilename(filename: string): string {
  return filename
    .replace(/[<>:"/\\|?*\x00-\x1f]/g, '')
    .replace(/^\.+/, '')
    .trim()
}

/**
 * Validate a path doesn't escape its root
 */
export function isPathSafe(path: string): boolean {
  const normalized = path.replace(/\\/g, '/').split('/').filter(Boolean)
  let depth = 0
  for (const part of normalized) {
    if (part === '..') depth--
    else if (part !== '.') depth++
    if (depth < 0) return false
  }
  return true
}

/**
 * Join path segments safely
 */
export function joinPath(...segments: string[]): string {
  return segments
    .filter(Boolean)
    .join('/')
    .replace(/\/+/g, '/')
    .replace(/\/$/, '')
}

/**
 * Get the parent directory of a path
 */
export function getParentPath(path: string): string {
  const parts = path.replace(/\\/g, '/').split('/').filter(Boolean)
  parts.pop()
  return parts.join('/')
}

/**
 * Get the filename from a path
 */
export function getFilename(path: string): string {
  return path.replace(/\\/g, '/').split('/').pop() || ''
}

/**
 * Get file extension (with dot)
 */
export function getExtension(filename: string): string {
  const lastDot = filename.lastIndexOf('.')
  return lastDot === -1 ? '' : filename.substring(lastDot).toLowerCase()
}
