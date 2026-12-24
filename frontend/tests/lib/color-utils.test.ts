import { describe, it, expect } from 'vitest'
import {
  generateColorCssVars,
  getContrastingForeground,
  getRelativeLuminance,
  hexToOklch,
  isDefaultColor,
  oklchToCss,
  shouldUseWhiteText,
} from '@/lib/color-utils'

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
})
