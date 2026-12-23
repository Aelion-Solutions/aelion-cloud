#!/usr/bin/env node
/**
 * Install local buf/protoc plugins used by `yarn proto:generate`.
 * Pins match daemon go.mod / committed generated headers.
 */
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const DEFAULT_PROTOC_GEN_GO_VERSION = 'v1.36.11';
export const DEFAULT_PROTOC_GEN_CONNECT_GO_VERSION = 'v1.20.0';

export function resolvePluginVersions(env = process.env) {
  return {
    protocGenGo: env.PROTOC_GEN_GO_VERSION ?? DEFAULT_PROTOC_GEN_GO_VERSION,
    protocGenConnectGo: env.PROTOC_GEN_CONNECT_GO_VERSION ?? DEFAULT_PROTOC_GEN_CONNECT_GO_VERSION,
  };
}

export function resolveGoBinary(platform = process.platform) {
  return platform === 'win32' ? 'go.exe' : 'go';
}

export function pathListDelimiter(platform = process.platform) {
  return platform === 'win32' ? ';' : ':';
}

export function formatGoBinDir(gopathStdout, delimiter = path.delimiter) {
  const first = String(gopathStdout ?? '')
    .trim()
    .split(delimiter)
    .map((entry) => entry.trim())
    .find(Boolean);

  if (!first) {
    return null;
  }

  return path.join(first, 'bin');
}

export function buildInstallTargets(versions = resolvePluginVersions()) {
  return [
    `google.golang.org/protobuf/cmd/protoc-gen-go@${versions.protocGenGo}`,
    `connectrpc.com/connect/cmd/protoc-gen-connect-go@${versions.protocGenConnectGo}`,
  ];
}

/**
 * @param {{
 *   env?: NodeJS.ProcessEnv,
 *   platform?: NodeJS.Platform,
 *   spawn?: typeof spawnSync,
 *   log?: (...args: unknown[]) => void,
 *   error?: (...args: unknown[]) => void,
 * }} [options]
 */
export function installProtoPlugins(options = {}) {
  const env = options.env ?? process.env;
  const platform = options.platform ?? process.platform;
  const spawn = options.spawn ?? spawnSync;
  const log = options.log ?? console.log;
  const error = options.error ?? console.error;
  const goBin = resolveGoBinary(platform);
  const versions = resolvePluginVersions(env);
  const targets = buildInstallTargets(versions);

  const goCheck = spawn(goBin, ['version'], { encoding: 'utf8', env });
  if ((goCheck.status ?? 1) !== 0) {
    error('error: go is required to install protoc-gen-go and protoc-gen-connect-go');
    return 1;
  }

  log(`Installing protoc-gen-go@${versions.protocGenGo}`);
  const goPlugin = spawn(goBin, ['install', targets[0]], { stdio: 'inherit', env });
  if (goPlugin.error) {
    throw goPlugin.error;
  }
  if ((goPlugin.status ?? 1) !== 0) {
    return goPlugin.status ?? 1;
  }

  log(`Installing protoc-gen-connect-go@${versions.protocGenConnectGo}`);
  const connectPlugin = spawn(goBin, ['install', targets[1]], { stdio: 'inherit', env });
  if (connectPlugin.error) {
    throw connectPlugin.error;
  }
  if ((connectPlugin.status ?? 1) !== 0) {
    return connectPlugin.status ?? 1;
  }

  const gopath = spawn(goBin, ['env', 'GOPATH'], { encoding: 'utf8', env });
  const bin = formatGoBinDir(gopath.stdout, pathListDelimiter(platform));
  if (bin) {
    log(`OK: ensure ${bin} is on PATH`);
  } else {
    log('OK: ensure $(go env GOPATH)/bin is on PATH');
  }

  return 0;
}

const isDirectRun = process.argv[1]
  && path.resolve(fileURLToPath(import.meta.url)) === path.resolve(process.argv[1]);

if (isDirectRun) {
  process.exit(installProtoPlugins());
}
