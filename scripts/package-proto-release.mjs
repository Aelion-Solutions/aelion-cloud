#!/usr/bin/env node
/**
 * Package versioned protobuf definitions (proto/ + proto/buf.yaml) into a release tarball.
 * Usage: node scripts/package-proto-release.mjs [version]
 */
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import {
  appendFileSync,
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  statSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';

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

  const archivePath = join(outDir, 'aelion-cloud-proto.tar.gz');
  execFileSync('tar', ['-czf', archivePath, '-C', staging, 'proto']);

  const hash = createHash('sha256').update(readFileSync(archivePath)).digest('hex');
  const sumsPath = join(outDir, 'SHA256SUMS');
  appendFileSync(sumsPath, `${hash}  ${basename(archivePath)}\n`, 'utf8');
  console.log(`Packaged ${basename(archivePath)} in ${outDir}`);
} finally {
  rmSync(staging, { recursive: true, force: true });
}
