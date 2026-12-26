import { vi } from 'vitest'

const navigationMocks = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
  searchParams: new URLSearchParams(),
}))

vi.mock('next/navigation', () => ({
  useRouter: () => ({
    push: navigationMocks.push,
    replace: navigationMocks.replace,
    back: vi.fn(),
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  }),
  useSearchParams: () => navigationMocks.searchParams,
  usePathname: () => '/',
}))

const apiMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  patch: vi.fn(),
  delete: vi.fn(),
}))

const toastMocks = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
  warning: vi.fn(),
  message: vi.fn(),
  mock: vi.fn(),
}))

vi.mock('@/lib/api', () => ({
  api: {
    get: apiMocks.get,
    post: apiMocks.post,
    put: apiMocks.put,
    patch: apiMocks.patch,
    delete: apiMocks.delete,
    interceptors: {
      request: { use: vi.fn() },
      response: { use: vi.fn() },
    },
  },
  getApiErrorMessage: (_error: unknown, fallback: string) => fallback,
}))

vi.mock('sonner', () => ({
  toast: toastMocks,
  Toaster: () => null,
}))

export function getTestMocks() {
  return { apiMocks, toastMocks, navigationMocks }
}
