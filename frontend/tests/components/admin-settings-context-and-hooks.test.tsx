import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import {
  SettingsProvider,
  useSettingsContext,
} from '@/app/(dashboard)/admin/_components/settings-context'
import {
  useAdminBrandingSettings,
  useDatabaseInfo,
  useMailSettings,
  useNodeSettings,
  useSecuritySettings,
  useServerDefaultSettings,
  useSystemHealth,
} from '@/app/(dashboard)/admin/_components/hooks'
import {
  DEFAULT_BRANDING,
  DEFAULT_MAIL,
  DEFAULT_NODE_AUTH,
  DEFAULT_SECURITY,
  DEFAULT_SERVER_DEFAULTS,
  normalizeServerDefaultSettings,
} from '@/app/(dashboard)/admin/_components/types'
import { getTestMocks } from '../vitest.mocks'

function makeQueryWrapper() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 }, mutations: { retry: false } },
  })
  return function Wrapper({ children }: { children: ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>
        <SettingsProvider>{children}</SettingsProvider>
      </QueryClientProvider>
    )
  }
}

describe('Admin SettingsProvider & useSettingsContext', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.endsWith('/branding')) return { data: { data: DEFAULT_BRANDING } }
      if (url.endsWith('/mail')) return { data: { data: DEFAULT_MAIL } }
      if (url.endsWith('/security')) return { data: { data: DEFAULT_SECURITY } }
      if (url.endsWith('/servers')) return { data: { data: DEFAULT_SERVER_DEFAULTS } }
      if (url.endsWith('/nodes')) return { data: { data: DEFAULT_NODE_AUTH } }
      return { data: { success: true, data: {} } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.post.mockResolvedValue({ data: { success: true } })
  })

  it('throws outside SettingsProvider', () => {
    expect(() => renderHook(() => useSettingsContext())).toThrow(
      'useSettingsContext must be used within a SettingsProvider',
    )
  })

  it('tracks dirty categories, blocks navigation, saves partial/full updates, discards, and refreshes', async () => {
    const { result } = renderHook(() => useSettingsContext(), { wrapper: makeQueryWrapper() })

    expect(result.current.isDirty).toBe(false)
    expect(result.current.tryNavigate('/servers')).toBe(true)

    // Update branding and serverDefaults -> marks dirty and blocks navigation
    act(() => {
      result.current.updateSettings('branding', { siteName: 'Orbit' })
      result.current.updateSettings('serverDefaults', { defaultMemory: 4096 })
    })
    expect(result.current.isDirty).toBe(true)
    expect(result.current.dirtyCategories.has('branding')).toBe(true)
    expect(result.current.dirtyCategories.has('serverDefaults')).toBe(true)

    let allowed = true
    act(() => {
      allowed = result.current.tryNavigate('/nodes')
    })
    expect(allowed).toBe(false)
    expect(result.current.showUnsavedWarning).toBe(true)

    act(() => {
      result.current.cancelNavigation()
    })
    expect(result.current.showUnsavedWarning).toBe(false)

    // Partial failure when saving
    apiMocks.put
      .mockResolvedValueOnce({ data: { success: true } })
      .mockRejectedValueOnce(new Error('save err'))

    await act(async () => {
      await result.current.saveAllSettings()
    })
    expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Some settings failed'))
    expect(result.current.dirtyCategories.size).toBe(1)

    // Save remaining cleanly
    await act(async () => {
      await result.current.saveAllSettings()
    })
    expect(toastMocks.success).toHaveBeenCalledWith('All settings saved successfully')
    expect(result.current.isDirty).toBe(false)

    // Discard restores original values; confirmNavigation pushes router
    act(() => {
      result.current.updateSettings('mail', { port: 465 })
    })
    expect(result.current.settings.mail.port).toBe(465)
    act(() => {
      result.current.discardChanges()
    })
    expect(result.current.settings.mail.port).toBe(DEFAULT_MAIL.port)

    act(() => {
      result.current.updateSettings('nodes', { maxAuthFailures: 10 })
    })
    act(() => {
      result.current.tryNavigate('/groups')
    })
    act(() => {
      result.current.confirmNavigation()
    })
    expect(navigationMocks.push).toHaveBeenCalledWith('/groups')

    // refreshSettings loads all 5 categories
    await act(async () => {
      await result.current.refreshSettings()
    })
    expect(apiMocks.get).toHaveBeenCalledWith('/api/settings/category/branding')
    expect(apiMocks.get).toHaveBeenCalledWith('/api/settings/category/nodes')

    // setOriginalSettings updates baseline and clears dirty flag
    act(() => {
      result.current.setOriginalSettings('security', { ...DEFAULT_SECURITY, maxLoginAttempts: 10 })
    })
    expect(result.current.originalSettings.security.maxLoginAttempts).toBe(10)
  })

  it('exercises admin category hooks and normalizeServerDefaultSettings', async () => {
    const normalized = normalizeServerDefaultSettings({ defaultMemory: 2048 })
    expect(normalized.defaultMemory).toBe(2048)

    const wrapper = makeQueryWrapper()

    const { result: brandingHook } = renderHook(() => useAdminBrandingSettings(true), { wrapper })
    const { result: mailHook } = renderHook(() => useMailSettings(true), { wrapper })
    const { result: secHook } = renderHook(() => useSecuritySettings(true), { wrapper })
    const { result: srvHook } = renderHook(() => useServerDefaultSettings(true), { wrapper })
    const { result: nodeHook } = renderHook(() => useNodeSettings(true), { wrapper })
    const { result: dbHook } = renderHook(() => useDatabaseInfo(true), { wrapper })
    const { result: healthHook } = renderHook(() => useSystemHealth(true), { wrapper })

    await waitFor(() => {
      expect(brandingHook.current.isSuccess).toBe(true)
      expect(dbHook.current.isSuccess).toBe(true)
      expect(healthHook.current.isSuccess).toBe(true)
    })

    await act(async () => {
      await brandingHook.current.mutation.mutateAsync(DEFAULT_BRANDING)
      await mailHook.current.mutation.mutateAsync(DEFAULT_MAIL)
      await mailHook.current.testMutation.mutateAsync('admin@example.com')
      await secHook.current.mutation.mutateAsync(DEFAULT_SECURITY)
      await srvHook.current.mutation.mutateAsync(DEFAULT_SERVER_DEFAULTS)
      await nodeHook.current.mutation.mutateAsync(DEFAULT_NODE_AUTH)
    })

    expect(toastMocks.success).toHaveBeenCalledWith('Branding settings saved')
    expect(toastMocks.success).toHaveBeenCalledWith('Mail settings saved')
    expect(toastMocks.success).toHaveBeenCalledWith('Test email sent successfully')
    expect(toastMocks.success).toHaveBeenCalledWith('Security settings saved')
    expect(toastMocks.success).toHaveBeenCalledWith('Server settings saved')
    expect(toastMocks.success).toHaveBeenCalledWith('Node authentication settings saved')
  })
})
