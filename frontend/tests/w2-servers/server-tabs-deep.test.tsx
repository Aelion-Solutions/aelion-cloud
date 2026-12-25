import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { ServerSoftware, ServerStatus } from '@aelion/shared'
import '../utils/rpc-subscription-mock'
import { getRpcSubscriptionMocks } from '../utils/rpc-subscription-mock'
import { renderWithProviders } from '../utils/render'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  TEST_PUBLIC_IP,
  installRadixDomPolyfills,
  makeProxyRelation,
} from './helpers'

const extendedApiMocks = vi.hoisted(() => ({
  patch: vi.fn(),
  snapshotApi: {
    getSettings: vi.fn(),
    updateSettings: vi.fn(),
    getSnapshots: vi.fn(),
    createSnapshot: vi.fn(),
    deleteSnapshot: vi.fn(),
    getSnapshotStats: vi.fn(),
    restoreSnapshot: vi.fn(),
  },
}))

vi.mock('@/lib/api', async () => {
  const { getTestMocks: getMocks } = await import('../vitest.mocks')
  const { apiMocks } = getMocks()
  return {
    api: {
      get: apiMocks.get,
      post: apiMocks.post,
      put: apiMocks.put,
      patch: extendedApiMocks.patch,
      delete: apiMocks.delete,
    },
    snapshotApi: extendedApiMocks.snapshotApi,
    getApiErrorMessage: (_e: unknown, fallback: string) => fallback,
  }
})

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>{children}</a>
  ),
}))

vi.mock('@/components/dialogs/restore-snapshot-dialog', () => ({
  RestoreSnapshotDialog: ({
    open,
    snapshotId,
    onSuccess,
  }: {
    open: boolean
    snapshotId: string
    onSuccess?: () => void
  }) =>
    open ? (
      <div data-testid="restore-snapshot-dialog">
        <span>Restore {snapshotId}</span>
        <button type="button" onClick={onSuccess}>Confirm Restore</button>
      </div>
    ) : null,
}))

import { SnapshotsTab } from '@/app/(dashboard)/servers/[id]/_components/snapshots-tab'
import { ProxyTab } from '@/app/(dashboard)/servers/[id]/_components/proxy-tab'
import {
  isRunningOrStarting,
  softwareIsProxy,
  statusBadgeVariant,
} from '@/app/(dashboard)/servers/[id]/_components/proxy-tab-helpers'
import { AccessTab } from '@/app/(dashboard)/servers/[id]/_components/access-tab'
import { MetricsTab } from '@/app/(dashboard)/servers/[id]/_components/metrics-tab'
import { ActivityTab } from '@/app/(dashboard)/servers/[id]/_components/activity-tab'

