import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { CreateNodeDialog } from '@/components/dialogs/create-node-dialog'
import { EditNodeDialog } from '@/components/dialogs/edit-node-dialog'
import { NodeAuthDialog } from '@/components/dialogs/node-auth-dialog'
import { NodeMigrationDialog } from '@/components/dialogs/node-migration-dialog'
import { NodeRemoteConfigDialog } from '@/components/dialogs/node-remote-config-dialog'
import { NodeResourcesDialog } from '@/components/dialogs/node-resources-dialog'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { clickTab, installRadixDomMocks, makeDialogNode } from './helpers'

describe('CreateNodeDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
    })
  })

  it('creates a node, advances to daemon registration step with token, supports back/done, and handles token error', async () => {
    apiMocks.post
      .mockResolvedValueOnce({
        data: { data: { id: 'node-new', name: 'Edge-EU-01', hostname: 'node-01.example.com' } },
      })
      .mockResolvedValueOnce({
        data: { data: { token: 'reg-tok-abc123', expiresAt: '2026-12-26T00:00:00.000Z' } },
      })

    const onOpenChange = vi.fn()
    renderWithProviders(<CreateNodeDialog open onOpenChange={onOpenChange} />)

    fireEvent.change(screen.getByLabelText(/Node Name/i), { target: { value: 'Edge-EU-01' } })
    fireEvent.change(screen.getByLabelText(/Hostname \/ IP/i), {
      target: { value: 'node-01.example.com' },
    })
    fireEvent.change(screen.getByLabelText(/Location/i), { target: { value: 'Frankfurt' } })
    fireEvent.change(screen.getByLabelText(/Memory \(MB\)/i), { target: { value: '16384' } })
    fireEvent.change(screen.getByLabelText(/Disk \(MB\)/i), { target: { value: '204800' } })

    fireEvent.click(screen.getByRole('button', { name: /Create & Continue/i }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/nodes',
        expect.objectContaining({
          name: 'Edge-EU-01',
          hostname: 'node-01.example.com',
          location: 'Frankfurt',
          resources: { memory: 16384, disk: 204800 },
        }),
      )
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-new/registration-token')
    })

    expect(await screen.findByText(/This token can only be used once/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Copy to clipboard/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Copied to clipboard')
    })

    // Go back to step 1 and close via Done after advancing again
    fireEvent.click(screen.getByRole('button', { name: /Back/i }))
    expect(screen.getByText('Add Node')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('advances to registration fallback when token generation fails', async () => {
    apiMocks.post
      .mockResolvedValueOnce({
        data: { data: { id: 'node-2', name: 'Edge-EU-02', hostname: '203.0.113.10' } },
      })
      .mockRejectedValueOnce(new Error('token service down'))

    const onOpenChange = vi.fn()
    renderWithProviders(<CreateNodeDialog open onOpenChange={onOpenChange} />)

    fireEvent.change(screen.getByLabelText(/Node Name/i), { target: { value: 'Edge-EU-02' } })
    fireEvent.change(screen.getByLabelText(/Hostname \/ IP/i), {
      target: { value: '203.0.113.10' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Create & Continue/i }))

    expect(
      await screen.findByText(/Failed to generate registration token/i),
    ).toBeInTheDocument()
    expect(toastMocks.error).toHaveBeenCalledWith('Failed to generate token: Unknown error')

    fireEvent.click(screen.getByRole('button', { name: /^Done$/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('toasts error when node creation fails', async () => {
    apiMocks.post.mockRejectedValueOnce(new Error('name taken'))
    renderWithProviders(<CreateNodeDialog open onOpenChange={vi.fn()} />)

    fireEvent.change(screen.getByLabelText(/Node Name/i), { target: { value: 'Dup-Node' } })
    fireEvent.change(screen.getByLabelText(/Hostname \/ IP/i), {
      target: { value: 'node-02.example.com' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Create & Continue/i }))

    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create node')
    })
  })
})

describe('EditNodeDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('populates existing node data, submits updates preserving tags/ports, and handles errors', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()
    const node = makeDialogNode()

    const { rerender } = renderWithProviders(
      <EditNodeDialog node={node} open onOpenChange={onOpenChange} />,
    )

    expect(screen.getByDisplayValue('Edge-01')).toBeInTheDocument()
    expect(screen.getByDisplayValue('8')).toBeDisabled()

    fireEvent.change(screen.getByLabelText(/Node Name/i), { target: { value: 'Edge-01-Updated' } })
    fireEvent.change(screen.getByLabelText(/Hostname \/ IP/i), {
      target: { value: '203.0.113.20' },
    })
    fireEvent.change(screen.getByLabelText(/Location/i), { target: { value: 'US-East' } })
    fireEvent.change(screen.getByLabelText(/Memory \(MB\)/i), { target: { value: '32768' } })
    fireEvent.change(screen.getByLabelText(/Disk \(MB\)/i), { target: { value: '600000' } })

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/nodes/node-1', {
        name: 'Edge-01-Updated',
        hostname: '203.0.113.20',
        location: 'US-East',
        resources: { memory: 32768, disk: 600000 },
        tags: ['eu', 'ssd'],
        reservedPorts: [25565],
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Node updated successfully')
    expect(onOpenChange).toHaveBeenCalledWith(false)

    // Node without CPU shows pending daemon text; API failure toasts
    apiMocks.put.mockRejectedValueOnce(new Error('save failed'))
    rerender(
      <EditNodeDialog
        node={makeDialogNode({ id: 'node-2', resources: { cpu: 0, memory: 4096, disk: 20480 } })}
        open
        onOpenChange={onOpenChange}
      />,
    )
    expect(screen.getByDisplayValue('Pending daemon connection')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update node')
    })

    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})

describe('NodeAuthDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()
  const node = { id: 'node-1', name: 'Edge-01', hostname: 'node-01.example.com' }

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('displays registered status, security lock/rotation warnings, revokes, and generates token', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          nodeId: 'node-1',
          nodeName: 'Edge-01',
          isRegistered: true,
          keyFingerprint: 'sha256:abcdef0123456789deadbeef',
          keyCreatedAt: '2026-01-01T00:00:00.000Z',
          keyRotationDue: '2026-06-01T00:00:00.000Z',
          keyRotationOverdue: true,
          lastAuthAt: '2026-06-20T00:00:00.000Z',
          authFailures: 4,
          isLocked: true,
          lockedUntil: '2026-12-26T00:00:00.000Z',
          hasPendingToken: true,
          tokenExpiresAt: '2026-12-26T01:00:00.000Z',
        },
      },
    })
    apiMocks.post.mockResolvedValueOnce({ data: { success: true } })

    const onOpenChange = vi.fn()
    renderWithProviders(<NodeAuthDialog node={node} open onOpenChange={onOpenChange} />)

    expect(await screen.findByText('Registered')).toBeInTheDocument()
    expect(screen.getByText('Node Locked')).toBeInTheDocument()
    expect(screen.getByText('Key Rotation Recommended')).toBeInTheDocument()

    // Refresh & Revoke Registration (gated behind confirmation dialog)
    fireEvent.click(screen.getByRole('button', { name: /Refresh/i }))
    fireEvent.click(screen.getByRole('button', { name: /Revoke Registration/i }))
    expect(await screen.findByText('Revoke node registration?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Confirm Revoke/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-1/revoke')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Node registration revoked')

    // Revoke error branch
    apiMocks.post.mockRejectedValueOnce(new Error('revoke failed'))
    fireEvent.click(screen.getByRole('button', { name: /Revoke Registration/i }))
    fireEvent.click(await screen.findByRole('button', { name: /Confirm Revoke/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to revoke registration')
    })

    // Switch to Register tab: warnings visible, generate token, then reset
    clickTab(/^Register$/i)
    expect(await screen.findByText('Node Already Registered')).toBeInTheDocument()
    expect(screen.getByText('Pending Token')).toBeInTheDocument()

    apiMocks.post.mockResolvedValueOnce({
      data: { data: { token: 'new-node-token-99', expiresAt: '2026-12-27T00:00:00.000Z' } },
    })
    fireEvent.click(screen.getByRole('button', { name: /Generate Registration Token/i }))
    expect(await screen.findByText('Registration Token Generated')).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith('Registration token generated')

    fireEvent.click(screen.getByRole('button', { name: /Generate New Token/i }))
    expect(await screen.findByRole('button', { name: /Generate Registration Token/i })).toBeInTheDocument()

    // Token generation failure branch
    apiMocks.post.mockRejectedValueOnce(new Error('err'))
    fireEvent.click(screen.getByRole('button', { name: /Generate Registration Token/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to generate token')
    })

    const closeBtns = screen.getAllByRole('button', { name: /^Close$/i })
    fireEvent.click(closeBtns[0]!)
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('displays not-registered status and fallback error state when status query returns null', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          nodeId: 'node-2',
          nodeName: 'Edge-02',
          isRegistered: false,
          keyFingerprint: null,
          keyCreatedAt: null,
          keyRotationDue: null,
          keyRotationOverdue: false,
          lastAuthAt: null,
          authFailures: 0,
          isLocked: false,
          lockedUntil: null,
          hasPendingToken: false,
          tokenExpiresAt: null,
        },
      },
    })
    const { unmount } = renderWithProviders(
      <NodeAuthDialog
        node={{ id: 'node-2', name: 'Edge-02', hostname: 'node-02.example.com' }}
        open
        onOpenChange={vi.fn()}
      />,
    )
    expect(await screen.findByText('Not Registered')).toBeInTheDocument()
    unmount()

    apiMocks.get.mockRejectedValueOnce(new Error('network'))
    renderWithProviders(
      <NodeAuthDialog
        node={{ id: 'node-3', name: 'Edge-03', hostname: 'node-03.example.com' }}
        open
        onOpenChange={vi.fn()}
      />,
    )
    expect(await screen.findByText('Failed to load authentication status')).toBeInTheDocument()
  })
})

