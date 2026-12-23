'use client'

import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import {
  removeRecentServer,
  touchRecentServers,
  type RecentServer,
} from '@/lib/recent-servers'

interface RecentServersState {
  byUserId: Record<string, RecentServer[]>
  touch: (userId: string, server: RecentServer) => void
  remove: (userId: string, serverId: string) => void
}

export const useRecentServersStore = create<RecentServersState>()(
  persist(
    (set) => ({
      byUserId: {},
      touch: (userId, server) => {
        if (!userId || !server.id) return
        set((state) => ({
          byUserId: {
            ...state.byUserId,
            [userId]: touchRecentServers(state.byUserId[userId] ?? [], server),
          },
        }))
      },
      remove: (userId, serverId) => {
        if (!userId || !serverId) return
        set((state) => {
          const current = state.byUserId[userId]
          if (!current) return state
          return {
            byUserId: {
              ...state.byUserId,
              [userId]: removeRecentServer(current, serverId),
            },
          }
        })
      },
    }),
    {
      name: 'aelion-recent-servers',
      partialize: (state) => ({ byUserId: state.byUserId }),
    },
  ),
)
