import { vi } from 'vitest'
import type { PanelSubscriptionCallbacks, PanelSubscriptionOptions } from '@/lib/rpc'

const rpcMocks = vi.hoisted(() => ({
  usePanelSubscription: vi.fn(),
  lastOptions: null as PanelSubscriptionOptions | null,
  lastCallbacks: null as PanelSubscriptionCallbacks | null,
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    usePanelSubscription: (options: PanelSubscriptionOptions, callbacks: PanelSubscriptionCallbacks) => {
      rpcMocks.lastOptions = options
      rpcMocks.lastCallbacks = callbacks
      return rpcMocks.usePanelSubscription(options, callbacks)
    },
    disconnectRpc: vi.fn(),
  }
})

export function getRpcSubscriptionMocks() {
  return rpcMocks
}
