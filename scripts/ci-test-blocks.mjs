import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const ALL_BLOCKS = ['shared', 'backend', 'frontend', 'daemon'];
const PRIMARY_NODE = '24';
const LEGACY_NODE = '22';

const FULL_QUALITY = Object.freeze({
  run_quality: true,
  run_proto: true,
  run_shared: true,
  run_backend: true,
  run_frontend: true,
  run_daemon: true,
  run_build: true,
  need_shared_build: true,
  need_go: true,
});

function envBool(name) {
  return process.env[name] === 'true';
}

function fromEnvOrOption(options, key, envName) {
  if (Object.prototype.hasOwnProperty.call(options, key)) {
    return Boolean(options[key]);
  }
  return envBool(envName);
}

/**
 * Resolve src/tests flags. When fine-grained flags are absent, fall back to the
 * whole-package CHANGED_* filter (treat as both src and tests) so older callers
 * and unit tests keep working.
 */
function resolvePackageChange(options, pkg) {
  const srcKey = `${pkg}Src`;
  const testsKey = `${pkg}Tests`;
  const legacyKey = pkg;
  const srcEnv = `CHANGED_${pkg.toUpperCase()}_SRC`;
  const testsEnv = `CHANGED_${pkg.toUpperCase()}_TESTS`;
  const legacyEnv = `CHANGED_${pkg.toUpperCase()}`;

  const hasSrcOpt = Object.prototype.hasOwnProperty.call(options, srcKey);
  const hasTestsOpt = Object.prototype.hasOwnProperty.call(options, testsKey);
  const hasLegacyOpt = Object.prototype.hasOwnProperty.call(options, legacyKey);
  const hasSrcEnv = process.env[srcEnv] !== undefined;
  const hasTestsEnv = process.env[testsEnv] !== undefined;

  if (hasSrcOpt || hasTestsOpt || hasSrcEnv || hasTestsEnv) {
    return {
      src: fromEnvOrOption(options, srcKey, srcEnv),
      tests: fromEnvOrOption(options, testsKey, testsEnv),
    };
  }

  // Legacy: whole-package true → both src and tests (preserves old fan-out).
  const legacy = fromEnvOrOption(options, legacyKey, legacyEnv);
  if (hasLegacyOpt || process.env[legacyEnv] !== undefined) {
    return { src: legacy, tests: legacy };
  }

  return { src: false, tests: false };
}

export function readChangedFlags(options = {}) {
  const shared = resolvePackageChange(options, 'shared');
  const backend = resolvePackageChange(options, 'backend');
  const frontend = resolvePackageChange(options, 'frontend');
  const daemon = resolvePackageChange(options, 'daemon');

  return {
    proto: fromEnvOrOption(options, 'proto', 'CHANGED_PROTO'),
    spec: fromEnvOrOption(options, 'spec', 'CHANGED_SPEC'),
    sharedSrc: shared.src,
    sharedTests: shared.tests,
    backendSrc: backend.src,
    backendTests: backend.tests,
    frontendSrc: frontend.src,
    frontendTests: frontend.tests,
    daemonSrc: daemon.src,
    daemonTests: daemon.tests,
    // Convenience: any change under the package.
    shared: shared.src || shared.tests,
    backend: backend.src || backend.tests,
    frontend: frontend.src || frontend.tests,
    daemon: daemon.src || daemon.tests,
    root: fromEnvOrOption(options, 'root', 'CHANGED_ROOT'),
    ci: fromEnvOrOption(options, 'ci', 'CHANGED_CI'),
  };
}

export function resolveFullSuite(options = {}) {
  if (Object.prototype.hasOwnProperty.call(options, 'fullSuite')) {
    return Boolean(options.fullSuite);
  }
  return envBool('CI_FULL_SUITE') || process.argv.includes('--full');
}

export function computeTestBlocks(options = {}) {
  const fullSuite = resolveFullSuite(options);

  if (fullSuite) {
    return ALL_BLOCKS;
  }

  const flags = readChangedFlags(options);

  // Shared contracts (src), TypeSpec, proto, lockfile/tooling, or workflow edits → everything.
  if (flags.proto || flags.spec || flags.sharedSrc || flags.root || flags.ci) {
    return ALL_BLOCKS;
  }

  // Any change in a subapp (src or tests) → that package's full suite only.
  const selected = [];
  if (flags.backend) selected.push('backend');
  if (flags.frontend) selected.push('frontend');
  if (flags.daemon) selected.push('daemon');
  if (flags.sharedTests) selected.push('shared');

  return selected;
}

