import { beforeEach, describe, expect, it, vi } from 'vitest'
import { renderHook } from '@testing-library/react'
import {
  useBackendOnline,
  useBrandingSettings,
  useFeatureEnabled,
  useFeatureFlags,
  useRuntimeSettings,
  useRuntimeSettingsStore,
  useSettingsReady,
  useUISettings,
} from '@/stores/runtime-settings'
import { getTestMocks } from '../vitest.mocks'

describe('runtime-settings store', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    useRuntimeSettingsStore.getState().clearCache()
    useRuntimeSettingsStore.setState({
      isLoading: false,
      error: null,
      backendOnline: true,
    })
  })

  it('fetches public settings, merges defaults, caches to localStorage, and exposes selector hooks', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          branding: { siteName: 'Orbit Cloud' },
          ui: { compactMode: true },
          features: { maintenanceMode: true, announcementBanner: 'Upgrading' },
          security: { twoFactorEnabled: true },
        },
      },
    })

    await useRuntimeSettingsStore.getState().initialize()

    const state = useRuntimeSettingsStore.getState()
    expect(state.isReady).toBe(true)
    expect(state.backendOnline).toBe(true)
    expect(state.settings.branding.siteName).toBe('Orbit Cloud')
    expect(state.settings.ui.compactMode).toBe(true)
    expect(state.settings.features.maintenanceMode).toBe(true)
    expect(localStorage.getItem('aelion-runtime-settings')).toContain('Orbit Cloud')

    expect(renderHook(() => useRuntimeSettings()).result.current.branding.siteName).toBe('Orbit Cloud')
    expect(renderHook(() => useBrandingSettings()).result.current.siteName).toBe('Orbit Cloud')
    expect(renderHook(() => useUISettings()).result.current.compactMode).toBe(true)
    expect(renderHook(() => useFeatureFlags()).result.current.announcementBanner).toBe('Upgrading')
    expect(renderHook(() => useFeatureEnabled('maintenanceMode')).result.current).toBe(true)
    expect(renderHook(() => useFeatureEnabled('announcementBanner')).result.current).toBe(false)
    expect(renderHook(() => useBackendOnline()).result.current).toBe(true)
    expect(renderHook(() => useSettingsReady()).result.current).toBe(true)
  })

  it('triggers background refresh when cache is fresh and guards concurrent fetchSettings', async () => {
    let resolveReq!: (v: unknown) => void
    apiMocks.get.mockReturnValue(
      new Promise((resolve) => {
        resolveReq = resolve
      }),
    )

    useRuntimeSettingsStore.setState({
      isReady: true,
      lastFetchedAt: Date.now(),
    })

    // Fresh cache returns immediately after firing background fetch
    await useRuntimeSettingsStore.getState().initialize()
    expect(useRuntimeSettingsStore.getState().isLoading).toBe(true)

    // Second concurrent call is ignored while isLoading is true
    await useRuntimeSettingsStore.getState().fetchSettings()
    expect(apiMocks.get).toHaveBeenCalledTimes(1)

    resolveReq({ data: { success: true, data: { branding: { siteName: 'Fresh' } } } })
    await vi.waitFor(() => {
      expect(useRuntimeSettingsStore.getState().isLoading).toBe(false)
    })
    expect(useRuntimeSettingsStore.getState().settings.branding.siteName).toBe('Fresh')
  })

  it('falls back to cached settings or defaults when API returns failure or throws', async () => {
    localStorage.setItem(
      'aelion-runtime-settings',
      JSON.stringify({
        version: 2,
        cachedAt: Date.now(),
        settings: { branding: { siteName: 'Cached Cloud' } },
      }),
    )

    apiMocks.get.mockResolvedValueOnce({
      data: { success: false, error: { message: 'Service down' } },
    })

    await useRuntimeSettingsStore.getState().refetch()
    expect(useRuntimeSettingsStore.getState().backendOnline).toBe(false)
    expect(useRuntimeSettingsStore.getState().error).toBe('Service down')
    expect(useRuntimeSettingsStore.getState().settings.branding.siteName).toBe('Cached Cloud')

    // Invalid version in cache is evicted and defaults restored
    localStorage.setItem('aelion-runtime-settings', JSON.stringify({ version: 1, settings: {} }))
    apiMocks.get.mockRejectedValueOnce('string error')
    await useRuntimeSettingsStore.getState().fetchSettings()
    expect(useRuntimeSettingsStore.getState().error).toBe('Unknown error')
    expect(localStorage.getItem('aelion-runtime-settings')).toBeNull()

    // Corrupt JSON in cache is also evicted cleanly
    localStorage.setItem('aelion-runtime-settings', '{corrupt')
    apiMocks.get.mockRejectedValueOnce(new Error('network'))
    await useRuntimeSettingsStore.getState().fetchSettings()
    expect(useRuntimeSettingsStore.getState().error).toBe('network')
    expect(localStorage.getItem('aelion-runtime-settings')).toBeNull()
  })
})
