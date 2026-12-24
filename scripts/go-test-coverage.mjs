#!/usr/bin/env node
/**
 * Run Go tests with coverage, excluding TypeSpec/sqlc/protobuf generated packages.
 * Usage: node scripts/go-test-coverage.mjs <backend|daemon|pkg/updater>
 */
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const allowedMods = new Set(['backend', 'daemon', 'pkg/updater']);
const mod = process.argv[2];
if (!allowedMods.has(mod)) {
  console.error('Usage: node scripts/go-test-coverage.mjs <backend|daemon|pkg/updater>');
  process.exit(2);
}

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const cwd = path.join(repoRoot, mod);

/** Paths that must never affect coverage reports / SonarQube (generated / frozen codegen). */
const excludeRe =
  /\/(gen|internal\/store\/db|internal\/generated)(\/|$)|\/project_gen\.go$|project_gen\.go/;

const packages = execFileSync('go', ['list', './...'], { cwd, encoding: 'utf8' })
  .split(/\r?\n/)
  .map((line) => line.trim())
  .filter(Boolean)
  .filter((pkg) => !excludeRe.test(pkg));

if (packages.length === 0) {
  console.error(`No testable packages left in ${mod} after excluding generated code`);
  process.exit(1);
}

execFileSync('go', ['test', '-coverprofile=coverage.out', '-covermode=atomic', ...packages], {
  cwd,
  stdio: 'inherit',
});

const coverageFile = path.join(cwd, 'coverage.out');
const lines = fs.readFileSync(coverageFile, 'utf8').split(/\r?\n/);
const filtered = lines.filter((line, index) => {
  if (line === '') {
    return false;
  }
  if (index === 0) {
    return true;
  }
  return !excludeRe.test(line);
});
fs.writeFileSync(coverageFile, `${filtered.join('\n')}\n`);