describe('SnapshotsTab deep interactions', () => {
  const { toastMocks } = getTestMocks()
  const { snapshotApi } = extendedApiMocks

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
    snapshotApi.getSnapshots.mockResolvedValue({
      data: {
        data: [
          {
            id: 'snap-kb',
            timestamp: '2026-06-24T10:00:00.000Z',
            sizeBytes: BigInt(4096),
            status: 'available',
            offsiteStatus: 'pending',
            includeWorlds: true,
          },
          {
            id: 'snap-gb',
            timestamp: '2026-06-23T10:00:00.000Z',
            size: 2 * 1024 * 1024 * 1024,
            status: 'creating',
            offsiteStatus: undefined,
          },
        ],
      },
    })
    snapshotApi.getSettings.mockResolvedValue({
      data: {
        data: {
          scheduleEnabled: false,
          intervalMinutes: 60,
          includeWorlds: true,
          includeLogs: false,
          includeCache: false,
          offsiteEnabled: true,
          offsiteTarget: 's3',
          offsiteConfig: { bucket: 'my-bucket', region: 'eu-central-1' },
        },
      },
    })
    snapshotApi.getSnapshotStats.mockResolvedValue({
      data: { data: { totalSize: 2 * 1024 * 1024 * 1024 + 4096, lastBackup: null } },
    })
  })

  it('opens restore dialog, shows error toasts on failed create/delete/settings, and edits MinIO/S3 offsite settings', async () => {
    snapshotApi.createSnapshot.mockRejectedValueOnce(new Error('disk full'))
    snapshotApi.deleteSnapshot.mockRejectedValueOnce(new Error('locked'))
    snapshotApi.updateSettings.mockRejectedValueOnce(new Error('invalid bucket'))

    renderWithProviders(<SnapshotsTab serverId="srv-1" />)

    expect(await screen.findByText('4.0 KB')).toBeInTheDocument()
    expect(screen.getAllByText('2.0 GB').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('Pending')).toBeInTheDocument()
    expect(screen.getByText('Not configured')).toBeInTheDocument()
    expect(screen.getByText('Never')).toBeInTheDocument()

    // Open Restore dialog and trigger onSuccess
    const rows = screen.getAllByRole('row')
    const firstRowButtons = rows[1]!.querySelectorAll('button')
    fireEvent.click(firstRowButtons[0]!)
    expect(await screen.findByTestId('restore-snapshot-dialog')).toHaveTextContent('Restore snap-kb')
    fireEvent.click(screen.getByRole('button', { name: 'Confirm Restore' }))

    // Create error toast, then close modal
    fireEvent.click(screen.getByRole('button', { name: /^Create$/i }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Failed to create snapshot'))
    })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Cancel$/i }))

    // Delete error toast
    fireEvent.click(firstRowButtons[1]!)
    expect(await screen.findByText('Delete Snapshot?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Failed to delete snapshot'))
    })

    // Schedule tab: disabled summary -> edit -> toggle switches -> Cancel
    const scheduleTab = screen.getByRole('tab', { name: /Schedule/i })
    fireEvent.mouseDown(scheduleTab)
    fireEvent.click(scheduleTab)
    expect(await screen.findByText('Disabled')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Edit schedule/i }))
    const checkboxes = await screen.findAllByRole('checkbox')
    fireEvent.click(checkboxes[0]!)
    // Toggle include checkboxes (Worlds, Logs, Cache)
    const allChecks = screen.getAllByRole('checkbox')
    allChecks.slice(1).forEach((cb) => fireEvent.click(cb))
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))

    // Offsite tab: enabled summary -> Configure -> edit S3 fields -> save failure toast
    const offsiteTab = screen.getByRole('tab', { name: /Offsite/i })
    fireEvent.mouseDown(offsiteTab)
    fireEvent.click(offsiteTab)
    expect(await screen.findByText(/Enabled -/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Configure/i }))

    fireEvent.change(await screen.findByLabelText(/Bucket/i), { target: { value: 'prod-snaps' } })
    fireEvent.change(screen.getByLabelText(/Region/i), { target: { value: 'us-west-2' } })
    fireEvent.change(screen.getByLabelText(/Access key ID/i), { target: { value: 'AKIAEXAMPLE123' } })
    fireEvent.change(screen.getByLabelText(/Secret access key/i), { target: { value: 'dummy-test-value' } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(expect.stringContaining('Failed to update settings'))
    })
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
  })

  it('renders empty snapshots state when list is empty', async () => {
    snapshotApi.getSnapshots.mockResolvedValueOnce({ data: { data: [] } })
    renderWithProviders(<SnapshotsTab serverId="srv-empty" />)
    expect(await screen.findByText('No snapshots yet')).toBeInTheDocument()
  })
})

