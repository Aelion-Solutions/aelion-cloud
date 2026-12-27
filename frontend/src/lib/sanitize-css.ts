/**
 * Linear-time (O(n)) custom CSS sanitizer for admin branding styles.
 *
 * Neutralizes style-tag breakouts (`</style`, `<script`), `@import` rules,
 * legacy script expressions (`expression(`, `behavior:`, `-moz-binding:`),
 * script schemes (`javascript:`, `vbscript:`), and external/data `url(...)`
 * exfiltration vectors while preserving standard CSS rules and safe local URLs.
 */

function isAsciiHex(code: number): boolean {
  return (
    (code >= 0x30 && code <= 0x39)
    || (code >= 0x41 && code <= 0x46)
    || (code >= 0x61 && code <= 0x66)
  )
}

function isCssWhitespace(code: number): boolean {
  return code === 0x20 || code === 0x09 || code === 0x0a || code === 0x0c || code === 0x0d
}

function isIdentCharCode(code: number): boolean {
  return (
    (code >= 0x30 && code <= 0x39)
    || (code >= 0x41 && code <= 0x5a)
    || (code >= 0x61 && code <= 0x7a)
    || code === 0x5f
    || code === 0x2d
  )
}

function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) {
      return true
    }
  }
  return false
}

/**
 * Strips NUL bytes and CSS block comments outside string literals in O(n) time,
 * preventing comment-splitting bypasses like `@im/*x*\/port` or `u/*x*\/rl(...)`.
 */
function stripCssComments(input: string): string {
  const out: string[] = []
  let i = 0
  let quote: string | null = null

  while (i < input.length) {
    const ch = input[i]!
    if (ch === '\0') {
      i += 1
      continue
    }

    if (quote !== null) {
      out.push(ch)
      if (ch === '\\' && i + 1 < input.length) {
        out.push(input[i + 1]!)
        i += 2
        continue
      }
      if (ch === quote) {
        quote = null
      }
      i += 1
      continue
    }

    if (ch === '"' || ch === "'") {
      quote = ch
      out.push(ch)
      i += 1
      continue
    }

    if (ch === '/' && input[i + 1] === '*') {
      const closeIdx = input.indexOf('*/', i + 2)
      if (closeIdx === -1) {
        break
      }
      i = closeIdx + 2
      continue
    }

    out.push(ch)
    i += 1
  }

  return out.join('')
}

/** Reads one logical CSS character (decoding `\HHHHHH` or `\x` escapes) at `index`. */
function readCssChar(input: string, index: number): { char: string; next: number } {
  const ch = input[index]!
  if (ch !== '\\' || index + 1 >= input.length) {
    return { char: ch, next: index + 1 }
  }

  let end = index + 1
  const maxHexEnd = Math.min(input.length, index + 7)
  while (end < maxHexEnd && isAsciiHex(input.charCodeAt(end))) {
    end += 1
  }

  if (end > index + 1) {
    const codePoint = Number.parseInt(input.slice(index + 1, end), 16)
    let next = end
    if (next < input.length && isCssWhitespace(input.charCodeAt(next))) {
      next += 1
    }
    const decoded =
      Number.isFinite(codePoint) && codePoint > 0 && codePoint <= 0x10ffff
        ? String.fromCodePoint(codePoint)
        : ''
    return { char: decoded, next }
  }

  return { char: input[index + 1]!, next: index + 2 }
}

/** Matches an ASCII lowercase keyword at `start`, decoding CSS escapes linearly. */
function matchCssKeyword(input: string, start: number, keyword: string): number {
  let cursor = start
  for (let k = 0; k < keyword.length; k += 1) {
    if (cursor >= input.length) {
      return -1
    }
    const { char, next } = readCssChar(input, cursor)
    if (char.toLowerCase() !== keyword[k]) {
      return -1
    }
    cursor = next
  }
  return cursor
}

function skipWhitespace(input: string, start: number): number {
  let cursor = start
  while (cursor < input.length && isCssWhitespace(input.charCodeAt(cursor))) {
    cursor += 1
  }
  return cursor
}

/** Advances past one character inside a quoted CSS string, honoring backslash escapes. */
function advanceInQuotedString(
  input: string,
  cursor: number,
  quote: string,
): { nextCursor: number; nextQuote: string | null } {
  const ch = input[cursor]!
  if (ch === '\\' && cursor + 1 < input.length) {
    return { nextCursor: cursor + 2, nextQuote: quote }
  }
  return { nextCursor: cursor + 1, nextQuote: ch === quote ? null : quote }
}

