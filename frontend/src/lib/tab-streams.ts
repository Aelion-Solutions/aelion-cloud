'use client'

import { useSyncExternalStore } from 'react'
import { randomUuid } from '@/lib/random-uuid'

/**
 * Over HTTP/1.1 a browser opens at most 6 connections per host, shared by all
 * tabs. Every open live stream keeps one of them, so tabs that nobody looks at
 * hand theirs over: a hidden tab pauses its streams while another tab of the
 * panel is live. One tab always stays live, so browser notifications keep
 * working while the panel is in the background.
 */

const CHANNEL_NAME = 'aelion-live-streams'
const ANNOUNCE_INTERVAL_MS = 30_000
/** Background timers may run only once a minute, so allow a few missed rounds. */
const SILENCE_LIMIT_MS = 150_000
/** Leaves a live tab time to answer before a paused one takes over. */
const TAKEOVER_DELAY_MS = 1_000
const TAKEOVER_JITTER_MS = 500

type TabMessage =
  | { type: 'live'; id: string; visible: boolean }
  | { type: 'left'; id: string }

const isVisible = () => document.visibilityState === 'visible'

export class TabStreams {
  private readonly id: string
  private readonly listeners = new Set<() => void>()
  private channel: BroadcastChannel | null = null
  private paused = false
  private lastHeard = 0
  private interval: ReturnType<typeof setInterval> | undefined
  private takeover: ReturnType<typeof setTimeout> | undefined

  constructor(id: string) {
    this.id = id
  }

  isPaused = (): boolean => this.paused

  subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener)
    if (this.listeners.size === 1) this.start()
    return () => {
      this.listeners.delete(listener)
      if (this.listeners.size === 0) this.stop()
    }
  }

  private start(): void {
    if (typeof BroadcastChannel === 'undefined') return
    this.channel = new BroadcastChannel(CHANNEL_NAME)
    this.channel.addEventListener('message', this.onMessage)
    document.addEventListener('visibilitychange', this.onVisibilityChange)
    window.addEventListener('pagehide', this.onPageHide)
    window.addEventListener('pageshow', this.onPageShow)
    this.interval = setInterval(this.onInterval, ANNOUNCE_INTERVAL_MS)
    this.announce()
  }

  private stop(): void {
    if (!this.channel) return
    this.onPageHide()
    clearInterval(this.interval)
    this.cancelTakeover()
    document.removeEventListener('visibilitychange', this.onVisibilityChange)
    window.removeEventListener('pagehide', this.onPageHide)
    window.removeEventListener('pageshow', this.onPageShow)
    this.channel.removeEventListener('message', this.onMessage)
    this.channel.close()
    this.channel = null
    this.paused = false
  }

  private post(message: TabMessage): void {
    this.channel?.postMessage(message)
  }

  private announce(): void {
    this.post({ type: 'live', id: this.id, visible: isVisible() })
  }

  private setPaused(paused: boolean): void {
    if (this.paused === paused) return
    this.paused = paused
    for (const listener of this.listeners) listener()
  }

  private resume(): void {
    this.cancelTakeover()
    this.setPaused(false)
    this.announce()
  }

  private cancelTakeover(): void {
    clearTimeout(this.takeover)
    this.takeover = undefined
  }

  private onMessage = (event: MessageEvent<TabMessage>): void => {
    const message = event.data
    if (message.type === 'left') {
      if (!this.paused) {
        this.announce()
      } else {
        this.takeover ??= setTimeout(
          () => this.resume(),
          TAKEOVER_DELAY_MS + Math.random() * TAKEOVER_JITTER_MS,
        )
      }
      return
    }

    this.lastHeard = Date.now()
    if (this.paused) {
      this.cancelTakeover()
      return
    }
    // Of two hidden tabs the lower id stays live, so they never both pause.
    if (!isVisible() && (message.visible || message.id < this.id)) {
      this.setPaused(true)
      // The sender may have paused meanwhile; without a live answer someone takes over.
      this.post({ type: 'left', id: this.id })
    } else if (!message.visible) {
      this.announce()
    }
  }

  private onVisibilityChange = (): void => {
    if (isVisible()) {
      this.resume()
    } else if (!this.paused) {
      // A visible tab in another window answers, and this one then pauses.
      this.announce()
    }
  }

  private onInterval = (): void => {
    if (!this.paused) {
      this.announce()
    } else if (Date.now() - this.lastHeard > SILENCE_LIMIT_MS) {
      // The live tab crashed or was discarded without saying goodbye.
      this.resume()
    }
  }

  private onPageHide = (): void => {
    if (!this.paused) this.post({ type: 'left', id: this.id })
  }

  private onPageShow = (event: PageTransitionEvent): void => {
    if (event.persisted) this.resume()
  }
}

let tabStreams: TabStreams | undefined

function getTabStreams(): TabStreams {
  tabStreams ??= new TabStreams(randomUuid())
  return tabStreams
}

// Stable references: a new subscribe function per render would make React leave
// and rejoin every time, and each round tells the other tabs to take over.
const subscribeToTabStreams = (listener: () => void) => getTabStreams().subscribe(listener)
const areStreamsPaused = () => getTabStreams().isPaused()
const neverPaused = () => false

/** True while this tab should keep its live streams closed. */
export function useStreamsPaused(): boolean {
  return useSyncExternalStore(subscribeToTabStreams, areStreamsPaused, neverPaused)
}
