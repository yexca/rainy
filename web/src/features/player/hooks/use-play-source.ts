import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'

import { playSource } from '../lib/play-source'
import { usePlayer } from '../store'
import type { PlayableTrack } from '../types'

export interface PlaySourceTarget {
  /** What to call the page; `null` when unknown. */
  name: string | null
  /** Closes full-screen Now Playing and goes to the page (stays when it is open already). */
  go: () => void
}

/** The page `track` was played from (`lib/play-source.ts`); `null` when there is none. */
export function usePlaySource(track: PlayableTrack): PlaySourceTarget | null {
  const { t } = useTranslation('player')
  const navigate = useNavigate()
  const location = useLocation()
  const source = playSource(track)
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
