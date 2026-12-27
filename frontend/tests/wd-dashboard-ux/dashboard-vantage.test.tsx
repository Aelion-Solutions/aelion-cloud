import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { JobStatus, JobType, ServerManagementType, ServerStatus, type Server as CloudServer } from '@aelion/shared'
import { normalizeServerFromApi, type NormalizedServer } from '@/lib/server-normalize'
import { DashboardActivityPanel } from '@/app/(dashboard)/dashboard/dashboard-activity-panel'
import { DashboardCapacityLedger } from '@/app/(dashboard)/dashboard/dashboard-secondary-column'
import { DashboardServersLedger } from '@/app/(dashboard)/dashboard/dashboard-servers-ledger'
import { IncidentStrip } from '@/app/(dashboard)/dashboard/incident-strip'
import {
  formatDeltaBaseline,
  mapServerStatusToLedgerStatus,
  mapServerStatusToTone,
} from '@/app/(dashboard)/dashboard/dashboard-helpers'
import DashboardPage from '@/app/(dashboard)/dashboard/page'
import { useConnectionStore } from '@/stores/connection'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks, makeDetailedNode, makeNodeServer } from '../w2-admin/helpers'

vi.mock('@/components/dialogs/create-server-dialog', () => ({
  CreateServerDialog: ({
    open,
    onOpenChange,
  }: {
    open: boolean
    onOpenChange: (next: boolean) => void
  }) =>
    open ? (
      <div role="dialog" aria-label="Deploy server dialog">
        <button type="button" onClick={() => onOpenChange(false)}>
          Close deploy dialog
        </button>
      </div>
    ) : null,
}))

describe('Vantage V2 Dashboard helpers', () => {
  it('maps server statuses to LedgerRowStatus and StatusTone consistently', () => {
    const mk = (status: ServerStatus) =>
      normalizeServerFromApi(
        makeNodeServer({ status, liveStatus: undefined }) as never,
      ) as NormalizedServer<CloudServer>

    expect(mapServerStatusToLedgerStatus(mk(ServerStatus.RUNNING))).toBe('live')
    expect(mapServerStatusToTone(mk(ServerStatus.RUNNING))).toBe('live')

    expect(mapServerStatusToLedgerStatus(mk(ServerStatus.CRASHED))).toBe('fault')
    expect(mapServerStatusToTone(mk(ServerStatus.ERROR))).toBe('fault')

    expect(mapServerStatusToLedgerStatus(mk(ServerStatus.STARTING))).toBe('active')
    expect(mapServerStatusToLedgerStatus(mk(ServerStatus.RESTARTING))).toBe('active')
    expect(mapServerStatusToLedgerStatus(mk(ServerStatus.STOPPING))).toBe('active')

    expect(mapServerStatusToLedgerStatus(mk(ServerStatus.STOPPED))).toBe('muted')
    expect(mapServerStatusToTone(mk(ServerStatus.STOPPED))).toBe('neutral')
  })

  it('formats explicit baseline deltas safely across ranges', () => {
    expect(formatDeltaBaseline(112.4, 100, '7d')).toBe('+12.4% vs 7d avg')
    expect(formatDeltaBaseline(90, 100, '24h')).toBe('-10.0% vs 24h avg')
    expect(formatDeltaBaseline(10, 0, '1h')).toBeUndefined()
    expect(formatDeltaBaseline(Number.NaN, 100, '24h')).toBeUndefined()
  })
})

