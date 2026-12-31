import { QueryClient } from '@tanstack/react-query'

import { usePlayer } from '@/features/player/store'
import { isApiError, setUnauthorizedHandler } from '@/lib/api/client'
import { queryKeys } from '@/lib/query-keys'
import { clearRecentSearches } from '@/lib/recent-searches'
import { runSessionReset } from '@/lib/session-reset'

export const authQueryKey = queryKeys.auth

export function clearUserSessionState(client: QueryClient = queryClient): void {
  usePlayer.getState().clearQueue()
  usePlayer.getState().setNowPlayingOpen(false)
  clearRecentSearches()
  runSessionReset()
  client.removeQueries({ predicate: (q) => q.queryKey[0] !== authQueryKey[0] })
}

const MAX_RETRIES = 1

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      retry: (failureCount, error) => {
        if (isApiError(error) && error.isClientError) return false
        return failureCount < MAX_RETRIES
      },
    },
    mutations: {
      retry: false,
    },
  },
})

setUnauthorizedHandler(() => {
  clearUserSessionState(queryClient)
  void queryClient.invalidateQueries({ queryKey: authQueryKey })
})
