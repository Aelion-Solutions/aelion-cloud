import { describe, it, expect } from 'vitest'
import {
  ServerSoftware,
  getStartingResourcesForSoftware,
  resolveSoftwareStartingResourcesMap,
  DEFAULT_SOFTWARE_STARTING_RESOURCES,
  DEFAULT_SERVER,
} from '../src/index.js'

describe('getStartingResourcesForSoftware', () => {
  it('gives proxies a light starting footprint', () => {
    for (const software of [ServerSoftware.VELOCITY, ServerSoftware.BUNGEECORD]) {
      expect(getStartingResourcesForSoftware(software)).toEqual({
        memory: 512,
        disk: 1024,
        cores: 1,
      })
    }
  })

  it('uses platform defaults for standard Java servers', () => {
    for (const software of [
      ServerSoftware.PAPER,
      ServerSoftware.SPIGOT,
      ServerSoftware.VANILLA,
      ServerSoftware.CUSTOM,
    ]) {
      expect(getStartingResourcesForSoftware(software)).toEqual({
        memory: DEFAULT_SERVER.defaultMemory,
        disk: DEFAULT_SERVER.defaultDisk,
        cores: 2,
      })
    }
  })

  it('gives modded loaders more starting heap', () => {
    for (const software of [ServerSoftware.FABRIC, ServerSoftware.FORGE]) {
      expect(getStartingResourcesForSoftware(software)).toEqual({
        memory: 4096,
        disk: DEFAULT_SERVER.defaultDisk,
        cores: 2,
      })
    }
  })

  it('applies settings overrides when provided', () => {
    expect(
      getStartingResourcesForSoftware(ServerSoftware.VELOCITY, {
        velocity: { memory: 1024, disk: 2048, cores: 2 },
      }),
    ).toEqual({ memory: 1024, disk: 2048, cores: 2 })
  })

  it('ignores invalid override entries', () => {
    expect(
      getStartingResourcesForSoftware(ServerSoftware.VELOCITY, {
        velocity: { memory: 100, disk: 10, cores: 0 } as never,
      }),
    ).toEqual(DEFAULT_SOFTWARE_STARTING_RESOURCES.velocity)
  })
})

describe('resolveSoftwareStartingResourcesMap', () => {
  it('returns builtins when overrides are empty', () => {
    expect(resolveSoftwareStartingResourcesMap(null)).toEqual(DEFAULT_SOFTWARE_STARTING_RESOURCES)
    expect(resolveSoftwareStartingResourcesMap({})).toEqual(DEFAULT_SOFTWARE_STARTING_RESOURCES)
  })

  it('merges partial overrides onto builtins', () => {
    const resolved = resolveSoftwareStartingResourcesMap({
      paper: { memory: 3072, disk: 20480, cores: 4 },
    })
    expect(resolved.paper).toEqual({ memory: 3072, disk: 20480, cores: 4 })
    expect(resolved.velocity).toEqual(DEFAULT_SOFTWARE_STARTING_RESOURCES.velocity)
  })
})
