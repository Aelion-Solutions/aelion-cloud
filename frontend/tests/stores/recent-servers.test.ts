import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useRecentServersStore } from '@/stores/recent-servers'

describe('recent servers store', () => {
  beforeEach(() => {
    localStorage.clear()
    useRecentServersStore.setState({ byUserId: {} })
  })

  afterEach(() => {
    useRecentServersStore.setState({ byUserId: {} })
    localStorage.clear()
  })

  it('keeps recents isolated per user', () => {
    useRecentServersStore.getState().touch('user-a', { id: 'srv-1', name: 'Lobby' })
    useRecentServersStore.getState().touch('user-b', { id: 'srv-2', name: 'Survival' })

    expect(useRecentServersStore.getState().byUserId['user-a']).toEqual([
      { id: 'srv-1', name: 'Lobby' },
    ])
    expect(useRecentServersStore.getState().byUserId['user-b']).toEqual([
      { id: 'srv-2', name: 'Survival' },
    ])
  })

  it('moves a reopened server to the front and refreshes the name', () => {
    const { touch } = useRecentServersStore.getState()
    touch('user-a', { id: 'srv-1', name: 'Lobby' })
    touch('user-a', { id: 'srv-2', name: 'Survival' })
    touch('user-a', { id: 'srv-1', name: 'Main Lobby' })

    expect(useRecentServersStore.getState().byUserId['user-a']).toEqual([
      { id: 'srv-1', name: 'Main Lobby' },
      { id: 'srv-2', name: 'Survival' },
    ])
  })

  it('caps at five servers', () => {
    const { touch } = useRecentServersStore.getState()
    for (let i = 1; i <= 6; i += 1) {
      touch('user-a', { id: `srv-${i}`, name: `Server ${i}` })
    }

    const recents = useRecentServersStore.getState().byUserId['user-a']
    expect(recents).toHaveLength(5)
    expect(recents[0].id).toBe('srv-6')
    expect(recents.map((item) => item.id)).not.toContain('srv-1')
  })

  it('prunes a missing server', () => {
    const { touch, remove } = useRecentServersStore.getState()
    touch('user-a', { id: 'srv-1', name: 'Lobby' })
    touch('user-a', { id: 'srv-2', name: 'Survival' })
    remove('user-a', 'srv-1')

    expect(useRecentServersStore.getState().byUserId['user-a']).toEqual([
      { id: 'srv-2', name: 'Survival' },
    ])
  })
})
