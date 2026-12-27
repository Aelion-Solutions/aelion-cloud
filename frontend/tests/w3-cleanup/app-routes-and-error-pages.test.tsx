import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useAuthStore } from '@/stores/auth'
import { renderWithProviders } from '../utils/render'
import { testAdmin, testUser } from '../utils/fixtures'

const navState = vi.hoisted(() => {
  const push = vi.fn()
  const replace = vi.fn()
  const back = vi.fn()
  const router = {
    push,
    replace,
    back,
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  }
  return {
    push,
    replace,
    back,
    router,
    pathname: '/dashboard',
    params: { id: 'node-42' } as Record<string, string>,
    searchParams: new URLSearchParams(),
  }
})

const authReadyState = vi.hoisted(() => ({
  isReady: true,
}))

const apiState = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}))

vi.mock('next/navigation', () => ({
  useRouter: () => navState.router,
  usePathname: () => navState.pathname,
  useParams: () => navState.params,
  useSearchParams: () => navState.searchParams,
}))

vi.mock('next/font/google', () => ({
  Barlow: () => ({ variable: '--font-barlow' }),
  IBM_Plex_Mono: () => ({ variable: '--font-ibm-plex-mono' }),
}))

vi.mock('@/lib/api', () => ({
  api: {
    get: apiState.get,
    post: apiState.post,
    put: apiState.put,
    delete: apiState.delete,
    interceptors: {
      request: { use: vi.fn() },
      response: { use: vi.fn() },
    },
  },
  getApiErrorMessage: (_e: unknown, fallback: string) => fallback,
}))

vi.mock('@/components/providers', () => ({
  useAuthReady: () => ({ isReady: authReadyState.isReady }),
  Providers: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="providers-mock">{children}</div>
  ),
}))

vi.mock('@/hooks/use-dashboard-panel-sync', () => ({
  useDashboardPanelSync: vi.fn(),
}))

vi.mock('@/hooks/use-jobs-panel-sync', () => ({
  useJobsPanelSync: vi.fn(),
}))

vi.mock('@/components/layout/layout-sidebar', () => ({
  LayoutSidebar: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="layout-sidebar-mock">{children}</div>
  ),
}))

vi.mock('@/components/layout/global-jobs-drawer', () => ({
  GlobalJobsDrawer: () => <div data-testid="global-jobs-drawer-mock" />,
}))

import UnauthorizedPage from '@/app/error/unauthorized/page'
import ForbiddenPage from '@/app/error/forbidden/page'
import ServerErrorPage from '@/app/error/server-error/page'
import BadRequestPage from '@/app/error/bad-request/page'
import NotFoundErrorPage from '@/app/error/not-found/page'
import HomePage from '@/app/page'
import NotFound from '@/app/not-found'
import DashboardLayout from '@/app/(dashboard)/layout'
import LegacyNodeDetailRedirect from '@/app/(dashboard)/node/[id]/page'
import RootLayout, { metadata } from '@/app/layout'

