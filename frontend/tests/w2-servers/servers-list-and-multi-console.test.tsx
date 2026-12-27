import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { QueryClient } from '@tanstack/react-query'
import { ServerStatus } from '@aelion/shared'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { makeServer, testAdmin } from '../utils/fixtures'
import {
  installRadixDomPolyfills,
  makeAxiosHttpError,
} from './helpers'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { buildProxyGroupBuckets } from '@/app/(dashboard)/servers/_components/proxy-group-buckets'

const consoleMocks = vi.hoisted(() => ({
  sendConsoleCommand: vi.fn(),
  streams: [] as Array<{
    serverId: string
    callbacks: {
      onOutput?: (line: { type: string; content: string; timestamp: string }) => void
      onHistory?: (lines: Array<{ type: string; content: string; timestamp: string }>) => void
      onError?: (error: unknown) => void
    }
  }>,
  panelCallbacks: null as {
    onServerStatus?: (data: { serverId: string; status: ServerStatus }) => void
    onServerDeleted?: (serverId: string) => void
  } | null,
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    usePanelSubscription: (_opts: unknown, callbacks: typeof consoleMocks.panelCallbacks) => {
      consoleMocks.panelCallbacks = callbacks
    },
    useConsoleStream: (
      serverId: string,
      callbacks: (typeof consoleMocks.streams)[number]['callbacks'],
    ) => {
      consoleMocks.streams.push({ serverId, callbacks })
    },
    sendConsoleCommand: (...args: unknown[]) => consoleMocks.sendConsoleCommand(...args),
    disconnectRpc: vi.fn(),
  }
})

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>{children}</a>
  ),
}))

vi.mock('@/components/dialogs/create-server-dialog', () => ({
  CreateServerDialog: ({ open }: { open: boolean }) => (open ? <div data-testid="create-srv-dlg">Create Server Dialog</div> : null),
}))
vi.mock('@/components/dialogs/edit-server-dialog', () => ({
  EditServerDialog: ({ open, server }: { open: boolean; server: { name: string } }) =>
    open ? <div data-testid="edit-srv-dlg">Edit {server.name}</div> : null,
}))
vi.mock('@/components/dialogs/delete-server-dialog', () => ({
  DeleteServerDialog: ({ open, server }: { open: boolean; server: { name: string } }) =>
    open ? <div data-testid="delete-srv-dlg">Delete {server.name}</div> : null,
}))
vi.mock('@/components/dialogs/bulk-delete-servers-dialog', () => ({
  BulkDeleteServersDialog: ({
    open,
    servers,
    onDeleted,
  }: {
    open: boolean
    servers: Array<{ id: string; name: string }>
    onDeleted: (ids: string[]) => void
  }) =>
    open ? (
      <div data-testid="bulk-delete-dlg">
        <span>Bulk delete {servers.length}</span>
        <button type="button" onClick={() => onDeleted(servers.map((s) => s.id))}>
          Confirm Bulk Delete
        </button>
      </div>
    ) : null,
}))

import ServersPage from '@/app/(dashboard)/servers/page'
import MultiConsolePage from '@/app/(dashboard)/servers/multi-console/page'

