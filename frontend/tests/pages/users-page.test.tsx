import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, within } from '@testing-library/react'
import UsersPage from '@/app/(dashboard)/users/page'
import { useAuthStore } from '@/stores/auth'
import { renderWithProviders } from '../utils/render'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

describe('UsersPage', () => {
  const { apiMocks } = getTestMocks()

  const sampleUsers = [
    {
      id: 'u1',
      username: 'alice',
      email: 'alice@example.com',
      firstName: 'Alice',
      lastName: 'Wonder',
      role: 'admin',
      isActive: true,
      lastLogin: '2026-06-24T10:00:00.000Z',
      createdAt: '2026-01-01T00:00:00.000Z',
    },
    {
      id: 'u2',
      username: 'bob',
      email: 'bob@example.com',
      role: 'viewer',
      isActive: false,
      lastLogin: null,
      createdAt: '2026-02-01T00:00:00.000Z',
    },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({
      user: testAdmin,
      isAuthenticated: true,
      isHydrated: true,
    })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/users') return { data: { data: sampleUsers } }
      if (url === '/api/roles') return { data: { data: [] } }
      return { data: { data: [] } }
    })
  })

  it('shows forbidden state when user lacks users.read', () => {
    useAuthStore.setState({
      user: { ...testUser, permissions: [] },
      isAuthenticated: true,
      isHydrated: true,
    })
    renderWithProviders(<UsersPage />)
    expect(screen.getByText(/Only administrators can manage user accounts/i)).toBeInTheDocument()
  })

  it('renders user table without status dots, filters by search and role, and opens user detail sidebar on row click', async () => {
    const { container } = renderWithProviders(<UsersPage />)

    const table = await screen.findByRole('table')
    expect(screen.getByText('2 users')).toBeInTheDocument()
    expect(within(table).getByText('Alice Wonder')).toBeInTheDocument()
    expect(within(table).getByText('@bob')).toBeInTheDocument()
    expect(screen.getByText('Select a user to view details')).toBeInTheDocument()
    expect(container.querySelectorAll('[data-slot="status-mark"]').length).toBe(0)

    // Role filter dropdown shows distinct role count and filters rows
    const roleSelect = screen.getByRole('combobox', { name: 'Filter by role' })
    expect(roleSelect).toHaveTextContent('All roles (2)')
    fireEvent.click(roleSelect)
    fireEvent.click(await screen.findByRole('option', { name: 'Admin (1)' }))
    expect(within(screen.getByRole('table')).getByText('Alice Wonder')).toBeInTheDocument()
    expect(within(screen.getByRole('table')).queryByText('@bob')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(within(screen.getByRole('table')).getByText('@bob')).toBeInTheDocument()

    // Click row to inspect details sidebar
    fireEvent.click(within(screen.getByRole('table')).getByText('Alice Wonder'))
    expect(screen.getByText('User details')).toBeInTheDocument()
    expect(screen.getByText('alice@example.com')).toBeInTheDocument()
    expect(container.querySelectorAll('[data-slot="status-mark"]').length).toBe(0)

    // Filter with search
    const search = screen.getByPlaceholderText('Filter users')
    fireEvent.change(search, { target: { value: 'bob' } })
    expect(within(screen.getByRole('table')).queryByText('@alice')).not.toBeInTheDocument()
    expect(within(screen.getByRole('table')).getByText('@bob')).toBeInTheDocument()

    // Non-matching search shows empty search state
    fireEvent.change(search, { target: { value: 'nobody-here' } })
    expect(screen.getByText('No users match your search')).toBeInTheDocument()
  })
})