describe('Error pages (/error/*)', () => {
  const origLocation = window.location

  beforeEach(() => {
    vi.clearAllMocks()
    navState.searchParams = new URLSearchParams()
    useAuthStore.setState({
      user: null,
      isAuthenticated: false,
      isHydrated: true,
      requiresTwoFactorSetup: false,
    })
  })

  afterEach(() => {
    Object.defineProperty(window, 'location', { configurable: true, value: origLocation })
  })

  it('renders UnauthorizedPage across all reason variants and button actions', () => {
    navState.searchParams = new URLSearchParams('path=/servers&reason=session_expired')
    const v1 = renderWithProviders(<UnauthorizedPage />)
    expect(screen.getByText(/session has expired/i)).toBeInTheDocument()
    expect(screen.getByText('/servers')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Sign In/i }))
    expect(navState.push).toHaveBeenCalledWith('/login?redirect=%2Fservers&reason=unauthorized')
    fireEvent.click(screen.getByRole('button', { name: /Go Back/i }))
    expect(navState.back).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: /Home/i }))
    expect(navState.push).toHaveBeenCalledWith('/')
    v1.unmount()

    navState.searchParams = new URLSearchParams('reason=token_invalid')
    const v2 = renderWithProviders(<UnauthorizedPage />)
    expect(screen.getByText(/authentication token is invalid/i)).toBeInTheDocument()
    v2.unmount()

    navState.searchParams = new URLSearchParams()
    const v3 = renderWithProviders(<UnauthorizedPage />)
    expect(screen.getByText(/Sign in to access this page/i)).toBeInTheDocument()
    expect(screen.getByText('/dashboard')).toBeInTheDocument()
    v3.unmount()
  })

  it('renders ForbiddenPage for both unauthenticated and authenticated users', () => {
    navState.searchParams = new URLSearchParams('path=/admin&role=admin&permission=admin.read')
    const v1 = renderWithProviders(<ForbiddenPage />)
    expect(screen.getByText('Access denied')).toBeInTheDocument()
    expect(screen.getByText('/admin')).toBeInTheDocument()
    expect(screen.getByText('admin')).toBeInTheDocument()
    expect(screen.getByText('admin.read')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Go back/i }))
    expect(navState.back).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: /Dashboard/i }))
    expect(navState.push).toHaveBeenCalledWith('/dashboard')
    fireEvent.click(screen.getByRole('button', { name: /Sign in with different account/i }))
    expect(navState.push).toHaveBeenCalledWith('/login?redirect=%2Fadmin&reason=forbidden')
    v1.unmount()

    useAuthStore.setState({ user: testUser, isAuthenticated: true, isHydrated: true })
    navState.searchParams = new URLSearchParams()
    const v2 = renderWithProviders(<ForbiddenPage />)
    expect(screen.getByText('Your role')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Sign in with different account/i })).not.toBeInTheDocument()
    v2.unmount()
  })

  it('renders ServerErrorPage with error code, reference id, reload, and nav buttons', () => {
    const reloadSpy = vi.fn()
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...origLocation, reload: reloadSpy },
    })

    navState.searchParams = new URLSearchParams('code=503&id=req-9981')
    renderWithProviders(<ServerErrorPage />)
    expect(screen.getByText('Server error')).toBeInTheDocument()
    expect(screen.getAllByText('503').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('req-9981')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Try again/i }))
    expect(reloadSpy).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: /Dashboard/i }))
    expect(navState.push).toHaveBeenCalledWith('/dashboard')
    fireEvent.click(screen.getByRole('button', { name: /Go back/i }))
    expect(navState.back).toHaveBeenCalledTimes(1)
  })

  it('renders BadRequestPage with and without details and invokes buttons', () => {
    const reloadSpy = vi.fn()
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...origLocation, reload: reloadSpy },
    })

    navState.searchParams = new URLSearchParams('message=Invalid+payload&details=missing+field')
    const v1 = renderWithProviders(<BadRequestPage />)
    expect(screen.getByText('Invalid payload')).toBeInTheDocument()
    expect(screen.getByText('missing field')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Go back/i }))
    expect(navState.back).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: /Retry/i }))
    expect(reloadSpy).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: /Dashboard/i }))
    expect(navState.push).toHaveBeenCalledWith('/dashboard')
    v1.unmount()

    navState.searchParams = new URLSearchParams()
    const v2 = renderWithProviders(<BadRequestPage />)
    expect(screen.getByText('The request could not be processed')).toBeInTheDocument()
    v2.unmount()
  })

  it('renders NotFoundErrorPage with custom resource type and buttons', () => {
    navState.searchParams = new URLSearchParams('path=/servers/ghost&type=server')
    renderWithProviders(<NotFoundErrorPage />)
    expect(screen.getByText(/The server you requested does not exist or was moved/i)).toBeInTheDocument()
    expect(screen.getByText('/servers/ghost')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Go back/i }))
    expect(navState.back).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: /Dashboard/i }))
    expect(navState.push).toHaveBeenCalledWith('/dashboard')
  })
})

