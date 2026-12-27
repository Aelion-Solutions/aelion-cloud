import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { Server } from 'lucide-react'
import {
  AllocationLedger,
  EmptyView,
  KeyValueRow,
  LedgerTable,
  SplitDetail,
  TelemetryStage,
} from '@/ui'

interface ServerRow {
  id: string
  name: string
  status: 'live' | 'warn' | 'fault' | 'muted'
  players: string
}

describe('@/ui data components', () => {
  it('renders TelemetryStage with range switcher, hairline metric sub-tabs, peak callout, razor 2px Iris trace, and sr-only data table', () => {
    const onRangeChange = vi.fn()
    const onMetricChange = vi.fn()

    const { rerender } = render(
      <TelemetryStage
        title="Fleet telemetry"
        activeRange="24h"
        onRangeChange={onRangeChange}
        metrics={[
          { id: 'players', label: 'Players & servers' },
          { id: 'memory', label: 'Memory & CPU' },
        ]}
        activeMetric="players"
        onMetricChange={onMetricChange}
        stats={[
          { id: 'active', label: 'Active players', value: '258', delta: '+12.4% vs 7d avg' },
        ]}
        peakLabel="Peak 270 · 18:20 UTC"
        valueUnit=" players"
        valueLabel="Players"
        points={[
          { timestamp: '00:00', value: 120 },
          { timestamp: '12:00', value: 210 },
          { timestamp: '18:20', value: 270 },
        ]}
      />,
    )

    expect(screen.getByText('Fleet telemetry')).toBeInTheDocument()
    expect(screen.getByText('Peak 270 · 18:20 UTC')).toBeInTheDocument()
    expect(screen.getByText('258')).toBeInTheDocument()
    expect(screen.getByText('+12.4% vs 7d avg')).toBeInTheDocument()

    // Both active and inactive metric tabs mount Sightline so hover -> active animates smoothly
    const playersTab = screen.getByRole('tab', { name: 'Players & servers' })
    const memoryTab = screen.getByRole('tab', { name: 'Memory & CPU' })
    expect(playersTab.querySelector('[data-slot="sightline"]')).toHaveAttribute('data-active', 'true')
    expect(memoryTab.querySelector('[data-slot="sightline"]')).toHaveAttribute('data-active', 'false')

    // Range & metric switches
    fireEvent.click(screen.getByRole('button', { name: '7d' }))
    expect(onRangeChange).toHaveBeenCalledWith('7d')

    fireEvent.click(memoryTab)
    expect(onMetricChange).toHaveBeenCalledWith('memory')

    // Accessible sr-only table contains plotted points
    const table = screen.getByRole('table')
    expect(table.className).toContain('sr-only')
    expect(table.textContent).toContain('18:20')
    expect(table.textContent).toContain('270 players')

    // Razor 2px SVG stroke with fill="none" (zero gradient wash)
    const svgPath = document.querySelector('svg path')
    expect(svgPath).toHaveAttribute('fill', 'none')
    expect(svgPath).toHaveAttribute('stroke', 'var(--ae-accent)')
    expect(svgPath).toHaveAttribute('stroke-width', '2')

    // Empty points state & custom renderChart slot
    rerender(<TelemetryStage title="Empty" points={[]} emptyMessage="No telemetry yet" />)
    expect(screen.getByText('No telemetry yet')).toBeInTheDocument()

    rerender(
      <TelemetryStage
        title="Custom"
        points={[{ timestamp: '01:00', value: 10 }]}
        renderChart={(pts) => <div data-testid="custom-chart">{pts.length} pt</div>}
      />,
    )
    expect(screen.getByTestId('custom-chart')).toHaveTextContent('1 pt')
  })

  it('renders AllocationLedger with semantic utilization bars and tabular binary GiB figures', () => {
    render(
      <AllocationLedger
        title="Capacity"
        items={[
          { id: 'ram', label: 'Memory allocated', percent: 42.9, detail: '36.0 / 84.0 GiB' },
          { id: 'disk-warn', label: 'Disk allocated', percent: 77.8, detail: '508.8 / 654.0 GiB' },
          { id: 'disk-crit', label: 'Host disk', percent: 91.5, detail: '598.4 / 654.0 GiB' },
          { id: 'override', label: 'Custom neutral', percent: 25, detail: '1 of 4', tone: 'neutral' },
        ]}
        headerAction={<span>Live</span>}
      />,
    )

    expect(screen.getByText('Capacity')).toBeInTheDocument()
    expect(screen.getByText('42.9%')).toBeInTheDocument()
    expect(screen.getByText('36.0 / 84.0 GiB')).toBeInTheDocument()
    const meters = document.querySelectorAll('[data-slot="progress-meter"]')
    expect(meters[0]).toHaveAttribute('data-tone', 'live')
    expect(meters[1]).toHaveAttribute('data-tone', 'warn')
    expect(meters[2]).toHaveAttribute('data-tone', 'fault')
    expect(meters[3]).toHaveAttribute('data-tone', 'neutral')
  })

  it('renders LedgerTable with inset status-lines, degraded Fault/Drain labels, mobile card fallback, and empty state', () => {
    const onRowClick = vi.fn()
    const rows: ServerRow[] = [
      { id: 's1', name: 'lobby-01', status: 'live', players: '48 / 100' },
      { id: 's2', name: 'bedwars-04', status: 'warn', players: '14 / 64' },
      { id: 's3', name: 'skyblock-02', status: 'fault', players: '0 / 80' },
    ]

    const { rerender } = render(
      <LedgerTable
        caption="Fleet servers"
        rows={rows}
        getRowKey={(r) => r.id}
        getRowStatus={(r) => r.status}
        selectedRowKey="s1"
        onRowClick={onRowClick}
        columns={[
          { id: 'name', header: 'Server', render: (r) => r.name },
          { id: 'players', header: 'Players', align: 'right', numeric: true, render: (r) => r.players },
        ]}
      />,
    )

    expect(screen.getAllByText('lobby-01').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Drain').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Fault').length).toBeGreaterThanOrEqual(1)
    expect(document.querySelectorAll('[data-orientation="status-line"]').length).toBeGreaterThanOrEqual(3)

    fireEvent.click(screen.getAllByText('skyblock-02')[0]!)
    expect(onRowClick).toHaveBeenCalledWith(rows[2])

    // Mobile default card uses native <button type="button"> (no clickable <div>)
    const mobileRowButtons = screen.getAllByRole('button', { name: 'bedwars-04' })
    expect(mobileRowButtons.length).toBe(1)
    fireEvent.click(mobileRowButtons[0]!)
    expect(onRowClick).toHaveBeenCalledWith(rows[1])

    // Custom mobile card renderer with onRowClick uses native <button type="button">
    const onCustomMobileClick = vi.fn()
    rerender(
      <LedgerTable
        rows={rows}
        getRowKey={(r) => r.id}
        getRowStatus={(r) => r.status}
        onRowClick={onCustomMobileClick}
        columns={[{ id: 'name', header: 'Server', render: (r) => r.name }]}
        renderMobileCard={(r) => <div data-testid={`mobile-${r.id}`}>{r.name}</div>}
      />,
    )
    expect(screen.getByTestId('mobile-s1')).toBeInTheDocument()
    const selectRowButtons = screen.getAllByRole('button', { name: 'Select row' })
    expect(selectRowButtons.length).toBe(3)
    fireEvent.click(selectRowButtons[0]!)
    expect(onCustomMobileClick).toHaveBeenCalledWith(rows[0])

    // Empty state
    rerender(
      <LedgerTable
        rows={[]}
        getRowKey={(r: ServerRow) => r.id}
        columns={[]}
        emptyState={<EmptyView icon={Server} title="No servers found" description="Create a server to get started" action={<button type="button">Create</button>} />}
      />,
    )
    expect(screen.getByText('No servers found')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Create' })).toBeInTheDocument()

    // Default empty state
    rerender(<LedgerTable rows={[]} getRowKey={(r: ServerRow) => r.id} columns={[]} />)
    expect(screen.getByText('No records available')).toBeInTheDocument()
  })

  it('renders SplitDetail and KeyValueRow with link and copy button', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    render(
      <SplitDetail
        ratio="8/4"
        primary={<div>Primary pane</div>}
        secondary={
          <div>
            <KeyValueRow label="Node" value="eu-central-01" href="/nodes/eu-1" mono />
            <KeyValueRow label="Address" value="10.0.0.10:25565" copyValue="10.0.0.10:25565" mono />
          </div>
        }
      />,
    )

    expect(screen.getByText('Primary pane')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'eu-central-01' })).toHaveAttribute('href', '/nodes/eu-1')

    fireEvent.click(screen.getByRole('button', { name: 'Copy Address' }))
    expect(writeText).toHaveBeenCalledWith('10.0.0.10:25565')
  })
})
