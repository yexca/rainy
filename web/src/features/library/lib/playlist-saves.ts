import type { QueryClient } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'
import type { PlaylistDetail, SavedPlaylist, Track } from '@/lib/api/types'
import { isOutdated } from '@/lib/errors'
import { queryKeys } from '@/lib/query-keys'

import { withoutPositions } from './playlist-edits'

/** The version of the list on screen; a promise while the removal that led to that list is being saved. */
export type ShownVersion = string | Promise<string>

interface ShownPlaylist extends PlaylistDetail {
  saving?: Promise<string>
}

/** `changed`: nothing was saved, the playlist held something else. `dropped`: nor was the removal before this one. */
export type PlaylistSaveResult = 'saved' | 'changed' | 'dropped'

type Answer = { saved: SavedPlaylist } | { latest: PlaylistDetail }

export function shownVersion(playlist: ShownPlaylist): ShownVersion {
  return playlist.saving ?? playlist.version
}

async function answerOf(id: string, wanted: readonly Track[] | undefined, request: Promise<SavedPlaylist>): Promise<Answer> {
  try {
    return { saved: await request }
  } catch (error) {
    if (!isOutdated(error)) throw error
    const latest = await api.playlists.get(id)
    // The answer to an earlier attempt was lost, or the same change was made elsewhere.
    const same = wanted?.length === latest.tracks.length && latest.tracks.every((track, i) => track.id === wanted[i].id)
    return same ? { saved: latest } : { latest }
  }
}

export async function savePlaylistTracks(
  queryClient: QueryClient,
  id: string,
  tracks: Track[],
  shown: ShownVersion,
): Promise<PlaylistSaveResult> {
  // No list has an empty version, so one made from a removal that was not saved counts as outdated.
  const version = await Promise.resolve(shown).catch(() => '')
  const answer = await answerOf(id, tracks, api.playlists.setTracks(id, tracks.map((track) => track.id), version))
  const queryKey = queryKeys.playlist(id)
  await queryClient.cancelQueries({ queryKey, exact: true })
  queryClient.setQueryData<ShownPlaylist>(queryKey, (old) =>
    'latest' in answer ? answer.latest : old && { ...old, ...answer.saved, tracks, saving: undefined },
  )
  return 'latest' in answer ? 'changed' : 'saved'
}

/**
 * Takes the row off the screen at once. Positions count the rows on screen, so the next removal is made from this
 * list and waits for its version.
 */
export async function removePlaylistRow(
  queryClient: QueryClient,
  id: string,
  position: number,
  shown: ShownVersion,
): Promise<PlaylistSaveResult> {
  const queryKey = queryKeys.playlist(id)
  const cached = () => queryClient.getQueryData<ShownPlaylist>(queryKey)
  await queryClient.cancelQueries({ queryKey, exact: true })
  const before = cached()
  const list = before && shownVersion(before) === shown ? before : undefined
  const next = list && withoutPositions(list, [position])
  const task = Promise.resolve(shown).then(
    (version) => answerOf(id, next?.tracks, api.playlists.removeTracks(id, [position], version)),
    () => null,
  )
  const saving = task.then((answer) => {
    if (answer && 'saved' in answer) return answer.saved.version
    throw new Error('The removal was not saved')
  })
  saving.catch(() => undefined)
  if (next) queryClient.setQueryData<ShownPlaylist>(queryKey, { ...next, saving })
  try {
    const answer = await task
    if (!answer) return 'dropped'
    if ('latest' in answer) {
      queryClient.setQueryData<ShownPlaylist>(queryKey, answer.latest)
      return 'changed'
    }
    const current = cached()
    if (current?.saving === saving) {
      queryClient.setQueryData<ShownPlaylist>(queryKey, { ...current, ...answer.saved, saving: undefined })
    }
    return 'saved'
  } catch (error) {
    const version = await shown
    if (list && cached()?.saving) queryClient.setQueryData<ShownPlaylist>(queryKey, { ...list, version, saving: undefined })
    throw error
  } finally {
    const current = cached()?.saving
    if (!current || current === saving) void queryClient.invalidateQueries({ queryKey: queryKeys.playlists })
  }
}
