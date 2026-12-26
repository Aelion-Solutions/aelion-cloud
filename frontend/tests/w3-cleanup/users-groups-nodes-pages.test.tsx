import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { AxiosError } from 'axios'
import { useAuthStore } from '@/stores/auth'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import '../utils/rpc-subscription-mock'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { makeNode, makeServer, testAdmin } from '../utils/fixtures'
import { createFastQueryClient, ensureRadixDomMocks } from '../w2-admin/helpers'
import UsersPage from '@/app/(dashboard)/users/page'
import GroupsPage from '@/app/(dashboard)/groups/page'
import NodesPage from '@/app/(dashboard)/nodes/page'

describe('UsersPage uncovered branches', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({
      user: testAdmin,
      isAuthenticated: true,
      isHydrated: true,
    })
  })

  it('shows permission skeleton when unhydrated, error retry state, and empty state', async () => {
    useAuthStore.setState({ user: null, isAuthenticated: false, isHydrated: false })
    const loadingView = renderWithProviders(<UsersPage />, { queryClient: createFastQueryClient() })
    expect(screen.queryByText('All Users')).not.toBeInTheDocument()
    loadingView.unmount()

    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    let usersFetchCount = 0
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/users') {
        usersFetchCount++
        if (usersFetchCount <= 2) throw new Error('backend down')
        return { data: { data: [] } }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<UsersPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Failed to load users')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Try Again/i }))

    expect(await screen.findByText('No users found')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Add your first user/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
  })

  it('handles Date & Timestamp fields, firstName-only users, dropdown actions, and sidebar actions', async () => {
    const users = [
      {
        id: 'u1',
        username: 'solo',
        email: 'solo@example.com',
        firstName: 'Solo',
        role: 'admin',
        isActive: true,
        lastLogin: new Date('2026-06-24T10:00:00.000Z'),
        createdAt: { seconds: BigInt(1700000000), nanos: 0 },
      },
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/users') return { data: { data: users } }
      if (url === '/api/roles') return { data: { data: [] } }
      return { data: { data: [] } }
    })

    renderWithProviders(<UsersPage />, { queryClient: createFastQueryClient() })
    const userTable = await screen.findByRole('table')
    expect(within(userTable).getByText('Solo')).toBeInTheDocument()

    // Click row to open sidebar, test Edit user and Delete user buttons, then close sidebar
    fireEvent.click(within(userTable).getByText('Solo'))
    expect(screen.getByText('User details')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Edit user/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: /Delete user/i }))
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

    // Open row dropdown menu (MoreVertical button inside table row)
    const row = screen.getByRole('table').querySelectorAll('tbody tr')[0]
    const rowButtons = within(row as HTMLElement).getAllByRole('button')
    fireEvent.pointerDown(rowButtons[rowButtons.length - 1], { button: 0, ctrlKey: false })
    const editItem = await screen.findByRole('menuitem', { name: /^Edit$/i })
    fireEvent.click(editItem)
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(rowButtons[rowButtons.length - 1], { button: 0, ctrlKey: false })
    const deleteItem = await screen.findByRole('menuitem', { name: /^Delete$/i })
    fireEvent.click(deleteItem)
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

    // Close sidebar via X button in toolbar
    const detailsHeading = screen.getByText('User details')
    const closeBtn = within(detailsHeading.parentElement!).getByRole('button')
    fireEvent.click(closeBtn)
    expect(screen.getByText('Select a user to view details')).toBeInTheDocument()
  })
})