describe('ServersPage deep coverage', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    seedAuthUser(testAdmin)
    installRadixDomPolyfills()
    useUIPreferencesStore.setState({ serversViewMode: 'grouped' })
    navigationMocks.searchParams = new URLSearchParams()
    apiMocks.get.mockReset()
    apiMocks.post.mockReset()
  })

  it('renders 403 forbidden state, generic load error state, and empty servers state', async () => {
    const fastClient = () =>
      new QueryClient({
        defaultOptions: { queries: { retry: false, retryDelay: 0, gcTime: 0 } },
      })

    // 403 Forbidden
    apiMocks.get.mockRejectedValue(makeAxiosHttpError(403, 'Forbidden', 'req-srv-403'))
    const forbiddenView = renderWithProviders(<ServersPage />, { queryClient: fastClient() })
    expect(await screen.findByText(/permission to view servers/i)).toBeInTheDocument()
    forbiddenView.unmount()

    // Generic error + Create dialog button
    apiMocks.get.mockRejectedValue(makeAxiosHttpError(500, 'Backend down'))
    const errorView = renderWithProviders(<ServersPage />, { queryClient: fastClient() })
    expect(await screen.findByText('Failed to load servers')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Create Server/i }))
    expect(screen.getByTestId('create-srv-dlg')).toBeInTheDocument()
    errorView.unmount()

    // Empty state
    apiMocks.get.mockImplementation((url: string) => {
      if (url.startsWith('/api/servers')) return Promise.resolve({ data: { data: [] } })
      if (url.startsWith('/api/groups')) return Promise.resolve({ data: { data: [] } })
      return Promise.resolve({ data: { data: [] } })
    })
    renderWithProviders(<ServersPage />)
    expect(await screen.findByText('No servers found')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Create your first server/i }))
    expect(screen.getByTestId('create-srv-dlg')).toBeInTheDocument()
  })

  it('handles groupId filter, search no-matches + clear filters, expand/collapse, list view select-all, single actions, and bulk partial/full errors', async () => {
    navigationMocks.searchParams = new URLSearchParams('groupId=grp-1')
    apiMocks.get.mockImplementation((url: string) => {
      if (url.startsWith('/api/servers/proxy-relations')) return Promise.resolve({ data: { data: [] } })
      if (url.startsWith('/api/servers')) {
        return Promise.resolve({
          data: {
            data: [
              makeServer({ id: 'srv-1', name: 'Alpha', status: 'running', managementType: 'standalone', groupId: 'grp-1' }),
              makeServer({ id: 'srv-2', name: 'Beta', status: 'stopped', managementType: 'standalone', groupId: 'grp-1' }),
              makeServer({ id: 'srv-3', name: 'Gamma', status: 'crashed', managementType: 'group', groupId: 'grp-1' }),
              makeServer({ id: 'srv-4', name: 'Orphan', status: 'error', managementType: 'standalone', groupId: 'grp-unknown' }),
            ],
          },
        })
      }
      if (url.startsWith('/api/groups')) {
        return Promise.resolve({
          data: { data: [{ id: 'grp-1', name: 'Survival Net' }] },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })

    renderWithProviders(<ServersPage />)

    expect(await screen.findByText(/Showing servers in group/i)).toBeInTheDocument()
    expect(screen.getAllByText('Survival Net').length).toBeGreaterThanOrEqual(1)

    // Search no-match state + Clear filters button
    fireEvent.change(screen.getByPlaceholderText('Filter servers'), {
      target: { value: 'does-not-exist' },
    })
    expect(screen.getByText('No servers match your filters')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Clear filters/i })[0]!)
    expect(navigationMocks.push).toHaveBeenCalledWith('/servers')

    // Collapse All & Expand All
    fireEvent.click(screen.getByRole('button', { name: 'Collapse All' }))
    fireEvent.click(screen.getByRole('button', { name: 'Expand All' }))
    expect(await screen.findByText('Alpha')).toBeInTheDocument()

    // Single row start action failure toast + success toast
    apiMocks.post.mockRejectedValueOnce(new Error('node offline'))
    fireEvent.click(screen.getAllByTitle('Start server')[0]!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Failed to start server'))
    })

    apiMocks.post.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(screen.getAllByTitle('Start server')[0]!)
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Server start initiated')
    })

    // Switch to List view, select all visible, run bulk restart (partial fail) & bulk delete
    fireEvent.click(screen.getByRole('button', { name: /^List$/i }))
    const selectAll = await screen.findByLabelText('Select all visible servers')
    fireEvent.click(selectAll)
    expect(await screen.findByText('3 selected')).toBeInTheDocument()

    // Bulk start: 1 succeeds, 1 fails -> message toast (partial)
    apiMocks.post
      .mockResolvedValueOnce({ data: { success: true } })
      .mockRejectedValueOnce(new Error('fail'))
    fireEvent.click(screen.getByRole('button', { name: /^Start$/i }))
    await waitFor(() => {
      expect(toastMocks.message).toHaveBeenCalled()
    })

    // Bulk restart: all fail -> error toast
    apiMocks.post.mockRejectedValue(new Error('restart failed'))
    fireEvent.click(screen.getByRole('button', { name: /^Restart$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalled()
    })

    // Bulk Delete dialog open + confirm clears deleted ids
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    expect(await screen.findByTestId('bulk-delete-dlg')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Confirm Bulk Delete' }))
    await waitFor(() => {
      expect(screen.queryByText('3 selected')).not.toBeInTheDocument()
    })

    // Select all visible again, then unselect via select-all toggle and test toolbar Clear button
    fireEvent.click(screen.getByLabelText('Select all visible servers'))
    expect(await screen.findByText('3 selected')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Clear$/i }))
    expect(screen.queryByText('3 selected')).not.toBeInTheDocument()

    // Toggle individual group collapsible + row Edit / Delete dropdown menu
    fireEvent.click(screen.getByRole('button', { name: /^Grouped$/i }))
    const groupToggleBtn = screen.getByRole('button', { name: /Survival Net/i })
    fireEvent.click(groupToggleBtn)
    fireEvent.click(groupToggleBtn)

    const rowMenus = Array.from(document.querySelectorAll('button')).filter((b) =>
      b.querySelector('.lucide-ellipsis-vertical'),
    )
    fireEvent.pointerDown(rowMenus[0]!)
    fireEvent.click(rowMenus[0]!)
    fireEvent.click(await screen.findByText('Edit'))
    expect(await screen.findByTestId('edit-srv-dlg')).toBeInTheDocument()

    fireEvent.pointerDown(rowMenus[0]!)
    fireEvent.click(rowMenus[0]!)
    fireEvent.click(await screen.findByText('Delete'))
    expect(await screen.findByTestId('delete-srv-dlg')).toBeInTheDocument()
  })

  it('sorts multiple groups with ungrouped last and caps Multi Console truncation warning when >20 running servers are selected', async () => {
    const manyRunning = Array.from({ length: 22 }, (_, i) =>
      makeServer({
        id: `run-${i + 1}`,
        name: `Run-${String(i + 1).padStart(2, '0')}`,
        status: 'running',
        managementType: 'standalone',
        groupId: i === 0 ? 'g-b' : i === 1 ? 'g-a' : i === 2 ? 'g-missing' : null,
      }),
    )
    apiMocks.get.mockImplementation((url: string) => {
      if (url.startsWith('/api/servers/proxy-relations')) return Promise.resolve({ data: { data: [] } })
      if (url.startsWith('/api/servers')) return Promise.resolve({ data: { data: manyRunning } })
      if (url.startsWith('/api/groups')) {
        return Promise.resolve({
          data: {
            data: [
              { id: 'g-b', name: 'Zulu Group' },
              { id: 'g-a', name: 'Alpha Group' },
            ],
          },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })

    renderWithProviders(<ServersPage />)
    expect(await screen.findByText('Alpha Group')).toBeInTheDocument()
    expect(screen.getByText('Zulu Group')).toBeInTheDocument()
    expect(screen.getByText('Ungrouped Servers')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /^List$/i }))
    fireEvent.click(await screen.findByLabelText('Select all visible servers'))
    expect(await screen.findByText('22 selected')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Multi Console/i }))
    expect(toastMocks.message).toHaveBeenCalledWith(expect.stringContaining('2 over the limit were omitted'))
    expect(navigationMocks.push).toHaveBeenCalledWith(expect.stringMatching(/^\/servers\/multi-console\?ids=/))
  })

  it('computes proxy group buckets for multi-proxy chains and unknown parent names', () => {
    const servers = [
      { id: 'px-a', name: 'ProxyA', software: 'velocity' },
      { id: 'px-b', name: 'ProxyB', software: 'bungeecord' },
      { id: 's-1', name: 'Game1', software: 'paper' },
      { id: 's-2', name: 'Solo', software: 'paper' },
    ]
    const buckets = buildProxyGroupBuckets(servers, [
      { parentId: 'px-a', childId: 's-1', parentName: 'ProxyA' },
      { parentId: 'px-missing', childId: 's-1', parentName: 'GhostProxy' },
    ])
    expect(buckets.some((b) => b.mainProxyId === 'px-a')).toBe(true)
    expect(buckets.some((b) => b.id === '__standalone__')).toBe(true)
  })
})

