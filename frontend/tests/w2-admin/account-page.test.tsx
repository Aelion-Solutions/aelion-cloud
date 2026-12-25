import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import AccountSettingsPage from '@/app/(dashboard)/account/page'
import { SftpTab } from '@/app/(dashboard)/account/_components/sftp-tab'
import { useAuthStore } from '@/stores/auth'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  createFastQueryClient,
  ensureRadixDomMocks,
  makePermissionCategories,
  stubClipboard,
} from './helpers'

vi.mock('@/components/two-factor-setup-dialog', () => ({
  TwoFactorSetupDialog: ({
    open,
    onSuccess,
  }: {
    open: boolean
    onOpenChange: (v: boolean) => void
    onSuccess: () => void
  }) =>
    open ? (
      <div role="dialog" aria-label="2FA Setup Mock">
        <p>Mock 2FA Setup Dialog</p>
        <button type="button" onClick={onSuccess}>
          Complete 2FA Setup
        </button>
      </div>
    ) : null,
}))

const now = Date.now()
const sampleSessions = [
  {
    id: 'sess-current',
    deviceName: 'Desktop Chrome',
    ipAddress: '203.0.113.10',
    userAgent: 'Chrome',
    lastUsedAt: new Date(now - 20_000).toISOString(),
    createdAt: new Date(now - 3600_000).toISOString(),
    expiresAt: new Date(now + 86_400_000).toISOString(),
    isCurrent: true,
  },
  {
    id: 'sess-mobile',
    deviceName: 'iPhone Mobile',
    ipAddress: '203.0.113.20',
    userAgent: 'Safari',
    lastUsedAt: new Date(now - 10 * 60_000).toISOString(),
    createdAt: new Date(now - 7200_000).toISOString(),
    expiresAt: new Date(now + 86_400_000).toISOString(),
    isCurrent: false,
  },
  {
    id: 'sess-tablet',
    deviceName: 'iPad Tablet',
    ipAddress: '198.51.100.30',
    userAgent: 'Safari',
    lastUsedAt: new Date(now - 3 * 3600_000).toISOString(),
    createdAt: new Date(now - 10 * 3600_000).toISOString(),
    expiresAt: new Date(now + 86_400_000).toISOString(),
    isCurrent: false,
  },
  {
    id: 'sess-old',
    deviceName: null,
    ipAddress: null,
    userAgent: null,
    lastUsedAt: new Date(now - 10 * 86_400_000).toISOString(),
    createdAt: new Date(now - 15 * 86_400_000).toISOString(),
    expiresAt: new Date(now + 86_400_000).toISOString(),
    isCurrent: false,
  },
]

const sampleKeys = [
  {
    id: 'ak-1',
    name: 'Build Script',
    keyPrefix: 'ak_user_1234',
    permissions: ['servers.read'],
    expiresAt: '2027-01-01T00:00:00.000Z',
    lastUsedAt: null,
    createdAt: '2026-06-01T00:00:00.000Z',
  },
]

