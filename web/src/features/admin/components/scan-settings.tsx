import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Skeleton } from '@/components/ui/skeleton'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { adminKeys, settingsQuery } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'
import type { Settings } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'

const INTERVAL_PRESETS = ['0', '15m', '30m', '1h', '6h', '12h', '24h'] as const

type ScanFields = Partial<Pick<Settings, 'scanInterval' | 'scanOnStart'>>

/**
 * Admin › Libraries, in the scan panel: when scans run on their own (`scanInterval`,
 * `scanOnStart`). Each control saves as soon as it changes and sends only its own field.
 */
export function ScanSettings() {
  const { t } = useTranslation('admin')
  const queryClient = useQueryClient()
  const settings = useQuery(settingsQuery)
  const save = useMutation({
    mutationFn: (patch: ScanFields) => api.admin.settings.update(patch),
    onSuccess: (saved) => queryClient.setQueryData(adminKeys.settings, saved),
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  if (!settings.data) {
    return settings.isError ? null : <Skeleton className="h-16 w-full" />
  }
  const pending: ScanFields = save.isPending ? save.variables : {}
  const interval = pending.scanInterval ?? settings.data.scanInterval
  const onStart = pending.scanOnStart ?? settings.data.scanOnStart

  return (
    <div className="hairline-t -mx-4 grid gap-4 px-4 pt-4 sm:-mx-5 sm:px-5">
      <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
        <Label htmlFor="scan-interval" title={t('settings.hints.scanInterval')} className="text-sm font-medium">
          {t('settings.fields.scanInterval')}
        </Label>
        <Select value={interval} onValueChange={(v) => save.mutate({ scanInterval: v })} disabled={save.isPending}>
          <SelectTrigger id="scan-interval" className="w-full max-sm:h-11 sm:w-48">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {!INTERVAL_PRESETS.includes(interval as (typeof INTERVAL_PRESETS)[number]) ? <SelectItem value={interval}>{interval}</SelectItem> : null}
            {INTERVAL_PRESETS.map((p) => (
              <SelectItem key={p} value={p}>
                {t(`settings.intervals.${p}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3">
        <Label htmlFor="scan-on-start" className="text-sm font-medium">
          {t('settings.fields.scanOnStart')}
        </Label>
        <Switch id="scan-on-start" checked={onStart} onCheckedChange={(v) => save.mutate({ scanOnStart: v })} disabled={save.isPending} />
      </div>
    </div>
  )
}
