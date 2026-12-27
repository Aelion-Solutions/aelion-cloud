/**
 * Strictly linear-time O(n) ANSI escape sequence parser for console output.
 * Supports SGR (16 standard/bright colors, 256-color, 24-bit RGB, bold, dim,
 * italic, underline, reset) and strips non-SGR CSI/OSC control sequences safely.
 */

export interface AnsiStyle {
  colorClass?: string
  color?: string
  bold?: boolean
  dim?: boolean
  italic?: boolean
  underline?: boolean
}

export interface AnsiSegment {
  text: string
  style: AnsiStyle
}

/** Theme-aware ANSI foreground palette (crisp dark ink on Light Chalk Slate, bright on Dark Obsidian). */
const STANDARD_FG_CLASSES: Readonly<Record<number, string>> = {
  30: 'text-[var(--ae-ansi-black)]',
  31: 'text-[var(--ae-ansi-red)]',
  32: 'text-[var(--ae-ansi-green)]',
  33: 'text-[var(--ae-ansi-yellow)]',
  34: 'text-[var(--ae-ansi-blue)]',
  35: 'text-[var(--ae-ansi-magenta)]',
  36: 'text-[var(--ae-ansi-cyan)]',
  37: 'text-[var(--ae-ansi-white)]',
}

const BRIGHT_FG_CLASSES: Readonly<Record<number, string>> = {
  90: 'text-[var(--ae-ansi-bright-black)]',
  91: 'text-[var(--ae-ansi-bright-red)]',
  92: 'text-[var(--ae-ansi-bright-green)]',
  93: 'text-[var(--ae-ansi-bright-yellow)]',
  94: 'text-[var(--ae-ansi-bright-blue)]',
  95: 'text-[var(--ae-ansi-bright-magenta)]',
  96: 'text-[var(--ae-ansi-bright-cyan)]',
  97: 'text-[var(--ae-ansi-bright-white)]',
}

const ANSI_256_BASE16: readonly string[] = [
  'var(--ae-ansi-black)', // 0 black
  'var(--ae-ansi-red)', // 1 red
  'var(--ae-ansi-green)', // 2 green
  'var(--ae-ansi-yellow)', // 3 yellow
  'var(--ae-ansi-blue)', // 4 blue
  'var(--ae-ansi-magenta)', // 5 magenta
  'var(--ae-ansi-cyan)', // 6 cyan
  'var(--ae-ansi-white)', // 7 white
  'var(--ae-ansi-bright-black)', // 8 bright black
  'var(--ae-ansi-bright-red)', // 9 bright red
  'var(--ae-ansi-bright-green)', // 10 bright green
  'var(--ae-ansi-bright-yellow)', // 11 bright yellow
  'var(--ae-ansi-bright-blue)', // 12 bright blue
  'var(--ae-ansi-bright-magenta)', // 13 bright magenta
  'var(--ae-ansi-bright-cyan)', // 14 bright cyan
  'var(--ae-ansi-bright-white)', // 15 bright white
]

const ESC = 0x1b
const BEL = 0x07

function clampByte(value: number): number {
  if (value < 0) return 0
  if (value > 255) return 255
  return value
}

function ansi256ToColor(code: number): string | undefined {
  if (Number.isNaN(code) || code < 0 || code > 255) return undefined
  if (code < 16) return ANSI_256_BASE16[code]
  if (code <= 231) {
    const idx = code - 16
    const r = Math.floor(idx / 36)
    const g = Math.floor((idx % 36) / 6)
    const b = idx % 6
    const toChannel = (c: number) => (c === 0 ? 0 : 55 + c * 40)
    return `rgb(${toChannel(r)}, ${toChannel(g)}, ${toChannel(b)})`
  }
  const gray = 8 + (code - 232) * 10
  return `rgb(${gray}, ${gray}, ${gray})`
}

function cloneStyle(style: AnsiStyle): AnsiStyle {
  const next: AnsiStyle = {}
  if (style.colorClass) next.colorClass = style.colorClass
  if (style.color) next.color = style.color
  if (style.bold) next.bold = true
  if (style.dim) next.dim = true
  if (style.italic) next.italic = true
  if (style.underline) next.underline = true
  return next
}

function stylesEqual(a: AnsiStyle, b: AnsiStyle): boolean {
  return (
    a.colorClass === b.colorClass &&
    a.color === b.color &&
    Boolean(a.bold) === Boolean(b.bold) &&
    Boolean(a.dim) === Boolean(b.dim) &&
    Boolean(a.italic) === Boolean(b.italic) &&
    Boolean(a.underline) === Boolean(b.underline)
  )
}

function parseSgrNumbers(raw: string): number[] {
  if (raw.length === 0) return [0]
  const out: number[] = []
  let start = 0
  for (let i = 0; i <= raw.length; i++) {
    const ch = i < raw.length ? raw.charCodeAt(i) : 59 // ';'
    if (ch === 59 || ch === 58) {
      // ';' or ':'
      const slice = raw.slice(start, i)
      const parsed = slice.length === 0 ? 0 : Number.parseInt(slice, 10)
      out.push(Number.isNaN(parsed) ? 0 : parsed)
      start = i + 1
    }
  }
  return out
}

function applyExtendedColor(
  codes: number[],
  index: number,
  style: AnsiStyle,
  isForeground: boolean,
): number {
  const mode = codes[index + 1]
  if (mode === 5 && index + 2 < codes.length) {
    if (isForeground) {
      const color = ansi256ToColor(codes[index + 2])
      if (color) {
        style.color = color
        delete style.colorClass
      }
    }
    return index + 2
  }
  if (mode === 2 && index + 4 < codes.length) {
    if (isForeground) {
      const r = clampByte(codes[index + 2])
      const g = clampByte(codes[index + 3])
      const b = clampByte(codes[index + 4])
      style.color = `rgb(${r}, ${g}, ${b})`
      delete style.colorClass
    }
    return index + 4
  }
  return index
}

