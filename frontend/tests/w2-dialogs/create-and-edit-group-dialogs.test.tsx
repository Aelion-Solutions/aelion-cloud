import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import type { RestServerGroup } from '@aelion/shared'
import { CreateGroupDialog } from '@/components/dialogs/create-group-dialog'
import { EditGroupDialog } from '@/components/dialogs/edit-group-dialog'
import { GroupAccessDialog } from '@/components/dialogs/group-access-dialog'
import { DeleteGroupDialog } from '@/components/dialogs/delete-group-dialog'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { chooseSelectOption, installRadixDomMocks } from './helpers'

describe('CreateGroupDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') {
        return { data: { data: [{ id: 'tpl-1', name: 'Paper Lobby' }] } }
      }
      if (url === '/api/nodes') {
        return {
          data: {
            data: [
              { id: 'node-1', name: 'Edge-01' },
              { id: 'node-2', name: 'Edge-02' },
            ],
          },
        }
      }
      if (url === '/api/servers') {
        return { data: { data: [{ id: 'proxy-1', name: 'Velocity-01', software: 'velocity' }] } }
      }
      return { data: { data: [] } }
    })
  })

  it('creates an autoscaled group with node targeting, proxy registration, and handles API errors', async () => {
    apiMocks.post.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    renderWithProviders(<CreateGroupDialog open onOpenChange={onOpenChange} />)

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/templates')
    })

    // Submit disabled until template selected
    const submitBtn = screen.getByRole('button', { name: /Create Group/i })
    expect(submitBtn).toBeDisabled()

    fireEvent.change(screen.getByLabelText(/Group Name/i), { target: { value: 'skywars-pool' } })
    fireEvent.change(screen.getByLabelText(/Description/i), {
      target: { value: 'Autoscaled skywars arenas' },
    })

    // Comboboxes: [0] Server Type, [1] Template, [2] Proxy server, [3] Proxy role, [4] Player distribution
    const combos = screen.getAllByRole('combobox')
    await chooseSelectOption(combos[1]!, 'Paper Lobby')
    expect(submitBtn).not.toBeDisabled()

    await chooseSelectOption(screen.getByLabelText(/Proxy server/i), 'Velocity-01')
    await chooseSelectOption(combos[4]!, /Round robin/i)

    // Pick preferred and excluded nodes via GroupNodeSelector popovers
    const nodePickers = screen.getAllByRole('button', { name: /Select nodes/i })
    fireEvent.click(nodePickers[0]!)
    fireEvent.click(await screen.findByText('Edge-01'))
    fireEvent.click(nodePickers[1]!)
    fireEvent.click(await screen.findByText('Edge-02'))

    // Enable autoscaling and customize thresholds
    fireEvent.click(screen.getByLabelText(/Scaling off/i))
    fireEvent.change(screen.getByLabelText(/Min Instances/i), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText(/Max Instances/i), { target: { value: '10' } })
    fireEvent.change(screen.getByLabelText(/Min Servers With Players/i), { target: { value: '1' } })
    fireEvent.change(screen.getByLabelText(/Scale Up Threshold/i), { target: { value: '80' } })
    fireEvent.change(screen.getByLabelText(/Scale Down Threshold/i), { target: { value: '20' } })
    fireEvent.change(screen.getByLabelText(/Evaluation Period/i), { target: { value: '45' } })
    fireEvent.change(screen.getByLabelText(/Cooldown Period/i), { target: { value: '90' } })
    fireEvent.change(screen.getByLabelText(/Scale Up By/i), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText(/Scale Down By/i), { target: { value: '1' } })

    fireEvent.click(submitBtn)

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/groups',
        expect.objectContaining({
          name: 'skywars-pool',
          description: 'Autoscaled skywars arenas',
          templateId: 'tpl-1',
          playerDistribution: 'round_robin',
          scaling: expect.objectContaining({
            enabled: true,
            minInstances: 2,
            maxInstances: 10,
            minNonEmpty: 1,
            scaleUpThreshold: 80,
            scaleDownThreshold: 20,
            evaluationPeriod: 45,
            cooldownPeriod: 90,
            scaleUpIncrement: 2,
            scaleDownIncrement: 1,
          }),
          serverConfig: expect.objectContaining({
            proxyServerId: 'proxy-1',
            proxyMode: true,
          }),
          nodeSelector: {
            preferredNodes: ['node-1'],
            excludeNodes: ['node-2'],
          },
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Server group created successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('toasts an error when group creation fails', async () => {
    apiMocks.post.mockRejectedValueOnce(new Error('duplicate'))
    renderWithProviders(<CreateGroupDialog open onOpenChange={vi.fn()} />)

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/templates')
    })

    await chooseSelectOption(screen.getAllByRole('combobox')[1]!, 'Paper Lobby')
    fireEvent.change(screen.getByLabelText(/Group Name/i), { target: { value: 'dup-pool' } })
    fireEvent.click(screen.getByRole('button', { name: /Create Group/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create group')
    })
  })
})

