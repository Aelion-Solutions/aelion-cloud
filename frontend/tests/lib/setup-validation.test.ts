import { describe, expect, it } from 'vitest'
import { setupTokenFromText } from '@/app/setup/_components/setup-token'
import {
  generateSetupPassword,
  validateAccount,
  validatePanel,
} from '@/app/setup/_components/setup-validation'

const account = { adminUsername: 'admin', adminEmail: 'a@example.com', adminPassword: 'longenough' }
const panel = {
  siteName: 'My panel',
  backendUrl: 'https://panel.example.com',
  sessionTimeout: 15,
  maxLoginAttempts: 5,
}

describe('setup validation', () => {
  it('takes the token out of a pasted setup link', () => {
    expect(setupTokenFromText('  abc123\n')).toBe('abc123')
    expect(setupTokenFromText('https://panel.example.com/setup#token=abc123 ')).toBe('abc123')
    expect(setupTokenFromText('')).toBe('')
  })

  it('generates different passwords that pass the account check', () => {
    const first = generateSetupPassword()
    expect(first).toMatch(/^[A-Za-z2-9]{20}$/)
    expect(generateSetupPassword()).not.toBe(first)
    expect(validateAccount({ ...account, adminPassword: first })).toEqual({})
  })

  it('names every wrong account field', () => {
    expect(validateAccount(account)).toEqual({})
    expect(
      Object.keys(validateAccount({ adminUsername: ' ', adminEmail: 'nope', adminPassword: 'short' })),
    ).toEqual(['adminUsername', 'adminEmail', 'adminPassword'])
  })

  it('counts password bytes, because bcrypt refuses more than 72', () => {
    expect(validateAccount({ ...account, adminPassword: 'a'.repeat(72) })).toEqual({})
    expect(validateAccount({ ...account, adminPassword: 'ä'.repeat(37) })).toHaveProperty(
      'adminPassword',
    )
  })

  it('requires a full http(s) address', () => {
    expect(validatePanel(panel)).toEqual({})
    expect(validatePanel({ ...panel, backendUrl: ' http://10.0.0.5:8080/ ' })).toEqual({})
    for (const backendUrl of ['', 'panel.example.com', 'localhost:8080', 'ftp://panel', 'https://']) {
      expect(validatePanel({ ...panel, backendUrl })).toHaveProperty('backendUrl')
    }
  })

  it('keeps the limits within the range the panel accepts', () => {
    expect(validatePanel({ ...panel, sessionTimeout: NaN, maxLoginAttempts: 2 })).toMatchObject({
      sessionTimeout: 'Enter a number from 1 to 525600',
      maxLoginAttempts: 'Enter a number from 3 to 20',
    })
  })
})
