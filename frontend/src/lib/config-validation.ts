/**
 * Config file validation utilities
 * Provides syntax validation and semantic checks for common Minecraft config files
 */

import { getPrimaryConfigFile } from '@aelion/shared'
import * as yaml from 'js-yaml'

export interface ValidationError {
  line?: number
  column?: number
  message: string
}

export interface ValidationWarning {
  line?: number
  column?: number
  message: string
  suggestion?: string
}

export interface ValidationResult {
  valid: boolean
  errors: ValidationError[]
  warnings: ValidationWarning[]
}

interface YamlParseError {
  mark?: {
    line: number
    column: number
  }
  reason?: string
  message?: string
}

function getErrorMessage(error: unknown, fallback: string): string {
  return error instanceof Error ? error.message : fallback
}

function asYamlParseError(error: unknown): YamlParseError | null {
  if (!error || typeof error !== 'object') {
    return null
  }

  return error as YamlParseError
}

export function validateYaml(content: string): ValidationResult {
  const errors: ValidationError[] = []
  const warnings: ValidationWarning[] = []
  
  // First try to parse with js-yaml for proper syntax validation
  try {
    yaml.load(content)
  } catch (error: unknown) {
    const yamlError = asYamlParseError(error)

    if (yamlError?.mark) {
      errors.push({
        line: yamlError.mark.line + 1,
        column: yamlError.mark.column + 1,
        message: yamlError.reason || 'Invalid YAML syntax',
      })
    } else {
      errors.push({
        line: 1,
        message: getErrorMessage(error, 'Invalid YAML syntax'),
      })
    }
    return { valid: false, errors, warnings }
  }
  
  const lines = content.split('\n')
  
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const lineNum = i + 1
    const trimmed = line.trim()
    
    // Skip empty lines and comments
    if (!trimmed || trimmed.startsWith('#')) continue
    
    // Check for tabs (YAML prefers spaces)
    if (line.includes('\t')) {
      warnings.push({
        line: lineNum,
        message: 'Tab character found - YAML prefers spaces for indentation',
        suggestion: 'Replace tabs with spaces'
      })
    }
    
    // Check for trailing whitespace
    if (line !== line.trimEnd()) {
      warnings.push({
        line: lineNum,
        message: 'Trailing whitespace',
        suggestion: 'Remove trailing spaces'
      })
    }
  }
  
  return { valid: errors.length === 0, errors, warnings }
}

export function validateJson(content: string): ValidationResult {
  const errors: ValidationError[] = []
  const warnings: ValidationWarning[] = []
  
  try {
    JSON.parse(content)
  } catch (error: unknown) {
    const message = getErrorMessage(error, 'Invalid JSON syntax')
    const match = message.match(/at position (\d+)/)
    let line = 1
    let column = 1
    
    if (match) {
      const pos = Number.parseInt(match[1])
      const beforeError = content.substring(0, pos)
      line = (beforeError.match(/\n/g) || []).length + 1
      column = pos - beforeError.lastIndexOf('\n')
    }
    
    errors.push({
      line,
      column,
      message,
    })
  }
  
  // Check for common JSON issues
  const lines = content.split('\n')
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const trimmed = line.trim()
    
    // Trailing commas (common error)
    if (trimmed.endsWith(',]') || trimmed.endsWith(',}')) {
      warnings.push({
        line: i + 1,
        message: 'Trailing comma detected',
        suggestion: 'Remove the trailing comma'
      })
    }
    
    // Single quotes instead of double
    if (trimmed.includes("'") && !trimmed.includes('"')) {
      warnings.push({
        line: i + 1,
        message: 'Single quotes used - JSON requires double quotes',
        suggestion: 'Replace single quotes with double quotes'
      })
    }
  }
  
  return { valid: errors.length === 0, errors, warnings }
}

