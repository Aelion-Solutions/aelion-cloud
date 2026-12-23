#!/usr/bin/env node

/**
 * Version Management CLI
 *
 * Commands:
 * - sync
 *   Synchronize the panel version from spec/project.tsp into all tracked
 *   panel files (package.json files + Panel README badge). Does NOT touch daemon.
 * - set-version <version>
 *   Update spec/project.tsp version and synchronize all panel files.
 * - set-daemon-version <version>
 *   Update daemon/internal/version/version.go and the Daemon README badge.
 * - set-module-version <module> <version>
 *   Update one workspace package version (shared, backend, frontend) or alias
 *   for set-daemon-version when module is "daemon".
 *
 * Usage:
 *   node scripts/sync-versions.js
 *   node scripts/sync-versions.js sync
 *   node scripts/sync-versions.js set-version 1.2.0
 *   node scripts/sync-versions.js set-daemon-version 0.6.0
 *   node scripts/sync-versions.js set-module-version frontend 1.2.0
 */

import fs from 'fs'
import path from 'path'
import { fileURLToPath } from 'url'
import { execFileSync } from 'child_process'

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const rootDir = path.resolve(__dirname, '..')
const readmeFile = path.join(rootDir, 'README.md')
const projectSpecFile = path.join(rootDir, 'spec/project.tsp')

const trackedVersionFiles = [
  'package.json',
  'shared/package.json',
  'frontend/package.json',
]

const panelModuleConfig = {
  shared: { packageFile: 'shared/package.json' },
  frontend: { packageFile: 'frontend/package.json' },
}

const badgeConfig = {
  panel: { badgeLabel: 'Panel', badgeSlug: 'panel', badgeColor: '3b82f6' },
  daemon: { badgeLabel: 'Daemon', badgeSlug: 'daemon', badgeColor: '0f766e' },
}

const validModules = [...Object.keys(panelModuleConfig), 'daemon']

function printUsage() {
  console.log('Usage:')
  console.log('  yarn sync-versions                          # sync panel files')
  console.log('  yarn set-version <version>                  # set panel version')
  console.log('  yarn set-daemon-version <version>           # set daemon version')
  console.log('  node scripts/sync-versions.js set-module-version <module> <version>')
  console.log('')
  console.log(`Modules: ${validModules.join(', ')}`)
}

function isValidVersion(version) {
  return /^[0-9A-Za-z]+(?:[0-9A-Za-z.-]*[0-9A-Za-z])?$/.test(version)
}

function readTextFile(filePath) {
  return fs.readFileSync(filePath, 'utf-8')
}

function writeTextFile(filePath, content) {
  fs.writeFileSync(filePath, content)
}

function readJson(filePath) {
  return JSON.parse(readTextFile(filePath))
}

function writeJson(filePath, value) {
  writeTextFile(filePath, JSON.stringify(value, null, 2) + '\n')
}

function runSpecGenerate() {
  execFileSync('node', ['spec/generate-all.mjs'], {
    cwd: rootDir,
    stdio: 'inherit',
  })
}

function getProjectVersion() {
  const projectContent = readTextFile(projectSpecFile)
  const versionMatch = projectContent.match(/version:\s*"([^"]+)"/)

  if (!versionMatch) {
    console.error('Could not find version in spec/project.tsp')
    process.exit(1)
  }

  return versionMatch[1]
}

function setProjectVersion(version) {
  const projectContent = readTextFile(projectSpecFile)

  if (!projectContent.match(/version:\s*"([^"]+)"/)) {
    console.error('Could not find version in spec/project.tsp')
    process.exit(1)
  }

  const updatedContent = projectContent.replace(
    /version:\s*"([^"]+)"/,
    `version: "${version}"`,
  )

  writeTextFile(projectSpecFile, updatedContent)
  runSpecGenerate()
}

function updateJsonVersion(relPath, version) {
  const fullPath = path.join(rootDir, relPath)

  if (!fs.existsSync(fullPath)) {
    console.log(`Skipped (not found): ${relPath}`)
    return { updated: false, skipped: true }
  }

  const pkg = readJson(fullPath)
  if (pkg.version === version) {
    console.log(`Already up to date: ${relPath}`)
    return { updated: false, skipped: true }
  }

  const oldVersion = pkg.version
  pkg.version = version
  writeJson(fullPath, pkg)
  console.log(`Updated: ${relPath} (${oldVersion} -> ${version})`)
  return { updated: true, skipped: false }
}

