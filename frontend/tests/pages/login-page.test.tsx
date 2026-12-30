import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import { renderWithProviders } from '../utils/render'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'

vi.mock('@/components/providers', () => ({
  useAuthReady: () => ({ isReady: true }),
}))

vi.mock('next/image', () => ({
  default: (props: Record<string, unknown>) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img alt={String(props.alt ?? '')} src={String(props.src ?? '')} />
  ),
}))

import LoginPage from '@/app/login/page'

describe('LoginPage', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    document.elementFromPoint = vi.fn(() => null)
    navigationMocks.searchParams = new URLSearchParams()
    useAuthStore.setState({
      user: null,
      accessToken: null,
      sessionId: null,
      accessTokenExpiresAt: null,
      refreshTokenExpiresAt: null,
      isAuthenticated: false,
      isHydrated: true,
      requiresTwoFactorSetup: false,
    })
    useConnectionStore.setState({
      status: 'connected',
      consecutiveFailures: 0,
      errorMessage: null,
    })
    apiMocks.get.mockResolvedValue({ data: { data: { setupRequired: false } } })
  })

  it('redirects to /setup when setupRequired is true', async () => {
    apiMocks.get.mockResolvedValueOnce({ data: { data: { setupRequired: true } } })
    renderWithProviders(<LoginPage />)

    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/setup')
    })
  })

  it('signs in with credentials and redirects to target route, and handles 429 & auth errors', async () => {
    navigationMocks.searchParams = new URLSearchParams('redirect=/servers&reason=session_expired')
    apiMocks.post
      .mockRejectedValueOnce({ response: { status: 429, data: { error: { message: 'Slow down' } } } })
      .mockRejectedValueOnce({ response: { status: 401, data: { error: { message: 'Bad password' } } } })
      .mockResolvedValueOnce({
        data: {
          data: {
            user: testUser,
            accessToken: 'tok-1',
            expiresAt: new Date(Date.now() + 900_000).toISOString(),
            refreshExpiresAt: new Date(Date.now() + 3600_000).toISOString(),
            sessionId: 'sess-1',
          },
        },
      })

    renderWithProviders(<LoginPage />)

    expect(await screen.findByText('Session expired')).toBeInTheDocument()
    expect(screen.getByText('Servers')).toBeInTheDocument()

    const userInput = screen.getByLabelText(/Username or email/i)
    const passInput = screen.getByLabelText(/^Password$/i)
    fireEvent.change(userInput, { target: { value: 'tester' } })
    fireEvent.change(passInput, { target: { value: 'wrong' } })

    // Toggle password visibility
    const toggleBtn = passInput.parentElement?.querySelector('button') as HTMLButtonElement
    fireEvent.click(toggleBtn)
    expect(passInput).toHaveAttribute('type', 'text')

    // 429 error
    fireEvent.click(screen.getByRole('button', { name: /Sign In/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(
        'Too many login attempts. Please try again later.',
      )
    })

    // 401 error
    fireEvent.click(screen.getByRole('button', { name: /Sign In/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Bad password')
    })

    // Successful sign-in
    fireEvent.change(passInput, { target: { value: 'Correct123!' } })
    fireEvent.click(screen.getByRole('button', { name: /Sign In/i }))

    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Signed in')
      expect(navigationMocks.push).toHaveBeenCalledWith('/servers')
    })
  })

  it('handles offline state, unauthorized/forbidden banners, recovery key dialog, and 2FA setup redirect', async () => {
    useConnectionStore.setState({ status: 'disconnected' })
    const { unmount } = renderWithProviders(<LoginPage />)
    expect(await screen.findByText('Server unavailable')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Offline/i })).toBeDisabled()
    unmount()

    // Enforced 2FA setup redirect
    useConnectionStore.setState({ status: 'connected' })
    navigationMocks.searchParams = new URLSearchParams('reason=unauthorized')
    apiMocks.post.mockResolvedValueOnce({
      data: {
        data: {
          user: testAdmin,
          accessToken: 'tok-2',
          requiresTwoFactorSetup: true,
        },
      },
    })

    const { unmount: unmount2 } = renderWithProviders(<LoginPage />)
    expect(await screen.findByText('Authentication required')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Username or email/i), { target: { value: 'admin' } })
    fireEvent.change(screen.getByLabelText(/^Password$/i), { target: { value: 'Pass123!' } })
    fireEvent.click(screen.getByRole('button', { name: /Sign in/i }))

    await waitFor(() => {
      expect(toastMocks.warning).toHaveBeenCalledWith('Two-factor authentication is required')
      expect(navigationMocks.push).toHaveBeenCalledWith('/account?tab=security&setup2fa=true')
    })
    unmount2()

    // First admin login with recovery key shows RecoveryKeyDialog
    useAuthStore.setState({ isAuthenticated: false, user: null, accessToken: null })
    navigationMocks.searchParams = new URLSearchParams('reason=forbidden')
    apiMocks.post.mockResolvedValueOnce({
      data: {
        data: {
          user: testAdmin,
          accessToken: 'tok-3',
          recoveryKey: 'REC-KEY-9999',
        },
      },
    })

    renderWithProviders(<LoginPage />)
    expect(await screen.findByText('Access denied')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Username or email/i), { target: { value: 'admin' } })
    fireEvent.change(screen.getByLabelText(/^Password$/i), { target: { value: 'Pass123!' } })
    fireEvent.click(screen.getByRole('button', { name: /Sign in/i }))

    expect(await screen.findByText('Save Your Recovery Key')).toBeInTheDocument()
  })

  it('lets an account without an authenticator app set one up when two-factor is required', async () => {
    document.elementFromPoint = vi.fn(() => null)
    let answerVerify: (response: unknown) => void = () => {}
    apiMocks.post
      .mockResolvedValueOnce({
        data: {
          data: {
            requiresTwoFactor: true,
            requiresTwoFactorSetup: true,
            twoFactorToken: '',
            setupToken: 'enroll-tok',
          },
        },
      })
      .mockResolvedValueOnce({
        data: {
          data: {
            secret: 'JBSWY3DPEHPK3PXP',
            qrCodeUrl: 'data:image/png;base64,AAA',
            backupCodes: ['CODE-1111'],
          },
        },
      })
      .mockReturnValueOnce(
        new Promise((resolve) => {
          answerVerify = resolve
        }),
      )

    renderWithProviders(<LoginPage />)
    fireEvent.change(await screen.findByLabelText(/Username or email/i), { target: { value: 'admin' } })
    fireEvent.change(screen.getByLabelText(/^Password$/i), { target: { value: 'Pass123!' } })
    fireEvent.click(screen.getByRole('button', { name: /Sign in/i }))

    fireEvent.click(await screen.findByRole('button', { name: 'Continue Setup' }))
    expect(await screen.findByText('Verify Your Authenticator')).toBeInTheDocument()
    fireEvent.change(document.querySelector('input[autocomplete="one-time-code"]')!, {
      target: { value: '123456' },
    })
    await waitFor(() => expect(apiMocks.post).toHaveBeenCalledTimes(3))

    // Closing while the code is checked must not lose the codes that are shown only once.
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' })
    expect(screen.getByText('Verify Your Authenticator')).toBeInTheDocument()
    await act(async () => {
      answerVerify({
        data: { data: { user: testAdmin, accessToken: 'tok', sessionId: 's', recoveryKey: 'KEY-1' } },
      })
    })
    fireEvent.click(await screen.findByRole('button', { name: /Saved My Codes/i }))

    const bearer = { headers: { Authorization: 'Bearer enroll-tok' } }
    expect(apiMocks.post).toHaveBeenCalledWith('/api/2fa/setup', undefined, bearer)
    expect(apiMocks.post).toHaveBeenCalledWith('/api/2fa/verify', { code: '123456' }, bearer)
    expect(await screen.findByText('Save Your Recovery Key')).toBeInTheDocument()
    expect(useAuthStore.getState().accessToken).toBe('tok')
  })

  it('opens 2FA verify dialog when requiresTwoFactor is returned', async () => {
    apiMocks.post
      .mockResolvedValueOnce({
        data: {
          data: {
            requiresTwoFactor: true,
            twoFactorToken: '2fa-tok',
            user: { username: 'admin' },
          },
        },
      })
      .mockResolvedValueOnce({
        data: {
          data: {
            user: testAdmin,
            accessToken: 'tok-2fa',
            sessionId: 'sess-2fa',
          },
        },
      })

    renderWithProviders(<LoginPage />)
    expect(await screen.findByRole('button', { name: /Sign In/i })).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText(/Username or email/i), { target: { value: 'admin' } })
    fireEvent.change(screen.getByLabelText(/^Password$/i), { target: { value: 'Pass123!' } })
    fireEvent.click(screen.getByRole('button', { name: /Sign In/i }))

    await waitFor(() => {
      expect(document.querySelector('input[autocomplete="one-time-code"]')).not.toBeNull()
    })

    const otpInput = document.querySelector('input[autocomplete="one-time-code"]') as HTMLInputElement
    fireEvent.change(otpInput, { target: { value: '654321' } })

    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/dashboard')
    })
  })
})
