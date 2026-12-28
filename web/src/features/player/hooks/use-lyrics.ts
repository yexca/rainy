import { queryOptions, useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'

import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { Lyrics } from '@/lib/api/types'
import { groupBilingual } from '@/lib/lyrics/bilingual'
import { queryKeys } from '@/lib/query-keys'

import type { EntrySegment, PlayableTrack } from '../types'

const NO_LYRICS: Lyrics = { synced: false, lines: [], source: 'none', raw: '', offset: 0, lang: '' }
/** A line starting this little before a segment (ms) still belongs to its song. */
const SEGMENT_LEAD_MS = 2000

/**
 * The lyrics of one song of a file: the synced lines within the segment, timed from its start.
 * Unsynced lyrics belong to the whole file, so a segment has none.
 */
export function segmentLyrics(lyrics: Lyrics, segment: Pick<EntrySegment, 'start' | 'end'>): Lyrics {
  if (!lyrics.synced) return NO_LYRICS
  const start = segment.start * 1000
  const end = segment.end * 1000
  const shift = (ms: number) => Math.max(0, ms - start)
  const lines = lyrics.lines
    .filter((line) => line.start >= start - SEGMENT_LEAD_MS && line.start < end)
    .map((line) => ({
      ...line,
      start: shift(line.start),
      words: line.words?.map((word) => ({ ...word, start: shift(word.start), end: word.end < 0 ? -1 : shift(word.end) })),
    }))
  if (lines.length === 0) return NO_LYRICS
  return { ...lyrics, lines, raw: '' }
}

/**
 * Lyrics of a track (`/api/lyrics/{id}`); missing / unsupported lyrics resolve to "none". A
 * segment entry gets the lines of its song ({@link segmentLyrics}). Shared by {@link useLyrics}
 * and code outside React (the picture-in-picture lyrics canvas).
 */
export function lyricsQuery(track: PlayableTrack | undefined) {
  const id = track && !track.isRadio ? track.id : ''
  const segment = track?.segment
  return queryOptions({
    queryKey: segment ? ([...queryKeys.lyrics(id), segment.start, segment.end] as const) : queryKeys.lyrics(id),
    queryFn: async ({ signal }) => {
      try {
        const raw = await api.lyrics(id, { signal })
        const lyrics = { ...NO_LYRICS, ...raw, lines: raw.lines ?? [] }
        return segment ? segmentLyrics(lyrics, segment) : lyrics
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

/** Whether the track's lyrics have translations to show (bilingual lyrics, lib/lyrics/bilingual). */
export function useHasLyricTranslations(track: PlayableTrack | undefined): boolean {
  const { data } = useLyrics(track)
  return useMemo(
    () => !!data && groupBilingual(data.lines, data.synced).some((line) => line.translations.length > 0),
    [data],
  )
}

/** Index of the line (or timed word) active at `ms` (the last whose start ≤ ms), -1 before the first. */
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
