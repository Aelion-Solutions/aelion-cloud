import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerStatus, type Server, type ServerTemplate, type User } from '@aelion/shared'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { chooseSelectOption, installRadixDomMocks } from './helpers'

const snapshotApiMocks = vi.hoisted(() => ({
  restoreSnapshot: vi.fn(),
}))

vi.mock('@/lib/api', () => {
  const { apiMocks } = getTestMocks()
  return {
    api: {
      get: apiMocks.get,
      post: apiMocks.post,
      put: apiMocks.put,
      delete: apiMocks.delete,
    },
    snapshotApi: snapshotApiMocks,
    getApiErrorMessage: (_e: unknown, fallback: string) => fallback,
  }
})

import { RestoreSnapshotDialog } from '@/components/dialogs/restore-snapshot-dialog'
import { DeleteServerDialog } from '@/components/dialogs/delete-server-dialog'
import { BulkDeleteServersDialog } from '@/components/dialogs/bulk-delete-servers-dialog'
import { CapacityDrainDialog } from '@/components/dialogs/capacity-drain-dialog'
import { DeleteNodeDialog } from '@/components/dialogs/delete-node-dialog'
import { DeleteTemplateDialog } from '@/components/dialogs/delete-template-dialog'
import { DeleteUserDialog } from '@/components/dialogs/delete-user-dialog'
import { EditUserDialog } from '@/components/dialogs/edit-user-dialog'
import { RecoveryKeyDialog } from '@/components/dialogs/recovery-key-dialog'
import { PromptDialog } from '@/components/dialogs/prompt-dialog'
import { CreateUserDialog } from '@/components/dialogs/create-user-dialog'

describe('RestoreSnapshotDialog', () => {
  const { toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('restores snapshot through options -> restoring -> verified complete with missing JAR warning and Done reset', async () => {
    let resolveRestore!: (val: unknown) => void
    snapshotApiMocks.restoreSnapshot.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveRestore = resolve
      }),
    )
    const onOpenChange = vi.fn()
    const onSuccess = vi.fn()

    renderWithProviders(
      <RestoreSnapshotDialog
        open
        onOpenChange={onOpenChange}
        serverId="srv-1"
        snapshotId="snap-1"
        onSuccess={onSuccess}
      />,
    )

    // Toggle options checkboxes off and back on
    const checkboxes = screen.getAllByRole('checkbox')
    fireEvent.click(checkboxes[0]!)
    fireEvent.click(checkboxes[0]!)

    fireEvent.click(screen.getByRole('button', { name: /Start Snapshot Restore/i }))
    expect(await screen.findByText('Restoring snapshot...')).toBeInTheDocument()

    // Escape cannot close dialog while restoring
    fireEvent.keyDown(document.activeElement || document.body, { key: 'Escape' })
    expect(onOpenChange).not.toHaveBeenCalled()

    resolveRestore({
      data: {
        data: {
          status: 'verified',
          steps: {
            stopped: true,
            snapshot: true,
            restored: true,
            verified: true,
            autoStarted: true,
          },
          verificationResult: { jarFound: false, filesChecked: 14 },
        },
      },
    })

    expect(await screen.findByText('Snapshot restored successfully')).toBeInTheDocument()
    expect(screen.getByText(/No JAR file found in the restored snapshot/i)).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith('Snapshot restored successfully')
    expect(onSuccess).toHaveBeenCalledTimes(1)

    fireEvent.click(screen.getByRole('button', { name: /^Done$/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('displays failed restore status and handles rejected API call', async () => {
    snapshotApiMocks.restoreSnapshot.mockResolvedValueOnce({
      data: {
        data: {
          status: 'failed',
          error: 'Corrupted archive',
          steps: { stopped: true, snapshot: false, restored: false },
        },
      },
    })
    const onOpenChange = vi.fn()

    renderWithProviders(
      <RestoreSnapshotDialog
        open
        onOpenChange={onOpenChange}
        serverId="srv-1"
        snapshotId="snap-2"
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: /Start Snapshot Restore/i }))
    expect(await screen.findByText('Corrupted archive')).toBeInTheDocument()
    expect(toastMocks.error).toHaveBeenCalledWith('Restore failed: Corrupted archive')
    const closeBtns = screen.getAllByRole('button', { name: /^Close$/i })
    fireEvent.click(closeBtns[0]!)
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Rejected restore call transitions to complete error stage and can be closed
    snapshotApiMocks.restoreSnapshot.mockRejectedValueOnce(new Error('network'))
    const onRejectClose = vi.fn()
    renderWithProviders(
      <RestoreSnapshotDialog
        open
        onOpenChange={onRejectClose}
        serverId="srv-1"
        snapshotId="snap-3"
      />,
    )
    const startBtns = screen.getAllByRole('button', { name: /Start Snapshot Restore/i })
    fireEvent.click(startBtns[startBtns.length - 1]!)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(
        'Failed to restore snapshot: Failed to restore snapshot',
      )
    })
    expect(await screen.findByText('Failed to restore snapshot')).toBeInTheDocument()
    const rejectCloseBtns = screen.getAllByRole('button', { name: /^Close$/i })
    fireEvent.click(rejectCloseBtns[rejectCloseBtns.length - 1]!)
    expect(onRejectClose).toHaveBeenCalledWith(false)
  })
})

