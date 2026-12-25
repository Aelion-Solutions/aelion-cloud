/**
 * Color utility functions for converting between color spaces
 * and calculating contrast-appropriate foreground colors
 */

import { DEFAULT_COLORS as SHARED_DEFAULT_COLORS } from '@aelion/shared'

export interface OklchColor {
  l: number  // Lightness 0-1
  c: number  // Chroma 0-0.4+
  h: number  // Hue 0-360
}

/**
 * Convert hex color to OKLCH color space
 */
export function hexToOklch(hex: string): OklchColor | null {
  // Remove # if present
  hex = hex.replace(/^#/, '')
  
  // Support both 3 and 6 character hex
  if (hex.length === 3) {
    hex = hex[0] + hex[0] + hex[1] + hex[1] + hex[2] + hex[2]
  }
  
  if (hex.length !== 6) return null
  
  // Validate hex characters
  if (!/^[0-9A-Fa-f]{6}$/.test(hex)) return null
  
  // Convert hex to RGB (0-1 range)
  const r = Number.parseInt(hex.slice(0, 2), 16) / 255
  const g = Number.parseInt(hex.slice(2, 4), 16) / 255
  const b = Number.parseInt(hex.slice(4, 6), 16) / 255
  
  // Convert sRGB to linear RGB
  const toLinear = (c: number) => c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)
  const lr = toLinear(r)
  const lg = toLinear(g)
  const lb = toLinear(b)
  
  // Convert linear RGB to XYZ (D65 illuminant)
  const x = 0.4124564 * lr + 0.3575761 * lg + 0.1804375 * lb
  const y = 0.2126729 * lr + 0.7151522 * lg + 0.0721750 * lb
  const z = 0.0193339 * lr + 0.1191920 * lg + 0.9503041 * lb
  
  // Convert XYZ to LMS (using OKLCH matrix)
  const l_ = 0.8189330101 * x + 0.3618667424 * y - 0.1288597137 * z
  const m_ = 0.0329845436 * x + 0.9293118715 * y + 0.0361456387 * z
  const s_ = 0.0482003018 * x + 0.2643662691 * y + 0.6338517070 * z
  
  // Apply cube root (non-linear transform)
  const l__ = Math.cbrt(l_)
  const m__ = Math.cbrt(m_)
  const s__ = Math.cbrt(s_)
  
  // Convert to Oklab
  const L = 0.2104542553 * l__ + 0.7936177850 * m__ - 0.0040720468 * s__
  const a = 1.9779984951 * l__ - 2.4285922050 * m__ + 0.4505937099 * s__
  const okb = 0.0259040371 * l__ + 0.7827717662 * m__ - 0.8086757660 * s__
  
  // Convert Oklab to OKLCH
  const C = Math.sqrt(a * a + okb * okb)
  let H = Math.atan2(okb, a) * 180 / Math.PI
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
 * Calculate relative luminance for contrast calculations
 * Using OKLCH lightness as a proxy (more perceptually uniform)
 */
export function getRelativeLuminance(color: OklchColor): number {
  return color.l
}

/**
 * Determine if a color should use white or black text for best contrast
 * Returns true if text should be white, false if black
 */
export function shouldUseWhiteText(color: OklchColor): boolean {
  // OKLCH lightness is perceptually uniform
  // We need to be more aggressive with white text for readability
  // Especially for saturated colors which appear darker than they are
  
  // Base threshold - colors below this always get white text
  const baseThreshold = 0.65
  
  // Saturated colors need white text at higher lightness values
  // because they appear darker perceptually
  const chromaBonus = color.c * 0.25
  
  // Some hues (greens, cyans) appear lighter than they are
  // Blues and purples appear darker
  let hueAdjustment = 0
  const hue = color.h
  
  // Greens (80-160) and cyans (160-200) appear brighter, need white text earlier
  if (hue >= 80 && hue <= 200) {
    hueAdjustment = 0.08
  }
  // Yellows (70-100) are very bright, can use black text longer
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
    return 'oklch(0.98 0 0)'  // Near white
  } else {
    return 'oklch(0.15 0.01 0)'  // Near black
  }
}

/**
 * Default colors (when branding is not customized)
 * Re-exported from shared for convenience
 */
export const DEFAULT_COLORS = SHARED_DEFAULT_COLORS

/**
 * Check if a color is the default (shouldn't override theme)
 */
export function isDefaultColor(color: string, defaultColor: string): boolean {
  return color.toLowerCase() === defaultColor.toLowerCase()
}

/**
 * Generate all CSS variables for a color
 */
export function generateColorCssVars(
  hex: string, 
  varPrefix: string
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
