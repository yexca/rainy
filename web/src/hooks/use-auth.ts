import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api, type LoginInput, type SetupInput } from '@/lib/api/endpoints'
import type { AuthStatus, User } from '@/lib/api/types'
import { authQueryKey, clearUserSessionState } from '@/lib/query-client'
import { runBeforeSignOut } from '@/lib/session-reset'

export const authStatusQuery = queryOptions({
  queryKey: authQueryKey,
  queryFn: ({ signal }) => api.auth.status({ signal }),
  staleTime: 5 * 60_000,
  refetchOnReconnect: true,
  // A refetch by every new observer would loop: the error screen mounts observers, which go pending,
  // which mounts the loader, which fails into the error screen.
  retryOnMount: false,
})

export function canManage(user: User | null | undefined): boolean {
  return !!user && (user.isAdmin || user.canManage)
}

export function roleKey(user: User, demo: boolean): string {
  if (demo) return 'common:user.demo'
  if (user.isAdmin) return 'common:user.admin'
  if (user.canManage) return 'common:user.manager'
  return 'common:user.listener'
}

export interface AuthState {
  status: AuthStatus | undefined
  user: User | null
  initialized: boolean
  version: string
  isLoading: boolean
  isError: boolean
  error: Error | null
  refetch: () => void
  isAuthenticated: boolean
  isManager: boolean
  isAdmin: boolean
  isDemo: boolean
  mayDownload: boolean
}

export function useAuth(): AuthState {
  const query = useQuery(authStatusQuery)
  const status = query.data
  const user = status?.user ?? null
  return {
    status,
    user,
    initialized: status?.initialized ?? false,
    version: status?.version ?? '',
    isLoading: query.isPending,
    isError: query.isError && !status,
    error: query.error,
    refetch: () => void query.refetch(),
    isAuthenticated: user !== null,
    isManager: canManage(user),
    isAdmin: user?.isAdmin ?? false,
    isDemo: status?.demo ?? false,
    mayDownload: status?.mayDownload ?? false,
  }
}

export function useCurrentUser(): User | null {
  return useQuery({ ...authStatusQuery, select: (s) => s.user }).data ?? null
}

// Until the server is asked again with the new sign-in.
const UNKNOWN_ABILITIES = { mayDownload: false, transcodeFormats: [], loudness: false }

function useSetSignedIn() {
  const queryClient = useQueryClient()
  return (user: User) => {
    const prev = queryClient.getQueryData<AuthStatus>(authQueryKey)?.user
    if (!prev || prev.id !== user.id) {
      clearUserSessionState(queryClient)
    }
    queryClient.setQueryData<AuthStatus>(authQueryKey, (old) => ({
      initialized: true,
      serverId: old?.serverId ?? '',
      version: old?.version ?? '',
      apiRevision: old?.apiRevision ?? 0,
      user,
      demo: old?.demo ?? false,
      ...UNKNOWN_ABILITIES,
    }))
    void queryClient.invalidateQueries({ queryKey: authQueryKey })
  }
}

export function useLogin() {
  const setSignedIn = useSetSignedIn()
  return useMutation({
    mutationKey: ['auth', 'login'],
    mutationFn: (credentials: LoginInput) => api.auth.login(credentials),
    onSuccess: setSignedIn,
  })
}

export function useSetup() {
  const setSignedIn = useSetSignedIn()
  return useMutation({
    mutationKey: ['auth', 'setup'],
    mutationFn: (input: SetupInput) => api.auth.setup(input),
    onSuccess: setSignedIn,
  })
}

export function useLogout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: ['auth', 'logout'],
    mutationFn: async () => {
      await runBeforeSignOut()
      await api.auth.logout()
    },
    onSettled: () => {
      clearUserSessionState(queryClient)
      queryClient.setQueryData<AuthStatus>(authQueryKey, (old) => ({
        initialized: old?.initialized ?? true,
        serverId: old?.serverId ?? '',
        version: old?.version ?? '',
        apiRevision: old?.apiRevision ?? 0,
        user: null,
        demo: old?.demo ?? false,
        ...UNKNOWN_ABILITIES,
      }))
    },
  })
}
