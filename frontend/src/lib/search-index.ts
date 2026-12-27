/**
 * Lightweight, zero-dependency local BM25 + weighted prefix-token search index.
 *
 * Designed for air-gapped client-side search in the Command Palette (`⌘K`) and
 * built-in documentation (`/docs`):
 * - Linear O(n) tokenization on whitespace, punctuation, hyphens, underscores,
 *   slashes, dots, and camelCase transitions (no backtracking regexes).
 * - Field weighting: title (3x), subtitle/group/category (1.5x), keywords (1x).
 * - Strict exact/prefix word-token matching for short tokens (< 4 chars) so
 *   scattered subsequence false positives (e.g. "tog" matching "chill") never occur.
 * - Bounded linear O(n) edit-distance-1 typo tolerance for tokens >= 4 chars.
 */

export interface SearchDocument<T = unknown> {
  id: string
  item: T
  title: string
  subtitle?: string
  keywords?: readonly string[] | string
}

export interface SearchHit<T = unknown> {
  id: string
  item: T
  score: number
}

export interface SearchIndex<T = unknown> {
  search: (query: string) => SearchHit<T>[]
  searchItems: (query: string) => T[]
}

const TITLE_WEIGHT = 3.0
const SUBTITLE_WEIGHT = 1.5
const KEYWORDS_WEIGHT = 1.0

const BM25_K1 = 1.2
const BM25_B = 0.5

const MATCH_EXACT = 1.0
const MATCH_PREFIX = 0.85
const MATCH_CONTAINS = 0.55
const MATCH_TYPO = 0.45

const MIN_FUZZY_LENGTH = 4

function isAsciiDigit(code: number): boolean {
  return code >= 48 && code <= 57
}

function isAsciiUpper(code: number): boolean {
  return code >= 65 && code <= 90
}

function isAsciiLower(code: number): boolean {
  return code >= 97 && code <= 122
}

function isTokenChar(code: number): boolean {
  if (isAsciiLower(code) || isAsciiUpper(code) || isAsciiDigit(code)) {
    return true
  }
  // Allow non-ASCII letters/digits (e.g. accented characters) while splitting on punctuation/spaces
  return code > 127
}

/**
 * Pure linear O(n) tokenizer splitting on whitespace, punctuation, hyphens,
 * underscores, dots, slashes, and camelCase boundaries.
 *
 * Examples:
 * - "lobby-eu-01" -> ["lobby", "eu", "01"]
 * - "ToggleTheme" -> ["toggle", "theme"]
 * - "HTTPServer"  -> ["http", "server"]
 */
export function tokenize(input: string): string[] {
  const tokens: string[] = []
  const len = input.length
  let start = -1

  for (let i = 0; i < len; i++) {
    const code = input.charCodeAt(i)
    if (!isTokenChar(code)) {
      if (start !== -1) {
        tokens.push(input.slice(start, i).toLowerCase())
        start = -1
      }
      continue
    }

    if (start === -1) {
      start = i
      continue
    }

    const prevCode = input.charCodeAt(i - 1)
    const nextCode = i + 1 < len ? input.charCodeAt(i + 1) : 0

    // camelCase split: lowercase/digit -> Uppercase (e.g. toggleTheme, v2Api)
    const lowerToUpper = (isAsciiLower(prevCode) || isAsciiDigit(prevCode)) && isAsciiUpper(code)
    // Acronym boundary: Uppercase -> Uppercase followed by lowercase (e.g. HTTPServer -> HTTP, Server)
    const acronymSplit = isAsciiUpper(prevCode) && isAsciiUpper(code) && isAsciiLower(nextCode)

    if (lowerToUpper || acronymSplit) {
      tokens.push(input.slice(start, i).toLowerCase())
      start = i
    }
  }

  if (start !== -1) {
    tokens.push(input.slice(start).toLowerCase())
  }

  return tokens
}

/**
 * Pure O(n) linear check for edit distance <= 1 (single substitution,
 * single insertion/deletion, or single adjacent transposition).
 */
