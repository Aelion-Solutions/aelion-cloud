#!/usr/bin/env node
/**
 * Cross-platform daemon Go fmt + golangci-lint helpers.
 * Used by root package.json (Windows-safe; no make required).
 */
import { execFileSync, spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '..');
const daemonDir = path.join(repoRoot, 'daemon');
const fmtPaths = ['./cmd', './internal'];
const golangciLintVersion = '2.1.6';
const golangciLint = `github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v${golangciLintVersion}`;

function run(command, args, options = {}) {
  execFileSync(command, args, { cwd: daemonDir, stdio: 'inherit', ...options });
}

function runCapture(command, args) {
  return execFileSync(command, args, {
    cwd: daemonDir,
    encoding: 'utf8',
    stdio: ['pipe', 'pipe', 'inherit'],
  });
}

function fmt() {
  run('gofmt', ['-s', '-w', ...fmtPaths]);
}

function fmtCheck() {
  const unformatted = runCapture('gofmt', ['-s', '-l', ...fmtPaths]).trim();
  if (unformatted) {
    console.error('::error::Unformatted Go files (run `yarn fmt:daemon`):');
    for (const line of unformatted.split(/\r?\n/)) {
      if (line) console.error(`  ${line}`);
    }
    process.exit(1);
  }
}

function hasLocalGolangciLint() {
  const probe = spawnSync('golangci-lint', ['--version'], {
    cwd: daemonDir,
    stdio: 'pipe',
    encoding: 'utf8',
  });
  return probe.status === 0 && (probe.stdout || '').includes(golangciLintVersion);
}

function golangci() {
  if (hasLocalGolangciLint()) {
    run('golangci-lint', ['run', './...']);
    return;
  }
  run('go', ['run', golangciLint, 'run', './...'], {
    env: { ...process.env, GOWORK: 'off' },
  });
}

function all() {
  fmtCheck();
  golangci();
}

const usage = 'Usage: node scripts/daemon-lint.mjs <fmt|fmt-check|golangci|all>';
const command = process.argv[2];

switch (command) {
  case 'fmt':
    fmt();
    break;
  case 'fmt-check':
    fmtCheck();
    break;
  case 'golangci':
    golangci();
    break;
  case 'all':
    all();
    break;
  default:
    console.error(usage);
    process.exit(1);
}
