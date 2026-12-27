import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { Server } from 'lucide-react'
import { renderWithProviders } from '../utils/render'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { makeServer, testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { TEST_PUBLIC_HOST, TEST_PUBLIC_IP, installRadixDomPolyfills } from './helpers'
import { useConnectionStore } from '@/stores/connection'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import {
  SystemHealthIndicator,
  sumFallbackOnlinePlayers,
} from '@/components/layout/system-health-indicator'
import { useSecurityNoticeStore } from '@/stores/security-notice'
import {
  ConnectionMonitor,
  ConnectionStatusIndicator,
  ConnectionToast,
} from '@/components/connection-status'
import { TemplateVariablesPanel } from '@/components/template-variables-panel'
import { RegistrationTokenPicker } from '@/components/registration-token-picker'
import { TwoFactorVerifyDialog } from '@/components/two-factor-verify-dialog'
import { UnsavedChangesDialog } from '@/components/unsaved-changes-dialog'
import {
  ForbiddenState,
  getRequestIdFromError,
  isForbiddenError,
  isNotFoundError,
} from '@/components/forbidden-state'
import { DocsUrl } from '@/components/docs/docs-url'
import { DocsCode } from '@/components/docs/docs-code'
import {
  ActionButton,
  AllocationLedger,
  Avatar,
  AvatarFallback,
  AvatarImage,
  ContextRail,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Popover,
  PopoverAnchor,
  PopoverContent,
  PopoverTrigger,
  StatusMark,
  Tag,
  VigilStrip,
} from '@/ui'
import { DashboardShellSkeleton } from '@/components/layout/dashboard-shell-skeleton'
import {
  hasAnyAdminPermission,
  hasPermission,
  navigationSections,
} from '@/components/layout/navigation-config'
import { GroupNodeSelector } from '@/components/group-node-selector'
import {
  ProxyRegistrationFields,
  readProxyRegistrationRole,
} from '@/components/proxy-registration-fields'
import { ThemeToggle } from '@/components/theme-toggle'

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>{children}</a>
  ),
}))

