import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"
import { config } from '@/config'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

/**
 * Base URL for the API server
 * Uses the centralized config system
 */
export const API_BASE_URL = config.api.baseUrl

/**
 * Constructs a full URL for assets served by the API
 * @param path - The path to the asset (e.g., '/uploads/avatars/abc.png')
 * @returns Full URL to the asset
 */
export function getAssetUrl(path: string | null | undefined): string | undefined {
  if (!path) return undefined
  if (path.startsWith('http://') || path.startsWith('https://')) return path
  return `${API_BASE_URL}${path}`
}
