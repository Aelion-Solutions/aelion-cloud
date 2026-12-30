import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import SetupPage from '@/app/setup/page'
import { WelcomeStep } from '@/app/setup/_components/welcome-step'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks, stubClipboard } from './helpers'

describe('SetupPage wizard & step components', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    vi.spyOn(useRuntimeSettingsStore.getState(), 'initialize').mockResolvedValue()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('redirects to /login when setupRequired is false', async () => {
    apiMocks.get.mockResolvedValueOnce({ data: { data: { setupRequired: false } } })
    renderWithProviders(<SetupPage />)

    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/login')
    })
  })

  it('shows ConnectionStep on network failure, handles 404 retry, and recovers to WelcomeStep', async () => {
    apiMocks.get
      .mockRejectedValueOnce({ code: 'ERR_NETWORK', message: 'Network Error' })
      .mockRejectedValueOnce({ response: { status: 404 } })
      .mockResolvedValueOnce({ data: { data: { setupRequired: true } } })
      .mockResolvedValue({
        data: {
          checks: {
            database: { ok: true },
            redis: { ok: true, detail: 'not configured' },
          },
        },
      })

    renderWithProviders(<SetupPage />)

    expect(await screen.findByRole('heading', { name: 'Panel not ready' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Continue/i })).toBeDisabled()

    // First retry -> 404
    fireEvent.click(screen.getByRole('button', { name: /Retry/i }))
    expect(
      await screen.findByText('Panel reachable but setup endpoint not found'),
    ).toBeInTheDocument()

    // Second retry -> ready
    fireEvent.click(screen.getByRole('button', { name: /Retry/i }))
    expect(
      await screen.findByText('The panel is reachable — continue to start configuration'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))
    expect(await screen.findByRole('heading', { name: 'Environment check' })).toBeInTheDocument()
  })

  it('takes the setup token from the installer link and removes it from the address bar', async () => {
    window.history.replaceState(null, '', '/setup#token=link-token')
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/setup/status') return { data: { data: { setupRequired: true } } }
      if (url === '/api/setup/verify-token') return { data: { success: true, data: { valid: true } } }
      return { data: { checks: { database: { ok: true }, redis: { ok: true }, daemonConnections: { ok: true } } } }
    })
    renderWithProviders(<SetupPage />)

    expect(await screen.findByRole('heading', { name: 'Environment check' })).toBeInTheDocument()
    expect(window.location.hash).toBe('')
    await waitFor(() => expect(screen.getByRole('button', { name: /Continue/i })).not.toBeDisabled())
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))
    expect(await screen.findByLabelText(/Setup token/i)).toHaveValue('link-token')
  })

  it('completes full setup wizard across Welcome, Token, Admin, Branding, URLs, Security, and Complete steps', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const writeText = stubClipboard()

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/setup/status') return { data: { data: { setupRequired: true } } }
      if (url === '/api/health/ready') {
        return {
          data: {
            checks: {
              database: { ok: true },
              redis: { ok: true, detail: 'not configured' },
              daemonConnections: { ok: true, detail: 'no nodes registered' },
            },
          },
        }
      }
      if (url === '/api/setup/verify-token') {
        return { data: { success: true, data: { valid: true } } }
      }
      return { data: { data: {} } }
    })

    apiMocks.post
      .mockRejectedValueOnce({ response: { data: { error: { message: 'Token expired' } } } })
      .mockResolvedValueOnce({
        data: {
          success: true,
          data: {
            admin: {
              username: 'rootadmin',
              email: 'root@example.com',
              password: 'GeneratedSuperPassword20!',
            },
            message: 'Your control plane is ready.',
          },
        },
      })

    renderWithProviders(<SetupPage />)

    // Step 1: Environment check (single owl emblem, zero Welcome greeting)
    expect(await screen.findByRole('heading', { name: 'Environment check' })).toBeInTheDocument()
    expect(screen.getByText('Step 1 of 6')).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Continue/i })).not.toBeDisabled()
    })
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))

    // Step 2: Token
    expect(await screen.findByLabelText('Setup token')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Setup token'), { target: { value: 'setup-tok-123' } })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(400)
    })
    expect(await screen.findByText('Token accepted')).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Continue/i })).not.toBeDisabled()
    })
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))

    // Step 3: Admin (test Back -> Forward, custom password validation, then auto-generated)
    expect(await screen.findByRole('heading', { name: 'Admin account' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Back/i }))
    expect(await screen.findByLabelText('Setup token')).toBeInTheDocument()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(400)
    })
    await waitFor(() => {
      expect(screen.getByRole('button', { name: /Continue/i })).not.toBeDisabled()
    })
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))

    fireEvent.change(await screen.findByLabelText('Username'), { target: { value: 'rootadmin' } })
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'root@example.com' } })

    const customPassSwitch = screen.getByRole('switch')
    fireEvent.click(customPassSwitch)
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'short' } })
    expect(screen.getByRole('button', { name: /Continue/i })).toBeDisabled()

    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'StrongPass123!' } })
    fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'Mismatch123!' } })
    expect(screen.getByText('Passwords do not match')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Continue/i })).toBeDisabled()

    fireEvent.change(screen.getByLabelText('Confirm password'), { target: { value: 'StrongPass123!' } })
    expect(screen.getByRole('button', { name: /Continue/i })).not.toBeDisabled()

    // Toggle back to auto-generated
    fireEvent.click(customPassSwitch)
    expect(screen.getByText('Auto-generated password')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))

    // Step 4: Branding
    expect(await screen.findByRole('heading', { name: 'Branding' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Site name'), { target: { value: '' } })
    expect(screen.getByRole('button', { name: /Continue/i })).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Site name'), { target: { value: 'Aelion Prod' } })
    fireEvent.change(screen.getByLabelText('Description'), { target: { value: 'Prod Cloud' } })
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))

    // Step 5: URLs (public HTTP triggers warning, then HTTPS public URL)
    expect(await screen.findByRole('heading', { name: 'Public panel URL' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Public panel URL'), {
      target: { value: 'http://panel.example.com' },
    })
    expect(screen.getByText(/Cookie login requires HTTPS/i)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Public panel URL'), {
      target: { value: 'https://panel.example.com' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Continue/i }))

    // Step 6: Security
    expect(await screen.findByRole('heading', { name: 'Security' })).toBeInTheDocument()
    const switches = screen.getAllByRole('switch')
    fireEvent.click(switches[0]!)
    fireEvent.click(switches[1]!)
    fireEvent.click(switches[2]!)
    fireEvent.change(screen.getByLabelText(/Session timeout/i), { target: { value: '24' } })
    fireEvent.change(screen.getByLabelText(/Max login attempts/i), { target: { value: '6' } })

    // First submit fails -> toast error
    fireEvent.click(screen.getByRole('button', { name: /Complete setup/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Token expired')
    })

    // Second submit succeeds -> CompleteStep
    fireEvent.click(screen.getByRole('button', { name: /Complete setup/i }))
    expect(await screen.findByRole('heading', { name: 'Setup complete' })).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith('Setup complete')
    expect(screen.getByText('rootadmin')).toBeInTheDocument()
    expect(screen.getByText('root@example.com')).toBeInTheDocument()

    // Reveal & copy password
    const passwordCode = screen.getByText('••••••••••••••••••••').closest('code')!
    const [revealBtn, copyBtn] = passwordCode.querySelectorAll('button')
    fireEvent.click(revealBtn!)
    expect(screen.getByText('GeneratedSuperPassword20!')).toBeInTheDocument()
    fireEvent.click(copyBtn!)
    expect(writeText).toHaveBeenCalledWith('GeneratedSuperPassword20!')

    // Continue to login
    fireEvent.click(screen.getByRole('button', { name: /Continue to login/i }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/login')
  })

  it('exercises WelcomeStep health error, missing payload, and partial degraded checks', async () => {
    const onHealthCheck = vi.fn()
    const onHealthLoading = vi.fn()

    // Missing checks payload
    apiMocks.get.mockResolvedValueOnce({ data: {} })
    const { unmount } = renderWithProviders(
      <WelcomeStep onHealthCheck={onHealthCheck} onHealthLoading={onHealthLoading} />,
    )
    expect(
      await screen.findByText('Health endpoint response missing checks payload'),
    ).toBeInTheDocument()
    expect(onHealthCheck).toHaveBeenCalledWith(false)
    unmount()

    // Error response containing failing database check
    apiMocks.get.mockRejectedValueOnce({
      response: {
        status: 503,
        data: {
          checks: {
            database: { ok: false, detail: 'PG unreachable' },
            redis: { ok: true, detail: 'not configured' },
          },
        },
      },
    })
    const { unmount: unmount2 } = renderWithProviders(
      <WelcomeStep onHealthCheck={onHealthCheck} onHealthLoading={onHealthLoading} />,
    )
    expect(await screen.findByText('Database')).toBeInTheDocument()
    expect(screen.getByText('Missing')).toBeInTheDocument()
    expect(screen.getByText('Not configured')).toBeInTheDocument()
    unmount2()

    // Pure network error without checks
    apiMocks.get.mockRejectedValueOnce(new Error('connection refused'))
    renderWithProviders(
      <WelcomeStep onHealthCheck={onHealthCheck} onHealthLoading={onHealthLoading} />,
    )
    expect(
      await screen.findByText(/Health check failed: Control plane refused the connection/i),
    ).toBeInTheDocument()
  })
})