describe('SystemHealthIndicator and Connection components', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    useSecurityNoticeStore.getState().reset()
    installRadixDomPolyfills()
    resetAuthStore()
    useConnectionStore.setState({
      status: 'connected',
      errorMessage: null,
      consecutiveFailures: 0,
      isRetrying: false,
      retryTrigger: 0,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
    localStorage.clear()
    useSecurityNoticeStore.getState().reset()
  })

  it('hides SystemHealthIndicator for non-privileged users, shows healthy state, and opens popover for critical/warning/public-IP issues', async () => {
    // Non-admin user without logs/settings perms -> null
    seedAuthUser({ ...testUser, permissions: ['servers.read'] })
    const hiddenView = renderWithProviders(<SystemHealthIndicator />)
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
    hiddenView.unmount()

    // Admin healthy state
    seedAuthUser(testAdmin)
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/health/system') {
        return Promise.resolve({
          data: {
            data: {
              status: 'healthy',
              networkInterfaces: [
                { name: 'lo', address: '127.0.0.1', family: 'IPv4' },
                { name: 'lo6', address: '::1', family: 'IPv6' },
              ],
            },
          },
        })
      }
      if (url === '/api/players') {
        return Promise.resolve({
          data: {
            data: {
              total: 2,
              players: [
                { uuid: 'p1', name: 'Alex' },
                { uuid: 'p2', name: 'Steve' },
              ],
            },
          },
        })
      }
      if (url === '/api/nodes') {
        return Promise.resolve({
          data: { data: [{ id: 'n1', isConnected: true }] },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })
    const okView = renderWithProviders(<SystemHealthIndicator />)
    const healthyBtn = await screen.findByTitle('System Healthy')
    expect(healthyBtn).toBeInTheDocument()
    await waitFor(() => {
      expect(healthyBtn.textContent).toContain('1/1')
      expect(healthyBtn.textContent).toContain('2')
    })
    expect(healthyBtn.querySelector('[data-slot="status-mark"]')).toBeNull()
    okView.unmount()

    // Admin with public IP + statusIssues + crashed server + error group
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/health/system') {
        return Promise.resolve({
          data: {
            data: {
              status: 'degraded',
              statusIssues: [
                { message: 'Disk nearly full', severity: 'critical', detail: '95% used' },
                { message: 'High latency', severity: 'warning', detail: '250ms' },
              ],
              networkInterfaces: [
                { name: 'eth0', address: TEST_PUBLIC_IP, family: 'IPv4' },
              ],
            },
          },
        })
      }
      if (url === '/api/servers') {
        return Promise.resolve({
          data: { data: [makeServer({ id: 's-bad', name: 'CrashedLobby', status: 'crashed' })] },
        })
      }
      if (url === '/api/groups') {
        return Promise.resolve({
          data: { data: [{ id: 'g-bad', name: 'BadGroup', status: 'error' }] },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })

    const issueView = renderWithProviders(<SystemHealthIndicator />)
    const trigger = await screen.findByTitle(/Critical Issue/i)
    fireEvent.click(trigger)
    expect(await screen.findByText('System Status')).toBeInTheDocument()
    expect(screen.getByText('Disk nearly full')).toBeInTheDocument()
    expect(screen.getByText('High latency')).toBeInTheDocument()
    expect(screen.getByText('Public IP Detected')).toBeInTheDocument()
    expect(screen.getByText(new RegExp(TEST_PUBLIC_IP))).toBeInTheDocument()
    issueView.unmount()

    // Disconnected state shows Server Offline issue
    useConnectionStore.setState({ status: 'disconnected' })
    renderWithProviders(<SystemHealthIndicator />)
    fireEvent.click(await screen.findByTitle(/1 Critical Issue/i))
    expect(await screen.findByText('Server Offline')).toBeInTheDocument()
  })

  it('clears Public IP warning from VigilCapsule immediately when dismissed and excludes proxy servers from fallback player count', async () => {
    // Proxy exclusion check on fallback sum
    expect(
      sumFallbackOnlinePlayers([
        { id: 'proxy-1', isProxy: true, software: 'velocity', currentPlayers: 12 },
        { id: 'proxy-2', type: 'proxy', currentPlayers: 5 },
        { id: 'proxy-3', software: 'bungeecord', currentPlayers: 7 },
        { id: 'lobby-1', software: 'paper', currentPlayers: 8 },
        { id: 'survival-1', software: 'paper', currentPlayers: 4 },
      ]),
    ).toBe(12)

    seedAuthUser(testAdmin)
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/health/system') {
        return Promise.resolve({
          data: {
            data: {
              status: 'healthy',
              networkInterfaces: [{ name: 'eth0', address: TEST_PUBLIC_IP, family: 'IPv4' }],
            },
          },
        })
      }
      if (url === '/api/players') {
        return Promise.reject(new Error('players unavailable'))
      }
      if (url === '/api/servers') {
        return Promise.resolve({
          data: {
            data: [
              makeServer({ id: 'p-1', name: 'Velocity', software: 'velocity', currentPlayers: 10 }),
              makeServer({ id: 'b-1', name: 'Lobby', software: 'paper', currentPlayers: 10 }),
            ],
          },
        })
      }
      if (url === '/api/nodes') {
        return Promise.resolve({
          data: { data: [{ id: 'n1', isConnected: true }] },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })

    renderWithProviders(<SystemHealthIndicator />)
    const warnBtn = await screen.findByTitle('1 Warning')
    // Fallback player count is 10 (backend only), NOT 20 (proxy + backend)
    await waitFor(() => {
      expect(warnBtn.textContent).toContain('10')
      expect(warnBtn.textContent).not.toContain('20')
    })

    // Dismissing via popover Ignore clears warning immediately and persists to localStorage
    fireEvent.click(warnBtn)
    fireEvent.click(await screen.findByRole('button', { name: 'Ignore' }))

    expect(localStorage.getItem('aelion-security-notice-dismissed')).toBe('true')
    expect(await screen.findByTitle('System Healthy')).toBeInTheDocument()
  })

  it('monitors health via ConnectionMonitor and toggles ConnectionToast & ConnectionStatusIndicator', async () => {
    const abortErr = new Error('Timed out')
    abortErr.name = 'AbortError'
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(new Response(null, { status: 200 }))
      .mockResolvedValueOnce(new Response(null, { status: 503 }))
      .mockRejectedValueOnce(abortErr)
      .mockRejectedValueOnce(new Error('Failed to fetch'))
      .mockRejectedValueOnce(new Error('TLS handshake failed'))
      .mockResolvedValue(new Response(null, { status: 200 }))

    const monitorView = render(<ConnectionMonitor />)
    await waitFor(() => {
      expect(fetchSpy.mock.calls.length).toBeGreaterThanOrEqual(1)
    })

    // Trigger manual retries to cover non-ok, AbortError, Failed to fetch, generic Error
    for (let i = 0; i < 4; i += 1) {
      const before = fetchSpy.mock.calls.length
      act(() => {
        useConnectionStore.getState().triggerRetry()
      })
      await waitFor(() => {
        expect(fetchSpy.mock.calls.length).toBeGreaterThan(before)
      })
    }
    monitorView.unmount()

    // ConnectionToast & ConnectionStatusIndicator in disconnected, error, and connecting states
    useConnectionStore.setState({
      status: 'error',
      errorMessage: 'Unable to reach server',
      consecutiveFailures: 3,
      isRetrying: false,
    })
    const { rerender } = renderWithProviders(
      <>
        <ConnectionToast />
        <ConnectionStatusIndicator />
      </>,
    )
    expect(screen.getByText('Server Unreachable')).toBeInTheDocument()
    expect(screen.getByText('Error')).toBeInTheDocument()

    // Expand details, click Retry Now, then dismiss
    const toastBtns = screen.getAllByRole('button')
    fireEvent.click(toastBtns[0]!)
    expect(screen.getByText('Unable to reach server')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Retry Now/i }))
    fireEvent.click(toastBtns[1]!)
    expect(screen.queryByText('Server Unreachable')).not.toBeInTheDocument()

    act(() => {
      useConnectionStore.setState({ status: 'connecting', consecutiveFailures: 2, isRetrying: false })
    })
    rerender(<ConnectionStatusIndicator />)
    expect(screen.getByText('Connecting')).toBeInTheDocument()

    act(() => {
      useConnectionStore.setState({ status: 'disconnected', consecutiveFailures: 1 })
    })
    rerender(<ConnectionStatusIndicator />)
    expect(screen.getByText('Offline')).toBeInTheDocument()
  })
})

