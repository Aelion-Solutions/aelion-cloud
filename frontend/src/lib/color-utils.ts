/**
 * Color utility functions for converting between color spaces,
 * recognizing legacy uncustomized defaults, and solving exact
 * WCAG 2.1 relative-luminance contrast variants for custom branding.
 */

import { DEFAULT_COLORS as SHARED_DEFAULT_COLORS } from '@aelion/shared'

export interface OklchColor {
  l: number // Lightness 0-1
  c: number // Chroma 0-0.4+
  h: number // Hue 0-360
}

export interface RgbColor {
  r: number // 0-255
  g: number // 0-255
  b: number // 0-255
}

export type BrandColorRole = 'primary' | 'accent' | 'success' | 'warning' | 'danger'

/**
 * Legacy pre-Vantage default palette hexes stored in existing databases.
 * Treated as uncustomized defaults so upgrading to Aelion Vantage does not
 * clobber the new palette back to legacy blue/violet defaults.
 */
export const LEGACY_DEFAULT_COLORS: Record<BrandColorRole, readonly string[]> = {
  primary: ['#3b82f6', '#2563eb', '#0087f8', '#1d4ed8'],
  accent: ['#8b5cf6', '#7c3aed', '#6d28d9', '#a855f7'],
  success: ['#22c55e', '#16a34a', '#10b981'],
  warning: ['#f59e0b', '#d97706', '#eab308'],
  danger: ['#ef4444', '#dc2626'],
} as const

/** Default Vantage surfaces used to validate custom brand color contrast. */
export const VANTAGE_LIGHT_SURFACES = ['#FFFFFF', '#ECEEF3'] as const
export const VANTAGE_DARK_SURFACES = ['#181B22', '#222630'] as const

/**
 * Normalize 3-char or 6-char hex string to lowercase `#rrggbb`.
 * Returns null for invalid inputs.
 */
export function normalizeHex(hex: string): string | null {
  const cleaned = hex.trim().replace(/^#/, '')
  const expanded =
    cleaned.length === 3
      ? cleaned[0] + cleaned[0] + cleaned[1] + cleaned[1] + cleaned[2] + cleaned[2]
      : cleaned
  if (expanded.length !== 6 || !/^[0-9A-Fa-f]{6}$/.test(expanded)) {
    return null
  }
  return `#${expanded.toLowerCase()}`
}

/**
 * Parse a 3-char or 6-char hex string into 8-bit RGB channels.
 */
export function hexToRgb(hex: string): RgbColor | null {
  const normalized = normalizeHex(hex)
  if (!normalized) return null
  return {
    r: Number.parseInt(normalized.slice(1, 3), 16),
    g: Number.parseInt(normalized.slice(3, 5), 16),
    b: Number.parseInt(normalized.slice(5, 7), 16),
  }
}

/**
 * Format 8-bit RGB channels as uppercase `#RRGGBB`.
 */
export function rgbToHex({ r, g, b }: RgbColor): string {
  const clampByte = (value: number) => Math.max(0, Math.min(255, Math.round(value)))
  const toByteHex = (value: number) => clampByte(value).toString(16).padStart(2, '0').toUpperCase()
  return `#${toByteHex(r)}${toByteHex(g)}${toByteHex(b)}`
}

/**
 * Exact WCAG 2.1 sRGB relative luminance (0.0 for black -> 1.0 for white).
 */
export function srgbRelativeLuminance({ r, g, b }: RgbColor): number {
  const linearize = (channel: number) => {
    const s = Math.max(0, Math.min(255, channel)) / 255
    return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4)
  }
  return 0.2126 * linearize(r) + 0.7152 * linearize(g) + 0.0722 * linearize(b)
}

/**
 * WCAG 2.1 relative luminance for a hex color.
 */
export function hexRelativeLuminance(hex: string): number | null {
  const rgb = hexToRgb(hex)
  if (!rgb) return null
  return srgbRelativeLuminance(rgb)
}

/**
 * Exact WCAG 2.1 contrast ratio between two hex colors (1.0 to 21.0).
 */
