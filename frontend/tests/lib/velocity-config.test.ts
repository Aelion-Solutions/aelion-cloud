import { describe, it, expect } from 'vitest'
import {
  mergeVelocityImportant,
  parseVelocityImportant,
} from '@/lib/server-config/velocity'

describe('server-config/velocity', () => {
  it('parses quoted and unquoted top-level velocity.toml settings', () => {
    const content = [
      '# Velocity config',
      'bind = "localhost:25577"',
      'motd = "Hello \\"Aelion\\\\Proxy\\""',
      'show-max-players = 250',
      'online-mode = true',
      'player-info-forwarding-mode = "modern"',
      '[servers]',
      'lobby = "localhost:25565"',
    ].join('\n')

    expect(parseVelocityImportant(content)).toEqual({
      bind: 'localhost:25577',
      motd: 'Hello "Aelion\\Proxy"',
      'show-max-players': '250',
      'online-mode': 'true',
      'player-info-forwarding-mode': 'modern',
    })
  })

  it('merges edits in place before [tables], inserts missing keys, and preserves table sections', () => {
    const original = [
      '# header',
      '  bind = "localhost:25577"',
      'online-mode = true',
      '[servers]',
      'online-mode = false',
      'lobby = "localhost:25565"',
    ].join('\n')

    const merged = mergeVelocityImportant(original, {
      bind: '"localhost:25565"',
      'online-mode': 'false',
      'show-max-players': '500',
      motd: 'Welcome "Players"!',
      'player-info-forwarding-mode': 'modern',
    })

    expect(merged).toContain('  bind = "localhost:25565"')
    expect(merged).toContain('online-mode = false')
    expect(merged).toContain('show-max-players = 500')
    expect(merged).toContain('motd = "Welcome \\"Players\\"!"')
    expect(merged).toContain('player-info-forwarding-mode = "modern"')

    // Keys added before [servers] table, and table body untouched
    expect(merged.indexOf('show-max-players = 500')).toBeLessThan(merged.indexOf('[servers]'))
    expect(merged).toContain('[servers]\nonline-mode = false')
  })

  it('appends keys at EOF when no table exists and handles invalid boolean/number formatting', () => {
    const merged = mergeVelocityImportant('bind = "localhost:25577"', {
      'online-mode': 'invalid',
      'show-max-players': 'abc',
    })

    expect(merged).toContain('online-mode = true')
    expect(merged).toContain('show-max-players = abc')
  })
})