describe('DeleteServerDialog & BulkDeleteServersDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('DeleteServerDialog warns on running server, handles coded errors, and supports force delete', async () => {
    const server = {
      id: 'srv-1',
      name: 'Survival-01',
      status: ServerStatus.RUNNING,
      liveStatusRaw: 'running',
    } as Server & { liveStatusRaw?: string }
    const onOpenChange = vi.fn()
    const onDeleted = vi.fn()

    renderWithProviders(
      <DeleteServerDialog
        server={server}
        open
        onOpenChange={onOpenChange}
        onDeleted={onDeleted}
      />,
    )

    expect(screen.getByText(/Standard delete will fail until it is stopped/i)).toBeInTheDocument()

    // SERVER_RUNNING error code
    apiMocks.delete.mockRejectedValueOnce({
      response: { data: { error: { code: 'SERVER_RUNNING' } } },
    })
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith(
        'Server is still running. Enable Force delete to stop and remove it in one step.',
      )
    })

    // Enable force delete -> FORCE_STOP_TIMEOUT error code
    fireEvent.click(screen.getByLabelText(/Enable force delete/i))
    apiMocks.delete.mockRejectedValueOnce({
      response: { data: { error: { code: 'FORCE_STOP_TIMEOUT' } } },
    })
    fireEvent.click(screen.getByRole('button', { name: /^Force Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Force delete failed: Failed to delete server')
    })

    // Generic error then success with ?force=true
    apiMocks.delete.mockRejectedValueOnce(new Error('unexpected'))
    fireEvent.click(screen.getByRole('button', { name: /^Force Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete server')
    })

    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(screen.getByRole('button', { name: /^Force Delete$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/servers/srv-1?force=true')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Server deleted successfully')
    expect(onDeleted).toHaveBeenCalledTimes(1)
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('DeleteServerDialog invalidates only exact servers list so mounted detail/tags queries do not refetch 404', async () => {
    const server = {
      id: 'srv-del-1',
      name: 'Disposable-01',
      status: ServerStatus.STOPPED,
      liveStatusRaw: 'stopped',
    } as Server & { liveStatusRaw?: string }
    const onOpenChange = vi.fn()
    const onDeleted = vi.fn()
    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })

    const { queryClient } = renderWithProviders(
      <DeleteServerDialog
        server={server}
        open
        onOpenChange={onOpenChange}
        onDeleted={onDeleted}
      />,
    )

    const cancelSpy = vi.spyOn(queryClient, 'cancelQueries')
    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')

    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(onDeleted).toHaveBeenCalledTimes(1)
    })

    expect(cancelSpy).toHaveBeenCalledWith({ queryKey: ['server', 'srv-del-1'] })
    expect(cancelSpy).toHaveBeenCalledWith({ queryKey: ['servers', 'srv-del-1'] })
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['servers'], exact: true })
  })

  it('BulkDeleteServersDialog renders preview overflow, skipped notice, partial failures, and force delete', async () => {
    const servers = Array.from({ length: 10 }, (_, idx) => ({
      id: `srv-${idx + 1}`,
      name: `Server-${idx + 1}`,
    }))
    const onOpenChange = vi.fn()
    const onDeleted = vi.fn()

    renderWithProviders(
      <BulkDeleteServersDialog
        open
        onOpenChange={onOpenChange}
        servers={servers}
        skipped={[{ server: { id: 'srv-grp', name: 'Lobby-G1' }, reason: 'group-managed' }]}
        onDeleted={onDeleted}
      />,
    )

    expect(screen.getByText('Delete 10 servers')).toBeInTheDocument()
    expect(screen.getByText('and 2 more')).toBeInTheDocument()
    expect(screen.getByText(/1 selected server will be skipped/i)).toBeInTheDocument()

    // Toggle force delete and simulate 9 successes + 1 failure (message toast)
    fireEvent.click(screen.getByLabelText(/Enable force delete/i))
    apiMocks.delete.mockImplementation(async (url: string) => {
      if (url.includes('/srv-2')) throw new Error('locked')
      return { data: { success: true } }
    })

    fireEvent.click(screen.getByRole('button', { name: /Force Delete 10/i }))

    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/servers/srv-1?force=true')
      expect(toastMocks.message).toHaveBeenCalled()
    })
    expect(onDeleted).toHaveBeenCalledWith(
      expect.arrayContaining(['srv-1', 'srv-3', 'srv-10']),
    )
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // All fail -> error toast
    apiMocks.delete.mockRejectedValue(new Error('down'))
    renderWithProviders(
      <BulkDeleteServersDialog
        open
        onOpenChange={vi.fn()}
        servers={[{ id: 'srv-a', name: 'OnlyOne' }]}
        skipped={[]}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /^Delete 1$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalled()
    })
  })
})