describe('TemplateVariablesPanel, RegistrationTokenPicker, TwoFactorVerifyDialog, UnsavedChangesDialog, ForbiddenState', () => {
  const { toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
      configurable: true,
    })
  })

  it('inserts, searches, and copies placeholders in TemplateVariablesPanel', async () => {
    const onInsert = vi.fn()
    renderWithProviders(
      <TemplateVariablesPanel content="name={{SERVER_NAME}}" onInsert={onInsert} />,
    )

    fireEvent.click(screen.getByRole('button', { name: /Variables/i }))
    expect(await screen.findByText('Template Variables')).toBeInTheDocument()
    expect(screen.getByText('Variables in this file:')).toBeInTheDocument()

    // Search for a variable and test no-matches empty message
    const searchInput = screen.getByPlaceholderText('Search variables...')
    fireEvent.change(searchInput, { target: { value: 'SERVER_PORT' } })
    expect(screen.getByText('{{SERVER_PORT}}')).toBeInTheDocument()

    // Copy button inside variable row
    const copyBtns = screen.getAllByRole('button').filter((b) => b.querySelector('.lucide-copy'))
    fireEvent.click(copyBtns[0]!)
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith('{{SERVER_PORT}}')

    // Click row to insert and close popover
    fireEvent.click(screen.getByText('{{SERVER_PORT}}'))
    expect(onInsert).toHaveBeenCalledWith('{{SERVER_PORT}}')

    // Reopen and search for unmatched text
    fireEvent.click(screen.getByRole('button', { name: /Variables/i }))
    fireEvent.change(await screen.findByPlaceholderText('Search variables...'), {
      target: { value: 'nope-no-var' },
    })
    expect(screen.getByText('No variables found')).toBeInTheDocument()
  })

  it('copies snippets and handles clipboard errors in RegistrationTokenPicker', async () => {
    renderWithProviders(
      <RegistrationTokenPicker
        token="reg-tok-123"
        backendUrl={`https://${TEST_PUBLIC_HOST}`}
        defaultFormat="daemonctl"
      />,
    )
    expect(screen.getByText(/daemonctl register --token "reg-tok-123"/)).toBeInTheDocument()

    fireEvent.click(screen.getByLabelText('Copy to clipboard'))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Copied to clipboard')
    })

    vi.mocked(navigator.clipboard.writeText).mockRejectedValueOnce(new Error('denied'))
    fireEvent.click(screen.getByLabelText('Copy to clipboard'))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to copy')
    })
  })

  it('handles TwoFactorVerifyDialog authenticator and backup code flows', async () => {
    const onVerify = vi.fn().mockResolvedValue(undefined)
    renderWithProviders(
      <TwoFactorVerifyDialog
        open
        onOpenChange={vi.fn()}
        username="alex"
        onVerify={onVerify}
        error="Invalid code"
      />,
    )

    expect(await screen.findByText('Invalid code')).toBeInTheDocument()

    // Enter 6-digit code -> auto-submits
    const otpInput = document.querySelector('input[autocomplete="one-time-code"]') as HTMLInputElement
    fireEvent.change(otpInput, { target: { value: '123456' } })
    await waitFor(() => {
      expect(onVerify).toHaveBeenCalledWith('123456')
    })

    // Switch to backup code mode and submit 8-char recovery code
    fireEvent.click(screen.getByRole('button', { name: /Use a backup code instead/i }))
    expect(await screen.findByText(/Recovery mode uses a one-time backup code/i)).toBeInTheDocument()
    const backupInput = document.querySelector('input[autocomplete="one-time-code"]') as HTMLInputElement
    fireEvent.change(backupInput, { target: { value: 'ab12cd34' } })
    fireEvent.click(screen.getByRole('button', { name: /^Verify$/i }))
    await waitFor(() => {
      expect(onVerify).toHaveBeenCalledWith('AB12CD34')
    })
  })

  it('handles UnsavedChangesDialog confirm and cancel, plus ForbiddenState full & compact variants', async () => {
    useUnsavedChangesStore.setState({
      showWarning: true,
      changedCategories: ['General', 'Security'],
      pendingNavigation: '/servers',
    })

    renderWithProviders(<UnsavedChangesDialog />)
    expect(await screen.findByText('Unsaved Changes')).toBeInTheDocument()
    expect(screen.getByText('General, Security')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Discard Changes/i }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/servers')

    // ForbiddenState helpers + compact & full variants
    expect(isForbiddenError({ status: 403 })).toBe(true)
    expect(isForbiddenError(null)).toBe(false)
    expect(isNotFoundError({ status: 404 })).toBe(true)
    expect(getRequestIdFromError(null)).toBeUndefined()

    const compactView = renderWithProviders(
      <ForbiddenState compact requestId="REQ-COMPACT" title="Locked" description="Nope" />,
    )
    expect(screen.getByText('REQ-COMPACT')).toBeInTheDocument()
    const compactCopy = compactView.container.querySelectorAll('button')[0]!
    fireEvent.click(compactCopy)
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith('REQ-COMPACT')
    compactView.unmount()

    renderWithProviders(
      <ForbiddenState resource="Nodes" title="Denied" description="No access" />,
    )
    expect(screen.getByText('Nodes')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Dashboard/i }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/dashboard')
  })
})