export function contrastRatio(hexA: string, hexB: string): number | null {
  const lumA = hexRelativeLuminance(hexA)
  const lumB = hexRelativeLuminance(hexB)
  if (lumA === null || lumB === null) return null
  const lighter = Math.max(lumA, lumB)
  const darker = Math.min(lumA, lumB)
  return (lighter + 0.05) / (darker + 0.05)
}

/**
 * Pick the higher-contrast foreground (`#FFFFFF` or `#111318`) for a background hex.
 */
export function bestWcagForeground(
  bgHex: string,
  lightFg = '#FFFFFF',
  darkFg = '#111318',
): string {
  const lightRatio = contrastRatio(bgHex, lightFg) ?? 0
  const darkRatio = contrastRatio(bgHex, darkFg) ?? 0
  return lightRatio >= darkRatio ? lightFg : darkFg
}

function minContrastAgainstSurfaces(colorHex: string, surfaces: readonly string[]): number {
  let lowest = Number.POSITIVE_INFINITY
  for (const surface of surfaces) {
    const ratio = contrastRatio(colorHex, surface)
    if (ratio === null) return 0
    if (ratio < lowest) lowest = ratio
  }
  return lowest === Number.POSITIVE_INFINITY ? 0 : lowest
}

function mixRgb(from: RgbColor, to: RgbColor, t: number): RgbColor {
  return {
    r: from.r + (to.r - from.r) * t,
    g: from.g + (to.g - from.g) * t,
    b: from.b + (to.b - from.b) * t,
  }
}

function solveTowardTarget(
  baseRgb: RgbColor,
  targetRgb: RgbColor,
  surfaces: readonly string[],
  minContrast: number,
): string {
  const initialHex = rgbToHex(baseRgb)
  if (minContrastAgainstSurfaces(initialHex, surfaces) >= minContrast) {
    return initialHex
  }

  let lo = 0
  let hi = 1
  let bestHex = rgbToHex(targetRgb)

  for (let i = 0; i < 24; i++) {
    const mid = (lo + hi) / 2
    const candidateHex = rgbToHex(mixRgb(baseRgb, targetRgb, mid))
    if (minContrastAgainstSurfaces(candidateHex, surfaces) >= minContrast) {
      bestHex = candidateHex
      hi = mid
    } else {
      lo = mid
    }
  }

  return bestHex
}

export interface AccessibleBrandVariants {
  light: string
  lightFg: string
  dark: string
  darkFg: string
}

export interface BrandSolverOptions {
  minContrast?: number
  lightSurfaces?: readonly string[]
  darkSurfaces?: readonly string[]
}

/**
 * Adjust a custom admin brand color so its Light variant achieves >= minContrast
 * against Light surfaces (#FFFFFF / #ECEEF3) and its Dark variant achieves >= minContrast
 * against Dark surfaces (#181B22 / #222630) using exact WCAG 2.1 relative-luminance math.
 */
export function solveAccessibleBrandColors(
  hex: string,
  options?: BrandSolverOptions,
): AccessibleBrandVariants | null {
  const baseRgb = hexToRgb(hex)
  if (!baseRgb) return null

  const minContrast = options?.minContrast ?? 4.5
  const lightSurfaces = options?.lightSurfaces ?? VANTAGE_LIGHT_SURFACES
  const darkSurfaces = options?.darkSurfaces ?? VANTAGE_DARK_SURFACES

  const light = solveTowardTarget(baseRgb, { r: 0, g: 0, b: 0 }, lightSurfaces, minContrast)
  const dark = solveTowardTarget(baseRgb, { r: 255, g: 255, b: 255 }, darkSurfaces, minContrast)

  return {
    light,
    lightFg: bestWcagForeground(light, '#FFFFFF', '#111318'),
    dark,
    darkFg: bestWcagForeground(dark, '#FFFFFF', '#111318'),
  }
}

/**
 * Convert hex color to OKLCH color space
 */