describe('CapacityDrainDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('drains lobby and non-lobby groups, updates cached groups, and handles errors', async () => {
    apiMocks.post.mockResolvedValueOnce({
      data: { data: { id: 'grp-lobby', name: 'Main Lobby', status: 'draining' } },
    })
    const onOpenChange = vi.fn()

    const { queryClient, rerender } = renderWithProviders(
      <CapacityDrainDialog
        group={{ id: 'grp-lobby', name: 'Main Lobby', type: 'lobby' }}
        open
        onOpenChange={onOpenChange}
      />,
    )
    queryClient.setQueryData(['groups'], [{ id: 'grp-lobby', name: 'Main Lobby', status: 'active' }])

    expect(screen.getByText(/Online players are kicked with the message below/i)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Kick message/i), {
      target: { value: 'Maintenance soon' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Start drain/i }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-lobby/drain-capacity', {
        kickMessage: 'Maintenance soon',
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Capacity drain started', {
      description: 'Lobby players will be kicked; empty servers stop and delete.',
    })
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Non-lobby group + blank kick message + error branch
    apiMocks.post.mockRejectedValueOnce(new Error('failed'))
    rerender(
      <CapacityDrainDialog
        group={{ id: 'grp-game', name: 'Bedwars', type: 'minigame' }}
        open
        onOpenChange={onOpenChange}
      />,
    )
    expect(
      screen.getByText(/Online players transfer to a joinable same-owner lobby/i),
    ).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Kick message/i), { target: { value: '   ' } })
    fireEvent.click(screen.getByRole('button', { name: /Start drain/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-game/drain-capacity', {
        kickMessage: undefined,
      })
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to start capacity drain')
    })
  })
})

