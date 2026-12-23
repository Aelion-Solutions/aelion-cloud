import { describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { RefreshButton } from '@/components/refresh-button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { renderWithProviders } from '../utils/render'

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
