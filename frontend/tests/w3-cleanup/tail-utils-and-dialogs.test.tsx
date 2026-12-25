import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { config } from '@/config'
import { buildApiUrl } from '@/lib/api-url'
import {
  applyDebugSourceHeader,
  DEBUG_SOURCE_HEADER,
  deriveDebugSourceFromPath,
  getDebugSourceValue,
} from '@/lib/debug-request-source'
import {
  buildRegistrationSnippet,
  getRegistrationBackendUrl,
} from '@/lib/registration-snippet'
import { useAuthStore } from '@/stores/auth'
import { useRecentServersStore } from '@/stores/recent-servers'
import { migrateUILayoutState } from '@/stores/ui-layout'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { makeNode, makeServer, testAdmin } from '../utils/fixtures'
import { createFastQueryClient, ensureRadixDomMocks } from '../w2-admin/helpers'
import '../utils/rpc-subscription-mock'
import {
  useAdminBrandingSettings,
  useMailSettings,
  useSecuritySettings,
  useServerDefaultSettings,
  useNodeSettings,
} from '@/app/(dashboard)/admin/_components/hooks'
import ServersPage from '@/app/(dashboard)/servers/page'

describe('Pure utility tail coverage (registration-snippet, api-url, debug-request-source, stores)', () => {
  const origBaseUrl = config.api.baseUrl
  const origNodeEnv = process.env.NODE_ENV

  afterEach(() => {
    ;(config.api as { baseUrl: string }).baseUrl = origBaseUrl
    vi.stubEnv('NODE_ENV', origNodeEnv || 'test')
    vi.restoreAllMocks()
  })

  it('covers registration-snippet URL resolution and all snippet formats', () => {
    ;(config.api as { baseUrl: string }).baseUrl = 'https://panel.example.com/'
    expect(getRegistrationBackendUrl()).toBe('https://panel.example.com')
    expect(buildRegistrationSnippet('token', 'tok-1')).toBe('tok-1')
    expect(buildRegistrationSnippet('daemonctl', 'tok-1')).toContain(
      'daemonctl register --token "tok-1" --panel-url "https://panel.example.com"',
    )
    expect(buildRegistrationSnippet('aelion-daemon', 'tok-1', 'https://custom.example.com')).toContain(
      'aelion-daemon register --token "tok-1" --panel-url "https://custom.example.com"',
    )

    // Empty configured baseUrl on localhost:3000 maps to :8080
    ;(config.api as { baseUrl: string }).baseUrl = ''
    const origLocation = window.location
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...origLocation, protocol: 'http:', hostname: 'localhost', port: '3000', origin: 'http://localhost:3000' },
    })
    expect(getRegistrationBackendUrl()).toBe('http://localhost:8080')

    // Non-3000 host falls back to window.location.origin
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...origLocation, protocol: 'https:', hostname: 'panel.example.com', port: '', origin: 'https://panel.example.com' },
    })
    expect(getRegistrationBackendUrl()).toBe('https://panel.example.com')
    Object.defineProperty(window, 'location', { configurable: true, value: origLocation })
  })

  it('covers buildApiUrl trailing slash trimming, cross-origin, and invalid baseUrl catch', () => {
    ;(config.api as { baseUrl: string }).baseUrl = 'https://api.example.com///'
    expect(buildApiUrl('/api/health')).toBe('https://api.example.com/api/health')

    ;(config.api as { baseUrl: string }).baseUrl = 'http://[invalid'
    expect(buildApiUrl('/api/health')).toBe('/api/health')
  })

  it('covers debug-request-source production, empty, and existing header branches', () => {
    expect(deriveDebugSourceFromPath('/')).toBe('home-page')
    expect(deriveDebugSourceFromPath('///')).toBe('home-page')

    const headers = new Headers({ [DEBUG_SOURCE_HEADER]: 'already-set' })
    applyDebugSourceHeader(headers, 'override')
    expect(headers.get(DEBUG_SOURCE_HEADER)).toBe('already-set')

    const record: Record<string, string> = { [DEBUG_SOURCE_HEADER]: 'existing' }
    applyDebugSourceHeader(record, 'override')
    expect(record[DEBUG_SOURCE_HEADER]).toBe('existing')

    vi.stubEnv('NODE_ENV', 'production')
    expect(getDebugSourceValue('test')).toBeUndefined()
  })

  it('covers recent-servers store and migrateUILayoutState edge branches', () => {
    expect(migrateUILayoutState(null)).toEqual({ compact: false })
    expect(migrateUILayoutState({ compact: true })).toEqual({ compact: true })
    expect(migrateUILayoutState({ layout: 'compact' })).toEqual({ compact: true })

    useRecentServersStore.setState({ byUserId: {} })
    // Empty userId/serverId guards
    useRecentServersStore.getState().touch('', { id: 's1', name: 'Lobby' })
    useRecentServersStore.getState().remove('', 's1')
    useRecentServersStore.getState().remove('u-missing', 's1')

    useRecentServersStore.getState().touch('u1', { id: 's1', name: 'Lobby' })
    expect(useRecentServersStore.getState().byUserId.u1).toHaveLength(1)
    useRecentServersStore.getState().remove('u1', 's1')
    expect(useRecentServersStore.getState().byUserId.u1).toHaveLength(0)
  })

  it('covers AuthStore validateSession 401->refresh retry and unauthenticated guard', async () => {
    useAuthStore.setState({
      user: null,
      accessToken: null,
      isAuthenticated: false,
      isHydrated: true,
    })
    expect(await useAuthStore.getState().validateSession()).toBe(false)

    // 401 -> refresh succeeds -> retry /api/auth/me succeeds
    const refreshSpy = vi.fn().mockImplementation(async () => {
      useAuthStore.setState({ accessToken: 'fresh-tok' })
      return true
    })
    useAuthStore.setState({
      user: testAdmin,
      accessToken: 'expired-tok',
      isAuthenticated: true,
      refreshAccessToken: refreshSpy,
      accessTokenExpiresAt: Date.now() + 10 * 60 * 1000,
    })

    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(new Response(null, { status: 401 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ data: testAdmin }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      )

    const valid = await useAuthStore.getState().validateSession()
    expect(valid).toBe(true)
    expect(refreshSpy).toHaveBeenCalledTimes(1)
    useAuthStore.getState().stopTokenRefreshTimer()
  })
})

