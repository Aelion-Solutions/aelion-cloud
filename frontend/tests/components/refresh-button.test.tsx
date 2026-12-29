import { describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { RefreshButton } from '@/components/refresh-button'
import { ThemeToggle } from '@/components/theme-toggle'
import { ForbiddenState } from '@/components/forbidden-state'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/ui'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

function svgClass(): string {
  return screen.getByRole('button', { name: 'Refresh' }).querySelector('svg')?.getAttribute('class') ?? ''
}

describe('RefreshButton', () => {
  it('spins the icon while a refresh is in flight', async () => {
    const onRefresh = vi.fn(() => Promise.resolve())
    renderWithProviders(<RefreshButton iconOnly onRefresh={onRefresh} />)

    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    expect(onRefresh).toHaveBeenCalledTimes(1)
    expect(svgClass()).toContain('animate-spin')
  })

  it('leaves no timer behind when the page closes during a refresh', async () => {
    let finish = () => {}
    const onRefresh = () => new Promise<void>((resolve) => { finish = resolve })
    const { unmount } = renderWithProviders(<RefreshButton iconOnly onRefresh={onRefresh} />)
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    unmount()

    vi.useFakeTimers()
    try {
      finish()
      await Promise.resolve()
      await Promise.resolve()
      expect(vi.getTimerCount()).toBe(0)
    } finally {
      vi.useRealTimers()
    }
  })

  it('still refreshes when a parent tooltip trigger uses asChild', () => {
    const onRefresh = vi.fn(() => Promise.resolve())
    renderWithProviders(
      <Tooltip>
        <TooltipTrigger asChild>
          <RefreshButton onRefresh={onRefresh} />
        </TooltipTrigger>
        <TooltipContent>Refresh</TooltipContent>
      </Tooltip>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    expect(onRefresh).toHaveBeenCalledTimes(1)
    expect(svgClass()).toContain('animate-spin')
  })
})

describe('ThemeToggle and ForbiddenState Vantage controls', () => {
  const { navigationMocks } = getTestMocks()

  it('switches themes in segmented and dropdown variants', async () => {
    const seg = renderWithProviders(<ThemeToggle variant="segmented" />)
    fireEvent.click(screen.getByRole('button', { name: 'Light' }))
    fireEvent.click(screen.getByRole('button', { name: 'Dark' }))
    fireEvent.click(screen.getByRole('button', { name: 'System' }))
    expect(screen.getByRole('group', { name: 'Appearance theme' })).toBeInTheDocument()
    seg.unmount()

    renderWithProviders(<ThemeToggle />)
    const trigger = screen.getByRole('button', { name: /Toggle theme/i })
    fireEvent.pointerDown(trigger, { button: 0, ctrlKey: false })
    const lightItem = await screen.findByRole('menuitem', { name: 'Light' })
    fireEvent.click(lightItem)
  })

  it('renders ForbiddenState default and compact actions cleanly', () => {
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
      configurable: true,
    })

    const full = renderWithProviders(<ForbiddenState resource="Nodes" />)
    expect(screen.getByText('Access denied')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Copy reference code' }))
    fireEvent.click(screen.getByRole('button', { name: /Go back/i }))
    fireEvent.click(screen.getByRole('button', { name: /Dashboard/i }))
    expect(navigationMocks.push).toHaveBeenCalledWith('/dashboard')
    full.unmount()

    renderWithProviders(<ForbiddenState compact />)
    fireEvent.click(screen.getByRole('button', { name: /Back/i }))
  })
})
