import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { AppLoader } from '@/components/app-loader'
import { renderWithProviders } from '../utils/render'

describe('AppLoader', () => {
  it('renders a 3x3 grid with cascade pulse cells', () => {
    const { container } = renderWithProviders(<AppLoader />)

    expect(screen.getByRole('status', { name: 'Loading' })).toBeInTheDocument()
    expect(container.querySelectorAll('.animate-grid-pulse')).toHaveLength(9)
  })

  it('shows an optional label', () => {
    renderWithProviders(<AppLoader label="Saving" />)

    expect(screen.getByRole('status', { name: 'Saving' })).toBeInTheDocument()
    expect(screen.getByText('Saving')).toBeInTheDocument()
  })
})
