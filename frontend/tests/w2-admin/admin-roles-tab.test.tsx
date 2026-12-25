import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { RolesTab } from '@/app/(dashboard)/admin/_components/roles-tab'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks, makePermissionCategories } from './helpers'

const sampleRoles = [
  {
    id: 'role-admin',
    name: 'Admin',
    slug: 'admin',
    description: 'Full access',
    color: '#ef4444',
    hierarchy: 1000,
    isSystem: true,
    permissions: ['*'],
    userCount: 1,
  },
  {
    id: 'role-mod',
    name: 'Moderator',
    slug: 'moderator',
    description: 'Server ops',
    color: '#3b82f6',
    hierarchy: 200,
    isSystem: false,
    permissions: ['servers.read'],
    userCount: 0,
  },
  {
    id: 'role-busy',
    name: 'Operator',
    slug: 'operator',
    description: 'Has active users',
    color: '#22c55e',
    hierarchy: 150,
    isSystem: false,
    permissions: ['servers.read', 'nodes.read'],
    userCount: 2,
  },
]

const sampleUsers = [
  {
    id: 'u-1',
    username: 'alice',
    email: 'alice@example.com',
    firstName: 'Alice',
    lastName: 'Smith',
    role: 'user',
  },
  {
    id: 'u-2',
    username: 'bob',
    email: 'bob@example.com',
    role: 'moderator',
  },
]

describe('Admin RolesTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/roles/permission-categories') {
        return { data: { data: makePermissionCategories() } }
      }
      if (url === '/api/roles') {
        return { data: { data: sampleRoles } }
      }
      if (url === '/api/users') {
        return { data: { data: sampleUsers } }
      }
      if (url.endsWith('/users')) {
        return { data: { data: [sampleUsers[1]] } }
      }
      return { data: { data: [] } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true, message: 'Assigned 1 user' } })
    apiMocks.post.mockResolvedValue({
      data: {
        data: {
          id: 'role-new',
          name: 'Support',
          slug: 'support',
          description: 'Help desk',
          color: '#ef4444',
          hierarchy: 75,
          isSystem: false,
          permissions: [],
          userCount: 0,
        },
      },
    })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })
  })

  it('returns null when disabled and renders role selection, admin protection, permission toggling, reset, discard confirm, and save', async () => {
    const { unmount } = renderWithProviders(<RolesTab enabled={false} />, {
      queryClient: createFastQueryClient(),
    })
    expect(screen.queryByText('Roles')).not.toBeInTheDocument()
    unmount()

    renderWithProviders(<RolesTab enabled />, { queryClient: createFastQueryClient() })

    expect(await screen.findByText('Select a role')).toBeInTheDocument()
    expect(screen.getByText('Moderator')).toBeInTheDocument()

    // Selecting Admin shows locked state
    fireEvent.click(screen.getByText('Admin'))
    expect(
      screen.getByText(/Admin role has all permissions by default/i),
    ).toBeInTheDocument()

    // Select Moderator -> toggle permission -> Reset clears changes
    fireEvent.click(screen.getByText('Moderator'))
    expect(screen.getByText('Moderator Permissions')).toBeInTheDocument()

    const startCheckbox = screen.getByLabelText('Start Servers')
    fireEvent.click(startCheckbox)
    expect(screen.getByRole('button', { name: /Save/i })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Reset/i }))
    expect(screen.queryByRole('button', { name: /Reset/i })).not.toBeInTheDocument()

    // Toggle entire category, trigger discard confirmation when switching role, cancel then confirm
    const categoryCheckboxes = screen.getAllByRole('checkbox')
    fireEvent.click(categoryCheckboxes[0]!)
    fireEvent.click(screen.getByText('Operator'))
    expect(await screen.findByText('Discard unsaved changes?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Discard' }))
    expect(screen.getByText('Operator Permissions')).toBeInTheDocument()

    // Toggle permission and save (first error, then success)
    fireEvent.click(screen.getByLabelText('Start Servers'))
    apiMocks.put.mockRejectedValueOnce(new Error('save failed'))
    fireEvent.click(screen.getByRole('button', { name: /Save/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update role permissions')
    })

    fireEvent.click(screen.getByRole('button', { name: /Save/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/roles/role-busy', {
        permissions: expect.arrayContaining(['servers.read', 'nodes.read', 'servers.start']),
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Role permissions updated')
    })
  })

  it('creates, edits, deletes roles (including assigned-user guard), and assigns users', async () => {
    renderWithProviders(<RolesTab enabled />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Moderator')).toBeInTheDocument()

    // Create Role
    fireEvent.click(screen.getByRole('button', { name: /Create/i }))
    expect(await screen.findByText('Create New Role')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Role Name'), { target: { value: 'Support' } })
    fireEvent.change(screen.getByLabelText('Description'), { target: { value: 'Help desk' } })
    fireEvent.click(screen.getByTitle('Red'))
    fireEvent.change(screen.getByLabelText(/Hierarchy Level/i), { target: { value: '75' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create Role' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/roles', {
        name: 'Support',
        description: 'Help desk',
        color: '#ef4444',
        hierarchy: 75,
        permissions: [],
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Role created successfully')
    })

    // Edit Moderator metadata
    const modRow = screen.getByText('Moderator').closest('div.flex.items-center.justify-between')!
    const modButtons = modRow.querySelectorAll('button')
    fireEvent.click(modButtons[1]!) // Edit button
    expect(await screen.findByText('Edit Role')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Role Name'), { target: { value: 'Senior Mod' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/roles/role-mod', {
        name: 'Senior Mod',
        description: 'Server ops',
        color: '#3b82f6',
        hierarchy: 200,
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Role updated successfully')
    })

    // Delete Operator -> blocked because userCount > 0
    const busyRow = screen.getByText('Operator').closest('div.flex.items-center.justify-between')!
    fireEvent.click(busyRow.querySelectorAll('button')[2]!)
    expect(await screen.findByText(/This role has 2 users assigned/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete Role' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    // Delete Moderator -> succeeds
    fireEvent.click(modButtons[2]!)
    const confirmDeleteBtn = await screen.findByRole('button', { name: 'Delete Role' })
    expect(confirmDeleteBtn).not.toBeDisabled()
    fireEvent.click(confirmDeleteBtn)
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/roles/role-mod')
      expect(toastMocks.success).toHaveBeenCalledWith('Role deleted successfully')
    })

    // Assign users dialog: filters out already-assigned user bob, searches, selects alice, assigns
    fireEvent.click(modButtons[0]!)
    expect(await screen.findByText(/Assign Users to Moderator/i)).toBeInTheDocument()
    expect(await screen.findByText('Alice Smith')).toBeInTheDocument()
    expect(screen.queryByText('bob@example.com')).not.toBeInTheDocument()

    const userSearch = screen.getByPlaceholderText('Search users...')
    fireEvent.change(userSearch, { target: { value: 'nomatch' } })
    expect(screen.getByText('No users match your search')).toBeInTheDocument()
    fireEvent.change(userSearch, { target: { value: 'alice' } })

    fireEvent.click(screen.getByText('Alice Smith'))
    expect(screen.getByText('1 user selected')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Assign \(1\)/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/roles/role-mod/users', {
        userIds: ['u-1'],
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Assigned 1 user')
    })
  })
})
