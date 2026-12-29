import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import '../utils/rpc-subscription-mock'
import { MetricsTab } from '@/app/(dashboard)/servers/[id]/_components/metrics-tab'
import { NodeMetricsPanel } from '@/app/(dashboard)/nodes/[id]/_components/node-metrics-panel'
import { GracefulServerActionDialog } from '@/components/dialogs/graceful-server-action-dialog'
import { NodeDrainDialog } from '@/components/dialogs/node-drain-dialog'
import { NodeDrainStatusBanner } from '@/app/(dashboard)/nodes/[id]/_components/node-drain-status-banner'
import { isGroupHealCircuitOpen } from '@/app/(dashboard)/groups/_components/group-helpers'
import GroupsPage from '@/app/(dashboard)/groups/page'
import { useAuthStore } from '@/stores/auth'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { renderWithProviders } from '../utils/render'
import { testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks } from '../w2-admin/helpers'

vi.mock('recharts', () => ({
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="recharts-container">{children}</div>
  ),
  AreaChart: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  Area: () => null,
  CartesianGrid: () => null,
  XAxis: () => null,
  YAxis: () => null,
  Tooltip: ({ content }: { content?: (props: { active: boolean; label: string; payload: Array<{ value: number; dataKey: string; name: string }> }) => React.ReactNode }) =>
    content
      ? content({
          active: true,
          label: '10:00',
          payload: [
            { value: 19.8, dataKey: 'tps', name: 'TPS' },
            { value: 22.4, dataKey: 'mspt', name: 'MSPT' },
          ],
        })
      : null,
}))

describe('F2 — Historical Server Metrics (TPS/MSPT) & Historical Node Metrics', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('fetches historical server metrics across ranges and displays TPS/MSPT charts', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/servers/srv-1/metrics')) {
        return {
          data: {
            data: {
              range: url.includes('7d') ? '7d' : '1h',
              resolution: url.includes('7d') ? '1h' : '1m',
              points: [
                {
                  timestamp: '2026-07-01T10:00:00.000Z',
                  cpuPercent: 34.2,
                  memoryBytes: 1024 * 1024 * 1536,
                  players: 14,
                  tps: 19.8,
                  mspt: 22.4,
                },
              ],
            },
          },
        }
      }
      return { data: { data: null } }
    })

    renderWithProviders(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.RUNNING}
        allocatedMemoryMb={4096}
      />,
      { queryClient: createFastQueryClient() },
    )

    expect(await screen.findByText('1m buckets')).toBeInTheDocument()
    expect(screen.getByText('34.2%')).toBeInTheDocument()
    expect(screen.getByText('Memory (38%)')).toBeInTheDocument()
    expect(screen.getByText('1536 / 4096 MB')).toBeInTheDocument()
    expect(screen.getByText('14')).toBeInTheDocument()
    expect(screen.getByText('19.8 / 22.4ms')).toBeInTheDocument()
    expect(screen.getAllByTestId('recharts-container')).toHaveLength(4)

    fireEvent.click(screen.getByRole('button', { name: '7d' }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/servers/srv-1/metrics?range=7d')
    })
    expect(await screen.findByText('1h buckets')).toBeInTheDocument()
  })

  it('renders historical metrics banner even when server is stopped if points exist', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          range: '1h',
          resolution: '1m',
          points: [
            {
              timestamp: '2026-07-01T10:00:00.000Z',
              cpuPercent: 12,
              memoryBytes: 1024 * 1024 * 512,
              players: 0,
              tps: 20,
              mspt: 10,
            },
          ],
        },
      },
    })

    renderWithProviders(
      <MetricsTab
        serverId="srv-stopped"
        serverStatus={ServerStatus.STOPPED}
        allocatedMemoryMb={2048}
      />,
      { queryClient: createFastQueryClient() },
    )

    expect(
      await screen.findByText(/Server is not running\. Displaying stored historical metrics/i),
    ).toBeInTheDocument()
  })

  it('renders NodeMetricsPanel focal TelemetryStage across metrics & ranges and empty state on 404', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          range: '24h',
          resolution: '1m',
          points: [
            {
              timestamp: '2026-07-01T10:00:00.000Z',
              cpuPercent: 45.5,
              memoryUsedMb: 8192,
              memoryTotalMb: 32768,
              diskUsedMb: 20480,
              diskTotalMb: 102400,
              serverCount: 4,
              playerCount: 32,
            },
          ],
        },
      },
    })

    const { unmount } = renderWithProviders(<NodeMetricsPanel nodeId="node-1" />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('Node telemetry')).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'CPU usage' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Memory used' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Disk used' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Servers & players' })).toBeInTheDocument()
    expect(screen.getByText('Peak 45.5%')).toBeInTheDocument()

    // Switch metric tabs (Memory -> Disk -> Players)
    fireEvent.click(screen.getByRole('tab', { name: 'Memory used' }))
    expect(screen.getByText('Peak 8.0 GiB')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: 'Disk used' }))
    expect(screen.getByText('Peak 20.0 GiB')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: 'Servers & players' }))
    expect(screen.getByText('Peak 32 players')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: '7d' }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/nodes/node-1/metrics?range=7d')
    })
    unmount()

    apiMocks.get.mockRejectedValueOnce({ response: { status: 404 } })
    renderWithProviders(<NodeMetricsPanel nodeId="node-2" />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText(/No historical node metrics/i)).toBeInTheDocument()
  })
})

