import { beforeEach, describe, expect, it } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { useRecentServersStore } from '@/stores/recent-servers'
import { useUILayoutStore } from '@/stores/ui-layout'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { renderWithProviders } from '../utils/render'
import '../vitest.mocks'

describe('LayoutSidebar', () => {
  beforeEach(() => {
    seedAuthUser(testAdmin)
    useUILayoutStore.setState({ compact: false })
    useRecentServersStore.setState({
      byUserId: {
        [testAdmin.id]: [{ id: 'srv-1', name: 'Lobby' }],
      },
    })
  })

  it('shows recent servers under Servers and hides them when compact', () => {
    const { container } = renderWithProviders(
      <LayoutSidebar>
        <div>content</div>
      </LayoutSidebar>,
    )

    expect(screen.getByRole('link', { name: 'Lobby' })).toBeInTheDocument()
    expect(container.querySelector('.ae-chrome-sidebar--compact')).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'Collapse sidebar' }))

    expect(useUILayoutStore.getState().compact).toBe(true)
    expect(container.querySelector('.ae-chrome-sidebar--compact')).not.toBeNull()
  })
})
