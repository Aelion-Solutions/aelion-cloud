import { describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { RecentServersNav } from '@/components/layout/recent-servers-nav'
import { renderWithProviders } from '../utils/render'

describe('RecentServersNav', () => {
  it('renders nothing when there are no recents', () => {
    renderWithProviders(
      <RecentServersNav items={[]} pathname="/servers" onNavigate={vi.fn()} />,
    )
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })

  it('renders links for recent servers', () => {
    renderWithProviders(
      <RecentServersNav
        items={[
          { id: 'srv-1', name: 'Lobby' },
          { id: 'srv-2', name: 'Survival' },
        ]}
        pathname="/servers"
        onNavigate={vi.fn()}
      />,
    )

    expect(screen.getByRole('link', { name: 'Lobby' })).toHaveAttribute('href', '/servers/srv-1')
    expect(screen.getByRole('link', { name: 'Survival' })).toHaveAttribute('href', '/servers/srv-2')
  })

  it('highlights the open recent server', () => {
    renderWithProviders(
      <RecentServersNav
        items={[{ id: 'srv-1', name: 'Lobby' }]}
        pathname="/servers/srv-1"
        onNavigate={vi.fn()}
      />,
    )

    const lobbyLink = screen.getByRole('link', { name: 'Lobby' })
    expect(lobbyLink).toHaveAttribute('aria-current', 'page')
    expect(lobbyLink).toHaveAttribute('data-active', 'true')
  })

  it('uses tryNavigate through onNavigate', () => {
    const onNavigate = vi.fn()
    renderWithProviders(
      <RecentServersNav
        items={[{ id: 'srv-1', name: 'Lobby' }]}
        pathname="/servers"
        onNavigate={onNavigate}
      />,
    )

    fireEvent.click(screen.getByRole('link', { name: 'Lobby' }))
    expect(onNavigate).toHaveBeenCalledTimes(1)
    expect(onNavigate.mock.calls[0]?.[1]).toBe('/servers/srv-1')
  })
})
