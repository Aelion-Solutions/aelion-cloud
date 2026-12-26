import * as React from 'react'
import { afterEach, describe, expect, it } from 'vitest'
import { act, render } from '@testing-library/react'
import {
  DEFAULT_COLORS,
  LEGACY_DEFAULT_COLORS,
  VANTAGE_DARK_SURFACES,
  VANTAGE_LIGHT_SURFACES,
  bestWcagForeground,
  contrastRatio,
  generateColorCssVars,
  getContrastingForeground,
  getRelativeLuminance,
  hexRelativeLuminance,
  hexToOklch,
  hexToRgb,
  isDefaultColor,
  isLegacyDefaultColor,
  normalizeHex,
  oklchToCss,
  rgbToHex,
  shouldUseWhiteText,
  solveAccessibleBrandColors,
  srgbRelativeLuminance,
} from '@/lib/color-utils'
import { BrandingStyles } from '@/components/branding-styles'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'

describe('color-utils', () => {
  it('converts 3-char and 6-char hex values to OKLCH and rejects invalid inputs', () => {
    expect(hexToOklch('#fff')).toMatchObject({ l: 1, c: 0 })
    expect(hexToOklch('000000')).toMatchObject({ l: 0, c: 0 })

    const blue = hexToOklch('#3b82f6')
    expect(blue).not.toBeNull()
    expect(blue!.l).toBeGreaterThan(0.5)
    expect(blue!.h).toBeGreaterThan(200)

    const red = hexToOklch('#ef4444')
    expect(red).not.toBeNull()
    expect(red!.h).toBeGreaterThanOrEqual(0)

    expect(hexToOklch('#12')).toBeNull()
    expect(hexToOklch('#zzzzzz')).toBeNull()
  })

  it('formats OKLCH CSS string, luminance, and contrasting foreground across hues', () => {
    const dark = { l: 0.3, c: 0.1, h: 250 }
    const brightYellow = { l: 0.85, c: 0.15, h: 65 }
    const midGreen = { l: 0.7, c: 0.15, h: 140 }

    expect(oklchToCss(dark)).toBe('oklch(0.3 0.1 250)')
    expect(getRelativeLuminance(dark)).toBe(0.3)

    expect(shouldUseWhiteText(dark)).toBe(true)
    expect(shouldUseWhiteText(brightYellow)).toBe(false)
    expect(shouldUseWhiteText(midGreen)).toBe(true)

    expect(getContrastingForeground(dark)).toBe('oklch(0.98 0 0)')
    expect(getContrastingForeground(brightYellow)).toBe('oklch(0.15 0.01 0)')
  })

  it('compares default colors case-insensitively and generates CSS variables', () => {
    expect(isDefaultColor('#3B82F6', '#3b82f6')).toBe(true)
    expect(isDefaultColor('#000000', '#ffffff')).toBe(false)

    expect(generateColorCssVars('invalid', 'primary')).toBeNull()
    const vars = generateColorCssVars('#1e293b', 'primary')
    expect(vars).not.toBeNull()
    expect(vars!['--primary']).toMatch(/^oklch\(/)
    expect(vars!['--primary-foreground']).toBe('oklch(0.98 0 0)')
  })

  it('computes exact WCAG 2.1 sRGB luminance, contrast ratios, and RGB hex round-trips', () => {
    expect(normalizeHex(' #AbC ')).toBe('#aabbcc')
    expect(normalizeHex('xyz')).toBeNull()
    expect(hexToRgb('#5835C4')).toEqual({ r: 88, g: 53, b: 196 })
    expect(rgbToHex({ r: 88, g: 53, b: 196 })).toBe('#5835C4')

    expect(srgbRelativeLuminance({ r: 0, g: 0, b: 0 })).toBe(0)
    expect(srgbRelativeLuminance({ r: 255, g: 255, b: 255 })).toBe(1)
    expect(hexRelativeLuminance('invalid')).toBeNull()

    expect(contrastRatio('#FFFFFF', '#000000')).toBeCloseTo(21, 2)
    expect(contrastRatio('#5835C4', '#FFFFFF')).toBeGreaterThan(7.5)
    expect(contrastRatio('#A98FFF', '#181B22')).toBeGreaterThan(6.5)
    expect(contrastRatio('xyz', '#FFFFFF')).toBeNull()

    expect(bestWcagForeground('#181A20')).toBe('#FFFFFF')
    expect(bestWcagForeground('#EDEFF4')).toBe('#111318')
  })

  it('recognizes LEGACY_DEFAULT_COLORS so upgrades do not clobber Aelion Vantage', () => {
    for (const legacyBlue of LEGACY_DEFAULT_COLORS.primary) {
      expect(isLegacyDefaultColor(legacyBlue, 'primary')).toBe(true)
      expect(isDefaultColor(legacyBlue, DEFAULT_COLORS.primary, 'primary')).toBe(true)
    }
    expect(isLegacyDefaultColor('#8b5cf6', 'accent')).toBe(true)
    expect(isLegacyDefaultColor('#7c3aed')).toBe(true)
    expect(isLegacyDefaultColor('#0F6B73')).toBe(false)
    expect(isLegacyDefaultColor('not-a-hex')).toBe(false)
    expect(isDefaultColor('#0F6B73', DEFAULT_COLORS.accent, 'accent')).toBe(false)
  })

  it('solves Light and Dark brand color variants to guarantee >=4.5:1 WCAG contrast on every Vantage surface', () => {
    expect(solveAccessibleBrandColors('invalid')).toBeNull()

    const challengingBrandColors = [
      '#FFEB3B', // neon yellow (too bright for Light)
      '#101820', // near-black navy (too dark for Dark)
      '#B8A9FF', // pastel lavender (too bright for Light)
      '#3B1E70', // deep indigo (too dark for Dark)
      '#0F6B73', // already accessible teal on Light, needs lift on Dark
    ]

    for (const hex of challengingBrandColors) {
      const solved = solveAccessibleBrandColors(hex)
      expect(solved).not.toBeNull()
      for (const lightSurface of VANTAGE_LIGHT_SURFACES) {
        expect(contrastRatio(solved!.light, lightSurface)!).toBeGreaterThanOrEqual(4.5)
      }
      for (const darkSurface of VANTAGE_DARK_SURFACES) {
        expect(contrastRatio(solved!.dark, darkSurface)!).toBeGreaterThanOrEqual(4.5)
      }
      expect(contrastRatio(solved!.light, solved!.lightFg)!).toBeGreaterThanOrEqual(4.5)
      expect(contrastRatio(solved!.dark, solved!.darkFg)!).toBeGreaterThanOrEqual(4.5)
    }
  })
})

describe('BrandingStyles safe-upgrade guard and WCAG override injection', () => {
  afterEach(() => {
    document.getElementById('aelion-vantage-branding')?.remove()
    document.getElementById('aelion-custom-css')?.remove()
    document.documentElement.removeAttribute('style')
  })

  it('treats legacy DB defaults (#3b82f6 / #8b5cf6) as uncustomized and leaves Vantage tokens untouched', () => {
    const base = useRuntimeSettingsStore.getState().settings
    useRuntimeSettingsStore.setState({
      isReady: true,
      settings: {
        ...base,
        branding: {
          ...base.branding,
          primaryColor: '#3b82f6',
          accentColor: '#8b5cf6',
          successColor: '#22c55e',
          warningColor: '#f59e0b',
          dangerColor: '#ef4444',
          customCss: '',
        },
      },
    })

    render(React.createElement(BrandingStyles))
    expect(document.getElementById('aelion-vantage-branding')).toBeNull()
    expect(document.documentElement.style.getPropertyValue('--primary')).toBe('')
    expect(document.documentElement.style.getPropertyValue('--accent')).toBe('')
  })

  it('injects WCAG-solved Light and Dark --ae-* overrides when an admin configures custom brand colors', () => {
    const base = useRuntimeSettingsStore.getState().settings
    useRuntimeSettingsStore.setState({
      isReady: true,
      settings: {
        ...base,
        branding: {
          ...base.branding,
          primaryColor: '#0F6B73',
          accentColor: '#FFEB3B',
          successColor: '#1E8449',
          warningColor: '#C27803',
          dangerColor: '#B91C1C',
          customCss: '',
        },
      },
    })

    const { rerender } = render(React.createElement(BrandingStyles))
    const styleEl = document.getElementById('aelion-vantage-branding')
    expect(styleEl).not.toBeNull()
    expect(styleEl?.textContent).toContain(':root {')
    expect(styleEl?.textContent).toContain('.dark {')
    expect(styleEl?.textContent).toContain('--ae-accent:')
    expect(styleEl?.textContent).toContain('--ae-action-primary-bg:')

    // Reset back to Vantage defaults -> removes override stylesheet cleanly
    act(() => {
      const curr = useRuntimeSettingsStore.getState().settings
      useRuntimeSettingsStore.setState({
        settings: {
          ...curr,
          branding: {
            ...curr.branding,
            primaryColor: DEFAULT_COLORS.primary,
            accentColor: DEFAULT_COLORS.accent,
            successColor: DEFAULT_COLORS.success,
            warningColor: DEFAULT_COLORS.warning,
            dangerColor: DEFAULT_COLORS.danger,
          },
        },
      })
    })
    rerender(React.createElement(BrandingStyles))
    expect(document.getElementById('aelion-vantage-branding')).toBeNull()
  })
})
