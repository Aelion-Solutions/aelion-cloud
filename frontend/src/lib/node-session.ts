import { formatDuration } from '@aelion/shared'

type NodeSessionFields = {
  isConnected?: boolean
  sessionConnectedAt?: string | null
  sessionUptimeSeconds?: number | null
}

export function getNodeSessionUptimeSeconds(node: NodeSessionFields): number | null {
  if (!node.isConnected) return null

  if (node.sessionConnectedAt) {
    return Math.max(0, Math.floor((Date.now() - new Date(node.sessionConnectedAt).getTime()) / 1000))
  }

  if (typeof node.sessionUptimeSeconds === 'number') {
    return Math.max(0, node.sessionUptimeSeconds)
  }

  return null
}

export function formatNodeSessionUptime(node: NodeSessionFields): string | null {
  const seconds = getNodeSessionUptimeSeconds(node)
  return seconds === null ? null : formatDuration(seconds)
}
