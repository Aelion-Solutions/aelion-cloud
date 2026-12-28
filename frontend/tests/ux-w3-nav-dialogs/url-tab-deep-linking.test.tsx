import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, renderHook, screen, waitFor } from '@testing-library/react'
import { useSessionTab } from '@/hooks/use-session-tab'
import SystemConfigurationPage from '@/app/(dashboard)/admin/page'
import AccountSettingsPage from '@/app/(dashboard)/account/page'
import ServerDetailPage from '@/app/(dashboard)/servers/[id]/page'
import NodeDetailPage from '@/app/(dashboard)/nodes/[id]/page'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { ensureRadixDomMocks, createFastQueryClient, makeDatabaseInfoData, makeSystemHealthData } from '../w2-admin/helpers'
import { makeDetailServer } from '../w2-servers/helpers'
import {
  DEFAULT_BRANDING,
  DEFAULT_MAIL,
  DEFAULT_SECURITY,
  DEFAULT_SERVER_DEFAULTS,
} from '@/app/(dashboard)/admin/_components/types'

const navState = vi.hoisted(() => ({
  pathname: '/admin',
  params: { id: 'srv-1' } as Record<string, string>,
  push: vi.fn(),
  replace: vi.fn(),
  searchParams: new URLSearchParams(),
}))

vi.mock('next/navigation', () => ({
  useRouter: () => ({
    push: navState.push,
    replace: navState.replace,
    back: vi.fn(),
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  }),
  useSearchParams: () => navState.searchParams,
  usePathname: () => navState.pathname,
  useParams: () => navState.params,
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    usePanelSubscription: vi.fn(),
    useConsoleStream: () => ({ status: 'connected' as const, reconnect: vi.fn() }),
  }
})

vi.mock('@/app/(dashboard)/servers/[id]/_components/metrics-tab', () => ({
  MetricsTab: () => <div data-testid="server-metrics-panel">Server Metrics Content</div>,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/snapshots-tab', () => ({
  SnapshotsTab: () => <div data-testid="server-snapshots-panel" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/activity-tab', () => ({
  ActivityTab: () => <div data-testid="server-activity-panel" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/access-tab', () => ({
  AccessTab: () => <div data-testid="server-access-panel" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/proxy-tab', () => ({
  ProxyTab: () => <div data-testid="server-proxy-panel" />,
}))
vi.mock('@/components/file-browser/server-files-panel', () => ({
  ServerFilesPanel: () => <div data-testid="server-files-panel" />,
}))

import { getTestMocks } from '../vitest.mocks'

