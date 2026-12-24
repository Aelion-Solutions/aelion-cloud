import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ActivityTab } from '@/app/(dashboard)/servers/[id]/_components/activity-tab'
import { useAuthStore } from '@/stores/auth'
import { renderWithProviders } from '../utils/render'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'

describe('ActivityTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    useAuthStore.setState({
      user: testAdmin,
      isAuthenticated: true,
      isHydrated: true,
    })
  })

  it('shows insufficient permissions state when user lacks both logs.audit and logs.read', () => {
    useAuthStore.setState({
      user: { ...testUser, permissions: [] },
      isAuthenticated: true,
      isHydrated: true,
    })

    renderWithProviders(<ActivityTab serverId="srv-1" />)
    expect(screen.getByText('Insufficient permissions')).toBeInTheDocument()
  })

  it('loads audit logs with pagination, switches to system logs, and reports fetch errors', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/roles') {
        return { data: { data: [] } }
      }
      if (url.startsWith('/api/logs/audit')) {
        return {
          data: {
            data: {
              logs: [
                {
                  id: 'a1',
                  action: 'server.start',
                  resource: 'servers',
                  userId: 'admin-1',
                  details: { port: 25565 },
                  createdAt: '2026-06-24T10:00:00.000Z',
                },
              ],
              total: 30,
            },
          },
        }
      }
      if (url.startsWith('/api/logs/system')) {
        return {
          data: {
            data: {
              logs: [
                {
                  id: 's1',
                  source: 'daemon',
                  level: 'error',
                  message: 'Process exited with code 1',
                  createdAt: '2026-06-24T10:05:00.000Z',
                },
              ],
              total: 1,
            },
          },
        }
      }
      return { data: { data: { logs: [], total: 0 } } }
    })

    renderWithProviders(<ActivityTab serverId="srv-1" />)

    expect(await screen.findByText('server.start')).toBeInTheDocument()
    expect(screen.getByText('Page 1 of 2 (30 total)')).toBeInTheDocument()

    // Go to page 2
    const buttons = screen.getAllByRole('button')
    const nextPageBtn = buttons.at(-1)!
    fireEvent.click(nextPageBtn)
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(expect.stringContaining('offset=25'))
    })

    // Switch to System tab
    fireEvent.mouseDown(screen.getByRole('tab', { name: /^System$/i }))
    fireEvent.click(screen.getByRole('tab', { name: /^System$/i }))
    expect(await screen.findByText('Process exited with code 1')).toBeInTheDocument()

    // Refresh error toast
    apiMocks.get.mockRejectedValueOnce(new Error('network'))
    fireEvent.click(screen.getByRole('button', { name: /Refresh/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to fetch system logs')
    })
  })
})