export function validateProperties(content: string): ValidationResult {
  const errors: ValidationError[] = []
  const warnings: ValidationWarning[] = []
  
  const lines = content.split('\n')
  const keys = new Set<string>()
  
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const trimmed = line.trim()
    const lineNum = i + 1
    
    // Skip empty lines and comments
    if (!trimmed || trimmed.startsWith('#') || trimmed.startsWith('!')) continue
    
    // Check for key=value format
    const equalsIndex = trimmed.indexOf('=')
    if (equalsIndex === -1) {
      // Also check for colon separator (less common but valid)
      const colonIndex = trimmed.indexOf(':')
      if (colonIndex === -1) {
        errors.push({
          line: lineNum,
          message: 'Invalid format - missing "=" separator',
        })
        continue
      }
    }
    
    const key = trimmed.substring(0, Math.max(equalsIndex, trimmed.indexOf(':'))).trim()
    
    if (!key) {
      errors.push({
        line: lineNum,
        message: 'Empty key name',
      })
      continue
    }
    
    // Check for duplicate keys
    if (keys.has(key)) {
      warnings.push({
        line: lineNum,
        message: `Duplicate key: "${key}"`,
        suggestion: 'Remove or rename one of the duplicate keys'
      })
    }
    keys.add(key)
    
    // Check for spaces in key (valid but unusual)
    if (key.includes(' ')) {
      warnings.push({
        line: lineNum,
        message: 'Key contains spaces',
        suggestion: 'Consider using hyphens or underscores instead'
      })
    }
  }
  
  return { valid: errors.length === 0, errors, warnings }
}

// ==================== SERVER.PROPERTIES VALIDATION ====================

interface ServerProperty {
  key: string
  type: 'boolean' | 'integer' | 'string' | 'enum'
  enumValues?: string[]
  min?: number
  max?: number
  description: string
  default?: string | number | boolean
}

