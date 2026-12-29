import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { renderHook } from '@testing-library/react'
import { TabStreams, useStreamsPaused } from '@/lib/tab-streams'

type Handler = (event: { data: unknown }) => void

/** Messages wait here while a test plays through their delivery order. */
let held: Array<() => void> | null = null

/** Delivers synchronously to every other open channel, like tabs of one browser. */
class FakeChannel {
  static open = new Set<FakeChannel>()
  handler: Handler | null = null
  constructor() {
    FakeChannel.open.add(this)
  }
  addEventListener(_type: string, handler: Handler) {
    this.handler = handler
  }
  removeEventListener() {
    this.handler = null
  }
  close() {
    FakeChannel.open.delete(this)
  }
  postMessage(data: unknown) {
    const context = current
    for (const channel of FakeChannel.open) {
      if (channel === this) continue
      const tab = tabs.find((candidate) => candidate.channel === channel)
      const deliver = () => tab && inTab(tab, () => channel.handler?.({ data }))
      if (held) held.push(deliver)
      else deliver()
    }
    current = context
  }
}

interface Tab {
  streams: TabStreams
  visible: boolean
  channel: FakeChannel
  events: Map<string, (event: unknown) => void>
  close: () => void
}

let tabs: Tab[] = []
let current: Tab | null = null

function inTab(tab: Tab, action: () => void) {
  const previous = current
  current = tab
  action()
  current = previous
}

function openTab(id: string, visible = true): Tab {
  const tab = { visible, events: new Map() } as unknown as Tab
  tab.streams = new TabStreams(id)
  tabs.push(tab)
  // The channel is created inside subscribe, before the first message goes out.
  vi.stubGlobal(
    'BroadcastChannel',
    class extends FakeChannel {
      constructor() {
        super()
        tab.channel = this
      }
    },
  )
  inTab(tab, () => {
    tab.close = tab.streams.subscribe(() => {})
  })
  return tab
}

function setVisible(tab: Tab, visible: boolean) {
  tab.visible = visible
  inTab(tab, () => tab.events.get('visibilitychange')?.({}))
}

const live = () => tabs.filter((tab) => !tab.streams.isPaused())

describe('TabStreams', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    tabs = []
    FakeChannel.open.clear()
    vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() =>
      current?.visible ? 'visible' : 'hidden',
    )
    const listen = (type: string, handler: unknown) => {
      current?.events.set(type, handler as (event: unknown) => void)
    }
    vi.spyOn(document, 'addEventListener').mockImplementation(listen)
    vi.spyOn(window, 'addEventListener').mockImplementation(listen)
  })

  afterEach(() => {
    for (const tab of tabs) inTab(tab, () => tab.close())
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('stays live in the background while it is the only tab', () => {
    const tab = openTab('a')
    setVisible(tab, false)
    expect(tab.streams.isPaused()).toBe(false)
  })

  it('moves the streams to the tab in front, however many are open', () => {
    const all = ['c', 'a', 'd', 'b'].map((id) => {
      for (const tab of tabs) setVisible(tab, false)
      return openTab(id)
    })
    expect(live()).toEqual([all[3]])

    setVisible(all[3]!, false)
    setVisible(all[0]!, true)
    expect(live()).toEqual([all[0]])
  })

  it('keeps every visible window live and pauses one once it is hidden', () => {
    const left = openTab('a')
    const right = openTab('b')
    expect(live()).toEqual([left, right])
    setVisible(left, false)
    expect(live()).toEqual([right])
  })

  it('leaves exactly one tab live when all of them are hidden', () => {
    const left = openTab('a')
    const right = openTab('b')
    left.visible = false
    setVisible(right, false)
    setVisible(left, false)
    expect(live()).toHaveLength(1)
  })

  it('hands over to one hidden tab when the live tab closes', () => {
    const first = openTab('a')
    setVisible(first, false)
    const second = openTab('b')
    setVisible(second, false)
    const third = openTab('c')
    inTab(third, () => third.close())
    tabs = [first, second]
    vi.advanceTimersByTime(2_000)
    expect(live()).toHaveLength(1)
  })

  it('recovers when two tabs pause because of crossed messages', () => {
    const first = openTab('a')
    setVisible(first, false)
    held = []
    const second = openTab('b')
    setVisible(second, false)
    // Both now react to what the other one said before it changed.
    inTab(first, () => first.events.get('visibilitychange')?.({}))
    while (held.length > 0) held.shift()!()
    held = null
    vi.advanceTimersByTime(2_000)
    expect(live()).toHaveLength(1)
  })

  it('takes over when the live tab disappears without closing', () => {
    const first = openTab('a')
    setVisible(first, false)
    const second = openTab('b')
    expect(live()).toEqual([second])

    second.channel.close()
    second.channel.postMessage = () => {}
    tabs = [first]
    vi.advanceTimersByTime(120_000)
    expect(live()).toEqual([])
    vi.advanceTimersByTime(90_000)
    expect(live()).toEqual([first])
  })
})

describe('useStreamsPaused', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('joins the other tabs once, not on every render', () => {
    const postMessage = vi.fn()
    vi.stubGlobal(
      'BroadcastChannel',
      class {
        postMessage = postMessage
        addEventListener() {}
        removeEventListener() {}
        close() {}
      },
    )
    const { rerender, unmount } = renderHook(() => useStreamsPaused())
    rerender()
    rerender()
    expect(postMessage.mock.calls.map(([message]) => message.type)).toEqual(['live'])
    unmount()
    expect(postMessage).toHaveBeenLastCalledWith(expect.objectContaining({ type: 'left' }))
  })
})
