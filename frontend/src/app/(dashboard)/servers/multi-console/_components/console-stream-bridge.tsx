'use client'

import { useConsoleStream, type ConsoleMessage } from '@/lib/rpc'

interface ConsoleStreamBridgeProps {
  serverId: string
  enabled?: boolean
  onOutput: (line: ConsoleMessage) => void
  onHistory: (lines: ConsoleMessage[]) => void
  onError: (error: unknown) => void
}

/** Mounts one OpenConsole stream per server without violating Rules of Hooks. */
export function ConsoleStreamBridge({
  serverId,
  enabled = true,
  onOutput,
  onHistory,
  onError,
}: ConsoleStreamBridgeProps) {
  useConsoleStream(
    serverId,
    {
      onOutput,
      onHistory,
      onError,
    },
    enabled,
  )
  return null
}
