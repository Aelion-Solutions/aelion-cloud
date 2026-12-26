import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import '../utils/rpc-subscription-mock'
import { getRpcSubscriptionMocks } from '../utils/rpc-subscription-mock'
import { renderWithProviders } from '../utils/render'
import { MetricsTab } from '@/app/(dashboard)/servers/[id]/_components/metrics-tab'

vi.mock('recharts', () => ({
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => <div data-testid="chart">{children}</div>,
  AreaChart: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  Area: () => null,
  CartesianGrid: () => null,
  XAxis: () => null,
  YAxis: () => null,
  Tooltip: () => null,
}))

const { rpcMocks } = { rpcMocks: getRpcSubscriptionMocks() }

describe('MetricsTab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    rpcMocks.lastOptions = null
    rpcMocks.lastCallbacks = null
  })

  it('shows not-running state with last boot when stopped', () => {
    renderWithProviders(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.STOPPED}
        allocatedMemoryMb={2048}
        lastBootDurationMs={4500}
      />,
    )

    expect(screen.getByText('Server is not running')).toBeInTheDocument()
    expect(screen.getByText(/Last boot: 4\.5 s/)).toBeInTheDocument()
  })

  it('seeds from initialStats and renders charts when running', async () => {
    renderWithProviders(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.RUNNING}
        allocatedMemoryMb={2048}
        lastBootDurationMs={1200}
        initialStats={{
          serverId: 'srv-1',
          cpu: 12.34,
          memory: 512,
          memoryMax: 2048,
          players: 3,
          uptime: 90,
          timestamp: '2026-07-24T10:00:00.000Z',
        }}
      />,
    )

    expect(screen.getByText('12.3%')).toBeInTheDocument()
    expect(screen.getByText(/512 \/ 2048 MB/)).toBeInTheDocument()
    expect(screen.getByText('3')).toBeInTheDocument()
    expect(screen.getByText(/1\.2 s/)).toBeInTheDocument()
    expect(screen.getAllByTestId('chart')).toHaveLength(3)
    expect(screen.getByText(/TPS & MSPT telemetry appears once reported by Aero/i)).toBeInTheDocument()
  })

  it('waits for metrics when running without seed or live push', () => {
    renderWithProviders(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.RUNNING}
        allocatedMemoryMb={2048}
      />,
    )

    expect(screen.getByText('Waiting for metrics')).toBeInTheDocument()
  })

  it('applies live onServerStats updates', async () => {
    renderWithProviders(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.RUNNING}
        allocatedMemoryMb={1024}
      />,
    )

    expect(rpcMocks.lastCallbacks?.onServerStats).toBeTypeOf('function')
    rpcMocks.lastCallbacks?.onServerStats?.({
      serverId: 'srv-1',
      cpu: 40,
      memory: 256,
      memoryMax: 1024,
      players: 1,
      uptime: 10,
      timestamp: '2026-07-24T10:01:00.000Z',
    })

    await waitFor(() => {
      expect(screen.getByText('40.0%')).toBeInTheDocument()
      expect(screen.getByText(/256 \/ 1024 MB/)).toBeInTheDocument()
    })
  })

  it('ignores stats for other servers', async () => {
    renderWithProviders(
      <MetricsTab
        serverId="srv-1"
        serverStatus={ServerStatus.RUNNING}
        allocatedMemoryMb={1024}
        initialStats={{
          serverId: 'srv-1',
          cpu: 1,
          memory: 100,
          memoryMax: 1024,
          players: 0,
          uptime: 1,
          timestamp: '2026-07-24T10:00:00.000Z',
        }}
      />,
    )

    rpcMocks.lastCallbacks?.onServerStats?.({
      serverId: 'other',
      cpu: 99,
      memory: 999,
      memoryMax: 1024,
      players: 9,
      uptime: 9,
      timestamp: '2026-07-24T10:02:00.000Z',
    })

    await waitFor(() => {
      expect(screen.getByText('1.0%')).toBeInTheDocument()
    })
    expect(screen.queryByText('99.0%')).not.toBeInTheDocument()
  })
})
