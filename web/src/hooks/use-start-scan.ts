import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { adminKeys } from '@/lib/admin-queries'
import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { ScanStatus } from '@/lib/api/types'
import { toastError } from '@/lib/batch'

export function isScanStatus(data: unknown): data is ScanStatus {
  return typeof data === 'object' && data !== null && 'phase' in data && 'scanning' in data
}

/**
 * Starts a scan (administrators; 409 → "already running" toast). Shared by Admin › Libraries and
 * the settings that only apply to songs already in the library after a full scan.
 */
export function useStartScan() {
  const { t } = useTranslation('admin')
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { full?: boolean; libraryId?: number }) => api.admin.scan.start(input),
    onSuccess: (status) => {
      if (isScanStatus(status)) queryClient.setQueryData(adminKeys.scan, status)
      else void queryClient.invalidateQueries({ queryKey: adminKeys.scan })
      toast.success(t('scan.started'))
    },
    onError: (error) => {
      if (isApiError(error) && error.status === 409) {
        toast(t('scan.alreadyRunning'))
        void queryClient.invalidateQueries({ queryKey: adminKeys.scan })
      } else toastError(error)
    },
  })
}
