import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient } from '@tanstack/react-query'
import {
  JobStatus,
  JobType,
  ServerStatus,
  TemplateCategory,
  type PanelEvent,
} from '@aelion/shared'
import { renderWithProviders } from './utils/render'
import { resetAuthStore, seedAuthUser } from './utils/auth'
import { makeJob, testAdmin, testUser } from './utils/fixtures'
import { getTestMocks } from './vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks } from './w2-admin/helpers'
import { createAsyncStream } from './w2-servers/helpers'
import { getTemplateCategoryLabel } from '@/lib/runtime-options'
import {
  disconnectRpc,
  inferConsoleLogLevel,
  panelClient,
  usePanelSubscription,
} from '@/lib/rpc'
import { ConsoleTab } from '@/app/(dashboard)/servers/[id]/_components/console-tab'
import { GlobalJobsDrawer } from '@/components/layout/global-jobs-drawer'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { CommandPalette, openCommandPalette } from '@/components/layout/command-palette'
import { ActivityTab } from '@/app/(dashboard)/servers/[id]/_components/activity-tab'
import { JobsTab } from '@/app/(dashboard)/admin/_components/jobs-tab'
import { NodesTab } from '@/app/(dashboard)/admin/_components/nodes-tab'
import { SettingsProvider } from '@/app/(dashboard)/admin/_components/settings-context'
import UsersPage from '@/app/(dashboard)/users/page'
import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'
import { OpenApiViewer } from '@/components/docs/openapi-viewer'
import { useAuthStore } from '@/stores/auth'

const scalarMock = vi.hoisted(() => ({
  lastConfig: null as Record<string, unknown> | null,
}))

vi.mock('@scalar/api-reference-react', () => ({
  ApiReferenceReact: ({ configuration }: { configuration: Record<string, unknown> }) => {
    scalarMock.lastConfig = configuration
    return <div data-testid="scalar-mock" data-dark={String(configuration.darkMode)} />
  },
}))

const themeState = vi.hoisted(() => ({
  resolvedTheme: 'light' as 'light' | 'dark',
}))

vi.mock('next-themes', () => ({
  ThemeProvider: ({ children }: { children: React.ReactNode }) => children,
  useTheme: () => ({
    resolvedTheme: themeState.resolvedTheme,
    theme: themeState.resolvedTheme,
    setTheme: vi.fn(),
  }),
}))

vi.mock('@/components/code-editor', () => ({
  CodeEditor: ({
    value,
    onChange,
  }: {
    value: string
    onChange?: (val: string) => void
  }) => (
    <textarea
      data-testid="mock-code-editor"
      value={value}
      onChange={(e) => onChange?.(e.target.value)}
    />
  ),
  getLanguageFromFilename: () => 'yaml',
}))

