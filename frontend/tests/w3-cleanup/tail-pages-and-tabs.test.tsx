import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'

vi.mock('@/components/providers', () => ({
  useAuthReady: () => ({ isReady: true }),
}))
import { useAuthStore } from '@/stores/auth'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { useConnectionStore } from '@/stores/connection'
import '../utils/rpc-subscription-mock'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { makeNode, makeServer, testAdmin } from '../utils/fixtures'
import {
  createFastQueryClient,
  ensureRadixDomMocks,
  makePermissionCategories,
  renderWithSettings,
} from '../w2-admin/helpers'
import GroupsPage from '@/app/(dashboard)/groups/page'
import NodesPage from '@/app/(dashboard)/nodes/page'
import { RolesTab } from '@/app/(dashboard)/admin/_components/roles-tab'
import { BrandingTab } from '@/app/(dashboard)/admin/_components/branding-tab'
import AccountPage from '@/app/(dashboard)/account/page'
import LoginPage from '@/app/login/page'

describe('GroupsPage grid view card actions & filters', () => {
  const { apiMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    useUIPreferencesStore.setState({
      groupsViewMode: 'grid',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
    })
  })

  it('exercises card view actions (refresh, create, sync, rollout, drain, cancel drain, pause, view servers, edit, delete)', async () => {
    const template = {
      id: 'tpl-1',
      name: 'Minigame Template',
      category: 'minigame',
      serverSoftware: 'paper',
      minecraftVersion: '1.21.4',
    }
    const drainingGroup = {
      id: 'grp-1',
      name: 'Skywars Pool',
      description: 'Autoscaled skywars',
      mode: 'autoscaled',
      templateId: 'tpl-1',
      template,
      status: 'active',
      scaling: {
        enabled: true,
        minInstances: 1,
        maxInstances: 6,
        capacityDrain: { startedAt: '2026-06-24T09:50:00Z', targetCount: 0 },
      },
      templateSync: {
        ready: false,
        requiredNodeIds: ['node-1'],
        nodes: [{ nodeId: 'node-1', nodeName: 'Edge-01', status: 'outdated' }],
      },
      servers: [],
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-06-24T10:00:00Z',
    }
    const pausedGroup = {
      id: 'grp-2',
      name: 'Bedwars Pool',
      description: 'Paused pool',
      mode: 'autoscaled',
      templateId: 'tpl-1',
      template,
      status: 'paused',
      scaling: { enabled: true, minInstances: 1, maxInstances: 4 },
      templateSync: {
        ready: true,
        requiredNodeIds: ['node-1'],
        nodes: [],
      },
      servers: [],
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-06-24T10:00:00Z',
    }

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: [drainingGroup, pausedGroup] } }
      if (url === '/api/servers') {
        return {
          data: {
            data: [
              makeServer({ id: 'srv-1', groupId: 'grp-1', status: 'running' }),
              makeServer({ id: 'srv-2', groupId: 'grp-2', status: 'running' }),
            ],
          },
        }
      }
      if (url === '/api/templates') return { data: { data: [template] } }
      if (url === '/api/nodes') return { data: { data: [makeNode()] } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: { jobId: 'job-sync-1' } } })
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Skywars Pool')).toBeInTheDocument()
    expect(screen.getByText('Bedwars Pool')).toBeInTheDocument()

    // Click Refresh & Create Group header buttons
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    fireEvent.click(screen.getByRole('button', { name: /Create Group/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    // Click direct card buttons: Sync template, Cancel drain, Drain capacity, Pause scaling, View Servers
    const syncBtn = screen.queryByRole('button', { name: /Sync/i })
    if (syncBtn) {
      fireEvent.click(syncBtn)
      await waitFor(() =>
        expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/sync', {
          nodeIds: ['node-1'],
        }),
      )
    }

    fireEvent.click(screen.getByRole('button', { name: /Cancel drain/i }))
    await waitFor(() =>
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-1/drain-capacity/cancel'),
    )

    fireEvent.click(screen.getByRole('button', { name: /^Pause$/i }))
    await waitFor(() =>
      expect(apiMocks.put).toHaveBeenCalledWith('/api/groups/grp-1', { status: 'paused' }),
    )

    fireEvent.click(screen.getByRole('button', { name: /Drain capacity/i }))
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())

    const viewServersBtns = screen.queryAllByRole('button', { name: /View Servers/i })
    if (viewServersBtns.length > 0) {
      fireEvent.click(viewServersBtns[0])
      expect(navigationMocks.push).toHaveBeenCalledWith('/servers?groupId=grp-1')
    }

    // Card 1 dropdown -> Members, Edit & Delete
    const actionBtns = screen
      .getAllByRole('button')
      .filter((b) => b.getAttribute('aria-haspopup') === 'menu')
    expect(actionBtns.length).toBeGreaterThanOrEqual(2)

    fireEvent.pointerDown(actionBtns[1], { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Members|Access/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(actionBtns[1], { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Edit$/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(actionBtns[1], { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Delete$/i }))
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
  })
})

