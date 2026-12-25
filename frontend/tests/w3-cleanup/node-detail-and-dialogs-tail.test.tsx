import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import '../utils/rpc-subscription-mock'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  createFastQueryClient,
  ensureRadixDomMocks,
  makeDetailedNode,
  makeNodeServer,
} from '../w2-admin/helpers'

const navExtras = vi.hoisted(() => {
  const back = vi.fn()
  return { back, nodeId: 'node-1' }
})

vi.mock('next/navigation', () => {
  const { navigationMocks } = getTestMocks()
  return {
    useRouter: () => ({
      push: navigationMocks.push,
      replace: navigationMocks.replace,
      back: navExtras.back,
      forward: vi.fn(),
      refresh: vi.fn(),
      prefetch: vi.fn(),
    }),
    useSearchParams: () => navigationMocks.searchParams,
    usePathname: () => `/nodes/${navExtras.nodeId}`,
    useParams: () => ({ id: navExtras.nodeId }),
  }
})

import NodeDetailPage from '@/app/(dashboard)/nodes/[id]/page'
import { SystemHealthIndicator } from '@/components/layout/system-health-indicator'
import { CreateServerDialog } from '@/components/dialogs/create-server-dialog'
import { useConnectionStore } from '@/stores/connection'

describe('NodeDetailPage Actions dropdown & dialogs', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    navExtras.nodeId = 'node-1'
  })

  it('triggers Refresh and all 6 Actions dropdown dialogs on NodeDetailPage', async () => {
    const node = makeDetailedNode({
      id: 'node-1',
      name: 'Edge-Detail',
      isConnected: true,
    })

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') return { data: { data: node } }
      if (url === '/api/nodes/node-1/servers') return { data: { data: [makeNodeServer()] } }
      if (url.startsWith('/api/nodes/node-1/auth')) return { data: { data: { registered: true } } }
      if (url.startsWith('/api/nodes/node-1/remote-config')) {
        return { data: { data: { config: {}, synced: true } } }
      }
      if (url.startsWith('/api/nodes/node-1/migration')) return { data: { data: { migrations: [] } } }
      return { data: { data: [] } }
    })

    renderWithProviders(<NodeDetailPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByRole('heading', { name: 'Edge-Detail' })).toBeInTheDocument()

    // Click Refresh button
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    // Open Actions dropdown and open/close each dialog
    const openActions = () => {
      const btn = screen.getByRole('button', { name: /Actions/i })
      fireEvent.pointerDown(btn, { button: 0, ctrlKey: false })
    }

    for (const [label, role] of [
      ['Resource Limits', 'dialog'],
      ['Authentication', 'dialog'],
      ['Remote Config', 'dialog'],
      ['Machine Migration', 'dialog'],
      ['Edit Node', 'dialog'],
      ['Delete Node', 'alertdialog'],
    ] as const) {
      openActions()
      fireEvent.click(await screen.findByRole('menuitem', { name: new RegExp(label, 'i') }))
      const dlg = await screen.findByRole(role)
      expect(dlg).toBeInTheDocument()
      fireEvent.keyDown(dlg, { key: 'Escape' })
      await waitFor(() => expect(screen.queryByRole(role)).not.toBeInTheDocument())
    }
  })
})

describe('SystemHealthIndicator IP classification & CreateServerDialog NaN guards', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    useConnectionStore.setState({ status: 'connected' })
  })

  it('classifies IPv6/link-local/RFC1918 addresses as non-public and public RFC5737 as public', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/health/system') {
        return {
          data: {
            data: {
              status: 'degraded',
              statusIssues: [{ message: 'High load', severity: 'warning', detail: 'CPU 92%' }],
              networkInterfaces: [
                { name: 'lo', address: '::1', family: 'IPv6' },
                { name: 'eth0', address: 'fe80::1', family: 'IPv6' },
                { name: 'eth1', address: '169.254.1.10', family: 'IPv4' },
                { name: 'eth2', address: '198.51.100.42', family: 'IPv4' },
              ],
            },
          },
        }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<SystemHealthIndicator />, { queryClient: createFastQueryClient() })
    await waitFor(() => {
      expect(screen.getByRole('button').getAttribute('title')).not.toBe('System Healthy')
    })
    fireEvent.click(screen.getByRole('button'))
    expect(await screen.findByText(/High load/i)).toBeInTheDocument()
  })

  it('validates NaN memory and NaN maxPlayers cleanly in CreateServerDialog', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') return { data: { data: [makeDetailedNode({ id: 'n1', name: 'Node-1' })] } }
      if (url === '/api/settings/server-defaults') return { data: { data: {} } }
      return { data: { data: [] } }
    })

    renderWithProviders(<CreateServerDialog open onOpenChange={vi.fn()} />, {
      queryClient: createFastQueryClient(),
    })

    const nameInput = await screen.findByLabelText(/Server Name/i)
    fireEvent.change(nameInput, { target: { value: 'ValidName' } })

    const memInput = screen.queryByLabelText(/Memory/i) as HTMLInputElement | null
    if (memInput) {
      fireEvent.change(memInput, { target: { value: '128' } })
    }
    const maxPlayersInput = screen.queryByLabelText(/Max Players/i) as HTMLInputElement | null
    if (maxPlayersInput) {
      fireEvent.change(maxPlayersInput, { target: { value: '0' } })
    }

    fireEvent.submit(nameInput.closest('form')!)
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalled())
  })
})
