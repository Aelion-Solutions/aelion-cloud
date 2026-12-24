import { describe, it, expect, vi, afterEach } from 'vitest'
import { timestampFromDate } from '@bufbuild/protobuf/wkt'
import { FileCategory } from '../src/generated/aelion/cloud/v2/types/file_pb.js'
import {
  formatBytes,
  formatMemory,
  formatDisk,
  formatDuration,
  formatUptime,
  formatRelativeTime,
  isFileEditable,
  getFileCategory,
  sanitizeFilename,
  isPathSafe,
  joinPath,
  getParentPath,
  getFilename,
  getExtension,
} from '../src/utils.js'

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
    expect(formatDuration(7200)).toBe('2h')
    expect(formatDuration(172800)).toBe('2d')
  })
})

describe('formatBytes bigint', () => {
  it('handles bigint values', () => {
    expect(formatBytes(0n)).toBe('0 B')
    expect(formatBytes(2048n)).toBe('2 KB')
  })
})

describe('formatUptime', () => {
  it('formats minutes, hours, and days', () => {
    expect(formatUptime(300)).toBe('5m')
    expect(formatUptime(3900)).toBe('1h 5m')
    expect(formatUptime(90300)).toBe('1d 1h 5m')
  })
})

describe('formatRelativeTime', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('returns empty string for nullish values', () => {
    expect(formatRelativeTime(null)).toBe('')
    expect(formatRelativeTime(undefined)).toBe('')
    expect(formatRelativeTime('')).toBe('')
  })

  it('formats past and future dates from strings, Dates, and protobuf Timestamps', () => {
    vi.useFakeTimers()
    const now = new Date('2026-06-24T12:00:00.000Z')
    vi.setSystemTime(now)

    expect(formatRelativeTime(new Date(now.getTime() - 20_000))).toBe('just now')
    expect(formatRelativeTime(new Date(now.getTime() - 5 * 60_000).toISOString())).toBe('5m ago')
    expect(formatRelativeTime(timestampFromDate(new Date(now.getTime() - 3 * 3600_000)))).toBe('3h ago')
    expect(formatRelativeTime(new Date(now.getTime() - 2 * 86400_000))).toBe('2d ago')
    expect(formatRelativeTime(new Date(now.getTime() - 10 * 86400_000))).toBe(
      new Date(now.getTime() - 10 * 86400_000).toLocaleDateString(),
    )

    expect(formatRelativeTime(new Date(now.getTime() + 15_000))).toBe('in a moment')
    expect(formatRelativeTime(new Date(now.getTime() + 10 * 60_000))).toBe('in 10m')
    expect(formatRelativeTime(new Date(now.getTime() + 4 * 3600_000))).toBe('in 4h')
    expect(formatRelativeTime(new Date(now.getTime() + 3 * 86400_000))).toBe('in 3d')
    expect(formatRelativeTime(new Date(now.getTime() + 14 * 86400_000))).toBe(
      new Date(now.getTime() + 14 * 86400_000).toLocaleDateString(),
    )
  })
})

describe('file and path helpers', () => {
  it('detects editable extensions case-insensitively', () => {
    expect(isFileEditable('server.properties')).toBe(true)
    expect(isFileEditable('CONFIG.YML')).toBe(true)
    expect(isFileEditable('paper.jar')).toBe(false)
    expect(isFileEditable('README')).toBe(false)
  })

  it('categorizes filenames into FileCategory enums', () => {
    expect(getFileCategory('paper.jar')).toBe(FileCategory.JAR)
    expect(getFileCategory('velocity.toml')).toBe(FileCategory.CONFIG)
    expect(getFileCategory('backup.tar.gz')).toBe(FileCategory.ARCHIVE)
    expect(getFileCategory('server-icon.PNG')).toBe(FileCategory.IMAGE)
    expect(getFileCategory('start.sh')).toBe(FileCategory.SCRIPT)
    expect(getFileCategory('world.dat')).toBe(FileCategory.OTHER)
  })

  it('sanitizes filenames and validates safe paths', () => {
    expect(sanitizeFilename('..bad:file<name>?.txt ')).toBe('badfilename.txt')
    expect(isPathSafe('plugins/luckperms/config.yml')).toBe(true)
    expect(isPathSafe('plugins/./sub/../config.yml')).toBe(true)
    expect(isPathSafe('../etc/passwd')).toBe(false)
    expect(isPathSafe('a\\..\\..\\outside')).toBe(false)
  })

  it('joins, splits parent, gets filename, and gets extension', () => {
    expect(joinPath('plugins/', '/sub//', 'config.yml/')).toBe('plugins/sub/config.yml')
    expect(getParentPath('plugins/sub/config.yml')).toBe('plugins/sub')
    expect(getParentPath('single.txt')).toBe('')
    expect(getFilename('plugins\\sub\\config.yml')).toBe('config.yml')
    expect(getFilename('')).toBe('')
    expect(getExtension('Archive.TAR.GZ')).toBe('.gz')
    expect(getExtension('Makefile')).toBe('')
  })
})
