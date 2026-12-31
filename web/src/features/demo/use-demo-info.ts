import { useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'

export function useDemoInfo() {
  return useQuery({
    queryKey: ['demo', 'info'],
    queryFn: ({ signal }) => api.demo.info({ signal }),
    staleTime: Infinity,
  })
}
