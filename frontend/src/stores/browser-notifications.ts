'use client'

import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export type BrowserNotificationEventKey =
  | 'serverCrashed'
  | 'serverOffline'
  | 'serverOnline'
  | 'nodeOffline'
  | 'nodeOnline'
  | 'jobFailed'
  | 'jobCompleted'

export type BrowserNotificationEvents = Record<BrowserNotificationEventKey, boolean>

export const DEFAULT_BROWSER_NOTIFICATION_EVENTS: BrowserNotificationEvents = {
  serverCrashed: true,
  serverOffline: false,
  serverOnline: false,
  nodeOffline: true,
  nodeOnline: false,
  jobFailed: true,
  jobCompleted: true,
}

export interface BrowserNotificationsState {
  enabled: boolean
  onlyWhenHidden: boolean
  events: BrowserNotificationEvents
  setEnabled: (enabled: boolean) => void
  setOnlyWhenHidden: (onlyWhenHidden: boolean) => void
  setEventEnabled: (key: BrowserNotificationEventKey, enabled: boolean) => void
  reset: () => void
}

export const useBrowserNotificationsStore = create<BrowserNotificationsState>()(
  persist(
    (set) => ({
      enabled: false,
      onlyWhenHidden: true,
      events: { ...DEFAULT_BROWSER_NOTIFICATION_EVENTS },
      setEnabled: (enabled) => set({ enabled }),
      setOnlyWhenHidden: (onlyWhenHidden) => set({ onlyWhenHidden }),
      setEventEnabled: (key, enabled) =>
        set((state) => ({
          events: {
            ...state.events,
            [key]: enabled,
          },
        })),
      reset: () =>
        set({
          enabled: false,
          onlyWhenHidden: true,
          events: { ...DEFAULT_BROWSER_NOTIFICATION_EVENTS },
        }),
    }),
    {
      name: 'aelion-browser-notifications',
      merge: (persistedState, currentState) => {
        const persisted = (persistedState ?? {}) as Partial<BrowserNotificationsState>
        return {
          ...currentState,
          ...persisted,
          events: {
            ...DEFAULT_BROWSER_NOTIFICATION_EVENTS,
            ...(persisted.events ?? {}),
          },
        }
      },
    },
  ),
)
