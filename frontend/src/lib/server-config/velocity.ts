export const VELOCITY_IMPORTANT_KEYS = [
  'bind',
  'motd',
  'show-max-players',
  'online-mode',
  'player-info-forwarding-mode',
] as const

export type VelocityImportantKey = (typeof VELOCITY_IMPORTANT_KEYS)[number]

export type VelocityImportantValues = Record<VelocityImportantKey, string>

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function isTomlTopLevelKeyLine(line: string, key: string): boolean {
  const trimmed = line.trim()
  if (!trimmed || trimmed.startsWith('#') || trimmed.startsWith('[')) return false
  // key is escaped; callers pass closed-vocab VelocityImportantKey only.
  return new RegExp(`^${escapeRegExp(key)}\\s*=`).test(trimmed) // nosemgrep: javascript.lang.security.audit.detect-non-literal-regexp.detect-non-literal-regexp, javascript_dos_rule-non-literal-regexp, rules_lgpl_javascript_dos_rule-regex-dos
}

function formatTomlValue(key: VelocityImportantKey, value: string): string {
  const trimmed = value.trim()
  if (key === 'online-mode') {
    return trimmed === 'true' || trimmed === 'false' ? trimmed : 'true'
  }
  if (key === 'show-max-players') {
    const num = Number.parseInt(trimmed, 10)
    return Number.isFinite(num) ? String(num) : trimmed
  }
  const unquoted = trimmed.replace(/^"|"$/g, '')
  return `"${unquoted.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`
}

function emptyVelocityValues(): VelocityImportantValues {
  return {
    bind: '',
    motd: '',
    'show-max-players': '',
    'online-mode': '',
    'player-info-forwarding-mode': '',
  }
}

function parseVelocityLine(trimmed: string, values: VelocityImportantValues): void {
  for (const key of VELOCITY_IMPORTANT_KEYS) {
    // key is from VELOCITY_IMPORTANT_KEYS and escapeRegExp'd.
    const match = trimmed.match(new RegExp(`^${escapeRegExp(key)}\\s*=\\s*(.+)$`)) // nosemgrep: javascript.lang.security.audit.detect-non-literal-regexp.detect-non-literal-regexp, javascript_dos_rule-non-literal-regexp, rules_lgpl_javascript_dos_rule-regex-dos
    if (!match) continue
    let raw = match[1].trim()
    if (raw.startsWith('"') && raw.endsWith('"')) {
      raw = raw.slice(1, -1).replace(/\\"/g, '"').replace(/\\\\/g, '\\')
    }
    values[key] = raw
  }
}

export function parseVelocityImportant(content: string): VelocityImportantValues {
  const values = emptyVelocityValues()
  for (const line of content.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#') || trimmed.startsWith('[')) continue
    parseVelocityLine(trimmed, values)
  }
  return values
}

function upsertVelocityLine(
  line: string,
  remaining: Map<VelocityImportantKey, string>,
): string {
  for (const key of VELOCITY_IMPORTANT_KEYS) {
    if (!remaining.has(key)) continue
    if (!isTomlTopLevelKeyLine(line, key)) continue
    const value = remaining.get(key)!
    remaining.delete(key)
    const prefixMatch = line.match(/^(\s*)/)
    const prefix = prefixMatch?.[1] ?? ''
    return `${prefix}${key} = ${formatTomlValue(key, value)}`
  }
  return line
}

function appendRemainingVelocityKeys(
  updated: string[],
  remaining: Map<VelocityImportantKey, string>,
): void {
  if (remaining.size === 0) return
  let insertAt = updated.findIndex((line) => line.trim().startsWith('['))
  if (insertAt === -1) insertAt = updated.length
  const block = [...remaining.entries()].map(
    ([key, value]) => `${key} = ${formatTomlValue(key, value)}`,
  )
  updated.splice(insertAt, 0, ...block, '')
}

/**
 * Upsert top-level Velocity keys without rewriting the whole file.
 */
export function mergeVelocityImportant(
  originalContent: string,
  edits: Partial<VelocityImportantValues>,
): string {
  const remaining = new Map(
    Object.entries(edits).filter(
      (entry): entry is [VelocityImportantKey, string] =>
        entry[1] !== undefined && (VELOCITY_IMPORTANT_KEYS as readonly string[]).includes(entry[0]),
    ),
  )

  const lines = originalContent.split('\n')
  let inTable = false
  const updated = lines.map((line) => {
    const trimmed = line.trim()
    if (trimmed.startsWith('[')) {
      inTable = true
      return line
    }
    if (inTable) return line
    return upsertVelocityLine(line, remaining)
  })

  appendRemainingVelocityKeys(updated, remaining)
  return updated.join('\n')
}
