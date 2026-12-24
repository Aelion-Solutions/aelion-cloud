import { beforeEach, describe, expect, it } from 'vitest'
import { config } from '@/config'
import { useConnectionStore } from '@/stores/connection'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import { useUIPreferencesStore } from '@/stores/ui-preferences'

describe('connection store', () => {
  beforeEach(() => {
    useConnectionStore.setState({
      status: 'connecting',
      lastChecked: null,
      consecutiveFailures: 0,
      errorMessage: null,
      retryTrigger: 0,
      isRetrying: false,
    })
  })

  it('tracks failures up to error threshold, resets on success, and supports manual retries', () => {
    useConnectionStore.getState().setStatus('disconnected', 'Offline')
    expect(useConnectionStore.getState().status).toBe('disconnected')
    expect(useConnectionStore.getState().errorMessage).toBe('Offline')
    expect(useConnectionStore.getState().lastChecked).toBeInstanceOf(Date)

    useConnectionStore.getState().triggerRetry()
    expect(useConnectionStore.getState().retryTrigger).toBe(1)
    expect(useConnectionStore.getState().isRetrying).toBe(true)

    useConnectionStore.getState().setRetrying(false)
    expect(useConnectionStore.getState().isRetrying).toBe(false)

    useConnectionStore.getState().recordFailure()
    expect(useConnectionStore.getState().consecutiveFailures).toBe(1)
    expect(useConnectionStore.getState().status).toBe('disconnected')

    for (let i = 1; i < config.connection.failuresBeforeError; i++) {
      useConnectionStore.getState().recordFailure()
    }
    expect(useConnectionStore.getState().consecutiveFailures).toBe(
      config.connection.failuresBeforeError,
    )
    expect(useConnectionStore.getState().status).toBe('error')

    useConnectionStore.getState().recordSuccess()
    expect(useConnectionStore.getState().consecutiveFailures).toBe(0)
    expect(useConnectionStore.getState().status).toBe('connected')
    expect(useConnectionStore.getState().errorMessage).toBeNull()
  })
})

describe('unsaved-changes store', () => {
  beforeEach(() => {
    useUnsavedChangesStore.getState().clearUnsavedChanges()
  })

  it('allows navigation when clean, blocks when dirty, and supports confirm/cancel', () => {
    expect(useUnsavedChangesStore.getState().tryNavigate('/servers')).toBe(true)
    expect(useUnsavedChangesStore.getState().showWarning).toBe(false)

    useUnsavedChangesStore.getState().setUnsavedChanges(true, ['security', 'mail'])
    expect(useUnsavedChangesStore.getState().tryNavigate('/nodes')).toBe(false)
    expect(useUnsavedChangesStore.getState().pendingNavigation).toBe('/nodes')
    expect(useUnsavedChangesStore.getState().showWarning).toBe(true)

    useUnsavedChangesStore.getState().cancelNavigation()
    expect(useUnsavedChangesStore.getState().pendingNavigation).toBeNull()
    expect(useUnsavedChangesStore.getState().showWarning).toBe(false)
    expect(useUnsavedChangesStore.getState().hasUnsavedChanges).toBe(true)

    useUnsavedChangesStore.getState().tryNavigate('/nodes')
    useUnsavedChangesStore.getState().confirmNavigation()
    expect(useUnsavedChangesStore.getState().hasUnsavedChanges).toBe(false)
    expect(useUnsavedChangesStore.getState().changedCategories).toEqual([])
    expect(useUnsavedChangesStore.getState().pendingNavigation).toBeNull()
  })
})

describe('ui-preferences store', () => {
  beforeEach(() => {
    useUIPreferencesStore.setState({
      nodesViewMode: 'grid',
      nodesStatusFilter: 'all',
      serversViewMode: 'grouped',
      groupsViewMode: 'grid',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
    })
  })

  it('updates view modes and resets node/group filters', () => {
    const store = useUIPreferencesStore.getState()
    store.setNodesViewMode('list')
    store.setNodesStatusFilter('connected')
    store.setServersViewMode('by-proxy')
    store.setGroupsViewMode('list')
    store.setGroupsStatusFilter('scaling')
    store.setGroupsModeFilter('autoscaled')

    expect(useUIPreferencesStore.getState()).toMatchObject({
      nodesViewMode: 'list',
      nodesStatusFilter: 'connected',
      serversViewMode: 'by-proxy',
      groupsViewMode: 'list',
      groupsStatusFilter: 'scaling',
      groupsModeFilter: 'autoscaled',
    })

    useUIPreferencesStore.getState().resetNodesFilters()
    expect(useUIPreferencesStore.getState().nodesStatusFilter).toBe('all')

    useUIPreferencesStore.getState().resetGroupsFilters()
    expect(useUIPreferencesStore.getState().groupsStatusFilter).toBe('all')
    expect(useUIPreferencesStore.getState().groupsModeFilter).toBe('all')
  })
})
