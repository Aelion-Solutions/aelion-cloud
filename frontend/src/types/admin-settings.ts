
import type { MailSettings, SoftwareStartingResourcesMap } from '@aelion/shared'

export type { MailSettings }

export interface BrandingSettings {
  siteName: string
  siteDescription: string
  logoUrl: string
  faviconUrl: string
  primaryColor: string
  accentColor: string
  successColor: string
  warningColor: string
  dangerColor: string
  customCss: string
}

export interface SecuritySettings {
  sessionTimeout: number
  refreshTokenDays: number
  maxLoginAttempts: number
  lockoutDuration: number
  requireEmailVerification: boolean
  allowRegistration: boolean
  twoFactorEnabled: boolean
}

export interface ServerDefaultSettings {
  defaultMemory: number
  maxMemory: number
  defaultDisk: number
  defaultJavaPath: string
  defaultMinecraftVersion: string
  defaultServerSoftware: string
  backupRetention: number
  softwareStartingResources: SoftwareStartingResourcesMap
}

export interface NodeAuthSettings {
  registrationTokenExpiry: number
  keyRotationDays: number
  maxAuthFailures: number
  lockoutDuration: number
}

export interface DatabaseStats {
  users: number
  servers: number
  nodes: number
  templates: number
  groups: number
}

export interface DatabaseInfo {
  type: string
  stats: DatabaseStats
}

export interface RuntimeSettings {
  branding: BrandingSettings
  mail: MailSettings
  security: SecuritySettings
  serverDefaults: ServerDefaultSettings
  nodeAuth: NodeAuthSettings
}
