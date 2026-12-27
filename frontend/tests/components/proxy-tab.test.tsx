import { describe, expect, it, vi, beforeEach } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { ServerSoftware } from '@aelion/shared'
import { ProxyTab } from '@/app/(dashboard)/servers/[id]/_components/proxy-tab'
import { getTestMocks } from '../vitest.mocks'

vi.mock('next/link', () => ({
  default: ({ children, href }: { children: React.ReactNode; href: string }) => (
    <a href={href}>{children}</a>
  ),
}))

const { apiMocks, toastMocks } = getTestMocks()

function renderTab(software: ServerSoftware, serverId = 'srv-1') {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <ProxyTab serverId={serverId} software={software} />
    </QueryClientProvider>,
  )
}

describe('ProxyTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('shows backends UI for Velocity', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (String(url).includes('proxy-children')) {
        return {
          data: {
            success: true,
            data: {
              children: [
                {
                  id: 'r1',
                  parentId: 'srv-1',
                  childId: 'paper-1',
                  role: 'lobby',
                  configName: null,
                  registryName: 'Lobby-1',
                  addressOverride: null,
                  address: '10.0.0.1:25565',
                  childName: 'Lobby-1',
                  childStatus: 'running',
                  parentName: 'Proxy',
                  createdAt: '2026-07-25T00:00:00.000Z',
                },
              ],
              occupiedBackends: [],
            },
          },
        }
      }
      return { data: { success: true, data: [] } }
    })

    renderTab(ServerSoftware.VELOCITY)

    await waitFor(() => {
      expect(screen.getByText('Lobby-1')).toBeInTheDocument()
    })
    expect(screen.getByText('Force resync')).toBeInTheDocument()
    expect(screen.getByText('Attach')).toBeInTheDocument()
    expect(screen.queryByText(/Attached backends are pushed to Aelion Aero/i)).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Proxy routing guide/i })).toHaveAttribute(
      'href',
      '/docs/networking',
    )
    expect(screen.queryByText(/Restart required/i)).not.toBeInTheDocument()
  })

  it('warns when live Aero apply fails on resync', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (String(url).includes('proxy-children')) {
        return {
          data: {
            success: true,
            data: { children: [], occupiedBackends: [] },
          },
        }
      }
      return { data: { success: true, data: [] } }
    })
    apiMocks.post.mockResolvedValue({
      data: {
        success: true,
        data: { count: 0, activeCount: 0, aeroApplied: false },
      },
    })

    renderTab(ServerSoftware.VELOCITY)

    await waitFor(() => {
      expect(screen.getByText('Force resync')).toBeInTheDocument()
    })
    fireEvent.click(screen.getByText('Force resync'))
    const confirm = await screen.findByRole('button', { name: 'Force resync' })
    // Dialog action is the second "Force resync" after the toolbar button.
    const buttons = screen.getAllByRole('button', { name: 'Force resync' })
    fireEvent.click(buttons[buttons.length - 1] ?? confirm)

    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(
        expect.stringContaining('Live registry not applied'),
        expect.objectContaining({ duration: 14_000 }),
      )
    })
    expect(toastMocks.success).not.toHaveBeenCalled()
    expect(screen.getByText(/Live backend registry was not applied/i)).toBeInTheDocument()
  })

  it('clears the live-apply warning when serverId changes', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (String(url).includes('proxy-children')) {
        return {
          data: {
            success: true,
            data: { children: [], occupiedBackends: [] },
          },
        }
      }
      return { data: { success: true, data: [] } }
    })
    apiMocks.post.mockResolvedValue({
      data: {
        success: true,
        data: { count: 0, activeCount: 0, aeroApplied: false },
      },
    })

    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const { rerender } = render(
      <QueryClientProvider client={client}>
        <ProxyTab serverId="srv-1" software={ServerSoftware.VELOCITY} />
      </QueryClientProvider>,
    )

    await waitFor(() => {
      expect(screen.getByText('Force resync')).toBeInTheDocument()
    })
    fireEvent.click(screen.getByText('Force resync'))
    const buttons = screen.getAllByRole('button', { name: 'Force resync' })
    fireEvent.click(buttons[buttons.length - 1]!)

    await waitFor(() => {
      expect(screen.getByText(/Live backend registry was not applied/i)).toBeInTheDocument()
    })

    rerender(
      <QueryClientProvider client={client}>
        <ProxyTab serverId="srv-2" software={ServerSoftware.VELOCITY} />
      </QueryClientProvider>,
    )

    await waitFor(() => {
      expect(screen.queryByText(/Live backend registry was not applied/i)).not.toBeInTheDocument()
    })
  })

  it('shows parent proxies for Paper', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        success: true,
        data: [
          {
            id: 'r1',
            parentId: 'px-1',
            childId: 'srv-1',
            role: 'backend',
            configName: 'game',
            addressOverride: null,
            address: '10.0.0.1:25565',
            registryName: 'game',
            childName: 'Paper',
            childStatus: 'running',
            parentName: 'Edge-Proxy',
            createdAt: '2026-07-25T00:00:00.000Z',
          },
        ],
      },
    })

    renderTab(ServerSoftware.PAPER)

    await waitFor(() => {
      expect(screen.getByText('Edge-Proxy')).toBeInTheDocument()
    })
    expect(screen.queryByText(/Detaching restores/i)).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Proxy routing guide/i })).toHaveAttribute(
      'href',
      '/docs/networking',
    )
  })
})
