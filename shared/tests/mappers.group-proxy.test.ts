import { describe, expect, it } from 'vitest';
import { restCreateGroupToServiceInput, restUpdateGroupToServiceInput } from '../src/rest/mappers.js';

describe('restCreateGroupToServiceInput', () => {
  it('preserves proxyServerId/proxyRole stripped by proto GroupServerConfig', () => {
    const input = restCreateGroupToServiceInput({
      name: 'lobby',
      type: 'java',
      templateId: 'tpl1',
      scaling: {
        enabled: true,
        minInstances: 1,
        maxInstances: 2,
        cooldownPeriod: 30,
        schedule: [],
      },
      serverConfig: {
        memory: 1024,
        maxPlayers: 20,
        software: 'paper',
        version: '1.21.11',
        proxyMode: true,
        proxyServerId: 'proxy-abc',
        proxyRole: 'lobby',
        autoStart: true,
      },
    });

    const cfg = input.serverConfig as Record<string, unknown>;
    expect(cfg.proxyServerId).toBe('proxy-abc');
    expect(cfg.proxyRole).toBe('lobby');
    expect(cfg.software).toBe('paper');
    expect(cfg.version).toBe('1.21.11');
    expect(cfg.proxyMode).toBe(true);
    expect(cfg.memory).toBe(1024);
  });
});

describe('restUpdateGroupToServiceInput', () => {
  it('preserves proxy fields on serverConfig patch', () => {
    const input = restUpdateGroupToServiceInput({
      serverConfig: {
        memory: 2048,
        maxPlayers: 40,
        proxyServerId: 'proxy-xyz',
        proxyRole: 'backend',
      },
    });
    const cfg = input.serverConfig as Record<string, unknown>;
    expect(cfg.proxyServerId).toBe('proxy-xyz');
    expect(cfg.proxyRole).toBe('backend');
    expect(cfg.memory).toBe(2048);
  });
});