const SERVER_PROPERTIES_SCHEMA: ServerProperty[] = [
  { key: 'enable-jmx-monitoring', type: 'boolean', description: 'Enable JMX monitoring', default: false },
  { key: 'rcon.port', type: 'integer', min: 1, max: 65535, description: 'RCON port', default: 25575 },
  { key: 'level-seed', type: 'string', description: 'World generation seed' },
  { key: 'gamemode', type: 'enum', enumValues: ['survival', 'creative', 'adventure', 'spectator', '0', '1', '2', '3'], description: 'Default game mode', default: 'survival' },
  { key: 'enable-command-block', type: 'boolean', description: 'Enable command blocks', default: false },
  { key: 'enable-query', type: 'boolean', description: 'Enable GameSpy4 protocol server listener', default: false },
  { key: 'generator-settings', type: 'string', description: 'World generator settings JSON' },
  { key: 'enforce-secure-profile', type: 'boolean', description: 'Require secure profile', default: true },
  { key: 'level-name', type: 'string', description: 'World folder name', default: 'world' },
  { key: 'motd', type: 'string', description: 'Server message of the day', default: 'A Minecraft Server' },
  { key: 'query.port', type: 'integer', min: 1, max: 65535, description: 'Query port', default: 25565 },
  { key: 'pvp', type: 'boolean', description: 'Enable PvP', default: true },
  { key: 'generate-structures', type: 'boolean', description: 'Generate structures', default: true },
  { key: 'max-chained-neighbor-updates', type: 'integer', min: -1, description: 'Max chained neighbor updates', default: 1000000 },
  { key: 'difficulty', type: 'enum', enumValues: ['peaceful', 'easy', 'normal', 'hard', '0', '1', '2', '3'], description: 'Difficulty level', default: 'easy' },
  { key: 'network-compression-threshold', type: 'integer', min: -1, description: 'Network compression threshold', default: 256 },
  { key: 'max-tick-time', type: 'integer', min: -1, description: 'Max tick time (ms)', default: 60000 },
  { key: 'require-resource-pack', type: 'boolean', description: 'Require resource pack', default: false },
  { key: 'use-native-transport', type: 'boolean', description: 'Use native transport (Linux)', default: true },
  { key: 'max-players', type: 'integer', min: 0, max: 2147483647, description: 'Maximum players', default: 20 },
  { key: 'online-mode', type: 'boolean', description: 'Authenticate with Minecraft accounts', default: true },
  { key: 'enable-status', type: 'boolean', description: 'Enable server status query', default: true },
  { key: 'allow-flight', type: 'boolean', description: 'Allow flight', default: false },
  { key: 'broadcast-rcon-to-ops', type: 'boolean', description: 'Broadcast RCON to ops', default: true },
  { key: 'view-distance', type: 'integer', min: 3, max: 32, description: 'View distance (chunks)', default: 10 },
  { key: 'server-ip', type: 'string', description: 'Server IP binding' },
  { key: 'resource-pack-prompt', type: 'string', description: 'Resource pack prompt message' },
  { key: 'allow-nether', type: 'boolean', description: 'Allow nether', default: true },
  { key: 'server-port', type: 'integer', min: 1, max: 65535, description: 'Server port', default: 25565 },
  { key: 'enable-rcon', type: 'boolean', description: 'Enable RCON', default: false },
  { key: 'sync-chunk-writes', type: 'boolean', description: 'Sync chunk writes', default: true },
  { key: 'op-permission-level', type: 'integer', min: 1, max: 4, description: 'OP permission level', default: 4 },
  { key: 'prevent-proxy-connections', type: 'boolean', description: 'Prevent proxy connections', default: false },
  { key: 'hide-online-players', type: 'boolean', description: 'Hide online players', default: false },
  { key: 'resource-pack', type: 'string', description: 'Resource pack URL' },
  { key: 'entity-broadcast-range-percentage', type: 'integer', min: 10, max: 1000, description: 'Entity broadcast range %', default: 100 },
  { key: 'simulation-distance', type: 'integer', min: 3, max: 32, description: 'Simulation distance (chunks)', default: 10 },
  { key: 'rcon.password', type: 'string', description: 'RCON password' },
  { key: 'player-idle-timeout', type: 'integer', min: 0, description: 'Player idle timeout (minutes)', default: 0 },
  { key: 'force-gamemode', type: 'boolean', description: 'Force default gamemode', default: false },
  { key: 'rate-limit', type: 'integer', min: 0, description: 'Packet rate limit', default: 0 },
  { key: 'hardcore', type: 'boolean', description: 'Hardcore mode', default: false },
  { key: 'white-list', type: 'boolean', description: 'Enable whitelist', default: false },
  { key: 'broadcast-console-to-ops', type: 'boolean', description: 'Broadcast console to ops', default: true },
  { key: 'spawn-npcs', type: 'boolean', description: 'Spawn NPCs (villagers)', default: true },
  { key: 'spawn-animals', type: 'boolean', description: 'Spawn animals', default: true },
  { key: 'log-ips', type: 'boolean', description: 'Log player IPs', default: true },
  { key: 'function-permission-level', type: 'integer', min: 1, max: 4, description: 'Function permission level', default: 2 },
  { key: 'level-type', type: 'string', description: 'World type', default: 'minecraft:normal' },
  { key: 'text-filtering-config', type: 'string', description: 'Text filtering config' },
  { key: 'spawn-monsters', type: 'boolean', description: 'Spawn monsters', default: true },
  { key: 'enforce-whitelist', type: 'boolean', description: 'Enforce whitelist', default: false },
  { key: 'spawn-protection', type: 'integer', min: 0, description: 'Spawn protection radius', default: 16 },
  { key: 'resource-pack-sha1', type: 'string', description: 'Resource pack SHA-1 hash' },
  { key: 'max-world-size', type: 'integer', min: 1, max: 29999984, description: 'Max world size', default: 29999984 },
]

const SERVER_PROPERTIES_MAP = new Map(SERVER_PROPERTIES_SCHEMA.map(p => [p.key, p]))

