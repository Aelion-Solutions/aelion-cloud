import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { AxiosError } from 'axios'
import { useAuthStore } from '@/stores/auth'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { testAdmin } from '../utils/fixtures'
import { createFastQueryClient, ensureRadixDomMocks, makeSystemHealthData } from '../w2-admin/helpers'
import TemplatesPage from '@/app/(dashboard)/templates/page'
import SetupPage from '@/app/setup/page'
import { HealthTab } from '@/app/(dashboard)/admin/_components/health-tab'
import { SettingsProvider, useSettingsContext } from '@/app/(dashboard)/admin/_components/settings-context'

describe('TemplatesPage uncovered branches', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
  })

  it('handles 403 forbidden, generic error retry, empty state, and card actions', async () => {
    const err403 = new AxiosError('Forbidden', 'ERR_BAD_REQUEST', undefined, undefined, {
      status: 403,
      data: { error: { code: 'FORBIDDEN', requestId: 'req-t1' } },
    } as AxiosError['response'])
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') throw err403
      return { data: { data: [] } }
    })
    const v1 = renderWithProviders(<TemplatesPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText(/don't have permission to view server templates/i)).toBeInTheDocument()
    v1.unmount()

    let tplCall = 0
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') {
        tplCall++
        if (tplCall === 1) throw new Error('network fail')
        return { data: { data: [] } }
      }
      return { data: { data: [] } }
    })
    const v2 = renderWithProviders(<TemplatesPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Failed to load templates')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Retry/i }))
    expect(await screen.findByText('No templates created')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Create your first template/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    v2.unmount()

    const tpl = {
      id: 'tpl-1',
      name: 'Survival Base',
      description: 'Base template',
      category: 'gamemode',
      serverSoftware: 'paper',
      minecraftVersion: '1.21.4',
      defaultMemory: 2048,
      defaultDisk: 10240,
      defaultMaxPlayers: 20,
      fileCount: 0,
      totalSize: 0,
      revision: 3,
      createdAt: '2026-06-24T10:00:00Z',
      updatedAt: '2026-06-24T10:00:00Z',
    }
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') return { data: { data: [tpl] } }
      if (url.includes('/files')) return { data: { data: { files: [] } } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: { syncedNodes: 1, totalNodes: 1 } } })

    renderWithProviders(<TemplatesPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Survival Base')).toBeInTheDocument()
    expect(screen.getByText(/No files uploaded/i)).toBeInTheDocument()

    // Open template dropdown and trigger Edit, Manage Files, Sync, Delete
    const cardHeader = screen.getByText('Survival Base').closest('div')!.parentElement!
    const triggerBtn = cardHeader.querySelector('button')!

    fireEvent.pointerDown(triggerBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Edit$/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(triggerBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Manage Files/i }))
    expect(await screen.findByRole('dialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(triggerBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Sync to Nodes/i }))
    await waitFor(() =>
      expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/sync', { syncAll: true }),
    )

    fireEvent.pointerDown(triggerBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /^Delete$/i }))
    expect(await screen.findByRole('alertdialog')).toBeInTheDocument()
    fireEvent.keyDown(screen.getByRole('alertdialog'), { key: 'Escape' })
  })
})