describe('AccountSettingsPage', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    ensureRadixDomMocks()
    navigationMocks.searchParams = new URLSearchParams()
    seedAuthUser({ ...testUser, avatarUrl: '/avatars/u1.png', twoFactorEnabled: false })
    useAuthStore.setState({ sessionId: 'sess-current' })

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/users/me/api-keys') return { data: { data: sampleKeys } }
      if (url === '/api/users/me/api-key-permissions') {
        return { data: { data: makePermissionCategories() } }
      }
      if (url === '/api/users/me/sessions') return { data: { data: sampleSessions } }
      if (url === '/api/users/me/sftp') {
        return { data: { data: { enabled: false, nodes: [] } } }
      }
      return { data: { data: [] } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.post.mockResolvedValue({
      data: {
        data: {
          user: { ...testUser, avatarUrl: '/avatars/new.png' },
          key: 'ak_newly_created_secret',
        },
      },
    })
    apiMocks.delete.mockResolvedValue({
      data: { data: { user: { ...testUser, avatarUrl: null } } },
    })
  })

  it('handles Profile tab email update, avatar validation/upload/delete, and API errors', async () => {
    const { container } = renderWithProviders(<AccountSettingsPage />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('Account Settings')).toBeInTheDocument()
    const emailInput = screen.getByLabelText('Email')
    fireEvent.change(emailInput, { target: { value: 'updated@example.com' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/users/me', { email: 'updated@example.com' })
      expect(toastMocks.success).toHaveBeenCalledWith('Profile updated successfully')
    })

    // Profile save error
    apiMocks.put.mockRejectedValueOnce(new Error('profile err'))
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update profile')
    })

    const fileInput = container.querySelector('input[type="file"]') as HTMLInputElement

    // Reject invalid MIME type
    const badTypeFile = new File(['txt'], 'notes.txt', { type: 'text/plain' })
    fireEvent.change(fileInput, { target: { files: [badTypeFile] } })
    expect(toastMocks.error).toHaveBeenCalledWith('Please upload a JPEG, PNG, GIF, or WebP image')

    // Reject oversized file (>2MB)
    const bigFile = new File(['x'], 'big.png', { type: 'image/png' })
    Object.defineProperty(bigFile, 'size', { value: 3 * 1024 * 1024 })
    fireEvent.change(fileInput, { target: { files: [bigFile] } })
    expect(toastMocks.error).toHaveBeenCalledWith('Image must be smaller than 2MB')

    // Valid avatar upload
    const validFile = new File(['img'], 'avatar.png', { type: 'image/png' })
    fireEvent.change(fileInput, { target: { files: [validFile] } })
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/users/me/avatar',
        expect.any(FormData),
        { headers: { 'Content-Type': 'multipart/form-data' } },
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Profile picture updated')
    })

    // Remove avatar
    fireEvent.click(screen.getByRole('button', { name: /Remove/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/users/me/avatar')
      expect(toastMocks.success).toHaveBeenCalledWith('Profile picture removed')
    })
  })

  it('handles Security tab password validation/change, 2FA setup/disable, and session revocation', async () => {
    navigationMocks.searchParams = new URLSearchParams('tab=security&setup2fa=true')
    renderWithProviders(<AccountSettingsPage />, { queryClient: createFastQueryClient() })

    // Auto-opened 2FA dialog via query param
    expect((await screen.findAllByText('Mock 2FA Setup Dialog')).length).toBeGreaterThan(0)
    fireEvent.click(screen.getAllByRole('button', { name: 'Complete 2FA Setup' })[0]!)

    // Password mismatch
    const curInput = screen.getByLabelText('Current Password')
    const newInput = screen.getByLabelText('New Password')
    const confirmInput = screen.getByLabelText('Confirm New Password')

    // Toggle visibility on password fields
    fireEvent.click(curInput.parentElement!.querySelector('button')!)
    expect(curInput).toHaveAttribute('type', 'text')
    fireEvent.click(newInput.parentElement!.querySelector('button')!)
    fireEvent.click(confirmInput.parentElement!.querySelector('button')!)

    fireEvent.change(curInput, { target: { value: 'OldPass123!' } })
    fireEvent.change(newInput, { target: { value: 'NewPass123!' } })
    fireEvent.change(confirmInput, { target: { value: 'Different!' } })
    fireEvent.click(screen.getByRole('button', { name: 'Change Password' }))
    expect(toastMocks.error).toHaveBeenCalledWith('New passwords do not match')

    // Too short password
    fireEvent.change(newInput, { target: { value: 'short' } })
    fireEvent.change(confirmInput, { target: { value: 'short' } })
    fireEvent.click(screen.getByRole('button', { name: 'Change Password' }))
    expect(toastMocks.error).toHaveBeenCalledWith('Password must be at least 8 characters')

    // Valid password change
    fireEvent.change(newInput, { target: { value: 'StrongPass123!' } })
    fireEvent.change(confirmInput, { target: { value: 'StrongPass123!' } })
    fireEvent.click(screen.getByRole('button', { name: 'Change Password' }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/users/me/password', {
        currentPassword: 'OldPass123!',
        newPassword: 'StrongPass123!',
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Password changed successfully')
    })

    // Sessions rendered with device labels & relative times
    expect(await screen.findByText('Desktop Chrome')).toBeInTheDocument()
    expect(screen.getByText('iPhone Mobile')).toBeInTheDocument()
    expect(screen.getByText('iPad Tablet')).toBeInTheDocument()
    expect(screen.getByText('Unknown Device')).toBeInTheDocument()
    expect(screen.getByText('Just now')).toBeInTheDocument()

    // Revoke single session
    const mobileRow = screen.getByText('iPhone Mobile').closest('div.flex.items-center.justify-between')!
    fireEvent.click(mobileRow.querySelector('button')!)
    expect(await screen.findByText('Revoke session?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Revoke' }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/users/me/sessions/sess-mobile')
      expect(toastMocks.success).toHaveBeenCalledWith('Session revoked successfully')
    })

    // Revoke all other sessions
    fireEvent.click(screen.getByRole('button', { name: /Revoke All Others/i }))
    expect(await screen.findByText('Revoke all other sessions?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Revoke All' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/auth/revoke-all-sessions')
      expect(toastMocks.success).toHaveBeenCalledWith('All other sessions have been revoked')
    })
  })

  it('disables 2FA when enabled and manages API Keys tab (create, copy, dismiss, delete)', async () => {
    const writeText = stubClipboard()
    seedAuthUser({ ...testUser, twoFactorEnabled: true })
    navigationMocks.searchParams = new URLSearchParams('tab=security')
    renderWithProviders(<AccountSettingsPage />, { queryClient: createFastQueryClient() })

    expect(await screen.findByText('2FA is enabled')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Disable 2FA/i }))
    expect(await screen.findByText('Disable Two-Factor Authentication?')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'SecretPass1!' } })
    fireEvent.change(screen.getByLabelText('Authentication Code'), { target: { value: '12a3456' } })
    fireEvent.click(screen.getAllByRole('button', { name: 'Disable 2FA' }).pop()!)
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/2fa/disable', {
        password: 'SecretPass1!',
        code: '123456',
      })
    })

    // Switch to API Keys tab
    const apiKeysTab = screen.getByRole('tab', { name: /API Keys/i })
    fireEvent.mouseDown(apiKeysTab)
    fireEvent.click(apiKeysTab)

    expect(await screen.findByText('Build Script')).toBeInTheDocument()

    // Empty name triggers validation toast
    fireEvent.click(screen.getByRole('button', { name: /Create API Key/i }))
    expect(toastMocks.error).toHaveBeenCalledWith('Please enter a name for the API key')

    // Interact with PermissionChecklist & create key
    fireEvent.click(screen.getByRole('button', { name: 'Expand all' }))
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }))
    fireEvent.change(screen.getByLabelText('Key Name'), { target: { value: 'Automation' } })
    fireEvent.change(screen.getByLabelText('Expiration (optional)'), { target: { value: '2028-01-01' } })
    fireEvent.click(screen.getByRole('button', { name: /Create API Key/i }))

    expect(await screen.findByText('ak_newly_created_secret')).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith('API key created successfully')

    // Copy newly created key & dismiss
    const secretBox = screen.getByText('ak_newly_created_secret').parentElement!
    fireEvent.click(secretBox.querySelector('button')!)
    expect(writeText).toHaveBeenCalledWith('ak_newly_created_secret')
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByText('ak_newly_created_secret')).not.toBeInTheDocument()

    // Delete existing key
    const keyRow = screen.getByText('Build Script').closest('div.flex.items-center.justify-between')!
    fireEvent.click(keyRow.querySelector('button')!)
    expect(await screen.findByText('Delete API Key')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/users/me/api-keys/ak-1')
      expect(toastMocks.success).toHaveBeenCalledWith('API key deleted')
    })
  })
})

