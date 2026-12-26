import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import {
  contrastRatio,
  hexToRgb,
  rgbToHex,
  type RgbColor,
} from '@/lib/color-utils'

const TOKENS_CSS_PATH = path.resolve(import.meta.dirname, '../../src/ui/tokens.css')
const VANTAGE_CSS_PATH = path.resolve(import.meta.dirname, '../../src/ui/vantage.css')

const tokensCss = fs.readFileSync(TOKENS_CSS_PATH, 'utf8')
const vantageCss = fs.readFileSync(VANTAGE_CSS_PATH, 'utf8')

type TokenMap = Record<string, string>

function extractDeclarations(blockBody: string): TokenMap {
  const result: TokenMap = {}
  const declRegex = /(--ae-[a-z0-9-]+)\s*:\s*([^;]+);/gi
  let match: RegExpExecArray | null
  while ((match = declRegex.exec(blockBody)) !== null) {
    result[match[1]] = match[2].trim()
  }
  return result
}

function extractMatchingBlock(source: string, headerPattern: RegExp): string {
  const match = headerPattern.exec(source)
  if (!match) {
    throw new Error(`Could not locate CSS block matching ${headerPattern}`)
  }
  const openBraceIndex = source.indexOf('{', match.index)
  let depth = 0
  for (let i = openBraceIndex; i < source.length; i++) {
    if (source[i] === '{') depth++
    else if (source[i] === '}') {
      depth--
      if (depth === 0) {
        return source.slice(openBraceIndex + 1, i)
      }
    }
  }
  throw new Error(`Unbalanced braces for ${headerPattern}`)
}

function parseColorValue(value: string, backdropHex?: string): string {
  if (value.startsWith('#')) return value

  const rgbaMatch = /^rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*(?:,\s*([0-9.]+)\s*)?\)$/i.exec(
    value,
  )
  if (!rgbaMatch) {
    throw new Error(`Unsupported color token format: ${value}`)
  }

  const fg: RgbColor = {
    r: Number.parseInt(rgbaMatch[1], 10),
    g: Number.parseInt(rgbaMatch[2], 10),
    b: Number.parseInt(rgbaMatch[3], 10),
  }
  const alpha = rgbaMatch[4] !== undefined ? Number.parseFloat(rgbaMatch[4]) : 1
  if (alpha >= 1 || !backdropHex) {
    return rgbToHex(fg)
  }

  const bg = hexToRgb(backdropHex)
  if (!bg) {
    throw new Error(`Invalid backdrop hex: ${backdropHex}`)
  }
  return rgbToHex({
    r: fg.r * alpha + bg.r * (1 - alpha),
    g: fg.g * alpha + bg.g * (1 - alpha),
    b: fg.b * alpha + bg.b * (1 - alpha),
  })
}

