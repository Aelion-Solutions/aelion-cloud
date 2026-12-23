import { DEFAULT_NODE_REMOTE_CONFIG, type NodeRemoteConfig } from '@aelion/shared'

export { DEFAULT_NODE_REMOTE_CONFIG }

export interface RemoteConfigTabProps {
  config: NodeRemoteConfig
  onUpdate: <K extends keyof NodeRemoteConfig>(
    section: K,
    field: keyof NonNullable<NodeRemoteConfig[K]>,
    value: unknown
  ) => void
}
