import { beforeEach, describe, expect, it } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import { getPageTitle, useDocumentTitle } from '@/hooks/use-document-title'
import { useSessionTab } from '@/hooks/use-session-tab'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'

describe('useDocumentTitle and getPageTitle', () => {
  beforeEach(() => {
    document.title = 'Initial Title'
    const current = useRuntimeSettingsStore.getState().settings
    useRuntimeSettingsStore.setState({
      settings: {
        ...current,
        branding: {
          ...current.branding,
          siteName: 'Aelion',
        },
      },
    })
  })

  it('sets document title with branding and restores previous title on unmount', () => {
    const { unmount, rerender } = renderHook(({ title }) => useDocumentTitle(title), {
      initialProps: { title: 'Servers' },
    })

    expect(document.title).toContain('Servers · Aelion')

    rerender({ title: '' })
    expect(document.title).toMatch(/^Aelion · /)

    unmount()
    expect(document.title).toBe('Initial Title')
  })

  it('resolves exact, nested, and unknown route titles', () => {
    expect(getPageTitle('/dashboard')).toBe('Dashboard')
    expect(getPageTitle('/servers/srv-123/console')).toBe('Servers')
    expect(getPageTitle('/unknown/path')).toBe('')
  })
})

describe('useSessionTab', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('persists tab per entity key and re-hydrates when entity id changes', () => {
    sessionStorage.setItem('server:srv-2', 'files')

    const { result, rerender } = renderHook(
      ({ id }) => useSessionTab('server', id, 'console'),
      { initialProps: { id: 'srv-1' } },
    )

    expect(result.current[0]).toBe('console')

    act(() => {
      result.current[1]('metrics')
    })
    expect(result.current[0]).toBe('metrics')
    expect(sessionStorage.getItem('server:srv-1')).toBe('metrics')

    rerender({ id: 'srv-2' })
    expect(result.current[0]).toBe('files')
  })
})
