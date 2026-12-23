'use client'

import { useCallback, useEffect, useRef, useState, type KeyboardEvent } from 'react'

const STORAGE_PREFIX = 'aelion-console-cmd-history'
const MAX_HISTORY = 100

function readHistory(key: string): string[] {
  if (typeof window === 'undefined') return []
  try {
    const raw = sessionStorage.getItem(key)
    if (!raw) return []
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .filter((item): item is string => typeof item === 'string' && item.length > 0)
      .slice(-MAX_HISTORY)
  } catch {
    return []
  }
}

function writeHistory(key: string, history: string[]): void {
  try {
    sessionStorage.setItem(key, JSON.stringify(history.slice(-MAX_HISTORY)))
  } catch {
    // Ignore quota / private-mode failures
  }
}

/**
 * Per-scope console command recall (ArrowUp / ArrowDown), persisted in sessionStorage
 * for the current browser tab only. Scope is typically a server id, or a multi-console key.
 */
export function useConsoleCommandHistory(scopeId: string) {
  const storageKey = `${STORAGE_PREFIX}:${scopeId}`
  const [history, setHistory] = useState(() => readHistory(storageKey))
  const indexRef = useRef(-1)
  const draftRef = useRef('')

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Re-hydrate when navigating between scopes
    setHistory(readHistory(storageKey))
    indexRef.current = -1
    draftRef.current = ''
  }, [storageKey])

  const push = useCallback(
    (command: string) => {
      const trimmed = command.trim()
      if (!trimmed) return

      setHistory((prev) => {
        const next =
          prev[prev.length - 1] === trimmed
            ? prev
            : [...prev, trimmed].slice(-MAX_HISTORY)
        writeHistory(storageKey, next)
        return next
      })
      indexRef.current = -1
      draftRef.current = ''
    },
    [storageKey],
  )

  const handleKeyDown = useCallback(
    (
      event: KeyboardEvent<HTMLInputElement>,
      currentValue: string,
      setValue: (value: string) => void,
    ) => {
      if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return
      if (history.length === 0) return

      event.preventDefault()

      // If the input no longer matches the last recalled entry, the user has
      // typed over it (edited, cleared, or replaced the line). Treat the
      // current value as a fresh draft so we don't overwrite their input
      // with the stored draftRef or continue walking history from a stale
      // position.
      if (
        indexRef.current !== -1 &&
        currentValue !== history[indexRef.current]
      ) {
        indexRef.current = -1
        draftRef.current = ''
      }

      if (event.key === 'ArrowUp') {
        if (indexRef.current === -1) {
          draftRef.current = currentValue
          indexRef.current = history.length - 1
        } else if (indexRef.current > 0) {
          indexRef.current -= 1
        }
        setValue(history[indexRef.current] ?? '')
        return
      }

      if (indexRef.current === -1) return
      if (indexRef.current < history.length - 1) {
        indexRef.current += 1
        setValue(history[indexRef.current] ?? '')
        return
      }

      indexRef.current = -1
      setValue(draftRef.current)
    },
    [history],
  )

  return { push, handleKeyDown }
}
