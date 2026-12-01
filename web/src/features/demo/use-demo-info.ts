import { useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'

/** `GET /api/demo`: the copyright contact and music credits. They change only with a restart. */
export function useDemoInfo() {
  return useQuery({
    queryKey: ['demo', 'info'],
    queryFn: ({ signal }) => api.demo.info({ signal }),
    staleTime: Infinity,
  })
}
