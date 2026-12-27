import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import { normalizeServerFromApi } from '@/lib/server-normalize'
import { FleetMetricsPanel } from '@/app/(dashboard)/dashboard/fleet-metrics-panel'
import { IncidentStrip } from '@/app/(dashboard)/dashboard/incident-strip'
import { HighAvailabilityCard } from '@/app/(dashboard)/admin/_components/ha-status-card'
import { OverviewTab } from '@/app/(dashboard)/admin/_components/overview-tab'
import ObservabilityPage from '@/app/docs/observability/page'
import { searchDocs } from '@/app/docs/docs-search-index'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import {
  createFastQueryClient,
  ensureRadixDomMocks,
  makeDatabaseInfoData,
  makeDetailedNode,
  makeNodeServer,
  makeSystemHealthData,
} from '../w2-admin/helpers'

vi.mock('@/components/docs', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/components/docs')>()
  return {
    ...actual,
    DocsCode: ({ code }: { code: string }) => <pre><code>{code}</code></pre>,
  }
})

vi.mock('recharts', () => ({
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="recharts-container">{children}</div>
  ),
  LineChart: ({
    children,
    data,
  }: {
    children: React.ReactNode
    data?: Array<Record<string, unknown>>
  }) => (
    <div data-testid="recharts-line-chart" data-points={data?.length ?? 0}>
      {children}
    </div>
  ),
  Line: ({ stroke, strokeWidth }: { stroke?: string; strokeWidth?: number }) => (
    <div data-testid="recharts-line" data-stroke={stroke} data-stroke-width={strokeWidth} />
  ),
  CartesianGrid: () => null,
  XAxis: () => null,
  YAxis: () => null,
  Tooltip: ({
    content,
  }: {
    content?: (props: {
      active: boolean
      label: string
      payload: Array<{
        value: number
        dataKey: string
        name: string
        payload: Record<string, unknown>
      }>
    }) => React.ReactNode
  }) =>
    content
      ? content({
          active: true,
          label: '10:05',
          payload: [
            {
              value: 42,
              dataKey: 'totalPlayers',
              name: 'Players',
              payload: {
                time: '10:05',
                totalPlayers: 42,
                runningServers: 6,
                avgCpuPercent: 31.5,
                totalCpuPercent: 189.0,
                memoryPercent: 50.0,
                memoryUsedBytes: 16 * 1024 * 1024 * 1024,
                memoryCapacityBytes: 32 * 1024 * 1024 * 1024,
                memoryUsedGib: 16,
                avgTps: 19.9,
                avgMspt: 18.2,
              },
            },
          ],
        })
      : null,
}))