function applySgrParams(raw: string, current: AnsiStyle): AnsiStyle {
  const codes = parseSgrNumbers(raw)
  let next = cloneStyle(current)

  let i = 0
  while (i < codes.length) {
    const code = codes[i]
    if (code === 0) {
      next = {}
    } else if (code === 1) {
      next.bold = true
    } else if (code === 2) {
      next.dim = true
    } else if (code === 3) {
      next.italic = true
    } else if (code === 4) {
      next.underline = true
    } else if (code === 22) {
      delete next.bold
      delete next.dim
    } else if (code === 23) {
      delete next.italic
    } else if (code === 24) {
      delete next.underline
    } else if (code === 39) {
      delete next.color
      delete next.colorClass
    } else if (code >= 30 && code <= 37) {
      next.colorClass = STANDARD_FG_CLASSES[code]
      delete next.color
    } else if (code >= 90 && code <= 97) {
      next.colorClass = BRIGHT_FG_CLASSES[code]
      delete next.color
    } else if (code === 38) {
      i = applyExtendedColor(codes, i, next, true)
    } else if (code === 48) {
      i = applyExtendedColor(codes, i, next, false)
    }
    i += 1
  }

  return next
}

/**
 * Advance past an escape sequence starting at index `escIndex` (where input[escIndex] === ESC).
 * Returns the index immediately after the sequence, plus any SGR parameter string if it was CSI ... m.
 */
function consumeEscapeSequence(
  input: string,
  escIndex: number,
): { nextIndex: number; sgrParams?: string } {
  const len = input.length
  const second = escIndex + 1
  if (second >= len) return { nextIndex: len }

  const ch = input.charCodeAt(second)

  // CSI sequence: ESC [ <params 0x30-0x3f>* <intermediates 0x20-0x2f>* <final 0x40-0x7e>
  if (ch === 91) {
    // '['
    let cursor = second + 1
    while (cursor < len) {
      const code = input.charCodeAt(cursor)
      if (code >= 0x40 && code <= 0x7e) {
        if (code === 109) {
          // 'm' -> SGR
          return {
            nextIndex: cursor + 1,
            sgrParams: input.slice(second + 1, cursor),
          }
        }
        return { nextIndex: cursor + 1 }
      }
      cursor++
    }
    return { nextIndex: len }
  }

  // OSC sequence: ESC ] ... (BEL or ESC \)
  if (ch === 93) {
    // ']'
    let cursor = second + 1
    while (cursor < len) {
      const code = input.charCodeAt(cursor)
      if (code === BEL) {
        return { nextIndex: cursor + 1 }
      }
      if (code === ESC && cursor + 1 < len && input.charCodeAt(cursor + 1) === 92) {
        // ST: ESC \
        return { nextIndex: cursor + 2 }
      }
      cursor++
    }
    return { nextIndex: len }
  }

  // Charset designation sequences: ESC ( X, ESC ) X, ESC * X, ESC + X
  if (ch === 40 || ch === 41 || ch === 42 || ch === 43) {
    return { nextIndex: Math.min(len, second + 2) }
  }

  // Generic 2-byte ESC sequence
  return { nextIndex: second + 1 }
}

/**
 * Parse a console line into styled ANSI segments in strict O(n) linear time.
 */
export function parseAnsiSegments(line: string): AnsiSegment[] {
  if (line.length === 0) return []
  if (line.indexOf('\x1b') === -1) {
    return [{ text: line, style: {} }]
  }

  const segments: AnsiSegment[] = []
  let currentStyle: AnsiStyle = {}
  let textStart = 0
  let cursor = 0

  const flushText = (end: number) => {
    if (end <= textStart) return
    const chunk = line.slice(textStart, end)
    const prev = segments[segments.length - 1]
    if (prev && stylesEqual(prev.style, currentStyle)) {
      prev.text += chunk
    } else {
      segments.push({ text: chunk, style: cloneStyle(currentStyle) })
    }
  }

  while (cursor < line.length) {
    const escIdx = line.indexOf('\x1b', cursor)
    if (escIdx === -1) {
      flushText(line.length)
      break
    }
    flushText(escIdx)
    const { nextIndex, sgrParams } = consumeEscapeSequence(line, escIdx)
    if (sgrParams !== undefined) {
      currentStyle = applySgrParams(sgrParams, currentStyle)
    }
    cursor = nextIndex
    textStart = nextIndex
  }

  return segments
}

/**
 * Strip all ANSI CSI/OSC escape sequences from a line in strict O(n) linear time.
 */
export function stripAnsi(line: string): string {
  if (line.indexOf('\x1b') === -1) return line
  const parts: string[] = []
  let cursor = 0
  while (cursor < line.length) {
    const escIdx = line.indexOf('\x1b', cursor)
    if (escIdx === -1) {
      parts.push(line.slice(cursor))
      break
    }
    if (escIdx > cursor) {
      parts.push(line.slice(cursor, escIdx))
    }
    cursor = consumeEscapeSequence(line, escIdx).nextIndex
  }
  return parts.join('')
}

/**
 * Build Tailwind utility classes for an ANSI segment's style.
 */
export function getAnsiSegmentClassName(style: AnsiStyle): string {
  const classes: string[] = []
  if (style.colorClass) classes.push(style.colorClass)
  if (style.bold) classes.push('font-semibold')
  if (style.dim) classes.push('opacity-70')
  if (style.italic) classes.push('italic')
  if (style.underline) classes.push('underline')
  return classes.join(' ')
}