describe('MultiConsolePage & MultiConsoleContent edge cases', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    consoleMocks.streams = []
    consoleMocks.panelCallbacks = null
    consoleMocks.sendConsoleCommand.mockResolvedValue(undefined)
    navigationMocks.searchParams = new URLSearchParams()
    apiMocks.get.mockReset()
  })

  it('renders empty selection, 403 forbidden, and generic load error states via MultiConsolePage', async () => {
    // 1. No ids selected
    apiMocks.get.mockResolvedValue({ data: { data: [] } })
    const emptyView = renderWithProviders(<MultiConsolePage />)
    expect(await screen.findByText('No servers selected')).toBeInTheDocument()
    emptyView.unmount()

    // 2. 403 Forbidden
    navigationMocks.searchParams = new URLSearchParams('ids=srv-1')
    apiMocks.get.mockRejectedValue(makeAxiosHttpError(403, 'Forbidden', 'req-mc-403'))
    const view403 = renderWithProviders(<MultiConsolePage />)
    expect(await screen.findByText(/permission to view servers/i)).toBeInTheDocument()
    view403.unmount()

    // 3. Generic error + Back to servers button
    apiMocks.get.mockRejectedValue(makeAxiosHttpError(500, 'Down'))
    const errView = renderWithProviders(<MultiConsolePage />)
    expect(await screen.findByText('Failed to load servers')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Back to servers/i }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/servers')
    errView.unmount()
  })

  it('handles truncated ids, missing server badge, stream history/error, clear/auto-scroll, panel updates, and partial/all command failure', async () => {
    // 22 ids triggers MULTI_CONSOLE_MAX_SERVERS (20) truncation toast + includes missing id
    const extraIds = Array.from({ length: 19 }, (_, idx) => `srv-extra-${idx + 4}`)
    navigationMocks.searchParams = new URLSearchParams(
      `ids=${['srv-1', 'srv-2', 'srv-missing', ...extraIds].join(',')}`,
    )
    apiMocks.get.mockResolvedValue({
      data: {
        data: [
          makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', managementType: 'standalone' }),
          makeServer({ id: 'srv-2', name: 'Arena', status: 'running', managementType: 'standalone' }),
        ],
      },
    })

    renderWithProviders(<MultiConsolePage />)

    expect(await screen.findByText('Lobby')).toBeInTheDocument()
    await waitFor(() => {
      expect(toastMocks.message).toHaveBeenCalledWith(expect.stringContaining('Multi Console is limited'))
    })
    expect(screen.getAllByText('gone').length).toBeGreaterThanOrEqual(1)

    // Emit history, warn/error/command/system lines, and stream error
    const lobbyStream = consoleMocks.streams.find((s) => s.serverId === 'srv-1')
    const arenaStream = consoleMocks.streams.find((s) => s.serverId === 'srv-2')
    act(() => {
      lobbyStream?.callbacks.onHistory?.([
        { type: 'warn', content: 'Warn line', timestamp: '2026-06-24T10:00:00.000Z' },
        { type: 'error', content: 'Err line', timestamp: '2026-06-24T10:00:01.000Z' },
        { type: 'command', content: '/help', timestamp: '2026-06-24T10:00:02.000Z' },
        { type: 'system', content: 'Sys line', timestamp: '2026-06-24T10:00:03.000Z' },
      ])
      arenaStream?.callbacks.onError?.(new Error('stream dropped'))
    })
    expect(await screen.findByText('Warn line')).toBeInTheDocument()
    expect(screen.getByText('Err line')).toBeInTheDocument()
    expect(screen.getByText(/1 errors/)).toBeInTheDocument()

    // Toggle auto-scroll and clear messages
    fireEvent.click(screen.getByRole('button', { name: /Auto-scroll/i }))
    expect(screen.getByRole('button', { name: /Manual/i })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Clear$/i }))
    expect(screen.getByText(/Console is empty/i)).toBeInTheDocument()

    // Partial failure on fan-out
    consoleMocks.sendConsoleCommand
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(new Error('arena err'))
    const input = screen.getByLabelText('Console command')
    fireEvent.change(input, { target: { value: 'say test1' } })
    fireEvent.keyDown(input, { key: 'ArrowUp' })
    fireEvent.click(screen.getByRole('button', { name: 'Send command' }))
    await waitFor(() => {
      expect(toastMocks.message).toHaveBeenCalledWith('Sent to 1 · failed 1')
    })

    // All fail on fan-out
    consoleMocks.sendConsoleCommand.mockRejectedValue(new Error('all failed'))
    fireEvent.change(input, { target: { value: 'say test2' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send command' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Command failed on all selected servers')
    })

    // Focus Arena, then delete it via panel subscription -> resets focus to Merged
    fireEvent.click(screen.getByRole('button', { name: /Arena/i }))
    expect(screen.getByText('Focused: Arena')).toBeInTheDocument()
    act(() => {
      consoleMocks.panelCallbacks?.onServerStatus?.({ serverId: 'srv-1', status: ServerStatus.STOPPED })
      consoleMocks.panelCallbacks?.onServerDeleted?.('srv-2')
    })
    await waitFor(() => {
      expect(screen.getByText('Merged console feed')).toBeInTheDocument()
    })
  })
})