describe('FleetMetricsPanel', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  const twoPointsPayload = {
    range: '24h',
    resolution: '1m',
    points: [
      {
        timestamp: '2026-07-01T10:00:00.000Z',
        totalPlayers: 28,
        runningServers: 5,
        totalCpuPercent: 120.5,
        avgCpuPercent: 24.1,
        totalMemoryBytes: 12 * 1024 * 1024 * 1024,
        totalMemoryCapacityBytes: 32 * 1024 * 1024 * 1024,
        avgTps: 20.0,
        avgMspt: 14.5,
      },
      {
        timestamp: '2026-07-01T10:05:00.000Z',
        totalPlayers: 42,
        runningServers: 6,
        totalCpuPercent: 189.0,
        avgCpuPercent: 31.5,
        totalMemoryBytes: 16 * 1024 * 1024 * 1024,
        totalMemoryCapacityBytes: 32 * 1024 * 1024 * 1024,
        avgTps: 19.9,
        avgMspt: 18.2,
      },
    ],
  }

  it('fetches fleet metrics, switches metric tabs and time ranges, and renders tooltips + sr-only table', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/metrics/fleet')) {
        return {
          data: {
            data: {
              ...twoPointsPayload,
              range: url.includes('7d') ? '7d' : '24h',
              resolution: url.includes('7d') ? '1h' : '1m',
            },
          },
        }
      }
      return { data: { data: null } }
    })

    const { container } = renderWithProviders(<FleetMetricsPanel />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByTestId('recharts-container')).toBeInTheDocument()
    expect(screen.getByText(/Peak 42/i)).toBeInTheDocument()
    expect(screen.getByText(/\+20\.0% vs 24h avg/i)).toBeInTheDocument()
    expect(screen.getByText('Players: 42')).toBeInTheDocument()
    // Accessible sr-only companion data table is rendered by TelemetryStage
    expect(container.querySelector('table.sr-only')).not.toBeNull()
    // Razor 2px Iris trace with zero gradient defs
    expect(container.querySelector('linearGradient')).toBeNull()

    // Switch to Memory & CPU tab
    fireEvent.click(screen.getByRole('tab', { name: /Memory & CPU/i }))
    expect(screen.getByText('Latest memory')).toBeInTheDocument()
    expect(screen.getAllByText(/16\.0 \/ 32\.0 GiB \(50\.0%\)/i).length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText(/Avg CPU: 31\.5%/i)).toBeInTheDocument()

    // Switch to TPS & MSPT tab
    fireEvent.click(screen.getByRole('tab', { name: /TPS & MSPT/i }))
    expect(screen.getByText('Latest avg TPS')).toBeInTheDocument()
    expect(screen.getByText(/Avg TPS: 19\.9/i)).toBeInTheDocument()

    // Switch time range to 7d
    fireEvent.click(screen.getByRole('button', { name: '7d' }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/metrics/fleet?range=7d')
    })
    expect(await screen.findByText(/Min 19\.9 TPS · 1h/i)).toBeInTheDocument()
  })

  it('shows clean empty states for <2 samples, missing tick data, 404 errors, and disabled prop', async () => {
    // 1 sample -> not enough samples
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          range: '24h',
          resolution: '1m',
          points: [twoPointsPayload.points[0]],
        },
      },
    })
    const { unmount } = renderWithProviders(<FleetMetricsPanel />, {
      queryClient: createFastQueryClient(),
    })
    expect(
      await screen.findByText('Not enough fleet metrics yet for the last 24h'),
    ).toBeInTheDocument()
    unmount()

    // 404 response -> degrades cleanly
    apiMocks.get.mockRejectedValueOnce({ response: { status: 404 } })
    const second = renderWithProviders(<FleetMetricsPanel />, {
      queryClient: createFastQueryClient(),
    })
    expect(
      await screen.findByText('Not enough fleet metrics yet for the last 24h'),
    ).toBeInTheDocument()
    second.unmount()

    // 2 samples without TPS/MSPT -> tick empty notice
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          range: '24h',
          resolution: '1m',
          points: twoPointsPayload.points.map((pt) => ({
            ...pt,
            avgTps: null,
            avgMspt: null,
            totalMemoryCapacityBytes: 0,
          })),
        },
      },
    })
    const third = renderWithProviders(<FleetMetricsPanel />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByTestId('recharts-container')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('tab', { name: /Memory & CPU/i }))
    expect(screen.getAllByText('Memory (GiB)').length).toBeGreaterThanOrEqual(1)
    fireEvent.click(screen.getByRole('tab', { name: /TPS & MSPT/i }))
    expect(screen.getByText('No fleet TPS or MSPT telemetry yet')).toBeInTheDocument()
    third.unmount()

    // Disabled -> renders nothing
    renderWithProviders(<FleetMetricsPanel enabled={false} />, {
      queryClient: createFastQueryClient(),
    })
    expect(screen.queryByText('Fleet telemetry')).not.toBeInTheDocument()
  })
})

