import {
  ServerSoftware,
} from '../generated/aelion/cloud/v2/types/server_pb.js'
import { DEFAULT_SERVER } from '../project.js'

/** REST/wire software key (short form). Kept local to avoid proto-helpers ↔ domain cycles. */
function softwareWireKey(software: ServerSoftware): string {
  switch (software) {
    case ServerSoftware.SPIGOT: return 'spigot'
    case ServerSoftware.VELOCITY: return 'velocity'
    case ServerSoftware.BUNGEECORD: return 'bungeecord'
    case ServerSoftware.FORGE: return 'forge'
    case ServerSoftware.FABRIC: return 'fabric'
    case ServerSoftware.VANILLA: return 'vanilla'
    case ServerSoftware.CUSTOM: return 'custom'
    case ServerSoftware.PAPER:
    default: return 'paper'
  }
}

/**
 * Suggested starting resources for a fresh server of a given software.
 * Used by create forms and API/group provision fallbacks when memory/disk/cores
 * are not explicitly provided (and no template overrides them).
 *
 * Builtins can be overridden via `servers.softwareStartingResources` settings.
 */
export interface SoftwareStartingResources {
  /** Memory allocation in MB */
  memory: number
  /** Disk space in MB */
  disk: number
  /** CPU cores */
  cores: number
}

/** Wire-string keyed map (paper, velocity, …) used in settings / admin UI. */
export type SoftwareStartingResourcesMap = Record<string, SoftwareStartingResources>

const PROXY_STARTING: SoftwareStartingResources = {
  memory: 512,
  disk: 1024,
  cores: 1,
}

const JAVA_STARTING: SoftwareStartingResources = {
  memory: DEFAULT_SERVER.defaultMemory,
  disk: DEFAULT_SERVER.defaultDisk,
  cores: 2,
}

const MODDED_STARTING: SoftwareStartingResources = {
  memory: 4096,
  disk: DEFAULT_SERVER.defaultDisk,
  cores: 2,
}

const SOFTWARE_STARTING_BY_ENUM: Record<ServerSoftware, SoftwareStartingResources> = {
  [ServerSoftware.UNSPECIFIED]: JAVA_STARTING,
  [ServerSoftware.PAPER]: JAVA_STARTING,
  [ServerSoftware.SPIGOT]: JAVA_STARTING,
  [ServerSoftware.VANILLA]: JAVA_STARTING,
  [ServerSoftware.CUSTOM]: JAVA_STARTING,
  [ServerSoftware.VELOCITY]: PROXY_STARTING,
  [ServerSoftware.BUNGEECORD]: PROXY_STARTING,
  [ServerSoftware.FABRIC]: MODDED_STARTING,
  [ServerSoftware.FORGE]: MODDED_STARTING,
}

/** Softwares exposed for admin starting-resource editing (excludes UNSPECIFIED). */
const CONFIGURABLE_SOFTWARE: ServerSoftware[] = [
  ServerSoftware.PAPER,
  ServerSoftware.SPIGOT,
  ServerSoftware.VELOCITY,
  ServerSoftware.BUNGEECORD,
  ServerSoftware.FORGE,
  ServerSoftware.FABRIC,
  ServerSoftware.VANILLA,
  ServerSoftware.CUSTOM,
]

function builtinForSoftware(software: ServerSoftware): SoftwareStartingResources {
  return SOFTWARE_STARTING_BY_ENUM[software] ?? JAVA_STARTING
}

/** Built-in starting resources keyed by REST/wire software string. */
export const DEFAULT_SOFTWARE_STARTING_RESOURCES: SoftwareStartingResourcesMap =
  Object.fromEntries(
    CONFIGURABLE_SOFTWARE.map((software) => [
      softwareWireKey(software),
      { ...builtinForSoftware(software) },
    ]),
  )

function isValidResourceField(value: unknown, min: number): boolean {
  return typeof value === 'number' && Number.isFinite(value) && value >= min
}

function isValidStarting(value: unknown): value is SoftwareStartingResources {
  if (!value || typeof value !== 'object') return false
  const candidate = value as Partial<SoftwareStartingResources>
  return (
    isValidResourceField(candidate.memory, 512)
    && isValidResourceField(candidate.disk, 256)
    && isValidResourceField(candidate.cores, 1)
  )
}

function normalizeStarting(value: SoftwareStartingResources): SoftwareStartingResources {
  return {
    memory: Math.max(512, Math.floor(value.memory)),
    disk: Math.max(256, Math.floor(value.disk)),
    cores: Math.max(1, Math.floor(value.cores)),
  }
}

/**
 * Merge stored settings overrides onto built-in starting resources.
 * Invalid entries are ignored; missing softwares keep builtins.
 */
export function resolveSoftwareStartingResourcesMap(
  overrides?: SoftwareStartingResourcesMap | null,
): SoftwareStartingResourcesMap {
  const resolved: SoftwareStartingResourcesMap = {}
  for (const [key, value] of Object.entries(DEFAULT_SOFTWARE_STARTING_RESOURCES)) {
    resolved[key] = { ...value }
  }

  if (!overrides || typeof overrides !== 'object') {
    return resolved
  }

  for (const [key, value] of Object.entries(overrides)) {
    if (isValidStarting(value)) {
      resolved[key] = normalizeStarting(value)
    }
  }

  return resolved
}

/**
 * Starting resources for the given software.
 * Optional overrides come from admin `servers.softwareStartingResources`.
 */
export function getStartingResourcesForSoftware(
  software: ServerSoftware,
  overrides?: SoftwareStartingResourcesMap | null,
): SoftwareStartingResources {
  const key = softwareWireKey(software)
  const map = resolveSoftwareStartingResourcesMap(overrides)
  return map[key] ?? builtinForSoftware(software)
}

/** @deprecated Prefer getStartingResourcesForSoftware */
export const bestStartingResourcesForSoftware = getStartingResourcesForSoftware
