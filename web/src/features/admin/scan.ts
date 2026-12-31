import { useQuery, useQueryClient } from '@tanstack/react-query'

import { useServerEvent } from '@/hooks/use-server-events'
import { isScanStatus } from '@/hooks/use-start-scan'
import { adminKeys } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'

const POLL_MS = 2000

export function useScanStatus() {
  const queryClient = useQueryClient()
  const query = useQuery({
    queryKey: adminKeys.scan,
    queryFn: ({ signal }) => api.admin.scan.status({ signal }),
    refetchInterval: (q) => (q.state.data?.scanning ? POLL_MS : false),
  })
  useServerEvent('scan', (data) => {
    if (isScanStatus(data)) queryClient.setQueryData(adminKeys.scan, data)
  })
  return query
}