export function validateServerProperties(content: string): ValidationResult {
  const baseResult = validateProperties(content)
  const errors = [...baseResult.errors]
  const warnings = [...baseResult.warnings]
  
  const lines = content.split('\n')
  const foundKeys = new Set<string>()
  
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const trimmed = line.trim()
    const lineNum = i + 1
    
    if (!trimmed || trimmed.startsWith('#')) continue
    
    const equalsIndex = trimmed.indexOf('=')
    if (equalsIndex === -1) continue
    
    const key = trimmed.substring(0, equalsIndex).trim()
    const value = trimmed.substring(equalsIndex + 1).trim()
    foundKeys.add(key)
    
    const schema = SERVER_PROPERTIES_MAP.get(key)
    if (!schema) {
      // Unknown property - might be from a mod or outdated
      warnings.push({
        line: lineNum,
        message: `Unknown property: "${key}"`,
        suggestion: 'This may be a mod-specific property or deprecated'
      })
      continue
    }
    
    // Type validation
    switch (schema.type) {
      case 'boolean':
        if (value !== 'true' && value !== 'false') {
          errors.push({
            line: lineNum,
            message: `"${key}" must be true or false, got "${value}"`,
          })
        }
        break
        
      case 'integer':
        const num = Number.parseInt(value, 10)
        if (Number.isNaN(num)) {
          errors.push({
            line: lineNum,
            message: `"${key}" must be a number, got "${value}"`,
          })
        } else {
          if (schema.min !== undefined && num < schema.min) {
            errors.push({
              line: lineNum,
              message: `"${key}" must be at least ${schema.min}, got ${num}`,
            })
          }
          if (schema.max !== undefined && num > schema.max) {
            errors.push({
              line: lineNum,
              message: `"${key}" must be at most ${schema.max}, got ${num}`,
            })
          }
        }
        break
        
      case 'enum':
        if (schema.enumValues && !schema.enumValues.includes(value.toLowerCase())) {
          errors.push({
            line: lineNum,
            message: `"${key}" must be one of: ${schema.enumValues.join(', ')}`,
          })
        }
        break
    }
  }
  
  // Security warnings
  if (foundKeys.has('enable-rcon')) {
    const rconEnabled = lines.find(l => l.startsWith('enable-rcon='))?.split('=')[1]?.trim() === 'true'
    const rconPassword = lines.find(l => l.startsWith('rcon.password='))?.split('=')[1]?.trim()
    
    if (rconEnabled && (!rconPassword || rconPassword.length < 8)) {
      warnings.push({
        message: 'RCON is enabled with a weak or empty password',
        suggestion: 'Set a strong RCON password (8+ characters)'
      })
    }
  }
  
  if (foundKeys.has('online-mode')) {
    const onlineMode = lines.find(l => l.startsWith('online-mode='))?.split('=')[1]?.trim()
    if (onlineMode === 'false') {
      warnings.push({
        message: 'online-mode is disabled - server allows cracked clients',
        suggestion: 'Enable online-mode for better security'
      })
    }
  }
  
  return { valid: errors.length === 0, errors, warnings }
}

// ==================== SPIGOT.YML VALIDATION ====================

export function validateSpigotYml(content: string): ValidationResult {
  const baseResult = validateYaml(content)
  const warnings = [...baseResult.warnings]
  
  // Check for common performance issues
  if (content.includes('mob-spawn-range:')) {
    const match = content.match(/mob-spawn-range:\s*(\d+)/)
    if (match) {
      const range = Number.parseInt(match[1])
      if (range > 8) {
        warnings.push({
          message: `mob-spawn-range is ${range} - high values may impact performance`,
          suggestion: 'Consider reducing to 6-8 for better performance'
        })
      }
    }
  }
  
  if (content.includes('entity-activation-range:')) {
    // Check if values are very high
    const monstersMatch = content.match(/monsters:\s*(\d+)/)
    if (monstersMatch && Number.parseInt(monstersMatch[1]) > 32) {
      warnings.push({
        message: 'Monster activation range is high - may impact performance',
        suggestion: 'Consider reducing monster activation range'
      })
    }
  }
  
  return { valid: baseResult.valid, errors: baseResult.errors, warnings }
}

