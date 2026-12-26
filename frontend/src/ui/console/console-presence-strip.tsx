'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'
import { PlayerHead } from '../primitives/player-head'

export interface ConsolePresencePlayer {
  uuid: string
  username: string
}

export interface ConsolePresenceStripProps extends React.HTMLAttributes<HTMLDivElement> {
  players: readonly ConsolePresencePlayer[]
  totalCount?: number
  maxVisible?: number
  onSelectPlayer?: (player: ConsolePresencePlayer) => void
}

/**
 * Compact horizontal presence strip displaying 20px PlayerHead chips for online players
 * on the active server, plus a `+N` overflow indicator.
 */
export function ConsolePresenceStrip({
  players,
  totalCount,
  maxVisible = 6,
  onSelectPlayer,
  className,
  ...props
}: ConsolePresenceStripProps) {
  const total = totalCount ?? players.length
  const visible = players.slice(0, maxVisible)
  const overflow = Math.max(0, total - visible.length)

  return (
    <div
      data-slot="console-presence-strip"
      className={cn(
        'flex flex-wrap items-center gap-1.5 border-b border-[var(--ae-console-border)] bg-[var(--ae-console-presence)] px-3 py-1.5 text-[0.75rem]',
        className,
      )}
      {...props}
    >
      <span className="mr-1 font-medium tabular-nums text-[var(--ae-console-ts)]">
        Online ({total})
      </span>

      {visible.length === 0 ? (
        <span className="text-[var(--ae-console-ts)]">No players connected</span>
      ) : (
        <>
          {visible.map((player) => {
            const chipClass = cn(
              'inline-flex items-center gap-1.5 rounded-[var(--ae-radius-xs)] border border-[var(--ae-console-border)] bg-[var(--ae-console-chip)] px-1.5 py-0.5 text-[var(--ae-console-text)]',
              onSelectPlayer
                ? 'cursor-pointer transition-[border-color,background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-control)]'
                : undefined,
            )

            if (onSelectPlayer) {
              return (
                <button
                  key={player.uuid}
                  type="button"
                  onClick={() => onSelectPlayer(player)}
                  className={chipClass}
                >
                  <PlayerHead uuid={player.uuid} username={player.username} size="sm" />
                  <span className="font-mono text-[0.75rem]">{player.username}</span>
                </button>
              )
            }

            return (
              <span key={player.uuid} className={chipClass}>
                <PlayerHead uuid={player.uuid} username={player.username} size="sm" />
                <span className="font-mono text-[0.75rem]">{player.username}</span>
              </span>
            )
          })}

          {overflow > 0 ? (
            <span
              data-slot="console-presence-overflow"
              className="inline-flex items-center rounded-[var(--ae-radius-xs)] border border-[var(--ae-console-border)] bg-[var(--ae-console-chip)] px-1.5 py-0.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-console-ts)]"
            >
              +{overflow}
            </span>
          ) : null}
        </>
      )}
    </div>
  )
}
