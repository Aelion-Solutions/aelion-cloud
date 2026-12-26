import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { ConnectError, Code } from '@connectrpc/connect'
import { ServerStatus } from '@aelion/shared'
import { renderWithProviders } from '../utils/render'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  TEST_PUBLIC_HOST,
  installRadixDomPolyfills,
  makeAxiosHttpError,
  makeDetailServer,
} from './helpers'
import { useRecentServersStore } from '@/stores/recent-servers'

const routeMocks = vi.hoisted(() => ({
  id: 'srv-1',
  push: vi.fn(),
  replace: vi.fn(),
}))

vi.mock('next/navigation', () => ({
  useParams: () => ({ id: routeMocks.id }),
  useRouter: () => ({
    push: routeMocks.push,
    replace: routeMocks.replace,
    back: vi.fn(),
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  }),
  useSearchParams: () => new URLSearchParams(),
  usePathname: () => `/servers/${routeMocks.id}`,
}))

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>{children}</a>
  ),
}))

const rpcHooksMocks = vi.hoisted(() => ({
  consoleCallbacks: null as {
    onOutput?: (msg: { type: 'info' | 'error' | 'warn' | 'command' | 'system'; content: string; timestamp: string }) => void
    onHistory?: (msgs: Array<{ type: 'info' | 'error' | 'warn' | 'command' | 'system'; content: string; timestamp: string }>) => void
  } | null,
  panelCallbacks: null as {
    onServerStatus?: (data: { serverId: string; status: ServerStatus; bootDurationMs?: number }) => void
    onServerStats?: (stats: { serverId: string; cpu: number; memory: number; memoryMax: number; players: number; uptime: number; tps?: number; timestamp: string }) => void
    onNodeConnected?: (nodeId: string) => void
    onNodeDisconnected?: (nodeId: string) => void
  } | null,
  sendConsoleCommand: vi.fn(),
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    useConsoleStream: (_serverId: string, callbacks: typeof rpcHooksMocks.consoleCallbacks) => {
      rpcHooksMocks.consoleCallbacks = callbacks
    },
    usePanelSubscription: (_options: unknown, callbacks: typeof rpcHooksMocks.panelCallbacks) => {
      rpcHooksMocks.panelCallbacks = callbacks
    },
    sendConsoleCommand: (...args: unknown[]) => rpcHooksMocks.sendConsoleCommand(...args),
    disconnectRpc: vi.fn(),
  }
})

vi.mock('@/components/dialogs/edit-server-dialog', () => ({
  EditServerDialog: ({ open }: { open: boolean }) => (open ? <div data-testid="edit-server-dialog">Edit Dialog</div> : null),
}))
vi.mock('@/components/dialogs/delete-server-dialog', () => ({
  DeleteServerDialog: ({ open, onDeleted }: { open: boolean; onDeleted?: () => void }) =>
    open ? (
      <div data-testid="delete-server-dialog">
        <button type="button" onClick={onDeleted}>Confirm Deleted</button>
      </div>
    ) : null,
}))
vi.mock('@/components/file-browser/server-files-panel', () => ({
  ServerFilesPanel: ({ canMutate, isGroupManaged }: { canMutate: boolean; isGroupManaged: boolean }) => (
    <div data-testid="files-panel">{`canMutate=${String(canMutate)} group=${String(isGroupManaged)}`}</div>
  ),
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/snapshots-tab', () => ({
  SnapshotsTab: () => <div data-testid="snapshots-tab">Snapshots Panel</div>,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/metrics-tab', () => ({
  MetricsTab: () => <div data-testid="metrics-tab">Metrics Panel</div>,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/activity-tab', () => ({
  ActivityTab: () => <div data-testid="activity-tab">Activity Panel</div>,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/access-tab', () => ({
  AccessTab: () => <div data-testid="access-tab">Access Panel</div>,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/proxy-tab', () => ({
  ProxyTab: () => <div data-testid="proxy-tab">Proxy Panel</div>,
}))

import ServerDetailPage from '@/app/(dashboard)/servers/[id]/page'
import ServerDetailLayout, { generateStaticParams } from '@/app/(dashboard)/servers/[id]/layout'
import ServerDetailLoading from '@/app/(dashboard)/servers/[id]/loading'
import { ConsoleTab } from '@/app/(dashboard)/servers/[id]/_components/console-tab'
import { AdvancedTab } from '@/app/(dashboard)/servers/[id]/_components/advanced-tab'
import { ConfigTab } from '@/app/(dashboard)/servers/[id]/_components/config-tab'