// ==================== PAPER.YML / PAPER-GLOBAL.YML VALIDATION ====================

export function validatePaperYml(content: string): ValidationResult {
  const baseResult = validateYaml(content)
  const warnings = [...baseResult.warnings]
  
  // Check for async chunks
  if (content.includes('use-faster-eigencraft-redstone:') && content.includes('false')) {
    warnings.push({
      message: 'Faster redstone is disabled',
      suggestion: 'Enable use-faster-eigencraft-redstone for better performance'
    })
  }
  
  return { valid: baseResult.valid, errors: baseResult.errors, warnings }
}

// ==================== BUKKIT.YML VALIDATION ====================

export function validateBukkitYml(content: string): ValidationResult {
  const baseResult = validateYaml(content)
  const warnings = [...baseResult.warnings]
  
  // Check spawn limits
  if (content.includes('spawn-limits:')) {
    const monstersMatch = content.match(/monsters:\s*(\d+)/)
    if (monstersMatch && Number.parseInt(monstersMatch[1]) > 100) {
      warnings.push({
        message: 'Monster spawn limit is very high',
        suggestion: 'Consider reducing monster spawn limit for better performance'
      })
    }
  }
  
  // Check ticks-per settings
  if (content.includes('ticks-per:')) {
    const monsterSpawnsMatch = content.match(/monster-spawns:\s*(\d+)/)
    if (monsterSpawnsMatch && Number.parseInt(monsterSpawnsMatch[1]) < 2) {
      warnings.push({
        message: 'Monster spawns tick rate is very low - may impact performance',
        suggestion: 'Consider increasing monster-spawns ticks-per value'
      })
    }
  }
  
  return { valid: baseResult.valid, errors: baseResult.errors, warnings }
}