describe('Account SftpTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('handles enable, rotate, revoke, node details, clipboard copy, and error states', async () => {
    const writeText = stubClipboard()

    // Error state first
    apiMocks.get.mockRejectedValueOnce(new Error('sftp down'))
    const { unmount } = renderWithProviders(<SftpTab />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Failed to load SFTP')).toBeInTheDocument()
    unmount()

    // Disabled -> Enable -> shows password -> Rotate -> Revoke
    let sftpState = {
      enabled: false,
      nodes: [] as Array<{
        nodeId: string
        nodeName: string
        host: string
        port: number
        username: string
        listening: boolean
        fingerprint?: string
        servers: Array<{ id: string; name: string; folder: string; writable: boolean }>
      }>,
    }

    apiMocks.get.mockImplementation(async () => ({ data: { data: sftpState } }))
    apiMocks.post.mockImplementation(async (url: string) => {
      sftpState = {
        enabled: true,
        nodes: [
          {
            nodeId: 'n-1',
            nodeName: 'EU-01',
            host: 'sftp.example.com',
            port: 2022,
            username: 'tester.n1',
            listening: true,
            fingerprint: 'SHA256:abc123',
            servers: [
              { id: 's-1', name: 'Lobby', folder: '/lobby', writable: true },
              { id: 's-2', name: 'Archive', folder: '/archive', writable: false },
            ],
          },
        ],
      }
      return {
        data: {
          data: {
            ...sftpState,
            password: url.endsWith('/rotate') ? 'rotated-sftp-pass' : 'initial-sftp-pass',
          },
        },
      }
    })
    apiMocks.delete.mockImplementation(async () => {
      sftpState = { enabled: false, nodes: [] }
      return { data: { success: true } }
    })

    renderWithProviders(<SftpTab />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Enable SFTP to create a password.')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Enable/i }))
    expect(await screen.findByText('initial-sftp-pass')).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith('SFTP enabled. Copy the password now.')
    expect(await screen.findByText('EU-01')).toBeInTheDocument()
    expect(screen.getByText('Online')).toBeInTheDocument()
    expect(screen.getByText('read/write')).toBeInTheDocument()
    expect(screen.getByText('read-only')).toBeInTheDocument()

    // Copy password & host
    const copyBtns = screen.getByText('initial-sftp-pass').closest('div.flex')!.querySelectorAll('button')
    fireEvent.click(copyBtns[0]!)
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('initial-sftp-pass')
      expect(toastMocks.success).toHaveBeenCalledWith('Copied password')
    })

    // Rotate password
    fireEvent.click(screen.getByRole('button', { name: /Rotate/i }))
    expect(await screen.findByText('rotated-sftp-pass')).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith('Password rotated. Copy it now.')

    // Revoke SFTP access
    fireEvent.click(screen.getByRole('button', { name: /Revoke/i }))
    expect(await screen.findByText('Revoke SFTP access?')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: 'Revoke' }).pop()!)
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/users/me/sftp')
      expect(toastMocks.success).toHaveBeenCalledWith('SFTP access revoked')
    })

    // Mutation errors & empty assigned servers / offline node / clipboard failure
    apiMocks.post.mockRejectedValueOnce(new Error('enable err'))
    fireEvent.click(screen.getByRole('button', { name: /Enable/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to enable SFTP')
    })

    sftpState = { enabled: true, nodes: [] }
    const { unmount: unmount2 } = renderWithProviders(<SftpTab />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('No servers assigned yet.')).toBeInTheDocument()
    apiMocks.post.mockRejectedValueOnce(new Error('rotate err'))
    fireEvent.click(screen.getByRole('button', { name: /Rotate/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to rotate SFTP password')
    })
    apiMocks.delete.mockRejectedValueOnce(new Error('revoke err'))
    fireEvent.click(screen.getByRole('button', { name: /Revoke/i }))
    fireEvent.click(screen.getAllByRole('button', { name: 'Revoke' }).pop()!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to revoke SFTP')
    })
    unmount2()

    stubClipboard(async () => {
      throw new Error('denied')
    })
    sftpState = {
      enabled: true,
      nodes: [
        {
          nodeId: 'n-2',
          nodeName: 'Offline-Node',
          host: 'offline.example.com',
          port: 2022,
          username: 'tester.n2',
          listening: false,
          servers: [],
        },
      ],
    }
    renderWithProviders(<SftpTab />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Offline')).toBeInTheDocument()
    const hostCopyBtn = screen.getByText('offline.example.com').closest('div.flex')!.querySelector('button')!
    fireEvent.click(hostCopyBtn)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Could not copy to clipboard')
    })
  })
})