describe('ServerDetailPage, layout, loading, ConsoleTab, AdvancedTab, ConfigTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
    resetAuthStore()
    seedAuthUser(testAdmin)
    sessionStorage.clear()
    useRecentServersStore.setState({ byUserId: {} })
    routeMocks.id = 'srv-1'
    rpcHooksMocks.consoleCallbacks = null
    rpcHooksMocks.panelCallbacks = null
    rpcHooksMocks.sendConsoleCommand.mockResolvedValue(undefined)
  })

  function setupServerGetMocks(
    serverData: ReturnType<typeof makeDetailServer> | null,
    options: { proxyParents?: unknown[]; propertiesContent?: string } = {},
  ) {
    apiMocks.get.mockImplementation((url: string) => {
      if (url === `/api/servers/${routeMocks.id}`) {
        return Promise.resolve({ data: { data: serverData } })
      }
      if (url === `/api/servers/${routeMocks.id}/proxy-parents`) {
        return Promise.resolve({ data: { data: options.proxyParents ?? [] } })
      }
      if (url === `/api/servers/${routeMocks.id}/tags` || url.startsWith('/api/tags')) {
        return Promise.resolve({ data: { data: [] } })
      }
      if (url === `/api/servers/${routeMocks.id}/files/content`) {
        return Promise.resolve({
          data: { data: { content: options.propertiesContent ?? 'motd=Hello\nmax-players=20\n' } },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })
  }

  it('exports static params, layout passthrough, and loading skeleton', () => {
    expect(generateStaticParams()).toEqual([{ id: '__dynamic__' }])
    const { container: layoutContainer } = renderWithProviders(
      <ServerDetailLayout>
        <span>Child Content</span>
      </ServerDetailLayout>,
    )
    expect(layoutContainer).toHaveTextContent('Child Content')

    const { container: loadingContainer } = renderWithProviders(<ServerDetailLoading />)
    expect(loadingContainer.querySelectorAll('.animate-pulse').length).toBeGreaterThan(5)
  })

  it('renders loading spinner, 403 forbidden state, 404 not found cleanup, and provisioning redirect', async () => {
    // 1. Loading skeleton while promise pending
    apiMocks.get.mockReturnValueOnce(new Promise(() => {}))
    const { container, unmount } = renderWithProviders(<ServerDetailPage />)
    expect(container.querySelectorAll('.animate-pulse').length).toBeGreaterThan(5)
    unmount()

    // 2. 403 Forbidden state
    apiMocks.get.mockReset()
    apiMocks.get.mockRejectedValue(makeAxiosHttpError(403, 'Denied', 'req-403'))
    const view403 = renderWithProviders(<ServerDetailPage />)
    expect(await screen.findByText('Access denied')).toBeInTheDocument()
    expect(screen.getByText(/req-403/)).toBeInTheDocument()
    view403.unmount()

    // 3. 404 removes recent server and renders not found
    apiMocks.get.mockReset()
    useRecentServersStore.getState().touch(testAdmin.id, { id: 'srv-1', name: 'Old' })
    apiMocks.get.mockRejectedValue(makeAxiosHttpError(404, 'Not found'))
    const view404 = renderWithProviders(<ServerDetailPage />)
    expect(await screen.findByText('Server not found')).toBeInTheDocument()
    await waitFor(() => {
      expect(useRecentServersStore.getState().byUserId[testAdmin.id] ?? []).toEqual([])
    })
    view404.unmount()

    // 4. Provisioning status redirects to /servers with toast
    apiMocks.get.mockReset()
    setupServerGetMocks(makeDetailServer({ status: 'provisioning', statusRaw: 'provisioning' }))
    renderWithProviders(<ServerDetailPage />)
    await waitFor(() => {
      expect(toastMocks.info).toHaveBeenCalledWith('This server is still being deployed.')
      expect(routeMocks.replace).toHaveBeenCalledWith('/servers')
    })
  })

  it('renders running server detail, receives live RPC updates, sends & clears console, saves advanced settings, and triggers lifecycle actions', async () => {
    setupServerGetMocks(
      makeDetailServer({
        liveStats: {
          serverId: 'srv-1',
          cpu: 12.5,
          memory: 1500,
          memoryMax: 4096,
          players: 7,
          uptime: 3600,
          tps: 20,
          timestamp: '2026-06-24T10:00:00.000Z',
        },
      }),
    )
    apiMocks.post.mockResolvedValue({ data: { success: true } })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<ServerDetailPage />)

    expect(await screen.findByRole('heading', { name: 'Lobby-01' })).toBeInTheDocument()
    expect(screen.getByText(`${TEST_PUBLIC_HOST}:25565`)).toBeInTheDocument()
    expect(screen.getByText(/1\.5 \/ 4\.0 GiB/)).toBeInTheDocument()
    expect(screen.getByText(/7 \/ 40/)).toBeInTheDocument()
    expect(screen.getByText('Paper Base')).toBeInTheDocument()

    // Live RPC stats + status + node events
    act(() => {
      rpcHooksMocks.panelCallbacks?.onServerStats?.({
        serverId: 'srv-1',
        cpu: 30,
        memory: 2100,
        memoryMax: 4096,
        players: 11,
        uptime: 7200,
        timestamp: '2026-06-24T10:05:00.000Z',
      })
      rpcHooksMocks.panelCallbacks?.onServerStats?.({
        serverId: 'other-server',
        cpu: 99,
        memory: 99,
        memoryMax: 99,
        players: 99,
        uptime: 1,
        timestamp: '2026-06-24T10:06:00.000Z',
      })
      rpcHooksMocks.panelCallbacks?.onServerStatus?.({
        serverId: 'srv-1',
        status: ServerStatus.RUNNING,
        bootDurationMs: 5100,
      })
      rpcHooksMocks.panelCallbacks?.onNodeDisconnected?.('node-1')
      rpcHooksMocks.panelCallbacks?.onNodeConnected?.('node-1')
    })
    expect(await screen.findByText(/11 \/ 40/)).toBeInTheDocument()
    expect(screen.getByText(/2\.1 \/ 4\.0 GiB/)).toBeInTheDocument()

    // Console stream history & output of all message types
    act(() => {
      rpcHooksMocks.consoleCallbacks?.onHistory?.([
        { type: 'info', content: 'Server started', timestamp: '2026-06-24T10:00:00.000Z' },
        { type: 'warn', content: 'Slow tick', timestamp: '2026-06-24T10:00:01.000Z' },
        { type: 'error', content: 'Plugin exception', timestamp: '2026-06-24T10:00:02.000Z' },
        { type: 'command', content: '/list', timestamp: '2026-06-24T10:00:03.000Z' },
        { type: 'system', content: 'Connected', timestamp: '2026-06-24T10:00:04.000Z' },
      ])
      rpcHooksMocks.consoleCallbacks?.onOutput?.({
        type: 'info',
        content: 'Player joined',
        timestamp: '2026-06-24T10:00:05.000Z',
      })
    })
    expect(await screen.findByText('Server started')).toBeInTheDocument()
    expect(screen.getByText('Plugin exception')).toBeInTheDocument()
    expect(screen.getByText('Player joined')).toBeInTheDocument()

    // Toggle auto-scroll button
    fireEvent.click(screen.getByRole('button', { name: /Auto-scroll/i }))
    expect(screen.getByRole('button', { name: /Manual/i })).toBeInTheDocument()

    // Send console command (success, ConnectError, generic Error)
    const cmdInput = screen.getByLabelText('Console command')
    fireEvent.change(cmdInput, { target: { value: 'say hello' } })
    fireEvent.keyDown(cmdInput, { key: 'ArrowUp' })
    fireEvent.submit(cmdInput.closest('form')!)
    await waitFor(() => {
      expect(rpcHooksMocks.sendConsoleCommand).toHaveBeenCalledWith('srv-1', 'say hello')
    })

    rpcHooksMocks.sendConsoleCommand.mockRejectedValueOnce(new ConnectError('RPC unavailable', Code.Unavailable))
    fireEvent.change(cmdInput, { target: { value: 'say err1' } })
    fireEvent.submit(cmdInput.closest('form')!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('RPC unavailable'))
    })

    rpcHooksMocks.sendConsoleCommand.mockRejectedValueOnce(new Error('Timeout error'))
    fireEvent.change(cmdInput, { target: { value: 'say err2' } })
    fireEvent.submit(cmdInput.closest('form')!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Request timed out before the server responded')
    })

    // Clear console (error then success)
    apiMocks.delete.mockRejectedValueOnce(new Error('clear failed'))
    fireEvent.click(screen.getByRole('button', { name: /^Clear$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Failed to clear console'))
    })

    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(screen.getByRole('button', { name: /^Clear$/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Console cleared')
    })
    expect(screen.getByText(/Console is empty/i)).toBeInTheDocument()

    // Stop & Restart lifecycle buttons (plus failure path)
    fireEvent.click(screen.getByRole('button', { name: /^Stop$/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/servers/srv-1/stop',
        undefined,
        expect.objectContaining({ headers: expect.objectContaining({ 'Idempotency-Key': expect.any(String) }) }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Server stop initiated')

    apiMocks.post.mockRejectedValueOnce(new Error('restart err'))
    fireEvent.click(screen.getByRole('button', { name: /^Restart$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Failed to restart server'))
    })

    // Switch to Advanced tab, edit JVM args and switches, save (success & error)
    const advancedTabTrigger = screen.getByRole('tab', { name: /Advanced/i })
    fireEvent.mouseDown(advancedTabTrigger)
    fireEvent.click(advancedTabTrigger)
    const jvmInput = await screen.findByLabelText(/JVM Args/i)
    fireEvent.change(jvmInput, { target: { value: '-Xms2G -Xmx4G' } })
    fireEvent.click(screen.getByLabelText(/Auto-start on daemon boot/i))
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-1', {
        autoStart: true,
        autoStartOnBoot: true,
        restartOnCrash: true,
        jvmArgs: ['-Xms2G', '-Xmx4G'],
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Advanced settings updated')

    apiMocks.put.mockRejectedValueOnce(new Error('save failed'))
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Failed to update advanced settings'))
    })
  })

  it('handles stopped/starting/group-managed server controls, dropdown actions, and proxy tab visibility', async () => {
    // Stopped standalone proxy server shows Start button and Proxy tab
    setupServerGetMocks(
      makeDetailServer({
        id: 'px-1',
        name: 'Edge-Velocity',
        software: 'velocity',
        status: 'stopped',
      }),
    )
    routeMocks.id = 'px-1'
    const proxyView = renderWithProviders(<ServerDetailPage />)

    expect(await screen.findByRole('heading', { name: 'Edge-Velocity' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Start$/i })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /Proxy/i })).toBeInTheDocument()
    proxyView.unmount()

    // Group-managed crashed server shows group notice, Start button, and Advanced managed lock
    routeMocks.id = 'srv-grp'
    setupServerGetMocks(
      makeDetailServer({
        id: 'srv-grp',
        name: 'Auto-01',
        status: 'crashed',
        managementType: 'group',
        groupId: 'grp-1',
        group: { id: 'grp-1', name: 'Bedwars' },
      }),
    )
    const grpView = renderWithProviders(<ServerDetailPage />)
    expect(await screen.findByText('Group-Managed Server')).toBeInTheDocument()
    expect(screen.getByText('Bedwars')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Start$/i })).toBeInTheDocument()

    const advTrigger = screen.getByRole('tab', { name: /Advanced/i })
    fireEvent.mouseDown(advTrigger)
    fireEvent.click(advTrigger)
    expect(await screen.findByText('Managed by group')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Go to Group Settings/i })).toHaveAttribute('href', '/servers?groupId=grp-1')
    grpView.unmount()

    // Starting standalone server shows disabled Starting… button and group-managed stopped shows Managed
    routeMocks.id = 'srv-start'
    setupServerGetMocks(makeDetailServer({ id: 'srv-start', name: 'StartingSrv', status: 'starting' }))
    const startView = renderWithProviders(<ServerDetailPage />)
    expect(await screen.findByRole('button', { name: /Starting…/i })).toBeDisabled()
    startView.unmount()

    // Group-managed running server shows Restart; stopped shows Managed disabled
    routeMocks.id = 'srv-grp-run'
    setupServerGetMocks(
      makeDetailServer({
        id: 'srv-grp-run',
        name: 'Auto-Run',
        status: 'running',
        managementType: 'group',
      }),
    )
    apiMocks.post.mockResolvedValue({ data: { success: true } })
    const grpRunView = renderWithProviders(<ServerDetailPage />)
    fireEvent.click(await screen.findByRole('button', { name: /^Restart$/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/servers/srv-grp-run/restart',
        undefined,
        expect.any(Object),
      )
    })
    grpRunView.unmount()

    routeMocks.id = 'srv-grp-stop'
    setupServerGetMocks(
      makeDetailServer({
        id: 'srv-grp-stop',
        name: 'Auto-Stop',
        status: 'stopped',
        managementType: 'group',
      }),
    )
    const grpStopView = renderWithProviders(<ServerDetailPage />)
    expect(await screen.findByRole('button', { name: /Managed/i })).toBeDisabled()
    grpStopView.unmount()

    // Running standalone dropdown menu: Edit server, Force kill confirm, Delete server -> router.push
    routeMocks.id = 'srv-menu'
    sessionStorage.setItem('aelion-server-tab:srv-menu', 'proxy')
    setupServerGetMocks(makeDetailServer({ id: 'srv-menu', name: 'MenuSrv', status: 'running' }))
    const menuView = renderWithProviders(<ServerDetailPage />)
    expect(await screen.findByRole('heading', { name: 'MenuSrv' })).toBeInTheDocument()

    const openMenu = () => {
      const moreBtn = menuView.container.querySelector('button .lucide-ellipsis')?.closest('button')
      fireEvent.pointerDown(moreBtn!)
      fireEvent.click(moreBtn!)
    }

    openMenu()
    fireEvent.click(await screen.findByText('Edit server'))
    expect(await screen.findByTestId('edit-server-dialog')).toBeInTheDocument()

    openMenu()
    fireEvent.click(await screen.findByText('Force stop'))
    expect(await screen.findByText('Force stop server?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Force stop/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/servers/srv-menu/kill',
        undefined,
        expect.any(Object),
      )
    })

    openMenu()
    fireEvent.click(await screen.findByText('Delete server'))
    expect(await screen.findByTestId('delete-server-dialog')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Confirm Deleted' }))
    expect(routeMocks.push).toHaveBeenCalledWith('/servers')
    menuView.unmount()
  })

  it('exercises ConsoleTab stopped state and AdvancedTab standalone toggles directly', () => {
    const onCommandChange = vi.fn()
    const onSubmit = vi.fn((e: React.FormEvent) => e.preventDefault())
    const onClear = vi.fn()
    const onAutoScrollChange = vi.fn()

    renderWithProviders(
      <ConsoleTab
        serverStatus={ServerStatus.STOPPED}
        messages={[]}
        command=""
        onCommandChange={onCommandChange}
        onSubmit={onSubmit}
        onClear={onClear}
        autoScroll={{ enabled: false, onChange: onAutoScrollChange }}
      />,
    )
    expect(screen.getByText(/Start the server to see logs/i)).toBeInTheDocument()
    expect(screen.getByLabelText('Console command')).toBeDisabled()
    expect(screen.getByRole('button', { name: /^Clear$/i })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: /Manual/i }))
    expect(onAutoScrollChange).toHaveBeenCalledWith(true)

    const onSettingsChange = vi.fn()
    const onAdvSubmit = vi.fn((e: React.FormEvent) => e.preventDefault())
    renderWithProviders(
      <AdvancedTab
        isGroupManaged={false}
        settings={{ autoStart: false, autoStartOnBoot: false, restartOnCrash: false, jvmArgs: '' }}
        onSettingsChange={onSettingsChange}
        onSubmit={onAdvSubmit}
        isSaving={true}
      />,
    )
    expect(screen.getByRole('button', { name: /Saving…/i })).toBeDisabled()
    fireEvent.click(screen.getByLabelText(/Start after provision/i))
    fireEvent.click(screen.getByLabelText(/Restart on crash/i))
    expect(onSettingsChange).toHaveBeenCalledTimes(2)
  })

  it('switches ConfigTab between Properties/Ops/Whitelist/Bans, Form/Raw modes, and proxy mode', async () => {
    apiMocks.get.mockResolvedValue({
      data: { data: { content: '[]' } },
    })

    const { rerender } = renderWithProviders(
      <ConfigTab serverId="srv-1" software="paper" isRunning={false} behindProxy={false} />,
    )

    expect(screen.getByRole('tab', { name: 'Properties' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Ops' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Whitelist' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Bans' })).toBeInTheDocument()

    // Switch to Ops tab and Raw Editor
    const opsTab = screen.getByRole('tab', { name: 'Ops' })
    fireEvent.mouseDown(opsTab)
    fireEvent.click(opsTab)
    expect(await screen.findByText(/Operators in/i)).toBeInTheDocument()

    const rawTab = screen.getByRole('tab', { name: 'Raw Editor' })
    fireEvent.mouseDown(rawTab)
    fireEvent.click(rawTab)
    expect(await screen.findByText(/Editing ops\.json as plain text/i)).toBeInTheDocument()

    // Switch to proxy software -> falls back to Proxy config panel
    apiMocks.get.mockResolvedValue({
      data: { data: { content: 'bind = "localhost:25577"\nmotd = "Edge"\n' } },
    })
    rerender(<ConfigTab serverId="srv-1" software="velocity" isRunning={false} />)
    expect(await screen.findByRole('tab', { name: 'Proxy config' })).toBeInTheDocument()
  })
})
