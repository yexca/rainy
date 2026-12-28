/**
 * The startup restore of the audio engine: the queue saved in this browser for the signed-in user,
 * else the one kept on the server, put back paused at its position.
 */
import { api } from '@/lib/api/endpoints'
import type { Track } from '@/lib/api/types'

import { noteListening } from '../lib/play-outcome'
import { loadQueue } from '../lib/queue-storage'
import { restoreQueue } from '../lib/queue-restore'
import { restoreSegments } from '../lib/segments'
import { usePlayback, usePlayer, type QueueSnapshot } from '../store'
import { entryTime, type PlayableTrack } from '../types'
import { currentOf, currentUserId } from './engine-state'
import { setMediaSessionPosition } from './media-session'

/** Chunk size when re-fetching a queue by ids. */
const ID_CHUNK = 200

/**
 * Restore the queue unless the store already holds one. `stale()` is true once the engine was
 * disposed; a failure (offline, endpoint unavailable, …) leaves the queue empty.
 */
export async function restorePlayerQueue(signal: AbortSignal, stale: () => boolean): Promise<void> {
  if (usePlayer.getState().queue.length > 0) return
  const saved = loadQueue()
  const uid = currentUserId()
  if (saved.kind === 'full') {
    if ((uid && saved.userId !== uid) || (saved.userId && saved.userId !== uid)) return restoreFromServer(signal, stale)
    applyRestore(saved.snapshot.queue, saved.snapshot.index, saved.position, saved.snapshot)
    return
  }
  if (saved.kind === 'ids') {
    if ((uid && saved.userId !== uid) || (saved.userId && saved.userId !== uid)) return restoreFromServer(signal, stale)
    const tracks = await fetchTracks(saved.ids, signal)
    const occurrences = await restoreSegments(saved.ids, saved.segments, tracks, signal)
    if (stale() || usePlayer.getState().queue.length > 0) return
    const restored = restoreQueue(saved.ids, tracks, saved.ids[saved.index], saved.index, saved.position, occurrences)
    applyRestore(restored.queue, restored.index, restored.position)
    return
  }
  await restoreFromServer(signal, stale)
}

async function restoreFromServer(signal: AbortSignal, stale: () => boolean): Promise<void> {
  const remote = await api.queue.get({ signal })
  const tracks = remote.tracks ?? []
  const occurrences = await restoreSegments(remote.trackIds, remote.segments, tracks, signal)
  if (stale() || usePlayer.getState().queue.length > 0) return
  const restored = restoreQueue<PlayableTrack>(remote.trackIds, tracks, remote.currentId, remote.currentIndex, remote.positionMs / 1000, occurrences)
  // The server keeps the position in the file; a segment entry times from its own start.
  applyRestore(restored.queue, restored.index, entryTime(restored.queue[restored.index], restored.position))
}

async function fetchTracks(ids: string[], signal: AbortSignal): Promise<Track[]> {
  const byId = new Map<string, Track>()
  for (let i = 0; i < ids.length; i += ID_CHUNK) {
    const chunk = ids.slice(i, i + ID_CHUNK)
    const page = await api.tracks.list({ ids: chunk, limit: chunk.length }, { signal })
    for (const t of page.items) byId.set(t.id, t)
  }
  return ids.map((id) => byId.get(id)).filter((t): t is Track => t !== undefined)
}

function applyRestore(
  queue: PlayableTrack[],
  index: number,
  position: number,
  snapshot?: Omit<QueueSnapshot, 'queue' | 'index'>,
): void {
  if (queue.length === 0) return
  usePlayer.getState().restoreQueue({
    queue,
    index,
    shuffle: snapshot?.shuffle ?? false,
    originalQueue: snapshot?.originalQueue ?? null,
    similarTo: snapshot?.similarTo,
  })
  const current = currentOf(usePlayer.getState())
  if (!current || current.isRadio) return
  const time = position > 0 && (current.duration <= 0 || position < current.duration - 1) ? position : 0
  noteListening(current, time)
  usePlayback.getState().update({ currentTime: time })
  setMediaSessionPosition(time, current.duration)
}
