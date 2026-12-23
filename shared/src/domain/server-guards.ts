import {
  ServerSoftware,
  ServerType,
} from '../generated/aelion/cloud/v2/types/server_pb.js'

export type GroupScalableServerSoftware =
  | ServerSoftware.PAPER
  | ServerSoftware.VELOCITY
  | ServerSoftware.BUNGEECORD
  | ServerSoftware.CUSTOM

export type ProvisionedServerType = ServerType.JAVA | ServerType.PROXY
export type ProvisionableServerType = ServerType.JAVA | ServerType.PROXY | ServerType.CUSTOM

export type RemoteVersionLookupServerSoftware =
  | ServerSoftware.PAPER
  | ServerSoftware.VELOCITY
  | ServerSoftware.BUNGEECORD
  | ServerSoftware.VANILLA
  | ServerSoftware.FABRIC
  | ServerSoftware.FORGE

export function isProxySoftware(software: ServerSoftware): boolean {
  return software === ServerSoftware.VELOCITY || software === ServerSoftware.BUNGEECORD
}

export function isGroupScalableSoftware(software: ServerSoftware): software is GroupScalableServerSoftware {
  return (
    software === ServerSoftware.PAPER
    || software === ServerSoftware.VELOCITY
    || software === ServerSoftware.BUNGEECORD
    || software === ServerSoftware.CUSTOM
  )
}

export function supportsRemoteVersionLookup(software: ServerSoftware): software is RemoteVersionLookupServerSoftware {
  return (
    software === ServerSoftware.PAPER
    || software === ServerSoftware.VELOCITY
    || software === ServerSoftware.BUNGEECORD
    || software === ServerSoftware.VANILLA
    || software === ServerSoftware.FABRIC
    || software === ServerSoftware.FORGE
  )
}

export function supportsProxyMode(software: ServerSoftware): boolean {
  return !isProxySoftware(software)
}

export function inferProvisionedServerType(software: ServerSoftware): ProvisionedServerType {
  return isProxySoftware(software) ? ServerType.PROXY : ServerType.JAVA
}

export function defaultSoftwareForServerType(type: ServerType): ServerSoftware {
  return type === ServerType.PROXY ? ServerSoftware.VELOCITY : ServerSoftware.PAPER
}

export function defaultVersionForServerSoftware(software: ServerSoftware): string {
  switch (software) {
    case ServerSoftware.VELOCITY:
    case ServerSoftware.BUNGEECORD:
      return 'latest'
    default:
      return '1.21.1'
  }
}