describe('DashboardServersLedger', () => {
  const servers = [
    normalizeServerFromApi(
      makeNodeServer({
        id: 'srv-1',
        name: 'skyblock-02',
        status: ServerStatus.CRASHED,
        liveStatus: 'crashed',
        nodeId: 'node-1',
        currentPlayers: 0,
        maxPlayers: 80,
        memory: 4096,
      }) as never,
    ),
    normalizeServerFromApi(
      makeNodeServer({
        id: 'srv-2',
        name: 'lobby-01',
        status: ServerStatus.RUNNING,
        liveStatus: 'running',
        nodeId: 'node-1',
        currentPlayers: 48,
        maxPlayers: 100,
        memory: 4096,
      }) as never,
    ),
    normalizeServerFromApi(
      makeNodeServer({
        id: 'srv-3',
        name: 'auto-01',
        status: ServerStatus.RUNNING,
        liveStatus: 'running',
        managementType: ServerManagementType.GROUP,
        nodeId: 'node-2',
        currentPlayers: 12,
        maxPlayers: 64,
        memory: 512,
      }) as never,
    ),
  ]

  const nodeMap = new Map([
    ['node-1', 'eu-central-01'],
    ['node-2', 'eu-central-02'],
  ])

  it('renders status-line rows, neutral Console/Inspect actions, binary memory, and live filter', () => {
    const onServerAction = vi.fn()
    const onRetry = vi.fn()
    const onDeployServer = vi.fn()

    const { container } = renderWithProviders(
      <DashboardServersLedger
        servers={servers}
        runningCount={2}
        nodeNameById={nodeMap}
        isLoading={false}
        isError={false}
        isFetching={false}
        canCreateServers
        actionBusyId={null}
        onServerAction={onServerAction}
        onRetry={onRetry}
        onDeployServer={onDeployServer}
      />,
    )

    // Inset left 2px status-colored vertical lines (no legacy green dots)
    expect(container.querySelectorAll('.ae-status-line').length).toBeGreaterThan(0)
    expect(screen.getByText('2 running')).toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: 'Inspect' })[0]).toHaveAttribute(
      'href',
      '/servers/srv-1',
    )
    expect(screen.getAllByRole('link', { name: 'Console' })[0]).toHaveAttribute(
      'href',
      '/servers/srv-2',
    )
    expect(screen.getAllByText('4.0 GiB').length).toBeGreaterThan(0)
    expect(screen.getAllByText('512 MiB').length).toBeGreaterThan(0)

    // Placeholder has zero trailing ellipsis
    const filterInput = screen.getByPlaceholderText('Filter servers')
    fireEvent.change(filterInput, { target: { value: 'eu-central-02' } })
    expect(screen.getAllByText('auto-01').length).toBeGreaterThan(0)
    expect(screen.queryByText('skyblock-02')).not.toBeInTheDocument()

    // Empty filter match
    fireEvent.change(filterInput, { target: { value: 'nonexistent-realm' } })
    expect(screen.getByText('No matching servers')).toBeInTheDocument()

    // Clear filter and trigger restart
    fireEvent.change(filterInput, { target: { value: '' } })
    fireEvent.click(screen.getAllByTitle('Restart')[0]!)
    expect(onServerAction).toHaveBeenCalledWith('srv-2', 'restart')
  })

  it('renders loading, error retry, and empty deploy CTA states', () => {
    const onRetry = vi.fn()
    const onDeployServer = vi.fn()

    const { rerender } = renderWithProviders(
      <DashboardServersLedger
        runningCount={0}
        nodeNameById={new Map()}
        isLoading
        isError={false}
        isFetching={false}
        canCreateServers
        actionBusyId={null}
        onServerAction={vi.fn()}
        onRetry={onRetry}
        onDeployServer={onDeployServer}
      />,
    )
    expect(screen.queryByText('No servers yet')).not.toBeInTheDocument()

    rerender(
      <DashboardServersLedger
        runningCount={0}
        nodeNameById={new Map()}
        isLoading={false}
        isError
        error={new Error('network error')}
        isFetching={false}
        canCreateServers
        actionBusyId={null}
        onServerAction={vi.fn()}
        onRetry={onRetry}
        onDeployServer={onDeployServer}
      />,
    )
    expect(screen.getByText('Failed to load servers')).toBeInTheDocument()
    expect(screen.getByText('Control plane connection unavailable')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(onRetry).toHaveBeenCalledTimes(1)

    rerender(
      <DashboardServersLedger
        servers={[]}
        runningCount={0}
        nodeNameById={new Map()}
        isLoading={false}
        isError={false}
        isFetching={false}
        canCreateServers
        actionBusyId={null}
        onServerAction={vi.fn()}
        onRetry={onRetry}
        onDeployServer={onDeployServer}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Deploy server' }))
    expect(onDeployServer).toHaveBeenCalledTimes(1)
  })
})

