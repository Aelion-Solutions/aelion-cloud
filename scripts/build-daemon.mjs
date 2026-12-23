#!/usr/bin/env node
/**
 * Cross-platform daemon binary build (adds .exe on Windows).
 */
import { spawnSync } from 'node:child_process'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const daemonDir = path.join(root, 'daemon')
const ext = process.platform === 'win32' ? '.exe' : ''

const targets = [
  { out: `bin/aelion-daemon${ext}`, pkg: './cmd/aelion-daemon' },
  { out: `bin/daemonctl${ext}`, pkg: './cmd/daemonctl' },
]

for (const { out, pkg } of targets) {
  const result = spawnSync('go', ['build', '-o', out, pkg], {
    cwd: daemonDir,
    stdio: 'inherit',
  })
  if (result.status !== 0) {
    process.exit(result.status ?? 1)
  }
}
