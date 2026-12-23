import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import type { KeyboardEvent } from 'react'
import { useConsoleCommandHistory } from '@/hooks/use-console-command-history'

function keyEvent(key: 'ArrowUp' | 'ArrowDown'): KeyboardEvent<HTMLInputElement> {
  return {
    key,
    preventDefault: vi.fn(),
  } as unknown as KeyboardEvent<HTMLInputElement>
}

describe('useConsoleCommandHistory', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('persists pushed commands in sessionStorage per scope', () => {
    const { result } = renderHook(() => useConsoleCommandHistory('srv-a'))

    act(() => {
      result.current.push('list')
      result.current.push('say hi')
    })

    expect(JSON.parse(sessionStorage.getItem('aelion-console-cmd-history:srv-a')!)).toEqual([
      'list',
      'say hi',
    ])
  })

  it('keeps history isolated between scopes', () => {
    const a = renderHook(() => useConsoleCommandHistory('srv-a'))
    const b = renderHook(() => useConsoleCommandHistory('srv-b'))

    act(() => {
      a.result.current.push('whitelist list')
      b.result.current.push('tps')
    })

    expect(JSON.parse(sessionStorage.getItem('aelion-console-cmd-history:srv-a')!)).toEqual([
      'whitelist list',
    ])
    expect(JSON.parse(sessionStorage.getItem('aelion-console-cmd-history:srv-b')!)).toEqual([
      'tps',
    ])
  })

  it('skips consecutive duplicate pushes', () => {
    const { result } = renderHook(() => useConsoleCommandHistory('srv-a'))

    act(() => {
      result.current.push('list')
      result.current.push('list')
      result.current.push('tps')
    })

    expect(JSON.parse(sessionStorage.getItem('aelion-console-cmd-history:srv-a')!)).toEqual([
      'list',
      'tps',
    ])
  })

  it('navigates with ArrowUp and ArrowDown, restoring the draft', () => {
    const { result } = renderHook(() => useConsoleCommandHistory('srv-a'))
    let value = 'partial'

    act(() => {
      result.current.push('one')
      result.current.push('two')
    })

    const setValue = (next: string) => {
      value = next
    }

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('two')

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('one')

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowDown'), value, setValue)
    })
    expect(value).toBe('two')

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowDown'), value, setValue)
    })
    expect(value).toBe('partial')
  })

  it('keeps the edited recall untouched when ArrowDown has nowhere to go', () => {
    const { result } = renderHook(() => useConsoleCommandHistory('srv-a'))
    let value = 'partial'

    act(() => {
      result.current.push('one')
      result.current.push('two')
    })

    const setValue = (next: string) => {
      value = next
    }

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('two')

    // User types over the recalled command. Because they've diverged from
    // the recall, the input is a fresh draft; ArrowDown must not clobber
    // it with the pre-recall draftRef.
    value = 'two extra'

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowDown'), value, setValue)
    })
    expect(value).toBe('two extra')
  })

  it('restarts browsing from the newest entry after the recalled line is edited', () => {
    const { result } = renderHook(() => useConsoleCommandHistory('srv-a'))
    let value = 'partial'

    act(() => {
      result.current.push('one')
      result.current.push('two')
    })

    const setValue = (next: string) => {
      value = next
    }

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('two')

    // User types over the recalled command.
    value = 'two extra'

    // ArrowUp should treat the edited value as the new draft and start
    // browsing again from the newest entry, rather than silently walking
    // further back in history and discarding the edit.
    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('two')

    // ArrowDown should now restore the edited draft, not the pre-recall
    // "partial" value.
    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowDown'), value, setValue)
    })
    expect(value).toBe('two extra')
  })

  it('treats a cleared line as a fresh draft on subsequent ArrowUp', () => {
    const { result } = renderHook(() => useConsoleCommandHistory('srv-a'))
    let value = ''

    act(() => {
      result.current.push('one')
      result.current.push('two')
    })

    const setValue = (next: string) => {
      value = next
    }

    // Recall the newest entry.
    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('two')

    // User clears the input and types a brand new command.
    value = 'fresh cmd'

    // ArrowUp should start browsing from the newest entry, saving the fresh
    // typing as the draft rather than walking further back and discarding it.
    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('two')

    // ArrowDown from the newest entry should restore the fresh draft, not
    // the pre-recall empty draft.
    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowDown'), value, setValue)
    })
    expect(value).toBe('fresh cmd')
  })

  it('rehydrates history when the scope id changes', () => {
    sessionStorage.setItem(
      'aelion-console-cmd-history:srv-b',
      JSON.stringify(['saved']),
    )

    const { result, rerender } = renderHook(
      ({ id }: { id: string }) => useConsoleCommandHistory(id),
      { initialProps: { id: 'srv-a' } },
    )

    act(() => {
      result.current.push('fresh')
    })

    let value = ''
    const setValue = (next: string) => {
      value = next
    }

    rerender({ id: 'srv-b' })

    act(() => {
      result.current.handleKeyDown(keyEvent('ArrowUp'), value, setValue)
    })
    expect(value).toBe('saved')
  })
})
