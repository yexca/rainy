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