export function hexToOklch(hex: string): OklchColor | null {
  const rgb = hexToRgb(hex)
  if (!rgb) return null

  const r = rgb.r / 255
  const g = rgb.g / 255
  const b = rgb.b / 255

  const toLinear = (c: number) => (c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4))
  const lr = toLinear(r)
  const lg = toLinear(g)
  const lb = toLinear(b)

  const x = 0.4124564 * lr + 0.3575761 * lg + 0.1804375 * lb
  const y = 0.2126729 * lr + 0.7151522 * lg + 0.0721750 * lb
  const z = 0.0193339 * lr + 0.1191920 * lg + 0.9503041 * lb

  const l_ = 0.8189330101 * x + 0.3618667424 * y - 0.1288597137 * z
  const m_ = 0.0329845436 * x + 0.9293118715 * y + 0.0361456387 * z
  const s_ = 0.0482003018 * x + 0.2643662691 * y + 0.6338517070 * z

  const l__ = Math.cbrt(l_)
  const m__ = Math.cbrt(m_)
  const s__ = Math.cbrt(s_)

  const L = 0.2104542553 * l__ + 0.7936177850 * m__ - 0.0040720468 * s__
  const a = 1.9779984951 * l__ - 2.4285922050 * m__ + 0.4505937099 * s__
  const okb = 0.0259040371 * l__ + 0.7827717662 * m__ - 0.8086757660 * s__

  const C = Math.sqrt(a * a + okb * okb)
  let H = (Math.atan2(okb, a) * 180) / Math.PI
  if (H < 0) H += 360

  return {
    l: Math.round(L * 1000) / 1000,
    c: Math.round(C * 1000) / 1000,
    h: Math.round(H * 10) / 10,
  }
}

/**
 * Convert OKLCH to CSS string
 */
export function oklchToCss(color: OklchColor): string {
  return `oklch(${color.l} ${color.c} ${color.h})`
}

/**
 * Calculate relative luminance proxy from OKLCH lightness
 */
export function getRelativeLuminance(color: OklchColor): number {
  return color.l
}

/**
 * Determine if a color should use white or black text for best contrast
 */
export function shouldUseWhiteText(color: OklchColor): boolean {
  const baseThreshold = 0.65
  const chromaBonus = color.c * 0.25
  let hueAdjustment = 0
  const hue = color.h

  if (hue >= 80 && hue <= 200) {
    hueAdjustment = 0.08
  }
  if (hue >= 50 && hue < 80) {
    hueAdjustment = -0.1
  }

  const threshold = baseThreshold + chromaBonus + hueAdjustment
  return color.l < threshold
}

/**
 * Generate appropriate foreground color for a background
 */
export function getContrastingForeground(bgColor: OklchColor): string {
  if (shouldUseWhiteText(bgColor)) {
    return 'oklch(0.98 0 0)'
  }
  return 'oklch(0.15 0.01 0)'
}

/**
 * Default colors (when branding is not customized)
 * Re-exported from shared for convenience
 */
export const DEFAULT_COLORS = SHARED_DEFAULT_COLORS

/**
 * Check if a hex matches a known legacy pre-Vantage default for a role (or any role).
 */
export function isLegacyDefaultColor(color: string, role?: BrandColorRole): boolean {
  const normalized = normalizeHex(color)
  if (!normalized) return false
  if (role) {
    return LEGACY_DEFAULT_COLORS[role].includes(normalized)
  }
  return (Object.values(LEGACY_DEFAULT_COLORS) as readonly (readonly string[])[]).some((list) =>
    list.includes(normalized),
  )
}

/**
 * Check if a color is the default (or a legacy pre-Vantage default for the given role)
 * and should not override the Vantage token sheet.
 */
export function isDefaultColor(
  color: string,
  defaultColor: string,
  role?: BrandColorRole,
): boolean {
  const normalizedColor = normalizeHex(color)
  const normalizedDefault = normalizeHex(defaultColor)
  if (normalizedColor && normalizedDefault && normalizedColor === normalizedDefault) {
    return true
  }
  if (color.trim().toLowerCase() === defaultColor.trim().toLowerCase()) {
    return true
  }
  if (role && isLegacyDefaultColor(color, role)) {
    return true
  }
  return false
}

/**
 * Generate all CSS variables for a color
 */
export function generateColorCssVars(
  hex: string,
  varPrefix: string,
): Record<string, string> | null {
  const oklch = hexToOklch(hex)
  if (!oklch) return null

  const main = oklchToCss(oklch)
  const foreground = getContrastingForeground(oklch)

  return {
    [`--${varPrefix}`]: main,
    [`--${varPrefix}-foreground`]: foreground,
  }
}
