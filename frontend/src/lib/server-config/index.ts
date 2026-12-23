import * as yaml from 'js-yaml'

export const IMPORTANT_SERVER_PROPERTIES = [
  'motd',
  'max-players',
  'gamemode',
  'difficulty',
  'online-mode',
  'white-list',
  'enforce-whitelist',
  'pvp',
  'view-distance',
  'simulation-distance',
  'spawn-protection',
  'hardcore',
  'level-name',
  'server-port',
] as const

export type ImportantServerPropertyKey = (typeof IMPORTANT_SERVER_PROPERTIES)[number]

export type PropertiesMap = Record<string, string>

export function parseProperties(content: string): PropertiesMap {
  const result: PropertiesMap = {}
  for (const line of content.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const equalsIndex = trimmed.indexOf('=')
    if (equalsIndex === -1) continue
    const key = trimmed.substring(0, equalsIndex).trim()
    const value = trimmed.substring(equalsIndex + 1)
    if (key) result[key] = value
  }
  return result
}

/**
 * Merge edited keys back into the original properties text, preserving
 * comments and unknown keys. Appends missing edited keys at the end.
 */
export function mergePropertiesContent(
  originalContent: string,
  edits: Partial<Record<string, string>>,
): string {
  const remaining = new Map(
    Object.entries(edits).filter((entry): entry is [string, string] => entry[1] !== undefined),
  )
  const lines = originalContent.split('\n')
  const updated = lines.map((line) => {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) return line
    const equalsIndex = trimmed.indexOf('=')
    if (equalsIndex === -1) return line
    const key = trimmed.substring(0, equalsIndex).trim()
    if (!remaining.has(key)) return line
    const value = remaining.get(key)!
    remaining.delete(key)
    const prefixMatch = line.match(/^(\s*)/)
    const prefix = prefixMatch?.[1] ?? ''
    return `${prefix}${key}=${value}`
  })

  if (remaining.size > 0) {
    const needsNewline = updated.length > 0 && updated[updated.length - 1] !== ''
    if (needsNewline) updated.push('')
    for (const [key, value] of remaining) {
      updated.push(`${key}=${value}`)
    }
  }

  return updated.join('\n')
}

export function getImportantPropertyValues(map: PropertiesMap): Record<ImportantServerPropertyKey, string> {
  const values = {} as Record<ImportantServerPropertyKey, string>
  for (const key of IMPORTANT_SERVER_PROPERTIES) {
    values[key] = map[key] ?? ''
  }
  return values
}

export function propertiesRequestsOnlineModeTrue(content: string): boolean {
  const match = content.replace(/\r\n/g, '\n').match(/^online-mode\s*=\s*(true|false)\s*$/im)
  return (match?.[1] ?? '').toLowerCase() === 'true'
}

// --- Player lists ---

export interface PlayerListEntry {
  uuid?: string
  name?: string
  level?: number
  bypassesPlayerLimit?: boolean
  reason?: string
  expires?: string | null
  source?: string
  created?: string
}

export type PlayerListKind = 'ops' | 'whitelist' | 'banned-players'

export function parsePlayerList(content: string): PlayerListEntry[] {
  const trimmed = content.trim()
  if (!trimmed) return []
  const data = JSON.parse(trimmed) as unknown
  if (!Array.isArray(data)) {
    throw new Error('Player list must be a JSON array')
  }
  return data as PlayerListEntry[]
}

export function serializePlayerList(entries: PlayerListEntry[]): string {
  return `${JSON.stringify(entries, null, 2)}\n`
}

export function playerListFileName(kind: PlayerListKind): string {
  switch (kind) {
    case 'ops':
      return 'ops.json'
    case 'whitelist':
      return 'whitelist.json'
    case 'banned-players':
      return 'banned-players.json'
  }
}

export {
  VELOCITY_IMPORTANT_KEYS,
  mergeVelocityImportant,
  parseVelocityImportant,
  type VelocityImportantKey,
  type VelocityImportantValues,
} from './velocity'

// --- BungeeCord config.yml ---

export interface BungeeImportantValues {
  host: string
  motd: string
  max_players: string
  online_mode: string
  ip_forward: string
}

export function parseBungeeImportant(content: string): BungeeImportantValues {
  const empty: BungeeImportantValues = {
    host: '',
    motd: '',
    max_players: '',
    online_mode: '',
    ip_forward: '',
  }
  try {
    const data = yaml.load(content) as Record<string, unknown> | null
    if (!data || typeof data !== 'object') return empty

    const listeners = Array.isArray(data.listeners) ? data.listeners : []
    const first = (listeners[0] && typeof listeners[0] === 'object'
      ? listeners[0]
      : {}) as Record<string, unknown>

    return {
      host: first.host != null ? String(first.host) : '',
      motd: first.motd != null ? String(first.motd) : '',
      max_players: first.max_players != null ? String(first.max_players) : '',
      online_mode: data.online_mode != null ? String(data.online_mode) : '',
      ip_forward: data.ip_forward != null ? String(data.ip_forward) : '',
    }
  } catch {
    return empty
  }
}

/**
 * Apply important Bungee fields via YAML load/dump.
 * Does not touch the `servers` map (Aero owns the live registry in memory).
 */
export function mergeBungeeImportant(
  originalContent: string,
  edits: Partial<BungeeImportantValues>,
): string {
  const data = (yaml.load(originalContent) as Record<string, unknown> | null) ?? {}
  if (typeof data !== 'object' || Array.isArray(data)) {
    throw new Error('BungeeCord config.yml must be a YAML object')
  }

  if (edits.online_mode !== undefined && edits.online_mode !== '') {
    data.online_mode = edits.online_mode === 'true'
  }
  if (edits.ip_forward !== undefined && edits.ip_forward !== '') {
    data.ip_forward = edits.ip_forward === 'true'
  }

  const listeners = Array.isArray(data.listeners) ? [...data.listeners] : [{}]
  const first = (listeners[0] && typeof listeners[0] === 'object'
    ? { ...(listeners[0] as Record<string, unknown>) }
    : {}) as Record<string, unknown>

  if (edits.host !== undefined) first.host = edits.host
  if (edits.motd !== undefined) first.motd = edits.motd
  if (edits.max_players !== undefined && edits.max_players !== '') {
    const num = Number.parseInt(edits.max_players, 10)
    first.max_players = Number.isFinite(num) ? num : edits.max_players
  }

  listeners[0] = first
  data.listeners = listeners

  return yaml.dump(data, { lineWidth: 120, noRefs: true })
}
