#!/usr/bin/env node
/**
 * Foreground daemon launcher for local/agent terminals.
 * Ensures LOG_LEVEL + console mirroring so slog lines show in the terminal panel.
 */
import { spawn } from 'node:child_process';
import { access } from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const env = { ...process.env };

if (!env.LOG_LEVEL) {
  env.LOG_LEVEL = 'debug';
}
if (env.AELION_LOG_CONSOLE !== '0') {
  env.AELION_LOG_CONSOLE = '1';
}
if (!env.AELION_SFTP_ENABLED) {
  env.AELION_SFTP_ENABLED = 'true';
}

if (!env.AELION_RPC_TLS_CA) {
  const ca = path.join(root, 'docker', 'certs', 'caddy-local-root.crt');
  try {
    await access(ca);
    env.AELION_RPC_TLS_CA = ca;
  } catch {
    // optional local Caddy PKI
  }
}

const goBin = process.platform === 'win32' ? 'go.exe' : 'go';
const child = spawn(goBin, ['run', './cmd/aelion-daemon'], {
  cwd: path.join(root, 'daemon'),
  env,
  stdio: 'inherit',
  windowsHide: true,
});

child.on('exit', (code, signal) => {
  if (signal) {
    process.exit(1);
  }
  process.exit(code ?? 0);
});