describe('GroupsPage and GroupListTableRow uncovered branches', () => {
  const { apiMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    useUIPreferencesStore.setState({ groupsViewMode: 'list' })
  })

  it('handles 403 forbidden, generic load error retry, and empty state', async () => {
    const err403 = new AxiosError('Forbidden', 'ERR_BAD_REQUEST', undefined, undefined, {
      status: 403,
      data: { error: { code: 'FORBIDDEN', requestId: 'req-g1' } },
    } as AxiosError['response'])
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') throw err403
      return { data: { data: [] } }
    })
    const v1 = renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText(/don't have permission to view server groups/i)).toBeInTheDocument()
    v1.unmount()

    let grpCall = 0
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') {
        grpCall++
        if (grpCall === 1) throw new Error('timeout')
        return { data: { data: [] } }
      }
      return { data: { data: [] } }
    })
    renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Failed to load groups')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Retry/i }))
    expect(await screen.findByText('No server groups created')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Create your first group/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
  })

  it('exercises GroupListTableRow actions, draining/paused badges, and card dialogs', async () => {
    const template = {
      id: 'tpl-1',
      name: 'Lobby Template',
      category: 'lobby',
      serverSoftware: 'paper',
      minecraftVersion: '1.21.4',
    }
    const drainingGroup = {
      id: 'grp-1',
      name: 'Lobby Pool',
      description: 'Autoscaled lobby pool',
      mode: 'autoscaled',
      templateId: 'tpl-1',
      template,
      status: 'error',
      scaling: {
        enabled: true,
        minInstances: 1,
        maxInstances: 5,
        capacityDrain: {
          startedAt: '2026-06-24T09:50:00Z',
          targetCount: 0,
        },
        lastScaleEvent: {
          action: 'scale_up_blocked',
          message: 'Insufficient capacity on node-1',
          timestamp: '2026-06-24T10:00:00Z',
        },
      },
      templateSync: {
        status: 'out_of_sync',
        requiredNodeIds: ['node-1'],
        syncedNodes: 0,
        totalNodes: 1,
      },
      servers: [],
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-06-24T10:00:00Z',
    }
    const pausedGroup = {
      id: 'grp-2',
      name: 'Game Pool',
      description: 'Paused pool ready for drain',
      mode: 'autoscaled',
      templateId: 'tpl-1',
      template,
      status: 'paused',
      scaling: {
        enabled: true,
        minInstances: 1,
        maxInstances: 4,
      },
      servers: [],
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-06-24T10:00:00Z',
    }

    const unhealthyServer = makeServer({
      id: 'srv-1',
      groupId: 'grp-1',
      status: 'error',
      liveStatus: 'error',
    })
    const pausedServer = makeServer({
      id: 'srv-2',
      groupId: 'grp-2',
      status: 'running',
      liveStatus: 'running',
    })

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: [drainingGroup, pausedGroup] } }
      if (url === '/api/servers') return { data: { data: [unhealthyServer, pausedServer] } }
      if (url === '/api/templates') return { data: { data: [template] } }
      if (url === '/api/nodes') return { data: { data: [makeNode()] } }
      if (url.includes('/members')) return { data: { data: [] } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: { id: 'grp-1', scaling: { enabled: true } } } })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    const groupTable = await screen.findByRole('table')
    expect(within(groupTable).getByText('Lobby Pool')).toBeInTheDocument()
    expect(within(groupTable).getByText('Draining')).toBeInTheDocument()
    expect(within(groupTable).getByText('Insufficient capacity on node-1')).toBeInTheDocument()

    // Filter with non-matching query then clear filters
    fireEvent.change(screen.getByPlaceholderText('Filter groups'), { target: { value: 'zzzz' } })
    expect(screen.getByText('No groups match your filters')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Clear filters/i })[0])
    expect(within(screen.getByRole('table')).getByText('Lobby Pool')).toBeInTheDocument()

    // Trigger list row dropdown actions on draining group (row 0) and active group (row 1)
    const openMenu = (rowIdx = 0) => {
      const btns = within(screen.getByRole('table')).getAllByRole('button', { name: 'Actions' })
      fireEvent.pointerDown(btns[rowIdx], { button: 0, ctrlKey: false })
    }

    openMenu(0)
    fireEvent.click(await screen.findByRole('menuitem', { name: /View Servers/i }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/servers?groupId=grp-1')

    openMenu(0)
    fireEvent.click(await screen.findByRole('menuitem', { name: /Pause scaling/i }))
    await waitFor(() =>
      expect(apiMocks.put).toHaveBeenCalledWith('/api/groups/grp-1', { status: 'paused' }),
    )

    openMenu(0)
    fireEvent.click(await screen.findByRole('menuitem', { name: /Cancel drain/i }))
    await waitFor(() =>
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-1/drain-capacity/cancel'),
    )

    openMenu(1)
    fireEvent.click(await screen.findByRole('menuitem', { name: /Drain capacity/i }))
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

    openMenu(0)
    fireEvent.click(await screen.findByRole('menuitem', { name: /Members/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    openMenu(0)
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Edit$/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    openMenu(0)
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Delete$/i }))
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })
})