describe('DashboardCapacityLedger', () => {
  const baseMetrics = {
    allocatableMemory: 81920,
    allocatedMemory: 76000,
    memoryPercent: 92.8,
    memoryWarningAt: 85,
    memoryCriticalAt: 95,
    hostMemory: { total: 98304, used: 95000, available: 3304, usedPercent: 96.6 },
    hostDisk: { total: 512000, used: 470000, available: 42000, usedPercent: 91.8 },
    totalDisk: 512000,
    allocatedDisk: 470000,
    diskPercent: 91.8,
    nodeOnlinePercent: 50,
    onlineNodes: 1,
    serversRunningPercent: 75,
    runningServers: 3,
    crashedServers: 1,
  }

  it('renders loading, empty node state with CTA, pending host memory, and threshold tones', () => {
    const { rerender, container } = renderWithProviders(
      <DashboardCapacityLedger
        permissions={{ canReadServers: true, canReadNodes: true, canCreateNodes: true }}
        nodesQuery={{ isLoading: true, isError: false }}
        metrics={baseMetrics}
      />,
    )
    expect(container.querySelector('[data-slot="allocation-ledger-loading"]')).not.toBeNull()

    rerender(
      <DashboardCapacityLedger
        permissions={{ canReadServers: true, canReadNodes: true, canCreateNodes: true }}
        nodesQuery={{ isLoading: false, isError: false }}
        nodes={[]}
        metrics={baseMetrics}
      />,
    )
    expect(screen.getByText('No nodes registered')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Add a node' })).toHaveAttribute('href', '/nodes')

    rerender(
      <DashboardCapacityLedger
        permissions={{ canReadServers: true, canReadNodes: true, canCreateNodes: false }}
        nodesQuery={{ isLoading: false, isError: false }}
        nodes={[makeDetailedNode({ id: 'n1', name: 'eu-01' }), makeDetailedNode({ id: 'n2', name: 'eu-02' })]}
        servers={[normalizeServerFromApi(makeNodeServer() as never)]}
        metrics={baseMetrics}
      />,
    )
    expect(screen.getByText('2 nodes')).toBeInTheDocument()
    expect(screen.getByText('Memory allocated')).toBeInTheDocument()
    expect(screen.getByText('Host memory')).toBeInTheDocument()
    expect(screen.getByText('Servers running')).toBeInTheDocument()

    // Verify semantic threshold tones for critical/warn/live bars
    const meters = Array.from(document.querySelectorAll('[data-slot="progress-meter"]'))
    const toneByLabel = Object.fromEntries(
      meters.map((el) => [
        el.querySelector('[role="progressbar"]')?.getAttribute('aria-label') ?? '',
        el.getAttribute('data-tone'),
      ]),
    )
    expect(toneByLabel['Memory allocated']).toBe('fault')
    expect(toneByLabel['Host memory']).toBe('fault')
    expect(toneByLabel['Disk allocated']).toBe('fault')
    expect(toneByLabel['Host disk']).toBe('fault')
    expect(toneByLabel['Nodes online']).toBe('warn')
    expect(toneByLabel['Servers running']).toBe('fault')

    // Healthy & elevated utilization + 100% availability -> live / warn semantic colors
    rerender(
      <DashboardCapacityLedger
        permissions={{ canReadServers: true, canReadNodes: true, canCreateNodes: false }}
        nodesQuery={{ isLoading: false, isError: false }}
        nodes={[makeDetailedNode({ id: 'n1', name: 'eu-01' }), makeDetailedNode({ id: 'n2', name: 'eu-02' })]}
        servers={[normalizeServerFromApi(makeNodeServer() as never)]}
        metrics={{
          ...baseMetrics,
          memoryPercent: 73.2,
          hostMemory: { total: 98304, used: 64782, available: 33522, usedPercent: 65.9 },
          diskPercent: 77.8,
          hostDisk: { total: 512000, used: 249344, available: 262656, usedPercent: 48.7 },
          nodeOnlinePercent: 100,
          onlineNodes: 2,
          serversRunningPercent: 100,
          runningServers: 1,
          crashedServers: 0,
        }}
      />,
    )
    const healthyToneByLabel = Object.fromEntries(
      Array.from(document.querySelectorAll('[data-slot="progress-meter"]')).map((el) => [
        el.querySelector('[role="progressbar"]')?.getAttribute('aria-label') ?? '',
        el.getAttribute('data-tone'),
      ]),
    )
    expect(healthyToneByLabel['Memory allocated']).toBe('warn')
    expect(healthyToneByLabel['Host memory']).toBe('live')
    expect(healthyToneByLabel['Disk allocated']).toBe('warn')
    expect(healthyToneByLabel['Host disk']).toBe('live')
    expect(healthyToneByLabel['Nodes online']).toBe('live')
    expect(healthyToneByLabel['Servers running']).toBe('live')

    // 0% availability when total > 0 -> fault
    rerender(
      <DashboardCapacityLedger
        permissions={{ canReadServers: true, canReadNodes: true, canCreateNodes: false }}
        nodesQuery={{ isLoading: false, isError: false }}
        nodes={[makeDetailedNode({ id: 'n1', name: 'eu-01' })]}
        servers={[normalizeServerFromApi(makeNodeServer() as never)]}
        metrics={{
          ...baseMetrics,
          nodeOnlinePercent: 0,
          onlineNodes: 0,
          serversRunningPercent: 0,
          runningServers: 0,
          crashedServers: 0,
        }}
      />,
    )
    const zeroToneByLabel = Object.fromEntries(
      Array.from(document.querySelectorAll('[data-slot="progress-meter"]')).map((el) => [
        el.querySelector('[role="progressbar"]')?.getAttribute('aria-label') ?? '',
        el.getAttribute('data-tone'),
      ]),
    )
    expect(zeroToneByLabel['Nodes online']).toBe('fault')
    expect(zeroToneByLabel['Servers running']).toBe('fault')

    // Pending host memory usage renders gracefully
    rerender(
      <DashboardCapacityLedger
        permissions={{ canReadServers: false, canReadNodes: true, canCreateNodes: false }}
        nodesQuery={{ isLoading: false, isError: false }}
        nodes={[makeDetailedNode({ id: 'n1', name: 'eu-01' })]}
        metrics={{
          ...baseMetrics,
          allocatableMemory: 0,
          totalDisk: 0,
          hostMemory: { total: 16384, used: null, available: null, usedPercent: null },
          hostDisk: null,
        }}
      />,
    )
    expect(screen.getByText('16.0 GiB · usage pending')).toBeInTheDocument()
  })
})

describe('DashboardActivityPanel', () => {
  it('renders null when user lacks audit and job permissions, and handles loading/empty/open tab', () => {
    const { rerender } = renderWithProviders(
      <DashboardActivityPanel
        canReadAudit={false}
        canReadJobs={false}
        activityQuery={{ isLoading: false, isError: false }}
        jobsQuery={{ isLoading: false, isError: false }}
        activeJobs={[]}
        recentFailedJobs={[]}
      />,
    )
    expect(screen.queryByRole('region', { name: 'Recent activity' })).not.toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Jobs' })).not.toBeInTheDocument()

    rerender(
      <DashboardActivityPanel
        canReadAudit
        canReadJobs
        activityQuery={{ isLoading: true, isError: false }}
        jobsQuery={{ isLoading: true, isError: false }}
        activeJobs={[]}
        recentFailedJobs={[]}
      />,
    )
    expect(screen.getByRole('region', { name: 'Recent activity' })).toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'Jobs' })).toBeInTheDocument()

    sessionStorage.clear()
    fireEvent.click(screen.getByRole('link', { name: /Open/i }))
    expect(sessionStorage.getItem('settings-tab')).toBe('jobs')
  })
})