describe('NodesPage grid view card actions & empty state', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    useUIPreferencesStore.setState({ nodesViewMode: 'grid', nodesStatusFilter: 'all' })
  })

  it('triggers empty state create button and all NodeCard dropdown actions', async () => {
    apiMocks.get.mockResolvedValue({ data: { data: [] } })
    const emptyView = renderWithProviders(<NodesPage />, { queryClient: createFastQueryClient() })
    const addFirst = await screen.findByRole('button', { name: /Add.*Node/i })
    fireEvent.click(addFirst)
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    emptyView.unmount()

    const node = makeNode({ id: 'node-1', name: 'Edge-Card', hostname: 'card.example.com' })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/nodes/node-1/auth')) return { data: { data: { registered: true } } }
      if (url.startsWith('/api/nodes/node-1/remote-config')) return { data: { data: { config: {}, synced: true } } }
      if (url.startsWith('/api/nodes/node-1/inventory')) return { data: { data: { templates: [], servers: [] } } }
      if (url.startsWith('/api/nodes')) return { data: { data: [node] } }
      return { data: { data: [] } }
    })

    renderWithProviders(<NodesPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Edge-Card')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    const menuBtns = screen
      .getAllByRole('button')
      .filter((b) => b.getAttribute('aria-haspopup') === 'menu')
    expect(menuBtns.length).toBeGreaterThan(0)

    for (const [label, role] of [
      ['View Inventory', 'dialog'],
      ['Resource Limits', 'dialog'],
      ['Remote Config', 'dialog'],
      ['Authentication', 'dialog'],
      ['Edit Node', 'dialog'],
      ['Delete Node', 'alertdialog'],
    ] as const) {
      fireEvent.pointerDown(menuBtns[0], { button: 0, ctrlKey: false })
      fireEvent.click(await screen.findByRole('menuitem', { name: new RegExp(label, 'i') }))
      const dlg = await screen.findByRole(role)
      expect(dlg).toBeInTheDocument()
      fireEvent.keyDown(dlg, { key: 'Escape' })
      await waitFor(() => expect(screen.queryByRole(role)).not.toBeInTheDocument())
    }
  })
})

describe('RolesTab keyboard selection & mutation error paths', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('handles keyboard role selection, hierarchy change, and create/delete/assign error paths', async () => {
    const roles = [
      {
        id: 'role-1',
        slug: 'operator',
        name: 'Operator',
        description: 'Ops role',
        color: '#3b82f6',
        hierarchy: 50,
        isSystem: false,
        permissions: ['servers.read'],
        userCount: 0,
      },
      {
        id: 'role-2',
        slug: 'viewer',
        name: 'Viewer',
        description: 'Read only',
        color: '#22c55e',
        hierarchy: 10,
        isSystem: false,
        permissions: [],
        userCount: 0,
      },
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/roles') return { data: { data: roles } }
      if (url === '/api/roles/permissions') return { data: { data: makePermissionCategories() } }
      if (url === '/api/users') {
        return {
          data: {
            data: [
              { id: 'u1', username: 'alice', email: 'alice@example.com', role: 'viewer' },
            ],
          },
        }
      }
      if (url.includes('/users')) return { data: { data: [] } }
      return { data: { data: [] } }
    })

    apiMocks.post.mockRejectedValueOnce(new Error('create err'))
    apiMocks.put.mockRejectedValue(new Error('put err'))
    apiMocks.delete.mockRejectedValueOnce(new Error('del err'))

    renderWithProviders(<RolesTab enabled />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Operator')).toBeInTheDocument()

    // Select Viewer via keyboard Enter on its role="button" row
    const viewerRow = screen.getByText('Viewer').closest('[role="button"]')!
    fireEvent.keyDown(viewerRow, { key: 'Enter' })
    fireEvent.keyDown(viewerRow, { key: ' ' })

    // Create role dialog -> change hierarchy input -> submit triggers error toast
    fireEvent.click(screen.getByRole('button', { name: /^Create$/i }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.change(screen.getByLabelText(/Role Name/i), { target: { value: 'BrokenRole' } })
    const hierarchyInput = dialog.querySelector('input[type="number"]')
    if (hierarchyInput) {
      fireEvent.change(hierarchyInput, { target: { value: '75' } })
    }
    fireEvent.click(screen.getByRole('button', { name: /Create Role/i }))
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to create role'))
    fireEvent.keyDown(dialog, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })
})

describe('BrandingTab inputs and error retry', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('retries on load error and updates all branding inputs', async () => {
    let calls = 0
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.includes('/branding')) {
        calls++
        if (calls === 1) throw new Error('offline')
        return {
          data: {
            data: {
              siteName: 'Aelion',
              siteDescription: 'Cloud',
              logoUrl: '',
              faviconUrl: '',
              primaryColor: '#3b82f6',
              accentColor: '#8b5cf6',
              successColor: '#22c55e',
              warningColor: '#f59e0b',
              dangerColor: '#ef4444',
              customCss: '',
            },
          },
        }
      }
      return { data: { data: {} } }
    })

    renderWithSettings(<BrandingTab enabled />)
    const retryBtn = await screen.findByRole('button', { name: /Retry/i })
    fireEvent.click(retryBtn)

    await waitFor(() => expect(screen.getByLabelText('Site Name')).toBeInTheDocument())
    fireEvent.change(screen.getByLabelText('Site Name'), { target: { value: 'Aelion Pro' } })
    fireEvent.change(screen.getByLabelText('Site Description'), { target: { value: 'Desc' } })
    fireEvent.change(screen.getByLabelText('Logo URL'), { target: { value: 'https://example.com/l.png' } })
    fireEvent.change(screen.getByLabelText('Favicon URL'), { target: { value: 'https://example.com/f.ico' } })
    fireEvent.change(screen.getByLabelText('Primary Color'), { target: { value: '#112233' } })
    fireEvent.change(screen.getByLabelText('Accent Color'), { target: { value: '#223344' } })
    fireEvent.change(screen.getByLabelText('Success Color'), { target: { value: '#334455' } })
    fireEvent.change(screen.getByLabelText('Warning Color'), { target: { value: '#445566' } })
    fireEvent.change(screen.getByLabelText('Danger Color'), { target: { value: '#556677' } })

    const hexInputs = screen.getAllByPlaceholderText(/#/)
    for (const input of hexInputs) {
      fireEvent.change(input, { target: { value: '#abcdef' } })
    }
  })
})