/** Finds the index right after a balanced `)` starting just after `(`. */
function findMatchingParenEnd(input: string, start: number): number {
  let depth = 1
  let cursor = start
  let quote: string | null = null

  while (cursor < input.length && depth > 0) {
    if (quote !== null) {
      const step = advanceInQuotedString(input, cursor, quote)
      cursor = step.nextCursor
      quote = step.nextQuote
      continue
    }

    const ch = input[cursor]!
    if (ch === '"' || ch === "'") {
      quote = ch
    } else if (ch === '(') {
      depth += 1
    } else if (ch === ')') {
      depth -= 1
    }
    cursor += 1
  }

  return cursor
}

function getRuleTerminatorNext(ch: string, cursor: number, stopAtBrace: boolean): number {
  if (ch === ';') return cursor + 1
  if (stopAtBrace && ch === '}') return cursor
  if (!stopAtBrace && (ch === '\n' || ch === '\r')) return cursor + 1
  return -1
}

/** Skips to the end of an at-rule (`@import ...;`) or dangerous declaration (`behavior:...;`). */
function skipDeclarationOrAtRule(input: string, start: number, stopAtBrace: boolean): number {
  let cursor = start
  let quote: string | null = null
  let parenDepth = 0

  while (cursor < input.length) {
    if (quote !== null) {
      const step = advanceInQuotedString(input, cursor, quote)
      cursor = step.nextCursor
      quote = step.nextQuote
      continue
    }

    const ch = input[cursor]!
    if (ch === '"' || ch === "'") {
      quote = ch
    } else if (ch === '(') {
      parenDepth += 1
    } else if (ch === ')' && parenDepth > 0) {
      parenDepth -= 1
    } else if (parenDepth === 0) {
      const end = getRuleTerminatorNext(ch, cursor, stopAtBrace)
      if (end !== -1) return end
    }

    cursor += 1
  }

  return cursor
}

function decodeCssString(raw: string): string {
  const parts: string[] = []
  let i = 0
  while (i < raw.length) {
    const { char, next } = readCssChar(raw, i)
    parts.push(char)
    i = next
  }
  return parts.join('')
}

/**
 * Allows only local fragment references (`#id`) or relative same-origin paths
 * starting with a single `/` (never `//`, `\`, or any scheme like `http:`,
 * `https:`, `javascript:`, `vbscript:`, `data:`).
 */
function isSafeCssUrl(rawArg: string): boolean {
  let trimmed = rawArg.trim()
  if (
    trimmed.length >= 2
    && ((trimmed.startsWith('"') && trimmed.endsWith('"'))
      || (trimmed.startsWith("'") && trimmed.endsWith("'")))
  ) {
    trimmed = trimmed.slice(1, -1).trim()
  }

  const decoded = decodeCssString(trimmed).trim()
  if (!decoded || hasControlChars(decoded)) {
    return false
  }

  if (decoded.includes('\\') || decoded.includes(':')) {
    return false
  }

  if (decoded.startsWith('#')) {
    return decoded.length > 1 && !/\s/.test(decoded)
  }

  if (decoded.startsWith('/') && !decoded.startsWith('//')) {
    return true
  }

  return false
}

function trySkipHtmlBreakout(input: string, index: number): number {
  if (input.startsWith('<!--', index)) {
    const end = input.indexOf('-->', index + 4)
    return end === -1 ? input.length : end + 3
  }
  if (input.startsWith('-->', index)) {
    return index + 3
  }
  if (input[index] !== '<') {
    return -1
  }

  let cursor = skipWhitespace(input, index + 1)
  if (input[cursor] === '/') {
    cursor = skipWhitespace(input, cursor + 1)
  }

  const styleEnd = matchCssKeyword(input, cursor, 'style')
  const scriptEnd = styleEnd === -1 ? matchCssKeyword(input, cursor, 'script') : -1
  const matchedEnd = styleEnd !== -1 ? styleEnd : scriptEnd
  if (matchedEnd === -1) {
    return -1
  }

  const closeTag = input.indexOf('>', matchedEnd)
  return closeTag === -1 ? input.length : closeTag + 1
}

const MAX_SANITIZE_PASSES = 6

function stripHtmlBreakouts(input: string): string {
  const out: string[] = []
  let i = 0
  while (i < input.length) {
    const htmlNext = trySkipHtmlBreakout(input, i)
    if (htmlNext !== -1) {
      i = htmlNext
      continue
    }
    out.push(input[i]!)
    i += 1
  }
  return out.join('')
}

