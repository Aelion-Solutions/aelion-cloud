import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { ApiKeysManagerTab } from '@/app/(dashboard)/admin/_components/api-keys-manager-tab'
import { NodesTab } from '@/app/(dashboard)/admin/_components/nodes-tab'
import { DEFAULT_NODE_AUTH } from '@/app/(dashboard)/admin/_components/types'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  createFastQueryClient,
  ensureRadixDomMocks,
  makePermissionCategories,
  renderWithSettings,
  stubClipboard,
} from './helpers'

const sampleApiKeys = [
  {
    id: 'key-active',
    name: 'CI Deployer',
    keyPrefix: 'ak_live_1111',
    permissions: ['servers.read', 'servers.start', 'nodes.read'],
    userId: 'u-1',
    user: { username: 'admin', email: 'admin@example.com', role: 'admin' },
    createdAt: '2026-06-20T10:00:00.000Z',
    lastUsedAt: '2026-06-24T09:00:00.000Z',
    expiresAt: '2028-06-24T09:00:00.000Z',
    isActive: true,
  },
  {
    id: 'key-expired',
    name: 'Legacy Sync',
    keyPrefix: 'ak_live_2222',
    permissions: [],
    userId: 'u-2',
    user: { username: 'ops', email: 'ops@example.com', role: 'user' },
    createdAt: '2025-01-01T10:00:00.000Z',
    lastUsedAt: null,
    expiresAt: '2025-02-01T10:00:00.000Z',
    isActive: true,
  },
  {
    id: 'key-inactive',
    name: 'Revoked Bot',
    keyPrefix: 'ak_live_3333',
    permissions: ['nodes.read'],
    userId: 'u-3',
    createdAt: '2026-05-01T10:00:00.000Z',
    lastUsedAt: null,
    expiresAt: null,
    isActive: false,
  },
  {
    id: 'key-fresh',
    name: 'Brand New',
    keyPrefix: 'ak_live_4444',
    permissions: ['servers.read'],
    userId: 'u-1',
    user: { username: 'admin', email: 'admin@example.com', role: 'admin' },
    createdAt: '2026-06-24T08:00:00.000Z',
    lastUsedAt: null,
    expiresAt: null,
    isActive: true,
  },
]

describe('Admin ApiKeysManagerTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/users/api-keys') return { data: { data: sampleApiKeys } }
      if (url === '/api/users/me/api-key-permissions') {
        return { data: { data: makePermissionCategories() } }
      }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({
      data: {
        data: {
          id: 'key-created',
          key: 'ak_secret_created_value',
          name: 'Admin Automation',
          permissions: ['servers.read', 'servers.start', 'nodes.read'],
        },
      },
    })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })
  })

  it('lists keys with status badges, filters by search, inspects details, creates, copies, and deletes keys', async () => {
    const writeText = stubClipboard()

    renderWithProviders(<ApiKeysManagerTab enabled />, {
      queryClient: createFastQueryClient(),
    })

    const table = await screen.findByRole('table')
    expect(within(table).getByText('CI Deployer')).toBeInTheDocument()
    expect(within(table).getByText('Legacy Sync')).toBeInTheDocument()
    expect(within(table).getByText('Revoked Bot')).toBeInTheDocument()
    expect(within(table).getByText('Brand New')).toBeInTheDocument()
    expect(within(table).getByText('+1')).toBeInTheDocument()
    expect(within(table).getByText('Inactive')).toBeInTheDocument()
    expect(within(table).getAllByText('Expired').length).toBeGreaterThan(0)
    expect(within(table).getAllByText('Never Used').length).toBeGreaterThan(0)

    // Search filters rows & empty search notice
    const search = screen.getByPlaceholderText(/Search by name, owner, prefix, or permission/i)
    fireEvent.change(search, { target: { value: 'does-not-exist' } })
    expect(screen.getByText('No API keys found matching your search')).toBeInTheDocument()
    fireEvent.change(search, { target: { value: 'CI Deployer' } })
    expect(within(screen.getByRole('table')).getByText('CI Deployer')).toBeInTheDocument()
    expect(within(screen.getByRole('table')).queryByText('Legacy Sync')).not.toBeInTheDocument()
    fireEvent.change(search, { target: { value: '' } })

    // Open details dialog on first row
    const rows = within(screen.getByRole('table')).getAllByRole('row')
    const firstRowBtns = rows[1]!.querySelectorAll('button')
    fireEvent.click(firstRowBtns[0]!)
    expect(await screen.findByText('API Key Details')).toBeInTheDocument()
    expect(screen.getByText('admin (admin@example.com)')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: 'Close' })[0]!)

    // Create Admin API Key -> shows secret banner -> copy & dismiss
    fireEvent.click(screen.getByRole('button', { name: /Create Admin Key/i }))
    expect(await screen.findByText('Create Admin API Key')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Key Name'), { target: { value: 'Admin Automation' } })
    fireEvent.change(screen.getByLabelText('Expiration (optional)'), { target: { value: '2027-01-01' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create key' }))

    expect(await screen.findByText('ak_secret_created_value')).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith('Admin API key created successfully')

    fireEvent.click(screen.getByRole('button', { name: 'Copy key' }))
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('ak_secret_created_value')
      expect(toastMocks.success).toHaveBeenCalledWith('Copied to clipboard')
    })

    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByText('ak_secret_created_value')).not.toBeInTheDocument()

    // Delete API Key (error then success)
    apiMocks.delete.mockRejectedValueOnce(new Error('delete boom'))
    fireEvent.click(firstRowBtns[1]!)
    expect(await screen.findByText('Delete API Key')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete API key')
    })

    fireEvent.click(firstRowBtns[1]!)
    fireEvent.click(await screen.findByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/users/api-keys/key-active')
      expect(toastMocks.success).toHaveBeenCalledWith('API key deleted successfully')
    })
  })
})