describe('F8 — GracefulServerActionDialog', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('submits gracefulDrain payload with countdown preset and custom message', async () => {
    apiMocks.get.mockResolvedValue({
      data: { data: [{ id: 'grp-lobby', name: 'Main Lobby' }] },
    })
    const onConfirm = vi.fn()

    renderWithProviders(
      <GracefulServerActionDialog
        open
        onOpenChange={vi.fn()}
        serverName="Survival-01"
        initialAction="stop"
        allowStop
        loading={false}
        onConfirm={onConfirm}
      />,
      { queryClient: createFastQueryClient() },
    )

    expect(screen.getByText('Graceful Stop (Drain)')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '60s' }))
    fireEvent.change(screen.getByLabelText(/Broadcast Message/i), {
      target: { value: 'Maintenance reboot soon' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Start Graceful Stop' }))

    expect(onConfirm).toHaveBeenCalledWith('stop', {
      gracefulDrain: true,
      countdownSeconds: 60,
      message: 'Maintenance reboot soon',
    })
  })
})

describe('R4 — NodeDrainDialog & NodeDrainStatusBanner', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('cordons and drains a node with stopStandalone option', async () => {
    apiMocks.post.mockResolvedValue({ data: { success: true } })
    const onOpenChange = vi.fn()

    const { rerender } = renderWithProviders(
      <NodeDrainDialog
        open
        onOpenChange={onOpenChange}
        node={{ id: 'node-1', name: 'Edge-01' }}
        mode="cordon"
      />,
      { queryClient: createFastQueryClient() },
    )

    fireEvent.change(screen.getByLabelText(/Maintenance Reason/i), {
      target: { value: 'Kernel patch' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Cordon Node' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-1/cordon', {
        reason: 'Kernel patch',
      })
    })

    rerender(
      <NodeDrainDialog
        open
        onOpenChange={onOpenChange}
        node={{ id: 'node-1', name: 'Edge-01' }}
        mode="drain"
      />,
    )

    fireEvent.click(screen.getByLabelText(/Stop standalone servers/i))
    fireEvent.change(screen.getByLabelText(/Player Evacuation Grace Timeout/i), {
      target: { value: '90' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Drain Node' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-1/drain', {
        stopStandalone: true,
        graceTimeoutSeconds: 90,
      })
    })
  })

  it('displays live NodeDrainStatusBanner with blocking standalone servers and Undrain action', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          nodeId: 'node-1',
          nodeName: 'Edge-01',
          isDraining: true,
          phase: 'blocked',
          remainingServers: 1,
          remainingPlayers: 3,
          drainReason: 'OS upgrade',
          blockingStandalone: [
            { id: 'srv-smp', name: 'SMP-World', status: 'running', currentPlayers: 3 },
          ],
        },
      },
    })
    apiMocks.post.mockResolvedValue({ data: { success: true } })

    renderWithProviders(
      <NodeDrainStatusBanner nodeId="node-1" isDraining canUpdate onOpenDrainDialog={vi.fn()} />,
      { queryClient: createFastQueryClient() },
    )

    expect(await screen.findByText('Node Maintenance Active')).toBeInTheDocument()
    expect(screen.getByText('Blocked')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /SMP-World/i })).toHaveAttribute(
      'href',
      '/servers/srv-smp',
    )

    fireEvent.click(screen.getByRole('button', { name: /Undrain/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-1/drain/stop')
      expect(toastMocks.success).toHaveBeenCalledWith(
        'Node undrained — accepting new server placements',
      )
    })
  })

  it('renders cordoned, draining, and drained phases in NodeDrainStatusBanner', async () => {
    const onOpenDrainDialog = vi.fn()
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          nodeId: 'node-2',
          nodeName: 'Edge-02',
          isDraining: true,
          phase: 'cordoned',
          remainingServers: 2,
          remainingPlayers: 5,
          blockingStandalone: [],
        },
      },
    })
    const { unmount } = renderWithProviders(
      <NodeDrainStatusBanner nodeId="node-2" isDraining canUpdate onOpenDrainDialog={onOpenDrainDialog} />,
      { queryClient: createFastQueryClient() },
    )
    expect(await screen.findByText('Cordoned')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Drain \(Evacuate\)/i }))
    expect(onOpenDrainDialog).toHaveBeenCalledTimes(1)
    unmount()

    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          nodeId: 'node-3',
          nodeName: 'Edge-03',
          isDraining: true,
          phase: 'drained',
          remainingServers: 0,
          remainingPlayers: 0,
          blockingStandalone: [],
        },
      },
    })
    renderWithProviders(
      <NodeDrainStatusBanner nodeId="node-3" isDraining canUpdate={false} onOpenDrainDialog={vi.fn()} />,
      { queryClient: createFastQueryClient() },
    )
    expect(await screen.findByText('Drained')).toBeInTheDocument()
  })

  it('shows a drain that was started somewhere else', async () => {
    const status = {
      nodeId: 'node-4',
      nodeName: 'Edge-04',
      isDraining: false,
      phase: 'idle',
      remainingServers: 1,
      remainingPlayers: 0,
      blockingStandalone: [],
    }
    apiMocks.get.mockResolvedValueOnce({ data: { data: status } })
    const banner = (isDraining: boolean) => (
      <NodeDrainStatusBanner
        nodeId="node-4"
        isDraining={isDraining}
        canUpdate
        onOpenDrainDialog={vi.fn()}
      />
    )
    const { rerender } = renderWithProviders(banner(false), {
      queryClient: createFastQueryClient(),
    })
    await waitFor(() => expect(apiMocks.get).toHaveBeenCalled())
    expect(screen.queryByText('Node Maintenance Active')).not.toBeInTheDocument()

    apiMocks.get.mockResolvedValue({
      data: { data: { ...status, isDraining: true, phase: 'draining' } },
    })
    rerender(banner(true))
    expect(await screen.findByText('Draining')).toBeInTheDocument()
  })
})

