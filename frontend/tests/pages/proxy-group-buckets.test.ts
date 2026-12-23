import { describe, expect, it } from 'vitest'
import {
  buildProxyGroupBuckets,
  STANDALONE_PROXY_BUCKET_ID,
} from '@/app/(dashboard)/servers/_components/proxy-group-buckets'

describe('buildProxyGroupBuckets', () => {
  it('places proxy + backends under the proxy name and others in Standalone', () => {
    const buckets = buildProxyGroupBuckets(
      [
        { id: 'px', name: 'Velocity-Main', software: 'velocity' },
        { id: 'lobby', name: 'Lobby', software: 'paper' },
        { id: 'solo', name: 'Creative', software: 'paper' },
      ],
      [{ parentId: 'px', childId: 'lobby', parentName: 'Velocity-Main' }],
    )

    expect(buckets).toHaveLength(2)
    expect(buckets[0]).toMatchObject({
      id: 'px',
      name: 'Velocity-Main',
      mainProxyId: 'px',
    })
    expect(buckets[0].servers.map((s) => s.id)).toEqual(['px', 'lobby'])
    expect(buckets[1]).toMatchObject({
      id: STANDALONE_PROXY_BUCKET_ID,
      name: 'Standalone',
      mainProxyId: null,
    })
    expect(buckets[1].servers.map((s) => s.id)).toEqual(['solo'])
  })

  it('keeps an empty-child proxy as its own bucket', () => {
    const buckets = buildProxyGroupBuckets(
      [{ id: 'px', name: 'Proxy-Only', software: 'bungeecord' }],
      [],
    )
    expect(buckets).toEqual([
      {
        id: 'px',
        name: 'Proxy-Only',
        mainProxyId: 'px',
        servers: [{ id: 'px', name: 'Proxy-Only', software: 'bungeecord' }],
      },
    ])
  })
})
