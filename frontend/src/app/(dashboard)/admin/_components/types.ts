import { 
  PRODUCT_NAME_SHORT, 
  PRODUCT_TAGLINE,
  DEFAULT_COLORS,
  DEFAULT_SECURITY as SHARED_DEFAULT_SECURITY,
  DEFAULT_SERVER,
  DEFAULT_SOFTWARE_STARTING_RESOURCES,
  resolveSoftwareStartingResourcesMap,
  ServerSoftware,
  serverSoftwareToJSON,
  StatusIssue,
  SystemHealth as SharedSystemHealth,
} from '@aelion/shared'
import type {
  BrandingSettings,
  MailSettings,
  SecuritySettings,
  ServerDefaultSettings,
  NodeAuthSettings,
  DatabaseInfo,
} from '@/types/admin-settings'
import type { SystemHaStatus } from '@/types/api-responses'

export type { 
  BrandingSettings,
  MailSettings,
  SecuritySettings,
  ServerDefaultSettings,
  NodeAuthSettings,
  DatabaseInfo,
  StatusIssue,
  SystemHaStatus,
}

export interface SystemHealth extends SharedSystemHealth {
  networkInterfaces: Array<{
    name: string
    address: string
    family: 'IPv4' | 'IPv6'
    internal: boolean
  }>
  database: {
    connected: boolean
    responseTime: number
  }
  connectedNodes: number
  totalNodes: number
  activeServers: number
  totalServers: number
  ha?: SystemHaStatus | null
}

export const DEFAULT_BRANDING: BrandingSettings = {
  siteName: PRODUCT_NAME_SHORT,
  siteDescription: PRODUCT_TAGLINE,
  logoUrl: '',
  faviconUrl: '',
  primaryColor: DEFAULT_COLORS.primary,
  accentColor: DEFAULT_COLORS.accent,
  successColor: DEFAULT_COLORS.success,
  warningColor: DEFAULT_COLORS.warning,
  dangerColor: DEFAULT_COLORS.danger,
  customCss: '',
}

export const DEFAULT_MAIL: MailSettings = {
  enabled: false,
  host: '',
  port: 587,
  secure: false,
  user: '',
  password: '',
  from: 'noreply@example.com',
}

export const DEFAULT_SECURITY: SecuritySettings = {
  sessionTimeout: SHARED_DEFAULT_SECURITY.sessionTimeout,
  refreshTokenDays: SHARED_DEFAULT_SECURITY.refreshTokenDays,
  maxLoginAttempts: SHARED_DEFAULT_SECURITY.maxLoginAttempts,
  lockoutDuration: SHARED_DEFAULT_SECURITY.lockoutDuration,
  requireEmailVerification: SHARED_DEFAULT_SECURITY.requireEmailVerification,
  allowRegistration: SHARED_DEFAULT_SECURITY.allowRegistration,
  twoFactorEnabled: SHARED_DEFAULT_SECURITY.twoFactorEnabled,
}

export const DEFAULT_SERVER_DEFAULTS: ServerDefaultSettings = {
  defaultMemory: DEFAULT_SERVER.defaultMemory,
  maxMemory: DEFAULT_SERVER.maxMemory,
  defaultDisk: DEFAULT_SERVER.defaultDisk,
  defaultJavaPath: 'java',
  defaultMinecraftVersion: '1.21.1',
  defaultServerSoftware: serverSoftwareToJSON(ServerSoftware.PAPER),
  backupRetention: 7,
  softwareStartingResources: { ...DEFAULT_SOFTWARE_STARTING_RESOURCES },
}

/** Normalize API payload so missing/partial maps still show builtins. */
export function normalizeServerDefaultSettings(
  data: Partial<ServerDefaultSettings> | null | undefined,
): ServerDefaultSettings {
  return {
    ...DEFAULT_SERVER_DEFAULTS,
    ...data,
    softwareStartingResources: resolveSoftwareStartingResourcesMap(
      data?.softwareStartingResources ?? null,
    ),
  }
}

export const DEFAULT_NODE_AUTH: NodeAuthSettings = {
  registrationTokenExpiry: 3600,
  keyRotationDays: 90,
  maxAuthFailures: 5,
  lockoutDuration: 900,
}
