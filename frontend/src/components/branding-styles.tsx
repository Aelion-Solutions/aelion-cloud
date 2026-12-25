'use client'

import { useEffect } from 'react'
import { useRuntimeSettingsStore, useBrandingSettings } from '@/stores/runtime-settings'
import { 
  hexToOklch, 
  oklchToCss, 
  getContrastingForeground,
  DEFAULT_COLORS,
  isDefaultColor 
} from '@/lib/color-utils'
import { sanitizeCustomCss } from '@/lib/sanitize-css'

/**
 * Apply a color to CSS variables with automatic foreground calculation
 */
function applyColorVariable(
  root: HTMLElement,
  hex: string,
  varName: string,
  defaultHex: string,
  alsoApplyTo?: string[]
) {
  // Skip if it's the default color
  if (isDefaultColor(hex, defaultHex)) return
  
  const oklch = hexToOklch(hex)
  if (!oklch) return
  
  const main = oklchToCss(oklch)
  const foreground = getContrastingForeground(oklch)
  
  root.style.setProperty(`--${varName}`, main)
  root.style.setProperty(`--${varName}-foreground`, foreground)
  
  // Also apply to additional variables if specified
  if (alsoApplyTo) {
    for (const alias of alsoApplyTo) {
      root.style.setProperty(`--${alias}`, main)
      root.style.setProperty(`--${alias}-foreground`, foreground)
    }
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
      customCss 
    } = branding
    
    const root = document.documentElement
    
    // Apply primary color (also affects ring and sidebar-primary)
    if (primaryColor) {
      applyColorVariable(
        root, 
        primaryColor, 
        'primary', 
        DEFAULT_COLORS.primary,
        ['sidebar-primary', 'ring', 'sidebar-ring']
      )
    }
    
    // Apply accent color
    if (accentColor) {
      applyColorVariable(
        root, 
        accentColor, 
        'accent', 
        DEFAULT_COLORS.accent,
        ['sidebar-accent']
      )
    }
    
    // Apply success color (used for positive actions, online status)
    if (successColor) {
      const oklch = hexToOklch(successColor)
      if (oklch && !isDefaultColor(successColor, DEFAULT_COLORS.success)) {
        root.style.setProperty('--success', oklchToCss(oklch))
        root.style.setProperty('--success-foreground', getContrastingForeground(oklch))
      }
    }
    
    // Apply warning color
    if (warningColor) {
      const oklch = hexToOklch(warningColor)
      if (oklch && !isDefaultColor(warningColor, DEFAULT_COLORS.warning)) {
        root.style.setProperty('--warning', oklchToCss(oklch))
        root.style.setProperty('--warning-foreground', getContrastingForeground(oklch))
      }
    }
    
    // Apply danger/destructive color
    if (dangerColor) {
      const oklch = hexToOklch(dangerColor)
      if (oklch && !isDefaultColor(dangerColor, DEFAULT_COLORS.danger)) {
        root.style.setProperty('--destructive', oklchToCss(oklch))
        root.style.setProperty('--destructive-foreground', getContrastingForeground(oklch))
      }
    }
    
    // Apply sanitized custom CSS
    const styleId = 'aelion-custom-css'
    let styleElement = document.getElementById(styleId) as HTMLStyleElement | null
    const sanitizedCss = customCss ? sanitizeCustomCss(customCss) : ''
    
    if (sanitizedCss) {
      if (!styleElement) {
        styleElement = document.createElement('style')
        styleElement.id = styleId
        document.head.appendChild(styleElement)
      }
      styleElement.textContent = sanitizedCss
    } else if (styleElement) {
      styleElement.remove()
    }
    
    // Cleanup function - optional since we want styles to persist
    return () => {
      // Don't remove custom css on unmount - it should persist
    }
  }, [branding, isReady])
  
  return null
}