describe('Admin settings hooks error paths & ServersPage list view tail branches', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    useUIPreferencesStore.setState({ serversViewMode: 'list' })
  })

  it('triggers onError toasts for all 5 admin settings hooks', async () => {
    apiMocks.get.mockResolvedValue({ data: { data: {} } })
    apiMocks.put.mockRejectedValue(new Error('save failed'))
    apiMocks.post.mockRejectedValue(new Error('test email failed'))

    let hooks: {
      branding: ReturnType<typeof useAdminBrandingSettings>
      mail: ReturnType<typeof useMailSettings>
      security: ReturnType<typeof useSecuritySettings>
      defaults: ReturnType<typeof useServerDefaultSettings>
      nodes: ReturnType<typeof useNodeSettings>
    } | null = null

    function Probe() {
      hooks = {
        branding: useAdminBrandingSettings(true),
        mail: useMailSettings(true),
        security: useSecuritySettings(true),
        defaults: useServerDefaultSettings(true),
        nodes: useNodeSettings(true),
      }
      return <div data-testid="hooks-ready">ready</div>
    }

    renderWithProviders(<Probe />, { queryClient: createFastQueryClient() })
    expect(screen.getByTestId('hooks-ready')).toBeInTheDocument()

    await act(async () => {
      await Promise.allSettled([
        hooks!.branding.mutation.mutateAsync({} as never),
        hooks!.mail.mutation.mutateAsync({} as never),
        hooks!.mail.testMutation.mutateAsync('admin@example.com'),
        hooks!.security.mutation.mutateAsync({} as never),
        hooks!.defaults.mutation.mutateAsync({} as never),
        hooks!.nodes.mutation.mutateAsync({} as never),
      ])
    })

    expect(toastMocks.error).toHaveBeenCalledWith('Failed to save branding settings')
    expect(toastMocks.error).toHaveBeenCalledWith('Failed to save mail settings')
    expect(toastMocks.error).toHaveBeenCalledWith('Failed to send test email')
    expect(toastMocks.error).toHaveBeenCalledWith('Failed to save security settings')
    expect(toastMocks.error).toHaveBeenCalledWith('Failed to save server settings')
    expect(toastMocks.error).toHaveBeenCalledWith('Failed to save node settings')
  })

  it('exercises ServersPage list view selection, row actions, edit/delete dialogs, and create dialog', async () => {
    const srv = makeServer({
      id: 'srv-list-1',
      name: 'List-Lobby',
      status: 'stopped',
      liveStatus: 'stopped',
      nodeId: 'node-1',
    })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers') return { data: { data: [srv] } }
      if (url === '/api/nodes') return { data: { data: [makeNode()] } }
      if (url === '/api/groups') return { data: { data: [] } }
      if (url === '/api/templates') return { data: { data: [] } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockRejectedValueOnce(new Error('start failed'))

    renderWithProviders(<ServersPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('List-Lobby')).toBeInTheDocument()

    // Select row checkbox and deselect
    const checkboxes = screen.getAllByRole('checkbox')
    fireEvent.click(checkboxes[checkboxes.length - 1])
    fireEvent.click(checkboxes[checkboxes.length - 1])

    // Open Create Server dialog via header button
    fireEvent.click(screen.getByRole('button', { name: /Create Server/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    // Open row dropdown -> Edit -> close, Delete -> close
    const menuBtns = screen
      .getAllByRole('button')
      .filter((b) => b.getAttribute('aria-haspopup') === 'menu')
    expect(menuBtns.length).toBeGreaterThan(0)

    fireEvent.pointerDown(menuBtns[menuBtns.length - 1], { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Edit$/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(menuBtns[menuBtns.length - 1], { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Delete$/i }))
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })
})
