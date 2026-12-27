'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'

interface ContextRailRegistryValue {
  rail: React.ReactNode
  setRail: React.Dispatch<React.SetStateAction<React.ReactNode>>
}

const ContextRailContext = React.createContext<ContextRailRegistryValue | null>(null)

/**
 * Provides a single shared ContextRail slot across the VantageDeck shell so deep routes
 * (`/servers/[id]`, `/admin`, `/docs`) mount ONE collapsible rail without double sidebars.
 */
export function VantageDeckProvider({ children }: { children: React.ReactNode }) {
  const [rail, setRail] = React.useState<React.ReactNode>(null)
  const value = React.useMemo(() => ({ rail, setRail }), [rail])

  return (
    <ContextRailContext.Provider value={value}>
      {children}
    </ContextRailContext.Provider>
  )
}

/**
 * Access the active VantageDeck ContextRail slot state.
 */
export function useContextRail() {
  const ctx = React.useContext(ContextRailContext)
  if (!ctx) {
    throw new Error('useContextRail must be used within a VantageDeckProvider or VantageDeck')
  }
  return ctx
}

/**
 * Declarative slot component rendered by deep pages (`/servers/[id]`, `/admin`, `/docs`)
 * to mount a single ContextRail into the enclosing VantageDeck without creating nested sidebars.
 */
export function ContextRailSlot({ children }: { children: React.ReactNode }) {
  const ctx = React.useContext(ContextRailContext)

  React.useEffect(() => {
    if (!ctx) return
    ctx.setRail(children)
    return () => {
      ctx.setRail(null)
    }
  }, [ctx, children])

  return null
}

export interface VantageDeckProps {
  horizonBar: React.ReactNode
  mobileDock?: React.ReactNode
  mobileNavSheet?: React.ReactNode
  /** Optional direct ContextRail; falls back to any mounted <ContextRailSlot>. */
  contextRail?: React.ReactNode
  /** Optional top-level route segment key to trigger smooth route-switch entry motion. */
  routeKey?: string
  children: React.ReactNode
  className?: string
  mainClassName?: string
}

function VantageDeckInner({
  horizonBar,
  mobileDock,
  mobileNavSheet,
  contextRail,
  routeKey,
  children,
  className,
  mainClassName,
}: VantageDeckProps) {
  const ctx = React.useContext(ContextRailContext)
  const activeRail = contextRail ?? ctx?.rail ?? null

  return (
    <div
      data-slot="vantage-deck"
      className={cn(
        'flex min-h-screen flex-col bg-[var(--ae-bg-canvas)] text-[var(--ae-text-primary)]',
        className,
      )}
    >
      {horizonBar}
      {mobileNavSheet}

      <div className="flex min-h-0 flex-1">
        {activeRail ? (
          <div data-slot="vantage-deck-rail" className="hidden shrink-0 lg:flex">
            {activeRail}
          </div>
        ) : null}

        <main
          className={cn(
            'min-w-0 flex-1',
            mobileDock ? 'pb-[calc(60px+env(safe-area-inset-bottom))] lg:pb-0' : undefined,
            mainClassName,
          )}
        >
          <div
            key={routeKey}
            data-slot="vantage-route-stage"
            data-route-key={routeKey}
            className={cn(
              'mx-auto w-full max-w-[1440px] px-4 py-5 lg:px-6 lg:py-6',
              routeKey ? 'ae-route-stage' : undefined,
            )}
          >
            {children}
          </div>
        </main>
      </div>

      {mobileDock}
    </div>
  )
}

/**
 * Split-Horizon flight-deck shell wrapping all dashboard routes.
 * Automatically provides a VantageDeckProvider when not already wrapped by one.
 */
export function VantageDeck(props: VantageDeckProps) {
  const existingCtx = React.useContext(ContextRailContext)
  if (existingCtx) {
    return <VantageDeckInner {...props} />
  }
  return (
    <VantageDeckProvider>
      <VantageDeckInner {...props} />
    </VantageDeckProvider>
  )
}
