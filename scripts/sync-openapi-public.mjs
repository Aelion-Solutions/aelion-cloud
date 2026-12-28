#!/usr/bin/env node
/**
 * Copy generated OpenAPI YAML and JSON files into frontend/public/openapi (or a
 * custom target directory via --out <dir>) so static exports and embedded panel
 * binaries serve /openapi/openapi.{yaml,json} with HTTP 200.
 */
import { execFileSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

function resolveTargetDir(argv = process.argv.slice(2)) {
  const outIdx = argv.indexOf('--out');
  if (outIdx !== -1 && argv[outIdx + 1]) {
    return path.resolve(repoRoot, argv[outIdx + 1]);
  }
  return path.join(repoRoot, 'frontend', 'public', 'openapi');
}

export function syncOpenApiToDir(targetDir = path.join(repoRoot, 'frontend', 'public', 'openapi')) {
  const primaryYaml = path.join(repoRoot, 'openapi', 'openapi.yaml');
  const fallbackYaml = path.join(repoRoot, 'spec', 'emitters', 'openapi', 'openapi.yaml');
  const primaryJson = path.join(repoRoot, 'openapi', 'openapi.json');

  if (!existsSync(primaryYaml) || !existsSync(primaryJson)) {
    const syncScript = path.join(repoRoot, 'spec', 'emitters', 'openapi', 'sync.mjs');
    if (existsSync(fallbackYaml) && existsSync(syncScript)) {
      execFileSync(process.execPath, [syncScript], { cwd: repoRoot, stdio: 'inherit' });
    }
  }

  const sourceYaml = existsSync(primaryYaml) ? primaryYaml : fallbackYaml;
  if (!existsSync(sourceYaml)) {
    throw new Error(`Missing OpenAPI YAML source (checked ${primaryYaml} and ${fallbackYaml})`);
  }
  if (!existsSync(primaryJson)) {
    throw new Error(`Missing OpenAPI JSON source (${primaryJson})`);
  }

  mkdirSync(targetDir, { recursive: true });
  copyFileSync(sourceYaml, path.join(targetDir, 'openapi.yaml'));
  copyFileSync(primaryJson, path.join(targetDir, 'openapi.json'));

  console.log(`Synced OpenAPI specs → ${path.relative(repoRoot, targetDir)}`);
}

const isDirectRun =
  process.argv[1] != null &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);

if (isDirectRun) {
  syncOpenApiToDir(resolveTargetDir());
}
