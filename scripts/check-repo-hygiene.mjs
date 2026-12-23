import fs from 'node:fs';
import path from 'node:path';
import { execFileSync, spawnSync } from 'node:child_process';

const repoRoot = process.cwd();

const ignoredDirectories = new Set([
  '.git',
  '.yarn',
  'node_modules',
  'dist',
  'build',
  'out',
  'coverage',
  '.next',
  'bin',
  'bundle',
]);

const blockedPathPatterns = [
  /^\.github\/.*instructions.*\.md$/i,
  /^.*_INSTRUCTIONS\.md$/,
  /^API_KEY_AI$/,
  /^alex_notes(?:\/|$)/,
  /^\.copilot(?:\/|$)/,
  /^\.cursor(?:\/|$)/,
  /^\.claude(?:\/|$)/,
  /^\.windsurf(?:\/|$)/,
  /^.*\.instructions\.md$/,
  /^.*\.prompt\.md$/,
  /^.*\.agent\.md$/,
  /^SKILL\.md$/,
  /^.*\/token\.txt$/,
  /^shared\/src\/.*\.js$/,
  /^shared\/src\/.*\.d\.ts$/,
  /^shared\/src\/.*\.(?:js|d\.ts)\.map$/,
];

/** Intentional tracked exceptions under otherwise-blocked local-tooling trees. */
const blockedPathExceptions = new Set([
  '.cursor/BUGBOT.md',
  '.cursor/rules/typespec-no-hand-edit.mdc',
]);

function shouldSkipDirectory(relativePath) {
  if (!relativePath) {
    return false;
  }

  return relativePath
    .split('/')
    .some((segment) => ignoredDirectories.has(segment));
}

function walk(currentPath, relativePath = '') {
  if (shouldSkipDirectory(relativePath)) {
    return [];
  }

  const entries = fs.readdirSync(currentPath, { withFileTypes: true });
  const files = [];

  for (const entry of entries) {
    const nextRelativePath = relativePath ? `${relativePath}/${entry.name}` : entry.name;
    const nextAbsolutePath = path.join(currentPath, entry.name);

    if (entry.isDirectory()) {
      files.push(...walk(nextAbsolutePath, nextRelativePath));
      continue;
    }

    files.push(nextRelativePath);
  }

  return files;
}

function listCandidateFiles() {
  try {
    const output = execFileSync(
      'git',
      ['ls-files', '--cached', '--others', '--exclude-standard'],
      {
        cwd: repoRoot,
        encoding: 'utf8',
      },
    );

    return output
      .split(/\r?\n/u)
      .map((line) => line.trim())
      .filter((line) => line.length > 0)
      .filter((filePath) => fs.existsSync(path.join(repoRoot, filePath)))
      ;
  } catch {
    return walk(repoRoot);
  }
}

const files = listCandidateFiles();
const blockedFiles = files.filter(
  (filePath) =>
    !blockedPathExceptions.has(filePath) &&
    blockedPathPatterns.some((pattern) => pattern.test(filePath)),
);

if (blockedFiles.length > 0) {
  console.error('Blocked local-only files found in the repository tree:');
  for (const filePath of blockedFiles) {
    console.error(`- ${filePath}`);
  }
  process.exit(1);
}

console.log('Repository hygiene check passed.');

const generatedPaths = [
  'spec/gen',
  'spec/emitters/proto',
  'spec/emitters/openapi',
  'openapi',
  'shared/src/project.ts',
  'backend/internal/project/project_gen.go',
  'shared/src/generated',
  'daemon/gen/go',
  'backend/gen/go',
  'backend/internal/store/db',
  'backend/internal/generated/mappers',
];

try {
  const result = spawnSync('yarn', ['codegen'], {
    cwd: repoRoot,
    stdio: 'pipe',
    shell: process.platform === 'win32',
  });
  if (result.status !== 0) {
    throw Object.assign(new Error('yarn codegen failed'), result);
  }
} catch (error) {
  console.error('Failed to run yarn codegen during hygiene check.');
  if (error.stdout) {
    console.error(error.stdout.toString());
  }
  if (error.stderr) {
    console.error(error.stderr.toString());
  }
  process.exit(1);
}

const stalePaths = [];
for (const relPath of generatedPaths) {
  try {
    execFileSync('git', ['diff', '--quiet', '--', relPath], {
      cwd: repoRoot,
      stdio: 'pipe',
    });
  } catch {
    stalePaths.push(relPath);
  }
}

if (stalePaths.length > 0) {
  console.error('Generated outputs are stale:');
  for (const relPath of stalePaths) {
    console.error(`- ${relPath}`);
  }
  try {
    execFileSync('git', ['--no-pager', 'diff', '--stat', '--', ...stalePaths], {
      cwd: repoRoot,
      stdio: 'inherit',
    });
  } catch {
    // diff --stat still prints; ignore a non-zero exit from --stat itself.
  }
  console.error('Run yarn codegen and commit the results.');
  process.exit(1);
}

console.log('Codegen freshness check passed.');
