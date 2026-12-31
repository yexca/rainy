import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'

import { isApiError } from '@/lib/api/client'
import { queryKeys } from '@/lib/query-keys'

import { pageItem, playSource } from '../lib/play-source'
import { usePlayer } from '../store'
import type { PlayableTrack } from '../types'

export interface PlaySourceTarget {
  name: string | null
  go: () => void
}

export function usePlaySource(track: PlayableTrack): PlaySourceTarget | null {
  const { t } = useTranslation('player')
  const navigate = useNavigate()
  const location = useLocation()
  const queryClient = useQueryClient()
  const missing = useCallback(
    (path: string) => {
      const item = pageItem(path)
      if (!item) return false
      const error = queryClient.getQueryState(queryKeys[item.kind](item.id))?.error
      return isApiError(error) && error.status === 404
    },
    [queryClient],
  )
  const subscribe = useCallback((onChange: () => void) => queryClient.getQueryCache().subscribe(onChange), [queryClient])
  // Re-render when a page's query settles; a string snapshot is stable.
  useSyncExternalStore(subscribe, () => playSource(track, missing)?.path ?? '')
  const source = playSource(track, missing)
  if (!source) return null
  const go = () => {
    usePlayer.getState().setNowPlayingOpen(false)
    if (source.path !== location.pathname + location.search) navigate(source.path)
  }
  const name =
    source.kind === 'home'
      ? t('common:nav.home')
      : source.kind === 'search'
        ? t('source.search', { query: source.query })
        : source.name
  return { name, go }
}
