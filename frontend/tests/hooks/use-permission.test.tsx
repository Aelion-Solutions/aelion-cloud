import { beforeEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, renderHook, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { useAuthStore } from '@/stores/auth'
import { testAdmin, testUser } from '../utils/fixtures'

const localMocks = vi.hoisted(() => ({
  get: vi.fn(),
  redirectToError: vi.fn(),
  push: vi.fn(),
}))

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: localMocks.push, replace: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
  usePathname: () => '/admin',
}))

vi.mock('@/lib/api', () => ({
  api: {
    get: localMocks.get,
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
  getApiErrorMessage: (_e: unknown, fallback: string) => fallback,
  redirectToError: localMocks.redirectToError,
}))

import { RequirePermission, usePermission, withPermission } from '@/hooks/use-permission'

function makeWrapper() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  }
}

describe('usePermission, RequirePermission, and withPermission', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localMocks.get.mockResolvedValue({
      data: {
        data: [
          { id: 'r1', slug: 'admin', hierarchy: 100 },
          { id: 'r2', slug: 'operator', hierarchy: 50 },
          { id: 'r3', slug: 'viewer', hierarchy: 25 },
        ],
      },
    })
    useAuthStore.setState({
      user: null,
      accessToken: null,
      isAuthenticated: false,
      isHydrated: true,
    })
  })

  it('evaluates role hierarchy, single/multi permissions (AND/OR), and admin/wildcard bypass', async () => {
    useAuthStore.setState({
      user: { ...testUser, role: 'operator', permissions: ['servers.read', 'jobs.read'] },
      isAuthenticated: true,
      isHydrated: true,
    })

    const { result } = renderHook(
      () =>
        usePermission({
          requiredRole: 'viewer',
          requiredPermissions: ['servers.read', 'nodes.delete'],
          requireAll: false,
        }),
      { wrapper: makeWrapper() },
    )

    // Without settings.read, /api/roles is NOT fetched (avoids 403s for non-admins)
    expect(localMocks.get).not.toHaveBeenCalledWith('/api/roles')

    expect(result.current.hasAccess).toBe(true)
    expect(result.current.checkRole('operator')).toBe(true)
    expect(result.current.checkRole('admin')).toBe(false)
    expect(result.current.checkPermission('servers.read')).toBe(true)
    expect(result.current.checkPermission('nodes.delete')).toBe(false)

    // Users with settings.read fetch /api/roles when requiredRole is specified
    useAuthStore.setState({
      user: { ...testUser, role: 'operator', permissions: ['settings.read'] },
      isAuthenticated: true,
      isHydrated: true,
    })
    renderHook(() => usePermission({ requiredRole: 'viewer' }), { wrapper: makeWrapper() })
    await waitFor(() => {
      expect(localMocks.get).toHaveBeenCalledWith('/api/roles')
    })

    // requireAll: true denies when any permission is missing
    useAuthStore.setState({
      user: { ...testUser, role: 'operator', permissions: ['servers.read', 'jobs.read'] },
      isAuthenticated: true,
      isHydrated: true,
    })
    const { result: strictResult } = renderHook(
      () =>
        usePermission({
          requiredPermissions: ['servers.read', 'nodes.delete'],
          requireAll: true,
        }),
      { wrapper: makeWrapper() },
    )
    expect(strictResult.current.hasAccess).toBe(false)

    // Admin bypasses all permission checks
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    const { result: adminResult } = renderHook(
      () => usePermission({ requiredPermission: 'super.secret' }),
      { wrapper: makeWrapper() },
    )
    expect(adminResult.current.hasAccess).toBe(true)
  })

  it('redirects unauthenticated users to login and forbidden users to error page when redirectOnFail is true', async () => {
    // Unauthenticated
    renderHook(() => usePermission({ redirectOnFail: true }), { wrapper: makeWrapper() })
    await waitFor(() => {
      expect(localMocks.push).toHaveBeenCalledWith(expect.stringContaining('/login?redirect='))
    })

    // Authenticated but lacks permission
    useAuthStore.setState({
      user: { ...testUser, role: 'viewer', permissions: [] },
      isAuthenticated: true,
      isHydrated: true,
    })
    renderHook(
      () => usePermission({ requiredPermission: 'admin.write', redirectOnFail: true }),
      { wrapper: makeWrapper() },
    )
    await waitFor(() => {
      expect(localMocks.redirectToError).toHaveBeenCalledWith(
        'forbidden',
        expect.objectContaining({ permission: 'admin.write' }),
      )
    })
  })

  it('renders RequirePermission children, fallback, or null while hydrating', () => {
    const Wrapper = makeWrapper()

    useAuthStore.setState({ user: testUser, isAuthenticated: true, isHydrated: false })
    const { container, rerender } = render(
      <Wrapper>
        <RequirePermission permission="servers.read" fallback={<span>Denied</span>}>
          <span>Allowed</span>
        </RequirePermission>
      </Wrapper>,
    )
    expect(container.textContent).toBe('')

    useAuthStore.setState({ user: testUser, isAuthenticated: true, isHydrated: true })
    rerender(
      <Wrapper>
        <RequirePermission permission="servers.read" fallback={<span>Denied</span>}>
          <span>Allowed</span>
        </RequirePermission>
      </Wrapper>,
    )
    expect(screen.getByText('Allowed')).toBeInTheDocument()

    rerender(
      <Wrapper>
        <RequirePermission permission="nodes.delete" fallback={<span>Denied</span>}>
          <span>Allowed</span>
        </RequirePermission>
      </Wrapper>,
    )
    expect(screen.getByText('Denied')).toBeInTheDocument()
  })

  it('protects components via withPermission HOC across loading, denied, and granted states', () => {
    const SecretPanel = ({ label }: { label: string }) => <div>Secret: {label}</div>
    const Protected = withPermission(SecretPanel, { requiredPermission: 'servers.read' })
    const Wrapper = makeWrapper()

    useAuthStore.setState({ user: testUser, isAuthenticated: true, isHydrated: false })
    const { rerender } = render(
      <Wrapper>
        <Protected label="Alpha" />
      </Wrapper>,
    )
    expect(screen.queryByText('Secret: Alpha')).not.toBeInTheDocument()

    useAuthStore.setState({ user: testUser, isAuthenticated: true, isHydrated: true })
    rerender(
      <Wrapper>
        <Protected label="Alpha" />
      </Wrapper>,
    )
    expect(screen.getByText('Secret: Alpha')).toBeInTheDocument()

    useAuthStore.setState({
      user: { ...testUser, permissions: [] },
      isAuthenticated: true,
      isHydrated: true,
    })
    rerender(
      <Wrapper>
        <Protected label="Alpha" />
      </Wrapper>,
    )
    expect(screen.queryByText('Secret: Alpha')).not.toBeInTheDocument()
  })
})
