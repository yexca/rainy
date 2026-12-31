import { toast } from 'sonner'

import i18n from '@/lib/i18n'
import { useUI } from '@/stores/ui'

export function promptUntagged(trackIds: string[]): void {
  if (trackIds.length === 0) return
  const t = i18n.t.bind(i18n)
  const ids = [...trackIds]
  toast.warning(t('manage:untagged.title', { count: ids.length }), {
    description: t('manage:untagged.description'),
    duration: 20_000,
    action: { label: t('manage:untagged.fill'), onClick: () => useUI.getState().openTagEditor(ids) },
  })
}
