import { describe, expect, it } from 'vitest'
import {
  isRecentServerActive,
  isServersParentActive,
  removeRecentServer,
  RECENT_SERVERS_LIMIT,
  serverIdFromPath,
  touchRecentServers,
  type RecentServer,
} from '@/lib/recent-servers'

const lobby: RecentServer = { id: 'srv-1', name: 'Lobby' }
const survival: RecentServer = { id: 'srv-2', name: 'Survival' }
const proxy: RecentServer = { id: 'srv-3', name: 'Proxy' }
const creative: RecentServer = { id: 'srv-4', name: 'Creative' }
const minigames: RecentServer = { id: 'srv-5', name: 'Minigames' }
const extra: RecentServer = { id: 'srv-6', name: 'Extra' }

describe('touchRecentServers', () => {
  it('inserts at the front and updates the stored name', () => {
    const next = touchRecentServers(
      [{ id: 'srv-1', name: 'Old Lobby' }, survival],
      { id: 'srv-1', name: 'Lobby' },
    )
    expect(next).toEqual([lobby, survival])
  })

  it('caps the list at 5', () => {
    const next = touchRecentServers(
      [lobby, survival, proxy, creative, minigames],
      extra,
    )
    expect(next).toHaveLength(RECENT_SERVERS_LIMIT)
    expect(next[0]).toEqual(extra)
    expect(next.map((item) => item.id)).not.toContain('srv-5')
  })
})

describe('removeRecentServer', () => {
  it('drops the matching id and leaves the rest', () => {
    expect(removeRecentServer([lobby, survival], 'srv-1')).toEqual([survival])
  })
})

describe('server path helpers', () => {
  it('reads a server id and ignores multi-console', () => {
    expect(serverIdFromPath('/servers/srv-1')).toBe('srv-1')
    expect(serverIdFromPath('/servers/multi-console')).toBeNull()
    expect(serverIdFromPath('/servers')).toBeNull()
  })

  it('marks a recent child active on its detail route', () => {
    expect(isRecentServerActive('/servers/srv-1', 'srv-1')).toBe(true)
    expect(isRecentServerActive('/servers/srv-1/files', 'srv-1')).toBe(true)
    expect(isRecentServerActive('/servers/srv-2', 'srv-1')).toBe(false)
  })

  it('keeps Servers active on the list and multi-console', () => {
    expect(isServersParentActive('/servers', ['srv-1'], true)).toBe(true)
    expect(isServersParentActive('/servers/multi-console', ['srv-1'], true)).toBe(true)
  })

  it('clears the parent highlight when a visible recent is open', () => {
    expect(isServersParentActive('/servers/srv-1', ['srv-1'], true)).toBe(false)
    expect(isServersParentActive('/servers/srv-1', ['srv-1'], false)).toBe(true)
  })

  it('keeps the parent highlight for a server that is not in recents', () => {
    expect(isServersParentActive('/servers/srv-9', ['srv-1'], true)).toBe(true)
  })
})
