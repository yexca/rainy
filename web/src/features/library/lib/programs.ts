import type { TFunction } from 'i18next'

import type { ProgramShow } from '@/lib/api/types'

export function programCaption(show: ProgramShow, t: TFunction<'library'>): string {
  const parts = [t('programs.episodes', { count: show.episodes })]
  if (show.inProgress > 0) parts.push(t('programs.inProgress', { count: show.inProgress }))
  else if (show.episodes > 0 && show.played >= show.episodes) parts.push(t('programs.allPlayed'))
  return parts.join(' · ')
}