function isWideChange(flags) {
  return flags.proto || flags.spec || flags.sharedSrc || flags.root || flags.ci;
}

/**
 * True when only test trees changed (no matching src, and not a wide change).
 */
export function isTestOnlyChange(flags) {
  if (isWideChange(flags)) {
    return false;
  }
  const anyTests =
    flags.sharedTests || flags.backendTests || flags.frontendTests || flags.daemonTests;
  if (!anyTests) {
    return false;
  }
  return !(flags.sharedSrc || flags.backendSrc || flags.frontendSrc || flags.daemonSrc);
}

function qualityFromFlags(flags) {
  if (isTestOnlyChange(flags)) {
    const run_shared = flags.sharedTests;
    const run_backend = flags.backendTests;
    const run_frontend = flags.frontendTests;
    const run_daemon = flags.daemonTests;
    const run_quality = [run_shared, run_backend, run_frontend, run_daemon].some(Boolean);

    return {
      run_quality,
      run_proto: false,
      run_shared,
      run_backend,
      run_frontend,
      run_daemon,
      run_build: false,
      // Backend/frontend tests still need compiled shared for vitest imports.
      need_shared_build: run_backend || run_frontend || run_shared,
      need_go: run_backend || run_daemon,
    };
  }

  const wide = isWideChange(flags);
  const run_shared = wide || flags.backend || flags.frontend || flags.shared;
  const run_backend = wide || flags.backend;
  const run_frontend = wide || flags.frontend;
  const run_daemon = wide || flags.daemon || flags.proto;
  const run_proto = Boolean(flags.proto || flags.spec);
  const run_quality = [run_shared, run_backend, run_frontend, run_daemon, run_proto].some(Boolean);

  return {
    run_quality,
    run_proto,
    run_shared,
    run_backend,
    run_frontend,
    run_daemon,
    run_build: run_quality,
    need_shared_build: run_shared || run_backend || run_frontend,
    need_go: run_backend || run_daemon || run_proto,
  };
}

/**
 * Path-aware quality / build plan for devel; full when CI_FULL_SUITE.
 */
export function computeQualityPlan(options = {}) {
  if (resolveFullSuite(options)) {
    return { ...FULL_QUALITY };
  }
  return qualityFromFlags(readChangedFlags(options));
}

/** Primary test/build matrix is always Node 24. */
export function computeNodeMatrix() {
  return [PRIMARY_NODE];
}

export function planTestBlocks(options = {}) {
  const fullSuite = resolveFullSuite(options);
  const blocks = computeTestBlocks({ ...options, fullSuite });
  const quality = computeQualityPlan({ ...options, fullSuite });
  const nodeVersions = computeNodeMatrix();

  return {
    blocks,
    test_matrix: JSON.stringify(blocks),
    run_tests: String(blocks.length > 0),
    full_suite: String(fullSuite),
    node_matrix: JSON.stringify(nodeVersions),
    // Stable gate: one Node 22 compat test job + one Node 22 build (not NxM matrix).
    run_node22: String(fullSuite),
    legacy_node: LEGACY_NODE,
    primary_node: PRIMARY_NODE,
    run_quality: String(quality.run_quality),
    run_proto: String(quality.run_proto),
    run_shared: String(quality.run_shared),
    run_backend: String(quality.run_backend),
    run_frontend: String(quality.run_frontend),
    run_daemon: String(quality.run_daemon),
    run_build: String(quality.run_build),
    need_shared_build: String(quality.need_shared_build),
    need_go: String(quality.need_go),
  };
}

function main() {
  const plan = planTestBlocks();
  const githubOutput =
    process.argv.find((arg) => arg.startsWith('--github-output='))?.slice('--github-output='.length)
    ?? process.env.GITHUB_OUTPUT;

  if (githubOutput) {
    for (const [key, value] of Object.entries(plan)) {
      if (key === 'blocks') continue;
      fs.appendFileSync(githubOutput, `${key}=${value}\n`);
    }
  }

  if (process.argv.includes('--json')) {
    console.log(JSON.stringify(plan, null, 2));
    return;
  }

  if (plan.blocks.length === 0) {
    console.log('(no test blocks)');
    return;
  }

  console.log(plan.blocks.join(' '));
}

const isDirectRun =
  process.argv[1] != null &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);

if (isDirectRun) {
  main();
}