describe('DeleteNodeDialog, DeleteTemplateDialog, DeleteUserDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('deletes node, template, and user and reports API failures', async () => {
    // DeleteNodeDialog
    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })
    const onNodeClose = vi.fn()
    const { unmount: unmountNode } = renderWithProviders(
      <DeleteNodeDialog node={{ id: 'node-1', name: 'Edge-01' }} open onOpenChange={onNodeClose} />,
    )
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/nodes/node-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Node deleted successfully')
    expect(onNodeClose).toHaveBeenCalledWith(false)
    unmountNode()

    apiMocks.delete.mockRejectedValueOnce(new Error('in use'))
    const { unmount: unmountNodeErr } = renderWithProviders(
      <DeleteNodeDialog node={{ id: 'node-1', name: 'Edge-01' }} open onOpenChange={vi.fn()} />,
    )
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete node')
    })
    unmountNodeErr()

    // DeleteTemplateDialog
    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })
    const onTplClose = vi.fn()
    const { unmount: unmountTpl } = renderWithProviders(
      <DeleteTemplateDialog
        template={{ id: 'tpl-1', name: 'Paper Lobby' } as ServerTemplate}
        open
        onOpenChange={onTplClose}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/templates/tpl-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Template deleted successfully')
    expect(onTplClose).toHaveBeenCalledWith(false)
    unmountTpl()

    apiMocks.delete.mockRejectedValueOnce(new Error('in use'))
    const { unmount: unmountTplErr } = renderWithProviders(
      <DeleteTemplateDialog
        template={{ id: 'tpl-1', name: 'Paper Lobby' } as ServerTemplate}
        open
        onOpenChange={vi.fn()}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete template')
    })
    unmountTplErr()

    // DeleteUserDialog
    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })
    const onUserClose = vi.fn()
    const { unmount: unmountUser, queryClient } = renderWithProviders(
      <DeleteUserDialog
        user={{ id: 'u-1', username: 'charlie' } as User}
        open
        onOpenChange={onUserClose}
      />,
    )
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/users/u-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('User deleted successfully')
    expect(onUserClose).toHaveBeenCalledWith(false)
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['roles'] })
    unmountUser()

    apiMocks.delete.mockRejectedValueOnce(new Error('last admin'))
    renderWithProviders(
      <DeleteUserDialog
        user={{ id: 'u-1', username: 'charlie' } as User}
        open
        onOpenChange={vi.fn()}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete user')
    })
  })
})

describe('EditUserDialog & CreateUserDialog extra branches', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockResolvedValue({
      data: {
        data: [
          { id: 'role-admin', slug: 'admin', name: 'Admin', color: '#ef4444', hierarchy: 100 },
          { id: 'role-viewer', slug: 'viewer', name: 'Viewer', color: '#64748b', hierarchy: 10, isDefault: true },
        ],
      },
    })
  })

  it('EditUserDialog loads roles, validates short password, updates user fields, and handles errors', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()
    const user = {
      id: 'u-1',
      username: 'jdoe',
      email: 'jdoe@example.com',
      firstName: 'John',
      lastName: 'Doe',
      role: 'viewer',
      isActive: true,
    } as unknown as User

    renderWithProviders(<EditUserDialog user={user} open onOpenChange={onOpenChange} />)

    expect(await screen.findByDisplayValue('jdoe')).toBeInTheDocument()
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/roles')
    })

    // Short password triggers validation error without calling API
    fireEvent.change(screen.getByLabelText(/New Password/i), { target: { value: 'short' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    expect(toastMocks.error).toHaveBeenCalledWith('Password must be at least 8 characters')
    expect(apiMocks.put).not.toHaveBeenCalled()

    // Update all fields, role, active switch, and valid password
    fireEvent.change(screen.getByLabelText(/Username/i), { target: { value: 'jdoe_new' } })
    fireEvent.change(screen.getByLabelText(/Email/i), { target: { value: 'new@example.com' } })
    fireEvent.change(screen.getByLabelText(/First Name/i), { target: { value: 'Jane' } })
    fireEvent.change(screen.getByLabelText(/Last Name/i), { target: { value: 'Roe' } })
    await chooseSelectOption(screen.getByRole('combobox'), 'Admin')
    fireEvent.click(screen.getByLabelText(/Account Active/i))
    fireEvent.change(screen.getByLabelText(/New Password/i), { target: { value: 'LongEnoughPass1!' } })

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/users/u-1', {
        username: 'jdoe_new',
        email: 'new@example.com',
        firstName: 'Jane',
        lastName: 'Roe',
        roleId: 'role-admin',
        isActive: false,
        password: 'LongEnoughPass1!',
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('User updated successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Failure branch
    apiMocks.put.mockRejectedValueOnce(new Error('email exists'))
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update user')
    })
  })

  it('CreateUserDialog validates on direct form submit and lets user choose role', async () => {
    renderWithProviders(<CreateUserDialog open onOpenChange={vi.fn()} />)
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/roles')
    })

    const form = screen.getByRole('dialog').querySelector('form')!
    fireEvent.submit(form)
    expect(toastMocks.error).toHaveBeenCalledWith('Username is required')

    fireEvent.change(screen.getByLabelText(/Username/i), { target: { value: 'valid_user' } })
    fireEvent.submit(form)
    expect(toastMocks.error).toHaveBeenCalledWith('Email is required')

    fireEvent.change(screen.getByLabelText(/Email/i), { target: { value: 'u@example.com' } })
    fireEvent.submit(form)
    expect(toastMocks.error).toHaveBeenCalledWith('Password is required')

    fireEvent.change(screen.getByLabelText(/^Password$/i), { target: { value: 'StrongPass1!' } })
    fireEvent.submit(form)
    expect(toastMocks.error).toHaveBeenCalledWith('Passwords do not match')

    await chooseSelectOption(screen.getByRole('combobox'), /Admin/i)
    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
  })
})

