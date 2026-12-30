import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import SetupPage from '@/app/setup/page'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks, stubClipboard } from './helpers'

const HEALTHY = {
  database: { ok: true },
  redis: { ok: true },
  daemonConnections: { ok: true, detail: 'no nodes registered' },
}

describe('SetupPage', () => {
  const { apiMocks, navigationMocks } = getTestMocks()

  function mockPanel({ health = async () => ({ data: { checks: HEALTHY } }) as unknown } = {}) {
    apiMocks.get.mockImplementation(
      async (url: string, config?: { headers?: Record<string, string> }) => {
        if (url === '/api/setup/status') return { data: { data: { setupRequired: true } } }
        if (url === '/api/health/ready') return health()
        if (url === '/api/setup/verify-token') {
          const valid = config?.headers?.['X-Setup-Token'] === 'good-token'
          return { data: { success: true, data: { valid } } }
        }
        return { data: { data: {} } }
      },
    )
  }

  const continueButton = () => screen.getByRole('button', { name: 'Continue' })
  const type = (label: string, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } })

  async function openAccountStep() {
    window.history.replaceState(null, '', '/setup#token=good-token')
    renderWithProviders(<SetupPage />)
    await screen.findByRole('heading', { name: 'Create your account' })
  }

  async function openPanelStep() {
    await openAccountStep()
    type('Email', 'root@example.com')
    type('Password', 'StrongPass123!')
    fireEvent.click(continueButton())
    await screen.findByRole('heading', { name: 'Set up your panel' })
  }

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    window.history.replaceState(null, '', '/setup')
    vi.spyOn(useRuntimeSettingsStore.getState(), 'initialize').mockResolvedValue()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('redirects to /login when setup is already done', async () => {
    apiMocks.get.mockResolvedValueOnce({ data: { data: { setupRequired: false } } })
    renderWithProviders(<SetupPage />)
    await waitFor(() => expect(navigationMocks.push).toHaveBeenCalledWith('/login'))
  })

  it('goes on by itself once the panel answers', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    mockPanel()
    apiMocks.get.mockRejectedValueOnce({ code: 'ERR_NETWORK', message: 'Network Error' })
    renderWithProviders(<SetupPage />)

    expect(await screen.findByRole('heading', { name: 'Waiting for the panel' })).toBeInTheDocument()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_100)
    })
    expect(await screen.findByRole('heading', { name: 'Connect to your panel' })).toBeInTheDocument()
  })

  it('treats an error page of a reverse proxy as an offline panel', async () => {
    mockPanel()
    apiMocks.get.mockRejectedValueOnce({ response: { status: 502, data: '<html></html>' } })
    renderWithProviders(<SetupPage />)

    fireEvent.click(await screen.findByRole('button', { name: 'Try again now' }))
    expect(await screen.findByRole('heading', { name: 'Connect to your panel' })).toBeInTheDocument()
  })

  it('stays in the current step when an old status check answers late', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    mockPanel()
    let failLate: (error: unknown) => void = () => undefined
    apiMocks.get
      .mockRejectedValueOnce({ code: 'ERR_NETWORK' })
      .mockImplementationOnce(() => new Promise((_resolve, reject) => (failLate = reject)))
    renderWithProviders(<SetupPage />)
    await screen.findByRole('heading', { name: 'Waiting for the panel' })
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_200)
    })
    await screen.findByRole('heading', { name: 'Connect to your panel' })

    await act(async () => failLate({ code: 'ERR_NETWORK' }))
    expect(screen.getByRole('heading', { name: 'Connect to your panel' })).toBeInTheDocument()
  })

  it('leads to sign-in when the setup was finished without this page noticing', async () => {
    mockPanel()
    await openPanelStep()
    apiMocks.post.mockRejectedValueOnce({ code: 'ERR_NETWORK' })
    apiMocks.get.mockResolvedValueOnce({ data: { data: { setupRequired: false } } })

    fireEvent.click(screen.getByRole('button', { name: 'Finish setup' }))
    expect(await screen.findByText('Setup is already finished')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Go to sign-in' }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/login')
  })

  it('accepts a pasted setup link and refuses a wrong token', async () => {
    mockPanel()
    renderWithProviders(<SetupPage />)
    await screen.findByRole('heading', { name: 'Connect to your panel' })
    expect(continueButton()).toBeDisabled()

    type('Setup token', 'wrong')
    expect(await screen.findByText(/does not belong to this panel/)).toBeInTheDocument()
    expect(continueButton()).toBeDisabled()

    type('Setup token', 'https://panel.example.com/setup#token=good-token')
    expect(await screen.findByText('Token accepted')).toBeInTheDocument()
    expect(screen.getByLabelText('Setup token')).toHaveValue('good-token')
    await waitFor(() => expect(continueButton()).toBeEnabled())
    fireEvent.click(continueButton())
    expect(await screen.findByRole('heading', { name: 'Create your account' })).toBeInTheDocument()
  })

  it('can repeat a token check that failed', async () => {
    mockPanel()
    renderWithProviders(<SetupPage />)
    await screen.findByRole('heading', { name: 'Connect to your panel' })

    const answer = apiMocks.get.getMockImplementation()!
    apiMocks.get.mockImplementation(async (url: string, ...rest: unknown[]) => {
      if (url === '/api/setup/verify-token') throw new Error('network')
      return answer(url, ...rest)
    })
    type('Setup token', 'good-token')
    expect(await screen.findByText(/could not check the token/)).toBeInTheDocument()

    apiMocks.get.mockImplementation(answer)
    fireEvent.click(screen.getByRole('button', { name: 'Check again' }))
    expect(await screen.findByText('Token accepted')).toBeInTheDocument()
  })

  it('skips the first step with the installer link, but only once', async () => {
    mockPanel()
    await openAccountStep()
    expect(window.location.hash).toBe('')

    fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    expect(await screen.findByLabelText('Setup token')).toHaveValue('good-token')
    expect(await screen.findByText('Token accepted')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Connect to your panel' })).toBeInTheDocument()
  })

  it('shows a missing service first and goes on after it is fixed', async () => {
    let checks: unknown = { ...HEALTHY, redis: { ok: false, detail: 'Redis unavailable' } }
    mockPanel({
      health: async () => {
        if (checks !== HEALTHY) throw { response: { status: 503, data: { error: { details: { checks } } } } }
        return { data: { checks } }
      },
    })
    window.history.replaceState(null, '', '/setup#token=good-token')
    renderWithProviders(<SetupPage />)

    expect(await screen.findByText('Start Redis and check REDIS_URL')).toBeInTheDocument()
    expect(screen.getByText('Not reachable')).toBeInTheDocument()
    expect(screen.queryByText('Daemon')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Setup token')).not.toBeInTheDocument()
    expect(continueButton()).toBeDisabled()

    checks = HEALTHY
    await waitFor(() => expect(screen.getByRole('button', { name: 'Check again' })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Check again' }))
    expect(await screen.findByRole('heading', { name: 'Create your account' })).toBeInTheDocument()
  })

  it('explains what is wrong with the account fields', async () => {
    mockPanel()
    await openAccountStep()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()

    fireEvent.click(continueButton())
    expect(screen.getByText('Enter an address like you@example.com')).toBeInTheDocument()
    expect(screen.getByText('Use at least 8 characters')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByLabelText('Email')).toHaveFocus())

    type('Email', 'root@example.com')
    expect(screen.queryByText('Enter an address like you@example.com')).not.toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Create your account' })).toBeInTheDocument()
  })

  it('shows a generated password and can hide it', async () => {
    mockPanel()
    await openAccountStep()

    fireEvent.click(screen.getByRole('button', { name: 'Generate one for me' }))
    const password = screen.getByLabelText<HTMLInputElement>('Password')
    expect(password).toHaveAttribute('type', 'text')
    expect(password.value).toHaveLength(20)

    fireEvent.click(screen.getByRole('button', { name: 'Hide password' }))
    expect(password).toHaveAttribute('type', 'password')
  })

  it('opens the hidden options when one of them is wrong', async () => {
    mockPanel()
    await openPanelStep()
    const more = screen.getByRole('button', { name: 'More options' })
    fireEvent.click(more)
    type('Sign out after (minutes)', '')
    fireEvent.click(more)
    expect(screen.queryByLabelText('Sign out after (minutes)')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Finish setup' }))
    expect(screen.getByText('Enter a number from 1 to 525600')).toBeInTheDocument()
    expect(apiMocks.post).not.toHaveBeenCalled()
  })

  it('finishes the setup, keeps the entries after an error and leads to the nodes', async () => {
    mockPanel()
    const writeText = stubClipboard()
    apiMocks.post
      .mockRejectedValueOnce({ response: { data: { error: { message: 'Database is busy' } } } })
      .mockResolvedValueOnce({
        data: {
          success: true,
          data: {
            admin: { username: 'admin', email: 'root@example.com', password: 'StrongPass123!' },
          },
        },
      })
    await openPanelStep()

    type('Address', 'http://panel.example.com')
    expect(screen.getByText(/requires HTTPS/)).toBeInTheDocument()
    type('Address', 'https://panel.example.com/')
    expect(screen.queryByText(/requires HTTPS/)).not.toBeInTheDocument()
    type('Name', 'My network')
    fireEvent.click(screen.getByRole('switch', { name: 'Require two-factor sign-in' }))

    fireEvent.click(screen.getByRole('button', { name: 'Finish setup' }))
    expect(await screen.findByText('Database is busy')).toBeInTheDocument()
    fireEvent.click(await screen.findByRole('button', { name: 'Finish setup' }))

    expect(await screen.findByRole('heading', { name: 'Your panel is ready' })).toBeInTheDocument()
    expect(apiMocks.post).toHaveBeenLastCalledWith(
      '/api/setup/complete',
      {
        adminUsername: 'admin',
        adminEmail: 'root@example.com',
        adminPassword: 'StrongPass123!',
        currentPassword: 'StrongPass123!',
        siteName: 'My network',
        siteDescription: expect.any(String),
        frontendUrl: 'https://panel.example.com',
        backendUrl: 'https://panel.example.com',
        allowRegistration: false,
        requireEmailVerification: false,
        sessionTimeout: 15,
        maxLoginAttempts: 5,
        twoFactorEnabled: true,
      },
      { headers: { 'X-Setup-Token': 'good-token' } },
    )

    expect(screen.queryByText('StrongPass123!')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Show password' }))
    expect(screen.getByText('StrongPass123!')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Copy password' }))
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('StrongPass123!'))

    fireEvent.click(screen.getByRole('button', { name: 'Sign in and add a node' }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/login?redirect=/nodes')
  })
})