export function isWithinEditDistanceOne(a: string, b: string): boolean {
  if (a === b) return true
  const lenA = a.length
  const lenB = b.length
  const diff = lenA - lenB
  if (diff > 1 || diff < -1) return false

  if (lenA === lenB) {
    let i = 0
    while (i < lenA && a.charCodeAt(i) === b.charCodeAt(i)) {
      i++
    }
    // Check adjacent transposition
    if (
      i + 1 < lenA &&
      a.charCodeAt(i) === b.charCodeAt(i + 1) &&
      a.charCodeAt(i + 1) === b.charCodeAt(i)
    ) {
      for (let j = i + 2; j < lenA; j++) {
        if (a.charCodeAt(j) !== b.charCodeAt(j)) return false
      }
      return true
    }
    // Check single substitution
    for (let j = i + 1; j < lenA; j++) {
      if (a.charCodeAt(j) !== b.charCodeAt(j)) return false
    }
    return true
  }

  // Insertion / deletion: make `shorter` the shorter string
  const shorter = lenA < lenB ? a : b
  const longer = lenA < lenB ? b : a
  let i = 0
  let j = 0
  let skipped = false
  while (i < shorter.length && j < longer.length) {
    if (shorter.charCodeAt(i) === longer.charCodeAt(j)) {
      i++
      j++
    } else if (skipped) {
      return false
    } else {
      skipped = true
      j++
    }
  }
  return true
}

function scoreTokenAgainstTerm(queryToken: string, docToken: string): number {
  if (docToken === queryToken) {
    return MATCH_EXACT
  }
  if (docToken.startsWith(queryToken)) {
    // Reward closer prefix coverage (e.g. "tog" matching "toggle" > "together...")
    const coverage = queryToken.length / docToken.length
    return MATCH_PREFIX * (0.85 + 0.15 * coverage)
  }
  // Short queries (< 4 chars) strictly require exact or prefix word-token matches.
  if (queryToken.length < MIN_FUZZY_LENGTH) {
    return 0
  }
  if (docToken.includes(queryToken)) {
    return MATCH_CONTAINS
  }
  if (docToken.length >= MIN_FUZZY_LENGTH && isWithinEditDistanceOne(queryToken, docToken)) {
    return MATCH_TYPO
  }
  return 0
}

interface IndexedField {
  rawLower: string
  tokens: string[]
  rawItemsLower?: string[]
}

interface IndexedDoc<T> {
  id: string
  item: T
  order: number
  title: IndexedField
  subtitle: IndexedField
  keywords: IndexedField
}

function normalizeKeywords(keywords?: readonly string[] | string): {
  rawLower: string
  rawItemsLower: string[]
  tokens: string[]
} {
  if (!keywords) {
    return { rawLower: '', rawItemsLower: [], tokens: [] }
  }
  if (typeof keywords === 'string') {
    const trimmed = keywords.trim().toLowerCase()
    return {
      rawLower: trimmed,
      rawItemsLower: trimmed ? [trimmed] : [],
      tokens: tokenize(keywords),
    }
  }
  const rawItemsLower: string[] = []
  const tokens: string[] = []
  for (const kw of keywords) {
    const trimmed = kw.trim().toLowerCase()
    if (!trimmed) continue
    rawItemsLower.push(trimmed)
    const kwTokens = tokenize(kw)
    for (const token of kwTokens) {
      tokens.push(token)
    }
  }
  return {
    rawLower: rawItemsLower.join(' '),
    rawItemsLower,
    tokens,
  }
}

function computeFieldTokenScore(
  queryToken: string,
  field: IndexedField,
  avgFieldLen: number,
  fieldWeight: number,
  idf: number,
): number {
  const docTokens = field.tokens
  if (docTokens.length === 0) return 0

  let bestQuality = 0
  let weightedTf = 0

  for (const docToken of docTokens) {
    const quality = scoreTokenAgainstTerm(queryToken, docToken)
    if (quality > 0) {
      if (quality > bestQuality) {
        bestQuality = quality
      }
      weightedTf += quality
    }
  }

  if (bestQuality === 0) return 0

  const denom = weightedTf + BM25_K1 * (1 - BM25_B + BM25_B * (docTokens.length / avgFieldLen))
  const bm25Tf = (weightedTf * (BM25_K1 + 1)) / denom
  return fieldWeight * idf * bm25Tf * (0.5 + 0.5 * bestQuality)
}

/**
 * Create a pre-tokenized BM25 + weighted prefix-token search index.
 */