describe('Admin NodesTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/settings/category/nodes') return { data: { data: DEFAULT_NODE_AUTH } }
      if (url === '/api/nodes/connections/status') {
        return {
          data: {
            data: {
              connectedNodeIds: ['node-1'],
              connections: [{ nodeId: 'node-1', lastHeartbeat: '2026-06-24T10:00:00.000Z' }],
              totalConnected: 1,
            },
          },
        }
      }
      if (url === '/api/nodes') {
        return {
          data: {
            data: [
              {
                id: 'node-1',
                name: 'Edge-01',
                hostname: 'edge1.example.com',
                location: 'EU-Central',
                isRegistered: true,
                isLocked: false,
                isConnected: true,
              },
              {
                id: 'node-2',
                name: 'Edge-02',
                hostname: 'edge2.example.com',
                isRegistered: true,
                isLocked: true,
                isConnected: false,
              },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
  })

  it('displays node alerts, active connections, updates auth settings, and runs dry-run + confirmed orphan cleanup', async () => {
    apiMocks.post
      .mockResolvedValueOnce({
        data: {
          data: {
            dryRun: true,
            nodeId: null,
            summary: { nodesProcessed: 1, totalFound: 2, totalRemoved: 0, totalFailed: 0 },
            results: [{ nodeId: 'node-1', success: true, found: ['srv-a', 'srv-b'], removed: [], failed: [] }],
          },
        },
      })
      .mockResolvedValueOnce({
        data: {
          data: {
            dryRun: false,
            nodeId: null,
            summary: { nodesProcessed: 1, totalFound: 2, totalRemoved: 2, totalFailed: 1 },
            results: [
              { nodeId: 'node-1', success: false, found: [], removed: [], failed: [], error: 'Permission denied' },
            ],
          },
        },
      })

    renderWithSettings(<NodesTab enabled />)

    expect(await screen.findByText('Registration Settings')).toBeInTheDocument()
    expect(screen.queryByText('RSA authentication flow')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Read daemon auth guide/i })).toHaveAttribute(
      'href',
      '/docs/nodes/daemon',
    )
    expect(screen.getByText(/1 node is currently locked out/i)).toBeInTheDocument()
    expect(screen.getByText(/1 of 2 nodes are not currently connected/i)).toBeInTheDocument()
    expect(screen.getByText('Active Connections')).toBeInTheDocument()
    expect(screen.getByText('Edge-01')).toBeInTheDocument()
    expect(screen.getByText('edge1.example.com · EU-Central')).toBeInTheDocument()
    // Redundant top KPI cards removed and raw CUID is not shown in Active Connections
    expect(screen.queryByText('Total nodes')).not.toBeInTheDocument()
    expect(screen.queryByText('node-1')).not.toBeInTheDocument()

    // Edit settings fields
    fireEvent.change(screen.getByLabelText(/Registration Token Expiry/i), { target: { value: '7200' } })
    fireEvent.change(screen.getByLabelText(/Key Rotation Period/i), { target: { value: '60' } })
    fireEvent.change(screen.getByLabelText(/Max Authentication Failures/i), { target: { value: '8' } })
    fireEvent.change(screen.getByLabelText(/Lockout Duration/i), { target: { value: '1200' } })
    expect(screen.getByLabelText(/Registration Token Expiry/i)).toHaveValue(7200)

    // Dry run orphan cleanup
    fireEvent.click(screen.getByRole('button', { name: /Preview \(Dry Run\)/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/servers/orphans/cleanup', { dryRun: true })
      expect(toastMocks.success).toHaveBeenCalledWith('Preview complete: found 2 orphan directories')
    })
    expect(screen.getByText('Mode: Preview')).toBeInTheDocument()

    // Real cleanup opens ConfirmDialog
    fireEvent.click(screen.getByRole('button', { name: 'Run Cleanup' }))
    expect(await screen.findByText('Run orphan cleanup?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Run cleanup' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/servers/orphans/cleanup', { dryRun: false })
      expect(toastMocks.success).toHaveBeenCalledWith('Cleanup complete: removed 2 orphan directories')
    })
    expect(screen.getByText('Permission denied')).toBeInTheDocument()

    // Error toast on cleanup failure
    apiMocks.post.mockRejectedValueOnce({
      response: { data: { error: { message: 'Daemon timeout' } } },
    })
    fireEvent.click(screen.getByRole('button', { name: /Preview \(Dry Run\)/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(
        'Failed to run orphan cleanup: Request timed out before the server responded',
      )
    })
  })

  it('shows permission alert and backend offline notice when settings fail to load', async () => {
    seedAuthUser(testUser)
    apiMocks.get.mockRejectedValue(new Error('offline'))

    renderWithSettings(<NodesTab enabled />)

    expect(
      await screen.findByText(/You need `servers\.delete` permission to run orphan cleanup/i),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Preview \(Dry Run\)/i })).toBeDisabled()
    expect(screen.getByRole('button', { name: /Retry/i })).toBeInTheDocument()
  })
})
