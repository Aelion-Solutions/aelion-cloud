import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react'
import axios, { AxiosError, AxiosHeaders, type InternalAxiosRequestConfig } from 'axios'
import {
  ConsoleEventSchema,
  ConsoleLineSchema,
  ConsoleLineType,
  LogEntrySchema,
  LogLevel,
  LogSource,
  ServerStatus,
} from '@aelion/shared'
import { create } from '@bufbuild/protobuf'
import { renderWithProviders } from '../utils/render'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'
import { makeAxiosHttpError, makeDetailServer } from '../w2-servers/helpers'
import { hasAnyAdminPermission } from '@/components/layout/navigation-config'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import DocsLayout from '@/app/docs/layout'
import AccountSettingsPage from '@/app/(dashboard)/account/page'
import SystemConfigurationPage from '@/app/(dashboard)/admin/page'
import { UIErrorBoundary } from '@/components/ui-error-boundary'
import { getFileBrowserErrorMessage } from '@/components/file-browser/errors'
import { panelClient, useConsoleStream, useLogsSubscription, disconnectRpc } from '@/lib/rpc'
import { useAuthStore } from '@/stores/auth'

const routeState = vi.hoisted(() => ({
  pathname: '/docs',
  params: { id: 'srv-1' } as Record<string, string>,
  push: vi.fn(),
  replace: vi.fn(),
  searchParams: new URLSearchParams(),
}))

vi.mock('next/navigation', () => ({
  useRouter: () => ({
    push: routeState.push,
    replace: routeState.replace,
    back: vi.fn(),
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  }),
  useSearchParams: () => routeState.searchParams,
  usePathname: () => routeState.pathname,
  useParams: () => routeState.params,
}))

vi.mock('@/components/two-factor-setup-dialog', () => ({
  TwoFactorSetupDialog: ({ open }: { open: boolean }) =>
    open ? <div data-testid="single-2fa-dialog">2FA Setup Modal</div> : null,
}))

vi.mock('@/app/(dashboard)/servers/[id]/_components/snapshots-tab', () => ({
  SnapshotsTab: () => <div data-testid="snapshots-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/metrics-tab', () => ({
  MetricsTab: () => <div data-testid="metrics-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/activity-tab', () => ({
  ActivityTab: () => <div data-testid="activity-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/access-tab', () => ({
  AccessTab: () => <div data-testid="access-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/proxy-tab', () => ({
  ProxyTab: () => <div data-testid="proxy-tab" />,
}))
vi.mock('@/components/file-browser/server-files-panel', () => ({
  ServerFilesPanel: () => <div data-testid="files-panel" />,
}))

import { ConsoleTab } from '@/app/(dashboard)/servers/[id]/_components/console-tab'
import { LogsTab } from '@/app/(dashboard)/admin/_components/logs-tab'
import ServerDetailPage from '@/app/(dashboard)/servers/[id]/page'

