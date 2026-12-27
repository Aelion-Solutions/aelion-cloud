'use client'

import { useEffect } from 'react'
import { useRuntimeSettingsStore, useBrandingSettings } from '@/stores/runtime-settings'
import {
  DEFAULT_COLORS,
  isDefaultColor,
  solveAccessibleBrandColors,
} from '@/lib/color-utils'
import { sanitizeCustomCss } from '@/lib/sanitize-css'

const BRAND_OVERRIDE_STYLE_ID = 'aelion-vantage-branding'
const CUSTOM_CSS_STYLE_ID = 'aelion-custom-css'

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

    const lightDecls: string[] = []
    const darkDecls: string[] = []

    if (primaryColor && !isDefaultColor(primaryColor, DEFAULT_COLORS.primary, 'primary')) {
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

    if (accentColor && !isDefaultColor(accentColor, DEFAULT_COLORS.accent, 'accent')) {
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

    if (successColor && !isDefaultColor(successColor, DEFAULT_COLORS.success, 'success')) {
      const solved = solveAccessibleBrandColors(successColor)
      if (solved) {
        lightDecls.push(`--ae-status-live: ${solved.light};`)
        darkDecls.push(`--ae-status-live: ${solved.dark};`)
      }
    }

    if (warningColor && !isDefaultColor(warningColor, DEFAULT_COLORS.warning, 'warning')) {
      const solved = solveAccessibleBrandColors(warningColor)
      if (solved) {
        lightDecls.push(`--ae-status-warn: ${solved.light};`)
        darkDecls.push(`--ae-status-warn: ${solved.dark};`)
      }
    }

    if (dangerColor && !isDefaultColor(dangerColor, DEFAULT_COLORS.danger, 'danger')) {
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
