'use client'

import { create } from 'zustand'
import { api } from '@/lib/api'
import { 
  PRODUCT_NAME_SHORT, 
  PRODUCT_TAGLINE,
  DEFAULT_COLORS,
  DEFAULT_UI,
  DEFAULT_SECURITY,
} from '@aelion/shared'

/**
 * Runtime Settings Store
 * 
 * Fetches public settings from the backend that can be changed by admins at runtime.
 * These settings are cached in localStorage for offline/instant UI loading.
 * 
 * Uses the /api/settings/public endpoint (no auth required).
 */

export interface PublicRuntimeSettings {
  branding: {
    siteName: string
    siteDescription: string
    logoUrl: string
    faviconUrl: string
    primaryColor: string
    accentColor: string
    successColor: string
    warningColor: string
    dangerColor: string
    customCss: string
  }
  ui: {
    dateFormat: 'relative' | 'absolute' | 'iso'
    timeZone: string
    defaultTheme: 'light' | 'dark' | 'system'
    compactMode: boolean
    showServerPreviews: boolean
    consoleLineLimit: number
    refreshInterval: number
  }
  features: {
    allowRegistration: boolean
    requireEmailVerification: boolean
    maintenanceMode: boolean
    maintenanceMessage: string
    announcementBanner: string
    announcementType: 'info' | 'warning' | 'error'
  }
  security: {
    twoFactorEnabled: boolean
  }
}

interface RuntimeSettingsState {
  settings: PublicRuntimeSettings
  isReady: boolean
  isLoading: boolean
  error: string | null
  backendOnline: boolean
  lastFetchedAt: number | null
  
  // Actions
  initialize: () => Promise<void>
  fetchSettings: () => Promise<void>
  refetch: () => Promise<void>
  clearCache: () => void
}

const STORAGE_KEY = 'aelion-runtime-settings'
const CACHE_VERSION = 2
const CACHE_MAX_AGE = 5 * 60 * 1000 // 5 minutes

interface CachedSettings {
  version: number
  settings: PublicRuntimeSettings
  cachedAt: number
}

const defaultSettings: PublicRuntimeSettings = {
  branding: {
    siteName: PRODUCT_NAME_SHORT,
    siteDescription: PRODUCT_TAGLINE,
    logoUrl: '',
    faviconUrl: '',
    primaryColor: DEFAULT_COLORS.primary,
    accentColor: DEFAULT_COLORS.accent,
    successColor: DEFAULT_COLORS.success,
    warningColor: DEFAULT_COLORS.warning,
    dangerColor: DEFAULT_COLORS.danger,
    customCss: '',
  },
  ui: {
    dateFormat: DEFAULT_UI.dateFormat,
    timeZone: DEFAULT_UI.timeZone,
    defaultTheme: DEFAULT_UI.defaultTheme,
    compactMode: DEFAULT_UI.compactMode,
    showServerPreviews: DEFAULT_UI.showServerPreviews,
    consoleLineLimit: DEFAULT_UI.consoleLineLimit,
    refreshInterval: DEFAULT_UI.refreshInterval,
  },
  features: {
    allowRegistration: DEFAULT_SECURITY.allowRegistration,
    requireEmailVerification: DEFAULT_SECURITY.requireEmailVerification,
    maintenanceMode: false,
    maintenanceMessage: '',
    announcementBanner: '',
    announcementType: 'info',
  },
  security: {
    twoFactorEnabled: DEFAULT_SECURITY.twoFactorEnabled,
  },
}

function loadFromCache(): CachedSettings | null {
  if (typeof window === 'undefined') return null
  
  try {
    const cached = localStorage.getItem(STORAGE_KEY)
    if (!cached) return null
    
    const parsed: CachedSettings = JSON.parse(cached)
    
    // Check version
    if (parsed.version !== CACHE_VERSION) {
      localStorage.removeItem(STORAGE_KEY)
      return null
    }
    
    return parsed
  } catch {
    localStorage.removeItem(STORAGE_KEY)
    return null
  }
}

function mergeWithDefaults(fetched: Partial<PublicRuntimeSettings> | undefined): PublicRuntimeSettings {
  return {
    branding: { ...defaultSettings.branding, ...fetched?.branding },
    ui: { ...defaultSettings.ui, ...fetched?.ui },
    features: { ...defaultSettings.features, ...fetched?.features },
    security: { ...defaultSettings.security, ...fetched?.security },
  }
}

