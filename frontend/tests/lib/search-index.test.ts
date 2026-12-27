import { describe, expect, it } from 'vitest'
import {
  createSearchIndex,
  isWithinEditDistanceOne,
  searchIndexedItems,
  tokenize,
} from '@/lib/search-index'

describe('search-index', () => {
  it('tokenizes whitespace, punctuation, hyphens, underscores, slashes, and camelCase cleanly', () => {
    expect(tokenize('lobby-eu-01')).toEqual(['lobby', 'eu', '01'])
    expect(tokenize('ToggleTheme')).toEqual(['toggle', 'theme'])
    expect(tokenize('HTTPServer')).toEqual(['http', 'server'])
    expect(tokenize('graceful_restart')).toEqual(['graceful', 'restart'])
    expect(tokenize('/docs/setup/urls')).toEqual(['docs', 'setup', 'urls'])
    expect(tokenize('   ')).toEqual([])
  })

  it('matches "tog" to "Toggle Theme" and NEVER matches "chill" server (no scattered subsequence matching)', () => {
    const index = createSearchIndex([
      {
        id: 'server:chill',
        item: { name: 'chill', kind: 'server' },
        title: 'chill',
        subtitle: 'Servers · paper · running',
        keywords: ['server', 'srv-chill-01', 'to-go-tag-not-here'],
      },
      {
        id: 'server:lobby-eu-01',
        item: { name: 'lobby-eu-01', kind: 'server' },
        title: 'lobby-eu-01',
        subtitle: 'Servers · paper · running',
        keywords: ['server', 'srv-lobby-01'],
      },
      {
        id: 'action:toggle-theme',
        item: { name: 'Toggle Theme', kind: 'action' },
        title: 'Toggle Theme',
        subtitle: 'Quick Actions',
        keywords: ['action', 'dark', 'light', 'appearance'],
      },
    ])

    const togResults = index.searchItems('tog')
    expect(togResults.map((r) => r.name)).toEqual(['Toggle Theme'])
    expect(togResults.some((r) => r.name === 'chill')).toBe(false)

    // Short token (< 4 chars) only matches token prefixes, not mid-word substrings
    expect(index.searchItems('hil')).toEqual([])
    expect(index.searchItems('eu').map((r) => r.name)).toEqual(['lobby-eu-01'])
  })

  it('weights title (3x) above subtitle (1.5x) above keywords (1x)', () => {
    const items = searchIndexedItems(
      [
        {
          id: 'kw-only',
          item: 'kw-only',
          title: 'General Overview',
          subtitle: 'Platform',
          keywords: ['velocity'],
        },
        {
          id: 'subtitle-match',
          item: 'subtitle-match',
          title: 'Proxy Fleet',
          subtitle: 'Velocity cluster',
          keywords: ['proxy'],
        },
        {
          id: 'title-match',
          item: 'title-match',
          title: 'Velocity Proxy',
          subtitle: 'Servers',
          keywords: ['proxy'],
        },
      ],
      'velocity',
    )

    expect(items).toEqual(['title-match', 'subtitle-match', 'kw-only'])
  })

  it('supports bounded edit-distance-1 typo tolerance only for query tokens >= 4 chars', () => {
    expect(isWithinEditDistanceOne('docker', 'docker')).toBe(true)
    expect(isWithinEditDistanceOne('dokcer', 'docker')).toBe(true) // transposition
    expect(isWithinEditDistanceOne('togle', 'toggle')).toBe(true) // deletion
    expect(isWithinEditDistanceOne('togglee', 'toggle')).toBe(true) // insertion
    expect(isWithinEditDistanceOne('toggla', 'toggle')).toBe(true) // substitution
    expect(isWithinEditDistanceOne('docker', 'dokcre')).toBe(false) // distance 2
    expect(isWithinEditDistanceOne('abc', 'abcde')).toBe(false) // length diff > 1

    const index = createSearchIndex([
      {
        id: 'toggle',
        item: 'Toggle Theme',
        title: 'Toggle Theme',
        subtitle: 'Quick Actions',
      },
      {
        id: 'docker',
        item: 'Docker Deployment',
        title: 'Docker Deployment',
        subtitle: 'Deployment',
      },
      {
        id: 'security',
        item: 'Security',
        title: 'Security',
        subtitle: 'Operations',
      },
    ])

    expect(index.searchItems('togle')).toEqual(['Toggle Theme'])
    expect(index.searchItems('dokcer')).toEqual(['Docker Deployment'])
    expect(index.searchItems('securty')).toEqual(['Security'])
    // < 4 char query must NOT fuzzy-match
    expect(index.searchItems('txg')).toEqual([])
    // edit distance >= 2 must NOT match
    expect(index.searchItems('tgxxle')).toEqual([])
  })

  it('requires every token in multi-word queries to match and returns empty for blank queries', () => {
    const index = createSearchIndex([
      {
        id: 's1',
        item: 'lobby-eu-01',
        title: 'lobby-eu-01',
        subtitle: 'Servers · eu-west',
        keywords: ['paper'],
      },
      {
        id: 's2',
        item: 'lobby-us-01',
        title: 'lobby-us-01',
        subtitle: 'Servers · us-east',
        keywords: ['paper'],
      },
    ])

    expect(index.searchItems('')).toEqual([])
    expect(index.searchItems('   ')).toEqual([])
    expect(index.searchItems('lobby eu')).toEqual(['lobby-eu-01'])
    expect(index.searchItems('lobby ap')).toEqual([])
  })
})
