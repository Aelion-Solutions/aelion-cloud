#!/usr/bin/env node
/**
 * Generate combined local HTML & terminal coverage reports across Go (pkg/updater, backend, daemon)
 * and TypeScript (shared, frontend) without external SaaS dependencies.
 *
 * Usage:
 *   yarn coverage:report            # run full test coverage + render HTML reports
 *   yarn coverage:report --no-run   # render HTML & summary from existing coverage files
 */
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const skipRun = process.argv.includes('--no-run');

if (!skipRun) {
  const result = spawnSync('yarn', ['test:coverage'], {
    cwd: root,
    stdio: 'inherit',
    shell: process.platform === 'win32',
  });
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
}

console.log('\n=== Aelion Cloud Local Coverage Reports ===\n');

for (const mod of ['pkg/updater', 'backend', 'daemon']) {
  const modDir = path.join(root, mod);
  const coverOut = path.join(modDir, 'coverage.out');
  const coverHtml = path.join(modDir, 'coverage.html');
  if (!fs.existsSync(coverOut)) {
    console.log(`- ${mod}: missing ${path.relative(root, coverOut)}`);
    continue;
  }

  execFileSync('go', ['tool', 'cover', '-html=coverage.out', '-o', 'coverage.html'], {
    cwd: modDir,
    stdio: 'inherit',
  });

  const funcOut = execFileSync('go', ['tool', 'cover', '-func=coverage.out'], {
    cwd: modDir,
    encoding: 'utf8',
  });
  const totalLine = funcOut
    .split(/\r?\n/)
    .map((line) => line.trim())
    .find((line) => line.startsWith('total:'));

  console.log(`- ${mod}: ${totalLine ?? 'ok'} -> ${coverHtml}`);
}

for (const mod of ['shared', 'frontend']) {
  const htmlReport = path.join(root, mod, 'coverage', 'index.html');
  const lcovReport = path.join(root, mod, 'coverage', 'lcov.info');
  if (fs.existsSync(htmlReport) && fs.existsSync(lcovReport)) {
    console.log(`- ${mod}: HTML -> ${htmlReport} (LCOV: ${lcovReport})`);
  } else {
    const missing = [];
    if (!fs.existsSync(htmlReport)) missing.push(path.relative(root, htmlReport));
    if (!fs.existsSync(lcovReport)) missing.push(path.relative(root, lcovReport));
    console.log(`- ${mod}: missing ${missing.join(', ')}`);
  }
}
