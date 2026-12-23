import { ServerSoftware } from '../../generated/aelion/cloud/v2/types/server_pb.js';

export interface ServerProfileMetadata {
  primaryConfigFile: string;
  requiresEula: boolean;
  label: string;
}

const DB_SOFTWARE: Record<string, ServerSoftware> = {
  paper: ServerSoftware.PAPER,
  PAPER: ServerSoftware.PAPER,
  spigot: ServerSoftware.SPIGOT,
  SPIGOT: ServerSoftware.SPIGOT,
  velocity: ServerSoftware.VELOCITY,
  VELOCITY: ServerSoftware.VELOCITY,
  bungeecord: ServerSoftware.BUNGEECORD,
  BUNGEECORD: ServerSoftware.BUNGEECORD,
  forge: ServerSoftware.FORGE,
  FORGE: ServerSoftware.FORGE,
  fabric: ServerSoftware.FABRIC,
  FABRIC: ServerSoftware.FABRIC,
  vanilla: ServerSoftware.VANILLA,
  VANILLA: ServerSoftware.VANILLA,
  custom: ServerSoftware.CUSTOM,
  CUSTOM: ServerSoftware.CUSTOM,
};

export const SERVER_PROFILE_METADATA: Record<string, ServerProfileMetadata> = {
  paper: { primaryConfigFile: 'server.properties', requiresEula: true, label: 'Paper' },
  vanilla: { primaryConfigFile: 'server.properties', requiresEula: true, label: 'Vanilla' },
  forge: { primaryConfigFile: 'server.properties', requiresEula: true, label: 'Forge' },
  fabric: { primaryConfigFile: 'server.properties', requiresEula: true, label: 'Fabric' },
  custom: { primaryConfigFile: 'server.properties', requiresEula: true, label: 'Custom' },
  velocity: { primaryConfigFile: 'velocity.toml', requiresEula: false, label: 'Velocity' },
  bungeecord: { primaryConfigFile: 'config.yml', requiresEula: false, label: 'BungeeCord' },
};

export function getServerProfileMetadata(software: string | undefined): ServerProfileMetadata {
  const key = (software ?? 'paper').toLowerCase();
  return SERVER_PROFILE_METADATA[key] ?? SERVER_PROFILE_METADATA.paper;
}

export function getPrimaryConfigFile(software: string | undefined): string {
  return getServerProfileMetadata(software).primaryConfigFile;
}

export function serverSoftwareFromDbKey(key: string): ServerSoftware {
  return DB_SOFTWARE[key] ?? DB_SOFTWARE[key.toLowerCase()] ?? ServerSoftware.PAPER;
}
