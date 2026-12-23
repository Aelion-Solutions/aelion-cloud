import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it, vi } from 'vitest';
import {
  DEFAULT_PROTOC_GEN_CONNECT_GO_VERSION,
  DEFAULT_PROTOC_GEN_GO_VERSION,
  buildInstallTargets,
  formatGoBinDir,
  installProtoPlugins,
  resolveGoBinary,
  resolvePluginVersions,
} from '../../scripts/install-proto-plugins.mjs';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

describe('install-proto-plugins helpers', () => {
  it('pins default plugin versions', () => {
    expect(resolvePluginVersions({})).toEqual({
      protocGenGo: DEFAULT_PROTOC_GEN_GO_VERSION,
      protocGenConnectGo: DEFAULT_PROTOC_GEN_CONNECT_GO_VERSION,
    });
    expect(DEFAULT_PROTOC_GEN_GO_VERSION).toBe('v1.36.11');
    expect(DEFAULT_PROTOC_GEN_CONNECT_GO_VERSION).toBe('v1.20.0');
  });

  it('allows env overrides for pinned versions', () => {
    expect(
      resolvePluginVersions({
        PROTOC_GEN_GO_VERSION: 'v9.9.9',
        PROTOC_GEN_CONNECT_GO_VERSION: 'v8.8.8',
      }),
    ).toEqual({
      protocGenGo: 'v9.9.9',
      protocGenConnectGo: 'v8.8.8',
    });
  });

  it('builds go install targets with exact pins', () => {
    expect(buildInstallTargets({
      protocGenGo: 'v1.36.11',
      protocGenConnectGo: 'v1.20.0',
    })).toEqual([
      'google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11',
      'connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.20.0',
    ]);
  });

  it('resolves the go binary name per platform', () => {
    expect(resolveGoBinary('win32')).toBe('go.exe');
    expect(resolveGoBinary('linux')).toBe('go');
  });

  it('formats the first GOPATH entry with a native bin join', () => {
    expect(formatGoBinDir('/home/dev/go:/extra/go', ':')).toBe(
      path.join('/home/dev/go', 'bin'),
    );
    expect(formatGoBinDir('C:\\go;D:\\go', ';')).toBe(
      path.join('C:\\go', 'bin'),
    );
    expect(formatGoBinDir('   ')).toBeNull();
  });
});

describe('installProtoPlugins', () => {
  it('exits with an error when go is missing', () => {
    const error = vi.fn();
    const spawn = vi.fn().mockReturnValue({ status: 1, stdout: '', stderr: 'not found' });

    const code = installProtoPlugins({
      platform: 'linux',
      spawn,
      error,
      log: vi.fn(),
    });

    expect(code).toBe(1);
    expect(error).toHaveBeenCalledWith(
      'error: go is required to install protoc-gen-go and protoc-gen-connect-go',
    );
    expect(spawn).toHaveBeenCalledTimes(1);
    expect(spawn).toHaveBeenCalledWith('go', ['version'], expect.any(Object));
  });

  it('installs both pinned plugins when go is available', () => {
    const log = vi.fn();
    const spawn = vi.fn((command, args) => {
      if (args[0] === 'version') {
        return { status: 0, stdout: 'go version go1.26.1 linux/amd64' };
      }
      if (args[0] === 'env' && args[1] === 'GOPATH') {
        return { status: 0, stdout: '/tmp/gopath:/other\n' };
      }
      if (args[0] === 'install') {
        return { status: 0 };
      }
      return { status: 1 };
    });

    const code = installProtoPlugins({
      platform: 'linux',
      env: {},
      spawn,
      log,
      error: vi.fn(),
    });

    expect(code).toBe(0);
    expect(spawn).toHaveBeenCalledWith(
      'go',
      ['install', 'google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11'],
      expect.any(Object),
    );
    expect(spawn).toHaveBeenCalledWith(
      'go',
      ['install', 'connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.20.0'],
      expect.any(Object),
    );
    expect(log).toHaveBeenCalledWith(
      `OK: ensure ${path.join('/tmp/gopath', 'bin')} is on PATH`,
    );
  });
});

describe('shared build scripts', () => {
  it('does not run buf generate from the default shared build', () => {
    const pkg = JSON.parse(
      readFileSync(path.join(repoRoot, 'shared/package.json'), 'utf8'),
    );

    expect(pkg.scripts.build).not.toMatch(/proto:generate|buf generate/);
    expect(pkg.scripts.build).toBe('tsc');
    expect(pkg.scripts['build:with-proto']).toContain('proto:generate');
    expect(pkg.scripts['proto:generate']).toContain('buf generate');
  });
});
