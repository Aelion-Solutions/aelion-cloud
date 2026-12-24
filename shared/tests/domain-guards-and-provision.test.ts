import { describe, it, expect } from 'vitest'
import {
  ServerSoftware,
  ServerType,
} from '../src/generated/aelion/cloud/v2/types/server_pb.js'
import {
  defaultSoftwareForServerType,
  defaultVersionForServerSoftware,
  inferProvisionedServerType,
  isGroupScalableSoftware,
  isProxySoftware,
  supportsProxyMode,
  supportsRemoteVersionLookup,
} from '../src/domain/server-guards.js'
import {
  isProvisionValueDefined,
  mergeProvisionLayers,
} from '../src/domain/server-provision-config.js'
import {
  getPrimaryConfigFile,
  getServerProfileMetadata,
  serverSoftwareFromDbKey,
} from '../src/domain/server-profiles/index.js'
import {
  DEFAULT_SOFTWARE_STARTING_RESOURCES,
  getStartingResourcesForSoftware,
  resolveSoftwareStartingResourcesMap,
} from '../src/domain/software-resources.js'

describe('server-guards', () => {
  it('identifies proxy software and proxy-mode support', () => {
    expect(isProxySoftware(ServerSoftware.VELOCITY)).toBe(true)
    expect(isProxySoftware(ServerSoftware.BUNGEECORD)).toBe(true)
    expect(isProxySoftware(ServerSoftware.PAPER)).toBe(false)
    expect(isProxySoftware(ServerSoftware.CUSTOM)).toBe(false)

    expect(supportsProxyMode(ServerSoftware.VELOCITY)).toBe(false)
    expect(supportsProxyMode(ServerSoftware.BUNGEECORD)).toBe(false)
    expect(supportsProxyMode(ServerSoftware.PAPER)).toBe(true)
    expect(supportsProxyMode(ServerSoftware.FABRIC)).toBe(true)
  })

  it('classifies group-scalable and remote-version-lookup software', () => {
    expect(isGroupScalableSoftware(ServerSoftware.PAPER)).toBe(true)
    expect(isGroupScalableSoftware(ServerSoftware.VELOCITY)).toBe(true)
    expect(isGroupScalableSoftware(ServerSoftware.BUNGEECORD)).toBe(true)
    expect(isGroupScalableSoftware(ServerSoftware.CUSTOM)).toBe(true)
    expect(isGroupScalableSoftware(ServerSoftware.FORGE)).toBe(false)
    expect(isGroupScalableSoftware(ServerSoftware.FABRIC)).toBe(false)
    expect(isGroupScalableSoftware(ServerSoftware.VANILLA)).toBe(false)

    for (const sw of [
      ServerSoftware.PAPER,
      ServerSoftware.VELOCITY,
      ServerSoftware.BUNGEECORD,
      ServerSoftware.VANILLA,
      ServerSoftware.FABRIC,
      ServerSoftware.FORGE,
    ]) {
      expect(supportsRemoteVersionLookup(sw)).toBe(true)
    }
    expect(supportsRemoteVersionLookup(ServerSoftware.CUSTOM)).toBe(false)
    expect(supportsRemoteVersionLookup(ServerSoftware.UNSPECIFIED)).toBe(false)
  })

  it('infers provisioned server type and defaults', () => {
    expect(inferProvisionedServerType(ServerSoftware.VELOCITY)).toBe(ServerType.PROXY)
    expect(inferProvisionedServerType(ServerSoftware.BUNGEECORD)).toBe(ServerType.PROXY)
    expect(inferProvisionedServerType(ServerSoftware.PAPER)).toBe(ServerType.JAVA)

    expect(defaultSoftwareForServerType(ServerType.PROXY)).toBe(ServerSoftware.VELOCITY)
    expect(defaultSoftwareForServerType(ServerType.JAVA)).toBe(ServerSoftware.PAPER)
    expect(defaultSoftwareForServerType(ServerType.LOBBY)).toBe(ServerSoftware.PAPER)

    expect(defaultVersionForServerSoftware(ServerSoftware.VELOCITY)).toBe('latest')
    expect(defaultVersionForServerSoftware(ServerSoftware.BUNGEECORD)).toBe('latest')
    expect(defaultVersionForServerSoftware(ServerSoftware.PAPER)).toBe('1.21.1')
  })
})

