'use client'

/**
 * Branding Store
 *
 * This store provides convenient access to branding settings.
 * It derives from the runtime-settings store to avoid duplication.
 *
 * For most use cases, you can import directly from runtime-settings:
 * import { useBrandingSettings } from '@/stores/runtime-settings'
 */

import { useRuntimeSettingsStore } from './runtime-settings'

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
