import { queryOptions, useQuery } from '@tanstack/react-query'

import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { Lyrics } from '@/lib/api/types'
import { queryKeys } from '@/lib/query-keys'

import type { PlayableTrack } from '../types'

const NO_LYRICS: Lyrics = { synced: false, lines: [], source: 'none', raw: '', offset: 0, lang: '' }

export function lyricsQuery(track: PlayableTrack | undefined) {
  const id = track && !track.isRadio ? track.id : ''
  const segment = track?.segment?.position
  return queryOptions({
    queryKey: segment === undefined ? queryKeys.lyrics(id) : ([...queryKeys.lyrics(id), segment] as const),
    queryFn: async ({ signal }) => {
      try {
        return await api.lyrics(id, { segment }, { signal })
      } catch (error) {
        if (isApiError(error) && (error.status === 404 || error.status === 501)) return NO_LYRICS
        throw error
      }
    },
    enabled: id !== '',
    staleTime: 10 * 60_000,
  })
}

export function useLyrics(track: PlayableTrack | undefined) {
  return useQuery(lyricsQuery(track))
}

export function useHasLyricTranslations(track: PlayableTrack | undefined): boolean {
  const { data } = useLyrics(track)
  return !!data && data.lines.some((line) => line.translations.length > 0)
}

export function activeLineIndex(lines: readonly { start: number }[], ms: number): number {
  let lo = 0
  let hi = lines.length - 1
  let found = -1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (lines[mid].start <= ms) {
      found = mid
      lo = mid + 1
    } else {
      hi = mid - 1
    }
  }
  return found
}
