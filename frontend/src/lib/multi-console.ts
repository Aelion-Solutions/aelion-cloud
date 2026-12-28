import type { ConsoleMessage } from '@/lib/rpc'

export interface TaggedConsoleMessage extends ConsoleMessage {
  serverId: string
  serverName: string
  seq: number
}

export function tagConsoleMessages(
  serverId: string,
  serverName: string,
  lines: ConsoleMessage[],
  startSeq: number,
): TaggedConsoleMessage[] {
  return lines.map((line, index) => ({
    ...line,
    serverId,
    serverName,
    seq: startSeq + index,
  }))
}

/**
 * Splits a replayed history (the latest lines only) into the lines on screen
 * that stay and the replayed lines that are new. Matches by content because
 * live lines carry the daemon's time and replayed ones the panel's.
 */
export function mergeConsoleHistory<T extends ConsoleMessage>(
  shown: readonly T[],
  history: readonly ConsoleMessage[],
): { kept: T[]; added: ConsoleMessage[] } {
  for (let overlap = Math.min(shown.length, history.length); overlap > 0; overlap -= 1) {
    const offset = shown.length - overlap
    let index = 0
    while (index < overlap && shown[offset + index]!.content === history[index]!.content) index += 1
    if (index === overlap) return { kept: [...shown], added: history.slice(overlap) }
  }
  const start = history[0]?.timestamp
  return {
    kept: start ? shown.filter((message) => message.timestamp < start) : [],
    added: [...history],
  }
}

/** Applies a server's replayed history without repeating or reordering lines on screen. */
export function applyServerConsoleHistory(
  messages: TaggedConsoleMessage[],
  serverId: string,
  serverName: string,
  history: ConsoleMessage[],
  startSeq: number,
): TaggedConsoleMessage[] {
  const others = messages.filter((message) => message.serverId !== serverId)
  const { kept, added } = mergeConsoleHistory(
    messages.filter((message) => message.serverId === serverId),
    history,
  )
  return [...others, ...kept, ...tagConsoleMessages(serverId, serverName, added, startSeq)]
    .sort((a, b) => a.seq - b.seq)
}

export function appendTaggedConsoleLine(
  messages: TaggedConsoleMessage[],
  serverId: string,
  serverName: string,
  line: ConsoleMessage,
  seq: number,
  maxLines: number,
): TaggedConsoleMessage[] {
  const next = [
    ...messages,
    {
      ...line,
      serverId,
      serverName,
      seq,
    },
  ]
  if (next.length <= maxLines) return next
  return next.slice(next.length - maxLines)
}

export function filterFocusedConsoleMessages(
  messages: TaggedConsoleMessage[],
  focusedServerId: string | null,
): TaggedConsoleMessage[] {
  if (!focusedServerId) return messages
  return messages.filter((message) => message.serverId === focusedServerId)
}

export function parseMultiConsoleIds(raw: string | null): string[] {
  if (!raw) return []
  const seen = new Set<string>()
  const ids: string[] = []
  for (const part of raw.split(',')) {
    const id = part.trim()
    if (!id || seen.has(id)) continue
    seen.add(id)
    ids.push(id)
  }
  return ids
}