describe('IncidentStrip additional operational signals & Dashboard Deploy Server CTA', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    useConnectionStore.setState({ status: 'connected', consecutiveFailures: 0, errorMessage: null })
  })

  it('surfaces locked nodes, read-only open circuits, error groups, resource pressure, and failed jobs in VigilStrip', () => {
    renderWithProviders(
      <IncidentStrip
        nodes={[
          makeDetailedNode({ id: 'n-lock', name: 'eu-locked', isConnected: true, isLocked: true }),
        ]}
        groups={[
          {
            id: 'g-ro',
            name: 'ReadOnlyArena',
            scaling: { enabled: true, healCircuitOpen: true },
          } as never,
          {
            id: 'g-err',
            name: 'BrokenGroup',
            status: 'error',
          } as never,
        ]}
        recentFailedJobs={[
          {
            id: 'j1',
            type: JobType.SERVER_START,
            status: JobStatus.FAILED,
            progress: 0,
            createdAt: '2026-07-01T10:00:00.000Z',
          } as never,
        ]}
        memoryPercent={96}
        memoryWarningAt={85}
        memoryCriticalAt={95}
        hostMemory={{ total: 32768, used: 29000, available: 3768, usedPercent: 88.5 }}
        diskPercent={92}
        canReadNodes
        canReadGroups
        canUpdateGroups={false}
        canReadServers={false}
        canReadPlugins={false}
        canReadJobs
      />,
      { queryClient: createFastQueryClient() },
    )

    expect(screen.getByRole('link', { name: /eu-locked.*Locked/i })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /ReadOnlyArena.*Inspect circuit/i })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /BrokenGroup.*Inspect/i })).toBeInTheDocument()
    expect(screen.getByText('Critical (96%)')).toBeInTheDocument()
    expect(screen.getByText('Elevated (89%)')).toBeInTheDocument()
    expect(screen.getByText('High (92%)')).toBeInTheDocument()
    const failedJobsLink = screen.getByRole('link', { name: /1 failed job.*View jobs/i })
    fireEvent.click(failedJobsLink)
    expect(sessionStorage.getItem('settings-tab')).toBe('jobs')
  })

  it('opens and closes CreateServerDialog from the PageBand Deploy server CTA', async () => {
    apiMocks.get.mockResolvedValue({ data: { data: [] } })

    renderWithProviders(<DashboardPage />, { queryClient: createFastQueryClient() })

    fireEvent.click(await screen.findByRole('button', { name: /Deploy server/i }))
    expect(screen.getByRole('dialog', { name: 'Deploy server dialog' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Close deploy dialog' }))
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Deploy server dialog' })).not.toBeInTheDocument()
    })
  })
})