describe('RPC stream reconnect resilience (useConsoleStream & useLogsSubscription)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.useFakeTimers()
    resetAuthStore()
    seedAuthUser(testAdmin, 'jwt-stream-tok')
  })

  afterEach(() => {
    disconnectRpc()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('reconnects useConsoleStream with exponential backoff and supports manual reconnect', async () => {
    let attempt = 0
    vi.spyOn(panelClient, 'openConsole').mockImplementation((_req, opts) => {
      attempt += 1
      const currentAttempt = attempt
      return (async function* () {
        if (currentAttempt === 1) {
          throw new Error('proxy timeout')
        }
        yield create(ConsoleEventSchema, {
          event: {
            case: 'line',
            value: create(ConsoleLineSchema, {
              serverId: 'srv-1',
              type: ConsoleLineType.CONSOLE_LINE_STDOUT,
              content: `hello-${currentAttempt}`,
            }),
          },
        })
        await new Promise<void>((resolve) => {
          opts?.signal?.addEventListener('abort', () => resolve(), { once: true })
        })
      })() as ReturnType<typeof panelClient.openConsole>
    })

    const onOutput = vi.fn()
    const onError = vi.fn()
    const { result, unmount } = renderHook(() =>
      useConsoleStream('srv-1', { onOutput, onError }, true),
    )

    // First attempt errors -> enters reconnecting state
    await act(async () => {
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(onError).toHaveBeenCalledTimes(1)
    expect(result.current.status).toBe('reconnecting')

    // Advance 500ms backoff -> second attempt connects and delivers output
    await act(async () => {
      vi.advanceTimersByTime(500)
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(result.current.status).toBe('connected')
    expect(onOutput).toHaveBeenCalledWith(expect.objectContaining({ content: 'hello-2' }))

    // Manual reconnect opens a fresh stream
    await act(async () => {
      result.current.reconnect()
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(attempt).toBe(3)
    expect(onOutput).toHaveBeenCalledWith(expect.objectContaining({ content: 'hello-3' }))
    unmount()

    // Disabled / unauthenticated console stream reports disconnected
    const disabledHook = renderHook(() => useConsoleStream('srv-1', {}, false))
    expect(disabledHook.result.current.status).toBe('disconnected')
    disabledHook.unmount()
  })

  it('reconnects useConsoleStream and useLogsSubscription when tab becomes visible while reconnecting', async () => {
    let consoleAttempts = 0
    vi.spyOn(panelClient, 'openConsole').mockImplementation((_req, opts) => {
      consoleAttempts += 1
      const current = consoleAttempts
      return (async function* () {
        if (current === 1) {
          throw new Error('dropped')
        }
        opts?.onHeader?.(new Headers())
        await new Promise<void>((resolve) => {
          opts?.signal?.addEventListener('abort', () => resolve(), { once: true })
        })
      })() as ReturnType<typeof panelClient.openConsole>
    })

    let logAttempts = 0
    vi.spyOn(panelClient, 'subscribeLogs').mockImplementation((_req, opts) => {
      logAttempts += 1
      const current = logAttempts
      return (async function* () {
        if (current === 1) {
          throw new Error('logs dropped')
        }
        opts?.onHeader?.(new Headers())
        await new Promise<void>((resolve) => {
          opts?.signal?.addEventListener('abort', () => resolve(), { once: true })
        })
      })() as ReturnType<typeof panelClient.subscribeLogs>
    })

    const onLogErr = vi.fn()
    const cHook = renderHook(() => useConsoleStream('srv-1', {}, true))
    const lHook = renderHook(() => useLogsSubscription({ onError: onLogErr }, true))

    await act(async () => {
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(cHook.result.current.status).toBe('reconnecting')
    expect(lHook.result.current.status).toBe('reconnecting')
    expect(onLogErr).toHaveBeenCalledTimes(1)

    // Visibility change triggers immediate reconnect without waiting for backoff
    Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(consoleAttempts).toBe(2)
    expect(logAttempts).toBe(2)
    expect(cHook.result.current.status).toBe('connected')
    expect(lHook.result.current.status).toBe('connected')

    cHook.unmount()
    lHook.unmount()
  })

  it('reconnects useLogsSubscription on stream drop and returns disconnected when disabled', async () => {
    let attempt = 0
    vi.spyOn(panelClient, 'subscribeLogs').mockImplementation((_req, opts) => {
      attempt += 1
      const currentAttempt = attempt
      return (async function* () {
        if (currentAttempt === 1) {
          // Clean drop (EOF) simulates reverse-proxy idle timeout
          return
        }
        yield create(LogEntrySchema, {
          id: `log-${currentAttempt}`,
          source: LogSource.BACKEND,
          level: LogLevel.INFO,
          message: 'reconnected log',
        })
        await new Promise<void>((resolve) => {
          opts?.signal?.addEventListener('abort', () => resolve(), { once: true })
        })
      })() as ReturnType<typeof panelClient.subscribeLogs>
    })

    const onLog = vi.fn()
    const { result, rerender, unmount } = renderHook(
      ({ enabled }) => useLogsSubscription({ onLog }, enabled),
      { initialProps: { enabled: true } },
    )

    await act(async () => {
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(result.current.status).toBe('reconnecting')

    await act(async () => {
      vi.advanceTimersByTime(500)
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(result.current.status).toBe('connected')
    expect(onLog).toHaveBeenCalledWith(expect.objectContaining({ id: 'log-2' }))

    rerender({ enabled: false })
    expect(result.current.status).toBe('disconnected')
    unmount()
  })
})

describe('Mobile chrome, DocsLayout no-redirect, single 2FA dialog, and /admin RBAC alignment', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    ensureRadixDomMocks()
    routeState.searchParams = new URLSearchParams()
    routeState.pathname = '/docs'
  })

  it('renders sticky mobile header bar with aria-label/aria-expanded and closes LayoutSidebar on Escape', () => {
    seedAuthUser(testAdmin)
    renderWithProviders(
      <LayoutSidebar>
        <h1>Dashboard</h1>
      </LayoutSidebar>,
    )

    const toggle = screen.getByRole('button', { name: 'Toggle navigation menu' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')

    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByRole('button', { name: 'Close navigation menu' })).toBeInTheDocument()

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })

  it('allows unauthenticated users to view DocsLayout without redirecting to /login and closes drawer on Escape', () => {
    resetAuthStore()
    useAuthStore.setState({ isAuthenticated: false, isHydrated: true, user: null })

    renderWithProviders(
      <DocsLayout>
        <h1>Introduction</h1>
      </DocsLayout>,
    )

    expect(screen.getByRole('heading', { name: 'Introduction' })).toBeInTheDocument()
    expect(routeState.push).not.toHaveBeenCalled()
    expect(routeState.replace).not.toHaveBeenCalled()

    const menuBtn = screen.getByRole('button', { name: 'Toggle documentation menu' })
    expect(menuBtn).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(menuBtn)
    expect(menuBtn).toHaveAttribute('aria-expanded', 'true')
    expect(screen.getByRole('button', { name: 'Close documentation menu' })).toBeInTheDocument()

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(menuBtn).toHaveAttribute('aria-expanded', 'false')
  })

  it('mounts only a single TwoFactorSetupDialog on AccountSettingsPage', async () => {
    seedAuthUser({ ...testUser, twoFactorEnabled: false })
    routeState.searchParams = new URLSearchParams('tab=security&setup2fa=true')
    apiMocks.get.mockResolvedValue({ data: { data: [] } })

    renderWithProviders(<AccountSettingsPage />)
    const dialogs = await screen.findAllByTestId('single-2fa-dialog')
    expect(dialogs).toHaveLength(1)
  })

  it('grants /admin Roles tab to settings.update users (not nonexistent users.roles) and Audit Trail to logs.audit-only users', async () => {
    expect(hasAnyAdminPermission({ role: 'user', permissions: ['users.roles'] })).toBe(false)
    expect(hasAnyAdminPermission({ role: 'user', permissions: ['settings.update'] })).toBe(true)
    expect(hasAnyAdminPermission({ role: 'user', permissions: ['logs.audit'] })).toBe(true)

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/roles/permission-categories' || url === '/api/roles') {
        return { data: { data: [] } }
      }
      if (url.startsWith('/api/logs/audit/stats')) {
        return { data: { data: { totalActions: 2, recentActions: 1, byAction: {}, byUser: [] } } }
      }
      if (url.startsWith('/api/logs/audit')) {
        return { data: { data: { logs: [], total: 0 } } }
      }
      return { data: { data: [] } }
    })

    // 1. settings.update user can access Roles tab without redirect
    sessionStorage.setItem('settings-tab', 'roles')
    seedAuthUser({ ...testUser, permissions: ['settings.update'] })
    const rolesView = renderWithProviders(<SystemConfigurationPage />)
    expect(await screen.findByText('Select a role')).toBeInTheDocument()
    expect(routeState.push).not.toHaveBeenCalled()
    rolesView.unmount()
    sessionStorage.removeItem('settings-tab')

    // 2. logs.audit-only user lands directly on Audit Trail without querying system logs
    apiMocks.get.mockClear()
    seedAuthUser({ ...testUser, permissions: ['logs.audit'] })
    renderWithProviders(<SystemConfigurationPage />)
    expect(await screen.findByText('No audit logs found')).toBeInTheDocument()
    expect(routeState.push).not.toHaveBeenCalled()
    expect(
      apiMocks.get.mock.calls.some(([url]) => String(url).includes('/api/logs/system')),
    ).toBe(false)
  })
})

describe('ServerDetailPage error/pending states, UIErrorBoundary production copy, and API timeout/429 handling', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    resetAuthStore()
    seedAuthUser(testAdmin, 'jwt-tok')
    routeState.params = { id: 'srv-1' }
    vi.spyOn(panelClient, 'openConsole').mockImplementation(() => {
      return (async function* () {
        // stay idle
      })() as ReturnType<typeof panelClient.openConsole>
    })
    vi.spyOn(panelClient, 'subscribe').mockImplementation(() => {
      return (async function* () {
        // stay idle
      })() as ReturnType<typeof panelClient.subscribe>
    })
  })

  afterEach(() => {
    disconnectRpc()
    vi.restoreAllMocks()
  })

  it('distinguishes 5xx server error (with Retry CTA) from 404 and disables action buttons while pending', async () => {
    // 500 error shows Failed to load server + Retry CTA (not "Server not found")
    apiMocks.get.mockReset()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers/srv-1') {
        throw makeAxiosHttpError(500, 'Backend timeout')
      }
      return { data: { data: [] } }
    })
    const errView = renderWithProviders(<ServerDetailPage />)
    expect(await screen.findByText('Failed to load server')).toBeInTheDocument()
    expect(screen.queryByText('Server not found')).not.toBeInTheDocument()

    // Clicking Retry refetches successfully
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers/srv-1') {
        return { data: { data: makeDetailServer({ id: 'srv-1', status: 'running' }) } }
      }
      return { data: { data: [] } }
    })
    fireEvent.click(screen.getByRole('button', { name: /^Retry$/i }))
    expect(await screen.findByRole('heading', { name: 'Lobby-01' })).toBeInTheDocument()

    // Pending action disables Stop & Restart to prevent double-submit
    let resolveStop: () => void = () => {}
    apiMocks.post.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveStop = () => resolve({ data: { success: true } })
        }),
    )

    fireEvent.click(screen.getByRole('button', { name: /^Stop$/i }))
    expect(await screen.findByRole('button', { name: /Stopping…/i })).toBeDisabled()
    expect(screen.getByRole('button', { name: /^Restart$/i })).toBeDisabled()

    await act(async () => {
      resolveStop()
      await Promise.resolve()
    })
    await waitFor(() => {
      expect(screen.getByRole('button', { name: /^Stop$/i })).not.toBeDisabled()
    })
    errView.unmount()
  })

  it('shows production troubleshooting copy and Go to Dashboard action in UIErrorBoundary', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(null, { status: 503 }))

    function Boom(): React.ReactNode {
      throw new Error('ChunkLoadError: Loading chunk 12 failed')
    }

    const { unmount } = render(
      <UIErrorBoundary>
        <Boom />
      </UIErrorBoundary>,
    )

    fireEvent.click(screen.getByRole('button', { name: /Try Again/i }))
    await screen.findByText(/Still having trouble connecting/i)
    fireEvent.click(screen.getByRole('button', { name: /Try Again/i }))

    expect(
      await screen.findByText(/Verify that the Aelion Panel service is running and reachable/i),
    ).toBeInTheDocument()
    expect(screen.queryByText(/Next\.js dev server/i)).not.toBeInTheDocument()

    const dashboardLink = screen.getByRole('link', { name: /Go to Dashboard/i })
    expect(dashboardLink).toHaveAttribute('href', '/dashboard')
    fireEvent.click(dashboardLink)

    unmount()
  })

  it('renders ConsoleTab stream status badges, error strip, and manual Reconnect CTA, plus LogsTab system-only mode and manual reconnect', async () => {
    const onReconnect = vi.fn()
    const { rerender, unmount } = renderWithProviders(
      <ConsoleTab
        serverStatus={ServerStatus.RUNNING}
        messages={[]}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="connected"
        onReconnect={onReconnect}
      />,
    )
    expect(screen.queryByText(/^Live$/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Reconnect/i })).not.toBeInTheDocument()

    rerender(
      <ConsoleTab
        serverStatus={ServerStatus.RUNNING}
        messages={[]}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="reconnecting"
        streamError="Console stream lost"
        onReconnect={onReconnect}
      />,
    )
    expect(screen.getByText('Console stream lost')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Reconnect/i })[0]!)
    expect(onReconnect).toHaveBeenCalledTimes(1)

    rerender(
      <ConsoleTab
        serverStatus={ServerStatus.RUNNING}
        messages={[]}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="disconnected"
        onReconnect={onReconnect}
      />,
    )
    expect(screen.getByText('Console stream disconnected')).toBeInTheDocument()
    unmount()

    // LogsTab system-only mode hides Audit Trail and exposes manual Reconnect when stream drops
    const subscribeSpy = vi.spyOn(panelClient, 'subscribeLogs').mockImplementation(() => {
      return (async function* () {
        throw new Error('log stream drop')
      })() as ReturnType<typeof panelClient.subscribeLogs>
    })
    apiMocks.get.mockResolvedValue({ data: { data: { logs: [], total: 0 } } })

    renderWithProviders(<LogsTab enabled canReadSystem canReadAudit={false} />)
    expect(screen.queryByRole('tab', { name: /Audit Trail/i })).not.toBeInTheDocument()
    const reconnectBtn = await screen.findByRole('button', { name: /^Reconnect$/i })
    fireEvent.click(reconnectBtn)
    await waitFor(() => {
      expect(subscribeSpy.mock.calls.length).toBeGreaterThanOrEqual(2)
    })
  })

  it('keeps Import ZIP timeout hint scoped to FileBrowser errors rather than generic API calls', () => {
    const cfg = { headers: new AxiosHeaders() } as InternalAxiosRequestConfig
    const timeoutErr = new AxiosError('timeout', 'ECONNABORTED', cfg)
    expect(getFileBrowserErrorMessage(timeoutErr, 'fallback')).toContain('Import ZIP')
    expect(axios.isAxiosError(timeoutErr)).toBe(true)
  })
})
