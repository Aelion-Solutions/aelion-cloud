import { describe, it, expect } from 'vitest'
import { formatBytes, formatMemory, formatDisk, formatDuration } from '../src/utils.js'

describe('formatBytes', () => {
  it('returns "0 B" for 0 bytes', () => {
    expect(formatBytes(0)).toBe('0 B')
  })

  it('formats bytes correctly', () => {
    expect(formatBytes(1024)).toBe('1 KB')
    expect(formatBytes(1048576)).toBe('1 MB')
    expect(formatBytes(1073741824)).toBe('1 GB')
  })

  it('formats fractional values', () => {
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(1572864)).toBe('1.5 MB')
  })
})

describe('formatMemory', () => {
  it('formats MB values', () => {
    expect(formatMemory(512)).toBe('512 MB')
    expect(formatMemory(512, true)).toBe('512M')
  })

  it('formats GB values', () => {
    expect(formatMemory(1024)).toBe('1.0 GB')
    expect(formatMemory(2048, true)).toBe('2.0G')
  })

  it('formats large GB values with less precision', () => {
    expect(formatMemory(10240, true)).toBe('10G')
  })
})

describe('formatDisk', () => {
  it('formats MB values', () => {
    expect(formatDisk(512)).toBe('512 MB')
    expect(formatDisk(1023)).toBe('1023 MB')
  })

  it('formats GB values', () => {
    expect(formatDisk(1024)).toBe('1 GB')
    expect(formatDisk(1536)).toBe('1.5 GB')
  })

  it('formats TB values', () => {
    expect(formatDisk(1048576)).toBe('1.0 TB')
  })
})

describe('formatDuration', () => {
  it('formats seconds', () => {
    expect(formatDuration(30)).toBe('30s')
  })

  it('formats minutes', () => {
    expect(formatDuration(120)).toBe('2m')
  })

  it('formats hours and minutes', () => {
    expect(formatDuration(5400)).toBe('1h 30m')
  })

  it('formats days and hours', () => {
    expect(formatDuration(90000)).toBe('1d 1h')
  })
})