function isSafeImageSetMimeType(rawMime: string): boolean {
  const decoded = decodeCssString(rawMime.trim()).trim().toLowerCase()
  if (!decoded.startsWith('image/')) {
    return false
  }
  const sub = decoded.slice('image/'.length)
  if (!sub || sub.length > 64) {
    return false
  }
  for (let i = 0; i < sub.length; i += 1) {
    const c = sub.charCodeAt(i)
    const ok =
      (c >= 0x30 && c <= 0x39)
      || (c >= 0x61 && c <= 0x7a)
      || c === 0x2d
      || c === 0x2e
      || c === 0x2b
    if (!ok) {
      return false
    }
  }
  return true
}

function readQuotedLiteral(input: string, start: number): { value: string; next: number } {
  const quote = input[start]!
  let cursor = start + 1
  while (cursor < input.length) {
    const step = advanceInQuotedString(input, cursor, quote)
    cursor = step.nextCursor
    if (step.nextQuote === null) {
      return { value: input.slice(start, cursor), next: cursor }
    }
  }
  return { value: input.slice(start), next: input.length }
}

/**
 * Validates arguments of `image-set(...)` / `-webkit-image-set(...)` / `cross-fade(...)`.
 * Every quoted string URL (outside `type("image/...")`) and every nested `url(...)` / `src(...)`
 * must satisfy `isSafeCssUrl`; any unsafe external/scheme URL fails closed.
 */
function areImageSetArgsSafe(rawArgs: string): boolean {
  let i = 0
  while (i < rawArgs.length) {
    const ch = rawArgs[i]!
    const prevCode = i > 0 ? rawArgs.charCodeAt(i - 1) : -1

    if (ch === '"' || ch === "'") {
      const lit = readQuotedLiteral(rawArgs, i)
      if (!isSafeCssUrl(lit.value)) {
        return false
      }
      i = lit.next
      continue
    }

    if (prevCode === -1 || !isIdentCharCode(prevCode)) {
      const typeEnd = matchCssKeyword(rawArgs, i, 'type')
      if (typeEnd !== -1) {
        const afterWs = skipWhitespace(rawArgs, typeEnd)
        if (rawArgs[afterWs] === '(') {
          const pEnd = findMatchingParenEnd(rawArgs, afterWs + 1)
          const hasClose = pEnd > afterWs + 1 && rawArgs[pEnd - 1] === ')'
          let inner = rawArgs.slice(afterWs + 1, hasClose ? pEnd - 1 : pEnd).trim()
          if (
            inner.length >= 2
            && ((inner.startsWith('"') && inner.endsWith('"'))
              || (inner.startsWith("'") && inner.endsWith("'")))
          ) {
            inner = inner.slice(1, -1)
          }
          if (!isSafeImageSetMimeType(inner)) {
            return false
          }
          i = pEnd
          continue
        }
      }

      const fnRes = tryMatchUrlLikeFunction(rawArgs, i)
      if (fnRes !== null) {
        if (!fnRes.safe) {
          return false
        }
        i = fnRes.nextIndex
        continue
      }

      const exprEnd = matchCssKeyword(rawArgs, i, 'expression')
      if (exprEnd !== -1 && rawArgs[skipWhitespace(rawArgs, exprEnd)] === '(') {
        return false
      }
    }

    i += 1
  }
  return true
}

function tryMatchUrlLikeFunction(
  input: string,
  index: number,
): { nextIndex: number; safe: boolean } | null {
  for (const name of ['url', 'src']) {
    const end = matchCssKeyword(input, index, name)
    if (end !== -1) {
      const afterWs = skipWhitespace(input, end)
      if (input[afterWs] === '(') {
        const parenEnd = findMatchingParenEnd(input, afterWs + 1)
        const hasClosingParen = parenEnd > afterWs + 1 && input[parenEnd - 1] === ')'
        const rawArg = input.slice(afterWs + 1, hasClosingParen ? parenEnd - 1 : parenEnd)
        return { nextIndex: parenEnd, safe: isSafeCssUrl(rawArg) }
      }
    }
  }
  return null
}

function tryMatchImageSetFunction(
  input: string,
  index: number,
): { nextIndex: number; replacement: string } | null {
  for (const name of ['image-set', '-webkit-image-set', 'cross-fade']) {
    const end = matchCssKeyword(input, index, name)
    if (end !== -1) {
      const afterWs = skipWhitespace(input, end)
      if (input[afterWs] === '(') {
        const parenEnd = findMatchingParenEnd(input, afterWs + 1)
        const hasClosingParen = parenEnd > afterWs + 1 && input[parenEnd - 1] === ')'
        const rawArgs = input.slice(afterWs + 1, hasClosingParen ? parenEnd - 1 : parenEnd)
        if (!areImageSetArgsSafe(rawArgs)) {
          return { nextIndex: parenEnd, replacement: 'none' }
        }
        return { nextIndex: parenEnd, replacement: input.slice(index, parenEnd) }
      }
    }
  }
  return null
}

