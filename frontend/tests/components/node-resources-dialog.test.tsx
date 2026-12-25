import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { NodeResourcesDialog } from '@/components/dialogs/node-resources-dialog'
import { renderWithProviders } from '../utils/render'
import { makeNode } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'

describe('NodeResourcesDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  const node = makeNode({
    id: 'node-1',
    name: 'Edge-01',
    resources: { cpu: 8, memory: 16384, disk: 500_000 },
    allocatedResources: { cpu: 2, memory: 4096, disk: 50_000 },
    reservedRam: 1024,
    reservedDisk: 10240,
    reservedCores: 1,
    portRangeStart: 25565,
    portRangeEnd: 25665,
    reservedPorts: [25565],
    tags: ['eu'],
  })

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('toggles overallocation switches, updates reserves and network ports, validates port range, and saves', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()

    renderWithProviders(<NodeResourcesDialog node={node} open onOpenChange={onOpenChange} />)

    expect(screen.getByText(/Resource Limits - Edge-01/i)).toBeInTheDocument()

    // Toggle RAM overallocation switch on Limits tab
    const ramSwitch = screen.getByLabelText(/Allow overallocating RAM/i)
    fireEvent.click(ramSwitch)

    // Switch to System Reserves tab and change reserved RAM
    fireEvent.mouseDown(screen.getByRole('tab', { name: /System Reserves/i }))
    fireEvent.click(screen.getByRole('tab', { name: /System Reserves/i }))
    const reservedRamInput = await screen.findByLabelText(/Reserved RAM/i)
    fireEvent.change(reservedRamInput, { target: { value: '2048' } })

    // Switch to Network tab and test invalid port range first
    fireEvent.mouseDown(screen.getByRole('tab', { name: /Network/i }))
    fireEvent.click(screen.getByRole('tab', { name: /Network/i }))
    const startPort = await screen.findByLabelText(/Port Range Start/i)
    const endPort = screen.getByLabelText(/Port Range End/i)
    const reservedPorts = screen.getByLabelText(/Reserved Ports/i)

    fireEvent.change(startPort, { target: { value: '26000' } })
    fireEvent.change(endPort, { target: { value: '25500' } })
    expect(screen.getByText('Invalid range')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    expect(toastMocks.error).toHaveBeenCalledWith(
      'Port range start must be less than or equal to end',
    )
    expect(apiMocks.put).not.toHaveBeenCalled()

    // Fix range and set reserved ports, then save
    fireEvent.change(startPort, { target: { value: '25565' } })
    fireEvent.change(endPort, { target: { value: '25600' } })
    fireEvent.change(reservedPorts, { target: { value: '25565, 25577, bad' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/nodes/node-1',
        expect.objectContaining({
          reservedRam: 2048,
          allowMemoryOverallocation: true,
          portRangeStart: 25565,
          portRangeEnd: 25600,
          reservedPorts: [25565, 25577],
          tags: ['eu'],
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Node resources updated')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
