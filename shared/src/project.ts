/**
 * GENERATED FILE - do not edit by hand.
 * Source: spec/project.tsp
 * Regenerate: yarn codegen (or yarn spec:generate)
 *
 * @module @aelion/shared/project
 */

export const VERSION = "0.8.0-nightly.2"
export const VERSION_LABEL = "Alpha"
export const BUILD_ID = process.env.BUILD_ID || 'dev'

export const SUPPORTED_DAEMON_VERSIONS = {
  min: "0.5.0",
  max: "0.99.0",
  pinned: "",
} as const

export const PRODUCT_NAME = "Aelion Cloud System"
export const PRODUCT_NAME_SHORT = "Aelion Cloud"
export const PRODUCT_CONSOLE = "Aelion Console"
export const PRODUCT_TAGLINE = "Cloud Infrastructure Manager"
export const PRODUCT_DESCRIPTION = "A modular Minecraft Cloud Server System with multi-node support"
export const PRODUCT_SLOGAN = "Cloud you can trust."
export const PRODUCT_TAGLINE_MARKETING = "Effortless Minecraft hosting, elevated."
export const PACKAGE_NAME = "aelion-cloud"

export const COMPANY = {
  name: "Variiuz",
  shortName: "Variiuz",
  website: "https://github.com/Aelion-Solutions/aelion-cloud",
  country: "Germany",
  legal: {
      managingDirector: "",
      registrationCourt: "",
      registrationNumber: "",
      vatId: "",
      address: {
            street: "",
            city: "",
            postalCode: "",
            country: "Germany",
          },
      email: "",
      phone: "",
      status: "Open Source",
    },
} as const

export const LICENSE = {
  type: "AGPL-3.0",
  fullText: "GNU Affero General Public License v3.0",
  spdx: "AGPL-3.0-only",
  eulaHighlights: ["Community Edition licensed under GNU AGPL-3.0-only", "Free to self-host, inspect, modify, and contribute", "Modified network-accessible versions must disclose source under AGPL-3.0", "Commercial / hosting licenses available separately from Aelion Solutions"],
} as const

export const DEFAULT_COLORS = {
  primary: "#3b82f6",
  accent: "#8b5cf6",
  success: "#22c55e",
  warning: "#f59e0b",
  danger: "#ef4444",
} as const

export const DEFAULT_UI = {
  dateFormat: "relative" as const,
  timeZone: "UTC",
  defaultTheme: "system" as const,
  compactMode: false,
  showServerPreviews: true,
  consoleLineLimit: 1000,
  refreshInterval: 5000,
} as const

export const DEFAULT_SECURITY = {
  sessionTimeout: 15,
  refreshTokenDays: 7,
  maxLoginAttempts: 5,
  lockoutDuration: 15,
  requireEmailVerification: false,
  allowRegistration: false,
  twoFactorEnabled: false,
  apiRateLimit: 100,
} as const

export const DEFAULT_SERVER = {
  defaultMemory: 2048,
  maxMemory: 8192,
  defaultDisk: 10240,
} as const

export const EXTERNAL_ENDPOINTS = {
  bugReport: "https://github.com/Aelion-Solutions/aelion-cloud/issues/new",
} as const

export const CREDITS = {
  developer: {
      name: "Variiuz",
      role: "Development",
      website: "https://github.com/Variiuz",
    },
  technologies: ["Next.js", "React", "TypeScript", "TailwindCSS", "shadcn/ui", "Connect-RPC"],
} as const