describe('IncidentStrip', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    ensureRadixDomMocks()
  })

  it('renders nothing when the entire fleet is healthy', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          servers: [
            {
              serverId: 'srv-1',
              serverName: 'Lobby-1',
              nodeId: 'node-1',
              plugins: [{ filename: 'aero.jar', version: '1.0.0', drifted: false }],
            },
          ],
        },
      },
    })

    const { container } = renderWithProviders(
      <IncidentStrip
        nodes={[makeDetailedNode({ id: 'node-1', name: 'EU-01', isConnected: true, liveStatus: 'online' })]}
        groups={[
          {
            id: 'grp-1',
            name: 'Lobbies',
            status: 'active',
            scaling: { enabled: true, healCircuitOpen: false },
          } as never,
        ]}
        servers={[
          normalizeServerFromApi(
            makeNodeServer({
              id: 'srv-1',
              name: 'Lobby-1',
              status: ServerStatus.RUNNING,
              liveStatus: 'running',
            }) as never,
          ),
        ]}
        canReadNodes
        canReadGroups
        canUpdateGroups
        canReadServers
        canReadPlugins
      />,
      { queryClient: createFastQueryClient() },
    )

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/plugins/inventory')
    })
    expect(container.querySelector('[data-slot="vigil-strip"]')).toBeNull()
  })

  it('renders offline/draining nodes, open heal circuits with inline reset, active rollouts, crashed servers, and plugin drift', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          servers: [
            {
              serverId: 'srv-1',
              serverName: 'Lobby-1',
              nodeId: 'node-1',
              plugins: [
                { filename: 'aero.jar', version: '1.0.0', expectedVersion: '1.1.0', drifted: true },
                { filename: 'signs.jar', version: '2.0.0', expectedVersion: '2.1.0', drifted: true },
              ],
            },
          ],
        },
      },
    })
    apiMocks.post
      .mockResolvedValueOnce({ data: { data: { id: 'grp-circuit', name: 'Skywars' } } })
      .mockRejectedValueOnce(new Error('reset failed'))

    const queryClient = createFastQueryClient()
    queryClient.setQueryData(['groups'], [
      {
        id: 'grp-circuit',
        name: 'Skywars',
        scaling: { enabled: true, healCircuitOpen: true },
      },
    ])

    renderWithProviders(
      <IncidentStrip
        nodes={[
          makeDetailedNode({ id: 'node-off', name: 'EU-Offline', isConnected: false, liveStatus: 'offline' }),
          makeDetailedNode({ id: 'node-drain', name: 'US-Draining', isConnected: true, isDraining: true }),
          makeDetailedNode({ id: 'node-maint', name: 'AP-Maint', isConnected: true, status: 'MAINTENANCE' as never }),
        ]}
        groups={[
          {
            id: 'grp-circuit',
            name: 'Skywars',
            scaling: { enabled: true, healCircuitOpen: true },
          } as never,
          {
            id: 'grp-rollout',
            name: 'Bedwars',
            templateDrift: { rolloutActive: true, rolloutMode: 'gradual' },
          } as never,
        ]}
        servers={[
          normalizeServerFromApi(
            makeNodeServer({
              id: 'srv-crash',
              name: 'Survival-Crash',
              status: ServerStatus.CRASHED,
              liveStatus: 'crashed',
            }) as never,
          ),
          normalizeServerFromApi(
            makeNodeServer({
              id: 'srv-err',
              name: 'Creative-Err',
              status: ServerStatus.ERROR,
              liveStatus: 'error',
            }) as never,
          ),
        ]}
        canReadNodes
        canReadGroups
        canUpdateGroups
        canReadServers
        canReadPlugins
      />,
      { queryClient },
    )

    expect(await screen.findByRole('region', { name: /Fleet status triage/i })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /EU-Offline/i })).toHaveAttribute('href', '/nodes/node-off')
    expect(screen.getByRole('link', { name: /US-Draining/i })).toHaveAttribute('href', '/nodes/node-drain')
    expect(screen.getByRole('link', { name: /AP-Maint/i })).toHaveAttribute('href', '/nodes/node-maint')
    expect(screen.getByRole('link', { name: /Survival-Crash/i })).toHaveAttribute('href', '/servers/srv-crash')
    expect(screen.getByRole('link', { name: /Creative-Err/i })).toHaveAttribute('href', '/servers/srv-err')
    expect(screen.getByRole('link', { name: /Bedwars/i })).toHaveAttribute('href', '/groups')

    const driftLink = await screen.findByRole('link', { name: /Plugin JAR drift on 1 server/i })
    expect(driftLink).toHaveAttribute('href', '/admin?tab=plugins')
    fireEvent.click(driftLink)
    expect(sessionStorage.getItem('settings-tab')).toBe('plugins')

    // Inline Reset circuit succeeds
    const resetBtn = screen.getByRole('button', { name: /Reset circuit/i })
    fireEvent.click(resetBtn)
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-circuit/heal-circuit/reset')
      expect(toastMocks.success).toHaveBeenCalledWith('Heal circuit breaker reset')
    })

    // Second click triggers formatted error toast
    fireEvent.click(resetBtn)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Reset failed')
    })
  })
})

