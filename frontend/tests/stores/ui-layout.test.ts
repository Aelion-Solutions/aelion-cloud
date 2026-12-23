import { describe, expect, it } from 'vitest'
import { migrateUILayoutState, useUILayoutStore } from '@/stores/ui-layout'

describe('ui layout store', () => {
  it('migrates the old compact layout value', () => {
    expect(migrateUILayoutState({ layout: 'compact' })).toEqual({ compact: true })
    expect(migrateUILayoutState({ layout: 'sidebar' })).toEqual({ compact: false })
    expect(migrateUILayoutState({ layout: 'topnav' })).toEqual({ compact: false })
    expect(migrateUILayoutState({ compact: true })).toEqual({ compact: true })
    expect(migrateUILayoutState(undefined)).toEqual({ compact: false })
  })

  it('toggles and persists compact', () => {
    useUILayoutStore.setState({ compact: false })
    useUILayoutStore.getState().toggleCompact()
    expect(useUILayoutStore.getState().compact).toBe(true)
    useUILayoutStore.getState().setCompact(false)
    expect(useUILayoutStore.getState().compact).toBe(false)
  })
})