describe('NodeMigrationDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()
  const node = {
    id: 'node-1',
    name: 'Edge-01',
    hostname: 'node-01.example.com',
    isRegistered: true,
  }

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('requires exact confirmation text, initiates migration, displays new token, and handles errors', async () => {
    const onOpenChange = vi.fn()
    renderWithProviders(<NodeMigrationDialog node={node} open onOpenChange={onOpenChange} />)

    const initiateBtn = screen.getByRole('button', { name: /Initiate Migration/i })
    expect(initiateBtn).toBeDisabled()

    const confirmInput = screen.getByLabelText(/Confirmation/i)
    fireEvent.change(confirmInput, { target: { value: 'migrate wrong' } })
    expect(initiateBtn).toBeDisabled()

    fireEvent.change(confirmInput, { target: { value: 'MIGRATE Edge-01' } })
    expect(initiateBtn).not.toBeDisabled()

    // Error branch first
    apiMocks.post.mockRejectedValueOnce(new Error('cannot migrate'))
    fireEvent.click(initiateBtn)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to initiate migration')
    })

    // Success branch
    apiMocks.post.mockResolvedValueOnce({
      data: {
        data: {
          success: true,
          token: 'mig-tok-xyz',
          expiresAt: '2026-12-28T00:00:00.000Z',
        },
      },
    })
    fireEvent.click(initiateBtn)

    expect(await screen.findByText('Migration Initiated')).toBeInTheDocument()
    expect(toastMocks.success).toHaveBeenCalledWith(
      'Migration initiated! Use the new token to register the daemon.',
    )

    fireEvent.click(screen.getByRole('button', { name: /^Done$/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})

describe('NodeRemoteConfigDialog & tabs', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          version: 4,
          pushedAt: '2026-06-24T12:00:00.000Z',
          config: {
            resources: {
              cpuWarningThreshold: 80,
              memoryWarningThreshold: 85,
              diskWarningThreshold: 90,
            },
            java: { autoDetect: true, preferredVersion: 21 },
            backups: { autoBackup: false, interval: 86400000, maxBackups: 5, compress: true },
            heartbeat: { interval: 30000, timeout: 90000 },
            console: { bufferSize: 1000, flushInterval: 100 },
            features: { metricsCollection: true, autoUpdate: false, debugMode: false },
          },
        },
      },
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('edits all four tabs (Resources, Snapshots, Performance, Features), saves, pushes, and handles offline/errors', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { data: { pushed: true } } })
    apiMocks.post.mockResolvedValueOnce({ data: { data: { pushed: true } } })

    const { rerender } = renderWithProviders(
      <NodeRemoteConfigDialog
        node={{ id: 'node-1', name: 'Edge-01', isConnected: true }}
        open
        onOpenChange={vi.fn()}
      />,
    )

    expect(await screen.findByText('v4')).toBeInTheDocument()
    expect(screen.getByText('Connected')).toBeInTheDocument()

    const saveBtn = screen.getByRole('button', { name: /^Save$/i })
    expect(saveBtn).toBeDisabled()

    // Resources tab: preferred Java input + auto-detect switch
    const javaInput = screen.getByLabelText(/Preferred Java Version/i)
    fireEvent.change(javaInput, { target: { value: '17' } })
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument()
    expect(saveBtn).not.toBeDisabled()
    fireEvent.click(screen.getByRole('switch'))

    // Snapshots tab: enable Auto Snapshot, update interval, max snapshots, compress switch
    clickTab(/Snapshots/i)
    const snapSwitches = await screen.findAllByRole('switch')
    fireEvent.click(snapSwitches[0]!)
    const intervalInput = screen.getByLabelText(/Snapshot Interval/i)
    expect(intervalInput).not.toBeDisabled()
    fireEvent.change(intervalInput, { target: { value: '12' } })
    fireEvent.change(screen.getByLabelText(/Max Snapshots to Keep/i), { target: { value: '10' } })
    fireEvent.click(snapSwitches[1]!)

    // Performance tab: heartbeat & console inputs
    clickTab(/Performance/i)
    fireEvent.change(await screen.findByLabelText(/Heartbeat Interval/i), { target: { value: '20' } })
    fireEvent.change(screen.getByLabelText(/Heartbeat Timeout/i), { target: { value: '60' } })
    fireEvent.change(screen.getByLabelText(/Console Buffer Size/i), { target: { value: '2000' } })
    fireEvent.change(screen.getByLabelText(/Flush Interval/i), { target: { value: '250' } })

    // Features tab: toggle all three feature switches
    clickTab(/Features/i)
    const featureSwitches = await screen.findAllByRole('switch')
    for (const sw of featureSwitches) {
      fireEvent.click(sw)
    }

    // Save changes
    fireEvent.click(saveBtn)
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/nodes/node-1/remote-config',
        expect.objectContaining({
          config: expect.objectContaining({
            java: expect.objectContaining({ preferredVersion: 17, autoDetect: false }),
            backups: expect.objectContaining({
              autoBackup: true,
              interval: 12 * 3600000,
              maxBackups: 10,
              compress: false,
            }),
            heartbeat: { interval: 20000, timeout: 60000 },
            console: { bufferSize: 2000, flushInterval: 250 },
            features: { metricsCollection: false, autoUpdate: true, debugMode: true },
          }),
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Configuration saved and pushed to daemon')

    // Push config success + error
    fireEvent.click(screen.getByRole('button', { name: /Push Config/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-1/remote-config/push')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Configuration pushed to daemon')

    apiMocks.post.mockRejectedValueOnce(new Error('timeout'))
    fireEvent.click(screen.getByRole('button', { name: /Push Config/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to push configuration')
    })

    // Offline node disables Push Config and shows offline save toast + error toast
    rerender(
      <NodeRemoteConfigDialog
        node={{ id: 'node-1', name: 'Edge-01', isConnected: false }}
        open
        onOpenChange={vi.fn()}
      />,
    )
    expect(screen.getByText('Offline')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Push Config/i })).toBeDisabled()

    fireEvent.click(screen.getAllByRole('switch')[0]!)
    apiMocks.put.mockResolvedValueOnce({ data: { data: { pushed: false } } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Configuration saved (daemon offline)')
    })

    fireEvent.click(screen.getAllByRole('switch')[0]!)
    apiMocks.put.mockRejectedValueOnce(new Error('save err'))
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to save configuration')
    })
  })
})

describe('NodeResourcesDialog extra branches', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.put.mockReset()
  })

  it('toggles CPU overallocation, updates reserved disk & cores, and handles save error', async () => {
    apiMocks.put.mockRejectedValueOnce(new Error('backend error'))
    const onOpenChange = vi.fn()
    const node = makeDialogNode()

    const { unmount } = renderWithProviders(
      <NodeResourcesDialog node={node} open onOpenChange={onOpenChange} />,
    )

    fireEvent.click(screen.getByLabelText(/Allow overallocating CPU cores/i))

    clickTab(/System Reserves/i)
    fireEvent.change(await screen.findByLabelText(/Reserved Disk/i), { target: { value: '20480' } })
    fireEvent.change(screen.getByLabelText(/Reserved CPU Cores/i), { target: { value: '2' } })

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update resources')
    })

    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
    unmount()

    // Shows warning and disables save when maxAllocatableRam is below allocated memory
    renderWithProviders(
      <NodeResourcesDialog
        node={makeDialogNode({ maxAllocatableRam: 2048 })}
        open
        onOpenChange={vi.fn()}
      />,
    )
    expect(screen.getByText(/Cannot set below currently allocated amount/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Save Changes/i })).toBeDisabled()
  })
})