const lightBlock = extractMatchingBlock(tokensCss, /^:root\s*\{/m)
const darkBlock = extractMatchingBlock(tokensCss, /^\.dark\s*\{/m)
const highContrastBlock = extractMatchingBlock(tokensCss, /@media\s*\(prefers-contrast:\s*more\)\s*\{/)
const hcLightBlock = extractMatchingBlock(highContrastBlock, /:root\s*\{/)
const hcDarkBlock = extractMatchingBlock(highContrastBlock, /\.dark\s*\{/)

const lightTokens: TokenMap = extractDeclarations(lightBlock)
const darkTokens: TokenMap = { ...lightTokens, ...extractDeclarations(darkBlock) }
const hcLightTokens: TokenMap = { ...lightTokens, ...extractDeclarations(hcLightBlock) }
const hcDarkTokens: TokenMap = { ...darkTokens, ...extractDeclarations(hcDarkBlock) }

interface ContrastAssertion {
  label: string
  fg: string
  bg: string
  minRatio: number
}

function buildThemeAssertions(
  themeName: string,
  tokens: TokenMap,
  highContrast: boolean,
): ContrastAssertion[] {
  const assertions: ContrastAssertion[] = []

  const surfaces: Array<{ name: string; hex: string }> = [
    { name: 'recessed', hex: parseColorValue(tokens['--ae-bg-recessed']) },
    { name: 'canvas', hex: parseColorValue(tokens['--ae-bg-canvas']) },
    { name: 'surface', hex: parseColorValue(tokens['--ae-bg-surface']) },
    { name: 'elevated', hex: parseColorValue(tokens['--ae-bg-elevated']) },
    { name: 'overlay', hex: parseColorValue(tokens['--ae-bg-overlay']) },
    {
      name: 'chrome@canvas',
      hex: parseColorValue(tokens['--ae-bg-chrome'], parseColorValue(tokens['--ae-bg-canvas'])),
    },
    {
      name: 'chrome@surface',
      hex: parseColorValue(tokens['--ae-bg-chrome'], parseColorValue(tokens['--ae-bg-surface'])),
    },
  ]

  // 1. Primary text (>= 7.0:1 everywhere)
  for (const s of surfaces) {
    assertions.push({
      label: `${themeName} text-primary / ${s.name}`,
      fg: tokens['--ae-text-primary'],
      bg: s.hex,
      minRatio: 7.0,
    })
  }

  // 2. Secondary text (>= 4.5:1 standard, >= 7.0:1 high-contrast)
  for (const s of surfaces) {
    assertions.push({
      label: `${themeName} text-secondary / ${s.name}`,
      fg: tokens['--ae-text-secondary'],
      bg: s.hex,
      minRatio: highContrast ? 7.0 : 4.5,
    })
  }

  // 3. Muted text (>= 4.5:1 standard, >= 7.0:1 high-contrast)
  for (const s of surfaces) {
    assertions.push({
      label: `${themeName} text-muted / ${s.name}`,
      fg: tokens['--ae-text-muted'],
      bg: s.hex,
      minRatio: highContrast ? 7.0 : 4.5,
    })
  }

  // 4. Control border (>= 3.0:1 standard, >= 4.5:1 high-contrast) across ALL surfaces
  for (const s of surfaces) {
    assertions.push({
      label: `${themeName} border-control / ${s.name}`,
      fg: tokens['--ae-border-control'],
      bg: s.hex,
      minRatio: highContrast ? 4.5 : 3.0,
    })
  }

  // 5. Accent & semantic inks on canvas, surface, elevated, overlay (>= 4.5:1 standard, >= 7.0:1 HC)
  const contentSurfaces = surfaces.filter((s) =>
    ['canvas', 'surface', 'elevated', 'overlay'].includes(s.name),
  )
  const semanticTokens = [
    '--ae-accent',
    '--ae-status-live',
    '--ae-status-warn',
    '--ae-status-fault',
    '--ae-status-active',
  ]
  for (const token of semanticTokens) {
    for (const s of contentSurfaces) {
      assertions.push({
        label: `${themeName} ${token} / ${s.name}`,
        fg: tokens[token],
        bg: s.hex,
        minRatio: highContrast ? 6.0 : 4.5,
      })
    }
  }

  // 6. Action buttons & soft tags
  assertions.push(
    {
      label: `${themeName} action-primary fg/bg`,
      fg: tokens['--ae-action-primary-fg'],
      bg: tokens['--ae-action-primary-bg'],
      minRatio: 7.0,
    },
    {
      label: `${themeName} accent fg/bg`,
      fg: tokens['--ae-accent-fg'],
      bg: tokens['--ae-accent'],
      minRatio: highContrast ? 7.0 : 4.5,
    },
    {
      label: `${themeName} fault-btn fg/bg`,
      fg: tokens['--ae-status-fault-btn-fg'],
      bg: tokens['--ae-status-fault-btn'],
      minRatio: 4.5,
    },
    {
      label: `${themeName} accent-soft fg/bg`,
      fg: tokens['--ae-accent-soft-fg'],
      bg: tokens['--ae-accent-soft'],
      minRatio: highContrast ? 7.0 : 4.5,
    },
    {
      label: `${themeName} live-soft fg/bg`,
      fg: tokens['--ae-status-live-soft-fg'],
      bg: tokens['--ae-status-live-soft'],
      minRatio: highContrast ? 7.0 : 4.5,
    },
    {
      label: `${themeName} warn-soft fg/bg`,
      fg: tokens['--ae-status-warn-soft-fg'],
      bg: tokens['--ae-status-warn-soft'],
      minRatio: highContrast ? 7.0 : 4.5,
    },
    {
      label: `${themeName} fault-soft fg/bg`,
      fg: tokens['--ae-status-fault-soft-fg'],
      bg: tokens['--ae-status-fault-soft'],
      minRatio: highContrast ? 7.0 : 4.5,
    },
    {
      label: `${themeName} active-soft fg/bg`,
      fg: tokens['--ae-status-active-soft-fg'],
      bg: tokens['--ae-status-active-soft'],
      minRatio: highContrast ? 7.0 : 4.5,
    },
  )

  return assertions
}

describe('Aelion Vantage token contract (WCAG 2.1, geometry, accessibility)', () => {
  it('passes all >=178 pairwise WCAG 2.1 contrast assertions across Light, Dark, HC Light, HC Dark, and Console Well', () => {
    const allAssertions: ContrastAssertion[] = [
      ...buildThemeAssertions('Light', lightTokens, false),
      ...buildThemeAssertions('Dark', darkTokens, false),
      ...buildThemeAssertions('HC-Light', hcLightTokens, true),
      ...buildThemeAssertions('HC-Dark', hcDarkTokens, true),
    ]

    // Console well (always obsidian #0D0E12 in Light/Dark, #000000 in HC)
    const consoleFgs = [
      '--ae-console-text',
      '--ae-console-ts',
      '--ae-console-info',
      '--ae-console-warn',
      '--ae-console-err',
      '--ae-console-ok',
    ]
    for (const fgToken of consoleFgs) {
      allAssertions.push({
        label: `Console ${fgToken} / #0D0E12`,
        fg: lightTokens[fgToken],
        bg: lightTokens['--ae-bg-console'],
        minRatio: 4.5,
      })
      allAssertions.push({
        label: `HC Console ${fgToken} / #000000`,
        fg: lightTokens[fgToken],
        bg: hcDarkTokens['--ae-bg-console'],
        minRatio: 6.0,
      })
    }

    // Verify we test at least 178 pairwise combinations
    expect(allAssertions.length).toBeGreaterThanOrEqual(178)

    const failures: string[] = []
    for (const item of allAssertions) {
      const ratio = contrastRatio(item.fg, item.bg)
      if (ratio === null || ratio < item.minRatio) {
        failures.push(
          `${item.label}: got ${ratio?.toFixed(2) ?? 'null'}:1 (required >= ${item.minRatio}:1) [${item.fg} on ${item.bg}]`,
        )
      }
    }

    expect(failures).toEqual([])
  })

  it('enforces honest nested radius math and canonical 4px spacing grid', () => {
    const px = (token: string) => Number.parseInt(lightTokens[token], 10)

    expect(px('--ae-radius-lg')).toBe(16)
    expect(px('--ae-radius-md')).toBe(12)
    expect(px('--ae-radius-seg')).toBe(10)
    expect(px('--ae-radius-sm')).toBe(6)
    expect(px('--ae-radius-xs')).toBe(4)
    expect(px('--ae-radius-full')).toBe(9999)

    // Segmented tray (10px outer - 4px padding = 6px inner active item)
    expect(px('--ae-radius-seg') - px('--ae-space-1')).toBe(px('--ae-radius-sm'))

    // Every spacing token is a strict 4px multiple
    for (const [key, val] of Object.entries(lightTokens)) {
      if (key.startsWith('--ae-space-')) {
        expect(Number.parseInt(val, 10) % 4).toBe(0)
      }
    }
  })

  it('locks Quarantined Aelion Iris brand tokens and permanently obsidian console well', () => {
    expect(lightTokens['--ae-accent']).toBe('#5835C4')
    expect(darkTokens['--ae-accent']).toBe('#A98FFF')
    expect(hcLightTokens['--ae-accent']).toBe('#4120A3')
    expect(hcDarkTokens['--ae-accent']).toBe('#C4B3FF')

    expect(lightTokens['--ae-action-primary-bg']).toBe('#181A20')
    expect(darkTokens['--ae-action-primary-bg']).toBe('#EDEFF4')

    expect(lightTokens['--ae-bg-console']).toBe('#0D0E12')
    expect(darkTokens['--ae-bg-console']).toBe('#0D0E12')
  })

  it('defines motion curve, durations, and rem-based type scale including 13px/20px console log', () => {
    expect(lightTokens['--ae-ease']).toBe('cubic-bezier(0.22, 1, 0.36, 1)')
    expect(lightTokens['--ae-duration-fast']).toBe('140ms')
    expect(lightTokens['--ae-duration-base']).toBe('200ms')
    expect(lightTokens['--ae-duration-slow']).toBe('320ms')

    expect(lightTokens['--ae-type-console']).toBe('0.8125rem')
    expect(lightTokens['--ae-leading-console']).toBe('1.25rem')
    expect(lightTokens['--ae-type-body-mobile']).toBe('0.9375rem')
    expect(lightTokens['--ae-font-sans']).toContain('IBM Plex Sans')
    expect(lightTokens['--ae-font-mono']).toContain('IBM Plex Mono')
  })

  it('enforces precision rounded-cap Sightline (zero clip-path chamfers) and all accessibility media queries in vantage.css', () => {
    // Reject all diagonal clip-path polygon chamfers per user visual review
    expect(vantageCss).not.toMatch(/clip-path\s*:\s*polygon/i)

    // Precision inset rounded-cap horizontal (16x2) and vertical (2x14) Sightline rules
    expect(vantageCss).toMatch(/\.ae-sightline\s*\{[\s\S]*width:\s*16px;[\s\S]*height:\s*2px;[\s\S]*border-radius:\s*var\(--ae-radius-full\);/)
    expect(vantageCss).toMatch(/\.ae-sightline-vertical\s*\{[\s\S]*width:\s*2px;[\s\S]*height:\s*14px;[\s\S]*border-radius:\s*var\(--ae-radius-full\);/)

    // Pixelated PlayerHead + obsidian console well
    expect(vantageCss).toMatch(/\.ae-player-head\s*\{[\s\S]*image-rendering:\s*pixelated;/)
    expect(vantageCss).toMatch(/\.ae-console-well\s*\{[\s\S]*background-color:\s*var\(--ae-bg-console\);/)

    // Accessibility media queries
    expect(tokensCss).toContain('@media (prefers-contrast: more)')
    expect(tokensCss).toContain('@media (prefers-reduced-transparency: reduce)')
    expect(vantageCss).toContain('@media (prefers-reduced-transparency: reduce)')
    expect(vantageCss).toContain('@media (prefers-reduced-motion: reduce)')
    expect(vantageCss).toMatch(/@media\s*\(pointer:\s*coarse\)\s*\{[\s\S]*min-height:\s*44px;[\s\S]*min-width:\s*44px;/)

    // Universal focus-visible ring
    expect(vantageCss).toMatch(/:focus-visible\s*\{[\s\S]*outline:\s*var\(--ae-focus-width\)\s+solid\s+var\(--ae-accent\);[\s\S]*outline-offset:\s*var\(--ae-focus-offset\);/)
  })
})