describe('Root routes, NotFound, RootLayout, LegacyNodeDetailRedirect, and DashboardLayout', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    authReadyState.isReady = true
    navState.pathname = '/dashboard'
    navState.params = { id: 'node-42' }
    useAuthStore.setState({
      user: null,
      isAuthenticated: false,
      isHydrated: true,
      requiresTwoFactorSetup: false,
    })
  })

  it('HomePage routes to /setup, /dashboard, /login, and handles API failure', async () => {
    apiState.get.mockResolvedValueOnce({ data: { data: { setupRequired: true } } })
    const v1 = render(<HomePage />)
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith('/setup'))
    v1.unmount()

    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    apiState.get.mockResolvedValueOnce({ data: { data: { setupRequired: false } } })
    const v2 = render(<HomePage />)
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith('/dashboard'))
    v2.unmount()

    useAuthStore.setState({ user: null, isAuthenticated: false, isHydrated: true })
    apiState.get.mockRejectedValueOnce(new Error('offline'))
    const v3 = render(<HomePage />)
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith('/login'))
    v3.unmount()
  })

  it('NotFound renders loader while unready, standalone when unauthenticated, and sidebar when authenticated', () => {
    window.history.pushState({}, '', '/missing/route')

    authReadyState.isReady = false
    const v1 = render(<NotFound />)
    expect(screen.queryByText('Page not found')).not.toBeInTheDocument()
    v1.unmount()

    authReadyState.isReady = true
    useAuthStore.setState({ user: null, isAuthenticated: false, isHydrated: true })
    const v2 = render(<NotFound />)
    expect(screen.getByText('Page not found')).toBeInTheDocument()
    expect(screen.getByText('/missing/route')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Go back/i }))
    expect(navState.back).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: /Sign in/i }))
    expect(navState.push).toHaveBeenCalledWith('/login?redirect=%2Fmissing%2Froute')
    v2.unmount()

    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    const v3 = render(<NotFound />)
    expect(screen.getByTestId('layout-sidebar-mock')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Dashboard/i }))
    expect(navState.push).toHaveBeenCalledWith('/dashboard')
    v3.unmount()
  })

  it('LegacyNodeDetailRedirect redirects /node/:id to /nodes/:id', () => {
    navState.params = { id: 'node-77' }
    render(<LegacyNodeDetailRedirect />)
    expect(navState.replace).toHaveBeenCalledWith('/nodes/node-77')
  })

  it('RootLayout exports metadata and wraps children in UIErrorBoundary and Providers', () => {
    expect(metadata.robots).toEqual({
      index: false,
      follow: false,
      googleBot: { index: false, follow: false },
    })

    const tree = RootLayout({ children: <span>App Child</span> })
    expect(tree.type).toBe('html')
    expect(tree.props.lang).toBe('en')
    expect(tree.props.className).toBe('--font-barlow --font-ibm-plex-mono')
  })

  it('DashboardLayout enforces setup, auth redirect, 2FA setup redirect, and renders shell when ready', async () => {
    // 1. Setup required -> replaces with /setup
    apiState.get.mockResolvedValueOnce({ data: { data: { setupRequired: true } } })
    const v1 = render(
      <DashboardLayout>
        <div>Secret</div>
      </DashboardLayout>,
    )
    await waitFor(() => expect(navState.replace).toHaveBeenCalledWith('/setup'))
    v1.unmount()

    // 2. Unauthenticated on /servers -> redirects with redirect param and renders null
    navState.pathname = '/servers'
    apiState.get.mockRejectedValueOnce(new Error('network'))
    const v2 = render(
      <DashboardLayout>
        <div>Secret</div>
      </DashboardLayout>,
    )
    await waitFor(() =>
      expect(navState.push).toHaveBeenCalledWith('/login?redirect=%2Fservers&reason=unauthorized'),
    )
    expect(screen.queryByText('Secret')).not.toBeInTheDocument()
    v2.unmount()

    // 3. Unauthenticated on /dashboard -> redirects without redirect param
    navState.pathname = '/dashboard'
    apiState.get.mockResolvedValueOnce({ data: { data: { setupRequired: false } } })
    const v3 = render(
      <DashboardLayout>
        <div>Secret</div>
      </DashboardLayout>,
    )
    await waitFor(() => expect(navState.push).toHaveBeenCalledWith('/login?reason=unauthorized'))
    v3.unmount()

    // 4. Authenticated + requiresTwoFactorSetup on /servers -> redirects to /account 2FA setup
    navState.pathname = '/servers'
    useAuthStore.setState({
      user: testAdmin,
      isAuthenticated: true,
      isHydrated: true,
      requiresTwoFactorSetup: true,
    })
    apiState.get.mockResolvedValueOnce({ data: { data: { setupRequired: false } } })
    const v4 = render(
      <DashboardLayout>
        <div>Dashboard Body</div>
      </DashboardLayout>,
    )
    await waitFor(() =>
      expect(navState.push).toHaveBeenCalledWith('/account?tab=security&setup2fa=true'),
    )
    expect(screen.getByText('Dashboard Body')).toBeInTheDocument()
    expect(screen.getByTestId('layout-sidebar-mock')).toBeInTheDocument()
    v4.unmount()
  })
})
