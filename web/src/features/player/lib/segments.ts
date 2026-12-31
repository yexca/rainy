import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { Track, TrackSegment } from '@/lib/api/types'
import i18n from '@/lib/i18n'

import { segmentEntry, type PlayableTrack } from '../types'

export function untitledSegment(position: number): string {
  return i18n.t('common:segments.untitled', { position })
}

export function entryOfSegment(track: Track, segment: TrackSegment): PlayableTrack {
  return segmentEntry(track, segment, untitledSegment(segment.position))
}

async function trackSegments(id: string, signal?: AbortSignal): Promise<TrackSegment[]> {
  try {
    return await api.tracks.segments(id, { signal })
  } catch (error) {
    if (isApiError(error) && error.status === 404) return []
    throw error
  }
}

export async function restoreSegments(
  ids: readonly string[],
  positions: readonly number[] | undefined,
  tracks: readonly Track[],
  signal?: AbortSignal,
): Promise<(PlayableTrack | null)[] | undefined> {
  if (!positions || positions.length !== ids.length || !positions.some((p) => p > 0)) return undefined
  const byId = new Map(tracks.map((track) => [track.id, track]))
  const wanted = [...new Set(ids.filter((id, i) => positions[i] > 0 && byId.has(id)))]
  const lists = new Map(
    await Promise.all(
      wanted.map(async (id) => [id, await trackSegments(id, signal)] as const),
    ),
  )
  return ids.map((id, i) => {
    const track = byId.get(id)
    if (!track) return null
    const position = positions[i]
    if (!(position > 0)) return track
    const segment = lists.get(id)?.find((s) => s.position === position)
    return segment ? entryOfSegment(track, segment) : null
  })
}