describe('server-provision-config', () => {
  it('evaluates defined provision values accurately', () => {
    expect(isProvisionValueDefined(undefined)).toBe(false)
    expect(isProvisionValueDefined(null)).toBe(false)
    expect(isProvisionValueDefined('')).toBe(false)
    expect(isProvisionValueDefined('   ')).toBe(false)
    expect(isProvisionValueDefined([])).toBe(false)
    expect(isProvisionValueDefined({})).toBe(false)

    expect(isProvisionValueDefined('1.21.1')).toBe(true)
    expect(isProvisionValueDefined(['-Xms1G'])).toBe(true)
    expect(isProvisionValueDefined({ EULA: 'true' })).toBe(true)
    expect(isProvisionValueDefined(0)).toBe(true)
    expect(isProvisionValueDefined(false)).toBe(true)
  })

  it('merges layers with group > template > instance precedence', () => {
    const merged = mergeProvisionLayers(
      {
        version: '1.20.4',
        software: 'vanilla',
        memory: 1024,
        maxPlayers: 10,
        disk: 5120,
        cores: 1,
        javaPath: '/usr/bin/java',
        jvmArgs: ['-Xms512M'],
        serverArgs: ['--nogui'],
        environment: { INSTANCE: '1' },
        autoStart: false,
        restartOnCrash: false,
        maxRestarts: 1,
        customJarUrl: 'https://example.test/instance.jar',
        proxyMode: false,
      },
      {
        version: '   ',
        software: 'paper',
        memory: 2048,
        jvmArgs: [],
        environment: { TEMPLATE: '1' },
        autoStart: true,
      },
      {
        software: '',
        memory: 4096,
        maxPlayers: 50,
        environment: {},
        proxyMode: true,
      },
    )

    expect(merged).toEqual({
      version: '1.20.4',
      software: 'paper',
      memory: 4096,
      maxPlayers: 50,
      disk: 5120,
      cores: 1,
      javaPath: '/usr/bin/java',
      jvmArgs: ['-Xms512M'],
      serverArgs: ['--nogui'],
      environment: { TEMPLATE: '1' },
      autoStart: true,
      restartOnCrash: false,
      maxRestarts: 1,
      customJarUrl: 'https://example.test/instance.jar',
      proxyMode: true,
    })
  })

  it('returns undefined fields when no layer defines them', () => {
    const merged = mergeProvisionLayers({}, {}, {})
    expect(merged.version).toBeUndefined()
    expect(merged.memory).toBeUndefined()
    expect(merged.proxyMode).toBeUndefined()
  })
})

describe('server-profiles', () => {
  it('resolves profile metadata and primary config files', () => {
    expect(getServerProfileMetadata('velocity')).toEqual({
      primaryConfigFile: 'velocity.toml',
      requiresEula: false,
      label: 'Velocity',
    })
    expect(getServerProfileMetadata('BUNGEECORD').primaryConfigFile).toBe('config.yml')
    expect(getPrimaryConfigFile(undefined)).toBe('server.properties')
    expect(getPrimaryConfigFile('unknown-engine')).toBe('server.properties')

    expect(serverSoftwareFromDbKey('PAPER')).toBe(ServerSoftware.PAPER)
    expect(serverSoftwareFromDbKey('Fabric')).toBe(ServerSoftware.FABRIC)
    expect(serverSoftwareFromDbKey('missing')).toBe(ServerSoftware.PAPER)
  })
})

describe('software-resources edge cases', () => {
  it('ignores non-object override entries and falls back for unspecified software', () => {
    const resolved = resolveSoftwareStartingResourcesMap({
      paper: null as never,
      velocity: 'invalid' as never,
      forge: { memory: 6144.9, disk: 20480.7, cores: 4.5 },
    })

    expect(resolved.paper).toEqual(DEFAULT_SOFTWARE_STARTING_RESOURCES.paper)
    expect(resolved.velocity).toEqual(DEFAULT_SOFTWARE_STARTING_RESOURCES.velocity)
    expect(resolved.forge).toEqual({ memory: 6144, disk: 20480, cores: 4 })

    expect(getStartingResourcesForSoftware(ServerSoftware.UNSPECIFIED)).toEqual(
      DEFAULT_SOFTWARE_STARTING_RESOURCES.paper,
    )
    expect(getStartingResourcesForSoftware(999 as ServerSoftware)).toEqual(
      DEFAULT_SOFTWARE_STARTING_RESOURCES.paper,
    )
  })
})
