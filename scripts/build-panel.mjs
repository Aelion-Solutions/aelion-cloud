#!/usr/bin/env node
/**
 * Build aelion-panel: Next export → embed dist → Go binary.
 *
 *   node scripts/build-panel.mjs              # export + copy + build
 *   node scripts/build-panel.mjs --go-only    # copy existing frontend/out (if any) + build
 *   node scripts/build-panel.mjs --cross      # export + copy + cross-compile
 */
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const backendDir = path.join(root, 'backend')
const frontendOut = path.join(root, 'frontend', 'out')
const uiDist = path.join(backendDir, 'internal', 'ui', 'dist')
const placeholder = path.join(uiDist, 'index.html')

const args = new Set(process.argv.slice(2))
const goOnly = args.has('--go-only')
const cross = args.has('--cross')
const ext = process.platform === 'win32' ? '.exe' : ''

function run(cmd, cmdArgs, cwd = root) {
  const result = spawnSync(cmd, cmdArgs, { cwd, stdio: 'inherit', shell: process.platform === 'win32' })
  if (result.status !== 0) {
    process.exit(result.status ?? 1)
  }
}

if (!goOnly) {
  run('yarn', ['workspace', '@aelion/shared', 'build'])
  run('yarn', ['workspace', '@aelion/frontend', 'build'])
}

if (existsSync(frontendOut)) {
  mkdirSync(path.dirname(uiDist), { recursive: true })
  rmSync(uiDist, { recursive: true, force: true })
  cpSync(frontendOut, uiDist, { recursive: true })
  console.log(`Copied ${frontendOut} → ${uiDist}`)
} else if (!existsSync(placeholder)) {
  console.warn('frontend/out missing and no UI placeholder; Go embed may fail')
} else {
  console.log('frontend/out missing; compiling with UI placeholder')
}

mkdirSync(path.join(backendDir, 'bin'), { recursive: true })

if (cross) {
  const targets = [
    { goos: 'linux', goarch: 'amd64', ext: '' },
    { goos: 'linux', goarch: 'arm64', ext: '' },
    { goos: 'windows', goarch: 'amd64', ext: '.exe' },
  ]
  for (const t of targets) {
    const out = `bin/aelion-panel-${t.goos}-${t.goarch}${t.ext}`
    const result = spawnSync('go', ['build', '-o', out, './cmd/aelion-panel'], {
      cwd: backendDir,
      stdio: 'inherit',
      env: { ...process.env, GOOS: t.goos, GOARCH: t.goarch, CGO_ENABLED: '0' },
    })
    if (result.status !== 0) {
      process.exit(result.status ?? 1)
    }
  }
} else {
  run('go', ['build', '-o', `bin/aelion-panel${ext}`, './cmd/aelion-panel'], backendDir)
  run('go', ['build', '-o', `bin/aelion-backend${ext}`, './cmd/aelion-backend'], backendDir)
}
