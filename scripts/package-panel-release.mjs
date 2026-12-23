#!/usr/bin/env node
/**
 * Package cross-compiled panel binaries into release archives.
 * Usage: node scripts/package-panel-release.mjs <version>
 */
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';

const version = process.argv[2];
if (!version) {
  console.error('Usage: node scripts/package-panel-release.mjs <version>');
  process.exit(1);
}

const binDir = join(process.cwd(), 'backend', 'bin');
const outDir = join(process.cwd(), 'dist', 'release');
mkdirSync(outDir, { recursive: true });

const platforms = [
  { id: 'linux-amd64', ext: '' },
  { id: 'linux-arm64', ext: '' },
  { id: 'windows-amd64', ext: '.exe' },
];

const archives = [];

for (const { id, ext } of platforms) {
  const src = join(binDir, `aelion-panel-${id}${ext}`);
  if (!existsSync(src)) {
    console.error(`missing ${src}`);
    process.exit(1);
  }
  const staging = mkdtempSync(join(tmpdir(), 'aelion-panel-release-'));
  const panelName = `aelion-panel${ext}`;
  cpSync(src, join(staging, panelName));

  const archiveName = `aelion-panel-${version}-${id}`;
  const archivePath = join(outDir, `${archiveName}${id.startsWith('windows') ? '.zip' : '.tar.gz'}`);

  if (id.startsWith('windows')) {
    execFileSync('zip', ['-j', archivePath, panelName], { cwd: staging });
  } else {
    execFileSync('tar', ['-czf', archivePath, '-C', staging, '.']);
  }

  archives.push(archivePath);
  rmSync(staging, { recursive: true, force: true });
}

const sumsPath = join(outDir, 'SHA256SUMS');
const existing = existsSync(sumsPath) ? readFileSync(sumsPath, 'utf8') : '';
const checksumLines = archives.map((archivePath) => {
  const hash = createHash('sha256').update(readFileSync(archivePath)).digest('hex');
  return `${hash}  ${basename(archivePath)}`;
});
writeFileSync(sumsPath, `${existing}${existing && !existing.endsWith('\n') ? '\n' : ''}${checksumLines.join('\n')}\n`);
console.log(`Packaged ${archives.length} panel archives in ${outDir}`);