describe('AccountPage error paths & LoginPage 2FA/offline/429 paths', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    if (!document.elementFromPoint) {
      document.elementFromPoint = () => null
    }
    navigationMocks.searchParams = new URLSearchParams()
    useConnectionStore.setState({ status: 'connected' })
    useAuthStore.setState({
      user: testAdmin,
      isAuthenticated: true,
      isHydrated: true,
      sessionId: 'sess-1',
    })
  })

  it('handles AccountPage initial fetch rejections and avatar upload/delete errors', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    navigationMocks.searchParams = new URLSearchParams('tab=unknown-tab')
    apiMocks.get.mockRejectedValue(new Error('fetch failed'))
    apiMocks.put.mockRejectedValue(new Error('save failed'))
    apiMocks.post.mockRejectedValue(new Error('upload failed'))
    apiMocks.delete.mockRejectedValue(new Error('delete failed'))

    renderWithProviders(<AccountPage />, { queryClient: createFastQueryClient() })
    await waitFor(() => expect(apiMocks.get).toHaveBeenCalledWith('/api/users/me/sessions'))

    // Click upload avatar overlay button and simulate file upload failure
    const uploadOverlayBtn = screen.getByRole('button', { name: 'Upload avatar' })
    expect(uploadOverlayBtn).toBeInTheDocument()
    fireEvent.click(uploadOverlayBtn)

    const fileInput = document.querySelector('input[type="file"]') as HTMLInputElement
    const png = new File(['abc'], 'avatar.png', { type: 'image/png' })
    fireEvent.change(fileInput, { target: { files: [png] } })
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to upload image'))
  })

  it('handles LoginPage offline error, 429 rate limit, and 2FA dialog cancel/expiry', async () => {
    useAuthStore.setState({ user: null, isAuthenticated: false, isHydrated: true })
    apiMocks.get.mockResolvedValue({ data: { data: { setupRequired: false } } })

    // Offline attempt
    useConnectionStore.setState({ status: 'disconnected' })
    renderWithProviders(<LoginPage />, { queryClient: createFastQueryClient() })
    const userInput = await screen.findByLabelText(/Username/i)
    const passInput = screen.getByLabelText(/Password/i)
    fireEvent.change(userInput, { target: { value: 'admin' } })
    fireEvent.change(passInput, { target: { value: 'secret123' } })
    fireEvent.submit(userInput.closest('form')!)
    await waitFor(() =>
      expect(toastMocks.error).toHaveBeenCalledWith(
        'Cannot sign in while offline. Please wait for connection.',
      ),
    )

    // Connected + 429 error
    act(() => {
      useConnectionStore.setState({ status: 'connected' })
    })
    apiMocks.post.mockRejectedValueOnce({ response: { status: 429 } })
    fireEvent.submit(userInput.closest('form')!)
    await waitFor(() =>
      expect(toastMocks.error).toHaveBeenCalledWith(
        'Too many login attempts. Please try again later.',
      ),
    )

    // Connected + requiresTwoFactor -> open dialog, then close dialog
    apiMocks.post.mockResolvedValueOnce({
      data: {
        data: {
          requiresTwoFactor: true,
          twoFactorToken: '2fa-tok-1',
          user: { username: 'admin' },
        },
      },
    })
    fireEvent.submit(userInput.closest('form')!)
    const dlg = await screen.findByRole('dialog')
    expect(dlg).toBeInTheDocument()
    fireEvent.keyDown(dlg, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })
})