describe('NodesPage and NodeListTableRow uncovered branches', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    useUIPreferencesStore.setState({ nodesViewMode: 'list' })
  })

  it('renders empty and filtered states and triggers all NodeListTableRow dialog actions', async () => {
    const node = makeNode({
      id: 'node-1',
      name: 'Edge-EU',
      hostname: 'edge.example.com',
      location: 'eu-central',
      isConnected: true,
      allocatedResources: { memory: 2048, disk: 10240, cpu: 2 },
      totalResources: { memory: 8192, disk: 102400, cpu: 8 },
    } as Partial<ReturnType<typeof makeNode>>)

    const server = makeServer({
      id: 'srv-1',
      nodeId: 'node-1',
      status: 'running',
      liveStatus: 'running',
    })

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/nodes/node-1/auth')) {
        return { data: { data: { registered: true, isLocked: false } } }
      }
      if (url.startsWith('/api/nodes/node-1/remote-config')) {
        return { data: { data: { config: {}, synced: true } } }
      }
      if (url.startsWith('/api/nodes/node-1/inventory')) {
        return { data: { data: { templates: [], servers: [] } } }
      }
      if (url.startsWith('/api/nodes')) return { data: { data: [node] } }
      if (url.startsWith('/api/servers')) return { data: { data: [server] } }
      return { data: { data: [] } }
    })

    renderWithProviders(<NodesPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Edge-EU')).toBeInTheDocument()

    // Non-matching search -> Clear filters
    fireEvent.change(screen.getByPlaceholderText('Search nodes...'), { target: { value: 'nomatch' } })
    expect(screen.getByText('No nodes match your filters')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Clear filters/i })[0])
    expect(screen.getByText('Edge-EU')).toBeInTheDocument()

    // Open row dropdown menu and trigger each dialog action
    const openRowMenu = () => {
      const row = screen.getByRole('table').querySelectorAll('tbody tr')[0]
      const buttons = within(row as HTMLElement).getAllByRole('button')
      fireEvent.pointerDown(buttons[buttons.length - 1], { button: 0, ctrlKey: false })
    }

    for (const [label, role] of [
      ['View Inventory', 'dialog'],
      ['Resource Limits', 'dialog'],
      ['Remote Config', 'dialog'],
      ['Authentication', 'dialog'],
      ['Edit Node', 'dialog'],
      ['Delete Node', 'alertdialog'],
    ] as const) {
      openRowMenu()
      const item = await screen.findByRole('menuitem', { name: new RegExp(label, 'i') })
      fireEvent.click(item)
      const dialog = await screen.findByRole(role)
      expect(dialog).toBeInTheDocument()
      fireEvent.keyDown(dialog, { key: 'Escape' })
      await waitFor(() => expect(screen.queryByRole(role)).not.toBeInTheDocument())
    }

    // Switch back to card view and open card actions
    fireEvent.click(screen.getByRole('button', { name: 'Grid view' }))
    expect(await screen.findByText('Edge-EU')).toBeInTheDocument()
  })
})
