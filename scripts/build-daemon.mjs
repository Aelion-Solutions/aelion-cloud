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

const releasePubKey = (process.env.AELION_RELEASE_PUBKEY || process.env.AELION_RELEASE_PUBLIC_KEY || process.env.RELEASE_PUBLIC_KEY || '').trim()
if (releasePubKey && !/^[A-Za-z0-9+/=_-]+$/.test(releasePubKey)) {
  console.error('Invalid AELION_RELEASE_PUBLIC_KEY format (expected base64)')
  process.exit(1)
}
const buildVersion = (process.env.BUILD_VERSION || process.env.AELION_BUILD_VERSION || '').trim()
const ldflagsValues = ['-s', '-w']
if (releasePubKey) {
  ldflagsValues.push(`-X github.com/Aelion-Solutions/aelion-cloud/pkg/updater.ReleasePublicKeyBase64=${releasePubKey}`)
}
if (buildVersion) {
  ldflagsValues.push(`-X github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version.BuildVersion=${buildVersion}`)
}
const ldflagsArgs = ['-trimpath', '-ldflags', ldflagsValues.join(' ')]

for (const { out, pkg } of targets) {
  const result = spawnSync('go', ['build', ...ldflagsArgs, '-o', out, pkg], {
    cwd: daemonDir,
    stdio: 'inherit',
  })
  if (result.status !== 0) {
    process.exit(result.status ?? 1)
  }
}
