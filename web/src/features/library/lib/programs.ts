import { useQuery } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { useMemo } from 'react'

import type { ProgramShow, Track } from '@/lib/api/types'

import { bookmarksQuery } from './queries'

export function useEpisodePositions(tracks: readonly Track[]): {
  positions: ReadonlyMap<string, number>
  loading: boolean
} {
  const ids = useMemo(() => tracks.map((t) => t.id), [tracks])
  const query = useQuery(bookmarksQuery(ids))
  const positions = useMemo(() => new Map((query.data ?? []).map((b) => [b.trackId, b.positionMs])), [query.data])
  return { positions, loading: query.isLoading }
}

export function programCaption(show: ProgramShow, t: TFunction<'library'>): string {
  const parts = [t('programs.episodes', { count: show.episodes })]
  if (show.inProgress > 0) parts.push(t('programs.inProgress', { count: show.inProgress }))
  else if (show.episodes > 0 && show.played >= show.episodes) parts.push(t('programs.allPlayed'))
  return parts.join(' · ')
}
