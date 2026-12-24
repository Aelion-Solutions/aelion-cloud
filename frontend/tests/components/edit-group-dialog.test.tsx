import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import type { RestServerGroup } from '@aelion/shared'
import { EditGroupDialog } from '@/components/dialogs/edit-group-dialog'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

describe('EditGroupDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  const group: RestServerGroup = {
    id: 'grp-1',
    name: 'Lobby Fleet',
    description: 'Main lobby pool',
    type: 'lobby',
    templateId: 'tpl-1',
    status: 'active',
    playerDistribution: 'balance',
    scaling: {
      enabled: true,
      minInstances: 1,
      maxInstances: 5,
      minNonEmpty: 1,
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
      maxPlayers: 50,
      version: '1.21.1',
      proxyServerId: 'proxy-1',
      proxyRole: 'lobby',
    },
    nodeSelector: {
      preferredNodes: ['node-1'],
      excludeNodes: [],
    },
  }

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') {
        return { data: { data: [{ id: 'tpl-1', name: 'Lobby Template' }] } }
      }
      if (url === '/api/nodes') {
        return { data: { data: [{ id: 'node-1', name: 'Edge-01' }] } }
      }
      if (url === '/api/servers') {
        return { data: { data: [{ id: 'proxy-1', name: 'Velocity-01', software: 'velocity', type: 'proxy' }] } }
      }
      return { data: { data: [] } }
    })
  })

  it('loads group fields, edits scaling & version override, submits PUT, and handles failure', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    renderWithProviders(<EditGroupDialog group={group} open onOpenChange={onOpenChange} />)

    expect(await screen.findByDisplayValue('Lobby Fleet')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Group Name/i), { target: { value: 'Lobby Fleet v2' } })
    fireEvent.change(screen.getByLabelText(/Minecraft Version Override/i), {
      target: { value: '1.21.4' },
    })
    fireEvent.change(screen.getByLabelText(/Max Instances/i), { target: { value: '8' } })

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/groups/grp-1',
        expect.objectContaining({
          name: 'Lobby Fleet v2',
          status: 'active',
          scaling: expect.objectContaining({ enabled: true, maxInstances: 8 }),
          serverConfig: expect.objectContaining({
            version: '1.21.4',
            proxyServerId: 'proxy-1',
            proxyRole: 'lobby',
            proxyMode: true,
          }),
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Server group updated successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Disabling scaling sends paused status; API error shows toast
    apiMocks.put.mockRejectedValueOnce(new Error('bad request'))
    fireEvent.click(screen.getByLabelText(/Autoscaled group/i))
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update group')
    })
  })
})