export function createSearchIndex<T>(documents: readonly SearchDocument<T>[]): SearchIndex<T> {
  const indexedDocs: IndexedDoc<T>[] = []
  const docFreq = new Map<string, number>()

  let totalTitleLen = 0
  let totalSubtitleLen = 0
  let totalKeywordsLen = 0

  for (let order = 0; order < documents.length; order++) {
    const doc = documents[order]!
    const titleRaw = doc.title.trim().toLowerCase()
    const titleTokens = tokenize(doc.title)
    const subtitleRaw = (doc.subtitle ?? '').trim().toLowerCase()
    const subtitleTokens = doc.subtitle ? tokenize(doc.subtitle) : []
    const kw = normalizeKeywords(doc.keywords)

    totalTitleLen += titleTokens.length
    totalSubtitleLen += subtitleTokens.length
    totalKeywordsLen += kw.tokens.length

    const uniqueTerms = new Set<string>()
    for (const t of titleTokens) uniqueTerms.add(t)
    for (const t of subtitleTokens) uniqueTerms.add(t)
    for (const t of kw.tokens) uniqueTerms.add(t)

    for (const term of uniqueTerms) {
      docFreq.set(term, (docFreq.get(term) ?? 0) + 1)
    }

    indexedDocs.push({
      id: doc.id,
      item: doc.item,
      order,
      title: { rawLower: titleRaw, tokens: titleTokens },
      subtitle: { rawLower: subtitleRaw, tokens: subtitleTokens },
      keywords: kw,
    })
  }

  const docCount = Math.max(1, indexedDocs.length)
  const avgTitleLen = Math.max(1, totalTitleLen / docCount)
  const avgSubtitleLen = Math.max(1, totalSubtitleLen / docCount)
  const avgKeywordsLen = Math.max(1, totalKeywordsLen / docCount)

  const getIdf = (queryToken: string): number => {
    const df = docFreq.get(queryToken) ?? 0
    return Math.log(1 + (docCount - df + 0.5) / (df + 0.5))
  }

  const search = (query: string): SearchHit<T>[] => {
    const rawQuery = query.trim().toLowerCase()
    if (!rawQuery) return []

    const queryTokens = tokenize(rawQuery)
    if (queryTokens.length === 0) return []

    const scored: Array<{ doc: IndexedDoc<T>; score: number }> = []

    for (const doc of indexedDocs) {
      let totalScore = 0
      let matchedAllTokens = true

      for (const qToken of queryTokens) {
        const idf = getIdf(qToken)
        const titleScore = computeFieldTokenScore(qToken, doc.title, avgTitleLen, TITLE_WEIGHT, idf)
        const subtitleScore = computeFieldTokenScore(
          qToken,
          doc.subtitle,
          avgSubtitleLen,
          SUBTITLE_WEIGHT,
          idf,
        )
        const keywordsScore = computeFieldTokenScore(
          qToken,
          doc.keywords,
          avgKeywordsLen,
          KEYWORDS_WEIGHT,
          idf,
        )

        const tokenScore = titleScore + subtitleScore + keywordsScore
        if (tokenScore <= 0) {
          matchedAllTokens = false
          break
        }
        totalScore += tokenScore
      }

      if (!matchedAllTokens) continue

      // Phrase-level precision boosts preserving title (3x) > subtitle (1.5x) > keywords (1x)
      if (doc.title.rawLower === rawQuery) {
        totalScore += 18
      } else if (doc.title.rawLower.startsWith(rawQuery)) {
        totalScore += 9
      } else if (rawQuery.length >= MIN_FUZZY_LENGTH && doc.title.rawLower.includes(rawQuery)) {
        totalScore += 4
      }

      if (doc.subtitle.rawLower === rawQuery) {
        totalScore += 9
      } else if (doc.subtitle.rawLower.startsWith(rawQuery)) {
        totalScore += 4.5
      } else if (rawQuery.length >= MIN_FUZZY_LENGTH && doc.subtitle.rawLower.includes(rawQuery)) {
        totalScore += 2
      }

      if (doc.keywords.rawItemsLower?.some((item) => item === rawQuery)) {
        totalScore += 3
      } else if (
        rawQuery.length >= MIN_FUZZY_LENGTH &&
        doc.keywords.rawItemsLower?.some((item) => item.startsWith(rawQuery))
      ) {
        totalScore += 1.5
      }

      scored.push({ doc, score: totalScore })
    }

    scored.sort((a, b) => {
      if (Math.abs(b.score - a.score) > 1e-9) {
        return b.score - a.score
      }
      return a.doc.order - b.doc.order
    })

    return scored.map(({ doc, score }) => ({
      id: doc.id,
      item: doc.item,
      score,
    }))
  }

  return {
    search,
    searchItems: (query: string) => search(query).map((hit) => hit.item),
  }
}

/**
 * Convenience helper for one-off indexed searches.
 */
export function searchIndexedItems<T>(
  documents: readonly SearchDocument<T>[],
  query: string,
): T[] {
  return createSearchIndex(documents).searchItems(query)
}
