/**
 * Radio queries, shared by the Radio page and the phone tab bar (which shows a Radio tab once
 * there is something to play there).
 *
 *   ['radios']    stations (not library data; invalidated by the Radio page)
 *   ['programs']  program shows with the user's progress (the player refreshes them)
 */
import { queryOptions } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/query-keys'

export const radiosQuery = () =>
  queryOptions({
    queryKey: queryKeys.radios,
    queryFn: ({ signal }) => api.radios.list({ signal }),
  })

export const programsQuery = () =>
  queryOptions({
    queryKey: queryKeys.programs,
    queryFn: ({ signal }) => api.programs({ signal }),
  })
