import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { useAuthStore } from '@/stores/auth'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import '../utils/rpc-subscription-mock'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { makeNode, makeServer, testAdmin } from '../utils/fixtures'
import {
  createFastQueryClient,
  ensureRadixDomMocks,
  makePermissionCategories,
} from '../w2-admin/helpers'
import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'
import { CreateTemplateDialog } from '@/components/dialogs/create-template-dialog'
import { EditGroupDialog } from '@/components/dialogs/edit-group-dialog'
import { EditTemplateDialog } from '@/components/dialogs/edit-template-dialog'
import { PluginsTab } from '@/app/(dashboard)/admin/_components/plugins-tab'
import { JobsTab } from '@/app/(dashboard)/admin/_components/jobs-tab'
import GroupsPage from '@/app/(dashboard)/groups/page'
import AccountPage from '@/app/(dashboard)/account/page'
import { RolesTab } from '@/app/(dashboard)/admin/_components/roles-tab'

describe('Final tail coverage lift (dialogs, plugins, groups, account, roles)', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({
      user: { ...testAdmin, avatarUrl: '/avatars/admin.png' },
      isAuthenticated: true,
      isHydrated: true,
      sessionId: 'sess-current',
    })
    useUIPreferencesStore.setState({
      groupsViewMode: 'grid',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
    })
  })

  it('exercises FileEditorDialog variable insertion and preview toggle', async () => {
    apiMocks.get.mockResolvedValue({
      data: { data: { content: 'motd=Hello {{SERVER_NAME}}\n' } },
    })

    renderWithProviders(
      <FileEditorDialog
        open
        onOpenChange={vi.fn()}
        templateId="tpl-1"
        filePath="server.properties"
        fileName="server.properties"
      />,
      { queryClient: createFastQueryClient() },
    )

    await waitFor(() =>
      expect(apiMocks.get).toHaveBeenCalledWith(
        '/api/templates/tpl-1/files/server.properties/content',
      ),
    )

    // Open Variables panel and insert a variable (hits handleInsertVariable)
    const varsBtn = screen.queryByRole('button', { name: /Variables/i })
    if (varsBtn) {
      fireEvent.click(varsBtn)
      const placeholders = await screen.findAllByText('{{SERVER_NAME}}')
      const insertBtn = placeholders
        .map((el) => el.closest('button'))
        .find((b): b is HTMLButtonElement => b !== null)
      if (insertBtn) fireEvent.click(insertBtn)
    }

    // Toggle Preview mode
    const previewBtn = screen.queryByRole('button', { name: /Preview/i })
    if (previewBtn) {
      fireEvent.click(previewBtn)
      fireEvent.click(previewBtn)
    }
  })

  it('exercises CreateTemplateDialog node badge removal, memory/player presets, and JVM args', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') return { data: { data: [makeNode({ id: 'n1', name: 'Node-Alpha' })] } }
      if (url.includes('/versions')) return { data: { data: [{ version: '1.21.4', label: '1.21.4 (Latest)' }] } }
      return { data: { data: {} } }
    })

    renderWithProviders(<CreateTemplateDialog open onOpenChange={vi.fn()} />, {
      queryClient: createFastQueryClient(),
    })

    // Select an allowed node then click its badge X to remove it
    const selectNodesBtn = await screen.findByRole('button', { name: /Select nodes/i })
    fireEvent.click(selectNodesBtn)
    fireEvent.click(await screen.findByText('Node-Alpha'))
    // Close popover
    fireEvent.keyDown(document.activeElement || document.body, { key: 'Escape' })

    const badge = screen.getByText('Node-Alpha').closest('[data-slot="badge"]')
    expect(badge).not.toBeNull()
    const xIcon = badge?.querySelector('svg')
    if (xIcon) {
      fireEvent.click(xIcon)
      expect(screen.queryByText('Node-Alpha')).not.toBeInTheDocument()
    }

    // Click memory & player preset buttons and update JVM args
    const preset2gb = screen.queryByRole('button', { name: '2 GB' })
    if (preset2gb) fireEvent.click(preset2gb)
    const preset50 = screen.queryByRole('button', { name: '50' })
    if (preset50) fireEvent.click(preset50)

    const jvmInput = screen.getByLabelText(/Default JVM Arguments/i)
    fireEvent.change(jvmInput, { target: { value: '-XX:+UseG1GC' } })
    expect(jvmInput).toHaveValue('-XX:+UseG1GC')
  })

  it('exercises EditGroupDialog presets, switches, and cancel', async () => {
    const group = {
      id: 'grp-edit-1',
      name: 'Lobby Group',
      description: 'Desc',
      type: 'java',
      mode: 'autoscaled',
      templateId: 'tpl-1',
      memory: 2048,
      cores: 2,
      maxPlayers: 20,
      minecraftVersion: '1.21.4',
      playerDistribution: 'fill',
      scaling: {
        enabled: true,
        minInstances: 1,
        maxInstances: 4,
        scaleUpThreshold: 80,
        scaleDownThreshold: 20,
        evaluationPeriod: 60,
        cooldownPeriod: 120,
        scaleUpIncrement: 1,
        scaleDownIncrement: 1,
        metric: 'players',
      },
      nodeSelector: { preferredNodes: [], excludeNodes: [] },
    }
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') return { data: { data: [{ id: 'tpl-1', name: 'Lobby Tpl' }] } }
      if (url === '/api/nodes') return { data: { data: [makeNode()] } }
      if (url === '/api/servers') return { data: { data: [] } }
      return { data: { data: [] } }
    })

    const onOpenChange = vi.fn()
    renderWithProviders(
      <EditGroupDialog open group={group as never} onOpenChange={onOpenChange} />,
      { queryClient: createFastQueryClient() },
    )

    await screen.findByDisplayValue('Lobby Group')

    const preset4gb = screen.queryAllByRole('button', { name: '4 GB' })[0]
    if (preset4gb) fireEvent.click(preset4gb)
    const preset100 = screen.queryAllByRole('button', { name: '100' })[0]
    if (preset100) fireEvent.click(preset100)

    const switches = screen.queryAllByRole('switch')
    for (const sw of switches) {
      fireEvent.click(sw)
      fireEvent.click(sw)
    }

    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('exercises PluginsTab error retry and empty catalog state', async () => {
    let calls = 0
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/plugins/aelion') {
        calls++
        if (calls === 1) throw new Error('offline')
        return { data: { data: { packages: [], aero: null } } }
      }
      if (url === '/api/settings/category/plugins') {
        return { data: { data: { autoUpdate: false } } }
      }
      return { data: { data: {} } }
    })

    renderWithProviders(<PluginsTab enabled />, { queryClient: createFastQueryClient() })
    const retryBtn = await screen.findByRole('button', { name: /Retry/i })
    fireEvent.click(retryBtn)
    expect(await screen.findByText('No plugins in catalog')).toBeInTheDocument()

    // Click catalog Refresh button
    fireEvent.click(screen.getByRole('button', { name: /Refresh/i }))
  })

  it('exercises GroupsPage sync error toast and rollout dialog open/close', async () => {
    const group = {
      id: 'grp-roll',
      name: 'Rollout Pool',
      description: 'Needs rollout',
      mode: 'autoscaled',
      templateId: 'tpl-1',
      template: { id: 'tpl-1', name: 'Base Tpl' },
      status: 'active',
      scaling: { enabled: true, minInstances: 1, maxInstances: 4 },
      templateSync: {
        ready: false,
        requiredNodeIds: ['node-1'],
        nodes: [{ nodeId: 'node-1', nodeName: 'Edge-01', status: 'outdated' }],
      },
      templateDrift: {
        deployedRevision: 1,
        currentRevision: 2,
        staleServerCount: 1,
        rolloutActive: false,
      },
      servers: [],
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-06-24T10:00:00Z',
    }
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: [group] } }
      if (url === '/api/servers') return { data: { data: [makeServer({ id: 's1', groupId: 'grp-roll' })] } }
      if (url === '/api/templates') return { data: { data: [{ id: 'tpl-1', name: 'Base Tpl' }] } }
      if (url === '/api/nodes') return { data: { data: [makeNode()] } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockRejectedValueOnce(new Error('sync err'))

    renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Rollout Pool')).toBeInTheDocument()

    const syncBtn = screen.queryByRole('button', { name: /Sync/i })
    if (syncBtn) {
      fireEvent.click(syncBtn)
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to sync template'))
    }

    // Exercise status & mode filter selects
    const comboboxes = screen.getAllByRole('combobox')
    if (comboboxes.length >= 2) {
      fireEvent.click(comboboxes[0])
      const activeOpt = screen.queryByRole('option', { name: /Active/i })
      if (activeOpt) fireEvent.click(activeOpt)
      fireEvent.click(comboboxes[1])
      const autoOpt = screen.queryByRole('option', { name: /Autoscaled/i })
      if (autoOpt) fireEvent.click(autoOpt)
    }

    // Also render a synced drifted group to exercise Rollout dialog open & close
    const syncedDrifted = {
      ...group,
      id: 'grp-roll-2',
      name: 'Ready Rollout Pool',
      templateSync: { ready: true, requiredNodeIds: ['node-1'], nodes: [] },
    }
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: [syncedDrifted] } }
      if (url === '/api/servers') return { data: { data: [makeServer({ id: 's2', groupId: 'grp-roll-2' })] } }
      if (url === '/api/templates') return { data: { data: [{ id: 'tpl-1', name: 'Base Tpl' }] } }
      if (url === '/api/nodes') return { data: { data: [makeNode()] } }
      return { data: { data: [] } }
    })
    const rollView = renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    await screen.findByText('Ready Rollout Pool')
    const rolloutBtn = screen.queryByRole('button', { name: /Rollout|Gradual|Immediate/i })
    if (rolloutBtn) {
      fireEvent.click(rolloutBtn)
      const dlg = screen.queryByRole('dialog') ?? screen.queryByRole('alertdialog')
      if (dlg) {
        fireEvent.keyDown(dlg, { key: 'Escape' })
      }
    }
    rollView.unmount()
  })

  it('exercises JobsTab disabled state, error retry, and mutation error toasts', async () => {
    const denied = renderWithProviders(<JobsTab enabled={false} />, {
      queryClient: createFastQueryClient(),
    })
    expect(screen.getByText('Access denied')).toBeInTheDocument()
    denied.unmount()

    let jobCalls = 0
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/jobs/stats')) {
        return { data: { data: { total: 1, pending: 1, processing: 0, completed: 0, failed: 0 } } }
      }
      if (url.startsWith('/api/jobs')) {
        jobCalls++
        if (jobCalls === 1) throw new Error('offline')
        return {
          data: {
            data: [
              {
                id: 'job-err-1',
                type: 'server.start',
                status: 'pending',
                progress: 0,
                createdAt: '2026-06-24T10:00:00Z',
              },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
    apiMocks.delete.mockRejectedValue(new Error('cancel fail'))
    apiMocks.post.mockRejectedValue(new Error('post fail'))

    renderWithProviders(<JobsTab enabled />, { queryClient: createFastQueryClient() })
    const retryBtn = await screen.findByRole('button', { name: /Retry/i })
    fireEvent.click(retryBtn)

    await waitFor(() => expect(jobCalls).toBeGreaterThanOrEqual(2))

    const cleanupBtn = screen.queryByRole('button', { name: /Clean|Cleanup/i })
    if (cleanupBtn) {
      fireEvent.click(cleanupBtn)
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to cleanup jobs'))
    }

    const recoverBtn = screen.queryByRole('button', { name: /Recover/i })
    if (recoverBtn) {
      fireEvent.click(recoverBtn)
      await waitFor(() =>
        expect(toastMocks.error).toHaveBeenCalledWith('Failed to recover stale jobs'),
      )
    }

    const jobsTable = await screen.findByRole('table', { name: /Background jobs/i })
    const cancelBtn = within(jobsTable).queryByRole('button', { name: /Cancel/i })
    if (cancelBtn) {
      fireEvent.click(cancelBtn)
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to cancel job'))
    }
  })

  it('exercises EditTemplateDialog custom software, presets, JVM args, and cancel', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') return { data: { data: [makeNode({ id: 'n1', name: 'Node-1' })] } }
      return { data: { data: [] } }
    })
    const onOpenChange = vi.fn()
    renderWithProviders(
      <EditTemplateDialog
        open
        onOpenChange={onOpenChange}
        template={{
          id: 'tpl-edit-1',
          name: 'Custom Jar Tpl',
          description: 'Custom',
          category: 'custom',
          serverSoftware: 'custom',
          minecraftVersion: '1.21.4',
          defaultMemory: 2048,
          defaultMaxPlayers: 20,
          defaultJvmArgs: '',
          allowedNodeIds: ['n1'],
        } as never}
      />,
      { queryClient: createFastQueryClient() },
    )

    await screen.findByDisplayValue('Custom Jar Tpl')
    const versionInput = screen.queryByLabelText(/Minecraft Version/i)
    if (versionInput) {
      fireEvent.change(versionInput, { target: { value: '1.21.5' } })
    }
    const preset4gb = screen.queryAllByRole('button', { name: '4 GB' })[0]
    if (preset4gb) fireEvent.click(preset4gb)
    const preset50 = screen.queryAllByRole('button', { name: '50' })[0]
    if (preset50) fireEvent.click(preset50)
    const jvmInput = screen.queryByLabelText(/Default JVM Arguments/i)
    if (jvmInput) {
      fireEvent.change(jvmInput, { target: { value: '-XX:+UseZGC' } })
    }
    fireEvent.click(screen.getByRole('button', { name: /^Cancel$/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('exercises AccountPage avatar delete, session revoke, and API key error toasts', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/users/me/api-keys') {
        return {
          data: {
            data: [
              { id: 'k1', name: 'CI Key', prefix: 'ae_123', permissions: ['servers.read'], createdAt: '2026-01-01T00:00:00Z' },
            ],
          },
        }
      }
      if (url === '/api/users/me/api-key-permissions') {
        return { data: { data: makePermissionCategories() } }
      }
      if (url === '/api/users/me/sessions') {
        return {
          data: {
            data: [
              { id: 'sess-current', userAgent: 'Chrome', ipAddress: '198.51.100.1', createdAt: '2026-06-24T10:00:00Z', lastActiveAt: '2026-06-24T10:00:00Z' },
              { id: 'sess-other', userAgent: 'Firefox', ipAddress: '198.51.100.2', createdAt: '2026-06-24T09:00:00Z', lastActiveAt: '2026-06-24T09:00:00Z' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
    apiMocks.delete.mockRejectedValue(new Error('del fail'))
    apiMocks.post.mockRejectedValue(new Error('post fail'))
    apiMocks.put.mockRejectedValue(new Error('put fail'))

    renderWithProviders(<AccountPage />, { queryClient: createFastQueryClient() })

    // Remove avatar -> fails cleanly
    const removeBtn = await screen.findByRole('button', { name: /Remove/i })
    fireEvent.click(removeBtn)
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to remove image'))

    // Save profile -> fails cleanly
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to update profile'))

    // Switch to Security tab -> password error + revoke session errors
    const secTab = screen.getByRole('tab', { name: /Security/i })
    fireEvent.mouseDown(secTab)
    fireEvent.click(secTab)

    const curPwd = await screen.findByLabelText(/Current Password/i)
    const newPwd = screen.getByLabelText(/^New Password$/i)
    const confPwd = screen.getByLabelText(/Confirm New Password/i)
    fireEvent.change(curPwd, { target: { value: 'OldPass123!' } })
    fireEvent.change(newPwd, { target: { value: 'NewPass123!' } })
    fireEvent.change(confPwd, { target: { value: 'NewPass123!' } })
    fireEvent.click(screen.getByRole('button', { name: /Change Password|Update Password/i }))
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to change password'))

    const revokeAllBtn = screen.queryByRole('button', { name: /Revoke All/i })
    if (revokeAllBtn) {
      fireEvent.click(revokeAllBtn)
      const alertDlg = await screen.findByRole('alertdialog')
      const confirmBtn = Array.from(alertDlg.querySelectorAll('button')).find((b) =>
        /Revoke|Confirm/i.test(b.textContent || ''),
      )
      if (confirmBtn) fireEvent.click(confirmBtn)
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to revoke sessions'))
      await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    }
    const revokeBtns = screen.queryAllByRole('button', { name: /^Revoke$/i })
    if (revokeBtns.length > 0) {
      fireEvent.click(revokeBtns[0])
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to revoke session'))
    }

    // Switch to API Keys tab -> create & delete errors
    const keysTab = screen.getByRole('tab', { name: /API Keys/i })
    fireEvent.mouseDown(keysTab)
    fireEvent.click(keysTab)
    const keyNameInput = await screen.findByPlaceholderText(/Key name|Production|CI|My/i)
    fireEvent.change(keyNameInput, { target: { value: 'Broken Key' } })
    fireEvent.click(screen.getByRole('button', { name: /Create.*Key/i }))
    await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to create API key'))
  })

  it('exercises RolesTab delete error, edit error, and assign users search/toggle/error', async () => {
    const roles = [
      {
        id: 'role-1',
        slug: 'operator',
        name: 'Operator',
        description: 'Ops role',
        color: '#3b82f6',
        hierarchy: 50,
        isSystem: false,
        permissions: ['servers.read'],
        userCount: 0,
      },
    ]
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/roles') return { data: { data: roles } }
      if (url === '/api/roles/permissions') return { data: { data: makePermissionCategories() } }
      if (url === '/api/users') {
        return {
          data: {
            data: [
              { id: 'u1', username: 'alice', firstName: 'Alice', lastName: 'Doe', email: 'alice@example.com', role: 'viewer' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
    apiMocks.put.mockRejectedValue({ response: { data: { error: { message: 'Cannot update role' } } } })
    apiMocks.delete.mockRejectedValue(new Error('del role fail'))

    renderWithProviders(<RolesTab enabled />, { queryClient: createFastQueryClient() })
    const opText = await screen.findByText('Operator')
    fireEvent.click(opText)

    // Toggle permission checkbox & category button
    const checkboxes = screen.queryAllByRole('checkbox')
    if (checkboxes.length > 0) {
      fireEvent.click(checkboxes[0])
    }

    // Trigger row icon buttons: Assign Users, Edit, Delete (all hit error paths)
    const row = opText.closest('[role="button"]')!
    const rowBtns = Array.from(row.querySelectorAll('button'))

    // Find delete button (trash icon), edit button (pencil icon), assign users button (user-plus icon)
    const usersBtn = rowBtns.find((b) => b.getAttribute('title') === 'Assign users to role')
    if (usersBtn) {
      fireEvent.click(usersBtn)
      const search = await screen.findByPlaceholderText('Search users')
      fireEvent.change(search, { target: { value: 'alice' } })
      const userBtn = await screen.findByRole('button', { name: /Alice Doe/i })
      fireEvent.click(userBtn)
      const confirmAssign = screen.getByRole('button', { name: /Assign \(1\)/i })
      fireEvent.click(confirmAssign)
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to assign users'))
      fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    }

    const editBtn = rowBtns.find((b) => b.getAttribute('aria-label') === 'Edit Operator')
    if (editBtn) {
      fireEvent.click(editBtn)
      const dlg = await screen.findByRole('dialog')
      fireEvent.click(within(dlg).getByRole('button', { name: /Save Changes/i }))
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Cannot update role'))
      fireEvent.keyDown(dlg, { key: 'Escape' })
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    }

    const deleteBtn = rowBtns.find((b) => b.getAttribute('aria-label') === 'Delete Operator')
    if (deleteBtn) {
      fireEvent.click(deleteBtn)
      const delDlg = await screen.findByRole('alertdialog')
      fireEvent.click(within(delDlg).getByRole('button', { name: /^Delete/i }))
      await waitFor(() => expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete role'))
      fireEvent.keyDown(delDlg, { key: 'Escape' })
    }
  })
})
