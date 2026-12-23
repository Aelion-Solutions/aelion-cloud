'use client'

import type { BrandingSettings } from '@/types/admin-settings'

/**
 * Branding Store
 * 
 * This store provides convenient access to branding settings.
 * It derives from the runtime-settings store to avoid duplication.
 * 
 * For most use cases, you can import directly from runtime-settings:
 * import { useBrandingSettings } from '@/stores/runtime-settings'
 */

import { useRuntimeSettingsStore, useBrandingSettings as useBrandingFromRuntime } from './runtime-settings'

// Re-export the branding type for convenience
export type { BrandingSettings }

// Re-export the hook with the old name for backward compatibility
export const useBranding = useBrandingFromRuntime

// Legacy store interface for components that expect the old shape
export const useBrandingStore = () => {
  const store = useRuntimeSettingsStore()
  
  return {
    branding: store.settings.branding,
    isLoaded: store.isReady,
    isLoading: store.isLoading,
    error: store.error,
    backendOnline: store.backendOnline,
    lastFetchedAt: store.lastFetchedAt,
    fetchBranding: store.fetchSettings,
    refetch: store.refetch,
    clearCache: store.clearCache,
  }
}

// Default export for convenience
export default useBrandingStore
