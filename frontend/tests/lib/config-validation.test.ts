import { describe, it, expect } from 'vitest'
import {
  DEFAULT_FILE_TEMPLATES,
  getDefaultTemplate,
  validateBukkitYml,
  validateBungeeConfig,
  validateConfigFile,
  validateEula,
  validateJson,
  validatePaperYml,
  validatePermissionsYml,
  validatePlayerListJson,
  validateProperties,
  validateServerProperties,
  validateSpigotYml,
  validateVelocityToml,
  validateYaml,
} from '@/lib/config-validation'

describe('config-validation', () => {
  describe('validateYaml', () => {
    it('validates clean YAML and warns on tabs and trailing whitespace', () => {
      const clean = '# comment\n\nsettings:\n  enabled: true\n'
      expect(validateYaml(clean)).toEqual({ valid: true, errors: [], warnings: [] })

      const messy = 'settings:\n  name: "a\tb"   \n'
      const result = validateYaml(messy)
      expect(result.valid).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('Tab character'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('Trailing whitespace'))).toBe(true)
    })

    it('reports syntax errors with line and column for invalid YAML', () => {
      const invalid = 'settings:\n  broken: [unclosed\n'
      const result = validateYaml(invalid)
      expect(result.valid).toBe(false)
      expect(result.errors).toHaveLength(1)
      expect(result.errors[0]?.line).toBeGreaterThanOrEqual(1)
    })
  })

  describe('validateJson', () => {
    it('accepts valid JSON and detects syntax errors, trailing commas, and single quotes', () => {
      expect(validateJson('{"ok": true}')).toEqual({ valid: true, errors: [], warnings: [] })

      const broken = "{\n  'name': 'lobby',\n  items: [1,]\n}"
      const result = validateJson(broken)
      expect(result.valid).toBe(false)
      expect(result.errors.length).toBeGreaterThan(0)
      expect(result.warnings.some((w) => w.message.includes('Trailing comma'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('Single quotes'))).toBe(true)
    })
  })

  describe('validateProperties', () => {
    it('validates key=value and key:value formats, reporting errors and warnings', () => {
      const content = [
        '# comment',
        '! bang comment',
        '',
        'valid.key=123',
        'colon:value',
        'missingSeparator',
        '=emptyKey',
        'valid.key=duplicate',
        'key with space=ok',
      ].join('\n')

      const result = validateProperties(content)
      expect(result.valid).toBe(false)
      expect(result.errors.some((e) => e.message.includes('missing "="'))).toBe(true)
      expect(result.errors.some((e) => e.message.includes('Empty key'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('Duplicate key'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('contains spaces'))).toBe(true)
    })
  })

  describe('validateServerProperties', () => {
    it('validates types, numeric bounds, enums, unknown properties, and security warnings', () => {
      const content = [
        '# header',
        'pvp=yes',
        'server-port=notanumber',
        'view-distance=1',
        'simulation-distance=64',
        'gamemode=invalid_mode',
        'custom-mod-key=42',
        'enable-rcon=true',
        'rcon.password=short',
        'online-mode=false',
        'motd=Hello',
      ].join('\n')

      const result = validateServerProperties(content)
      expect(result.valid).toBe(false)
      expect(result.errors.some((e) => e.message.includes('"pvp" must be true or false'))).toBe(true)
      expect(result.errors.some((e) => e.message.includes('"server-port" must be a number'))).toBe(true)
      expect(result.errors.some((e) => e.message.includes('"view-distance" must be at least 3'))).toBe(true)
      expect(result.errors.some((e) => e.message.includes('"simulation-distance" must be at most 32'))).toBe(true)
      expect(result.errors.some((e) => e.message.includes('"gamemode" must be one of'))).toBe(true)

      expect(result.warnings.some((w) => w.message.includes('Unknown property: "custom-mod-key"'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('RCON is enabled'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('online-mode is disabled'))).toBe(true)
    })

    it('passes cleanly on the default server.properties template', () => {
      const result = validateServerProperties(DEFAULT_FILE_TEMPLATES['server.properties'])
      expect(result.valid).toBe(true)
      expect(result.errors).toEqual([])
      expect(result.warnings).toEqual([])
    })
  })

  describe('validateSpigotYml, validatePaperYml, validateBukkitYml', () => {
    it('warns on high spigot spawn/activation ranges', () => {
      const content = [
        'world-settings:',
        '  default:',
        '    mob-spawn-range: 12',
        '    entity-activation-range:',
        '      monsters: 64',
      ].join('\n')

      const result = validateSpigotYml(content)
      expect(result.valid).toBe(true)
      expect(result.warnings).toHaveLength(2)
    })

    it('warns when faster eigencraft redstone is disabled in paper config', () => {
      const content = 'misc:\n  use-faster-eigencraft-redstone: false\n'
      const result = validatePaperYml(content)
      expect(result.valid).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('Faster redstone'))).toBe(true)
    })

    it('warns on high bukkit monster spawn limit and low monster-spawns tick rate', () => {
      const content = [
        'spawn-limits:',
        '  monsters: 150',
        'ticks-per:',
        '  monster-spawns: 1',
      ].join('\n')

      const result = validateBukkitYml(content)
      expect(result.valid).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('Monster spawn limit'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('tick rate'))).toBe(true)
    })
  })

  describe('validateVelocityToml and validateBungeeConfig', () => {
    it('handles multiline strings, unquoted strings, insecure forwarding, and offline mode', () => {
      const toml = [
        '# Velocity config',
        'motd = """',
        'unquoted = inside multiline',
        '"""',
        'bind = localhost:25577',
        'player-info-forwarding-mode = "legacy"',
        'online-mode = false',
        'show-max-players = 100',
        '[servers]',
        'lobby = "localhost:25565"',
      ].join('\n')

      const result = validateVelocityToml(toml)
      expect(result.valid).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('String value should be quoted: bind'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('player-info-forwarding-mode'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('online-mode is disabled'))).toBe(true)
    })

    it('warns on disabled ip_forward and online_mode in BungeeCord config.yml', () => {
      const bungee = 'ip_forward: false\nonline_mode: false\n'
      const result = validateBungeeConfig(bungee)
      expect(result.valid).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('ip_forward'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('online_mode'))).toBe(true)
    })
  })

  describe('validateEula', () => {
    it('validates accepted, declined, invalid, and missing EULA entries', () => {
      expect(validateEula('eula=true')).toEqual({ valid: true, errors: [], warnings: [] })

      const declined = validateEula('eula=false')
      expect(declined.valid).toBe(true)
      expect(declined.warnings).toHaveLength(1)

      const invalid = validateEula('eula=maybe')
      expect(invalid.valid).toBe(false)
      expect(invalid.errors[0]?.message).toContain('Invalid EULA value')

      const missing = validateEula('# no eula line here')
      expect(missing.valid).toBe(false)
      expect(missing.errors[0]?.message).toContain('Missing eula= line')
    })
  })

  describe('validatePlayerListJson', () => {
    it('returns JSON syntax error directly and rejects non-array root', () => {
      expect(validatePlayerListJson('{bad', 'whitelist').valid).toBe(false)

      const nonArray = validatePlayerListJson('{}', 'whitelist')
      expect(nonArray.valid).toBe(false)
      expect(nonArray.errors[0]?.message).toContain('must be an array')
    })

    it('validates entries, UUID format, ops fields, and duplicate UUIDs', () => {
      const nonObjectResult = validatePlayerListJson(JSON.stringify([null]), 'whitelist')
      expect(nonObjectResult.valid).toBe(false)
      expect(nonObjectResult.errors.some((e) => e.message.includes('Entry 1 must be an object'))).toBe(true)

      const validUuid = '123e4567-e89b-12d3-a456-426614174000'
      const content = JSON.stringify([
        {},
        { uuid: 'not-a-uuid', name: 'Alex', level: 9, bypassesPlayerLimit: 'yes' },
        { uuid: validUuid, name: 'Steve', level: 4, bypassesPlayerLimit: true },
        { uuid: validUuid.toUpperCase(), name: 'SteveDup', level: 2, bypassesPlayerLimit: false },
      ])

      const result = validatePlayerListJson(content, 'ops')
      expect(result.valid).toBe(false)
      expect(result.errors.some((e) => e.message.includes('Entry 1 must have a "uuid" or "name"'))).toBe(true)
      expect(result.errors.some((e) => e.message.includes('bypassesPlayerLimit must be a boolean'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('invalid UUID format'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('invalid op level'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('Duplicate UUIDs'))).toBe(true)
    })
  })

  describe('validatePermissionsYml', () => {
    it('warns when permissions or inheritance are not YAML lists and propagates YAML errors', () => {
      expect(validatePermissionsYml('broken: [').valid).toBe(false)

      const content = [
        'admin:',
        '  permissions: "*"',
        '  inheritance: default',
      ].join('\n')
      const result = validatePermissionsYml(content)
      expect(result.valid).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('permissions should be a list'))).toBe(true)
      expect(result.warnings.some((w) => w.message.includes('inheritance should be a list'))).toBe(true)
    })
  })

  describe('validateConfigFile dispatcher and getDefaultTemplate', () => {
    it('routes known filenames and extensions to the right validators', () => {
      expect(validateConfigFile('server.properties', 'pvp=true').valid).toBe(true)
      expect(validateConfigFile('spigot.yml', 'settings:\n  debug: false\n').valid).toBe(true)
      expect(validateConfigFile('bukkit.yml', 'settings:\n  allow-end: true\n').valid).toBe(true)
      expect(validateConfigFile('paper-global.yml', 'misc:\n  use-faster-eigencraft-redstone: false\n').warnings.length).toBeGreaterThan(0)
      expect(validateConfigFile('velocity.toml', 'online-mode = false\n').warnings.length).toBeGreaterThan(0)
      expect(validateConfigFile('config.yml', 'ip_forward: false\n').warnings.length).toBeGreaterThan(0)
      expect(validateConfigFile('eula.txt', 'eula=true').valid).toBe(true)
      expect(validateConfigFile('whitelist.json', '[]').valid).toBe(true)
      expect(validateConfigFile('ops.json', '[]').valid).toBe(true)
      expect(validateConfigFile('banned-players.json', '[]').valid).toBe(true)
      expect(validateConfigFile('permissions.yml', 'default:\n  permissions:\n    - a.b\n').valid).toBe(true)

      expect(validateConfigFile('plugin.yaml', 'enabled: true\n').valid).toBe(true)
      expect(validateConfigFile('data.json', '{"a":1}').valid).toBe(true)
      expect(validateConfigFile('custom.properties', 'foo=bar\n').valid).toBe(true)
      expect(validateConfigFile('custom.toml', 'key = "val"\n').valid).toBe(true)
      expect(validateConfigFile('README.md', '# Hello').valid).toBe(true)
    })

    it('returns named templates and extension fallbacks', () => {
      expect(getDefaultTemplate('server.properties')).toContain('server-port=25565')
      expect(getDefaultTemplate('EULA.TXT')).toContain('eula=false')
      expect(getDefaultTemplate('custom.yml')).toContain('enabled: true')
      expect(getDefaultTemplate('custom.json')).toContain('{')
      expect(getDefaultTemplate('custom.properties')).toContain('key=value')
      expect(getDefaultTemplate('custom.toml')).toContain('[settings]')
      expect(getDefaultTemplate('notes.txt')).toBe('')
      expect(getDefaultTemplate('start.sh')).toContain('#!/bin/bash')
      expect(getDefaultTemplate('start.bat')).toContain('@echo off')
      expect(getDefaultTemplate('binary.dat')).toBe('')
    })
  })
})
