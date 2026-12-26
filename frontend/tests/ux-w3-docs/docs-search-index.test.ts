import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { DOCS_SEARCH_INDEX, searchDocs } from '@/app/docs/docs-search-index'

const FRONTEND_ROOT = path.resolve(import.meta.dirname, '..', '..')
const DOCS_DIR = path.join(FRONTEND_ROOT, 'src', 'app', 'docs')
const DOCS_SCSS = path.join(FRONTEND_ROOT, 'src', 'styles', '_docs.scss')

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

describe('docs semantic theme parity guards', () => {
  it('contains zero hardcoded dark slate/zinc/text-white Tailwind classes across app/docs', () => {
    const tsxFiles = collectFiles(DOCS_DIR, (name) => name.endsWith('.tsx'))
    const forbiddenPattern =
      /\b(?:bg|text|border)-(?:slate|zinc)-(?:50|100|200|300|400|500|600|700|800|900|950)\b|\btext-white\b/
    const offenders: string[] = []

    for (const file of tsxFiles) {
      const content = fs.readFileSync(file, 'utf8')
      const match = forbiddenPattern.exec(content)
      if (match) {
        offenders.push(`${path.relative(DOCS_DIR, file)}: ${match[0]}`)
      }
    }

    expect(offenders).toEqual([])
  })

  it('tokenizes _docs.scss against semantic CSS theme variables with no hardcoded rgb/white colors', () => {
    const scss = fs.readFileSync(DOCS_SCSS, 'utf8')

    expect(scss).toContain('var(--background)')
    expect(scss).toContain('var(--card)')
    expect(scss).toContain('var(--foreground)')
    expect(scss).toContain('var(--muted-foreground)')
    expect(scss).toContain('var(--border)')
    expect(scss).not.toMatch(/rgb\s*\(/)
    expect(scss).not.toContain('#fff')
  })
})
