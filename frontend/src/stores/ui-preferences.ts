'use client'

import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export type NodesViewMode = 'grid' | 'list'
export type NodesStatusFilter = 'all' | 'connected' | 'disconnected' | 'locked'
export type ServersViewMode = 'grouped' | 'by-proxy' | 'list'
export type GroupsViewMode = 'grid' | 'list'
export type GroupsStatusFilter = 'all' | 'active' | 'paused' | 'scaling' | 'error'
export type GroupsModeFilter = 'all' | 'autoscaled' | 'static'

interface UIPreferencesState {
  nodesViewMode: NodesViewMode
  nodesStatusFilter: NodesStatusFilter
  serversViewMode: ServersViewMode
  groupsViewMode: GroupsViewMode
  groupsStatusFilter: GroupsStatusFilter
  groupsModeFilter: GroupsModeFilter
  setNodesViewMode: (mode: NodesViewMode) => void
  setNodesStatusFilter: (filter: NodesStatusFilter) => void
  setServersViewMode: (mode: ServersViewMode) => void
  setGroupsViewMode: (mode: GroupsViewMode) => void
  setGroupsStatusFilter: (filter: GroupsStatusFilter) => void
  setGroupsModeFilter: (filter: GroupsModeFilter) => void
  resetNodesFilters: () => void
  resetGroupsFilters: () => void
}

export const useUIPreferencesStore = create<UIPreferencesState>()(
  persist(
    (set) => ({
      nodesViewMode: 'grid',
      nodesStatusFilter: 'all',
      serversViewMode: 'grouped',
      groupsViewMode: 'grid',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
      setNodesViewMode: (nodesViewMode) => set({ nodesViewMode }),
      setNodesStatusFilter: (nodesStatusFilter) => set({ nodesStatusFilter }),
      setServersViewMode: (serversViewMode) => set({ serversViewMode }),
      setGroupsViewMode: (groupsViewMode) => set({ groupsViewMode }),
      setGroupsStatusFilter: (groupsStatusFilter) => set({ groupsStatusFilter }),
      setGroupsModeFilter: (groupsModeFilter) => set({ groupsModeFilter }),
      resetNodesFilters: () => set({ nodesStatusFilter: 'all' }),
      resetGroupsFilters: () => set({ groupsStatusFilter: 'all', groupsModeFilter: 'all' }),
    }),
    {
      name: 'aelion-ui-prefs',
    }
  )
)