export function validateVelocityToml(content: string): ValidationResult {
  const errors: ValidationError[] = []
  const warnings: ValidationWarning[] = []
  
  // Basic TOML validation
  const lines = content.split('\n')
  let inMultilineString = false
  
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    const trimmed = line.trim()
    const lineNum = i + 1
    
    if (!trimmed || trimmed.startsWith('#')) continue
    
    // Track multiline strings
    const tripleQuoteCount = (trimmed.match(/"""/g) || []).length
    if (tripleQuoteCount % 2 === 1) {
      inMultilineString = !inMultilineString
    }
    if (inMultilineString) continue
    
    // Check for common TOML issues
    if (trimmed.includes('=') && !trimmed.startsWith('[')) {
      const parts = trimmed.split('=')
      const key = parts[0].trim()
      const value = parts.slice(1).join('=').trim()
      
      // Check for unquoted strings that should be quoted
      if (value && !value.startsWith('"') && !value.startsWith("'") && 
          !value.startsWith('[') && !value.startsWith('{') &&
          value !== 'true' && value !== 'false' && 
          Number.isNaN(Number(value))) {
        warnings.push({
          line: lineNum,
          message: `String value should be quoted: ${key}`,
          suggestion: `Use: ${key} = "${value}"`
        })
      }
    }
  }
  
  // Velocity-specific checks
  if (content.includes('player-info-forwarding-mode')) {
    const modeMatch = content.match(/player-info-forwarding-mode\s*=\s*"?(\w+)"?/)
    if (modeMatch) {
      const mode = modeMatch[1].toLowerCase()
      if (mode === 'none' || mode === 'legacy') {
        warnings.push({
          message: `player-info-forwarding-mode is "${mode}" - may have security implications`,
          suggestion: 'Consider using "modern" forwarding mode'
        })
      }
    }
  }
  
  if (content.includes('online-mode')) {
    const onlineMatch = content.match(/online-mode\s*=\s*(true|false)/)
    if (onlineMatch && onlineMatch[1] === 'false') {
      warnings.push({
        message: 'online-mode is disabled',
        suggestion: 'Enable online-mode for Mojang authentication'
      })
    }
  }
  
  return { valid: errors.length === 0, errors, warnings }
}

// ==================== BUNGEECORD CONFIG.YML VALIDATION ====================

export function validateBungeeConfig(content: string): ValidationResult {
  const baseResult = validateYaml(content)
  const warnings = [...baseResult.warnings]
  
  // Check for ip_forward
  if (content.includes('ip_forward:')) {
    const match = content.match(/ip_forward:\s*(true|false)/)
    if (match && match[1] === 'false') {
      warnings.push({
        message: 'ip_forward is disabled - player IPs won\'t be forwarded to backend servers',
        suggestion: 'Enable ip_forward and configure backend servers for BungeeCord'
      })
    }
  }
  
  // Check for online_mode
  if (content.includes('online_mode:')) {
    const match = content.match(/online_mode:\s*(true|false)/)
    if (match && match[1] === 'false') {
      warnings.push({
        message: 'online_mode is disabled - allows cracked clients',
        suggestion: 'Enable online_mode for Mojang authentication'
      })
    }
  }
  
  return { valid: baseResult.valid, errors: baseResult.errors, warnings }
}

export function validateEula(content: string): ValidationResult {
  const errors: ValidationError[] = []
  const warnings: ValidationWarning[] = []
  
  const lines = content.split('\n')
  let hasEulaLine = false
  
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].trim()
    const lineNum = i + 1
    
    if (line.startsWith('eula=')) {
      hasEulaLine = true
      const value = line.split('=')[1]?.toLowerCase()
      
      if (value !== 'true' && value !== 'false') {
        errors.push({
          line: lineNum,
          message: `Invalid EULA value: "${value}" - must be "true" or "false"`,
        })
      } else if (value === 'false') {
        warnings.push({
          line: lineNum,
          message: 'EULA is not accepted - server will not start',
          suggestion: 'Set eula=true to accept the Minecraft EULA'
        })
      }
    }
  }
  
  if (!hasEulaLine) {
    errors.push({
      message: 'Missing eula= line - server will not start',
    })
  }
  
  return { valid: errors.length === 0, errors, warnings }
}

export function validatePlayerListJson(content: string, type: 'whitelist' | 'ops' | 'banned-players'): ValidationResult {
  const baseResult = validateJson(content)
  if (!baseResult.valid) return baseResult
  
  const errors: ValidationError[] = []
  const warnings: ValidationWarning[] = [...baseResult.warnings]
  
  try {
    const data = JSON.parse(content)
    
    if (!Array.isArray(data)) {
      errors.push({
        message: `${type}.json must be an array`,
      })
      return { valid: false, errors, warnings }
    }
    
    for (let i = 0; i < data.length; i++) {
      const entry = data[i]
      const entryNum = i + 1
      
      if (typeof entry !== 'object' || entry === null) {
        errors.push({
          message: `Entry ${entryNum} must be an object`,
        })
        continue
      }
      
      // Check required fields
      if (!entry.uuid && !entry.name) {
        errors.push({
          message: `Entry ${entryNum} must have a "uuid" or "name" field`,
        })
      }
      
      // UUID format validation
      if (entry.uuid) {
        const uuidRegex = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
        if (!uuidRegex.test(entry.uuid)) {
          warnings.push({
            message: `Entry ${entryNum} has invalid UUID format`,
            suggestion: 'UUID should be in format: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'
          })
        }
      }
      
      // Ops-specific validation
      if (type === 'ops') {
        if (entry.level !== undefined) {
          if (typeof entry.level !== 'number' || entry.level < 1 || entry.level > 4) {
            warnings.push({
              message: `Entry ${entryNum} has invalid op level: ${entry.level}`,
              suggestion: 'Op level must be 1-4 (1=lowest, 4=highest)'
            })
          }
        }
        if (entry.bypassesPlayerLimit !== undefined && typeof entry.bypassesPlayerLimit !== 'boolean') {
          errors.push({
            message: `Entry ${entryNum}: bypassesPlayerLimit must be a boolean`,
          })
        }
      }
    }
    
    // Check for duplicates
    const uuids = data.filter(e => e.uuid).map(e => e.uuid.toLowerCase())
    const duplicateUuids = uuids.filter((uuid, i) => uuids.indexOf(uuid) !== i)
    if (duplicateUuids.length > 0) {
      warnings.push({
        message: `Duplicate UUIDs found: ${duplicateUuids.join(', ')}`,
        suggestion: 'Remove duplicate entries'
      })
    }
    
  } catch {
    // Already handled by base validation
  }
  
  return { valid: errors.length === 0, errors, warnings }
}

// ==================== PERMISSIONS.YML VALIDATION ====================

export function validatePermissionsYml(content: string): ValidationResult {
  const baseResult = validateYaml(content)
  if (!baseResult.valid) return baseResult
  
  const warnings: ValidationWarning[] = [...baseResult.warnings]
  
  try {
    const data = yaml.load(content) as Record<string, unknown> | null
    
    if (data && typeof data === 'object') {
      for (const groupName of Object.keys(data)) {
        const group = data[groupName]
        
        if (group && typeof group === 'object' && !Array.isArray(group)) {
          const groupConfig = group as Record<string, unknown>

          // Check for common structure
          if (groupConfig.permissions && !Array.isArray(groupConfig.permissions)) {
            warnings.push({
              message: `Group "${groupName}": permissions should be a list`,
              suggestion: 'Use YAML list format: "- permission.node"'
            })
          }
          
          if (groupConfig.inheritance && !Array.isArray(groupConfig.inheritance)) {
            warnings.push({
              message: `Group "${groupName}": inheritance should be a list`,
            })
          }
        }
      }
    }
  } catch {
    // Already handled by base validation
  }
  
  return { valid: true, errors: [], warnings }
}

export function validateConfigFile(filename: string, content: string): ValidationResult {
  const lowerFilename = filename.toLowerCase()
  
  // Specific file validators
  if (lowerFilename === 'server.properties') {
    return validateServerProperties(content)
  }
  if (lowerFilename === 'spigot.yml') {
    return validateSpigotYml(content)
  }
  if (lowerFilename === 'bukkit.yml') {
    return validateBukkitYml(content)
  }
  if (lowerFilename === 'paper.yml' || lowerFilename === 'paper-global.yml' || lowerFilename === 'paper-world-defaults.yml') {
    return validatePaperYml(content)
  }
  if (lowerFilename === getPrimaryConfigFile('velocity')) {
    return validateVelocityToml(content)
  }
  if (lowerFilename === getPrimaryConfigFile('bungeecord') && content.includes('ip_forward')) {
    return validateBungeeConfig(content)
  }
  if (lowerFilename === 'eula.txt') {
    return validateEula(content)
  }
  if (lowerFilename === 'whitelist.json') {
    return validatePlayerListJson(content, 'whitelist')
  }
  if (lowerFilename === 'ops.json') {
    return validatePlayerListJson(content, 'ops')
  }
  if (lowerFilename === 'banned-players.json') {
    return validatePlayerListJson(content, 'banned-players')
  }
  if (lowerFilename === 'permissions.yml') {
    return validatePermissionsYml(content)
  }
  
  // Generic validators by extension
  const ext = filename.substring(filename.lastIndexOf('.')).toLowerCase()
  
  switch (ext) {
    case '.yml':
    case '.yaml':
      return validateYaml(content)
    case '.json':
      return validateJson(content)
    case '.properties':
      return validateProperties(content)
    case '.toml':
      return validateVelocityToml(content) // Reuse TOML validator
    default:
      return { valid: true, errors: [], warnings: [] }
  }
}

export const DEFAULT_FILE_TEMPLATES: Record<string, string> = {
  'server.properties': `#Minecraft server properties
#Generated by Aelion Cloud
motd=A Minecraft Server
server-port=25565
max-players=20
online-mode=true
gamemode=survival
difficulty=easy
pvp=true
spawn-protection=16
view-distance=10
simulation-distance=10
`,
  'bukkit.yml': `# Bukkit configuration file
settings:
  allow-end: true
  warn-on-overload: true
  permissions-file: permissions.yml
  update-folder: update
  plugin-profiling: false
  connection-throttle: 4000
  query-plugins: true
  deprecated-verbose: default
  shutdown-message: Server closed
spawn-limits:
  monsters: 70
  animals: 10
  water-animals: 5
  water-ambient: 20
  water-underground-creature: 5
  axolotls: 5
  ambient: 15
chunk-gc:
  period-in-ticks: 600
ticks-per:
  animal-spawns: 400
  monster-spawns: 1
  water-spawns: 1
  water-ambient-spawns: 1
  water-underground-creature-spawns: 1
  axolotl-spawns: 1
  ambient-spawns: 1
  autosave: 6000
`,
  'spigot.yml': `# Spigot configuration file
settings:
  debug: false
  save-user-cache-on-stop-only: false
  bungeecord: false
  player-shuffle: 0
  user-cache-size: 1000
  moved-wrongly-threshold: 0.0625
  moved-too-quickly-multiplier: 10.0
  timeout-time: 60
  restart-on-crash: true
  restart-script: ./start.sh
  netty-threads: 4
  attribute:
    maxHealth:
      max: 2048.0
    movementSpeed:
      max: 2048.0
    attackDamage:
      max: 2048.0
world-settings:
  default:
    mob-spawn-range: 8
    entity-activation-range:
      animals: 32
      monsters: 32
      raiders: 48
      misc: 16
      water: 16
      villagers: 32
      flying-monsters: 32
    entity-tracking-range:
      players: 48
      animals: 48
      monsters: 48
      misc: 32
      other: 64
`,
  'config.yml': `# Configuration file
# Edit values below

settings:
  enabled: true
  debug: false
`,
  'permissions.yml': `# Permissions configuration
groups:
  default:
    default: true
    permissions: []
  admin:
    default: false
    permissions:
      - '*'
`,
  'eula.txt': `#By changing the setting below to TRUE you are indicating your agreement to our EULA (https://aka.ms/MinecraftEULA).
#Generated by Aelion Cloud
eula=false
`,
  'whitelist.json': `[]
`,
  'ops.json': `[]
`,
  'banned-players.json': `[]
`,
}

export function getDefaultTemplate(filename: string): string {
  const lowerFilename = filename.toLowerCase()
  
  if (DEFAULT_FILE_TEMPLATES[lowerFilename]) {
    return DEFAULT_FILE_TEMPLATES[lowerFilename]
  }
  
  // Default templates by extension
  const ext = filename.substring(filename.lastIndexOf('.')).toLowerCase()
  
  switch (ext) {
    case '.yml':
    case '.yaml':
      return `# ${filename}\n# Configuration\n\nsettings:\n  enabled: true\n`
    case '.json':
      return '{\n  \n}\n'
    case '.properties':
      return `# ${filename}\n# key=value format\n\n`
    case '.toml':
      return `# ${filename}\n# TOML configuration\n\n[settings]\nenabled = true\n`
    case '.txt':
    case '.md':
      return ''
    case '.sh':
      return '#!/bin/bash\n\n'
    case '.bat':
    case '.cmd':
      return '@echo off\n\n'
    default:
      return ''
  }
}
