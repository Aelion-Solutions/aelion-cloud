import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { InlineNotice, ProgressMeter, SkeletonBlock, VigilStrip } from '@/ui'

describe('@/ui feedback components', () => {
  it('collapses VigilStrip cleanly when healthy and renders optional nominal strip when showHealthy is set', () => {
    const { container, rerender } = render(<VigilStrip faultCount={0} warnCount={0} />)
    expect(container.firstChild).toBeNull()

    rerender(<VigilStrip faultCount={0} warnCount={0} showHealthy healthyLabel="Fleet nominal" />)
    expect(screen.getByText('Fleet nominal')).toBeInTheDocument()
    expect(document.querySelector('[data-slot="vigil-strip"]')).toHaveAttribute('data-state', 'healthy')
  })

  it('renders VigilStrip as uniform 12px card with semantic glyphs, actionable chips, and plain-text passive notes', () => {
    const onReset = vi.fn()

    render(
      <VigilStrip
        faultCount={2}
        warnCount={1}
        actions={[
          { id: 's1', target: 'skyblock-02', actionLabel: 'Inspect', href: '/servers/s1', mono: true },
          { id: 'g1', target: 'BedWars Arena', actionLabel: 'Reset circuit', onAction: onReset },
        ]}
        passiveNotes={[
          { id: 'n2', target: 'eu-central-02', detail: 'Draining (14)', mono: true },
        ]}
      />,
    )

    const strip = document.querySelector('[data-slot="vigil-strip"]')
    expect(strip?.className).toContain('rounded-[var(--ae-radius-md)]')
    expect(screen.getByText('2 faults')).toBeInTheDocument()
    expect(screen.getByText('1 draining')).toBeInTheDocument()

    // Action chips have 44px mobile hit-target class
    const inspectLink = screen.getByRole('link', { name: /skyblock-02/i })
    expect(inspectLink).toHaveAttribute('href', '/servers/s1')
    expect(inspectLink.className).toContain('ae-hit-target')

    const resetBtn = screen.getByRole('button', { name: /BedWars Arena/i })
    expect(resetBtn.className).toContain('ae-hit-target')
    fireEvent.click(resetBtn)
    expect(onReset).toHaveBeenCalledTimes(1)

    // Passive note rendered as unboxed plain text (not a button or link)
    expect(screen.getByText('eu-central-02')).toBeInTheDocument()
    expect(screen.getByText('Draining (14)')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /eu-central-02/i })).not.toBeInTheDocument()
  })

  it('renders InlineNotice across warn, fault, and active tones with optional description and action', () => {
    const { rerender } = render(
      <InlineNotice
        tone="warn"
        title="Reconnecting stream"
        description="Attempt 2 of 5"
        action={<button type="button">Retry</button>}
      />,
    )

    expect(screen.getByRole('status')).toHaveAttribute('data-tone', 'warn')
    expect(screen.getByText('Reconnecting stream')).toBeInTheDocument()
    expect(screen.getByText('Attempt 2 of 5')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()

    rerender(<InlineNotice tone="fault" title="Circuit breaker open" />)
    expect(screen.getByRole('alert')).toHaveAttribute('data-tone', 'fault')

    rerender(<InlineNotice tone="active" title="Provisioning instance" />)
    expect(screen.getByRole('status')).toHaveAttribute('data-tone', 'active')
  })

  it('renders ProgressMeter with semantic tones, tabular Barlow typography, and clamped bounds without gradients', () => {
    const { rerender } = render(
      <ProgressMeter
        label="Memory allocated"
        value={42.9}
        max={100}
        valueLabel="42.9%"
        detail="36.0 / 84.0 GiB"
      />,
    )

    const bar = screen.getByRole('progressbar', { name: 'Memory allocated' })
    expect(bar).toHaveAttribute('aria-valuenow', '42.9')
    expect(document.querySelector('[data-slot="progress-meter"]')).toHaveAttribute('data-tone', 'neutral')
    expect(bar.innerHTML).not.toContain('gradient')
    expect(screen.getByText('42.9%').className).not.toContain('font-mono')
    expect(screen.getByText('36.0 / 84.0 GiB').className).not.toContain('font-mono')

    // Semantic warn & fault tones apply matching fill and value ink
    rerender(<ProgressMeter label="Disk" value={77.8} max={100} valueLabel="77.8%" tone="warn" />)
    expect(document.querySelector('[data-slot="progress-meter"]')).toHaveAttribute('data-tone', 'warn')
    expect(screen.getByText('77.8%').className).toContain('--ae-status-warn')

    // Clamps out-of-bounds values cleanly
    rerender(<ProgressMeter label="Over" value={150} max={100} valueLabel="100.0%" tone="fault" size="sm" />)
    expect(screen.getByRole('progressbar', { name: 'Over' })).toHaveAttribute('aria-valuenow', '100')
    expect(screen.getByText('100.0%').className).toContain('--ae-status-fault')
  })

  it('renders SkeletonBlock across radius variants', () => {
    const { container } = render(
      <>
        <SkeletonBlock radius="xs" className="h-4 w-10" />
        <SkeletonBlock radius="md" className="h-20 w-full" />
        <SkeletonBlock radius="full" className="h-8 w-8" />
      </>,
    )
    expect(container.querySelectorAll('[data-slot="skeleton-block"]')).toHaveLength(3)
  })
})