describe('R1 & R2 — Groups Cancel Rollout & Reset Heal Circuit', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    useAuthStore.setState({ user: testAdmin, isAuthenticated: true, isHydrated: true })
    useUIPreferencesStore.setState({
      groupsViewMode: 'grid',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
    })
  })

  it('detects healCircuitOpen and executes Cancel Rollout and Reset Heal Circuit actions', async () => {
    const groupWithRolloutAndCircuit = {
      id: 'grp-ops',
      name: 'Skywars Pool',
      type: 'minigame',
      templateId: 'tpl-1',
      status: 'error',
      mode: 'autoscaled',
      servers: ['srv-1'],
      scaling: {
        enabled: true,
        minInstances: 1,
        maxInstances: 4,
        cooldownPeriod: 120,
        healCircuitOpen: true,
      },
      templateDrift: {
        detected: true,
        currentTemplateId: 'tpl-1',
        currentRevision: 5,
        deployedTemplateId: 'tpl-1',
        deployedRevision: 4,
        staleServerCount: 2,
        rolloutActive: true,
        rolloutMode: 'gradual',
        templateFileCount: 10,
        templateEmpty: false,
      },
      serverConfig: { memory: 1024, maxPlayers: 20 },
    }

    expect(isGroupHealCircuitOpen(groupWithRolloutAndCircuit as never)).toBe(true)

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: [groupWithRolloutAndCircuit] } }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: groupWithRolloutAndCircuit } })

    renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })

    expect(await screen.findByText('Heal circuit open')).toBeInTheDocument()
    expect(screen.queryByText(/Template rollout in progress/i)).not.toBeInTheDocument()
    expect(screen.getByText(/Template rollout stopped/i)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Reset Heal Circuit/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-ops/heal-circuit/reset')
      expect(toastMocks.success).toHaveBeenCalledWith('Heal circuit breaker reset')
    })

    fireEvent.click(screen.getByRole('button', { name: /Cancel Rollout/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-ops/template-rollout/cancel')
      expect(toastMocks.success).toHaveBeenCalledWith('Template rollout cancelled')
    })

    // Also verify List view renders the Heal circuit open badge cleanly
    fireEvent.click(screen.getByRole('button', { name: 'List view' }))
    const table = await screen.findByRole('table')
    expect(within(table).getByText('Heal circuit open')).toBeInTheDocument()
  })

  it('renders em-dash instead of undefined scaling bounds in Groups list view', async () => {
    const groupWithMissingBounds = {
      id: 'grp-nobounds',
      name: 'Event Pool',
      type: 'minigame',
      templateId: 'tpl-1',
      status: 'active',
      mode: 'autoscaled',
      servers: [],
      scaling: {
        enabled: true,
      },
      serverConfig: { memory: 1024, maxPlayers: 20 },
    }

    useUIPreferencesStore.setState({
      groupsViewMode: 'list',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
    })

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: [groupWithMissingBounds] } }
      return { data: { data: [] } }
    })

    renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    const table = await screen.findByRole('table')
    const row = within(table).getByText('Event Pool').closest('tr')!
    expect(within(row).getByText('—')).toBeInTheDocument()
    expect(within(row).queryByText(/undefined/i)).not.toBeInTheDocument()
  })
})
