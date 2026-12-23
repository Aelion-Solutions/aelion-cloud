import { useAuthStore } from '@/stores/auth'

type AuthUser = NonNullable<ReturnType<typeof useAuthStore.getState>['user']>

export function resetAuthStore(): void {
  useAuthStore.setState({
    user: null,
    accessToken: null,
    sessionId: null,
    accessTokenExpiresAt: null,
    refreshTokenExpiresAt: null,
    isAuthenticated: false,
    isHydrated: true,
    isValidating: false,
    isRefreshing: false,
    requiresTwoFactorSetup: false,
  })
}

export function seedAuthUser(user: AuthUser, accessToken = 'test-token'): void {
  useAuthStore.setState({
    user,
    accessToken,
    isAuthenticated: true,
    isHydrated: true,
    isValidating: false,
    isRefreshing: false,
    requiresTwoFactorSetup: false,
  })
}
