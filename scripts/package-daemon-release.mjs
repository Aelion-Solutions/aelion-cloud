#!/usr/bin/env node
/**
 * Package cross-compiled daemon binaries into release archives.
 * Usage: node scripts/package-daemon-release.mjs <version>
 */

import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';

const version = process.argv[2];
if (!version) {
  console.error('Usage: node scripts/package-daemon-release.mjs <version>');
  process.exit(1);
}

const binDir = join(process.cwd(), 'daemon', 'bin');
const outDir = join(process.cwd(), 'dist', 'release');
mkdirSync(outDir, { recursive: true });

const platforms = [
  { id: 'linux-amd64', ext: '' },
  { id: 'linux-arm64', ext: '' },
  { id: 'windows-amd64', ext: '.exe' },
];

const archives = [];

for (const { id, ext } of platforms) {
  const staging = mkdtempSync(join(tmpdir(), 'aelion-release-'));
  const daemonName = `aelion-daemon${ext}`;
  const ctlName = `daemonctl${ext}`;

  cpSync(join(binDir, `aelion-daemon-${id}${ext}`), join(staging, daemonName));
  cpSync(join(binDir, `daemonctl-${id}${ext}`), join(staging, ctlName));

  const archiveName = `aelion-daemon-${version}-${id}`;
  const archivePath = join(outDir, `${archiveName}${id.startsWith('windows') ? '.zip' : '.tar.gz'}`);

  if (id.startsWith('windows')) {
    execFileSync('zip', ['-j', archivePath, daemonName, ctlName], { cwd: staging });
  } else {
    execFileSync('tar', ['-czf', archivePath, '-C', staging, '.']);
  }

  archives.push(archivePath);
  rmSync(staging, { recursive: true, force: true });
}

const sumsPath = join(outDir, 'SHA256SUMS');
const byFile = new Map();
try {
  for (const line of readFileSync(sumsPath, 'utf8').split(/\r?\n/)) {
    const match = line.match(/^([0-9a-f]{64})\s{2}(.+)$/);
    if (match) byFile.set(match[2], match[1]);
  }
} catch (err) {
  if (err?.code !== 'ENOENT') throw err;
}
for (const archivePath of archives) {
  const hash = createHash('sha256').update(readFileSync(archivePath)).digest('hex');
  byFile.set(basename(archivePath), hash);
}
const sortedLines = [...byFile.entries()]
  .sort(([a], [b]) => a.localeCompare(b))
  .map(([file, hash]) => `${hash}  ${file}`);

writeFileSync(sumsPath, `${sortedLines.join('\n')}\n`);
console.log(`Packaged ${archives.length} archives in ${outDir}`);
