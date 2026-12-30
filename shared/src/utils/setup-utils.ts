export interface SetupDataLike {
  setupToken: string
  adminUsername: string
  adminEmail: string
  adminPassword: string
  siteName: string
  siteDescription: string
  frontendUrl: string
  backendUrl: string
  allowRegistration: boolean
  requireEmailVerification: boolean
  sessionTimeout: number
  maxLoginAttempts: number
  twoFactorEnabled: boolean
}

export type SetupData = SetupDataLike

export interface SetupSubmissionPayload {
  adminUsername: string
  adminEmail: string
  adminPassword?: string
  siteName: string
  siteDescription: string
  frontendUrl: string
  backendUrl: string
  allowRegistration: boolean
  requireEmailVerification: boolean
  sessionTimeout: number
  maxLoginAttempts: number
  twoFactorEnabled: boolean
}

/** Same rule as ValidateEmail in the panel. */
export function isValidSetupEmail(email: string): boolean {
  const [local, domain, ...rest] = email.split('@')
  if (!local || !domain || rest.length > 0) return false
  if (!/^[a-zA-Z0-9.+_-]+$/.test(local) || !/^[a-zA-Z0-9]/.test(local) || !/[a-zA-Z0-9]$/.test(local)) return false
  // A dot that is neither the first nor the last character.
  return !/\s/.test(domain) && domain.slice(1, -1).includes('.')
}

function normalizeUrl(url: string): string {
  return url.replace(/\/$/, '')
}

function isLocalHostname(hostname: string): boolean {
  return hostname === 'localhost' || hostname === '127.0.0.1' || hostname === '::1' || hostname === '[::1]'
}

function buildLocalDevPanelOrigin(hostname: string): string {
  return `http://${hostname}:8080`
}

export function inferSetupUrls(currentOrigin: string): {
  frontendUrl: string
  backendUrl: string
} {
  const origin = normalizeUrl(currentOrigin)

  try {
    const current = new URL(origin)
    // Next.js HMR on :3000 talks to the combined panel on :8080.
    // Advertise :8080 so daemons and generated links do not point at the HMR port.
    if (isLocalHostname(current.hostname) && current.port === '3000') {
      const panelUrl = buildLocalDevPanelOrigin(current.hostname)
      return {
        frontendUrl: panelUrl,
        backendUrl: panelUrl,
      }
    }
  } catch {
  }

  return {
    frontendUrl: origin,
    backendUrl: origin,
  }
}

export function buildSetupSubmissionPayload(
  formData: SetupDataLike,
  useCustomPassword: boolean,
): SetupSubmissionPayload {
  return {
    adminUsername: formData.adminUsername,
    adminEmail: formData.adminEmail,
    adminPassword: useCustomPassword ? formData.adminPassword : undefined,
    siteName: formData.siteName,
    siteDescription: formData.siteDescription,
    frontendUrl: formData.frontendUrl,
    backendUrl: formData.backendUrl,
    allowRegistration: formData.allowRegistration,
    requireEmailVerification: formData.requireEmailVerification,
    sessionTimeout: formData.sessionTimeout,
    maxLoginAttempts: formData.maxLoginAttempts,
    twoFactorEnabled: formData.twoFactorEnabled,
  }
}
