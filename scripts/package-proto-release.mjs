#!/usr/bin/env node
/**
 * Package versioned protobuf definitions (proto/ + proto/buf.yaml) into a release tarball.
 * Usage: node scripts/package-proto-release.mjs [version]
 */
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';

const version = (process.argv[2] ?? '').trim();
const protoDir = join(process.cwd(), 'proto');
const outDir = join(process.cwd(), 'dist', 'release');
mkdirSync(outDir, { recursive: true });

const staging = mkdtempSync(join(tmpdir(), 'aelion-proto-release-'));
try {
  const stagedProtoDir = join(staging, 'proto');
  cpSync(protoDir, stagedProtoDir, {
    recursive: true,
    filter: (src) => {
      if (src === protoDir) return true;
      return !basename(src).startsWith('.');
    },
  });

  // Verify the staged module manifest exists before archiving.
  statSync(join(stagedProtoDir, 'buf.yaml'));

  const archiveName = version
    ? `aelion-cloud-proto-${version}.tar.gz`
    : 'aelion-cloud-proto.tar.gz';
  const archivePath = join(outDir, archiveName);
  execFileSync('tar', ['-czf', archivePath, '-C', staging, 'proto']);

  const hash = createHash('sha256').update(readFileSync(archivePath)).digest('hex');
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
  byFile.set(basename(archivePath), hash);
  const sortedLines = [...byFile.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([file, h]) => `${h}  ${file}`);
  writeFileSync(sumsPath, `${sortedLines.join('\n')}\n`, 'utf8');
  console.log(`Packaged ${basename(archivePath)} in ${outDir}`);
} finally {
  rmSync(staging, { recursive: true, force: true });
}
