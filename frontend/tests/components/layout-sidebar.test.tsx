import { beforeEach, describe, expect, it } from 'vitest'
import { fireEvent, screen, within } from '@testing-library/react'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { useRecentServersStore } from '@/stores/recent-servers'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { renderWithProviders } from '../utils/render'
import '../vitest.mocks'

describe('LayoutSidebar (Vantage Split-Horizon Deck)', () => {
  beforeEach(() => {
    seedAuthUser(testAdmin)
    useRecentServersStore.setState({
      byUserId: {
        [testAdmin.id]: [{ id: 'srv-1', name: 'Lobby' }],
      },
    })
  })

  it('renders HorizonBar segmented domains, 4-tab MobileDock (zero More tab), and recent servers inside MobileNavSheet', () => {
    renderWithProviders(
      <LayoutSidebar>
        <div>content</div>
      </LayoutSidebar>,
    )

    // Primary HorizonBar navigation contains all 6 core domains
    const primaryNav = screen.getByRole('navigation', { name: 'Primary navigation' })
    expect(within(primaryNav).getByRole('link', { name: 'Overview' })).toHaveAttribute('href', '/dashboard')
    expect(within(primaryNav).getByRole('link', { name: 'Servers' })).toHaveAttribute('href', '/servers')
    expect(within(primaryNav).getByRole('link', { name: 'Players' })).toHaveAttribute('href', '/players')
    expect(within(primaryNav).getByRole('link', { name: 'Nodes' })).toHaveAttribute('href', '/nodes')
    expect(within(primaryNav).getByRole('link', { name: 'Groups' })).toHaveAttribute('href', '/groups')
    expect(within(primaryNav).getByRole('link', { name: 'Templates' })).toHaveAttribute('href', '/templates')

    // MobileDock holds strictly 4 pure navigation tabs (zero More tab, zero Sightline dash)
    const mobileDock = screen.getByRole('navigation', { name: 'Mobile navigation' })
    expect(mobileDock.querySelectorAll('a')).toHaveLength(4)
    expect(within(mobileDock).queryByRole('link', { name: 'More' })).not.toBeInTheDocument()
    expect(mobileDock.querySelector('[data-slot="sightline"]')).toBeNull()
    expect(primaryNav.querySelector('[data-slot="sightline"]')).toBeNull()

    // Route stage wrapper carries top-level route segment key and .ae-route-stage animation class
    const routeStage = document.querySelector('[data-slot="vantage-route-stage"]')
    expect(routeStage).not.toBeNull()
    expect(routeStage).toHaveAttribute('data-route-key', 'dashboard')
    expect(routeStage?.className).toContain('ae-route-stage')

    // Opening MobileNavSheet surfaces secondary domains + recent servers
    fireEvent.click(screen.getByRole('button', { name: 'Toggle navigation menu' }))
    expect(screen.getByRole('link', { name: 'Lobby' })).toHaveAttribute('href', '/servers/srv-1')

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('link', { name: 'Lobby' })).not.toBeInTheDocument()
  })
})