describe('RecoveryKeyDialog & PromptDialog', () => {
  const { toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
    })
  })

  it('RecoveryKeyDialog masks/reveals key, copies to clipboard, and requires acknowledgment', async () => {
    const onAcknowledge = vi.fn()
    renderWithProviders(
      <RecoveryKeyDialog
        open
        recoveryKey="ABCD-EFGH-1234-5678-WXYZ"
        onAcknowledge={onAcknowledge}
      />,
    )

    expect(screen.getByText('••••-••••-••••-••••-••••-••••')).toBeInTheDocument()
    const continueBtn = screen.getByRole('button', { name: /Continue to Dashboard/i })
    expect(continueBtn).toBeDisabled()

    // Reveal and copy buttons inside key display box
    const iconBtns = screen.getAllByRole('button').filter((b) => b.getAttribute('type') === 'button')
    fireEvent.click(iconBtns[0]!)
    expect(screen.getByText('ABCD-EFGH-1234-5678-WXYZ')).toBeInTheDocument()

    fireEvent.click(iconBtns[1]!)
    await waitFor(() => {
      expect(navigator.clipboard.writeText).toHaveBeenCalledWith('ABCD-EFGH-1234-5678-WXYZ')
      expect(toastMocks.success).toHaveBeenCalledWith('Recovery key copied to clipboard')
    })

    fireEvent.click(screen.getByLabelText(/I have saved this recovery key/i))
    expect(continueBtn).not.toBeDisabled()
    fireEvent.click(continueBtn)
    expect(onAcknowledge).toHaveBeenCalledTimes(1)
  })

  it('PromptDialog submits on Enter, stays open when onConfirm returns false, and closes on true', async () => {
    const onOpenChange = vi.fn()
    const onConfirm = vi
      .fn<((value: string) => Promise<boolean>)>()
      .mockResolvedValueOnce(false)
      .mockResolvedValueOnce(true)

    renderWithProviders(
      <PromptDialog
        open
        onOpenChange={onOpenChange}
        title="Rename Item"
        description="Choose a new name"
        defaultValue="old.yml"
        onConfirm={onConfirm}
      />,
    )

    const input = screen.getByDisplayValue('old.yml')
    fireEvent.change(input, { target: { value: '   ' } })
    expect(screen.getByRole('button', { name: /^Confirm$/i })).toBeDisabled()

    fireEvent.change(input, { target: { value: '  new.yml  ' } })
    fireEvent.keyDown(input, { key: 'Enter' })

    await waitFor(() => {
      expect(onConfirm).toHaveBeenCalledWith('new.yml')
    })
    expect(onOpenChange).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: /^Confirm$/i }))
    await waitFor(() => {
      expect(onOpenChange).toHaveBeenCalledWith(false)
    })
  })
})
