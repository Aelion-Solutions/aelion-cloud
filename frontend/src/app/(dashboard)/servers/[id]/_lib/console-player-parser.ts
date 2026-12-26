/**
 * Linear O(n) Minecraft console log parser for inline PlayerHead rendering.
 * Uses pure character scanning and `indexOf` — zero backtracking regular expressions (S8786-clean).
 */

export interface ConsolePlayerLookupEntry {
  uuid: string
  username: string
}

export interface ConsolePlayerMention {
  username: string
  uuid: string | null
  /** Start character offset of the username in the ANSI-stripped message string. */
  start: number
  /** Character length of the username in the ANSI-stripped message string. */
  length: number
}

const MIN_USERNAME_LEN = 3
const MAX_USERNAME_LEN = 16

const PLAYER_ACTION_SUFFIXES = [
  ' joined the game',
  ' left the game',
  ' transferred ',
  ' lost connection',
] as const

function isMinecraftUsernameChar(code: number): boolean {
  return (
    (code >= 48 && code <= 57) || // 0-9
    (code >= 65 && code <= 90) || // A-Z
    (code >= 97 && code <= 122) || // a-z
    code === 95 // _
  )
}

export function isValidMinecraftUsername(candidate: string): boolean {
  if (candidate.length < MIN_USERNAME_LEN || candidate.length > MAX_USERNAME_LEN) {
    return false
  }
  for (let i = 0; i < candidate.length; i += 1) {
    if (!isMinecraftUsernameChar(candidate.charCodeAt(i))) {
      return false
    }
  }
  return true
}

/**
 * Advances past standard Minecraft/Paper/Velocity bracketed prefixes such as:
 * `[12:34:56 INFO]: `, `[12:34:56] [Server thread/INFO]: `, or `[INFO] `.
 */
function skipLogHeaderPrefix(text: string): number {
  let cursor = 0
  const len = text.length

  while (cursor < len && text.charCodeAt(cursor) === 32) {
    cursor += 1
  }

  // Consume up to 3 bracketed header blocks like `[12:34:56]` `[Server thread/INFO]:`
  for (let block = 0; block < 3; block += 1) {
    if (cursor >= len || text.charCodeAt(cursor) !== 91) {
      break
    }
    const closeIdx = text.indexOf(']', cursor + 1)
    if (closeIdx === -1 || closeIdx - cursor > 64) {
      break
    }
    cursor = closeIdx + 1
    if (cursor < len && text.charCodeAt(cursor) === 58) {
      cursor += 1
    }
    while (cursor < len && text.charCodeAt(cursor) === 32) {
      cursor += 1
    }
  }

  return cursor
}

function resolveKnownUuid(
  username: string,
  playersByLowerName?: ReadonlyMap<string, ConsolePlayerLookupEntry>,
): string | null {
  if (!playersByLowerName) return null
  return playersByLowerName.get(username.toLowerCase())?.uuid ?? null
}

/**
 * Finds a player mention in a stripped Minecraft console line:
 * - Chat lines: `<AlexPvP> message` or `< AlexPvP > message`
 * - Action lines: `AlexPvP joined the game`, `AlexPvP left the game`,
 *   `AlexPvP transferred ...`, `AlexPvP lost connection...`
 */
export function parseConsolePlayerMention(
  plainText: string,
  playersByLowerName?: ReadonlyMap<string, ConsolePlayerLookupEntry>,
): ConsolePlayerMention | null {
  if (!plainText) return null

  const bodyStart = skipLogHeaderPrefix(plainText)
  if (bodyStart >= plainText.length) return null

  // 1. Chat line: `<Username> ...` or `< Username > ...`
  if (plainText.charCodeAt(bodyStart) === 60) {
    const closeAngle = plainText.indexOf('>', bodyStart + 1)
    if (closeAngle !== -1 && closeAngle - bodyStart <= MAX_USERNAME_LEN + 4) {
      let nameStart = bodyStart + 1
      let nameEnd = closeAngle
      while (nameStart < nameEnd && plainText.charCodeAt(nameStart) === 32) {
        nameStart += 1
      }
      while (nameEnd > nameStart && plainText.charCodeAt(nameEnd - 1) === 32) {
        nameEnd -= 1
      }
      const candidate = plainText.slice(nameStart, nameEnd)
      if (isValidMinecraftUsername(candidate)) {
        return {
          username: candidate,
          uuid: resolveKnownUuid(candidate, playersByLowerName),
          start: nameStart,
          length: candidate.length,
        }
      }
    }
  }

  // 2. Leading player action line: `<Username> joined the game`, `left the game`, `transferred ...`
  let tokenEnd = bodyStart
  while (
    tokenEnd < plainText.length &&
    tokenEnd - bodyStart <= MAX_USERNAME_LEN &&
    isMinecraftUsernameChar(plainText.charCodeAt(tokenEnd))
  ) {
    tokenEnd += 1
  }

  const candidate = plainText.slice(bodyStart, tokenEnd)
  if (!isValidMinecraftUsername(candidate)) {
    return null
  }

  const rest = plainText.slice(tokenEnd)
  for (const suffix of PLAYER_ACTION_SUFFIXES) {
    if (rest.startsWith(suffix)) {
      return {
        username: candidate,
        uuid: resolveKnownUuid(candidate, playersByLowerName),
        start: bodyStart,
        length: candidate.length,
      }
    }
  }

  return null
}

/**
 * Builds a case-insensitive username -> player lookup map for console avatar resolution.
 */
export function buildConsolePlayerMap(
  players: ReadonlyArray<{ uuid: string; username: string }>,
): Map<string, ConsolePlayerLookupEntry> {
  const map = new Map<string, ConsolePlayerLookupEntry>()
  for (const player of players) {
    if (player.username) {
      map.set(player.username.toLowerCase(), {
        uuid: player.uuid,
        username: player.username,
      })
    }
  }
  return map
}