describe('URL ?tab= deep-linking across useSessionTab, /admin, /account, /servers/[id], /nodes/[id]', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    ensureRadixDomMocks()
    navState.pathname = '/admin'
    navState.params = { id: 'srv-1' }
    navState.searchParams = new URLSearchParams()
    window.history.replaceState({}, '', '/')
    seedAuthUser(testAdmin)
  })

  it('prefers valid URL ?tab= over sessionStorage, falls back on invalid ?tab=, and preserves other query params on router.replace', () => {
    sessionStorage.setItem('aelion-server-tab:srv-1', 'files')
    navState.pathname = '/servers/srv-1'
    navState.searchParams = new URLSearchParams('tab=metrics&filter=errors')

    const { result, rerender } = renderHook(
      ({ id }) =>
        useSessionTab('aelion-server-tab', id, 'console', {
          allowedTabs: ['console', 'files', 'metrics'],
        }),
      { initialProps: { id: 'srv-1' } },
    )

    expect(result.current[0]).toBe('metrics')

    // Switching tab updates sessionStorage and syncs URL while preserving filter=errors
    act(() => {
      result.current[1]('files')
    })
    expect(result.current[0]).toBe('files')
    expect(sessionStorage.getItem('aelion-server-tab:srv-1')).toBe('files')
    expect(navState.replace).toHaveBeenCalledWith('/servers/srv-1?tab=files&filter=errors', {
      scroll: false,
    })

    // Invalid ?tab=bogus falls back to valid sessionStorage value
    navState.searchParams = new URLSearchParams('tab=bogus')
    rerender({ id: 'srv-1' })
    expect(result.current[0]).toBe('files')

    // Invalid ?tab=bogus with invalid sessionStorage falls back to defaultTab
    sessionStorage.setItem('aelion-server-tab:srv-2', 'nope')
    rerender({ id: 'srv-2' })
    expect(result.current[0]).toBe('console')
  })

  it('deep-links /admin?tab=plugins, rejects invalid ?tab=bogus, and updates URL on tab click', async () => {
    navState.pathname = '/admin'
    navState.searchParams = new URLSearchParams('tab=plugins')
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/plugins/aelion') return { data: { data: { packages: [], aero: null } } }
      if (url === '/api/plugins/custom') return { data: { data: { sources: [] } } }
      if (url === '/api/settings/category/aero') return { data: { data: {} } }
      if (url === '/api/health/detailed') return { data: { data: makeSystemHealthData() } }
      if (url === '/api/settings/database/info') return { data: { data: makeDatabaseInfoData() } }
      if (url.endsWith('/branding')) return { data: { data: DEFAULT_BRANDING } }
      if (url.endsWith('/mail')) return { data: { data: DEFAULT_MAIL } }
      if (url.endsWith('/security')) return { data: { data: DEFAULT_SECURITY } }
      if (url.endsWith('/servers')) return { data: { data: DEFAULT_SERVER_DEFAULTS } }
      return { data: { data: [] } }
    })

    const { unmount } = renderWithProviders(<SystemConfigurationPage />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('Aelion Plugins')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Branding' }))
    expect(navState.replace).toHaveBeenCalledWith('/admin?tab=branding', { scroll: false })
    unmount()

    // Invalid ?tab=bogus falls back safely to Overview when no sessionStorage value exists
    sessionStorage.clear()
    navState.searchParams = new URLSearchParams('tab=bogus')
    renderWithProviders(<SystemConfigurationPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('System healthy')).toBeInTheDocument()
  })

  it('deep-links /account?tab=api-keys and preserves setup2fa query param on tab switch', async () => {
    seedAuthUser({
      ...testUser,
      twoFactorEnabled: true,
      permissions: [...(testUser.permissions ?? []), 'api_keys.read', 'api_keys.create'],
    })
    navState.pathname = '/account'
    navState.searchParams = new URLSearchParams('tab=api-keys&setup2fa=true')
    apiMocks.get.mockResolvedValue({ data: { data: [] } })

    renderWithProviders(<AccountSettingsPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByRole('button', { name: /Create API Key/i })).toBeInTheDocument()

    const securityTab = screen.getByRole('tab', { name: /Security/i })
    fireEvent.mouseDown(securityTab)
    fireEvent.click(securityTab)

    await waitFor(() => {
      expect(navState.replace).toHaveBeenCalledWith('/account?tab=security&setup2fa=true', {
        scroll: false,
      })
    })
  })

  it('deep-links /servers/[id]?tab=metrics and /nodes/[id]?tab=hardware cleanly', async () => {
    navState.pathname = '/servers/srv-1'
    navState.params = { id: 'srv-1' }
    navState.searchParams = new URLSearchParams('tab=metrics')
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers/srv-1') {
        return { data: { data: makeDetailServer({ id: 'srv-1', status: 'running' }) } }
      }
      return { data: { data: [] } }
    })

    const serverView = renderWithProviders(<ServerDetailPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByTestId('server-metrics-panel')).toBeInTheDocument()
    serverView.unmount()

    navState.pathname = '/nodes/node-1'
    navState.params = { id: 'node-1' }
    navState.searchParams = new URLSearchParams('tab=hardware')
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') {
        return {
          data: {
            data: {
              id: 'node-1',
              name: 'Edge-01',
              hostname: 'edge-01.example.com',
              isConnected: true,
              isRegistered: true,
              isLocked: false,
              tags: [],
              createdAt: '2026-01-01T00:00:00.000Z',
              resources: { cpu: 8, memory: 16384, disk: 102400 },
              allocatedResources: { cpu: 2, memory: 4096, disk: 10240 },
              hardware: {
                cpu: { model: 'AMD EPYC', cores: 8, threads: 16, speed: 3200, architecture: 'amd64' },
                memory: { total: 16384, available: 8192 },
                storage: { total: 102400, available: 51200 },
                system: { os: 'Linux', hostname: 'edge-01', uptime: 3600 },
              },
            },
          },
        }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<NodeDetailPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('AMD EPYC')).toBeInTheDocument()
  })
})