describe('EditGroupDialog extra coverage', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  const group: RestServerGroup = {
    id: 'grp-2',
    name: 'Arenas',
    description: 'Arena pool',
    type: 'minigame',
    templateId: 'tpl-1',
    status: 'active',
    playerDistribution: 'balance',
    scaling: {
      enabled: true,
      minInstances: 1,
      maxInstances: 6,
      minNonEmpty: 0,
      scaleUpThreshold: 75,
      scaleDownThreshold: 25,
      evaluationPeriod: 60,
      cooldownPeriod: 120,
      scaleUpIncrement: 1,
      scaleDownIncrement: 1,
    },
    serverConfig: {
      memory: 2048,
      cores: 2,
      maxPlayers: 40,
      version: '1.21.1',
    },
    nodeSelector: {
      preferredNodes: ['node-1'],
      excludeNodes: [],
    },
  }

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') {
        return { data: { data: [{ id: 'tpl-1', name: 'Arena Tpl' }, { id: 'tpl-2', name: 'Arena v2' }] } }
      }
      if (url === '/api/nodes') {
        return { data: { data: [{ id: 'node-1', name: 'Edge-01' }] } }
      }
      return { data: { data: [] } }
    })
  })

  it('edits all scaling thresholds, clears version override, removes preferred node badge, and submits', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    renderWithProviders(<EditGroupDialog group={group} open onOpenChange={onOpenChange} />)

    expect(await screen.findByDisplayValue('Arenas')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Description/i), { target: { value: 'Updated arenas' } })
    fireEvent.change(screen.getByLabelText(/Minecraft Version Override/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Min Instances/i), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText(/Min Servers With Players/i), { target: { value: '1' } })
    fireEvent.change(screen.getByLabelText(/Scale Up Threshold/i), { target: { value: '85' } })
    fireEvent.change(screen.getByLabelText(/Scale Down Threshold/i), { target: { value: '15' } })
    fireEvent.change(screen.getByLabelText(/Evaluation Period/i), { target: { value: '30' } })
    fireEvent.change(screen.getByLabelText(/Cooldown Period/i), { target: { value: '90' } })
    fireEvent.change(screen.getByLabelText(/Scale Up By/i), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText(/Scale Down By/i), { target: { value: '2' } })

    // Remove preferred node chip via X button inside badge
    const badge = await screen.findByText('Edge-01')
    const removeBtn = badge.querySelector('button')
    if (removeBtn) fireEvent.click(removeBtn)

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/groups/grp-2',
        expect.objectContaining({
          description: 'Updated arenas',
          scaling: expect.objectContaining({
            minInstances: 2,
            minNonEmpty: 1,
            scaleUpThreshold: 85,
            scaleDownThreshold: 15,
            evaluationPeriod: 30,
            cooldownPeriod: 90,
            scaleUpIncrement: 2,
            scaleDownIncrement: 2,
          }),
          nodeSelector: expect.objectContaining({ preferredNodes: [] }),
        }),
      )
    })
    const putPayload = apiMocks.put.mock.calls[0]?.[1] as { serverConfig?: { version?: string } }
    expect(putPayload.serverConfig?.version).toBeUndefined()
    expect(toastMocks.success).toHaveBeenCalledWith('Server group updated successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})

describe('GroupAccessDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups/grp-1/members') {
        return {
          data: {
            data: [
              {
                id: 'gm-1',
                userId: 'u-1',
                level: 'viewer',
                username: 'alice',
                email: 'alice@example.com',
              },
            ],
          },
        }
      }
      if (url === '/api/users') {
        return {
          data: {
            data: [
              { id: 'u-1', username: 'alice', email: 'alice@example.com' },
              { id: 'u-2', username: 'bob', email: 'bob@example.com' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
  })

  it('adds a member, updates an existing member level, removes a member, and reports API errors', async () => {
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.delete.mockResolvedValue({ data: { success: true } })

    renderWithProviders(
      <GroupAccessDialog groupId="grp-1" groupName="Lobbies" open onOpenChange={vi.fn()} />,
    )

    expect(await screen.findByText('alice')).toBeInTheDocument()

    // Add member bob as operator
    const combos = screen.getAllByRole('combobox')
    await chooseSelectOption(combos[0]!, /bob/i)
    await chooseSelectOption(combos[1]!, 'operator')
    fireEvent.click(screen.getByRole('button', { name: /^Add$/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/groups/grp-1/members/u-2', {
        level: 'operator',
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Member access updated')

    // Update alice's level to owner
    await chooseSelectOption(screen.getAllByRole('combobox')[2]!, 'owner')
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/groups/grp-1/members/u-1', {
        level: 'owner',
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Access level updated')

    // Open remove confirmation dialog and confirm deletion
    const trashBtns = screen.getAllByRole('button').filter((b) => b.querySelector('svg.lucide-trash-2'))
    fireEvent.click(trashBtns[0]!)
    expect(await screen.findByText('Remove member access?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Remove$/i }))

    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/groups/grp-1/members/u-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Member removed')

    // Error paths for update and remove
    apiMocks.put.mockRejectedValueOnce(new Error('forbidden'))
    await chooseSelectOption(screen.getAllByRole('combobox')[2]!, 'operator')
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update access level')
    })

    apiMocks.delete.mockRejectedValueOnce(new Error('err'))
    fireEvent.click(trashBtns[0]!)
    fireEvent.click(await screen.findByRole('button', { name: /^Remove$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to remove member')
    })
  })

  it('renders empty state when a group has no explicit members', async () => {
    apiMocks.get.mockResolvedValue({ data: { data: [] } })
    renderWithProviders(
      <GroupAccessDialog groupId="grp-empty" groupName="Empty" open onOpenChange={vi.fn()} />,
    )
    expect(await screen.findByText(/No explicit members/i)).toBeInTheDocument()
  })
})

describe('DeleteGroupDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()
  const group = { id: 'grp-1', name: 'Lobbies' } as RestServerGroup

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('releases assigned servers before allowing deletion and handles release/delete errors', async () => {
    apiMocks.post.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    const { rerender } = renderWithProviders(
      <DeleteGroupDialog group={group} serverCount={2} open onOpenChange={onOpenChange} />,
    )

    expect(screen.getByText(/still has 2 servers assigned/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^Delete$/i })).toBeDisabled()

    fireEvent.click(screen.getByRole('button', { name: /Release all servers/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-1/release-servers')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Servers released from group')

    // Release error branch
    apiMocks.post.mockRejectedValueOnce(new Error('busy'))
    fireEvent.click(screen.getByRole('button', { name: /Release all servers/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to release servers')
    })

    // With 0 servers, Delete is enabled and handles success + error
    apiMocks.delete.mockRejectedValueOnce(new Error('conflict'))
    rerender(<DeleteGroupDialog group={group} serverCount={0} open onOpenChange={onOpenChange} />)
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete group')
    })

    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/groups/grp-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Server group deleted successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