describe('SetupPage connection error and retry branches', () => {
  const { apiMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('handles 404, 500, network errors, and successful retry redirecting when setup is complete', async () => {
    // 1. Initial 404 lands on connection step
    apiMocks.get.mockRejectedValueOnce({ response: { status: 404 } })
    const v1 = renderWithProviders(<SetupPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText(/Panel reachable but setup endpoint not found/i)).toBeInTheDocument()

    // Retry -> 500 error (panel reachable with status error)
    apiMocks.get.mockRejectedValueOnce({ response: { status: 500 } })
    fireEvent.click(screen.getByRole('button', { name: /^Retry$/i }))
    expect(await screen.findByText(/Panel returned error: 500/i)).toBeInTheDocument()

    // Retry -> network error
    apiMocks.get.mockRejectedValueOnce({ code: 'ERR_NETWORK', message: 'Network Error' })
    fireEvent.click(screen.getByRole('button', { name: /^Retry$/i }))
    expect(await screen.findByText(/The panel is not ready/i)).toBeInTheDocument()

    // Retry -> setupRequired: false -> redirects to /login
    apiMocks.get.mockResolvedValueOnce({ data: { data: { setupRequired: false } } })
    fireEvent.click(screen.getByRole('button', { name: /^Retry$/i }))
    await waitFor(() => expect(navigationMocks.push).toHaveBeenCalledWith('/login'))
    v1.unmount()

    // 2. Initial 500 error falls through to environment check step
    apiMocks.get.mockRejectedValueOnce({ response: { status: 500 } })
    const v2 = renderWithProviders(<SetupPage />, { queryClient: createFastQueryClient() })
    await waitFor(() => expect(screen.getAllByText(/Environment/i).length).toBeGreaterThan(0))
    v2.unmount()
  })
})

describe('HealthTab uncovered branches', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('returns null when disabled, renders status/event badges, offline retry, and cleanup success/error', async () => {
    apiMocks.get.mockResolvedValue({ data: { success: true, data: null } })
    const hidden = render(<HealthTab enabled={false} />)
    expect(hidden.container.firstChild).toBeNull()
    hidden.unmount()

    // Offline notice -> retry -> loads full stats with all badge color tiers
    apiMocks.get
      .mockRejectedValueOnce({ message: 'offline' })
      .mockResolvedValue({
        data: {
          success: true,
          data: {
            period: '24h',
            summary: {
              totalEvents: 20,
              errorEvents: 3,
              warningEvents: 4,
              uniqueClients: 5,
              serverErrors: 1,
              clientErrors: 2,
              errorRate: 15,
              serverErrorRate: 5,
            },
            statusCodeBreakdown: [
              { statusCode: 500, count: 1 },
              { statusCode: 400, count: 1 },
              { statusCode: 301, count: 1 },
              { statusCode: 200, count: 2 },
            ],
            topErrorEndpoints: [
              { endpoint: '/api/a', count: 5 },
            ],
            recentEvents: [
              { id: 'e1', eventType: 'error', endpoint: '/api/a', statusCode: 500, errorMessage: 'boom', duration: 80, timestamp: '2026-06-24T10:00:00Z' },
              { id: 'e2', eventType: 'warning', endpoint: '/api/b', statusCode: 400, errorMessage: 'warn', timestamp: '2026-06-24T10:00:00Z' },
              { id: 'e3', eventType: 'network', endpoint: '/api/c', statusCode: 301, errorMessage: 'net', timestamp: '2026-06-24T10:00:00Z' },
              { id: 'e4', eventType: 'other', endpoint: '/api/d', statusCode: 200, errorMessage: 'ok', timestamp: '2026-06-24T10:00:00Z' },
            ],
            hourlyTrend: [{ hour: '10:00', total: 20, errors: 3 }],
          },
        },
      })

    apiMocks.delete
      .mockResolvedValueOnce({ data: { success: true, data: { deleted: 7 } } })
      .mockRejectedValueOnce(new Error('cleanup failed'))

    renderWithProviders(<HealthTab enabled={true} />)
    const retryBtn = await screen.findByRole('button', { name: /Retry/i })
    fireEvent.click(retryBtn)

    expect(await screen.findByText('boom')).toBeInTheDocument()
    expect(screen.getByText('warn')).toBeInTheDocument()

    // Trigger cleanup dropdown (success, then error)
    const comboboxes = screen.getAllByRole('combobox')
    const cleanupTrigger = comboboxes[comboboxes.length - 1]
    fireEvent.click(cleanupTrigger)
    fireEvent.click(await screen.findByRole('option', { name: 'Older than 7 days' }))
    await waitFor(() => expect(apiMocks.delete).toHaveBeenCalledWith('/api/client-health/cleanup?olderThan=7d'))
    expect(toastMocks.success).toHaveBeenCalledWith('Cleaned up 7 old events')

    fireEvent.click(cleanupTrigger)
    fireEvent.click(await screen.findByRole('option', { name: 'Older than 30 days' }))
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to cleanup events'))
    expect(makeSystemHealthData().status).toBe('healthy')
  })
})

describe('SettingsProvider uncovered branches', () => {
  const { apiMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.put.mockResolvedValue({ data: { success: true } })
  })

  it('merges all 5 categories on saveAll, blocks beforeunload when dirty, and confirms/cancels navigation', async () => {
    let ctxRef: ReturnType<typeof useSettingsContext> | null = null
    function Probe() {
      ctxRef = useSettingsContext()
      return <div data-testid="dirty">{String(ctxRef.isDirty)}</div>
    }

    renderWithProviders(
      <SettingsProvider>
        <Probe />
      </SettingsProvider>,
      { queryClient: createFastQueryClient() },
    )

    act(() => {
      ctxRef!.updateSettings('branding', { siteName: 'Aelion New' })
      ctxRef!.updateSettings('mail', { enabled: true })
      ctxRef!.updateSettings('security', { maxLoginAttempts: 8 })
      ctxRef!.updateSettings('serverDefaults', { defaultMemory: 4096 })
      ctxRef!.updateSettings('nodes', { keyRotationDays: 60 })
    })
    expect(screen.getByTestId('dirty')).toHaveTextContent('true')

    // Trigger beforeunload while dirty
    const unloadEvent = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(unloadEvent)
    expect(unloadEvent.defaultPrevented).toBe(true)

    // Test navigation guard -> cancel, then guard -> confirm
    act(() => {
      expect(ctxRef!.tryNavigate('/servers')).toBe(false)
    })
    expect(ctxRef!.showUnsavedWarning).toBe(true)
    act(() => {
      ctxRef!.cancelNavigation()
    })
    expect(ctxRef!.showUnsavedWarning).toBe(false)

    act(() => {
      expect(ctxRef!.tryNavigate('/nodes')).toBe(false)
    })
    act(() => {
      ctxRef!.confirmNavigation()
    })
    expect(navigationMocks.push).toHaveBeenCalledWith('/nodes')

    // Mark all 5 categories dirty again and saveAllSettings
    act(() => {
      ctxRef!.updateSettings('branding', { siteName: 'Saved Name' })
      ctxRef!.updateSettings('mail', { enabled: false })
      ctxRef!.updateSettings('security', { maxLoginAttempts: 6 })
      ctxRef!.updateSettings('serverDefaults', { defaultMemory: 2048 })
      ctxRef!.updateSettings('nodes', { keyRotationDays: 30 })
    })
    await act(async () => {
      await ctxRef!.saveAllSettings()
    })
    expect(apiMocks.put).toHaveBeenCalledTimes(5)
    expect(screen.getByTestId('dirty')).toHaveTextContent('false')
  })
})
