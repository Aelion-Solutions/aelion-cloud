import { describe, expect, it } from 'vitest'
import { getAnsiSegmentClassName, parseAnsiSegments, stripAnsi } from '@/lib/ansi'

describe('ansi linear-time parser', () => {
  it('returns empty array for empty input and fast-paths plain text', () => {
    expect(parseAnsiSegments('')).toEqual([])
    expect(parseAnsiSegments('Server started on :25565')).toEqual([
      { text: 'Server started on :25565', style: {} },
    ])
    expect(stripAnsi('plain line')).toBe('plain line')
  })

  it('parses standard 16 colors, bright colors, text styles, and reset codes', () => {
    const line =
      '\x1b[1;31mERR\x1b[0m \x1b[2;3;4;92mhint\x1b[22;23;24;39m plain\x1b[m'
    const segments = parseAnsiSegments(line)

    expect(segments).toEqual([
      { text: 'ERR', style: { bold: true, colorClass: 'text-[var(--ae-ansi-red)]' } },
      { text: ' ', style: {} },
      {
        text: 'hint',
        style: {
          dim: true,
          italic: true,
          underline: true,
          colorClass: 'text-[var(--ae-ansi-bright-green)]',
        },
      },
      { text: ' plain', style: {} },
    ])

    expect(getAnsiSegmentClassName(segments[0]!.style)).toBe(
      'text-[var(--ae-ansi-red)] font-semibold',
    )
    expect(getAnsiSegmentClassName(segments[2]!.style)).toBe(
      'text-[var(--ae-ansi-bright-green)] opacity-70 italic underline',
    )
    expect(getAnsiSegmentClassName(segments[1]!.style)).toBe('')
  })

  it('parses 256-color (base16, 6x6x6 cube, grayscale) and 24-bit RGB foreground codes', () => {
    const line = [
      '\x1b[38;5;9mbright-red',
      '\x1b[38;5;196mcube',
      '\x1b[38;5;240mgray',
      '\x1b[38;2;12;34;56mrgb',
      '\x1b[38:2:300:-5:128mclamped',
      '\x1b[38;5;999minvalid',
      '\x1b[0m',
    ].join('')

    const segments = parseAnsiSegments(line)
    expect(segments[0]).toEqual({
      text: 'bright-red',
      style: { color: 'var(--ae-ansi-bright-red)' },
    })
    expect(segments[1]).toEqual({ text: 'cube', style: { color: 'rgb(255, 0, 0)' } })
    expect(segments[2]).toEqual({ text: 'gray', style: { color: 'rgb(88, 88, 88)' } })
    expect(segments[3]).toEqual({ text: 'rgb', style: { color: 'rgb(12, 34, 56)' } })
    expect(segments[4]).toEqual({ text: 'clampedinvalid', style: { color: 'rgb(255, 0, 128)' } })
  })

  it('consumes background extended SGR codes without corrupting foreground attributes', () => {
    const line = '\x1b[48;2;10;20;30;32mgreen\x1b[48;5;232m-still-green\x1b[0m'
    const segments = parseAnsiSegments(line)

    expect(segments).toEqual([
      { text: 'green-still-green', style: { colorClass: 'text-[var(--ae-ansi-green)]' } },
    ])
  })

  it('strips non-SGR CSI, OSC (BEL and ST), charset, generic ESC, and unterminated sequences', () => {
    const noisy =
      '\x1b]0;PaperMC\x07\x1b[2J\x1b[?25l\x1b(B\x1b=Hello \x1b]8;;https://example.com\x1b\\world\x1b]8;;\x1b\\\x1b[31'
    expect(stripAnsi(noisy)).toBe('Hello world')
    expect(parseAnsiSegments(noisy)).toEqual([{ text: 'Hello world', style: {} }])

    expect(stripAnsi('tail\x1b')).toBe('tail')
    expect(stripAnsi('osc\x1b]unterminated')).toBe('osc')
    expect(parseAnsiSegments('a\x1b[;32mb')).toEqual([
      { text: 'a', style: {} },
      { text: 'b', style: { colorClass: 'text-[var(--ae-ansi-green)]' } },
    ])
  })

  it('handles large adversarial escape payloads in strict linear time', () => {
    const payload = `${'\x1b['.repeat(5000)}ok`
    const startedAt = performance.now()
    const stripped = stripAnsi(payload)
    const elapsedMs = performance.now() - startedAt

    expect(stripped).toBe('ok')
    expect(elapsedMs).toBeLessThan(200)
  })
})
