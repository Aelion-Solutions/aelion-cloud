import { describe, it, expect } from 'vitest'
import { buildSetupSubmissionPayload, inferSetupUrls, isValidSetupEmail } from '../src/utils/setup-utils.js'

describe('isValidSetupEmail', () => {
  it.each(['admin@example.com', 'a.b+c@mail.example.co'])('accepts %s', (email) => {
    expect(isValidSetupEmail(email)).toBe(true)
  })
  it.each(['', 'admin', 'admin@localhost', 'a b@example.com', '@example.com', 'a@b@example.com', '.a@example.com', 'a.@example.com', 'a@.com', 'a@example.', 'a@exa mple.com'])('rejects "%s"', (email) => {
    expect(isValidSetupEmail(email)).toBe(false)
  })
})

describe('inferSetupUrls', () => {
  it('returns the same origin for both advertised URLs', () => {
    expect(inferSetupUrls('https://panel.example.com')).toEqual({
      frontendUrl: 'https://panel.example.com',
      backendUrl: 'https://panel.example.com',
    })
  })

  it('maps localhost:3000 Next HMR to the panel on :8080', () => {
    expect(inferSetupUrls('http://localhost:3000')).toEqual({
      frontendUrl: 'http://localhost:8080',
      backendUrl: 'http://localhost:8080',
    })
    expect(inferSetupUrls('http://127.0.0.1:3000')).toEqual({
      frontendUrl: 'http://127.0.0.1:8080',
      backendUrl: 'http://127.0.0.1:8080',
    })
  })

  it('keeps combined panel origin on :8080 and falls back on malformed URLs', () => {
    expect(inferSetupUrls('http://localhost:8080/')).toEqual({
      frontendUrl: 'http://localhost:8080',
      backendUrl: 'http://localhost:8080',
    })
    expect(inferSetupUrls('not-a-valid-url/')).toEqual({
      frontendUrl: 'not-a-valid-url',
      backendUrl: 'not-a-valid-url',
    })
  })
})

describe('buildSetupSubmissionPayload', () => {
  const baseData = {
    setupToken: 'tok-1',
    adminUsername: 'admin',
    adminEmail: 'admin@example.com',
    adminPassword: 'SecretPassword123!',
    siteName: 'Aelion',
    siteDescription: 'Cloud',
    frontendUrl: 'https://panel.example.com',
    backendUrl: 'https://panel.example.com',
    allowRegistration: false,
    requireEmailVerification: true,
    sessionTimeout: 30,
    maxLoginAttempts: 5,
    twoFactorEnabled: true,
  }

  it('includes adminPassword only when useCustomPassword is true', () => {
    expect(buildSetupSubmissionPayload(baseData, true).adminPassword).toBe('SecretPassword123!')
    expect(buildSetupSubmissionPayload(baseData, false).adminPassword).toBeUndefined()
  })
})
