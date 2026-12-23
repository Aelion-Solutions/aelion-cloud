import {
  isProxySoftware,
  serverSoftwareFromJSON,
  type ServerSoftware,
} from '@aelion/shared'

export const STANDALONE_PROXY_BUCKET_ID = '__standalone__'

export interface ProxyRelationEdge {
  parentId: string
  childId: string
  parentName: string
}

export interface ProxyGroupBucket<T> {
  id: string
  /** Proxy display name, or "Standalone" for unattached servers. */
  name: string
  /** Main proxy server id (crown); null for the standalone bucket. */
  mainProxyId: string | null
  servers: T[]
}

export function serverIsProxySoftware(software: unknown): boolean {
  try {
    if (typeof software === 'number') {
      return isProxySoftware(software as ServerSoftware)
    }
    return isProxySoftware(serverSoftwareFromJSON(String(software)))
  } catch {
    return false
  }
}

/**
 * Bucket filtered servers by proxy topology.
 * Each Velocity/Bungee server gets a group (crown = that proxy).
 * Related backends land under their parent; everyone else is Standalone.
 */
export function buildProxyGroupBuckets<T extends { id: string; name: string; software?: unknown }>(
  servers: T[],
  relations: ProxyRelationEdge[],
): ProxyGroupBucket<T>[] {
  const byId = new Map(servers.map((server) => [server.id, server]))
  const childToParent = new Map<string, { parentId: string; parentName: string }>()
  for (const edge of relations) {
    childToParent.set(edge.childId, {
      parentId: edge.parentId,
      parentName: edge.parentName,
    })
  }

  const bucketMeta = new Map<string, { name: string; mainProxyId: string }>()

  for (const server of servers) {
    if (serverIsProxySoftware(server.software)) {
      bucketMeta.set(server.id, { name: server.name, mainProxyId: server.id })
    }
  }

  for (const edge of relations) {
    if (!bucketMeta.has(edge.parentId)) {
      bucketMeta.set(edge.parentId, {
        name: edge.parentName,
        mainProxyId: edge.parentId,
      })
    }
  }

  const buckets = new Map<string, ProxyGroupBucket<T>>()
  for (const [id, meta] of bucketMeta) {
    buckets.set(id, {
      id,
      name: meta.name,
      mainProxyId: meta.mainProxyId,
      servers: [],
    })
  }

  const standalone: ProxyGroupBucket<T> = {
    id: STANDALONE_PROXY_BUCKET_ID,
    name: 'Standalone',
    mainProxyId: null,
    servers: [],
  }

  const placed = new Set<string>()

  for (const server of servers) {
    if (serverIsProxySoftware(server.software)) {
      const bucket = buckets.get(server.id)
      if (bucket) {
        bucket.servers.push(server)
        placed.add(server.id)
      }
    }
  }

  for (const server of servers) {
    if (placed.has(server.id)) continue
    const parent = childToParent.get(server.id)
    if (parent) {
      let bucket = buckets.get(parent.parentId)
      if (!bucket) {
        bucket = {
          id: parent.parentId,
          name: parent.parentName,
          mainProxyId: parent.parentId,
          servers: [],
        }
        buckets.set(parent.parentId, bucket)
      }
      bucket.servers.push(server)
      placed.add(server.id)
      continue
    }
    standalone.servers.push(server)
    placed.add(server.id)
  }

  // Prefer live proxy name from the server list when present
  for (const bucket of buckets.values()) {
    if (bucket.mainProxyId) {
      const proxy = byId.get(bucket.mainProxyId)
      if (proxy) bucket.name = proxy.name
    }
    bucket.servers.sort((a, b) => {
      if (bucket.mainProxyId) {
        if (a.id === bucket.mainProxyId) return -1
        if (b.id === bucket.mainProxyId) return 1
      }
      return a.name.localeCompare(b.name)
    })
  }

  const result = Array.from(buckets.values())
    .filter((bucket) => bucket.servers.length > 0)
    .sort((a, b) => a.name.localeCompare(b.name))

  if (standalone.servers.length > 0) {
    standalone.servers.sort((a, b) => a.name.localeCompare(b.name))
    result.push(standalone)
  }

  return result
}
