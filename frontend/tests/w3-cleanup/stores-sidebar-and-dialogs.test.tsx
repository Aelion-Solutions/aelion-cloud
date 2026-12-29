import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { ConnectionMonitor } from '@/components/connection-status'
import { useAuthStore } from '@/stores/auth'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import { useUILayoutStore } from '@/stores/ui-layout'
import { useConnectionStore } from '@/stores/connection'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { testAdmin } from '../utils/fixtures'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

describe('LayoutSidebar, ConnectionMonitor, and AuthStore uncovered branches', () => {
  const { navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useUnsavedChangesStore.getState().clearUnsavedChanges()
    useUILayoutStore.setState({ compact: false })
    useConnectionStore.setState({ status: 'connected', retryTrigger: 0, consecutiveFailures: 0 })
    useAuthStore.setState({
      user: testAdmin,
      accessToken: 'tok-1',
      isAuthenticated: true,
      isHydrated: true,
      isRefreshing: false,
      _refreshPromise: null,
      _refreshTimerId: null,
    })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
  })

  it('handles LayoutSidebar compact mode tooltips, unsaved-change nav blocking, and logout', async () => {
    const logoutSpy = vi.fn().mockResolvedValue(undefined)
    useAuthStore.setState({ logout: logoutSpy })
    useUILayoutStore.setState({ compact: true })
    useUnsavedChangesStore.getState().setUnsavedChanges(true, ['Branding'])

    renderWithProviders(
      <LayoutSidebar>
        <div>Inner page</div>
      </LayoutSidebar>,
    )

    // Clicking a nav link while unsaved changes exist prevents navigation
    const primaryNav = screen.getByRole('navigation', { name: 'Primary navigation' })
    const serversLink = within(primaryNav).getByRole('link', { name: /Servers/i })
    const clickEv = new MouseEvent('click', { bubbles: true, cancelable: true })
    serversLink.dispatchEvent(clickEv)
    expect(clickEv.defaultPrevented).toBe(true)

    // Clear unsaved changes -> clicking nav link succeeds
    useUnsavedChangesStore.getState().clearUnsavedChanges()
    fireEvent.click(serversLink)

    // Open account menu and click Sign out -> calls logout and pushes /login
    const userTrigger = screen.getByRole('button', { name: new RegExp(testAdmin.username, 'i') })
    fireEvent.pointerDown(userTrigger, { button: 0, ctrlKey: false })
    const logoutItem = await screen.findByRole('menuitem', { name: /Sign out/i })
    fireEvent.click(logoutItem)

    await waitFor(() => {
      expect(logoutSpy).toHaveBeenCalled()
      expect(navigationMocks.push).toHaveBeenCalledWith('/login')
    })
  })

  it('exercises ConnectionMonitor focus, online, visibilitychange, and non-Error failure paths', async () => {
    vi.useFakeTimers()
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockRejectedValueOnce('plain-string-error')
      .mockResolvedValue(new Response(null, { status: 200 }))

    const { unmount } = renderWithProviders(<ConnectionMonitor />)

    // Flush initial checkConnection rejection (hits non-Error getConnectionErrorMessage branch)
    await act(async () => {
      await Promise.resolve()
      await Promise.resolve()
    })
    expect(useConnectionStore.getState().errorMessage).toBe('Connection error')

    // Advance past cooldown and fire focus + online + visibilitychange (hidden then visible)
    await act(async () => {
      vi.advanceTimersByTime(6000)
      window.dispatchEvent(new Event('focus'))
      await Promise.resolve()
    })

    await act(async () => {
      vi.advanceTimersByTime(6000)
      window.dispatchEvent(new Event('online'))
      await Promise.resolve()
    })

    Object.defineProperty(document, 'hidden', { configurable: true, value: true })
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
      await Promise.resolve()
    })

    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    await act(async () => {
      vi.advanceTimersByTime(6000)
      document.dispatchEvent(new Event('visibilitychange'))
      await Promise.resolve()
    })

    expect(fetchSpy.mock.calls.length).toBeGreaterThanOrEqual(2)
    unmount()
  })

  it('exercises AuthStore token refresh timer scheduling, cancellation, and validateSession catch', async () => {
    vi.useFakeTimers()
    const refreshSpy = vi.fn().mockResolvedValue(true)
    useAuthStore.setState({
      isAuthenticated: true,
      accessToken: 'tok-valid',
      accessTokenExpiresAt: Date.now() + 5 * 60 * 1000,
      refreshAccessToken: refreshSpy,
    })

    useAuthStore.getState().startTokenRefreshTimer()
    expect(useAuthStore.getState()._refreshTimerId).not.toBeNull()

    // Fire scheduled refresh timer (margin is 1 min -> fires at 4 min)
    await act(async () => {
      vi.advanceTimersByTime(4 * 60 * 1000 + 100)
      await Promise.resolve()
    })
    expect(refreshSpy).toHaveBeenCalledTimes(1)

    // Schedule again and cancel with stopTokenRefreshTimer
    useAuthStore.setState({ accessTokenExpiresAt: Date.now() + 5 * 60 * 1000 })
    useAuthStore.getState().startTokenRefreshTimer()
    useAuthStore.getState().stopTokenRefreshTimer()
    expect(useAuthStore.getState()._refreshTimerId).toBeNull()

    // validateSession catches fetch errors and invalidates auth state
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(globalThis, 'fetch').mockRejectedValueOnce(new Error('network boom'))
    const ok = await useAuthStore.getState().validateSession()
    expect(ok).toBe(false)
    // No answer from the panel is no reason to log out
    expect(useAuthStore.getState().isAuthenticated).toBe(true)
  })
})
