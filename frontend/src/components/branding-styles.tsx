'use client'

import { useEffect } from 'react'
import { useRuntimeSettingsStore, useBrandingSettings } from '@/stores/runtime-settings'
import {
  type BrandColorRole,
  DEFAULT_COLORS,
  getContrastingForeground,
  hexToOklch,
  isDefaultColor,
  oklchToCss,
  solveAccessibleBrandColors,
} from '@/lib/color-utils'
import { sanitizeCustomCss } from '@/lib/sanitize-css'

const BRAND_OVERRIDE_STYLE_ID = 'aelion-vantage-branding'
const CUSTOM_CSS_STYLE_ID = 'aelion-custom-css'

const LEGACY_MANAGED_VARS = [
  '--primary',
  '--primary-foreground',
  '--sidebar-primary',
  '--sidebar-primary-foreground',
  '--ring',
  '--ring-foreground',
  '--sidebar-ring',
  '--sidebar-ring-foreground',
  '--accent',
  '--accent-foreground',
  '--sidebar-accent',
  '--sidebar-accent-foreground',
  '--success',
  '--success-foreground',
  '--warning',
  '--warning-foreground',
  '--destructive',
  '--destructive-foreground',
] as const

/**
 * Apply a custom color to legacy OKLCH CSS variables for unmigrated routes
 * while skipping current Vantage and legacy pre-Vantage default hexes.
 */
function applyLegacyColorVariable(
  root: HTMLElement,
  hex: string,
  varName: string,
  defaultHex: string,
  role: BrandColorRole,
  alsoApplyTo?: string[],
): boolean {
  if (isDefaultColor(hex, defaultHex, role)) return false

  const oklch = hexToOklch(hex)
  if (!oklch) return false

  const main = oklchToCss(oklch)
  const foreground = getContrastingForeground(oklch)

  root.style.setProperty(`--${varName}`, main)
  root.style.setProperty(`--${varName}-foreground`, foreground)

  if (alsoApplyTo) {
    for (const alias of alsoApplyTo) {
      root.style.setProperty(`--${alias}`, main)
      root.style.setProperty(`--${alias}-foreground`, foreground)
    }
  }
  return true
}

function clearLegacyManagedVariables(root: HTMLElement) {
  for (const name of LEGACY_MANAGED_VARS) {
    root.style.removeProperty(name)
  }
}

export function BrandingStyles() {
  const isReady = useRuntimeSettingsStore((state) => state.isReady)
  const branding = useBrandingSettings()

  useEffect(() => {
    if (!isReady) return

    const {
      primaryColor,
      accentColor,
      successColor,
      warningColor,
      dangerColor,
      customCss,
    } = branding

    const root = document.documentElement
    clearLegacyManagedVariables(root)

    const lightDecls: string[] = []
    const darkDecls: string[] = []

    if (primaryColor && applyLegacyColorVariable(
      root,
      primaryColor,
      'primary',
      DEFAULT_COLORS.primary,
      'primary',
      ['sidebar-primary', 'ring', 'sidebar-ring'],
    )) {
      const solved = solveAccessibleBrandColors(primaryColor)
      if (solved) {
        lightDecls.push(
          `--ae-action-primary-bg: ${solved.light};`,
          `--ae-action-primary-fg: ${solved.lightFg};`,
        )
        darkDecls.push(
          `--ae-action-primary-bg: ${solved.dark};`,
          `--ae-action-primary-fg: ${solved.darkFg};`,
        )
      }
    }

    if (accentColor && applyLegacyColorVariable(
      root,
      accentColor,
      'accent',
      DEFAULT_COLORS.accent,
      'accent',
      ['sidebar-accent'],
    )) {
      const solved = solveAccessibleBrandColors(accentColor)
      if (solved) {
        lightDecls.push(
          `--ae-accent: ${solved.light};`,
          `--ae-accent-fg: ${solved.lightFg};`,
        )
        darkDecls.push(
          `--ae-accent: ${solved.dark};`,
          `--ae-accent-fg: ${solved.darkFg};`,
        )
      }
    }

    if (successColor && applyLegacyColorVariable(
      root,
      successColor,
      'success',
      DEFAULT_COLORS.success,
      'success',
    )) {
      const solved = solveAccessibleBrandColors(successColor)
      if (solved) {
        lightDecls.push(`--ae-status-live: ${solved.light};`)
        darkDecls.push(`--ae-status-live: ${solved.dark};`)
      }
    }

    if (warningColor && applyLegacyColorVariable(
      root,
      warningColor,
      'warning',
      DEFAULT_COLORS.warning,
      'warning',
    )) {
      const solved = solveAccessibleBrandColors(warningColor)
      if (solved) {
        lightDecls.push(`--ae-status-warn: ${solved.light};`)
        darkDecls.push(`--ae-status-warn: ${solved.dark};`)
      }
    }

    if (dangerColor && applyLegacyColorVariable(
      root,
      dangerColor,
      'destructive',
      DEFAULT_COLORS.danger,
      'danger',
    )) {
      const solved = solveAccessibleBrandColors(dangerColor)
      if (solved) {
        lightDecls.push(
          `--ae-status-fault: ${solved.light};`,
          `--ae-status-fault-btn: ${solved.light};`,
          `--ae-status-fault-btn-fg: ${solved.lightFg};`,
        )
        darkDecls.push(
          `--ae-status-fault: ${solved.dark};`,
          `--ae-status-fault-btn: ${solved.light};`,
          `--ae-status-fault-btn-fg: ${solved.lightFg};`,
        )
      }
    }

    let brandStyleElement = document.getElementById(BRAND_OVERRIDE_STYLE_ID) as HTMLStyleElement | null
    if (lightDecls.length > 0 || darkDecls.length > 0) {
      if (!brandStyleElement) {
        brandStyleElement = document.createElement('style')
        brandStyleElement.id = BRAND_OVERRIDE_STYLE_ID
        document.head.appendChild(brandStyleElement)
      }
      brandStyleElement.textContent = `:root { ${lightDecls.join(' ')} }\n.dark { ${darkDecls.join(' ')} }`
    } else if (brandStyleElement) {
      brandStyleElement.remove()
    }

    // Apply sanitized custom CSS
    let styleElement = document.getElementById(CUSTOM_CSS_STYLE_ID) as HTMLStyleElement | null
    const sanitizedCss = customCss ? sanitizeCustomCss(customCss) : ''

    if (sanitizedCss) {
      if (!styleElement) {
        styleElement = document.createElement('style')
        styleElement.id = CUSTOM_CSS_STYLE_ID
        document.head.appendChild(styleElement)
      }
      styleElement.textContent = sanitizedCss
    } else if (styleElement) {
      styleElement.remove()
    }
  }, [branding, isReady])

  return null
}
