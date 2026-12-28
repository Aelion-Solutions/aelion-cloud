#!/usr/bin/env node
/**
 * Cross-platform backend Go fmt + golangci-lint helpers.
 */
import { execFileSync, spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '..');
const backendDir = path.join(repoRoot, 'backend');
const updaterDir = path.join(repoRoot, 'pkg', 'updater');
const fmtPaths = ['./cmd', './internal'];
const golangciLintVersion = '2.1.6';
const golangciLint = `github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v${golangciLintVersion}`;

function run(command, args, options = {}) {
  execFileSync(command, args, { cwd: backendDir, stdio: 'inherit', ...options });
}

function runCapture(command, args, cwd = backendDir) {
  return execFileSync(command, args, {
    cwd,
    encoding: 'utf8',
    stdio: ['pipe', 'pipe', 'inherit'],
  });
}

function fmt() {
  run('gofmt', ['-s', '-w', ...fmtPaths]);
  run('gofmt', ['-s', '-w', '.'], { cwd: updaterDir });
}

function fmtCheck() {
  const backendUnformatted = runCapture('gofmt', ['-s', '-l', ...fmtPaths]).trim();
  const updaterUnformatted = runCapture('gofmt', ['-s', '-l', '.'], updaterDir).trim();
  const lines = [
    ...backendUnformatted.split(/\r?\n/).filter(Boolean),
    ...updaterUnformatted.split(/\r?\n/).filter(Boolean).map((f) => `pkg/updater/${f}`),
  ];
  if (lines.length > 0) {
    console.error('::error::Unformatted Go files (run `yarn fmt:backend`):');
    for (const line of lines) {
      console.error(`  ${line}`);
    }
    process.exit(1);
  }
}

function hasLocalGolangciLint() {
  const probe = spawnSync('golangci-lint', ['--version'], {
    cwd: backendDir,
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

function vet() {
  run('go', ['vet', './...']);
  run('go', ['vet', './...'], { cwd: updaterDir });
}

function all() {
  fmtCheck();
  vet();
  golangci();
}

const usage = 'Usage: node scripts/backend-lint.mjs <fmt|fmt-check|golangci|vet|all>';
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
  case 'vet':
    vet();
    break;
  case 'all':
    all();
    break;
  default:
    console.error(usage);
    process.exit(1);
}