function saveToCache(settings: PublicRuntimeSettings): void {
  if (typeof window === 'undefined') return
  
  try {
    const cache: CachedSettings = {
      version: CACHE_VERSION,
      settings,
      cachedAt: Date.now(),
    }
    localStorage.setItem(STORAGE_KEY, JSON.stringify(cache))
  } catch {
    // Storage full or unavailable
  }
}

export const useRuntimeSettingsStore = create<RuntimeSettingsState>((set, get) => {
  // Always initialize deterministically with defaults so SSR / static-export HTML
  // and initial client hydration match 100%. Cached settings hydrate in initialize().
  return {
    settings: defaultSettings,
    isReady: false,
    isLoading: false,
    error: null,
    backendOnline: true,
    lastFetchedAt: null,
    
    initialize: async () => {
      let state = get()

      if (!state.isReady) {
        const cached = loadFromCache()
        if (cached) {
          set({
            settings: mergeWithDefaults(cached.settings),
            isReady: true,
            lastFetchedAt: cached.cachedAt,
          })
          state = get()
        }
      }
      
      // Already ready and cache is fresh
      if (state.isReady && state.lastFetchedAt) {
        const cacheAge = Date.now() - state.lastFetchedAt
        if (cacheAge < CACHE_MAX_AGE) {
          // Refresh in background anyway
          void state.fetchSettings()
          return
        }
      }
      
      // Need fresh data
      await state.fetchSettings()
    },
    
    fetchSettings: async () => {
      if (get().isLoading) return
      
      set({ isLoading: true, error: null })
      
      try {
        const response = await api.get('/api/settings/public')
        
        if (response.data.success) {
          const fetched = response.data.data as Partial<PublicRuntimeSettings>
          const merged = mergeWithDefaults(fetched)

          saveToCache(merged)
          
          set({
            settings: merged,
            isReady: true,
            isLoading: false,
            backendOnline: true,
            lastFetchedAt: Date.now(),
          })
        } else {
          throw new Error(response.data.error?.message || 'Failed to fetch settings')
        }
      } catch (error) {
        const errorMessage = error instanceof Error ? error.message : 'Unknown error'
        
        // Use cached data if available
        const cached = loadFromCache()
        
        set({
          settings: cached ? mergeWithDefaults(cached.settings) : defaultSettings,
          isReady: true,
          isLoading: false,
          backendOnline: false,
          error: errorMessage,
        })
      }
    },
    
    refetch: async () => {
      // Force refetch by clearing timestamp
      set({ lastFetchedAt: null })
      await get().fetchSettings()
    },
    
    clearCache: () => {
      if (typeof window !== 'undefined') {
        localStorage.removeItem(STORAGE_KEY)
      }
      set({
        settings: defaultSettings,
        isReady: false,
        lastFetchedAt: null,
      })
    },
  }
})

/**
 * Get the full runtime settings
 */
export function useRuntimeSettings(): PublicRuntimeSettings {
  return useRuntimeSettingsStore((state) => state.settings)
}

/**
 * Get branding settings
 */
export function useBrandingSettings(): PublicRuntimeSettings['branding'] {
  return useRuntimeSettingsStore((state) => state.settings.branding)
}

/**
 * Get UI settings
 */
export function useUISettings(): PublicRuntimeSettings['ui'] {
  return useRuntimeSettingsStore((state) => state.settings.ui)
}

/**
 * Get feature flags
 */
export function useFeatureFlags(): PublicRuntimeSettings['features'] {
  return useRuntimeSettingsStore((state) => state.settings.features)
}

/**
 * Check if a specific feature is enabled
 */
export function useFeatureEnabled(feature: keyof PublicRuntimeSettings['features']): boolean {
  return useRuntimeSettingsStore((state) => {
    const value = state.settings.features[feature]
    return typeof value === 'boolean' ? value : false
  })
}

/**
 * Check if backend is online
 */
export function useBackendOnline(): boolean {
  return useRuntimeSettingsStore((state) => state.backendOnline)
}

/**
 * Get settings ready state
 */
export function useSettingsReady(): boolean {
  return useRuntimeSettingsStore((state) => state.isReady)
}