function updateReadmeBadge(badgeName, version) {
  if (!fs.existsSync(readmeFile)) {
    console.log('Skipped (not found): README.md')
    return { updated: false, skipped: true }
  }

  const badge = badgeConfig[badgeName]
  if (!badge) {
    console.log(`Skipped (unknown badge): ${badgeName}`)
    return { updated: false, skipped: true }
  }

  const { badgeLabel, badgeSlug, badgeColor } = badge
  const content = readTextFile(readmeFile)
  // Shields.io treats `-` as a field separator; encode hyphens in the message as `--`.
  const encodedVersion = String(version).replaceAll('-', '--')
  const badgePattern = new RegExp(
    `(!\\[${badgeLabel}\\]\\(https://img\\.shields\\.io/badge/${badgeSlug}-)(.+?)(-${badgeColor}\\))`
  )

  if (!badgePattern.test(content)) {
    console.log(`Skipped (badge not found): README.md [${badgeLabel}]`)
    return { updated: false, skipped: true }
  }

  const updatedContent = content.replace(badgePattern, `$1${encodedVersion}$3`)
  if (updatedContent === content) {
    console.log(`Already up to date: README.md [${badgeLabel}]`)
    return { updated: false, skipped: true }
  }

  writeTextFile(readmeFile, updatedContent)
  console.log(`Updated: README.md [${badgeLabel}]`)
  return { updated: true, skipped: false }
}

const goVersionFile = 'daemon/internal/version/version.go'

function updateGoVersionFile(version) {
  const fullPath = path.join(rootDir, goVersionFile)
  if (!fs.existsSync(fullPath)) {
    console.log(`Skipped (not found): ${goVersionFile}`)
    return { updated: false, skipped: true }
  }

  const content = readTextFile(fullPath)
  const updated = content.replace(
    /Version\s+=\s+"[^"]*"/,
    `Version           = "${version}"`,
  )
  if (updated === content) {
    console.log(`Already up to date: ${goVersionFile}`)
    return { updated: false, skipped: true }
  }
  writeTextFile(fullPath, updated)
  console.log(`Updated: ${goVersionFile}`)
  return { updated: true, skipped: false }
}

function syncPanelVersions(version) {
  let updated = 0
  let skipped = 0

  console.log(`Syncing panel version: ${version}\n`)

  for (const relPath of trackedVersionFiles) {
    const result = updateJsonVersion(relPath, version)
    updated += Number(result.updated)
    skipped += Number(result.skipped)
  }

  const badgeResult = updateReadmeBadge('panel', version)
  updated += Number(badgeResult.updated)
  skipped += Number(badgeResult.skipped)

  console.log(`\nDone. Updated: ${updated}, Skipped: ${skipped}`)
}

function setDaemonVersion(version) {
  let updated = 0
  let skipped = 0

  console.log(`Setting daemon version: ${version}\n`)

  const goResult = updateGoVersionFile(version)
  updated += Number(goResult.updated)
  skipped += Number(goResult.skipped)

  const badgeResult = updateReadmeBadge('daemon', version)
  updated += Number(badgeResult.updated)
  skipped += Number(badgeResult.skipped)

  console.log(`\nDone. Updated: ${updated}, Skipped: ${skipped}`)
}

function setSingleModuleVersion(moduleName, version) {
  if (moduleName === 'daemon') {
    setDaemonVersion(version)
    return
  }

  const config = panelModuleConfig[moduleName]
  if (!config) {
    console.error(`Unknown module: ${moduleName}`)
    printUsage()
    process.exit(1)
  }

  let updated = 0
  let skipped = 0

  console.log(`Setting ${moduleName} version: ${version}\n`)

  const packageResult = updateJsonVersion(config.packageFile, version)
  updated += Number(packageResult.updated)
  skipped += Number(packageResult.skipped)

  console.log(`\nDone. Updated: ${updated}, Skipped: ${skipped}`)
}

const [, , command = 'sync', ...args] = process.argv

if (command === '--help' || command === '-h' || command === 'help') {
  printUsage()
  process.exit(0)
}

if (command === 'sync') {
  runSpecGenerate()
  syncPanelVersions(getProjectVersion())
  process.exit(0)
}

if (command === 'set-version') {
  const [nextVersion] = args
  if (!nextVersion || !isValidVersion(nextVersion)) {
    console.error('A valid version is required for set-version.')
    printUsage()
    process.exit(1)
  }

  setProjectVersion(nextVersion)
  syncPanelVersions(nextVersion)
  process.exit(0)
}

if (command === 'set-daemon-version') {
  const [nextVersion] = args
  if (!nextVersion || !isValidVersion(nextVersion)) {
    console.error('A valid version is required for set-daemon-version.')
    printUsage()
    process.exit(1)
  }

  setDaemonVersion(nextVersion)
  process.exit(0)
}

if (command === 'set-module-version') {
  const [moduleName, nextVersion] = args
  if (!moduleName || !nextVersion || !isValidVersion(nextVersion)) {
    console.error('A module and valid version are required for set-module-version.')
    printUsage()
    process.exit(1)
  }

  setSingleModuleVersion(moduleName, nextVersion)
  process.exit(0)
}

console.error(`Unknown command: ${command}`)
printUsage()
process.exit(1)