describe('HighAvailabilityCard & Admin OverviewTab HA integration', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  it('renders Panel coordination card with Redis locks active, humanized tasks, docs link, and copyable instance ID', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/health/detailed') {
        return { data: { data: makeSystemHealthData() } }
      }
      if (url === '/api/system/health') {
        return {
          data: {
            data: {
              status: 'ok',
              ha: {
                enabled: true,
                instanceId: 'panel-replica-eu-01',
                activeLocks: ['autoscaler', 'reconciliation', 'schedules'],
              },
            },
          },
        }
      }
      if (url === '/api/settings/database/info') {
        return { data: { data: makeDatabaseInfoData() } }
      }
      return { data: { data: {} } }
    })

    renderWithProviders(<OverviewTab enabled />, { queryClient: createFastQueryClient() })

    expect(await screen.findByText('Redis locks active')).toBeInTheDocument()
    expect(screen.getByText('Panel coordination')).toBeInTheDocument()
    expect(screen.queryByText('Multi-Panel HA')).not.toBeInTheDocument()
    expect(screen.getByText('panel-replica-eu-01')).toBeInTheDocument()
    expect(screen.getByText('3 background tasks coordinated')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Learn more/i })).toHaveAttribute(
      'href',
      '/docs/observability',
    )
    expect(screen.getByText('autoscaler')).toBeInTheDocument()
    expect(screen.getByText('reconciliation')).toBeInTheDocument()
    expect(screen.getByText('schedules')).toBeInTheDocument()
  })

  it('renders Single instance, standby, and multi-instance replica count badges cleanly', async () => {
    const { rerender } = renderWithProviders(<HighAvailabilityCard ha={null} />)
    expect(screen.getByText('Single instance')).toBeInTheDocument()
    expect(
      screen.getByText(/Prevents background jobs from running twice when multiple panel instances share Redis/i),
    ).toBeInTheDocument()

    rerender(
      <HighAvailabilityCard
        ha={{ enabled: false, instanceId: 'panel-solo-1', activeLocks: [] }}
      />,
    )
    expect(screen.getByText('Single instance')).toBeInTheDocument()
    expect(screen.getByText('panel-solo-1')).toBeInTheDocument()

    rerender(
      <HighAvailabilityCard
        ha={{ enabled: true, instanceId: 'panel-standby-2', activeLocks: [] }}
      />,
    )
    expect(screen.getByText('Redis locks active')).toBeInTheDocument()
    expect(
      screen.getByText(/Standby — another panel instance is running background tasks/i),
    ).toBeInTheDocument()

    rerender(
      <HighAvailabilityCard
        ha={{
          enabled: true,
          instanceId: 'panel-ha-2',
          activeLocks: ['schedules'],
          replicaCount: 2,
        }}
      />,
    )
    expect(screen.getByText('2 panel instances')).toBeInTheDocument()
    expect(screen.getByText('1 background task coordinated')).toBeInTheDocument()
  })
})

describe('Built-in Docs Wave A-D Sync', () => {
  it('renders ObservabilityPage and indexes all Wave A-D capabilities in Docs Search', () => {
    renderWithProviders(<ObservabilityPage />)
    expect(screen.getByText('Observability & Automation')).toBeInTheDocument()
    expect(screen.getByText(/Alerting & Notification Webhooks/i)).toBeInTheDocument()
    expect(screen.getByText(/Scheduled Tasks & Cron Engine/i)).toBeInTheDocument()

    expect(searchDocs('prometheus').some((e) => e.href === '/docs/observability')).toBe(true)
    expect(searchDocs('webhooks').some((e) => e.href === '/docs/observability')).toBe(true)
    expect(searchDocs('cron').some((e) => e.href === '/docs/observability')).toBe(true)
    expect(searchDocs('cordon drain').some((e) => e.href === '/docs/nodes')).toBe(true)
    expect(searchDocs('heal circuit').some((e) => e.href === '/docs/auto-scaling')).toBe(true)
    expect(searchDocs('rollback drift').some((e) => e.href === '/docs/plugins')).toBe(true)
    expect(searchDocs('leader election').some((e) => e.href === '/docs/architecture')).toBe(true)
    expect(searchDocs('fleet update').some((e) => e.href === '/docs/deployment/upgrading')).toBe(true)
  })
})
