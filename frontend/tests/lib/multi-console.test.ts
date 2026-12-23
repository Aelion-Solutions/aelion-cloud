import { describe, expect, it } from 'vitest'
import {
  appendTaggedConsoleLine,
  filterFocusedConsoleMessages,
  parseMultiConsoleIds,
  replaceServerConsoleHistory,
  tagConsoleMessages,
} from '@/lib/multi-console'

describe('multi-console helpers', () => {
  it('parses and dedupes ids from the query string', () => {
    expect(parseMultiConsoleIds('a, b,a,,c')).toEqual(['a', 'b', 'c'])
    expect(parseMultiConsoleIds(null)).toEqual([])
  })

  it('tags history and replaces prior lines for a server', () => {
    const existing = tagConsoleMessages('srv-1', 'Lobby', [
      { type: 'info', content: 'old', timestamp: '2026-01-01T00:00:00.000Z' },
    ], 0)
    const withOther = appendTaggedConsoleLine(
      existing,
      'srv-2',
      'Survival',
      { type: 'info', content: 'keep', timestamp: '2026-01-01T00:00:01.000Z' },
      1,
      100,
    )
    const next = replaceServerConsoleHistory(
      withOther,
      'srv-1',
      'Lobby',
      [{ type: 'info', content: 'new', timestamp: '2026-01-01T00:00:02.000Z' }],
      10,
    )
    expect(next.map((line) => line.content)).toEqual(['keep', 'new'])
    expect(next.find((line) => line.serverId === 'srv-1')?.seq).toBe(10)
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
