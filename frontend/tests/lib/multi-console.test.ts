import { describe, expect, it } from 'vitest'
import {
  appendTaggedConsoleLine,
  filterFocusedConsoleMessages,
  parseMultiConsoleIds,
  applyServerConsoleHistory,
  tagConsoleMessages,
} from '@/lib/multi-console'

describe('multi-console helpers', () => {
  it('parses and dedupes ids from the query string', () => {
    expect(parseMultiConsoleIds('a, b,a,,c')).toEqual(['a', 'b', 'c'])
    expect(parseMultiConsoleIds(null)).toEqual([])
  })

  it('adds only the replayed lines that are new and keeps the order on screen', () => {
    const line = (content: string, second: number) => ({
      type: 'info' as const,
      content,
      timestamp: `2026-01-01T00:00:0${second}.000Z`,
    })
    const shown = [
      ...tagConsoleMessages('srv-1', 'Lobby', [line('a1', 0)], 0),
      ...tagConsoleMessages('srv-2', 'Survival', [line('b1', 1)], 1),
      ...tagConsoleMessages('srv-1', 'Lobby', [line('a2', 2)], 2),
      ...tagConsoleMessages('srv-2', 'Survival', [line('b2', 3)], 3),
    ]
    // The panel stores lines a little later than the daemon stamps them.
    const next = applyServerConsoleHistory(shown, 'srv-1', 'Lobby', [line('a2', 4), line('a3', 5)], 10)
    expect(next.map((entry) => entry.content)).toEqual(['a1', 'b1', 'a2', 'b2', 'a3'])
    expect(next.at(-1)?.seq).toBe(10)
  })

  it('keeps older lines when the replay starts after a gap and clears a purged console', () => {
    const shown = tagConsoleMessages('srv-1', 'Lobby', [
      { type: 'info', content: 'old', timestamp: '2026-01-01T00:00:00.000Z' },
    ], 0)
    const later = { type: 'info' as const, content: 'later', timestamp: '2026-01-01T01:00:00.000Z' }
    expect(
      applyServerConsoleHistory(shown, 'srv-1', 'Lobby', [later], 1).map((entry) => entry.content),
    ).toEqual(['old', 'later'])
    expect(applyServerConsoleHistory(shown, 'srv-1', 'Lobby', [], 1)).toEqual([])
  })

  it('filters focused messages and caps append buffer', () => {
    let messages = tagConsoleMessages('srv-1', 'Lobby', [
      { type: 'info', content: 'a', timestamp: 't1' },
      { type: 'info', content: 'b', timestamp: 't2' },
    ], 0)
    messages = appendTaggedConsoleLine(
      messages,
      'srv-2',
      'Survival',
      { type: 'info', content: 'c', timestamp: 't3' },
      2,
      2,
    )
    expect(messages.map((line) => line.content)).toEqual(['b', 'c'])
    expect(filterFocusedConsoleMessages(messages, 'srv-2').map((line) => line.content)).toEqual(['c'])
    expect(filterFocusedConsoleMessages(messages, null)).toHaveLength(2)
  })
})
