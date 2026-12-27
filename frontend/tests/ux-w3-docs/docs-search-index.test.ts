import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { DOCS_SEARCH_INDEX, searchDocs } from '@/app/docs/docs-search-index'

const FRONTEND_ROOT = path.resolve(import.meta.dirname, '..', '..')
const DOCS_DIR = path.join(FRONTEND_ROOT, 'src', 'app', 'docs')
const DOCS_COMPONENTS_DIR = path.join(FRONTEND_ROOT, 'src', 'components', 'docs')
const TOKENS_CSS = path.join(FRONTEND_ROOT, 'src', 'ui', 'tokens.css')
const VANTAGE_CSS = path.join(FRONTEND_ROOT, 'src', 'ui', 'vantage.css')
const GLOBALS_CSS = path.join(FRONTEND_ROOT, 'src', 'app', 'globals.css')
const LEGACY_STYLES_DIR = path.join(FRONTEND_ROOT, 'src', 'styles')

function collectFiles(dir: string, predicate: (name: string) => boolean): string[] {
  const results: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      results.push(...collectFiles(full, predicate))
    } else if (predicate(entry.name)) {
      results.push(full)
    }
  }
  return results
}

function filePathToDocsRoute(filePath: string): string {
  const relative = path.relative(DOCS_DIR, path.dirname(filePath)).replaceAll('\\', '/')
  return relative ? `/docs/${relative}` : '/docs'
}

describe('docs-search-index', () => {
  it('indexes every docs page route without duplicates or blank fields', () => {
    const pageFiles = collectFiles(DOCS_DIR, (name) => name === 'page.tsx')
    const diskRoutes = pageFiles.map(filePathToDocsRoute).sort()
    const indexedRoutes = DOCS_SEARCH_INDEX.map((entry) => entry.href)
    const uniqueRoutes = new Set(indexedRoutes)

    expect(uniqueRoutes.size).toBe(indexedRoutes.length)
    expect([...indexedRoutes].sort()).toEqual(diskRoutes)

    for (const entry of DOCS_SEARCH_INDEX) {
      expect(entry.title.trim().length).toBeGreaterThan(0)
      expect(entry.section.trim().length).toBeGreaterThan(0)
      expect(entry.description.trim().length).toBeGreaterThan(0)
      expect(entry.keywords.length).toBeGreaterThan(0)
    }
  })

  it('returns an empty list for empty or whitespace-only queries', () => {
    expect(searchDocs('')).toEqual([])
    expect(searchDocs('   \t\n  ')).toEqual([])
  })

  it('matches routes by title, keyword, section, description, and href case-insensitively', () => {
    const dockerResults = searchDocs('Docker')
    expect(dockerResults.some((item) => item.href === '/docs/deployment/docker')).toBe(true)

    const keywordResults = searchDocs('ed25519')
    expect(keywordResults[0]?.href).toBe('/docs/deployment/upgrading')

    const sectionResults = searchDocs('Hypervisors')
    expect(sectionResults.some((item) => item.href === '/docs/hypervisors/proxmox')).toBe(true)

    const descResults = searchDocs('Aikar')
    expect(descResults.some((item) => item.href === '/docs/performance')).toBe(true)

    const hrefResults = searchDocs('/docs/setup/urls')
    expect(hrefResults[0]?.href).toBe('/docs/setup/urls')

    expect(searchDocs('avatar')[0]?.href).toBe('/docs/players')
    expect(searchDocs('template variables')[0]?.href).toBe('/docs/templates')
    expect(searchDocs('proxy registration')[0]?.href).toBe('/docs/groups')
    expect(searchDocs('graceful_restart')[0]?.href).toBe('/docs/schedules')
    expect(searchDocs('leader lock').some((item) => item.href === '/docs/schedules')).toBe(true)
    expect(searchDocs('aecli')[0]?.href).toBe('/docs/cli')
    expect(searchDocs('claude desktop')[0]?.href).toBe('/docs/mcp')
  })

  it('ranks exact and prefix title matches ahead of incidental matches', () => {
    const results = searchDocs('Security')
    expect(results[0]?.href).toBe('/docs/security')
    expect(results.some((item) => item.href === '/docs/setup/security')).toBe(true)
  })

  it('requires every token in a multi-word query to match and returns empty when none match', () => {
    const multiResults = searchDocs('daemon rotate-keys')
    expect(multiResults.map((item) => item.href)).toContain('/docs/nodes/daemon')
    expect(multiResults.length).toBeLessThan(DOCS_SEARCH_INDEX.length)

    expect(searchDocs('xyzzynonexistentdocquery123')).toEqual([])
    expect(searchDocs('docker xyzzynonexistent')).toEqual([])
  })
})

describe('docs Aelion Vantage compliance guards', () => {
  it('contains zero hardcoded Tailwind palette hues, font-bold, uppercase tracking-wide, or legacy UI imports across app/docs and components/docs', () => {
    const tsxFiles = [
      ...collectFiles(DOCS_DIR, (name) => name.endsWith('.tsx')),
      ...collectFiles(DOCS_COMPONENTS_DIR, (name) => name.endsWith('.tsx')),
    ]
    const forbiddenPattern =
      /\b(?:bg|text|border)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-(?:50|100|200|300|400|500|600|700|800|900|950)\b|\btext-white\b|\bfont-bold\b|\buppercase\b|\btracking-wide\b|\btransition-all\b|@\/components\/(?:ui|shell|overview)\b/
    const offenders: string[] = []

    for (const file of tsxFiles) {
      const content = fs.readFileSync(file, 'utf8')
      const match = forbiddenPattern.exec(content)
      if (match) {
        offenders.push(`${path.relative(FRONTEND_ROOT, file)}: ${match[0]}`)
      }
    }

    expect(offenders).toEqual([])
  })

  it('enforces purged legacy SCSS directory and canonical --ae-* Vantage token stylesheets', () => {
    expect(fs.existsSync(LEGACY_STYLES_DIR)).toBe(false)

    const tokens = fs.readFileSync(TOKENS_CSS, 'utf8')
    const vantage = fs.readFileSync(VANTAGE_CSS, 'utf8')
    const globals = fs.readFileSync(GLOBALS_CSS, 'utf8')

    expect(tokens).toContain('--ae-bg-canvas:')
    expect(tokens).toContain('--ae-bg-surface:')
    expect(tokens).toContain('--ae-bg-console:')
    expect(tokens).toContain('--ae-border-subtle:')
    expect(vantage).toContain('.ae-sightline')
    expect(vantage).toContain('.ae-status-line')
    expect(globals).toContain('.ae-shiki-token')
    expect(globals).not.toContain('var(--background)')
    expect(globals).not.toContain('var(--card)')
    expect(globals).not.toContain('styles/')

    const openapiViewer = fs.readFileSync(
      path.join(DOCS_COMPONENTS_DIR, 'openapi-viewer.tsx'),
      'utf8',
    )
    expect(openapiViewer).toContain('--scalar-background-1: var(--ae-bg-surface)')
    expect(openapiViewer).toContain('--scalar-color-accent: var(--ae-accent)')
    expect(openapiViewer).toContain('--scalar-font-code: var(--ae-font-mono)')
  })
})
