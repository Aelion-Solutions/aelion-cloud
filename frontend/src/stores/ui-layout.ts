'use client'

import { create } from 'zustand'
import { persist } from 'zustand/middleware'

interface UILayoutState {
  compact: boolean
  setCompact: (compact: boolean) => void
  toggleCompact: () => void
}

export function migrateUILayoutState(persisted: unknown): Pick<UILayoutState, 'compact'> {
  if (!persisted || typeof persisted !== 'object') {
    return { compact: false }
  }
  const raw = persisted as { compact?: unknown; layout?: unknown }
  if (typeof raw.compact === 'boolean') {
    return { compact: raw.compact }
  }
  return { compact: raw.layout === 'compact' }
}

export const useUILayoutStore = create<UILayoutState>()(
  persist(
    (set) => ({
      compact: false,
      setCompact: (compact) => set({ compact }),
      toggleCompact: () => set((state) => ({ compact: !state.compact })),
    }),
    {
      name: 'ui-layout',
      version: 1,
      partialize: (state) => ({ compact: state.compact }),
      migrate: (persistedState) => migrateUILayoutState(persistedState),
    },
  ),
)