describe('ProxyTab, RelationEditRow, ProxyParentView, and proxy-tab-helpers', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
    extendedApiMocks.patch.mockReset()
  })

  it('covers softwareIsProxy, statusBadgeVariant, and isRunningOrStarting helpers', () => {
    expect(softwareIsProxy(null as unknown as undefined)).toBe(false)
    expect(softwareIsProxy(undefined)).toBe(false)
    expect(softwareIsProxy(ServerSoftware.VELOCITY)).toBe(true)
    expect(softwareIsProxy('bungeecord')).toBe(true)
    expect(softwareIsProxy('paper')).toBe(false)
    expect(softwareIsProxy('not-a-software')).toBe(false)

    expect(statusBadgeVariant('running')).toBe('default')
    expect(statusBadgeVariant('starting')).toBe('outline')
    expect(statusBadgeVariant('stopping')).toBe('outline')
    expect(statusBadgeVariant('restarting')).toBe('outline')
    expect(statusBadgeVariant('provisioning')).toBe('outline')
    expect(statusBadgeVariant('crashed')).toBe('destructive')
    expect(statusBadgeVariant('error')).toBe('destructive')
    expect(statusBadgeVariant('stopped')).toBe('secondary')

    expect(isRunningOrStarting('running')).toBe(true)
    expect(isRunningOrStarting('starting')).toBe(true)
    expect(isRunningOrStarting('stopped')).toBe(false)
  })

  it('edits relation inline, detaches, resyncs cleanly, and handles legacy array payload & errors', async () => {
    const relation = makeProxyRelation({
      id: 'rel-1',
      parentId: 'px-1',
      childId: 'srv-1',
      childName: 'Lobby-01',
      configName: 'lobby',
      role: 'lobby',
      address: `${TEST_PUBLIC_IP}:25565`,
    })
    apiMocks.get.mockImplementation((url: string) => {
      if (url.includes('proxy-children')) {
        // Legacy array payload shape
        return Promise.resolve({ data: { data: [relation] } })
      }
      if (url === '/api/servers') {
        return Promise.resolve({
          data: {
            data: [
              { id: 'px-1', name: 'Edge', software: 'velocity' },
              { id: 'srv-1', name: 'Lobby-01', software: 'paper' },
              { id: 'srv-2', name: 'Survival', software: 'paper' },
            ],
          },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })

    extendedApiMocks.patch.mockResolvedValueOnce({
      data: { data: { count: 1, activeCount: 1, aeroApplied: true } },
    })
    apiMocks.delete.mockResolvedValueOnce({
      data: { data: { count: 0, activeCount: 0, aeroApplied: true } },
    })
    apiMocks.post.mockRejectedValueOnce(new Error('resync fail'))

    renderWithProviders(<ProxyTab serverId="px-1" software={ServerSoftware.VELOCITY} />)

    const cfgInput = await screen.findByDisplayValue('lobby')
    fireEvent.change(cfgInput, { target: { value: 'main-lobby' } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(extendedApiMocks.patch).toHaveBeenCalledWith(
        '/api/servers/px-1/proxy-children/srv-1',
        { role: 'lobby', configName: 'main-lobby' },
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Backend relation updated')

    // Patch error toast
    extendedApiMocks.patch.mockRejectedValueOnce(new Error('patch fail'))
    fireEvent.change(cfgInput, { target: { value: 'broken' } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update backend')
    })

    // Detach backend
    fireEvent.click(screen.getByRole('button', { name: /^Detach$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/servers/px-1/proxy-children/srv-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Backend detached')

    // Resync error toast
    fireEvent.click(screen.getByRole('button', { name: /Force resync/i }))
    const btns = await screen.findAllByRole('button', { name: /Force resync/i })
    fireEvent.click(btns[btns.length - 1]!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to resync proxy')
    })
  })

  it('detaches from parent proxy view on a backend server and handles detach failure', async () => {
    apiMocks.get.mockResolvedValue({
      data: { data: [makeProxyRelation({ parentId: 'px-1', childId: 'srv-1', parentName: 'Edge-Proxy' })] },
    })
    apiMocks.delete.mockRejectedValueOnce(new Error('detach fail'))

    renderWithProviders(<ProxyTab serverId="srv-1" software={ServerSoftware.PAPER} />)
    expect(await screen.findByText('Edge-Proxy')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /^Detach$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to detach backend')
    })
  })
})

describe('AccessTab, MetricsTab, and ActivityTab deep coverage', () => {
  const { apiMocks, toastMocks } = getTestMocks()
  const rpcMocks = getRpcSubscriptionMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
    resetAuthStore()
    seedAuthUser(testAdmin)
    rpcMocks.lastCallbacks = null
  })

  it('manages members in AccessTab (inherited group, read-only, delete confirmation, error toasts)', async () => {
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/servers/srv-1/members') {
        return Promise.resolve({
          data: {
            data: [
              { id: 'm1', userId: 'u1', level: 'operator', username: 'alice', email: 'alice@example.com' },
            ],
          },
        })
      }
      if (url === '/api/groups/grp-1/members') {
        return Promise.resolve({
          data: {
            data: [
              { id: 'gm1', userId: 'u9', level: 'owner', username: 'grp-lead', email: 'lead@example.com' },
            ],
          },
        })
      }
      if (url === '/api/users') {
        return Promise.resolve({
          data: {
            data: [
              { id: 'u1', username: 'alice', email: 'alice@example.com' },
              { id: 'u2', username: 'bob', email: 'bob@example.com' },
            ],
          },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })

    // Editable view with inherited group
    const editView = renderWithProviders(
      <AccessTab serverId="srv-1" inheritedFromGroup={{ id: 'grp-1', name: 'Core' }} />,
    )

    expect(await screen.findByText('grp-lead')).toBeInTheDocument()
    expect(screen.getByText('alice')).toBeInTheDocument()

    // Select bob in user dropdown, pick operator level, and add (success + error)
    const comboboxes = screen.getAllByRole('combobox')
    fireEvent.click(comboboxes[0]!)
    fireEvent.click(await screen.findByRole('option', { name: 'bob' }))
    fireEvent.click(comboboxes[1]!)
    fireEvent.click(await screen.findByRole('option', { name: 'owner' }))

    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(screen.getByRole('button', { name: /^Add$/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-1/members/u2', { level: 'owner' })
      expect(toastMocks.success).toHaveBeenCalledWith('Member access updated')
    })

    // Update alice's access level in table row (success + error)
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(comboboxes[2]!)
    fireEvent.click(await screen.findByRole('option', { name: 'viewer' }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-1/members/u1', { level: 'viewer' })
      expect(toastMocks.success).toHaveBeenCalledWith('Access level updated')
    })

    apiMocks.put.mockRejectedValueOnce(new Error('update failed'))
    fireEvent.click(comboboxes[2]!)
    fireEvent.click(await screen.findByRole('option', { name: 'owner' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update access level')
    })

    // Click remove trash button -> confirm dialog -> delete (error then success)
    apiMocks.delete.mockRejectedValueOnce(new Error('remove fail'))
    const deleteButtons = screen.getAllByRole('button').filter((b) => b.querySelector('.lucide-trash-2'))
    fireEvent.click(deleteButtons[0]!)
    expect(await screen.findByText('Remove member access?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Remove$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to remove member')
    })

    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(deleteButtons[0]!)
    fireEvent.click(await screen.findByRole('button', { name: /^Remove$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/servers/srv-1/members/u1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Member removed')
    editView.unmount()

    // Autoscaled read-only view with no explicit members
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/servers/srv-1/members') return Promise.resolve({ data: { data: [] } })
      return Promise.resolve({ data: { data: [] } })
    })
    renderWithProviders(
      <AccessTab
        serverId="srv-1"
        inheritedFromGroup={{ id: 'grp-1', name: 'Core' }}
        isAutoscaledManaged
      />,
    )
    expect(await screen.findByText('No explicit members')).toBeInTheDocument()
    expect(screen.getByText(/read-only on autoscaled instances/i)).toBeInTheDocument()
  })

  it('covers MetricsTab stopped boot formats, waiting state, live RPC ring buffer, and memoryMax fallback', async () => {
    // Stopped with sub-second boot duration
    const subSec = renderWithProviders(
      <MetricsTab serverId="srv-1" serverStatus={ServerStatus.STOPPED} allocatedMemoryMb={2048} lastBootDurationMs={650} />,
    )
    expect(screen.getByText(/Last boot: 650 ms/)).toBeInTheDocument()
    subSec.unmount()

    // Stopped with >60s boot duration
    const longBoot = renderWithProviders(
      <MetricsTab serverId="srv-1" serverStatus={ServerStatus.STOPPED} allocatedMemoryMb={2048} lastBootDurationMs={125_000} />,
    )
    expect(screen.getByText(/Last boot:/)).toBeInTheDocument()
    longBoot.unmount()

    // Running with allocatedMemoryMb=0 fallback + initialStats update + live RPC push
    const initial = {
      serverId: 'srv-1',
      cpu: 10,
      memory: 512,
      memoryMax: 2048,
      players: 2,
      uptime: 120,
      timestamp: '2026-06-24T10:00:00.000Z',
    }
    const { rerender } = renderWithProviders(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.RUNNING}
        allocatedMemoryMb={0}
        lastBootDurationMs={4500}
        initialStats={null}
      />,
    )
    expect(screen.getByText('Waiting for metrics')).toBeInTheDocument()

    rerender(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.RUNNING}
        allocatedMemoryMb={0}
        lastBootDurationMs={4500}
        initialStats={initial}
      />,
    )
    expect(await screen.findByText('512 / 2048 MB')).toBeInTheDocument()
    expect(screen.getByText('4.5 s')).toBeInTheDocument()

    // Push live RPC stat (and ignored other serverId)
    act(() => {
      rpcMocks.lastCallbacks?.onServerStats?.({
        ...initial,
        serverId: 'other',
        cpu: 99,
      })
      rpcMocks.lastCallbacks?.onServerStats?.({
        ...initial,
        cpu: 42.3,
        memory: 1024,
        players: 8,
        timestamp: '2026-06-24T10:01:00.000Z',
      })
    })
    expect(await screen.findByText('42.3%')).toBeInTheDocument()
    expect(screen.getByText('1024 / 2048 MB')).toBeInTheDocument()
  })

  it('paginates and handles error toasts in ActivityTab', async () => {
    apiMocks.get.mockImplementation((url: string) => {
      if (url.includes('/api/logs/audit')) {
        return Promise.resolve({
          data: {
            data: {
              logs: [
                {
                  id: 'a1',
                  action: 'server.start',
                  resource: 'servers',
                  userId: 'admin-1',
                  details: { source: 'panel' },
                  createdAt: '2026-06-24T10:00:00.000Z',
                },
              ],
              total: 30,
            },
          },
        })
      }
      if (url.includes('/api/logs/system')) {
        return Promise.reject(new Error('system log error'))
      }
      return Promise.resolve({ data: { data: [] } })
    })

    renderWithProviders(<ActivityTab serverId="srv-1" />)
    expect(await screen.findByText('Page 1 of 2 (30 total)')).toBeInTheDocument()

    // Go to page 2 and back to page 1
    const pageButtons = screen.getAllByRole('button').filter((b) =>
      b.querySelector('.lucide-chevron-right') || b.querySelector('.lucide-chevron-left'),
    )
    fireEvent.click(pageButtons[1]!)
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(expect.stringContaining('offset=25'))
    })
    fireEvent.click(pageButtons[0]!)
    await waitFor(() => {
      expect(screen.getByText('Page 1 of 2 (30 total)')).toBeInTheDocument()
    })

    // Switch to System tab -> triggers fetch error toast
    const systemTab = screen.getByRole('tab', { name: 'System' })
    fireEvent.mouseDown(systemTab)
    fireEvent.click(systemTab)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to fetch system logs')
    })
  })
})