describe('Docs, Overview, Shell, Layout, and Form helper components', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
      configurable: true,
    })
  })

  it('renders DocsUrl and async DocsCode across variants and language aliases', async () => {
    render(
      <>
        <DocsUrl variant="block">{`https://${TEST_PUBLIC_HOST}:8080/api/v1?x=1#top`}</DocsUrl>
        <DocsUrl variant="inline">not-a-url</DocsUrl>
      </>,
    )
    expect(screen.getByText(TEST_PUBLIC_HOST)).toBeInTheDocument()
    expect(screen.getByText('8080')).toBeInTheDocument()
    expect(screen.getByText('not-a-url')).toBeInTheDocument()

    const envEl = await DocsCode({ code: '\nKEY=VALUE\n', lang: 'env', filename: '.env' })
    const caddyEl = await DocsCode({ code: 'example.com {}', lang: 'caddyfile' })
    const textEl = await DocsCode({ code: 'plain text', lang: 'text' })
    render(
      <>
        {envEl}
        {caddyEl}
        {textEl}
      </>,
    )
    expect(screen.getByText('.env')).toBeInTheDocument()
    expect(screen.getByText('plain text')).toBeInTheDocument()
  })

  it('renders Vantage UI primitives, layout skeleton, navigation helpers, GroupNodeSelector, ProxyRegistrationFields, and ThemeToggle', async () => {
    const onAction = vi.fn()
    renderWithProviders(
      <div>
        <AllocationLedger
          title="Capacity"
          items={[
            { id: 'cpu', label: 'CPU', percent: 95, detail: '95% peak' },
            { id: 'ram', label: 'RAM', percent: 75, detail: '12 / 16 GiB' },
          ]}
        />
        <VigilStrip
          faultCount={1}
          warnCount={1}
          actions={[{ id: 'inspect', target: 'skyblock-02', actionLabel: 'Inspect', onAction }]}
        />
        <StatusMark tone="live" variant="tag" label="Running" />
        <StatusMark tone="fault" variant="tag" label="Crashed" />
        <Tag tone="mono">v1</Tag>
        <Avatar>
          <AvatarImage src="/logo.svg" alt="Aelion" />
          <AvatarFallback>AE</AvatarFallback>
        </Avatar>
        <DropdownMenu defaultOpen modal={false}>
          <DropdownMenuTrigger asChild>
            <ActionButton variant="outline" size="sm">Open menu</ActionButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuLabel>Account</DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuItem>Profile</DropdownMenuItem>
            <DropdownMenuItem variant="destructive">Delete</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <Popover open>
          <PopoverAnchor asChild>
            <span>Anchor</span>
          </PopoverAnchor>
          <PopoverTrigger asChild>
            <ActionButton variant="ghost" size="sm">Popover</ActionButton>
          </PopoverTrigger>
          <PopoverContent>Popover details</PopoverContent>
        </Popover>
        <ContextRail
          title="Rail"
          headerSlot={<span>Rail search</span>}
          sections={[
            {
              id: 's1',
              title: 'Nodes',
              items: [{ id: 'n1', label: 'eu-01', href: '/nodes/n1', icon: Server, active: true }],
            },
          ]}
        />
        <DashboardShellSkeleton />
        <ThemeToggle />
      </div>,
    )

    expect(screen.getByText('95% peak')).toBeInTheDocument()
    expect(screen.getByText('Rail search')).toBeInTheDocument()
    expect(screen.getByText('Popover details')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Inspect/i }))
    expect(onAction).toHaveBeenCalledTimes(1)

    // navigation-config helpers
    expect(navigationSections.length).toBeGreaterThan(0)
    expect(hasPermission(null, null)).toBe(true)
    expect(hasPermission(null, 'servers.read')).toBe(false)
    expect(hasPermission({ role: 'admin' }, 'any.perm')).toBe(true)
    expect(hasPermission({ role: 'user', permissions: ['*'] }, 'any.perm')).toBe(true)
    expect(hasAnyAdminPermission(null)).toBe(false)
    expect(hasAnyAdminPermission({ role: 'admin' })).toBe(true)
    expect(hasAnyAdminPermission({ role: 'user', permissions: ['*'] })).toBe(true)
    expect(hasAnyAdminPermission({ role: 'user', permissions: ['logs.read'] })).toBe(true)
    expect(hasAnyAdminPermission({ role: 'user', permissions: ['servers.read'] })).toBe(false)

    // GroupNodeSelector + ProxyRegistrationFields
    expect(readProxyRegistrationRole('lobby')).toBe('lobby')
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/nodes') {
        return Promise.resolve({ data: { data: [{ id: 'n1', name: 'Node-One' }] } })
      }
      if (url === '/api/servers') {
        return Promise.resolve({
          data: {
            data: [
              { id: 'px-1', name: 'EdgeProxy', software: 'velocity' },
              { id: 's-1', name: 'PaperSrv', software: 'paper' },
            ],
          },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })

    const onNodesChange = vi.fn()
    renderWithProviders(
      <GroupNodeSelector
        value={{ preferredNodes: ['n1'], excludeNodes: [] }}
        onChange={onNodesChange}
      />,
    )
    expect(await screen.findByText('Node-One')).toBeInTheDocument()
    const removeBadgeBtn = screen.getByText('Node-One').parentElement?.querySelector('button')
    fireEvent.click(removeBadgeBtn!)
    expect(onNodesChange).toHaveBeenCalledWith({ preferredNodes: [], excludeNodes: [] })

    renderWithProviders(
      <ProxyRegistrationFields
        value={{ proxyServerId: '', proxyRole: 'backend' }}
        onChange={vi.fn()}
        excludeServerId="px-1"
      />,
    )
    expect(await screen.findByText(/No Velocity\/Bungee servers found yet/i)).toBeInTheDocument()
  })
})