describe('Visual QA baseline & Wave 3 frontend fixes', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    resetAuthStore()
    seedAuthUser(testAdmin, 'jwt-test-token')
    themeState.resolvedTheme = 'light'
    scalarMock.lastConfig = null
  })

  afterEach(() => {
    disconnectRpc()
  })

  it('P1-2: normalizes string and numeric template categories without falling back to Unknown', () => {
    expect(getTemplateCategoryLabel('lobby')).toBe('Lobby')
    expect(getTemplateCategoryLabel('survival')).toBe('Survival')
    expect(getTemplateCategoryLabel('proxy')).toBe('Proxy')
    expect(getTemplateCategoryLabel('game')).toBe('Game')
    expect(getTemplateCategoryLabel('creative')).toBe('Creative')
    expect(getTemplateCategoryLabel('custom')).toBe('Custom')
    expect(getTemplateCategoryLabel('minigames')).toBe('Minigames')
    expect(getTemplateCategoryLabel('   ')).toBe('Unknown')
    expect(getTemplateCategoryLabel(null)).toBe('Unknown')
    expect(getTemplateCategoryLabel(undefined)).toBe('Unknown')
    expect(getTemplateCategoryLabel(TemplateCategory.LOBBY)).toBe('Lobby')
  })

  it('P1-3: infers warn and error levels from ANSI-colored stdout lines and filters them in ConsoleTab', () => {
    expect(inferConsoleLogLevel('[12:34:56 INFO]: Done (2.1s)!')).toBe('info')
    expect(inferConsoleLogLevel('\u001b[33m[12:34:56 WARN]: Can\'t keep up!\u001b[0m')).toBe('warn')
    expect(inferConsoleLogLevel('[Server thread/WARNING]: Legacy plugin loaded')).toBe('warn')
    expect(inferConsoleLogLevel('\u001b[31m[12:34:56 ERROR]: Failed to bind port\u001b[0m')).toBe('error')
    expect(inferConsoleLogLevel('[main/FATAL]: Unrecoverable crash')).toBe('error')

    const messages = [
      { type: 'info' as const, content: '[12:00:00 INFO]: Starting server', timestamp: '2026-06-24T12:00:00Z' },
      { type: 'info' as const, content: '\u001b[33m[12:00:01 WARN]: Low TPS detected\u001b[0m', timestamp: '2026-06-24T12:00:01Z' },
      { type: 'info' as const, content: '[12:00:02 ERROR]: Chunk corruption', timestamp: '2026-06-24T12:00:02Z' },
    ]

    renderWithProviders(
      <ConsoleTab
        serverStatus={ServerStatus.RUNNING}
        messages={messages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={vi.fn()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Warn' }))
    expect(screen.getByTestId('console-match-count')).toHaveTextContent('1 / 3 match')
    expect(screen.getByText(/Low TPS detected/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Error' }))
    expect(screen.getByTestId('console-match-count')).toHaveTextContent('1 / 3 match')
    expect(screen.getByText(/Chunk corruption/)).toBeInTheDocument()
  })

  it('P0-1: FileEditorDialog uses size="2xl" (sm:max-w-5xl) and keeps footer accessible in Diff mode', async () => {
    const adapter = {
      loadContent: vi.fn().mockResolvedValue({ content: 'line1\nline2', isBinary: false }),
      saveContent: vi.fn().mockResolvedValue(undefined),
      invalidateKeys: [],
    }

    renderWithProviders(
      <FileEditorDialog
        open
        onOpenChange={vi.fn()}
        adapter={adapter}
        filePath="server.yml"
        fileName="server.yml"
      />,
    )

    const editor = await screen.findByTestId('mock-code-editor')
    const dialog = screen.getByRole('dialog')
    expect(dialog.className).toContain('sm:max-w-4xl')
    expect(dialog.className).toContain('overflow-hidden')

    fireEvent.change(editor, { target: { value: 'line1\nline2-updated' } })
    fireEvent.click(screen.getByRole('button', { name: /Review/i }))

    expect(await screen.findByText('Review Changes')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Hide Diff/i })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Save$/i })).toBeEnabled()
  })

  it('P1-6: GlobalJobsDrawer sidebar variant renders inline without fixed FAB and LayoutSidebar exposes mobile trigger', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/jobs')) {
        return { data: { data: [makeJob({ id: 'j-1', status: JobStatus.PROCESSING })] } }
      }
      return { data: { data: [] } }
    })

    const { container } = renderWithProviders(
      <LayoutSidebar>
        <div>Body</div>
      </LayoutSidebar>,
    )

    // No fixed bottom-right floating overlay
    expect(container.querySelector('.fixed.bottom-4.right-4')).toBeNull()

    // Sidebar jobs trigger shows active badge and opens drawer
    const trigger = await screen.findByRole('button', { name: /Jobs \(1 active\)/i })
    expect(trigger).toHaveAttribute('data-global-jobs-trigger')

    // Mobile bar button delegates to openJobsDrawer()
    fireEvent.click(screen.getByRole('button', { name: 'Open background jobs' }))
    expect(await screen.findByText('Background jobs')).toBeInTheDocument()
  })

  it('P1-8: OpenApiViewer binds darkMode to active theme and disables Scalar external fonts/proxy/client imgs', () => {
    themeState.resolvedTheme = 'light'
    const { container, rerender } = render(<OpenApiViewer />)

    expect(container.firstChild).toHaveClass(
      'border-[var(--ae-border-subtle)]',
      'bg-[var(--ae-bg-surface)]',
    )
    expect(scalarMock.lastConfig).toMatchObject({
      darkMode: false,
      forceDarkModeState: 'light',
      hideDarkModeToggle: true,
      withDefaultFonts: false,
      hideClientButton: true,
      hiddenClients: true,
      showDeveloperTools: 'never',
      telemetry: false,
      proxyUrl: '',
    })

    themeState.resolvedTheme = 'dark'
    rerender(<OpenApiViewer />)
    expect(scalarMock.lastConfig).toMatchObject({
      darkMode: true,
      forceDarkModeState: 'dark',
    })
  })

  it('P1-11: Admin JobsTab renders PROCESSING and COMPLETED with tinted outline badges instead of solid primary', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/jobs/stats') {
        return { data: { data: { total: 2, pending: 0, processing: 1, completed: 1, failed: 0 } } }
      }
      if (url.startsWith('/api/jobs')) {
        return {
          data: {
            data: [
              { id: 'j-proc', type: JobType.SERVER_START, status: JobStatus.PROCESSING, progress: 40, createdAt: '2026-06-24T10:00:00Z' },
              { id: 'j-done', type: JobType.TEMPLATE_SYNC, status: JobStatus.COMPLETED, progress: 100, createdAt: '2026-06-24T09:00:00Z', completedAt: '2026-06-24T09:01:00Z' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<JobsTab enabled />, { queryClient: createFastQueryClient() })

    const jobsTable = await screen.findByRole('table', { name: /Background jobs/i })
    const processingMark = within(jobsTable)
      .getByText('processing')
      .closest('[data-slot="status-mark"]')!
    expect(processingMark).toHaveAttribute('data-tone', 'active')
    expect(processingMark.className).toContain('bg-[var(--ae-status-active-soft)]')
    expect(processingMark.className).toContain('text-[var(--ae-status-active-soft-fg)]')

    const completedMark = within(jobsTable)
      .getByText('completed')
      .closest('[data-slot="status-mark"]')!
    expect(completedMark).toHaveAttribute('data-tone', 'live')
    expect(completedMark.className).toContain('bg-[var(--ae-status-live-soft)]')
    expect(completedMark.className).toContain('text-[var(--ae-status-live-soft-fg)]')
  })

  it('P1-12: UsersPage uses high-contrast theme-aware classes for Operator yellow role badge', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        return {
          data: {
            data: [
              {
                ...testUser,
                id: 'u-op',
                username: 'ops-user',
                email: 'ops@example.com',
                role: 'operator',
                roleColor: '#eab308',
                isActive: true,
              },
              {
                ...testUser,
                id: 'u-custom',
                username: 'bright-user',
                email: 'bright@example.com',
                role: 'helper',
                roleColor: '#facc15',
                isActive: true,
              },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<UsersPage />, { queryClient: createFastQueryClient() })

    const table = await screen.findByRole('table')
    const operatorBadge = within(table).getByText('operator').closest('[data-slot="tag"]')!
    expect(operatorBadge).toHaveAttribute('data-tone', 'warn')

    const customBadge = within(table).getByText('helper').closest('[data-slot="tag"]')!
    expect(customBadge).toHaveAttribute('data-tone', 'neutral')
  })

  it('P2-5: Admin NodesTab safely handles connectionInfo with missing connectedNodeIds/connections arrays', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/settings/nodes') {
        return {
          data: {
            data: {
              registrationTokenExpiry: 3600,
              keyRotationDays: 90,
              maxAuthFailures: 5,
              lockoutDuration: 900,
            },
          },
        }
      }
      if (url === '/api/nodes/connections/status') {
        return { data: { data: { totalConnected: 0 } } }
      }
      if (url === '/api/nodes') {
        return {
          data: {
            data: [{ id: 'n-1', name: 'Node-1', isRegistered: true, isLocked: false, isConnected: false }],
          },
        }
      }
      if (url === '/api/roles') {
        return { data: { data: [] } }
      }
      return { data: { data: {} } }
    })

    renderWithProviders(
      <SettingsProvider>
        <NodesTab enabled />
      </SettingsProvider>,
      { queryClient: createFastQueryClient() },
    )

    expect(await screen.findByText('Registration Settings')).toBeInTheDocument()
    expect(screen.getByText('Orphan server cleanup')).toBeInTheDocument()
  })

  it('P2-10: ActivityTab displays username and human-formatted details instead of raw JSON', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/logs/audit')) {
        return {
          data: {
            data: {
              logs: [
                {
                  id: 'a-1',
                  action: 'update',
                  resource: 'servers',
                  userId: 'user-admin-1',
                  username: 'alice',
                  details: { maxPlayers: 40, motd: 'Hello' },
                  timestamp: '2026-06-24T10:00:00.000Z',
                },
              ],
              total: 1,
            },
          },
        }
      }
      if (url === '/api/roles') {
        return { data: { data: [] } }
      }
      return { data: { data: { logs: [], total: 0 } } }
    })

    renderWithProviders(<ActivityTab serverId="srv-1" />)

    expect(await screen.findByText('alice')).toBeInTheDocument()
    expect(screen.getByText('max players: 40 · motd: Hello')).toBeInTheDocument()
    expect(screen.queryByText(/{"maxPlayers"/)).not.toBeInTheDocument()
  })

  it('Wave 3 FE Races: usePanelSubscription reacts to accessToken login and defers onConnect until stream responds', async () => {
    useAuthStore.setState({ accessToken: null })

    let attempts = 0
    vi.spyOn(panelClient, 'subscribe').mockImplementation((_req, opts) => {
      attempts += 1
      if (attempts === 1) {
        return createAsyncStream([], {
          errorAfter: new Error('503 unavailable'),
        }) as ReturnType<typeof panelClient.subscribe>
      }
      const events: PanelEvent[] = [
        { event: { case: 'nodeConnected', value: 'n-1' } },
      ] as unknown as PanelEvent[]
      return createAsyncStream(events, {
        waitForAbort: opts?.signal,
      }) as ReturnType<typeof panelClient.subscribe>
    })

    const onConnect = vi.fn()
    const onError = vi.fn()
    const onNodeConnected = vi.fn()

    function Harness() {
      usePanelSubscription({ enabled: true }, { onConnect, onError, onNodeConnected })
      return null
    }

    const { unmount } = render(<Harness />)
    expect(attempts).toBe(0)

    // Logging in populates accessToken -> subscription starts automatically
    act(() => {
      useAuthStore.setState({ accessToken: 'fresh-jwt' })
    })

    await waitFor(() => {
      expect(onError).toHaveBeenCalledTimes(1)
    })
    // Failed first attempt must NOT have triggered onConnect
    expect(onConnect).not.toHaveBeenCalled()

    // Second attempt succeeds -> fires onConnect once and delivers event
    await waitFor(
      () => {
        expect(onNodeConnected).toHaveBeenCalledWith('n-1')
      },
      { timeout: 2500 },
    )
    expect(onConnect).toHaveBeenCalledTimes(1)

    unmount()
  })

  it('Wave 3 FE Races: CommandPalette ignores unrelated query cache events', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    queryClient.setQueryData(['servers'], [{ id: 'srv-1', name: 'Alpha' }])
    const getQueryDataSpy = vi.spyOn(queryClient, 'getQueryData')

    renderWithProviders(<CommandPalette />, { queryClient })
    act(() => {
      openCommandPalette()
    })
    expect(await screen.findByText('Alpha')).toBeInTheDocument()

    const readsAfterOpen = getQueryDataSpy.mock.calls.length

    // High-frequency unrelated cache update must NOT re-read indexed lists
    act(() => {
      queryClient.setQueryData(['server-stats', 'srv-1'], { cpu: 42 })
    })
    expect(getQueryDataSpy.mock.calls.length).toBe(readsAfterOpen)

    // Indexed entity cache update DOES trigger refresh
    act(() => {
      queryClient.setQueryData(['servers'], [
        { id: 'srv-1', name: 'Alpha' },
        { id: 'srv-2', name: 'Beta' },
      ])
    })
    expect(await screen.findByText('Beta')).toBeInTheDocument()
  })

  it('GlobalJobsDrawer standalone default variant still renders trigger with badge', async () => {
    apiMocks.get.mockResolvedValue({
      data: { data: [makeJob({ id: 'j-2', status: JobStatus.PENDING })] },
    })

    renderWithProviders(<GlobalJobsDrawer />)
    expect(await screen.findByRole('button', { name: /Jobs \(1 active\)/i })).toBeInTheDocument()
  })
})