function tryMatchDangerousFunction(
  input: string,
  index: number,
  prevCode: number,
): { nextIndex: number; replacement: string } | null {
  if (prevCode !== -1 && isIdentCharCode(prevCode)) {
    return null
  }

  const exprEnd = matchCssKeyword(input, index, 'expression')
  if (exprEnd !== -1) {
    const afterWs = skipWhitespace(input, exprEnd)
    if (input[afterWs] === '(') {
      return { nextIndex: findMatchingParenEnd(input, afterWs + 1), replacement: '' }
    }
  }

  const urlMatch = tryMatchUrlLikeFunction(input, index)
  if (urlMatch !== null) {
    if (!urlMatch.safe) {
      return { nextIndex: urlMatch.nextIndex, replacement: 'none' }
    }
    return { nextIndex: urlMatch.nextIndex, replacement: input.slice(index, urlMatch.nextIndex) }
  }

  return tryMatchImageSetFunction(input, index)
}

function tryMatchDangerousProperty(input: string, index: number, prevCode: number): number {
  if (prevCode !== -1 && isIdentCharCode(prevCode)) {
    return -1
  }

  const behaviorEnd = matchCssKeyword(input, index, 'behavior')
  const bindingEnd = behaviorEnd === -1 ? matchCssKeyword(input, index, '-moz-binding') : -1
  const matchedEnd = behaviorEnd !== -1 ? behaviorEnd : bindingEnd
  if (matchedEnd === -1) {
    return -1
  }

  const afterWs = skipWhitespace(input, matchedEnd)
  if (input[afterWs] !== ':') {
    return -1
  }
  return skipDeclarationOrAtRule(input, afterWs + 1, true)
}

function tryMatchDangerousScheme(input: string, index: number, prevCode: number): number {
  if (prevCode !== -1 && isIdentCharCode(prevCode)) {
    return -1
  }

  const jsEnd = matchCssKeyword(input, index, 'javascript')
  const vbsEnd = jsEnd === -1 ? matchCssKeyword(input, index, 'vbscript') : -1
  const matchedEnd = jsEnd !== -1 ? jsEnd : vbsEnd
  if (matchedEnd === -1) {
    return -1
  }

  const afterWs = skipWhitespace(input, matchedEnd)
  if (input[afterWs] !== ':') {
    return -1
  }
  return afterWs + 1
}

function trySkipBlockedAtRule(input: string, index: number): number {
  if (input[index] !== '@') return -1
  for (const rule of ['import', 'charset', 'namespace']) {
    const ruleEnd = matchCssKeyword(input, index + 1, rule)
    if (ruleEnd === -1) continue
    if (ruleEnd < input.length && isIdentCharCode(input.charCodeAt(ruleEnd))) {
      continue
    }
    return skipDeclarationOrAtRule(input, ruleEnd, false)
  }
  return -1
}

function sanitizeCustomCssPass(rawInput: string): string {
  const input = stripHtmlBreakouts(stripCssComments(rawInput))
  const out: string[] = []
  let i = 0

  while (i < input.length) {
    const prevCode = i > 0 ? input.charCodeAt(i - 1) : -1

    const skippedNext = trySkipBlockedAtRule(input, i)
    if (skippedNext !== -1) {
      i = skippedNext
      continue
    }

    const fnMatch = tryMatchDangerousFunction(input, i, prevCode)
    if (fnMatch !== null) {
      if (fnMatch.replacement) {
        out.push(fnMatch.replacement)
      }
      i = fnMatch.nextIndex
      continue
    }

    const propNext = tryMatchDangerousProperty(input, i, prevCode)
    if (propNext !== -1) {
      i = propNext
      continue
    }

    const schemeNext = tryMatchDangerousScheme(input, i, prevCode)
    if (schemeNext !== -1) {
      i = schemeNext
      continue
    }

    out.push(input[i]!)
    i += 1
  }

  return out.join('')
}

export function sanitizeCustomCss(rawCss: string): string {
  if (!rawCss || typeof rawCss !== 'string') {
    return ''
  }

  let current = rawCss
  for (let pass = 0; pass < MAX_SANITIZE_PASSES; pass += 1) {
    const next = sanitizeCustomCssPass(current)
    if (next === current) {
      return next.trim()
    }
    current = next
  }

  // Fail closed if adversarial nesting prevents convergence within bounded passes.
  return ''
}
