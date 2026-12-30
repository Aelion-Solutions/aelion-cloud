import { isValidSetupEmail } from '@aelion/shared'
import type { SetupData } from '@/types/setup'

export type SetupErrors = Partial<Record<keyof SetupData, string>>

export const SESSION_TIMEOUT_RANGE = { min: 1, max: 525600 } as const
export const LOGIN_ATTEMPTS_RANGE = { min: 3, max: 20 } as const

const MIN_PASSWORD_LENGTH = 8
// bcrypt, which stores the password, takes no more than this many bytes.
const MAX_PASSWORD_BYTES = 72

const PASSWORD_CHARS = 'abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
const GENERATED_PASSWORD_LENGTH = 20

/** Letters and digits without the ones that look alike (l, 1, I, O, 0). */
export function generateSetupPassword(): string {
  // Bytes past the last full multiple of the alphabet would favour its start.
  const limit = 256 - (256 % PASSWORD_CHARS.length)
  let password = ''
  while (password.length < GENERATED_PASSWORD_LENGTH) {
    for (const byte of crypto.getRandomValues(new Uint8Array(GENERATED_PASSWORD_LENGTH))) {
      if (byte < limit && password.length < GENERATED_PASSWORD_LENGTH) {
        password += PASSWORD_CHARS[byte % PASSWORD_CHARS.length]
      }
    }
  }
  return password
}

export function validateAccount(
  data: Pick<SetupData, 'adminUsername' | 'adminEmail' | 'adminPassword'>,
): SetupErrors {
  const errors: SetupErrors = {}
  if (!data.adminUsername.trim()) errors.adminUsername = 'Choose a username'
  if (!isValidSetupEmail(data.adminEmail)) {
    errors.adminEmail = 'Enter an address like you@example.com'
  }
  if (data.adminPassword.length < MIN_PASSWORD_LENGTH) {
    errors.adminPassword = `Use at least ${MIN_PASSWORD_LENGTH} characters`
  } else if (new TextEncoder().encode(data.adminPassword).length > MAX_PASSWORD_BYTES) {
    errors.adminPassword = 'This password is too long. Letters like ä and emoji count more than once.'
  }
  return errors
}

function isPanelAddress(value: string): boolean {
  if (!/^https?:\/\//i.test(value)) return false
  try {
    return Boolean(new URL(value).hostname)
  } catch {
    return false
  }
}

function isWithin(value: number, range: { min: number; max: number }): boolean {
  return Number.isInteger(value) && value >= range.min && value <= range.max
}

export function validatePanel(
  data: Pick<SetupData, 'siteName' | 'backendUrl' | 'sessionTimeout' | 'maxLoginAttempts'>,
): SetupErrors {
  const errors: SetupErrors = {}
  if (!data.siteName.trim()) errors.siteName = 'Give your panel a name'
  if (!isPanelAddress(data.backendUrl.trim())) {
    errors.backendUrl = 'Enter the full address, starting with https:// or http://'
  }
  if (!isWithin(data.sessionTimeout, SESSION_TIMEOUT_RANGE)) {
    errors.sessionTimeout = `Enter a number from ${SESSION_TIMEOUT_RANGE.min} to ${SESSION_TIMEOUT_RANGE.max}`
  }
  if (!isWithin(data.maxLoginAttempts, LOGIN_ATTEMPTS_RANGE)) {
    errors.maxLoginAttempts = `Enter a number from ${LOGIN_ATTEMPTS_RANGE.min} to ${LOGIN_ATTEMPTS_RANGE.max}`
  }
  return errors
}
